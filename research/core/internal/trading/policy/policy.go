// Package policy is the trading policy: a pure function from inputs to a
// decision, registered by version string. It reads no clock, no network and
// no database; the promoter builds Inputs and the trader never calls it. Every
// decision carries its reasons, the result of every gate and the score
// components it used, so the authorization row is a complete record of why.
//
// Hard gates fail first, in this order: halt, mode, caps, report age, score,
// confidence, direction, authorities, top holders, suspicious flag, organic
// score, holders, liquidity, price impact. Size is the lesser of the maximum
// position and a curve of score and confidence, clipped so the exposure cap,
// the daily loss cap and the wallet balance hold, and halved once when the
// quote's price impact exceeds the soft cap. A size below the minimum
// position after clipping is a no.
package policy

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Modes a policy version can be in. Inserting a version always sets paper.
const (
	ModePaper = "paper"
	ModeLive  = "live"
)

// Decisions an authorization row can carry.
const (
	DecisionPromote = "promote"
	DecisionNo      = "no"
	DecisionVeto    = "veto"
)

// Params are the parameters of one policy version, stored as JSON on the
// policy_versions row. Changing any of them is a new version.
type Params struct {
	MaxPositionSOL     float64   `json:"max_position_sol"`
	MinPositionSOL     float64   `json:"min_position_sol"`
	MaxExposureSOL     float64   `json:"max_exposure_sol"`
	DailyLossSOL       float64   `json:"daily_loss_sol"`
	MaxOpenPositions   int       `json:"max_open_positions"`
	MinScore           float64   `json:"min_score"`
	MinConfidence      float64   `json:"min_confidence"`
	MaxPriceImpactPct  float64   `json:"max_price_impact_pct"`
	HardPriceImpactPct float64   `json:"hard_price_impact_pct"`
	MinLiquiditySOL    float64   `json:"min_liquidity_sol"`
	MaxReportAgeHours  float64   `json:"max_report_age_hours"`
	MaxTopHolderPct    float64   `json:"max_top_holder_pct"`
	MinHolders         int       `json:"min_holders"`
	MinOrganicScore    float64   `json:"min_organic_score"`
	SlippageBps        int       `json:"slippage_bps"`
	WalletReserveSOL   float64   `json:"wallet_reserve_sol"`
	SizeCurve          SizeCurve `json:"size_curve"`
}

// SizeCurve maps score and confidence to a fraction of the maximum position.
// Both terms rise linearly from their minimum (the policy's min score and
// min confidence) to their "full" value, the product is raised to Exponent,
// and the fraction is Floor plus (1 minus Floor) times that. Floor is the
// fraction at the minimum score and confidence; the curve reaches 1 at
// ScoreFull and ConfidenceFull together.
type SizeCurve struct {
	Floor          float64 `json:"floor"`
	ScoreFull      float64 `json:"score_full"`
	ConfidenceFull float64 `json:"confidence_full"`
	Exponent       float64 `json:"exponent"`
}

// DefaultParams are the first version's parameters: 0.1 SOL is the maximum
// position, slippage 100 bps, a top holder at most 25% and liquidity at
// least 10 SOL are the gates, plus the exposure and daily caps.
func DefaultParams() Params {
	return Params{
		MaxPositionSOL:     0.1,
		MinPositionSOL:     0.01,
		MaxExposureSOL:     0.5,
		DailyLossSOL:       0.2,
		MaxOpenPositions:   5,
		MinScore:           55,
		MinConfidence:      0.5,
		MaxPriceImpactPct:  1.0,
		HardPriceImpactPct: 3.0,
		MinLiquiditySOL:    10,
		MaxReportAgeHours:  48,
		MaxTopHolderPct:    25,
		MinHolders:         200,
		MinOrganicScore:    30,
		SlippageBps:        100,
		WalletReserveSOL:   0.02,
		SizeCurve:          SizeCurve{Floor: 0.25, ScoreFull: 85, ConfidenceFull: 0.9, Exponent: 1},
	}
}

