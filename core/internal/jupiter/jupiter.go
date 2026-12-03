// Package jupiter is the core's client for Jupiter's Swap API v1 (lite-api,
// no key): a quote, then the swap's instructions for a given user (the
// Squads vault PDA). Plain net/http; nothing here signs or sends. The
// answers are untrusted: the core compiles them into the vault message
// itself, reads the lookup tables from the chain (not from Jupiter), and
// the guard inspects and simulates the result before the agent signs.
package jupiter

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Settings.
const (
	BaseURLEnv     = "MANDATE_JUPITER_URL"
	DefaultBaseURL = "https://lite-api.jup.ag/swap/v1"
)

// Client calls the Swap API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func (c *Client) base() string {
	if b := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/"); b != "" {
		return b
	}
	return DefaultBaseURL
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// QuoteRequest is GET /quote's query (ExactIn only).
type QuoteRequest struct {
	InputMint, OutputMint wallet.PublicKey
	Amount                uint64 // raw units of the input
	SlippageBps           int
	MaxAccounts           int // 0 leaves it out
	OnlyDirectRoutes      bool
}

// Quote is the part of the quote the core reads; Raw is passed back to
// /swap-instructions unchanged.
type Quote struct {
	InputMint            string
	OutputMint           string
	InAmount             uint64
	OutAmount            uint64
	OtherAmountThreshold uint64 // the minimum received, raw units of the output
	SwapMode             string
	SlippageBps          int
	PriceImpactPct       float64
	Hops                 int
	Labels               []string // the AMMs, in route order
	Raw                  json.RawMessage
}

// RouteError is Jupiter's refusal to quote or build (no route, untradable
// token, bad input): the ladder moves on to its next rung.
type RouteError struct {
	Status  int
	Code    string
	Message string
}

func (e *RouteError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("jupiter: %s: %s", e.Code, e.Message)
	}
	return "jupiter: " + e.Message
}

// ErrUnavailable wraps a network failure or a 5xx answer.
var ErrUnavailable = errors.New("jupiter: unavailable")

func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.client().Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var e struct {
		Error     string `json:"error"`
		ErrorCode string `json:"errorCode"`
	}
	_ = json.Unmarshal(b, &e)
	switch {
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: http %d", ErrUnavailable, resp.StatusCode)
	case resp.StatusCode != http.StatusOK || e.Error != "":
		msg := e.Error
		if msg == "" {
			msg = fmt.Sprintf("http %d", resp.StatusCode)
		}
		return &RouteError{Status: resp.StatusCode, Code: e.ErrorCode, Message: msg}
	}
	return json.Unmarshal(b, out)
}

type num uint64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	v, err := strconv.ParseUint(s, 10, 64)
	*n = num(v)
	return err
}

// ParseQuote reads a /quote answer.
func ParseQuote(raw []byte) (*Quote, error) {
	var q struct {
		InputMint            string `json:"inputMint"`
		OutputMint           string `json:"outputMint"`
		InAmount             num    `json:"inAmount"`
		OutAmount            num    `json:"outAmount"`
		OtherAmountThreshold num    `json:"otherAmountThreshold"`
		SwapMode             string `json:"swapMode"`
		SlippageBps          int    `json:"slippageBps"`
		PriceImpactPct       string `json:"priceImpactPct"`
		RoutePlan            []struct {
			SwapInfo struct {
				Label string `json:"label"`
			} `json:"swapInfo"`
		} `json:"routePlan"`
	}
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, fmt.Errorf("jupiter: quote: %w", err)
	}
	if q.SwapMode != "ExactIn" || q.InAmount == 0 || q.OtherAmountThreshold == 0 || len(q.RoutePlan) == 0 {
		return nil, errors.New("jupiter: the quote is not an ExactIn route with amounts")
	}
	out := &Quote{InputMint: q.InputMint, OutputMint: q.OutputMint, InAmount: uint64(q.InAmount), OutAmount: uint64(q.OutAmount),
		OtherAmountThreshold: uint64(q.OtherAmountThreshold), SwapMode: q.SwapMode, SlippageBps: q.SlippageBps,
		Hops: len(q.RoutePlan), Raw: append(json.RawMessage{}, raw...)}
	out.PriceImpactPct, _ = strconv.ParseFloat(q.PriceImpactPct, 64)
	for _, r := range q.RoutePlan {
		out.Labels = append(out.Labels, r.SwapInfo.Label)
	}
	return out, nil
}

