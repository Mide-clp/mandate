package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Jupiter is the client for api.jup.ag.
// It covers Tokens v2 (audit fields, organic score, holders, liquidity) and Price v3.
// It also covers the Swap v2 order: a quote, and a transaction when the request gives a taker.
// One key serves all plans.
// The free key allows one request a second, so the client has its own limiter with no burst.
// It does not use Client.Do, because Do keeps GET replies for the full gate run.
// A quote or a price must always be new.
type Jupiter struct {
	http    *http.Client
	base    string
	key     string
	limiter *limiter
	// gate is set when the client comes from NewVendors.
	// It holds the app's share of the plan rate, the credit count and the meter.
	// A client from NewJupiter has its own limiter and no meter.
	gate    *Gate
	noSleep bool
	ua      string // VendorOptions.UserAgent; "" uses the package UserAgent
}

const (
	JupiterBase = "https://api.jup.ag"
	// SOLMint is wrapped SOL: the input of each buy and the output of each sell.
	SOLMint = "So11111111111111111111111111111111111111112"
)

// ErrNoRoute tells that the order endpoint finds no route at the size.
var ErrNoRoute = errors.New("jupiter: no route")

// NewJupiter makes a client. An empty key works at the public limit.
func NewJupiter(key string) *Jupiter {
	lim := researchJupiterLimiter() // JUPITER_SHARED_BUDGET=1: one limiter at the research share (jupiter_shared.go)
	if lim == nil {
		lim = newLimiter(time.Second, 1)
	}
	return &Jupiter{http: &http.Client{Timeout: 15 * time.Second}, base: JupiterBase, key: key, limiter: lim}
}

// NewTestJupiter connects the client to a test server, with no limiter wait.
func NewTestJupiter(base, key string) *Jupiter {
	return &Jupiter{http: &http.Client{}, base: base, key: key, limiter: newLimiter(0, 1)}
}

// WithInterval sets the limiter interval. Tests use it to check the wait.
func (j *Jupiter) WithInterval(d time.Duration) *Jupiter {
	j.limiter = newLimiter(d, 1)
	return j
}

// JupiterKeyFromEnv reads JUPITER_API_KEY_FILE, then JUPITER_API_KEY.
func JupiterKeyFromEnv() string { return secret("JUPITER_API_KEY") }

// jupiterCredits is the credit cost of a call (developers.jup.ag/docs/portal/plans).
// Tokens v2 search is 10, a category list 5, recent 1, and Price v3 1.
// The docs give no cost for Swap order and execute. The client uses 1.
func jupiterCredits(path string) float64 {
	switch {
	case path == "/tokens/v2/search":
		return 10
	case strings.HasPrefix(path, "/tokens/v2/toporganicscore"), strings.HasPrefix(path, "/tokens/v2/toptraded"),
		strings.HasPrefix(path, "/tokens/v2/toptrending"):
		return 5
	default:
		return 1
	}
}

