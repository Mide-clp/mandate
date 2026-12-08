// Package measures is the closed registry of treasury measures a clause may
// name. Each measure is plain arithmetic over facts the core
// already holds: valued holdings, the declared monthly spend, pools, safety
// results and price history. Each returns a value with the facts it rests
// on and how it was worked out, or the reason it could not be checked.
//
// Labels and units come from the reading package.
//
// Rules every measure follows:
//   - A holding flagged prices_disagree makes every measure that reads its
//     value "Could not check: prices disagree on X". For the vault-wide
//     measures (largest position, stablecoin share) that is any holding.
//   - An unpriced holding is left out of the priced total and noted in
//     Worked; a measure that needs that holding's own value (runway for a
//     stablecoin, days to exit for that holding) could not check.
//   - Stablecoins are the policy's named mints, never guessed from a symbol.
//   - Native SOL has no mint account, so the safety measures skip it.
package measures

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/safety"
	"github.com/mide-clp/mandate/internal/valuation"
)

// Holding is one valued holding as the measures read it.
type Holding struct {
	Mint     string
	Symbol   string
	Amount   float64
	PriceUSD *float64
	ValueUSD *float64
	// Flag is ok, one_source, prices_disagree or unpriced (valuation).
	Flag string
	// Native is true for SOL itself, which has no mint account.
	Native bool
	// FactIDs are the facts the value rests on.
	FactIDs []int64
}

// Pool is one pool of a held token.
type Pool struct {
	Address      string
	Mint         string // the held token the pool trades
	ReserveUSD   float64
	Volume24hUSD float64
	FactIDs      []int64
}

// PricePoint is one daily price.
type PricePoint struct {
	At       time.Time
	PriceUSD float64
	FactID   int64
}

// Inputs is everything the measures read for one check.
type Inputs struct {
	Holdings       []Holding
	StableMints    []string
	MonthlyBurnUSD *float64
	BurnFactID     int64
	Pools          []Pool
	// Safety holds one result per held token (safety.Assess).
	Safety []safety.Result
	// History holds daily prices per mint, any order.
	History map[string][]PricePoint
	Now     time.Time
}

// Params are a clause's per-metric parameters (policy_line.params).
// Recognised keys: "mint" (restrict a per-token measure to one mint),
// "volume_share" (days_to_exit, default 0.10), "include_stables"
// (authority_live and top10_holder_share, default false).
type Params map[string]any

