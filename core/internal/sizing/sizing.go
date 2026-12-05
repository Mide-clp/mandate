// Package sizing computes the size of any trade from arithmetic on pool
// depth, never from the AI (F7). For a breached clause it returns up to
// three plans to sell the over-weight token for a stablecoin, each inside
// fixed caps: at most 2% of the pool's depth, at most 10% of its 24-hour
// volume, and at most the cap per proposal. When the full fix does not fit,
// the largest plan that does says which step of how many it is and what the
// clause would read afterwards; when nothing fits, the result is "no plan"
// with the reason.
//
// New for Mandate (no harness source). Price impact is estimated from
// constant-product reserves (x · y = k).
package sizing

import (
	"fmt"
	"math"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
)

// Default caps.
const (
	DefaultMaxPoolShare   = 0.02
	DefaultMaxVolumeShare = 0.10
	// DefaultMinUSD is the smallest trade worth proposing.
	DefaultMinUSD = 100.0
)

// Caps bound every plan.
type Caps struct {
	MaxPoolShare   float64 // of pool depth (USD); default 0.02
	MaxVolumeShare float64 // of 24-hour volume; default 0.10
	MaxUSD         float64 // per proposal; required, a zero cap means no plan fits
	MinUSD         float64 // smallest trade; default 100
}

// Asset is one side of the trade.
type Asset struct {
	Mint     string
	Symbol   string
	PriceUSD float64
	// ValueUSD is what the vault holds of it (the sell side).
	ValueUSD float64
	FactIDs  []int64
}

// Pool is the pool the trade would go through.
type Pool struct {
	Address string
	// ReserveSell and ReserveBuy are the pool's reserves in token units of
	// the sell and buy tokens. When either is zero, each side is taken as
	// half of DepthUSD.
	ReserveSell  float64
	ReserveBuy   float64
	DepthUSD     float64
	Volume24hUSD float64
	// FeeRate is the pool's fee as a fraction (0.0025).
	FeeRate float64
	FactIDs []int64
}

// Input is a breached clause and what the trade can use.
type Input struct {
	Metric    string // largest_position_share or runway_months
	Op        string
	Threshold float64
	Sell      Asset
	Buy       Asset // a stablecoin the policy names
	// TotalUSD is the priced vault; StableUSD the stablecoins in it;
	// MonthlyBurnUSD the declared spend (runway only).
	TotalUSD       float64
	StableUSD      float64
	MonthlyBurnUSD float64
	Pool           Pool
	Caps           Caps
}

// Plan is one sized trade.
type Plan struct {
	Label string `json:"label"` // A, B, C: an id, never shown
	// Name is how a person names the plan: "Full sale", "Largest sale
	// allowed", "Half of that".
	Name           string   `json:"name"`
	Kind           string   `json:"kind"` // swap
	SellMint       string   `json:"sell_mint"`
	SellSymbol     string   `json:"sell_symbol"`
	BuyMint        string   `json:"buy_mint"`
	BuySymbol      string   `json:"buy_symbol"`
	SellAmount     float64  `json:"sell_amount"`
	SellUSD        float64  `json:"sell_usd"`
	ExpectedOut    float64  `json:"expected_out"`
	ExpectedOutUSD float64  `json:"expected_out_usd"`
	Pool           string   `json:"pool"`
	PoolShare      float64  `json:"pool_share"`
	VolumeShare    float64  `json:"volume_share"`
	PriceImpactPct float64  `json:"price_impact_pct"`
	Step           int      `json:"step"`
	Steps          int      `json:"steps"`
	RestoresLine   bool     `json:"restores_line"`
	ReadingAfter   *float64 `json:"reading_after"`
	WithinCaps     bool     `json:"within_caps"`
	RefusedReason  string   `json:"refused_reason,omitempty"`
	FactIDs        []int64  `json:"fact_ids"`
	Sentence       string   `json:"sentence"`
}