func (j *Jupiter) do(ctx context.Context, method, path string, q url.Values, body any, out any) (int, []byte, error) {
	u := j.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	tries := 3
	credits := 0.0
	if j.gate != nil {
		if j.gate.noShare {
			return 0, nil, fmt.Errorf("%w: jupiter for %s", ErrNoShare, j.gate.App)
		}
		tries = j.gate.Bucket.Tries
		credits = jupiterCredits(path)
		if err := j.gate.quota.reserve(credits); err != nil {
			return 0, nil, err
		}
	}
	spent := false
	defer func() {
		if j.gate != nil && !spent {
			j.gate.quota.release(credits)
		}
	}()
	var last error
	for attempt := 0; attempt < tries; attempt++ {
		if err := j.limiter.Wait(ctx); err != nil {
			return 0, nil, err
		}
		var reader io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				return 0, nil, err
			}
			reader = strings.NewReader(string(b))
		}
		req, err := http.NewRequestWithContext(ctx, method, u, reader)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", userAgentOr(j.ua))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if j.key != "" {
			req.Header.Set("x-api-key", j.key)
		}
		start := time.Now()
		resp, err := j.http.Do(req)
		if err != nil {
			last = safeErr(u, err)
			if j.gate != nil {
				j.gate.record(ctx, strings.TrimPrefix(path, "/"), "error", 1, 0, time.Since(start))
			}
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if j.gate != nil {
			c := 0.0
			if resp.StatusCode < 300 {
				c, spent = credits, true
			}
			j.gate.quota.add(1, 0)
			j.gate.record(ctx, strings.TrimPrefix(path, "/"), statusLabel(resp.StatusCode), 1, c, time.Since(start))
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("jupiter %s: status %d", path, resp.StatusCode)
			if attempt+1 >= tries {
				break
			}
			wait := time.Duration(attempt+1) * time.Second
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil && secs > 0 && secs <= 60 {
					wait = time.Duration(secs) * time.Second
				}
			}
			if j.noSleep {
				wait = 0
			}
			select {
			case <-ctx.Done():
				return resp.StatusCode, b, ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		if out != nil && resp.StatusCode < 400 {
			if err := json.Unmarshal(b, out); err != nil {
				return resp.StatusCode, b, fmt.Errorf("decode %s: %w", path, err)
			}
		}
		return resp.StatusCode, b, nil
	}
	if last == nil {
		last = errors.New("jupiter: request failed")
	}
	return 0, nil, last
}

// TokenInfo is the part of a Tokens v2 row that the policy reads.
type TokenInfo struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Symbol       string  `json:"symbol"`
	Decimals     int     `json:"decimals"`
	HolderCount  int     `json:"holderCount"`
	Liquidity    float64 `json:"liquidity"`
	OrganicScore float64 `json:"organicScore"`
	USDPrice     float64 `json:"usdPrice"`
	Launchpad    string  `json:"launchpad"`
	BondingCurve float64 `json:"bondingCurve"`
	GraduatedAt  string  `json:"graduatedAt"`
	Audit        struct {
		MintAuthorityDisabled   bool    `json:"mintAuthorityDisabled"`
		FreezeAuthorityDisabled bool    `json:"freezeAuthorityDisabled"`
		TopHoldersPercentage    float64 `json:"topHoldersPercentage"`
		IsSus                   bool    `json:"isSus"`
	} `json:"audit"`
	Raw json.RawMessage `json:"-"`
}

// Token finds a mint through Tokens v2 search. If it finds nothing, it returns (nil, nil).
func (j *Jupiter) Token(ctx context.Context, mint string) (*TokenInfo, error) {
	var rows []json.RawMessage
	status, body, err := j.do(ctx, http.MethodGet, "/tokens/v2/search", url.Values{"query": {mint}}, nil, &rows)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("jupiter tokens: status %d: %s", status, trim(body))
	}
	for _, raw := range rows {
		var t TokenInfo
		if err := json.Unmarshal(raw, &t); err != nil {
			continue
		}
		if t.ID == mint {
			t.Raw = raw
			return &t, nil
		}
	}
	return nil, nil
}

// OrderRequest is a Swap v2 order.
// When Taker is empty, the reply is a quote.
// When Taker is the wallet, the reply is a quote and an unsigned transaction.
type OrderRequest struct {
	InputMint   string
	OutputMint  string
	Amount      uint64
	Taker       string
	SlippageBps int
}