func (p Params) str(k string) string {
	if v, ok := p[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func (p Params) num(k string, def float64) float64 {
	switch v := p[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return def
}

func (p Params) flag(k string) bool { v, _ := p[k].(bool); return v }

// Result is one measure's reading.
type Result struct {
	Metric string   `json:"metric"`
	Value  *float64 `json:"value"`
	Unit   string   `json:"unit"`
	// Subject names the holding the value is about ("ORBT"), if any.
	Subject string  `json:"subject,omitempty"`
	FactIDs []int64 `json:"fact_ids"`
	// Formula is the calculation in words; Worked the same with numbers.
	Formula string `json:"formula"`
	Worked  string `json:"worked"`
	// Reason is the full sentence when it could not be checked:
	// "Could not check: prices disagree on ORBT."
	Reason string `json:"reason,omitempty"`
}

// Measure is one entry in the registry.
type Measure struct {
	reading.Metric
	Formula string `json:"formula"`
	compute func(Params, Inputs) Result
}

type entry struct {
	formula string
	compute func(Params, Inputs) Result
}

var entries = map[string]entry{
	"runway_months":          {"stablecoin value ÷ monthly spending", runway},
	"largest_position_share": {"biggest token that is not a stablecoin ÷ treasury", largestPosition},
	"days_to_exit":           {"token value ÷ (a tenth of a day's trading), slowest token", daysToExit},
	"authority_live":         {"tokens you hold that can still be created from nothing or frozen", authorityLive},
	"top10_holder_share":     {"biggest share owned by a token's ten largest holders", top10},
	"stable_share":           {"stablecoin value ÷ treasury", stableShare},
	"stable_peg_gap":         {"largest |stablecoin price − $1| ÷ $1", pegGap},
	"price_change_30d":       {"(price now − price 30 days ago) ÷ price 30 days ago, largest fall", change30d},
}

var registry = func() []Measure {
	out := []Measure{}
	for _, m := range reading.Metrics() {
		e, ok := entries[m.Key]
		if !ok {
			panic("measures: no arithmetic for metric " + m.Key)
		}
		out = append(out, Measure{Metric: m, Formula: e.formula, compute: e.compute})
	}
	return out
}()

// Registry is the closed list, in display order.
func Registry() []Measure { return slices.Clone(registry) }

// Find returns one measure.
func Find(metric string) (Measure, bool) {
	for _, m := range registry {
		if m.Key == metric {
			return m, true
		}
	}
	return Measure{}, false
}

// Compute reads one measure. An unknown metric could not be checked.
func Compute(metric string, p Params, in Inputs) Result {
	m, ok := Find(metric)
	if !ok {
		return Result{Metric: metric, FactIDs: []int64{}, Reason: reading.CouldNotCheck(fmt.Sprintf("there is no measure called %q", metric))}
	}
	if p == nil {
		p = Params{}
	}
	r := m.compute(p, in)
	r.Metric, r.Unit = metric, m.Unit
	if r.Formula == "" {
		r.Formula = m.Formula
	}
	r.FactIDs = dedupe(r.FactIDs)
	return r
}

// Validate checks a clause before it is saved and returns the problem as a
// sentence naming it, or "" when the clause is acceptable.
func Validate(metric, op string, threshold float64, unit string) string {
	m, ok := Find(metric)
	if !ok {
		keys := []string{}
		for _, x := range registry {
			keys = append(keys, x.Key)
		}
		return fmt.Sprintf("There is no measure called %q. The measures are %s.", metric, strings.Join(keys, ", "))
	}
	if unit != m.Unit {
		return fmt.Sprintf("%s is given as %s, not as %s.", m.Label, reading.UnitWord(m.Unit), reading.UnitWord(unit))
	}
	if !reading.KnownOp(op) {
		return fmt.Sprintf("The comparison %q is not one of lt, lte, gt, gte or eq.", op)
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) {
		return "The limit must be a number."
	}
	switch m.Unit {
	case "share":
		lo := 0.0
		if metric == "price_change_30d" {
			lo = -1
		}
		if threshold < lo || threshold > 1 {
			return fmt.Sprintf("%s is a share written as a fraction between %s and 1, such as 0.4 for 40%%.", m.Label, reading.Display(lo, "count"))
		}
	case "months", "days", "count", "usd":
		if threshold < 0 {
			return fmt.Sprintf("%s cannot be below zero.", m.Label)
		}
	}
	return ""
}

// ---- helpers ----

func ptr(v float64) *float64 { return &v }

func dedupe(ids []int64) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func name(h Holding) string {
	if h.Symbol != "" {
		return h.Symbol
	}
	return h.Mint
}

func fail(reason string, facts ...int64) Result {
	return Result{FactIDs: facts, Reason: reading.CouldNotCheck(reason)}
}

func isStable(in Inputs, mint string) bool { return slices.Contains(in.StableMints, mint) }

// priceProblem says why a holding's value cannot be used.
func priceProblem(h Holding) string {
	switch {
	case h.Flag == valuation.FlagPricesDisagree:
		return "prices disagree on " + name(h)
	case h.ValueUSD == nil || h.Flag == valuation.FlagUnpriced:
		return name(h) + " has no price"
	}
	return ""
}

// pegged reports whether a holding is valued within 2% of $1.
func pegged(h Holding) bool {
	return h.ValueUSD != nil && h.PriceUSD != nil && math.Abs(*h.PriceUSD-1) <= 0.02+1e-9
}

// priced sums the priced vault, refusing on any disagreement.
func priced(in Inputs) (total float64, facts []int64, note string, problem string) {
	unpriced := []string{}
	for _, h := range in.Holdings {
		if h.Flag == valuation.FlagPricesDisagree {
			return 0, nil, "", "prices disagree on " + name(h)
		}
		if h.ValueUSD == nil || h.Flag == valuation.FlagUnpriced {
			unpriced = append(unpriced, name(h))
			continue
		}
		total += *h.ValueUSD
		facts = append(facts, h.FactIDs...)
	}
	if total <= 0 {
		return 0, nil, "", "no token in the treasury has a price"
	}
	if len(unpriced) > 0 {
		note = "; left out because they have no price: " + strings.Join(unpriced, ", ")
	}
	return total, facts, note, ""
}

// selected is the holdings a per-token measure reads.
func selected(p Params, in Inputs, stables bool) []Holding {
	want := p.str("mint")
	out := []Holding{}
	for _, h := range in.Holdings {
		if want != "" {
			if h.Mint == want {
				out = append(out, h)
			}
			continue
		}
		if isStable(in, h.Mint) == stables {
			out = append(out, h)
		}
	}
	return out
}

// ---- the measures ----

func runway(p Params, in Inputs) Result {
	if len(in.StableMints) == 0 {
		return fail("your rules name no stablecoins")
	}
	if in.MonthlyBurnUSD == nil || *in.MonthlyBurnUSD <= 0 {
		return fail("no monthly spending is set")
	}
	stable := 0.0
	facts := []int64{in.BurnFactID}
	for _, h := range in.Holdings {
		if !isStable(in, h.Mint) {
			continue
		}
		// two prices that differ stop the runway only when the price used
		// is off $1: a stablecoin holding its peg on the market counts even
		// when a thin pool prices it otherwise
		if why := priceProblem(h); why != "" && !(h.Flag == valuation.FlagPricesDisagree && pegged(h)) {
			return fail(why)
		}
		stable += *h.ValueUSD
		facts = append(facts, h.FactIDs...)
	}
	v := stable / *in.MonthlyBurnUSD
	return Result{Value: ptr(v), FactIDs: facts,
		Worked: fmt.Sprintf("stablecoins %s ÷ spending %s a month = %s", reading.Exact(stable), reading.Exact(*in.MonthlyBurnUSD), reading.Display(v, "months"))}
}

func largestPosition(p Params, in Inputs) Result {
	total, facts, note, why := priced(in)
	if why != "" {
		return fail(why)
	}
	var top *Holding
	for i, h := range in.Holdings {
		if isStable(in, h.Mint) || h.ValueUSD == nil || h.Flag == valuation.FlagUnpriced {
			continue
		}
		if top == nil || *h.ValueUSD > *top.ValueUSD {
			top = &in.Holdings[i]
		}
	}
	if top == nil {
		return Result{Value: ptr(0), FactIDs: facts, Worked: "the treasury holds only stablecoins" + note}
	}
	v := *top.ValueUSD / total
	return Result{Value: ptr(v), Subject: name(*top), FactIDs: facts,
		Worked: fmt.Sprintf("%s %s ÷ treasury %s = %s%s", name(*top), reading.Exact(*top.ValueUSD), reading.Exact(total), reading.Display(v, "share"), note)}
}

func daysToExit(p Params, in Inputs) Result {
	share := p.num("volume_share", 0.10)
	if share <= 0 || share > 1 {
		return fail("the rule's share of a day's trading must be between 0 and 1")
	}
	hs := selected(p, in, false)
	if len(hs) == 0 {
		if p.str("mint") != "" {
			return fail("the treasury does not hold " + p.str("mint"))
		}
		return Result{Value: ptr(0), FactIDs: []int64{}, Worked: "the treasury holds only stablecoins"}
	}
	type row struct {
		h    Holding
		days float64
		vol  float64
	}
	var rows []row
	facts := []int64{}
	for _, h := range hs {
		if why := priceProblem(h); why != "" {
			return fail(why)
		}
		vol := 0.0
		for _, pl := range in.Pools {
			if pl.Mint == h.Mint {
				vol += pl.Volume24hUSD
				facts = append(facts, pl.FactIDs...)
			}
		}
		if vol <= 0 {
			return fail("how much " + name(h) + " trades in a day is not known")
		}
		facts = append(facts, h.FactIDs...)
		rows = append(rows, row{h, *h.ValueUSD / (share * vol), vol})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].days > rows[j].days })
	r := rows[0]
	return Result{Value: ptr(r.days), Subject: name(r.h), FactIDs: facts,
		Worked: fmt.Sprintf("%s %s ÷ (%s of %s traded in a day) = %s", name(r.h), reading.Exact(*r.h.ValueUSD),
			reading.Value(share, "share"), reading.Exact(r.vol), reading.Display(r.days, "days"))}
}

// safetyFor returns the safety result for each held token the safety
// measures read (not stablecoins unless asked, never native SOL).
func safetyFor(p Params, in Inputs) ([]safety.Result, string) {
	by := map[string]safety.Result{}
	for _, s := range in.Safety {
		by[s.Mint] = s
	}
	want := p.str("mint")
	out := []safety.Result{}
	for _, h := range in.Holdings {
		if h.Native || (want != "" && h.Mint != want) || (want == "" && isStable(in, h.Mint) && !p.flag("include_stables")) {
			continue
		}
		s, ok := by[h.Mint]
		if !ok {
			return nil, "no mint or freeze check for " + name(h)
		}
		if s.Symbol == "" || s.Symbol == s.Mint {
			s.Symbol = name(h)
		}
		out = append(out, s)
	}
	if want != "" && len(out) == 0 {
		return nil, "the treasury does not hold " + want
	}
	return out, ""
}

func authorityLive(p Params, in Inputs) Result {
	ss, why := safetyFor(p, in)
	if why != "" {
		return fail(why)
	}
	live, unknown := []string{}, []string{}
	facts := []int64{}
	for _, s := range ss {
		facts = append(facts, s.FactIDs...)
		switch {
		case s.Live():
			live = append(live, s.Symbol)
		case !s.Known():
			unknown = append(unknown, s.Symbol+" ("+strings.TrimSuffix(s.Reason, ".")+")")
		}
	}
	if len(live) == 0 && len(unknown) > 0 {
		return fail(strings.Join(unknown, "; "), facts...)
	}
	worked := authorityWorked(len(live), len(ss))
	if len(live) > 0 {
		worked += ": " + strings.Join(live, ", ")
	}
	if len(unknown) > 0 {
		worked += "; could not check " + strings.Join(unknown, "; ")
	}
	return Result{Value: ptr(float64(len(live))), Subject: strings.Join(live, ", "), FactIDs: facts, Worked: worked}
}

func top10(p Params, in Inputs) Result {
	ss, why := safetyFor(p, in)
	if why != "" {
		return fail(why)
	}
	if len(ss) == 0 {
		return Result{Value: ptr(0), FactIDs: []int64{}, Worked: "the treasury holds no token to check"}
	}
	var best *safety.Result
	facts := []int64{}
	for i, s := range ss {
		if s.Top10Share == nil {
			return fail("the ten largest holders of " + s.Symbol + " are not known")
		}
		facts = append(facts, s.FactIDs...)
		if best == nil || *s.Top10Share > *best.Top10Share {
			best = &ss[i]
		}
	}
	return Result{Value: ptr(*best.Top10Share), Subject: best.Symbol, FactIDs: facts,
		Worked: fmt.Sprintf("the ten largest holders of %s own %s, the most of %d tokens", best.Symbol, reading.Display(*best.Top10Share, "share"), len(ss))}
}

func stableShare(p Params, in Inputs) Result {
	if len(in.StableMints) == 0 {
		return fail("your rules name no stablecoins")
	}
	total, facts, note, why := priced(in)
	if why != "" {
		return fail(why)
	}
	stable := 0.0
	for _, h := range in.Holdings {
		if isStable(in, h.Mint) && h.ValueUSD != nil && h.Flag != valuation.FlagUnpriced {
			stable += *h.ValueUSD
		}
	}
	v := stable / total
	return Result{Value: ptr(v), FactIDs: facts,
		Worked: fmt.Sprintf("stablecoins %s ÷ treasury %s = %s%s", reading.Exact(stable), reading.Exact(total), reading.Display(v, "share"), note)}
}

func pegGap(p Params, in Inputs) Result {
	if len(in.StableMints) == 0 {
		return fail("your rules name no stablecoins")
	}
	hs := selected(p, in, true)
	if len(hs) == 0 {
		return fail("the treasury holds none of the stablecoins your rules name")
	}
	var worst *Holding
	gap := -1.0
	facts := []int64{}
	for i, h := range hs {
		if h.Flag == valuation.FlagPricesDisagree {
			return fail("prices disagree on " + name(h))
		}
		if h.PriceUSD == nil {
			return fail(name(h) + " has no price")
		}
		facts = append(facts, h.FactIDs...)
		if g := math.Abs(*h.PriceUSD - 1); g > gap {
			gap, worst = g, &hs[i]
		}
	}
	return Result{Value: ptr(gap), Subject: name(*worst), FactIDs: facts,
		Worked: fmt.Sprintf("%s at %s is %s from $1", name(*worst), reading.Price(*worst.PriceUSD), reading.Display(gap, "share"))}
}

// priceNear is the price nearest a day within two days either side,
// preferring the exact day, then later days, then earlier ones (the same
// rule as record's At).
func priceNear(pts []PricePoint, day time.Time) (PricePoint, bool) {
	d0 := day.UTC().Truncate(24 * time.Hour)
	by := map[time.Time]PricePoint{}
	for _, p := range pts {
		if p.PriceUSD > 0 {
			by[p.At.UTC().Truncate(24*time.Hour)] = p
		}
	}
	if p, ok := by[d0]; ok {
		return p, true
	}
	for d := 1; d <= 2; d++ {
		if p, ok := by[d0.AddDate(0, 0, d)]; ok {
			return p, true
		}
		if p, ok := by[d0.AddDate(0, 0, -d)]; ok {
			return p, true
		}
	}
	return PricePoint{}, false
}

func change30d(p Params, in Inputs) Result {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	hs := selected(p, in, false)
	if len(hs) == 0 {
		return Result{Value: ptr(0), FactIDs: []int64{}, Worked: "the treasury holds only stablecoins"}
	}
	var worstH Holding
	worst := math.Inf(1)
	var from, to PricePoint
	facts := []int64{}
	for _, h := range hs {
		pts := in.History[h.Mint]
		a, okA := priceNear(pts, now.AddDate(0, 0, -30))
		b, okB := priceNear(pts, now)
		if !okA || !okB {
			return fail("no price 30 days ago for " + name(h))
		}
		facts = append(facts, a.FactID, b.FactID)
		if c := (b.PriceUSD - a.PriceUSD) / a.PriceUSD; c < worst {
			worst, worstH, from, to = c, h, a, b
		}
	}
	return Result{Value: ptr(worst), Subject: name(worstH), FactIDs: facts,
		Worked: fmt.Sprintf("%s from %s on %s to %s on %s = %s", name(worstH), reading.Price(from.PriceUSD), reading.Day(from.At),
			reading.Price(to.PriceUSD), reading.Day(to.At), reading.Display(worst, "share"))}
}

// authorityWorked: "None of 2 tokens can be created from nothing or frozen",
// "1 of 2 tokens can still be created from nothing or frozen".
func authorityWorked(live, of int) string {
	if live == 0 {
		return fmt.Sprintf("none of %d tokens can be created from nothing or frozen", of)
	}
	return fmt.Sprintf("%d of %d tokens can still be created from nothing or frozen", live, of)
}
