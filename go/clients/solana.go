package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Solana speaks raw JSON-RPC, and Helius DAS when a key exists.
type Solana struct {
	c   *Client
	rpc string
	// rpcFn, when set, is read on every call (SolanaRPCURL re-reads the
	// key file), so a URL the operator adds later is used without a restart.
	rpcFn  func() string
	helius string
}

// NewSolana is a JSON-RPC client whose endpoint is read from rpc() on every
// call; pass SolanaRPCURL for SOLANA_RPC_URL_FILE, then SOLANA_RPC_URL, then
// the public endpoint.
func NewSolana(c *Client, rpc func() string) *Solana { return &Solana{c: c, rpcFn: rpc} }

func (s *Solana) endpoint() string {
	if s.rpcFn != nil {
		if u := strings.TrimSpace(s.rpcFn()); u != "" {
			return u
		}
	}
	if s.rpc != "" {
		return s.rpc
	}
	return PublicSolanaRPC
}

// RPCURL is the key-free label of the RPC endpoint, the form evidence and
// snapshots store; the keyed URL never leaves this client.
func (s *Solana) RPCURL() string  { return SafeURL(s.endpoint()) }
func (s *Solana) HasHelius() bool { return s.helius != "" }

type rpcReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

func (s *Solana) call(ctx context.Context, method string, params []any, out any) (*Resp, error) {
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	r, err := s.c.PostJSON(ctx, s.endpoint(), nil, rpcReq{"2.0", 1, method, params}, &env)
	if err != nil {
		return r, err
	}
	if env.Error != nil {
		return r, fmt.Errorf("rpc %s: %d %s", method, env.Error.Code, env.Error.Message)
	}
	if out != nil {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return r, err
		}
	}
	return r, nil
}

// MintInfo is the parsed mint account: authorities, supply, program.
type MintInfo struct {
	Owner           string
	MintAuthority   *string
	FreezeAuthority *string
	Supply          string
	Decimals        int
	Extensions      []string
}

func (s *Solana) Mint(ctx context.Context, mint string) (*MintInfo, *Resp, error) {
	var out struct {
		Value *struct {
			Owner string `json:"owner"`
			Data  struct {
				Parsed struct {
					Type string `json:"type"`
					Info struct {
						MintAuthority   *string `json:"mintAuthority"`
						FreezeAuthority *string `json:"freezeAuthority"`
						Supply          string  `json:"supply"`
						Decimals        int     `json:"decimals"`
						Extensions      []struct {
							Extension string `json:"extension"`
						} `json:"extensions"`
					} `json:"info"`
				} `json:"parsed"`
			} `json:"data"`
		} `json:"value"`
	}
	r, err := s.call(ctx, "getAccountInfo", []any{mint, map[string]any{"encoding": "jsonParsed"}}, &out)
	if err != nil {
		return nil, r, err
	}
	if out.Value == nil {
		return nil, r, fmt.Errorf("mint %s: account not found", mint)
	}
	if out.Value.Data.Parsed.Type != "mint" {
		return nil, r, fmt.Errorf("mint %s: account is not a mint (%s)", mint, out.Value.Data.Parsed.Type)
	}
	info := out.Value.Data.Parsed.Info
	mi := &MintInfo{Owner: out.Value.Owner, MintAuthority: info.MintAuthority, FreezeAuthority: info.FreezeAuthority,
		Supply: info.Supply, Decimals: info.Decimals}
	for _, e := range info.Extensions {
		mi.Extensions = append(mi.Extensions, e.Extension)
	}
	return mi, r, nil
}

type LargestAccount struct {
	Address string `json:"address"`
	Amount  string `json:"amount"`
}

func (s *Solana) LargestAccounts(ctx context.Context, mint string) ([]LargestAccount, *Resp, error) {
	var out struct {
		Value []LargestAccount `json:"value"`
	}
	r, err := s.call(ctx, "getTokenLargestAccounts", []any{mint}, &out)
	return out.Value, r, err
}

// TopShare returns the share of supply held by the top n accounts.
func TopShare(accounts []LargestAccount, supply string, n int) (float64, error) {
	total, err := strconv.ParseFloat(supply, 64)
	if err != nil || total <= 0 {
		return 0, fmt.Errorf("bad supply %q", supply)
	}
	sum := 0.0
	for i, a := range accounts {
		if i >= n {
			break
		}
		v, _ := strconv.ParseFloat(a.Amount, 64)
		sum += v
	}
	return sum / total, nil
}

// HolderCountAtLeast pages Helius DAS token accounts until it has seen at
// least `want` holders or runs out. Returns the count seen and whether the
// threshold was reached.
func (s *Solana) HolderCountAtLeast(ctx context.Context, mint string, want int) (int, bool, *Resp, error) {
	if s.helius == "" {
		return 0, false, nil, fmt.Errorf("no helius key")
	}
	seen := map[string]struct{}{}
	var last *Resp
	for page := 1; page <= 5; page++ {
		var out struct {
			Result struct {
				Total         int `json:"total"`
				TokenAccounts []struct {
					Owner string `json:"owner"`
				} `json:"token_accounts"`
			} `json:"result"`
		}
		r, err := s.c.PostJSON(ctx, s.endpoint(), nil, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "getTokenAccounts",
			"params": map[string]any{"mint": mint, "limit": 1000, "page": page},
		}, &out)
		last = r
		if err != nil {
			return len(seen), false, r, err
		}
		for _, a := range out.Result.TokenAccounts {
			seen[a.Owner] = struct{}{}
		}
		if len(seen) >= want {
			return len(seen), true, r, nil
		}
		if len(out.Result.TokenAccounts) < 1000 {
			break
		}
	}
	return len(seen), len(seen) >= want, last, nil
}
