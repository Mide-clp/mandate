package clients

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// HeliusRPC reads accounts through the Helius Solana RPC.
// getMultipleAccounts reads the tier A reserves in one call: the curve or pool account and the vaults.
// It also reads the mint supply.
// getTransactionsForAddress fills the gap after the stream connects again.
// The key is in the URL (?api-key=), so the client never logs or returns the URL.
// Errors name only the host, and Resp.URL is SafeURL.
// Credits (helius.dev/docs/billing/credits): a standard RPC call is 1.
// getTransactionsForAddress is 10 for a call of up to 100 full transactions or 1,000 signatures.
type HeliusRPC struct {
	url  string // keyed
	vx   *vendorCaller
	hist *vendorCaller // getTransactionsForAddress: uses the DAS and enhanced rate, which is lower
}

const HeliusRPCBase = "https://mainnet.helius-rpc.com"

// RPCError is a JSON-RPC error object in a 200 reply.
type RPCError struct {
	Method  string
	Code    int
	Message string
}

func (e *RPCError) Error() string { return fmt.Sprintf("rpc %s: %d %s", e.Method, e.Code, e.Message) }

// heliusCall posts one JSON-RPC request through vx and decodes result into out.
// params is the JSON-RPC params value: a list, or an object for DAS.
func heliusCall(ctx context.Context, vx *vendorCaller, keyedURL, method string, credits float64, params any, out any) (*Resp, error) {
	if vx == nil {
		return nil, fmt.Errorf("helius: client not configured")
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	r, err := vx.doChecked(ctx, method, credits, http.MethodPost, keyedURL, nil, req, func(b []byte) error {
		if err := json.Unmarshal(b, &env); err != nil {
			return fmt.Errorf("decode %s: %w", method, err)
		}
		if env.Error != nil {
			return &RPCError{Method: method, Code: env.Error.Code, Message: RedactText(env.Error.Message)}
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	if out != nil {
		if len(env.Result) == 0 || string(env.Result) == "null" {
			return r, nil
		}
		if err := json.Unmarshal(env.Result, out); err != nil {
			return r, fmt.Errorf("decode %s: %w", method, err)
		}
	}
	return r, nil
}

// Account is one account read in base64: its owner program, lamports and raw data.
// The desk's decoder decodes the curve and pool layouts.
type Account struct {
	Address    string
	Owner      string
	Lamports   uint64
	Executable bool
	Space      uint64
	Data       []byte
}

// AccountsRead is a getMultipleAccounts reply: the context slot and one entry for each requested address.
// The entry is nil when the account does not exist.
type AccountsRead struct {
	Slot     uint64
	Accounts []*Account
}

// RPCMultipleMax is the maximum number of addresses in one getMultipleAccounts call.
const RPCMultipleMax = 100

type rpcAccountB64 struct {
	Data       []string `json:"data"`
	Executable bool     `json:"executable"`
	Lamports   uint64   `json:"lamports"`
	Owner      string   `json:"owner"`
	Space      uint64   `json:"space"`
}

// MultipleAccounts reads up to 100 accounts in base64 in one call (1 credit).
func (h *HeliusRPC) MultipleAccounts(ctx context.Context, addresses []string) (*AccountsRead, *Resp, error) {
	if len(addresses) == 0 {
		return &AccountsRead{}, nil, nil
	}
	if len(addresses) > RPCMultipleMax {
		return nil, nil, fmt.Errorf("getMultipleAccounts: at most %d addresses, got %d", RPCMultipleMax, len(addresses))
	}
	var out struct {
		Context struct {
			Slot uint64 `json:"slot"`
		} `json:"context"`
		Value []*rpcAccountB64 `json:"value"`
	}
	params := []any{addresses, map[string]any{"encoding": "base64", "commitment": "confirmed"}}
	r, err := heliusCall(ctx, h.vx, h.url, "getMultipleAccounts", 1, params, &out)
	if err != nil {
		return nil, r, err
	}
	if len(out.Value) != len(addresses) {
		return nil, r, fmt.Errorf("getMultipleAccounts: %d values for %d addresses", len(out.Value), len(addresses))
	}
	read := &AccountsRead{Slot: out.Context.Slot, Accounts: make([]*Account, len(addresses))}
	for i, v := range out.Value {
		if v == nil {
			continue
		}
		a := &Account{Address: addresses[i], Owner: v.Owner, Lamports: v.Lamports, Executable: v.Executable, Space: v.Space}
		if len(v.Data) >= 1 {
			if len(v.Data) >= 2 && v.Data[1] != "base64" {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s data in %s", addresses[i], v.Data[1])
			}
			b, err := base64.StdEncoding.DecodeString(v.Data[0])
			if err != nil {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s data: %w", addresses[i], err)
			}
			a.Data = b
		}
		read.Accounts[i] = a
	}
	return read, r, nil
}

// MintAccount is a parsed mint.
// It holds the supply in base units, decimals, authorities and the owner program (SPL Token or Token-2022).
// Extensions are the Token-2022 extensions, in the order of the node. SPL Token has none.
// MetadataUpdateAuthority is the update authority of the tokenMetadata extension.
// It is nil when the extension is missing or the authority is revoked.
// HasTokenMetadata tells which of the two is true.
type MintAccount struct {
	Address                 string
	Program                 string // owner program id
	Supply                  uint64
	Decimals                int
	MintAuthority           *string
	FreezeAuthority         *string
	Extensions              []MintExtension
	HasTokenMetadata        bool
	MetadataUpdateAuthority *string
	// The name, symbol and uri of the tokenMetadata extension, as the node gives them.
	// They are empty when the extension is missing.
	MetadataName   string
	MetadataSymbol string
	MetadataURI    string
}

// ExtensionNames returns the Token-2022 extension names of the mint, in order.
func (m *MintAccount) ExtensionNames() []string {
	out := make([]string, 0, len(m.Extensions))
	for _, e := range m.Extensions {
		out = append(out, e.Name)
	}
	return out
}

// Mints reads up to 100 parsed mint accounts (1 credit). The map key is the mint.
// The map does not have missing accounts or accounts that are not mints.
// The slot is the context slot of the reply.
func (h *HeliusRPC) Mints(ctx context.Context, mints []string) (uint64, map[string]*MintAccount, *Resp, error) {
	if len(mints) == 0 {
		return 0, map[string]*MintAccount{}, nil, nil
	}
	if len(mints) > RPCMultipleMax {
		return 0, nil, nil, fmt.Errorf("getMultipleAccounts: at most %d addresses, got %d", RPCMultipleMax, len(mints))
	}
	var out struct {
		Context struct {
			Slot uint64 `json:"slot"`
		} `json:"context"`
		Value []*struct {
			Owner string `json:"owner"`
			Data  struct {
				Parsed *struct {
					Type string         `json:"type"`
					Info parsedMintInfo `json:"info"`
				} `json:"parsed"`
			} `json:"data"`
		} `json:"value"`
	}
	params := []any{mints, map[string]any{"encoding": "jsonParsed", "commitment": "confirmed"}}
	r, err := heliusCall(ctx, h.vx, h.url, "getMultipleAccounts", 1, params, &out)
	if err != nil {
		return 0, nil, r, err
	}
	res := map[string]*MintAccount{}
	for i, v := range out.Value {
		if i >= len(mints) || v == nil || v.Data.Parsed == nil || v.Data.Parsed.Type != "mint" {
			continue
		}
		m, err := v.Data.Parsed.Info.mint(mints[i], v.Owner)
		if err != nil {
			return 0, nil, r, fmt.Errorf("getMultipleAccounts: %w", err)
		}
		res[mints[i]] = m
	}
	return out.Context.Slot, res, r, nil
}

// HistoryOptions select a getTransactionsForAddress page.
// Full asks for full transactions (up to 100 a page), not signatures (up to 1,000).
type HistoryOptions struct {
	Full            bool
	Limit           int
	Ascending       bool   // oldest first
	PaginationToken string // from the previous page
	FromSlot        uint64 // gte, 0 for none
	ToSlot          uint64 // lte, 0 for none
	Status          string // succeeded, failed or any ("" uses the vendor default)
}

// HistoryPage is one page.
// Data holds one raw entry for each transaction.
// With Full, the entry has the getTransaction shape. Otherwise it is a signature row.
// The page also holds the token for the next page. The token is "" at the end.
type HistoryPage struct {
	Data            []json.RawMessage `json:"data"`
	PaginationToken string            `json:"paginationToken"`
}

// TransactionsForAddress reads one page of the history of an address (10 credits).
// To fill a gap in the stream, it reads the curve or pool across the gap's slots, with Full and Ascending.
func (h *HeliusRPC) TransactionsForAddress(ctx context.Context, address string, o HistoryOptions) (*HistoryPage, *Resp, error) {
	opts := map[string]any{}
	if o.Full {
		opts["transactionDetails"] = "full"
		opts["encoding"] = "base64"
		// Version 1 transactions exist on chain.
		// A request with version 0 fails the full page with -32015.
		opts["maxSupportedTransactionVersion"] = 1
		if o.Limit <= 0 || o.Limit > 100 {
			o.Limit = 100
		}
	} else {
		opts["transactionDetails"] = "signatures"
		if o.Limit <= 0 || o.Limit > 1000 {
			o.Limit = 1000
		}
	}
	opts["limit"] = o.Limit
	if o.Ascending {
		opts["sortOrder"] = "asc"
	}
	if o.PaginationToken != "" {
		opts["paginationToken"] = o.PaginationToken
	}
	filters := map[string]any{}
	if o.FromSlot > 0 || o.ToSlot > 0 {
		slot := map[string]any{}
		if o.FromSlot > 0 {
			slot["gte"] = o.FromSlot
		}
		if o.ToSlot > 0 {
			slot["lte"] = o.ToSlot
		}
		filters["slot"] = slot
	}
	if o.Status != "" {
		filters["status"] = o.Status
	}
	if len(filters) > 0 {
		opts["filters"] = filters
	}
	var page HistoryPage
	r, err := heliusCall(ctx, h.hist, h.url, "getTransactionsForAddress", 10, []any{address, opts}, &page)
	if err != nil {
		return nil, r, err
	}
	return &page, r, nil
}

// MintExtension is one Token-2022 extension of a mint, as jsonParsed gives it.
// It holds the extension name, for example metadataPointer, tokenMetadata or transferFeeConfig.
// If the node cannot parse an extension, the name is unparseableExtension.
// It also holds the raw state of the extension.
type MintExtension struct {
	Name  string          `json:"extension"`
	State json.RawMessage `json:"state,omitempty"`
}

// ParsedAccount is one account of a jsonParsed getMultipleAccounts read.
// For a program that the node parses (SPL Token, Token-2022), Parsed is set.
// Other accounts come back in base64, and Data is set.
type ParsedAccount struct {
	Address  string
	Owner    string
	Lamports uint64
	Space    uint64
	Parsed   *ParsedData // nil when the node returns raw bytes
	Data     []byte      // the raw bytes when Parsed is nil
}

// ParsedData is the parsed body of an account.
// It holds the program name from the node (spl-token, spl-token-2022), the type (mint, account) and info.
type ParsedData struct {
	Program string          `json:"program"`
	Type    string          `json:"type"`
	Info    json.RawMessage `json:"info"`
}

// ParsedAccountsRead is a jsonParsed getMultipleAccounts reply.
// It holds the context slot and one entry for each requested address.
// The entry is nil when the account does not exist.
type ParsedAccountsRead struct {
	Slot     uint64
	Accounts []*ParsedAccount
}

// ParsedAccounts reads up to 100 accounts with jsonParsed encoding in one call (1 credit).
// Mints and token accounts come back parsed. The curve and pool accounts come back as bytes.
// Stage A of the rug screen uses it in one batch.
// The batch reads the mint, the curve or pool, the two vaults, the LP mint and the creator's token account.
func (h *HeliusRPC) ParsedAccounts(ctx context.Context, addresses []string) (*ParsedAccountsRead, *Resp, error) {
	if len(addresses) == 0 {
		return &ParsedAccountsRead{}, nil, nil
	}
	if len(addresses) > RPCMultipleMax {
		return nil, nil, fmt.Errorf("getMultipleAccounts: at most %d addresses, got %d", RPCMultipleMax, len(addresses))
	}
	var out struct {
		Context struct {
			Slot uint64 `json:"slot"`
		} `json:"context"`
		Value []*struct {
			Lamports uint64          `json:"lamports"`
			Owner    string          `json:"owner"`
			Space    uint64          `json:"space"`
			Data     json.RawMessage `json:"data"`
		} `json:"value"`
	}
	params := []any{addresses, map[string]any{"encoding": "jsonParsed", "commitment": "confirmed"}}
	r, err := heliusCall(ctx, h.vx, h.url, "getMultipleAccounts", 1, params, &out)
	if err != nil {
		return nil, r, err
	}
	if len(out.Value) != len(addresses) {
		return nil, r, fmt.Errorf("getMultipleAccounts: %d values for %d addresses", len(out.Value), len(addresses))
	}
	read := &ParsedAccountsRead{Slot: out.Context.Slot, Accounts: make([]*ParsedAccount, len(addresses))}
	for i, v := range out.Value {
		if v == nil {
			continue
		}
		a := &ParsedAccount{Address: addresses[i], Owner: v.Owner, Lamports: v.Lamports, Space: v.Space}
		switch {
		case len(v.Data) == 0 || string(v.Data) == "null":
		case v.Data[0] == '[':
			var pair []string
			if err := json.Unmarshal(v.Data, &pair); err != nil || len(pair) < 1 {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s data does not decode", addresses[i])
			}
			if len(pair) >= 2 && pair[1] != "base64" {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s data in %s", addresses[i], pair[1])
			}
			b, err := base64.StdEncoding.DecodeString(pair[0])
			if err != nil {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s data: %w", addresses[i], err)
			}
			a.Data = b
		case v.Data[0] == '{':
			var p struct {
				Program string `json:"program"`
				Parsed  *struct {
					Type string          `json:"type"`
					Info json.RawMessage `json:"info"`
				} `json:"parsed"`
			}
			if err := json.Unmarshal(v.Data, &p); err != nil || p.Parsed == nil {
				return nil, r, fmt.Errorf("getMultipleAccounts: %s parsed data does not decode", addresses[i])
			}
			a.Parsed = &ParsedData{Program: p.Program, Type: p.Parsed.Type, Info: p.Parsed.Info}
		default:
			return nil, r, fmt.Errorf("getMultipleAccounts: %s data is neither bytes nor parsed", addresses[i])
		}
		read.Accounts[i] = a
	}
	return read, r, nil
}

// parsedMintInfo is the info of a jsonParsed mint, with the Token-2022 extensions.
type parsedMintInfo struct {
	Supply          string          `json:"supply"`
	Decimals        int             `json:"decimals"`
	MintAuthority   *string         `json:"mintAuthority"`
	FreezeAuthority *string         `json:"freezeAuthority"`
	Extensions      []MintExtension `json:"extensions"`
}

func (p parsedMintInfo) mint(address, program string) (*MintAccount, error) {
	supply, err := strconv.ParseUint(p.Supply, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("mint %s supply %q", address, p.Supply)
	}
	m := &MintAccount{Address: address, Program: program, Supply: supply, Decimals: p.Decimals,
		MintAuthority: p.MintAuthority, FreezeAuthority: p.FreezeAuthority, Extensions: p.Extensions}
	for _, e := range p.Extensions {
		if e.Name != "tokenMetadata" || len(e.State) == 0 {
			continue
		}
		var st struct {
			UpdateAuthority *string `json:"updateAuthority"`
			Name            string  `json:"name"`
			Symbol          string  `json:"symbol"`
			URI             string  `json:"uri"`
		}
		if err := json.Unmarshal(e.State, &st); err != nil {
			return nil, fmt.Errorf("mint %s tokenMetadata: %w", address, err)
		}
		m.HasTokenMetadata = true
		m.MetadataUpdateAuthority = st.UpdateAuthority
		m.MetadataName, m.MetadataSymbol, m.MetadataURI = st.Name, st.Symbol, st.URI
	}
	return m, nil
}

// Mint reads the account as a parsed mint.
// The result includes the Token-2022 extensions and the tokenMetadata update authority.
// ok is false when the account is not a parsed mint, for example a different program or a token account.
func (a *ParsedAccount) Mint() (m *MintAccount, ok bool, err error) {
	if a == nil || a.Parsed == nil || a.Parsed.Type != "mint" {
		return nil, false, nil
	}
	var info parsedMintInfo
	if err := json.Unmarshal(a.Parsed.Info, &info); err != nil {
		return nil, true, fmt.Errorf("mint %s: %w", a.Address, err)
	}
	m, err = info.mint(a.Address, a.Owner)
	return m, true, err
}

// TokenAccount is a parsed token account.
// It holds its mint, owner, amount in base units, and owner program.
type TokenAccount struct {
	Address string
	Program string
	Mint    string
	Owner   string
	Amount  uint64
	State   string // initialized, frozen
}

// TokenAccount reads the account as a parsed token account.
// ok is false when the account is not a token account.
func (a *ParsedAccount) TokenAccount() (t *TokenAccount, ok bool, err error) {
	if a == nil || a.Parsed == nil || a.Parsed.Type != "account" {
		return nil, false, nil
	}
	var info struct {
		Mint        string `json:"mint"`
		Owner       string `json:"owner"`
		State       string `json:"state"`
		TokenAmount struct {
			Amount string `json:"amount"`
		} `json:"tokenAmount"`
	}
	if err := json.Unmarshal(a.Parsed.Info, &info); err != nil {
		return nil, true, fmt.Errorf("token account %s: %w", a.Address, err)
	}
	amt, err := strconv.ParseUint(info.TokenAmount.Amount, 10, 64)
	if err != nil {
		return nil, true, fmt.Errorf("token account %s amount %q", a.Address, info.TokenAmount.Amount)
	}
	if info.Mint == "" || info.Owner == "" {
		return nil, true, fmt.Errorf("token account %s: mint or owner missing", a.Address)
	}
	return &TokenAccount{Address: a.Address, Program: a.Owner, Mint: info.Mint, Owner: info.Owner, Amount: amt, State: info.State}, true, nil
}

// LargestTokenAccount is one row of getTokenLargestAccounts: a token account and its balance in base units.
type LargestTokenAccount struct {
	Address  string
	Amount   uint64
	Decimals int
}

// LargestAccountsRead is a getTokenLargestAccounts reply.
// It holds the context slot and up to 20 token accounts, largest first.
type LargestAccountsRead struct {
	Slot     uint64
	Accounts []LargestTokenAccount
}

// TokenLargestAccounts reads the 20 largest token accounts of a mint (1 credit, standard RPC).
// The reply names token accounts, not their owners.
// The rug screen reads the owners with ParsedAccounts.
// For a mint that the node does not know yet, the reply is an RPCError.
// A new mint can be a few seconds late.
func (h *HeliusRPC) TokenLargestAccounts(ctx context.Context, mint string) (*LargestAccountsRead, *Resp, error) {
	var out struct {
		Context struct {
			Slot uint64 `json:"slot"`
		} `json:"context"`
		Value []struct {
			Address  string `json:"address"`
			Amount   string `json:"amount"`
			Decimals int    `json:"decimals"`
		} `json:"value"`
	}
	params := []any{mint, map[string]any{"commitment": "confirmed"}}
	r, err := heliusCall(ctx, h.vx, h.url, "getTokenLargestAccounts", 1, params, &out)
	if err != nil {
		return nil, r, err
	}
	read := &LargestAccountsRead{Slot: out.Context.Slot, Accounts: make([]LargestTokenAccount, 0, len(out.Value))}
	for _, v := range out.Value {
		amt, err := strconv.ParseUint(v.Amount, 10, 64)
		if err != nil || v.Address == "" {
			return nil, r, fmt.Errorf("getTokenLargestAccounts: %s row %q does not decode", mint, v.Address)
		}
		read.Accounts = append(read.Accounts, LargestTokenAccount{Address: v.Address, Amount: amt, Decimals: v.Decimals})
	}
	return read, r, nil
}

// Call sends one JSON-RPC request of any method, at the given credits.
// It uses the same rate share, meter and key handling as the named methods.
// The paper orders of a desk use it to simulate and read accounts.
func (h *HeliusRPC) Call(ctx context.Context, method string, credits float64, params any, out any) (*Resp, error) {
	return heliusCall(ctx, h.vx, h.url, method, credits, params, out)
}