// Result is the sizer's answer for one clause.
type Result struct {
	Plans []Plan `json:"plans"`
	// NoPlan is true when no plan fits; Reason says why.
	NoPlan bool   `json:"no_plan"`
	Reason string `json:"reason,omitempty"`
	// FullUSD is what the full fix would sell; CapUSD the largest that fits.
	FullUSD  float64 `json:"full_usd"`
	CapUSD   float64 `json:"cap_usd"`
	CapLimit string  `json:"cap_limit"` // which cap binds
	Sentence string  `json:"sentence"`
}

func (c Caps) withDefaults() Caps {
	if c.MaxPoolShare <= 0 {
		c.MaxPoolShare = DefaultMaxPoolShare
	}
	if c.MaxVolumeShare <= 0 {
		c.MaxVolumeShare = DefaultMaxVolumeShare
	}
	if c.MinUSD <= 0 {
		c.MinUSD = DefaultMinUSD
	}
	return c
}

// Impact is the constant-product swap of dx sell tokens: the buy tokens out
// and the price impact in percent against the pool's spot price.
func Impact(p Pool, sellPrice, buyPrice, dx float64) (out, impactPct float64) {
	x, y := p.ReserveSell, p.ReserveBuy
	if x <= 0 || y <= 0 {
		if sellPrice <= 0 || buyPrice <= 0 || p.DepthUSD <= 0 {
			return 0, 100
		}
		x, y = p.DepthUSD/2/sellPrice, p.DepthUSD/2/buyPrice
	}
	if dx <= 0 {
		return 0, 0
	}
	in := dx * (1 - p.FeeRate)
	out = y * in / (x + in)
	spot := y / x
	impactPct = (1 - (out/dx)/spot) * 100
	return out, impactPct
}

// PriceMove is how far, in percent, selling dx sell tokens through the
// pool moves the pool's price of the sell token (constant product: the
// price after is (x / (x + dx))² of the price before). With no reserves,
// each side is half the pool's depth at sellPrice. ok is false when the
// pool's depth is not known.
func PriceMove(p Pool, sellPrice, dx float64) (pct float64, ok bool) {
	x := p.ReserveSell
	if x <= 0 {
		if sellPrice <= 0 || p.DepthUSD <= 0 {
			return 0, false
		}
		x = p.DepthUSD / 2 / sellPrice
	}
	if dx <= 0 {
		return 0, true
	}
	in := dx * (1 - p.FeeRate)
	r := x / (x + in)
	return (1 - r*r) * 100, true
}

type sim struct {
	sellUSD, sellAmt, out, outUSD, impact, after float64
}

func (in Input) simulate(sellUSD float64) sim {
	s := sim{sellUSD: sellUSD, sellAmt: sellUSD / in.Sell.PriceUSD}
	s.out, s.impact = Impact(in.Pool, in.Sell.PriceUSD, in.Buy.PriceUSD, s.sellAmt)
	s.outUSD = s.out * in.Buy.PriceUSD
	switch in.Metric {
	case "largest_position_share":
		total := in.TotalUSD - sellUSD + s.outUSD
		if total > 0 {
			s.after = (in.Sell.ValueUSD - sellUSD) / total
		}
	case "runway_months":
		s.after = (in.StableUSD + s.outUSD) / in.MonthlyBurnUSD
	}
	return s
}

func (in Input) reading() float64 {
	switch in.Metric {
	case "largest_position_share":
		return in.Sell.ValueUSD / in.TotalUSD
	case "runway_months":
		return in.StableUSD / in.MonthlyBurnUSD
	}
	return 0
}

func (in Input) restores(after float64) bool {
	ok, _ := reading.Holds(in.Op, after, in.Threshold)
	return ok
}

// full finds the smallest sale that brings the clause back inside its limit,
// by bisection over the holding. ok is false when selling all of it would
// not.
func (in Input) full() (float64, bool) {
	hi := in.Sell.ValueUSD
	if !in.restores(in.simulate(hi).after) {
		return hi, false
	}
	lo := 0.0
	for range 80 {
		mid := (lo + hi) / 2
		if in.restores(in.simulate(mid).after) {
			hi = mid
		} else {
			lo = mid
		}
	}
	// A small margin so the reading afterwards sits inside the limit, not
	// on it within rounding.
	return math.Min(hi*1.0001, in.Sell.ValueUSD), true
}

