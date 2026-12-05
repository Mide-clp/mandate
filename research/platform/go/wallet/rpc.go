package wallet

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Client is a JSON-RPC client for a Solana RPC (the Helius RPC through the
// egress proxy in the executor; the fake chain in the drills). The URL may
// carry an API key: it is never logged and is scrubbed from every error.
type Client struct {
	url  string
	http *http.Client
	// Meter, when set, is called once per request with the method name: the
	// executor counts its Helius calls in the desk's share.
	Meter func(method string)
	// Do, when set, carries every call instead of the client's own HTTP
	// (meme-core routes its calls through the vendor queue and the
	// platform's Helius client, which meter the credits per consumer).
	Do func(ctx context.Context, method string, params any, out any) error
	id atomic.Int64
}

// NewCallerClient makes a client whose calls all go through do.
func NewCallerClient(do func(ctx context.Context, method string, params any, out any) error) *Client {
	return &Client{Do: do}
}

var _ RPC = (*Client)(nil)

// NewClient makes a client. A nil hc uses a client with a 20 s timeout
// whose transport honours HTTPS_PROXY (the executor's only route out).
func NewClient(rpcURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	}
	return &Client{url: rpcURL, http: hc}
}

// RPCError is an error the RPC answered with.
type RPCError struct {
	Method  string
	Code    int
	Message string
	Data    json.RawMessage
}

func (e *RPCError) Error() string { return fmt.Sprintf("rpc %s: %d %s", e.Method, e.Code, e.Message) }

// scrub removes the URL's path and query (where providers put their key)
// from err, so an error names the RPC host only.
func (c *Client) scrub(err error) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	if u, perr := url.Parse(c.url); perr == nil {
		s = strings.ReplaceAll(s, c.url, u.Scheme+"://"+u.Host)
		if u.RawQuery != "" {
			s = strings.ReplaceAll(s, u.RawQuery, "REDACTED")
			s = strings.ReplaceAll(s, url.QueryEscape(u.RawQuery), "REDACTED")
		}
		if len(u.EscapedPath()) > 1 {
			s = strings.ReplaceAll(s, u.EscapedPath(), "/REDACTED")
		}
	}
	return errors.New(s)
}

