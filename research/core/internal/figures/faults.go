package figures

// Faulty conditions (operator, 18 Oct 2026: PUMP's trade broke on "30-day
// protocol revenue annualized stays above $400M", measured by total value
// locked, which was already under its $400M floor when it was locked).
//
// A hard condition is faulty when it could never have been a fair test:
//
//   - its metric is retired, because its source never reads (the
//     social.reddit_* metrics: CoinGecko reports no Reddit figures for the
//     tracked coins; migration 0055);
//   - its reading when it was set already broke its own rule, so it fails
//     on its first check whatever the asset does next;
//   - its claim states a figure the metric does not measure: revenue, fees,
//     open interest, liquidity or total value locked, with a number, measured
//     by an unrelated metric;
//   - its claim states a quantity in money or as a multiple and the metric
//     is in another unit (a "$1B" claim on a volume ratio);
//   - its claim states a quantity in the metric's own unit and the threshold
//     is not that quantity, after rounding (a "$1B" claim with a threshold
//     of 1).
//
// The checks are conservative: a claim with no number, a boolean, index,
// score or count metric, and anything the words cannot tie to a unit are
// left alone. The worker's build check (worker/worker/thesis/faults.py)
// applies the same rules to a new thesis; testdata/faults.json keeps the two
// equal. A faulty locked condition never counts toward breaking a trade.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// unit kinds a claim or metric can be in
const (
	kindMoney   = "money"
	kindRatio   = "ratio"
	kindPercent = "percent"
)

// UnitKind is the kind of a registry unit: money, ratio, percent, or "" for
// anything the checks do not compare (index, score, count, days, boolean).
func UnitKind(unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "usd", "$", "dollars":
		return kindMoney
	case "ratio", "x", "multiple":
		return kindRatio
	case "percent", "pct", "%", "percentage", "pct_change", "percentile":
		return kindPercent
	}
	return ""
}

func kindWords(k string) string {
	switch k {
	case kindMoney:
		return "an amount of money"
	case kindRatio:
		return "a multiple"
	case kindPercent:
		return "a percent"
	}
	return "a number"
}

// Quantity is one number a claim states, with its unit kind.
type Quantity struct {
	Value float64
	Kind  string
	Text  string
}

var (
	scaleRe = `(?:\s*(k|thousand|m|mn|mm|million|b|bn|billion|t|tn|trillion)\b)?`
	numRe   = `(-?\d[\d,]*(?:\.\d+)?|-?\.\d+)`
	moneyA  = regexp.MustCompile(`(?i)(-)?\$\s?` + numRe + scaleRe)
	moneyB  = regexp.MustCompile(`(?i)\b` + numRe + scaleRe + `\s*(?:usd|dollars)\b`)
	pctRe   = regexp.MustCompile(`(?i)` + numRe + `\s*(?:%|percent\b|per cent\b|pct\b)`)
	ratioRe = regexp.MustCompile(`(?i)\b` + numRe + `\s?x\b`)
)

func scale(word string) float64 {
	switch strings.ToLower(word) {
	case "k", "thousand":
		return 1e3
	case "m", "mn", "mm", "million":
		return 1e6
	case "b", "bn", "billion":
		return 1e9
	case "t", "tn", "trillion":
		return 1e12
	}
	return 1
}

func parseNum(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	return f, err == nil
}

