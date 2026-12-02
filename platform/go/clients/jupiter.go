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

// Jupiter is the client for api.jup.ag: Tokens v2 (audit fields, organic
// score, holders, liquidity), Swap v2 order (a quote, and a transaction when
// a taker is given) and Price v3. One key serves every plan; the free key
// allows one request a second, so the client holds its own limiter with no
// burst. It does not go through Client.Do on purpose: Do memoises GETs for
// the life of a gate run, and a quote or a price must never be served from a
// memo.
type Jupiter struct {
	http    *http.Client
	base    string
	key     string
	limiter *limiter
	// gate is set when the client comes from NewVendors: the app's share of
	// the plan rate, the credit count and the meter. A client from NewJupiter
	// keeps its own limiter and meters nothing, as before.
	gate    *Gate
	noSleep bool
	ua      string // VendorOptions.UserAgent; "" uses the package UserAgent
}

const (
	JupiterBase = "https://api.jup.ag"
	// SOLMint is wrapped SOL, the input of every buy and the output of every sell.
	SOLMint = "So11111111111111111111111111111111111111112"
)

// ErrNoRoute is returned when the order endpoint finds no route at the size.
var ErrNoRoute = errors.New("jupiter: no route")

// NewJupiter makes a client. An empty key still works at the public limit.
func NewJupiter(key string) *Jupiter {
	lim := researchJupiterLimiter() // JUPITER_SHARED_BUDGET=1: one limiter at the research share (jupiter_shared.go)
	if lim == nil {
		lim = newLimiter(time.Second, 1)
	}
	return &Jupiter{http: &http.Client{Timeout: 15 * time.Second}, base: JupiterBase, key: key, limiter: lim}
}

// NewTestJupiter points the client at a test server with no limiter wait.
func NewTestJupiter(base, key string) *Jupiter {
	return &Jupiter{http: &http.Client{}, base: base, key: key, limiter: newLimiter(0, 1)}
}

// WithInterval sets the limiter interval; tests use it to prove the wait.
func (j *Jupiter) WithInterval(d time.Duration) *Jupiter {
	j.limiter = newLimiter(d, 1)
	return j
}

// JupiterKeyFromEnv reads JUPITER_API_KEY_FILE, then JUPITER_API_KEY.
func JupiterKeyFromEnv() string { return secret("JUPITER_API_KEY") }

// jupiterCredits is a call's credit cost (developers.jup.ag/docs/portal/plans,
// 8 Nov 2026): Tokens v2 search 10, a category list 5, recent 1, Price v3 1.
// Swap order and execute are not listed per call; 1 is assumed (U).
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

// TokenInfo is the part of a Tokens v2 row the policy reads.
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

// Token looks a mint up through Tokens v2 search. A miss is (nil, nil).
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

// OrderRequest is a Swap v2 order: a quote when Taker is empty, a quote and
// an unsigned transaction when Taker is the wallet.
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
		// Percent is the leg's share of the input; a split route sends
		// fractions (10.31, 89.69, seen 9 Nov 2026), so it is a float.
		Percent float64 `json:"percent"`
		Bps     int     `json:"bps"`
	} `json:"routePlan"`

	// The fee fields of the v2 reply (developers.jup.ag, 8 Nov 2026). FeeBps
	// is Jupiter's platform fee; live replies of 8 Nov 2026 (routed and
	// pump curve, both sides) carried outAmount equal to the route's output
	// less exactly FeeBps, so the fee is inside outAmount (FeeInsideOut
	// checks it per reply). PriceImpactPP is priceImpact in percentage
	// points; priceImpactPct is deprecated.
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

// PlatformFee is the order's platformFee object.
type PlatformFee struct {
	FeeBps  int    `json:"feeBps"`
	FeeMint string `json:"feeMint"`
	Amount  string `json:"amount,omitempty"`
}

// RouteOutAmount sums the route legs' outAmount into the order's output
// mint: what the venues paid out before Jupiter's platform fee. 0 when the
// reply has no legs.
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

// FeeInsideOut reports whether outAmount already has the platform fee taken
// out: the route's output less FeeBps equals outAmount within tolBps. known
// is false when the reply has no fee or no legs to compare.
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

// RouteLabel joins the route's venue labels.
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

// ExecuteResult is the Swap v2 execute reply. Status is Success or Failed;
// a Failed reply with partial state must be re-checked by balance delta.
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

// Execute sends a signed order; Jupiter lands and confirms it.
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

// Prices fetches up to 50 mints in one call. Price v3 leaves out a mint it
// has no reliable price for, so a missing key means no price, never zero.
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

// JupStats is one window of a Tokens v2 row (stats5m, stats1h, stats6h,
// stats24h). Pointers are nil when the field was absent: the desk stores
// null for a field not read, never zero.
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
	NumTraders        *int64   `json:"numTraders"` // unique across both sides: never a unique buyer or seller count
	NumNetBuyers      *int64   `json:"numNetBuyers"`
	NumOrganicBuyers  *int64   `json:"numOrganicBuyers"`
}

// VolumeUSD is buyVolume plus sellVolume (brief 6.1), nil unless both are present.
func (s *JupStats) VolumeUSD() *float64 {
	if s == nil || s.BuyVolume == nil || s.SellVolume == nil {
		return nil
	}
	v := *s.BuyVolume + *s.SellVolume
	return &v
}

// JupAudit is a row's audit block. The percentages are 0 to 100.
type JupAudit struct {
	MintAuthorityDisabled   *bool    `json:"mintAuthorityDisabled"`
	FreezeAuthorityDisabled *bool    `json:"freezeAuthorityDisabled"`
	TopHoldersPercentage    *float64 `json:"topHoldersPercentage"` // pools may be included: never top10_share_ex_pools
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

// JupToken is a full Tokens v2 row, the desk's primary market and activity
// read (brief 6.1). Raw is the row as received.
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
	PriceBlockID      *int64   `json:"priceBlockId"` // a slot (brief 6.1)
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

// ObservedAt parses updatedAt (RFC 3339 with nanoseconds); zero if absent.
func (t *JupToken) ObservedAt() time.Time {
	v, err := time.Parse(time.RFC3339Nano, t.UpdatedAt)
	if err != nil {
		return time.Time{}
	}
	return v.UTC()
}

// JupiterSearchMax is the most mints one Tokens v2 search takes.
const JupiterSearchMax = 100

// SearchTokens reads up to 100 mints in one Tokens v2 search (10 credits).
// The reply holds only the asked mints that Jupiter knows, keyed here by
// mint; a search also matches names and symbols, so rows for other mints
// are dropped.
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

// JupiterCategoryMax is the most rows the desk asks a category list for.
const JupiterCategoryMax = 100

// Category reads one Tokens v2 category list (toptrending, toporganicscore
// or toptraded) over interval (5m, 1h, 6h or 24h), up to limit rows (at
// most 100). Jupiter leaves out the generic high volume tokens (SOL, USDC).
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