// Call makes one JSON-RPC request.
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	if c.Meter != nil {
		c.Meter(method)
	}
	if c.Do != nil {
		return c.Do(ctx, method, params, out)
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id.Add(1), "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return c.scrub(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return c.scrub(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return c.scrub(err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("rpc %s: http %d", method, resp.StatusCode)
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int             `json:"code"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return fmt.Errorf("rpc %s: %w", method, err)
	}
	if env.Error != nil {
		return &RPCError{Method: method, Code: env.Error.Code, Message: env.Error.Message, Data: env.Error.Data}
	}
	if out != nil {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("rpc %s: decode: %w", method, err)
		}
	}
	return nil
}

type ctxValue[T any] struct {
	Context struct {
		Slot uint64 `json:"slot"`
	} `json:"context"`
	Value T `json:"value"`
}

// GetBalance is the owner's lamports at confirmed.
func (c *Client) GetBalance(ctx context.Context, owner PublicKey) (uint64, error) {
	var r ctxValue[uint64]
	err := c.Call(ctx, "getBalance", []any{owner.String(), map[string]any{"commitment": Confirmed}}, &r)
	return r.Value, err
}

// GetTokenAccountsByOwner reads the owner's SPL Token and Token-2022
// accounts (jsonParsed).
func (c *Client) GetTokenAccountsByOwner(ctx context.Context, owner PublicKey) ([]TokenAccount, error) {
	var out []TokenAccount
	for _, prog := range []PublicKey{TokenProgram, Token2022Program} {
		var r ctxValue[[]struct {
			Pubkey  string `json:"pubkey"`
			Account struct {
				Data struct {
					Parsed struct {
						Info struct {
							Mint        string `json:"mint"`
							Owner       string `json:"owner"`
							TokenAmount struct {
								Amount   string `json:"amount"`
								Decimals int    `json:"decimals"`
							} `json:"tokenAmount"`
						} `json:"info"`
					} `json:"parsed"`
				} `json:"data"`
			} `json:"account"`
		}]
		if err := c.Call(ctx, "getTokenAccountsByOwner", []any{owner.String(), map[string]any{"programId": prog.String()},
			map[string]any{"encoding": "jsonParsed", "commitment": Confirmed}}, &r); err != nil {
			return nil, err
		}
		for _, a := range r.Value {
			acc, err := ParsePublicKey(a.Pubkey)
			if err != nil {
				return nil, err
			}
			info := a.Account.Data.Parsed.Info
			mint, err := ParsePublicKey(info.Mint)
			if err != nil {
				return nil, err
			}
			raw, _ := strconv.ParseUint(info.TokenAmount.Amount, 10, 64)
			out = append(out, TokenAccount{Account: acc, Mint: mint, Program: prog, Raw: raw, Decimals: info.TokenAmount.Decimals})
		}
	}
	return out, nil
}

// GetMinimumBalanceForRentExemption is the rent exempt minimum for size.
func (c *Client) GetMinimumBalanceForRentExemption(ctx context.Context, size int) (uint64, error) {
	var n uint64
	err := c.Call(ctx, "getMinimumBalanceForRentExemption", []any{size}, &n)
	return n, err
}

// GetLatestBlockhash is the confirmed blockhash and its last valid height.
func (c *Client) GetLatestBlockhash(ctx context.Context) (Hash, uint64, error) {
	var r ctxValue[struct {
		Blockhash            string `json:"blockhash"`
		LastValidBlockHeight uint64 `json:"lastValidBlockHeight"`
	}]
	if err := c.Call(ctx, "getLatestBlockhash", []any{map[string]any{"commitment": Confirmed}}, &r); err != nil {
		return Hash{}, 0, err
	}
	h, err := ParseHash(r.Value.Blockhash)
	return h, r.Value.LastValidBlockHeight, err
}

// GetBlockHeight is the confirmed block height.
func (c *Client) GetBlockHeight(ctx context.Context) (uint64, error) {
	var n uint64
	err := c.Call(ctx, "getBlockHeight", []any{map[string]any{"commitment": Confirmed}}, &n)
	return n, err
}

// SimulateTransaction simulates the wire transaction.
func (c *Client) SimulateTransaction(ctx context.Context, tx []byte, o SimOptions) (*SimResult, error) {
	opts := map[string]any{"encoding": "base64", "sigVerify": o.SigVerify, "replaceRecentBlockhash": o.ReplaceRecentBlockhash,
		"commitment": orStr(o.Commitment, Confirmed)}
	if len(o.Accounts) > 0 {
		var a []string
		for _, k := range o.Accounts {
			a = append(a, k.String())
		}
		opts["accounts"] = map[string]any{"encoding": "base64", "addresses": a}
	}
	var r ctxValue[json.RawMessage]
	if err := c.Call(ctx, "simulateTransaction", []any{base64.StdEncoding.EncodeToString(tx), opts}, &r); err != nil {
		return nil, err
	}
	res, err := ParseSimResult(r.Value)
	if err == nil {
		res.ContextSlot = r.Context.Slot
	}
	return res, err
}

// ParseSimResult reads a simulateTransaction value, with its balance
// fields when the RPC sends them.
func ParseSimResult(raw json.RawMessage) (*SimResult, error) {
	var s SimResult
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	s.Raw = raw
	var extra struct {
		Pre    []rawTokenBal `json:"preTokenBalances"`
		Post   []rawTokenBal `json:"postTokenBalances"`
		Loaded *struct {
			Writable []string `json:"writable"`
			Readonly []string `json:"readonly"`
		} `json:"loadedAddresses"`
	}
	if err := json.Unmarshal(raw, &extra); err != nil {
		return nil, err
	}
	for _, b := range extra.Pre {
		s.PreTokenBalances = append(s.PreTokenBalances, b.balance())
	}
	for _, b := range extra.Post {
		s.PostTokenBalances = append(s.PostTokenBalances, b.balance())
	}
	if extra.Loaded != nil {
		for _, pair := range []struct {
			in  []string
			out *[]PublicKey
		}{{extra.Loaded.Writable, &s.LoadedWritable}, {extra.Loaded.Readonly, &s.LoadedReadonly}} {
			for _, a := range pair.in {
				k, err := ParsePublicKey(a)
				if err != nil {
					return nil, err
				}
				*pair.out = append(*pair.out, k)
			}
		}
	}
	return &s, nil
}

func orStr(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// SendTransaction sends with skipPreflight and no RPC retries.
func (c *Client) SendTransaction(ctx context.Context, tx []byte) (Signature, error) {
	var s string
	if err := c.Call(ctx, "sendTransaction", []any{base64.StdEncoding.EncodeToString(tx),
		map[string]any{"encoding": "base64", "skipPreflight": true, "maxRetries": 0}}, &s); err != nil {
		return Signature{}, err
	}
	return ParseSignature(s)
}

// GetSignatureStatuses reads statuses (recent only: a status older than
// the status cache is read by GetTransaction instead).
func (c *Client) GetSignatureStatuses(ctx context.Context, sigs []Signature) ([]*SignatureStatus, error) {
	var a []string
	for _, s := range sigs {
		a = append(a, s.String())
	}
	var r ctxValue[[]*SignatureStatus]
	err := c.Call(ctx, "getSignatureStatuses", []any{a, map[string]any{"searchTransactionHistory": false}}, &r)
	return r.Value, err
}

// GetTransaction reads a landed transaction's meta; nil when not found.
func (c *Client) GetTransaction(ctx context.Context, sig Signature) (*TxMeta, error) {
	var raw json.RawMessage
	if err := c.Call(ctx, "getTransaction", []any{sig.String(), map[string]any{"encoding": "base64",
		"maxSupportedTransactionVersion": 0, "commitment": Confirmed}}, &raw); err != nil {
		return nil, err
	}
	return ParseTxMeta(raw)
}

// GetSignaturesForAddress is one page of the address's signatures, newest
// first, at confirmed: those after until (exclusive) and before before
// (exclusive) when set, at most limit (1 to 1,000).
func (c *Client) GetSignaturesForAddress(ctx context.Context, addr PublicKey, until, before string, limit int) ([]SignatureInfo, error) {
	opts := map[string]any{"commitment": Confirmed}
	if limit > 0 {
		opts["limit"] = limit
	}
	if until != "" {
		opts["until"] = until
	}
	if before != "" {
		opts["before"] = before
	}
	var out []SignatureInfo
	err := c.Call(ctx, "getSignaturesForAddress", []any{addr.String(), opts}, &out)
	return out, err
}

// ParseTxMeta reads a getTransaction result (base64 encoding); nil for a
// null result.
func ParseTxMeta(raw json.RawMessage) (*TxMeta, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var r struct {
		Slot        uint64   `json:"slot"`
		BlockTime   *int64   `json:"blockTime"`
		Transaction []string `json:"transaction"`
		Meta        struct {
			Err               json.RawMessage `json:"err"`
			Fee               uint64          `json:"fee"`
			PreBalances       []uint64        `json:"preBalances"`
			PostBalances      []uint64        `json:"postBalances"`
			PreTokenBalances  []rawTokenBal   `json:"preTokenBalances"`
			PostTokenBalances []rawTokenBal   `json:"postTokenBalances"`
			ComputeUnits      *uint64         `json:"computeUnitsConsumed"`
			LogMessages       []string        `json:"logMessages"`
			InnerInstructions []struct {
				Index        int `json:"index"`
				Instructions []struct {
					ProgramIDIndex int    `json:"programIdIndex"`
					Accounts       []int  `json:"accounts"`
					Data           string `json:"data"`
				} `json:"instructions"`
			} `json:"innerInstructions"`
			LoadedAddresses struct {
				Writable []string `json:"writable"`
				Readonly []string `json:"readonly"`
			} `json:"loadedAddresses"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	m := &TxMeta{Slot: r.Slot, Err: r.Meta.Err, Fee: r.Meta.Fee, PreBalances: r.Meta.PreBalances, PostBalances: r.Meta.PostBalances,
		ComputeUnits: r.Meta.ComputeUnits, Logs: r.Meta.LogMessages}
	if r.BlockTime != nil {
		t := time.Unix(*r.BlockTime, 0).UTC()
		m.BlockTime = &t
	}
	if len(r.Transaction) > 0 {
		b, err := base64.StdEncoding.DecodeString(r.Transaction[0])
		if err != nil {
			return nil, err
		}
		tx, err := DecodeTransaction(b)
		if err != nil {
			return nil, err
		}
		m.AccountKeys = append(m.AccountKeys, tx.Message.AccountKeys...)
		msg := tx.Message
		m.Message = &msg
	}
	for _, g := range r.Meta.InnerInstructions {
		for _, ix := range g.Instructions {
			// Inner instruction data is base58 in every encoding. One that
			// does not decode keeps its program and accounts with no data:
			// the inner list never fails a meta the executor books from.
			data, err := Base58Decode(ix.Data)
			if err != nil {
				data = nil
			}
			m.Inner = append(m.Inner, InnerInstruction{Index: g.Index, ProgramIDIndex: ix.ProgramIDIndex, Accounts: ix.Accounts, Data: data})
		}
	}
	for _, list := range [][]string{r.Meta.LoadedAddresses.Writable, r.Meta.LoadedAddresses.Readonly} {
		for _, s := range list {
			k, err := ParsePublicKey(s)
			if err != nil {
				return nil, err
			}
			m.AccountKeys = append(m.AccountKeys, k)
		}
	}
	for _, b := range r.Meta.PreTokenBalances {
		m.PreTokenBalances = append(m.PreTokenBalances, b.balance())
	}
	for _, b := range r.Meta.PostTokenBalances {
		m.PostTokenBalances = append(m.PostTokenBalances, b.balance())
	}
	return m, nil
}