// Order is the Swap v2 order reply.
type Order struct {
	RequestID            string `json:"requestId"`
	Transaction          string `json:"transaction"`
	InAmount             string `json:"inAmount"`
	OutAmount            string `json:"outAmount"`
	OtherAmountThreshold string `json:"otherAmountThreshold"`
	SwapMode             string `json:"swapMode"`
	SlippageBps          int    `json:"slippageBps"`
	PriceImpactPct       string `json:"priceImpactPct"`
	InputMint            string `json:"inputMint"`
	OutputMint           string `json:"outputMint"`
	Router               string `json:"router"`
	ErrorCode            int    `json:"errorCode"`
	ErrorMessage         string `json:"errorMessage"`
	RoutePlan            []struct {
		SwapInfo struct {
			Label      string `json:"label"`
			AmmKey     string `json:"ammKey"`
			InputMint  string `json:"inputMint"`
			OutputMint string `json:"outputMint"`
			InAmount   string `json:"inAmount"`
			OutAmount  string `json:"outAmount"`
		} `json:"swapInfo"`
		// Percent is the share of the input for the leg.
		// A split route sends fractions (10.31, 89.69), so it is a float.
		Percent float64 `json:"percent"`
		Bps     int     `json:"bps"`
	} `json:"routePlan"`

	// The fee fields of the v2 reply (developers.jup.ag).
	// FeeBps is Jupiter's platform fee.
	// In live replies, outAmount is the route output minus exactly FeeBps.
	// This is true for routed and pump-curve replies, on both sides.
	// Thus the fee is inside outAmount. FeeInsideOut checks this for each reply.
	// PriceImpactPP is priceImpact in percentage points. priceImpactPct is deprecated.
	FeeBps                    int          `json:"feeBps"`
	FeeMint                   string       `json:"feeMint"`
	PlatformFee               *PlatformFee `json:"platformFee"`
	PriceImpactPP             *float64     `json:"priceImpact"`
	Mode                      string       `json:"mode"`
	SwapType                  string       `json:"swapType"`
	PrioritizationFeeLamports int64        `json:"prioritizationFeeLamports"`
	SignatureFeeLamports      int64        `json:"signatureFeeLamports"`
	RentFeeLamports           int64        `json:"rentFeeLamports"`
	TotalTime                 int          `json:"totalTime"` // ms, server side

	Raw json.RawMessage `json:"-"`
}

// PlatformFee is the platformFee object of the order.
type PlatformFee struct {
	FeeBps  int    `json:"feeBps"`
	FeeMint string `json:"feeMint"`
	Amount  string `json:"amount,omitempty"`
}

// RouteOutAmount adds the outAmount of the route legs into the output mint of the order.
// This is the venue payout before Jupiter's platform fee.
// It is 0 when the reply has no legs.
func (o *Order) RouteOutAmount() uint64 {
	var n uint64
	for _, r := range o.RoutePlan {
		if r.SwapInfo.OutputMint == o.OutputMint {
			v, _ := strconv.ParseUint(r.SwapInfo.OutAmount, 10, 64)
			n += v
		}
	}
	return n
}

// FeeInsideOut reports if outAmount already excludes the platform fee.
// This is true when the route output minus FeeBps equals outAmount, within tolBps.
// known is false when the reply has no fee or no legs to compare.
func (o *Order) FeeInsideOut(tolBps float64) (inside, known bool) {
	route, out := o.RouteOutAmount(), o.OutAmountU64()
	if o.FeeBps <= 0 || route == 0 || out == 0 {
		return false, false
	}
	want := float64(route) * (1 - float64(o.FeeBps)/10_000)
	gap := (float64(out) - want) / float64(route) * 10_000
	if gap < 0 {
		gap = -gap
	}
	if gap <= tolBps {
		return true, true
	}
	if out == route {
		return false, true
	}
	return false, false
}

func (o *Order) InAmountU64() uint64  { v, _ := strconv.ParseUint(o.InAmount, 10, 64); return v }
func (o *Order) OutAmountU64() uint64 { v, _ := strconv.ParseUint(o.OutAmount, 10, 64); return v }
func (o *Order) ThresholdU64() uint64 {
	v, _ := strconv.ParseUint(o.OtherAmountThreshold, 10, 64)
	return v
}
func (o *Order) PriceImpact() float64 { v, _ := strconv.ParseFloat(o.PriceImpactPct, 64); return v }

// RouteLabel joins the venue labels of the route.
func (o *Order) RouteLabel() string {
	var parts []string
	for _, r := range o.RoutePlan {
		if r.SwapInfo.Label != "" {
			parts = append(parts, r.SwapInfo.Label)
		}
	}
	return strings.Join(parts, " > ")
}