// ClaimQuantities are the numbers a claim states with a unit: money ($400M,
// 4.95 USD), percents (20%, 10 percent) and multiples (100x).
func ClaimQuantities(claim string) []Quantity {
	var out []Quantity
	taken := make([]bool, len(claim)+1)
	mark := func(a, b int) bool {
		for i := a; i < b; i++ {
			if taken[i] {
				return false
			}
		}
		for i := a; i < b; i++ {
			taken[i] = true
		}
		return true
	}
	for _, m := range moneyA.FindAllStringSubmatchIndex(claim, -1) {
		if !mark(m[0], m[1]) {
			continue
		}
		f, ok := parseNum(claim[m[4]:m[5]])
		if !ok {
			continue
		}
		if m[6] >= 0 {
			f *= scale(claim[m[6]:m[7]])
		}
		if m[2] >= 0 {
			f = -f
		}
		out = append(out, Quantity{Value: f, Kind: kindMoney, Text: strings.TrimSpace(claim[m[0]:m[1]])})
	}
	for _, m := range moneyB.FindAllStringSubmatchIndex(claim, -1) {
		if !mark(m[0], m[1]) {
			continue
		}
		f, ok := parseNum(claim[m[2]:m[3]])
		if !ok {
			continue
		}
		if m[4] >= 0 {
			f *= scale(claim[m[4]:m[5]])
		}
		out = append(out, Quantity{Value: f, Kind: kindMoney, Text: strings.TrimSpace(claim[m[0]:m[1]])})
	}
	for _, m := range pctRe.FindAllStringSubmatchIndex(claim, -1) {
		if !mark(m[0], m[1]) {
			continue
		}
		if f, ok := parseNum(claim[m[2]:m[3]]); ok {
			out = append(out, Quantity{Value: f, Kind: kindPercent, Text: strings.TrimSpace(claim[m[0]:m[1]])})
		}
	}
	for _, m := range ratioRe.FindAllStringSubmatchIndex(claim, -1) {
		if !mark(m[0], m[1]) {
			continue
		}
		if f, ok := parseNum(claim[m[2]:m[3]]); ok {
			out = append(out, Quantity{Value: f, Kind: kindRatio, Text: strings.TrimSpace(claim[m[0]:m[1]])})
		}
	}
	return out
}

// near says two figures agree after rounding: within 2.5 percent, or by a
// period the claim names (a daily figure against a 30 day total).
func near(a, b float64) bool {
	a, b = math.Abs(a), math.Abs(b)
	if a == 0 || b == 0 {
		return a == b
	}
	return math.Abs(a-b) <= 0.025*math.Max(a, b)
}

var (
	dailyRe  = regexp.MustCompile(`(?i)\b(daily|per day|a day|each day)\b`)
	weeklyRe = regexp.MustCompile(`(?i)\b(weekly|per week|a week)\b`)
	yearRe   = regexp.MustCompile(`(?i)\b(annual|annualized|annualised|yearly|per year|a year)\b`)
	monthRe  = regexp.MustCompile(`(?i)\b(monthly|per month|a month)\b`)
)

// matches says a stated quantity is the threshold, after rounding, as a
// percent written as a fraction, or scaled by a period the claim names.
func matches(claim string, q float64, t float64, kind string) bool {
	if near(q, t) {
		return true
	}
	if kind == kindPercent && (near(q/100, t) || near(q, t/100)) {
		return true
	}
	var periods []float64
	if dailyRe.MatchString(claim) {
		periods = append(periods, 7, 30, 365)
	}
	if weeklyRe.MatchString(claim) {
		periods = append(periods, 4, 52)
	}
	if monthRe.MatchString(claim) {
		periods = append(periods, 12)
	}
	if yearRe.MatchString(claim) {
		periods = append(periods, 12, 365.0/30)
	}
	for _, p := range periods {
		if near(q*p, t) || near(q/p, t) {
			return true
		}
	}
	return false
}

// families: a word a claim names, and the metrics that measure it. A claim
// naming the word with a metric outside the list measures something else.
var families = []struct {
	word    string
	re      *regexp.Regexp
	metrics []string // a name, or a prefix ending in "."
}{
	{"revenue", regexp.MustCompile(`(?i)\brevenues?\b`), []string{"revenue.", "fund.revenue_growth_yoy", "fund.gross_margin", "fund.ebitda_margin",
		"est.revenue_", "val.ps_ratio", "val.ps_percentile_5y", "val.ev_to_revenue_", "value.mcap_to_fees"}},
	{"fees", regexp.MustCompile(`(?i)\bfees?\b`), []string{"revenue.", "value.mcap_to_fees"}},
	{"open interest", regexp.MustCompile(`(?i)\bopen interest\b`), nil},
	{"liquidity", regexp.MustCompile(`(?i)\bliquidity\b`), []string{"fund.current_ratio", "val.net_cash"}},
	{"total value locked", regexp.MustCompile(`(?i)\b(tvl|total value locked)\b`), []string{"chain.tvl", "chain.tvl_change_30d", "theme.tvl_change_30d"}},
	{"dominance", regexp.MustCompile(`(?i)\bdominance\b`), []string{"value.mcap_dominance", "regime.btc_dominance"}},
}