type rawTokenBal struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	ProgramID     string `json:"programId"`
	UITokenAmount struct {
		Amount   string `json:"amount"`
		Decimals int    `json:"decimals"`
	} `json:"uiTokenAmount"`
}

func (b rawTokenBal) balance() TokenBalance {
	return TokenBalance{AccountIndex: b.AccountIndex, Mint: b.Mint, Owner: b.Owner, ProgramID: b.ProgramID,
		Amount: b.UITokenAmount.Amount, Decimals: b.UITokenAmount.Decimals}
}

// GetPriorityFeeEstimate is Helius's getPriorityFeeEstimate on accounts.
func (c *Client) GetPriorityFeeEstimate(ctx context.Context, accounts []PublicKey, level string) (uint64, error) {
	var a []string
	for _, k := range accounts {
		a = append(a, k.String())
	}
	var r struct {
		PriorityFeeEstimate float64 `json:"priorityFeeEstimate"`
	}
	if err := c.Call(ctx, "getPriorityFeeEstimate", []any{map[string]any{"accountKeys": a,
		"options": map[string]any{"priorityLevel": level}}}, &r); err != nil {
		return 0, err
	}
	return uint64(r.PriorityFeeEstimate), nil
}

// GetAddressLookupTable reads a lookup table's addresses (the account's
// data: a 56 byte header, then 32 byte addresses).
func (c *Client) GetAddressLookupTable(ctx context.Context, key PublicKey) ([]PublicKey, error) {
	var r ctxValue[*struct {
		Data []string `json:"data"`
	}]
	if err := c.Call(ctx, "getAccountInfo", []any{key.String(), map[string]any{"encoding": "base64", "commitment": Confirmed}}, &r); err != nil {
		return nil, err
	}
	if r.Value == nil || len(r.Value.Data) == 0 {
		return nil, fmt.Errorf("lookup table %s not found", key)
	}
	b, err := base64.StdEncoding.DecodeString(r.Value.Data[0])
	if err != nil {
		return nil, err
	}
	return ParseLookupTable(b)
}

// ParseLookupTable reads a lookup table account's addresses.
func ParseLookupTable(b []byte) ([]PublicKey, error) {
	const header = 56
	if len(b) < header || (len(b)-header)%32 != 0 {
		return nil, errors.New("lookup table: bad account size")
	}
	if binary.LittleEndian.Uint32(b[:4]) != 1 {
		return nil, errors.New("lookup table: not a lookup table account")
	}
	var out []PublicKey
	for i := header; i < len(b); i += 32 {
		var k PublicKey
		copy(k[:], b[i:i+32])
		out = append(out, k)
	}
	return out, nil
}