// Order requests a Swap v2 order. ErrNoRoute wraps a reply with no route.
func (j *Jupiter) Order(ctx context.Context, req OrderRequest) (*Order, error) {
	q := url.Values{
		"inputMint":  {req.InputMint},
		"outputMint": {req.OutputMint},
		"amount":     {strconv.FormatUint(req.Amount, 10)},
	}
	if req.Taker != "" {
		q.Set("taker", req.Taker)
	}
	if req.SlippageBps > 0 {
		q.Set("slippageBps", strconv.Itoa(req.SlippageBps))
	}
	var out Order
	status, body, err := j.do(ctx, http.MethodGet, "/swap/v2/order", q, nil, &out)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		if strings.Contains(strings.ToLower(string(body)), "route") {
			return nil, fmt.Errorf("%w: %s", ErrNoRoute, trim(body))
		}
		return nil, fmt.Errorf("jupiter order: status %d: %s", status, trim(body))
	}
	if out.ErrorMessage != "" || out.OutAmount == "" || out.OutAmountU64() == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoRoute, orText(out.ErrorMessage, "empty quote"))
	}
	out.Raw = body
	return &out, nil
}

// ExecuteResult is the Swap v2 execute reply. Status is Success or Failed.
// For a Failed reply with partial state, check again with the balance change.
type ExecuteResult struct {
	Status             string `json:"status"`
	Signature          string `json:"signature"`
	Slot               string `json:"slot"`
	Code               int    `json:"code"`
	Error              string `json:"error"`
	InputAmountResult  string `json:"inputAmountResult"`
	OutputAmountResult string `json:"outputAmountResult"`
	Raw                json.RawMessage
}

// Execute sends a signed order. Jupiter lands and confirms it.
func (j *Jupiter) Execute(ctx context.Context, signedTxBase64, requestID string) (*ExecuteResult, error) {
	var out ExecuteResult
	status, body, err := j.do(ctx, http.MethodPost, "/swap/v2/execute", nil,
		map[string]string{"signedTransaction": signedTxBase64, "requestId": requestID}, &out)
	if err != nil {
		return nil, err
	}
	out.Raw = body
	if status >= 400 {
		return &out, fmt.Errorf("jupiter execute: status %d: %s", status, trim(body))
	}
	return &out, nil
}

// Price is one Price v3 entry.
type Price struct {
	USDPrice       float64 `json:"usdPrice"`
	BlockID        int64   `json:"blockId"`
	Decimals       int     `json:"decimals"`
	Liquidity      float64 `json:"liquidity"`
	PriceChange24h float64 `json:"priceChange24h"` // percent; the mood row's cross check
	CreatedAt      string  `json:"createdAt"`
}

// Prices gets up to 50 mints in one call.
// Price v3 leaves out a mint that has no reliable price.
// Thus a missing key means no price. It never means zero.
func (j *Jupiter) Prices(ctx context.Context, mints []string) (map[string]Price, error) {
	if len(mints) == 0 {
		return map[string]Price{}, nil
	}
	if len(mints) > 50 {
		return nil, errors.New("jupiter prices: at most 50 ids")
	}
	out := map[string]Price{}
	status, body, err := j.do(ctx, http.MethodGet, "/price/v3", url.Values{"ids": {strings.Join(mints, ",")}}, nil, &out)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("jupiter prices: status %d: %s", status, trim(body))
	}
	return out, nil
}

