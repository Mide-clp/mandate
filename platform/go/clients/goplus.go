package clients

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GoPlus is optional.
// Without an app key and secret, each check that needs GoPlus reports "skipped", not "failed".
// The client keeps the access token, and concurrent calls share it under mu.
type GoPlus struct {
	c           *Client
	key, secret string
	base        string // tests; "" is the public API
	fresh       bool   // never read or fill the memo of the run

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time
}

// GoPlusBase is the public API root.
const GoPlusBase = "https://api.gopluslabs.io"

func (g *GoPlus) root() string {
	if g.base != "" {
		return g.base
	}
	return GoPlusBase
}

func (g *GoPlus) Enabled() bool { return g.key != "" && g.secret != "" }

// NewDeskGoPlus is GoPlus for a trading desk.
// Calls go through httpc, the transport of the vendor queue, so the queue sees each status.
// It has no wait for each host, because the queue controls the rate.
// It has no snapshot files, because the desk keeps its own bodies. It has no memo.
// Without a key and secret, it calls the token security route without a key. The route accepts this.
// base "" is the public API.
func NewDeskGoPlus(httpc *http.Client, key, secret, base string) *GoPlus {
	return &GoPlus{c: newDeskClient(httpc), key: key, secret: secret, base: strings.TrimRight(base, "/"), fresh: true}
}

// newDeskClient is a Client for a trading desk: the given HTTP client, no host limiter and no snapshot directory.
func newDeskClient(httpc *http.Client) *Client {
	c := New("")
	if httpc != nil {
		c.http = httpc
	}
	c.noLimit = true
	return c
}

func (g *GoPlus) ctx(ctx context.Context) context.Context {
	if g.fresh {
		return Fresh(ctx)
	}
	return ctx
}

func (g *GoPlus) auth(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.token != "" && time.Now().Before(g.tokenExpiry) {
		return g.token, nil
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	sum := sha1.Sum([]byte(g.key + now + g.secret))
	var out struct {
		Code   int `json:"code"`
		Result struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		} `json:"result"`
	}
	_, err := g.c.PostJSON(ctx, g.root()+"/api/v1/token", nil,
		map[string]string{"app_key": g.key, "time": now, "sign": hex.EncodeToString(sum[:])}, &out)
	if err != nil {
		return "", err
	}
	if out.Result.AccessToken == "" {
		return "", fmt.Errorf("goplus auth: code %d", out.Code)
	}
	g.token = out.Result.AccessToken
	g.tokenExpiry = time.Now().Add(time.Duration(out.Result.ExpiresIn-60) * time.Second)
	return g.token, nil
}

// FlexString is a GoPlus scalar that arrives as a string or a number.
// The replies use "0" and 0 for the same type of field.
// It keeps the text. null and a missing value give "".
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	*f = FlexString(string(b))
	return nil
}

// GoPlusAuthority is one authority that GoPlus lists for a flag.
type GoPlusAuthority struct {
	Address          string     `json:"address"`
	MaliciousAddress FlexString `json:"malicious_address"`
}

// GoPlusFlag is a status ("1" set, "0" not set) with its authorities.
type GoPlusFlag struct {
	Status    FlexString        `json:"status"`
	Authority []GoPlusAuthority `json:"authority"`
}

// Set reports if the status of the flag is "1".
func (f GoPlusFlag) Set() bool { return f.Status == "1" }