// Quote asks for a route.
func (c *Client) Quote(ctx context.Context, r QuoteRequest) (*Quote, error) {
	v := url.Values{
		"inputMint":   {r.InputMint.String()},
		"outputMint":  {r.OutputMint.String()},
		"amount":      {strconv.FormatUint(r.Amount, 10)},
		"slippageBps": {strconv.Itoa(r.SlippageBps)},
		"swapMode":    {"ExactIn"},
	}
	if r.MaxAccounts > 0 {
		v.Set("maxAccounts", strconv.Itoa(r.MaxAccounts))
	}
	if r.OnlyDirectRoutes {
		v.Set("onlyDirectRoutes", "true")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/quote?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := c.do(req, &raw); err != nil {
		return nil, err
	}
	q, err := ParseQuote(raw)
	if err != nil {
		return nil, err
	}
	if q.InputMint != r.InputMint.String() || q.OutputMint != r.OutputMint.String() || q.InAmount != r.Amount {
		return nil, errors.New("jupiter: the quote is for other tokens or another amount than asked")
	}
	return q, nil
}

// Swap is the swap's instructions for one user, compute budget left out
// (it does not apply inside a vault transaction).
type Swap struct {
	Setup   []wallet.Instruction
	Swap    wallet.Instruction
	Cleanup *wallet.Instruction
	// Tables are the lookup tables the route needs; their addresses are
	// read from the chain, never taken from Jupiter's answer.
	Tables []wallet.PublicKey
}

// Instructions are setup, swap and cleanup in order.
func (s *Swap) Instructions() []wallet.Instruction {
	out := append([]wallet.Instruction{}, s.Setup...)
	out = append(out, s.Swap)
	if s.Cleanup != nil {
		out = append(out, *s.Cleanup)
	}
	return out
}

type jsonIx struct {
	ProgramID string `json:"programId"`
	Accounts  []struct {
		Pubkey     string `json:"pubkey"`
		IsSigner   bool   `json:"isSigner"`
		IsWritable bool   `json:"isWritable"`
	} `json:"accounts"`
	Data string `json:"data"`
}

func (j *jsonIx) instruction() (wallet.Instruction, error) {
	p, err := wallet.ParsePublicKey(j.ProgramID)
	if err != nil {
		return wallet.Instruction{}, fmt.Errorf("jupiter: program id: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(j.Data)
	if err != nil {
		return wallet.Instruction{}, fmt.Errorf("jupiter: instruction data: %w", err)
	}
	ix := wallet.Instruction{ProgramID: p, Data: data}
	for _, a := range j.Accounts {
		k, err := wallet.ParsePublicKey(a.Pubkey)
		if err != nil {
			return wallet.Instruction{}, fmt.Errorf("jupiter: account: %w", err)
		}
		ix.Accounts = append(ix.Accounts, wallet.AccountMeta{PubKey: k, IsSigner: a.IsSigner, IsWritable: a.IsWritable})
	}
	return ix, nil
}

// ParseSwap reads a /swap-instructions answer.
func ParseSwap(raw []byte) (*Swap, error) {
	var s struct {
		Error               string   `json:"error"`
		SetupInstructions   []jsonIx `json:"setupInstructions"`
		SwapInstruction     *jsonIx  `json:"swapInstruction"`
		CleanupInstruction  *jsonIx  `json:"cleanupInstruction"`
		AddressLookupTables []string `json:"addressLookupTableAddresses"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("jupiter: swap instructions: %w", err)
	}
	if s.Error != "" {
		return nil, &RouteError{Message: s.Error}
	}
	if s.SwapInstruction == nil {
		return nil, errors.New("jupiter: no swap instruction in the answer")
	}
	out := &Swap{}
	for i := range s.SetupInstructions {
		ix, err := s.SetupInstructions[i].instruction()
		if err != nil {
			return nil, err
		}
		out.Setup = append(out.Setup, ix)
	}
	var err error
	if out.Swap, err = s.SwapInstruction.instruction(); err != nil {
		return nil, err
	}
	if s.CleanupInstruction != nil {
		ix, err := s.CleanupInstruction.instruction()
		if err != nil {
			return nil, err
		}
		out.Cleanup = &ix
	}
	for _, a := range s.AddressLookupTables {
		k, err := wallet.ParsePublicKey(a)
		if err != nil {
			return nil, fmt.Errorf("jupiter: lookup table: %w", err)
		}
		out.Tables = append(out.Tables, k)
	}
	return out, nil
}

// SwapInstructions asks for the quote's instructions with user as the
// owner and signer (the vault PDA). SOL is wrapped and unwrapped in the
// vault's own wrapped-SOL account; shared accounts keep the route's
// account count down.
func (c *Client) SwapInstructions(ctx context.Context, q *Quote, user wallet.PublicKey) (*Swap, error) {
	body, err := json.Marshal(map[string]any{"quoteResponse": q.Raw, "userPublicKey": user.String(),
		"wrapAndUnwrapSol": true, "useSharedAccounts": true})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/swap-instructions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var raw json.RawMessage
	if err := c.do(req, &raw); err != nil {
		return nil, err
	}
	return ParseSwap(raw)
}