// Report is the scored report the decision is about.
type Report struct {
	ID           string             `json:"id"`
	ScoreTotal   float64            `json:"score_total"`
	Components   map[string]float64 `json:"components"`
	Confidence   float64            `json:"confidence"`
	RiskCount    int                `json:"risk_count"`
	UnknownCount int                `json:"unknown_count"`
	Direction    string             `json:"direction"`
	CreatedAt    time.Time          `json:"created_at"`
}

// Subject is the thing traded.
type Subject struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Chain string `json:"chain"`
	Mint  string `json:"mint"`
	Name  string `json:"name"`
}

// Token is what Jupiter Tokens v2 says about the mint. Known is false when
// the lookup returned nothing, which fails every token gate.
type Token struct {
	Known                   bool    `json:"known"`
	MintAuthorityDisabled   bool    `json:"mint_authority_disabled"`
	FreezeAuthorityDisabled bool    `json:"freeze_authority_disabled"`
	Suspicious              bool    `json:"suspicious"`
	TopHoldersPct           float64 `json:"top_holders_pct"`
	OrganicScore            float64 `json:"organic_score"`
	Holders                 int     `json:"holders"`
	LiquidityUSD            float64 `json:"liquidity_usd"`
	SOLPriceUSD             float64 `json:"sol_price_usd"`
	Decimals                int     `json:"decimals"`
}

// Quote is the Swap v2 order quote at the intended size, or nil when there
// was no route.
type Quote struct {
	InAmountLamports uint64  `json:"in_amount_lamports"`
	OutAmount        uint64  `json:"out_amount"`
	PriceImpactPct   float64 `json:"price_impact_pct"`
	SlippageBps      int     `json:"slippage_bps"`
	RequestID        string  `json:"request_id"`
	Route            string  `json:"route"`
}

// Book is the state of the account the decision adds to.
type Book struct {
	OpenPositions    int     `json:"open_positions"`
	ExposureSOL      float64 `json:"exposure_sol"`
	RealisedTodaySOL float64 `json:"realised_today_sol"`
	WalletSOL        float64 `json:"wallet_sol"`
	WalletKnown      bool    `json:"wallet_known"`
	HasOpenPosition  bool    `json:"has_open_position"`
}

// Inputs is everything a policy function may read.
type Inputs struct {
	Report  Report    `json:"report"`
	Subject Subject   `json:"subject"`
	Token   Token     `json:"token"`
	Quote   *Quote    `json:"quote"`
	Book    Book      `json:"book"`
	Params  Params    `json:"params"`
	Mode    string    `json:"mode"`
	Halt    bool      `json:"halt"`
	Manual  bool      `json:"manual"`
	Now     time.Time `json:"now"`
}

// GateResult is one gate's verdict. Overridden marks a soft gate a manual
// promote may pass despite a failure; it is still recorded.
type GateResult struct {
	Name       string `json:"name"`
	Passed     bool   `json:"passed"`
	Overridden bool   `json:"overridden,omitempty"`
	Detail     string `json:"detail"`
}

// Decision is the policy output.
type Decision struct {
	Version    string             `json:"version"`
	Decision   string             `json:"decision"`
	SizeSOL    float64            `json:"size_sol"`
	Halved     bool               `json:"halved"`
	Reasons    []string           `json:"reasons"`
	Gates      []GateResult       `json:"gates"`
	Components map[string]float64 `json:"components"`
}

// Promote reports whether the decision opens a position.
func (d Decision) Promote() bool { return d.Decision == DecisionPromote }

// Func is a policy version: pure, deterministic, no side effects.
type Func func(Inputs) Decision

var (
	mu       sync.RWMutex
	registry = map[string]Func{}
)

// Register adds a version. Registering the same version twice panics, so a
// version's behaviour cannot be changed under a live row.
func Register(version string, fn Func) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[version]; dup {
		panic(fmt.Sprintf("policy: version %q registered twice", version))
	}
	registry[version] = fn
}

// Get returns the function for a version.
func Get(version string) (Func, bool) {
	mu.RLock()
	defer mu.RUnlock()
	fn, ok := registry[version]
	return fn, ok
}

// Versions lists the registered versions, sorted.
func Versions() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(registry))
	for v := range registry {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Latest is the version the promoter seeds when no policy row exists.
const Latest = "v1"