// GoPlusSolana is the GoPlus Solana token security record.
// It has all fields of the docs (docs.gopluslabs.io, solanatokensecurityusingget) and of a recorded live reply.
// The docs spell the non-transferable flag none_transferable. The live reply spells it non_transferable.
// The client reads the two. NonTransferableStatus gives the one that is present.
// Present lists the top-level keys of the reply.
// A new pump mint has no holders, lp_holders or dex.
type GoPlusSolana struct {
	Mintable struct {
		Status    string            `json:"status"`
		Authority []GoPlusAuthority `json:"authority"`
	} `json:"mintable"`
	Freezable struct {
		Status    string            `json:"status"`
		Authority []GoPlusAuthority `json:"authority"`
	} `json:"freezable"`
	Closable                      GoPlusFlag     `json:"closable"`
	BalanceMutableAuthority       GoPlusFlag     `json:"balance_mutable_authority"`
	DefaultAccountState           FlexString     `json:"default_account_state"`
	DefaultAccountStateUpgradable GoPlusFlag     `json:"default_account_state_upgradable"`
	TransferFee                   map[string]any `json:"transfer_fee"`
	TransferFeeUpgradable         GoPlusFlag     `json:"transfer_fee_upgradable"`
	TransferHook                  []any          `json:"transfer_hook"`
	TransferHookUpgradable        GoPlusFlag     `json:"transfer_hook_upgradable"`
	NonTransferable               FlexString     `json:"non_transferable"`
	NoneTransferable              FlexString     `json:"none_transferable"`
	MetadataMutable               struct {
		Status                   FlexString        `json:"status"`
		MetadataUpgradeAuthority []GoPlusAuthority `json:"metadata_upgrade_authority"`
	} `json:"metadata_mutable"`
	Metadata struct {
		Name        string `json:"name"`
		Symbol      string `json:"symbol"`
		Description string `json:"description"`
		URI         string `json:"uri"`
	} `json:"metadata"`
	TotalSupply  FlexString `json:"total_supply"`
	HolderCount  FlexString `json:"holder_count"`
	TrustedToken FlexString `json:"trusted_token"`
	Holders      []struct {
		Account      string     `json:"account"`
		TokenAccount string     `json:"token_account"`
		Balance      FlexString `json:"balance"`
		Percent      string     `json:"percent"`
		IsLocked     int        `json:"is_locked"`
		LockedDetail []any      `json:"locked_detail"`
		Tag          string     `json:"tag"`
	} `json:"holders"`
	LPHolders []struct {
		Account      string     `json:"account"`
		TokenAccount string     `json:"token_account"`
		Balance      FlexString `json:"balance"`
		Percent      string     `json:"percent"`
		IsLocked     int        `json:"is_locked"`
		LockedDetail []any      `json:"locked_detail"`
		Tag          string     `json:"tag"`
	} `json:"lp_holders"`
	Dex []struct {
		DexName     string          `json:"dex_name"`
		ID          string          `json:"id"`
		Type        string          `json:"type"`
		FeeRate     FlexString      `json:"fee_rate"`
		Price       FlexString      `json:"price"`
		TVL         FlexString      `json:"tvl"`
		BurnPercent FlexString      `json:"burn_percent"`
		LPAmount    FlexString      `json:"lp_amount"`
		OpenTime    FlexString      `json:"open_time"`
		Day         json.RawMessage `json:"day"`
		Week        json.RawMessage `json:"week"`
		Month       json.RawMessage `json:"month"`
	} `json:"dex"`
	Creators []struct {
		Address          string `json:"address"`
		MaliciousAddress int    `json:"malicious_address"`
	} `json:"creators"`

	Present []string `json:"-"`
}

// NonTransferableStatus returns the non-transferable flag in either spelling.
// It returns "" when the reply has neither.
func (s *GoPlusSolana) NonTransferableStatus() string {
	if s.NonTransferable != "" {
		return string(s.NonTransferable)
	}
	return string(s.NoneTransferable)
}

// SolanaToken reads the token security record of one mint.
// With a key and secret, the call sends an access token.
// Without them, for example from a desk client with no key, the call has no key.
func (g *GoPlus) SolanaToken(ctx context.Context, mint string) (*GoPlusSolana, *Resp, error) {
	ctx = g.ctx(ctx)
	var headers map[string]string
	if g.Enabled() {
		tok, err := g.auth(ctx)
		if err != nil {
			return nil, nil, err
		}
		headers = map[string]string{"Authorization": tok}
	}
	var out struct {
		Code    int                        `json:"code"`
		Message string                     `json:"message"`
		Result  map[string]json.RawMessage `json:"result"`
	}
	r, err := g.c.GetJSON(ctx, g.root()+"/api/v1/solana/token_security?contract_addresses="+mint, headers, &out)
	if err != nil {
		return nil, r, err
	}
	raw, ok := out.Result[mint]
	if !ok {
		// GoPlus uses the given address as the result key.
		// When the key is different, take the one result.
		for _, v := range out.Result {
			raw, ok = v, true
			break
		}
	}
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil, r, fmt.Errorf("goplus: no result for %s (code %d)", mint, out.Code)
	}
	var v GoPlusSolana
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, r, fmt.Errorf("decode goplus solana token_security: %w", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err == nil {
		for k := range keys {
			v.Present = append(v.Present, k)
		}
		sort.Strings(v.Present)
	}
	return &v, r, nil
}