func trim(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func orText(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// JupStats is one window of a Tokens v2 row (stats5m, stats1h, stats6h, stats24h).
// Pointers are nil when the field is missing.
// The desk stores null for a missing field, never zero.
type JupStats struct {
	PriceChange       *float64 `json:"priceChange"`
	HolderChange      *float64 `json:"holderChange"`
	LiquidityChange   *float64 `json:"liquidityChange"`
	VolumeChange      *float64 `json:"volumeChange"`
	BuyVolume         *float64 `json:"buyVolume"`
	SellVolume        *float64 `json:"sellVolume"`
	BuyOrganicVolume  *float64 `json:"buyOrganicVolume"`
	SellOrganicVolume *float64 `json:"sellOrganicVolume"`
	NumBuys           *int64   `json:"numBuys"`
	NumSells          *int64   `json:"numSells"`
	NumTraders        *int64   `json:"numTraders"` // unique across the two sides; not a count of unique buyers or sellers
	NumNetBuyers      *int64   `json:"numNetBuyers"`
	NumOrganicBuyers  *int64   `json:"numOrganicBuyers"`
}

// VolumeUSD is buyVolume plus sellVolume. It is nil unless both are present.
func (s *JupStats) VolumeUSD() *float64 {
	if s == nil || s.BuyVolume == nil || s.SellVolume == nil {
		return nil
	}
	v := *s.BuyVolume + *s.SellVolume
	return &v
}

// JupAudit is the audit block of a row. The percentages are 0 to 100.
type JupAudit struct {
	MintAuthorityDisabled   *bool    `json:"mintAuthorityDisabled"`
	FreezeAuthorityDisabled *bool    `json:"freezeAuthorityDisabled"`
	TopHoldersPercentage    *float64 `json:"topHoldersPercentage"` // can include pools, so it is not top10_share_ex_pools
	DevBalancePercentage    *float64 `json:"devBalancePercentage"`
	DevMints                *int64   `json:"devMints"`
	IsSus                   *bool    `json:"isSus"`
}

// DevShare is devBalancePercentage as a fraction (divided by 100), or nil.
func (a *JupAudit) DevShare() *float64 {
	if a == nil || a.DevBalancePercentage == nil {
		return nil
	}
	v := *a.DevBalancePercentage / 100
	return &v
}

// JupToken is a full Tokens v2 row. The desk uses it as its main market and activity data.
// Raw is the row as received.
type JupToken struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Symbol            string   `json:"symbol"`
	Icon              string   `json:"icon"`
	Decimals          int      `json:"decimals"`
	TokenProgram      string   `json:"tokenProgram"`
	Dev               string   `json:"dev"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
	PriceBlockID      *int64   `json:"priceBlockId"` // a slot
	USDPrice          *float64 `json:"usdPrice"`
	MCap              *float64 `json:"mcap"`
	FDV               *float64 `json:"fdv"`
	Liquidity         *float64 `json:"liquidity"`
	HolderCount       *int64   `json:"holderCount"`
	CircSupply        *float64 `json:"circSupply"`
	TotalSupply       *float64 `json:"totalSupply"`
	OrganicScore      *float64 `json:"organicScore"`
	OrganicScoreLabel string   `json:"organicScoreLabel"`
	IsVerified        *bool    `json:"isVerified"`
	Launchpad         string   `json:"launchpad"`
	BondingCurve      *float64 `json:"bondingCurve"`
	GraduatedPool     string   `json:"graduatedPool"`
	GraduatedAt       string   `json:"graduatedAt"`
	Tags              []string `json:"tags"`
	FirstPool         *struct {
		ID        string `json:"id"`
		CreatedAt string `json:"createdAt"`
	} `json:"firstPool"`
	Stats5m  *JupStats       `json:"stats5m"`
	Stats1h  *JupStats       `json:"stats1h"`
	Stats6h  *JupStats       `json:"stats6h"`
	Stats24h *JupStats       `json:"stats24h"`
	Audit    *JupAudit       `json:"audit"`
	Raw      json.RawMessage `json:"-"`
}

// ObservedAt parses updatedAt (RFC 3339 with nanoseconds). It is zero if updatedAt is missing.
func (t *JupToken) ObservedAt() time.Time {
	v, err := time.Parse(time.RFC3339Nano, t.UpdatedAt)
	if err != nil {
		return time.Time{}
	}
	return v.UTC()
}

// JupiterSearchMax is the maximum number of mints in one Tokens v2 search.
const JupiterSearchMax = 100

// SearchTokens reads up to 100 mints in one Tokens v2 search (10 credits).
// The reply holds only the requested mints that Jupiter knows. The map key is the mint.
// A search also matches names and symbols, so the client drops rows for other mints.
func (j *Jupiter) SearchTokens(ctx context.Context, mints []string) (map[string]*JupToken, *Resp, error) {
	if len(mints) == 0 {
		return map[string]*JupToken{}, nil, nil
	}
	if len(mints) > JupiterSearchMax {
		return nil, nil, fmt.Errorf("jupiter search: at most %d mints, got %d", JupiterSearchMax, len(mints))
	}
	var rows []json.RawMessage
	q := url.Values{"query": {strings.Join(mints, ",")}}
	status, body, err := j.do(ctx, http.MethodGet, "/tokens/v2/search", q, nil, &rows)
	if err != nil {
		return nil, nil, err
	}
	if status >= 400 {
		return nil, nil, &StatusError{Vendor: VendorJupiter, Endpoint: "tokens/v2/search", Status: status, Body: RedactText(trim(body))}
	}
	asked := make(map[string]bool, len(mints))
	for _, m := range mints {
		asked[m] = true
	}
	out := make(map[string]*JupToken, len(rows))
	for _, raw := range rows {
		var t JupToken
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, nil, fmt.Errorf("decode tokens/v2/search row: %w", err)
		}
		if !asked[t.ID] {
			continue
		}
		t.Raw = raw
		out[t.ID] = &t
	}
	sum := sha256Hex(body)
	return out, &Resp{URL: SafeURL(j.base + "/tokens/v2/search?" + q.Encode()), Status: status, Body: body, Hash: sum, FetchedAt: time.Now().UTC()}, nil
}

// Jupiter's token list categories (Tokens v2, 5 credits a call).
const (
	JupTopTrending     = "toptrending"
	JupTopOrganicScore = "toporganicscore"
	JupTopTraded       = "toptraded"
)

// JupiterCategoryMax is the maximum number of rows that the desk asks for in a category list.
const JupiterCategoryMax = 100

// Category reads one Tokens v2 category list (toptrending, toporganicscore or toptraded).
// interval is 5m, 1h, 6h or 24h. limit is the maximum number of rows, up to 100.
// Jupiter leaves out the usual high-volume tokens (SOL, USDC).
func (j *Jupiter) Category(ctx context.Context, category, interval string, limit int) ([]*JupToken, *Resp, error) {
	switch category {
	case JupTopTrending, JupTopOrganicScore, JupTopTraded:
	default:
		return nil, nil, fmt.Errorf("jupiter category: unknown %q", category)
	}
	switch interval {
	case "5m", "1h", "6h", "24h":
	default:
		return nil, nil, fmt.Errorf("jupiter category: unknown interval %q", interval)
	}
	if limit <= 0 || limit > JupiterCategoryMax {
		limit = JupiterCategoryMax
	}
	var rows []json.RawMessage
	path := "/tokens/v2/" + category + "/" + interval
	q := url.Values{"limit": {strconv.Itoa(limit)}}
	status, body, err := j.do(ctx, http.MethodGet, path, q, nil, &rows)
	if err != nil {
		return nil, nil, err
	}
	if status >= 400 {
		return nil, nil, &StatusError{Vendor: VendorJupiter, Endpoint: "tokens/v2/" + category, Status: status, Body: RedactText(trim(body))}
	}
	out := make([]*JupToken, 0, len(rows))
	for _, raw := range rows {
		var t JupToken
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, nil, fmt.Errorf("decode tokens/v2/%s row: %w", category, err)
		}
		if t.ID == "" {
			continue
		}
		t.Raw = raw
		out = append(out, &t)
	}
	return out, &Resp{URL: SafeURL(j.base + path + "?" + q.Encode()), Status: status, Body: body, Hash: sha256Hex(body), FetchedAt: time.Now().UTC()}, nil
}