// money is a whole-dollar figure: $80, $59,600.
func money(v float64) string {
	v = math.Round(v)
	if math.Abs(v) < 1000 {
		return fmt.Sprintf("$%.0f", v)
	}
	return reading.Money(v)
}

// Size computes the plans for one breached clause.
func Size(in Input) Result {
	in.Caps = in.Caps.withDefaults()
	res := Result{Plans: []Plan{}}
	no := func(reason string) Result {
		res.NoPlan, res.Reason = true, reason
		res.Sentence = "No fix: " + reason
		return res
	}
	switch in.Metric {
	case "largest_position_share", "runway_months":
	default:
		return no(fmt.Sprintf("sales are sized only for \"Runway\" and \"No token too big\", and %s has no sale that brings it back within its limit.", reading.Quoted(in.Metric)))
	}
	switch {
	case in.Sell.PriceUSD <= 0 || in.Buy.PriceUSD <= 0:
		return no("a price for " + in.Sell.Symbol + " or " + in.Buy.Symbol + " is missing.")
	case in.Sell.ValueUSD <= 0:
		return no("the treasury holds no " + in.Sell.Symbol + " to sell.")
	case in.Metric == "largest_position_share" && in.TotalUSD <= 0:
		return no("no token in the treasury has a price.")
	case in.Metric == "runway_months" && in.MonthlyBurnUSD <= 0:
		return no("no monthly spending is set.")
	}
	if in.restores(in.reading()) {
		return no("the rule is within its limit, so no sale is needed.")
	}

	fullUSD, fixable := in.full()
	res.FullUSD = fullUSD

	type capT struct {
		usd  float64
		name string
	}
	caps := []capT{
		{in.Caps.MaxPoolShare * in.Pool.DepthUSD, fmt.Sprintf("%s of what the pool holds", reading.Value(in.Caps.MaxPoolShare, "share"))},
		{in.Caps.MaxVolumeShare * in.Pool.Volume24hUSD, fmt.Sprintf("%s of a day's trading", reading.Value(in.Caps.MaxVolumeShare, "share"))},
		{in.Caps.MaxUSD, "your limit for one fix"},
		{in.Sell.ValueUSD, "all of it"},
	}
	bind := caps[0]
	for _, c := range caps[1:] {
		if c.usd < bind.usd {
			bind = c
		}
	}
	res.CapUSD, res.CapLimit = bind.usd, bind.name
	if bind.usd < in.Caps.MinUSD {
		return no(fmt.Sprintf("the largest sale allowed (%s) is %s, under the smallest sale worth proposing, %s.", bind.name, money(bind.usd), money(in.Caps.MinUSD)))
	}

	steps := func(usd float64) int {
		if usd <= 0 {
			return 0
		}
		return max(1, int(math.Ceil(fullUSD/usd-1e-9)))
	}
	var sizes []float64
	if fullUSD <= bind.usd && fixable {
		sizes = []float64{fullUSD}
		if half := fullUSD / 2; half >= in.Caps.MinUSD {
			sizes = append(sizes, half)
		}
	} else {
		refused := in.plan(fullUSD, 1, 1, false)
		refused.WithinCaps = false
		if !fixable {
			refused.RefusedReason = fmt.Sprintf("Selling all of the %s would not bring the rule back within its limit.", in.Sell.Symbol)
		} else {
			refused.RefusedReason = fmt.Sprintf("Too big: this sale is %s, and your limit for one fix is %s.", money(fullUSD), money(bind.usd))
		}
		refused.Sentence = refused.RefusedReason
		res.Plans = append(res.Plans, refused)
		sizes = []float64{bind.usd}
		if half := bind.usd / 2; half >= in.Caps.MinUSD {
			sizes = append(sizes, half)
		}
	}
	labels := []string{"A", "B", "C"}
	for _, usd := range sizes {
		n := steps(usd)
		if !fixable {
			n = 0
		}
		res.Plans = append(res.Plans, in.plan(usd, 1, n, true))
	}
	fullFits := res.Plans[0].WithinCaps
	for i := range res.Plans {
		res.Plans[i].Label = labels[i]
		res.Plans[i].Name = PlanName(labels[i], fullFits)
	}
	res.Sentence = fmt.Sprintf("%d sales sized for %s; the full fix would sell %s of %s.", len(res.Plans), reading.Quoted(in.Metric), money(fullUSD), in.Sell.Symbol)
	return res
}