func inFamily(metric string, list []string) bool {
	for _, m := range list {
		if metric == m || (strings.HasSuffix(m, ".") && strings.HasPrefix(metric, m)) || (strings.HasSuffix(m, "_") && strings.HasPrefix(metric, m)) {
			return true
		}
	}
	return false
}

// ClaimMismatch says why a hard condition's claim and its metric disagree,
// or "" when they do not (as far as these conservative checks can tell).
func ClaimMismatch(claim string, spec Spec) string {
	metric := spec.Metric
	if metric == "" {
		return ""
	}
	label := MetricLabel(metric)
	qs := ClaimQuantities(claim)
	// The keyword guard reads only a claim that states a figure: "fee
	// switch is announced" names fees without claiming a level of them. A
	// claim naming several figures is consistent when any of them is what
	// the metric measures ("TVL holds above 800M usd, the level that keeps
	// the fee base intact").
	if len(qs) > 0 {
		var named []string
		fits := false
		for _, f := range families {
			if !f.re.MatchString(claim) {
				continue
			}
			named = append(named, f.word)
			if inFamily(metric, f.metrics) {
				fits = true
			}
		}
		if len(named) > 0 && !fits {
			return fmt.Sprintf("The claim says %s; it measures %s", named[0], label)
		}
	}
	if spec.Threshold == nil {
		return ""
	}
	cmp := UnitKind(unitOf(spec))
	if PctOp(spec.Op) {
		cmp = kindPercent
	}
	if cmp == "" {
		return ""
	}
	var same, other []Quantity
	for _, q := range qs {
		switch {
		case q.Kind == cmp:
			same = append(same, q)
		case q.Kind == kindMoney || q.Kind == kindRatio:
			other = append(other, q)
		}
	}
	for _, q := range same {
		if matches(claim, q.Value, *spec.Threshold, cmp) {
			return ""
		}
	}
	if len(same) == 0 && len(other) > 0 {
		q := other[0]
		return fmt.Sprintf("The claim states %s, %s; it measures %s, %s", q.Text, kindWords(q.Kind), label, kindWords(cmp))
	}
	if len(same) > 0 {
		q := same[0]
		return fmt.Sprintf("The claim says %s; the rule's threshold is %s", q.Text, Value(*spec.Threshold, unitForKind(cmp, unitOf(spec))))
	}
	return ""
}

func unitForKind(kind, unit string) string {
	if kind == kindPercent {
		return "percent"
	}
	return unit
}

// BrokenAtSet says why a hard condition's reading when it was set already
// broke its own rule ("Already below its floor when locked"), or "". when
// is "when locked" or "when written". A rule on the change from a baseline
// is judged against its baseline; one with no reading kept is left alone.
func BrokenAtSet(spec Spec, when string) string {
	if spec.AtFreeze == nil || spec.Threshold == nil {
		return ""
	}
	hit, ok := Breaches(spec.Op, *spec.AtFreeze, *spec.Threshold, spec.Baseline)
	if !ok || !hit || PctOp(spec.Op) {
		return ""
	}
	switch {
	case Under(spec.Op):
		return "Already below its floor " + when
	case Over(spec.Op):
		return "Already above its ceiling " + when
	case spec.Op == "eq":
		return "Already at the value it breaks at " + when
	}
	return "Already off the value it must hold " + when
}

// Faults are every reason a hard condition is faulty, in order: the claim
// first, then its reading when it was set. Empty for a sound condition and
// for any soft one.
func Faults(kind, claim string, raw []byte, when string) []string {
	if kind != "hard" {
		return nil
	}
	spec := ParseSpec(raw)
	var out []string
	if r := RetiredReason(spec.Metric); r != "" {
		out = append(out, r)
	}
	if m := ClaimMismatch(claim, spec); m != "" {
		out = append(out, m)
	}
	if b := BrokenAtSet(spec, when); b != "" {
		out = append(out, b)
	}
	return out
}

// RetiredReason says why a condition on a retired metric is faulty, or "".
func RetiredReason(metric string) string {
	if m, ok := Metrics()[metric]; ok && m.Retired != "" {
		return "Its metric is no longer read: " + m.Retired
	}
	return ""
}

// FaultReason joins the reasons into one sentence-like line.
func FaultReason(reasons []string) string {
	return strings.Join(reasons, ". ")
}