func (in Input) plan(usd float64, step, steps int, within bool) Plan {
	s := in.simulate(usd)
	after := s.after
	p := Plan{Kind: "swap", SellMint: in.Sell.Mint, SellSymbol: in.Sell.Symbol, BuyMint: in.Buy.Mint, BuySymbol: in.Buy.Symbol,
		SellAmount: s.sellAmt, SellUSD: usd, ExpectedOut: s.out, ExpectedOutUSD: s.outUSD, Pool: in.Pool.Address,
		PriceImpactPct: s.impact, Step: step, Steps: steps, RestoresLine: in.restores(after), ReadingAfter: &after,
		WithinCaps: within, FactIDs: []int64{}}
	if in.Pool.DepthUSD > 0 {
		p.PoolShare = usd / in.Pool.DepthUSD
	}
	if in.Pool.Volume24hUSD > 0 {
		p.VolumeShare = usd / in.Pool.Volume24hUSD
	}
	p.FactIDs = append(append(append(p.FactIDs, in.Sell.FactIDs...), in.Buy.FactIDs...), in.Pool.FactIDs...)
	p.Sentence = sentence(in, p)
	return p
}

// PlanName is how a person names a plan from its label: A is the full sale;
// when the full sale is too big (fullFits false), B is the largest sale
// allowed and C half of that, else B is half of the full sale.
func PlanName(label string, fullFits bool) string {
	switch label {
	case "A":
		return "Full sale"
	case "B":
		if fullFits {
			return "Half of that"
		}
		return "Largest sale allowed"
	case "C":
		return "Half of that"
	}
	return "Sale"
}

// sentence: "Sells $32,041 of JUP. The sale itself would push JUP's price
// down about 4.1%. Afterwards JUP would be 50.9% of the treasury, still
// above the 40% limit: sale 1 of 10."
func sentence(in Input, p Plan) string {
	unit := reading.MetricUnit(in.Metric, "")
	drop := "about " + reading.Percent(p.PriceImpactPct)
	if strings.HasPrefix(drop, "about under ") {
		drop = strings.TrimPrefix(drop, "about ") // never "about under"
	}
	s := fmt.Sprintf("Sells %s of %s. The sale itself would push %s's price down %s.",
		money(p.SellUSD), p.SellSymbol, p.SellSymbol, drop)
	after := afterWords(in, p, *p.ReadingAfter)
	limit := reading.Value(in.Threshold, unit)
	switch {
	case p.RestoresLine:
		s += fmt.Sprintf(" Afterwards %s, back within the %s limit.", after, limit)
	case p.Steps > 0:
		s += fmt.Sprintf(" Afterwards %s, still outside the %s limit: sale %d of %d.", after, limit, p.Step, p.Steps)
	default:
		s += fmt.Sprintf(" Afterwards %s, still outside the %s limit, and selling more %s alone cannot bring it back.", after, limit, p.SellSymbol)
	}
	return s
}

// afterWords: "JUP would be 38.9% of the treasury", "stablecoins would
// cover 9.4 months of spending".
func afterWords(in Input, p Plan, v float64) string {
	unit := reading.MetricUnit(in.Metric, "")
	switch in.Metric {
	case "largest_position_share":
		return fmt.Sprintf("%s would be %s of the treasury", p.SellSymbol, reading.Display(v, unit))
	case "runway_months":
		return fmt.Sprintf("stablecoins would cover %s of spending", reading.Display(v, unit))
	}
	return fmt.Sprintf("it would read %s", reading.Display(v, unit))
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
