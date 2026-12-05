// copy-lint-ignore-file: harness settings and alerts carried in the platform; no Long Tail app shows these words.

package ledger

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// The five status words, exact strings.
const (
	StatusUnpriced   = "Unpriced"
	StatusNoReport   = "No provider report"
	StatusPending    = "Provider pending"
	StatusMatched    = "Matched"
	StatusOffPrefix  = "Off by "
	MethodCostReport = "cost_report"
	MethodBalance    = "balance_drift"
	MethodManual     = "manual"
)

// Tolerances are the four Tune fields under "Reconciliation tolerances",
// with the skill's defaults.
type Tolerances struct {
	PerModelCents decimal.Decimal `json:"per_model_cents"`
	PendingWindow time.Duration   `json:"pending_window"`
	InboxFloor    decimal.Decimal `json:"inbox_floor"`
	InboxPercent  decimal.Decimal `json:"inbox_percent"`
}

// DefaultTolerances: Per model cents 0.01, Pending window 5 min, Inbox
// floor $0.50, Inbox percent 5.
func DefaultTolerances() Tolerances {
	return Tolerances{
		PerModelCents: decimal.RequireFromString("0.01"),
		PendingWindow: 5 * time.Minute,
		InboxFloor:    decimal.RequireFromString("0.50"),
		InboxPercent:  decimal.NewFromInt(5),
	}
}

// Report is the provider's own figure for a (provider, day) pair, the one
// chosen when several methods exist: cost_report over balance_drift over
// manual.
type Report struct {
	Reported decimal.Decimal
	Currency string
	Method   string
	AsOf     time.Time
	Source   map[string]any
}

// Pair is everything the status rules need for one (provider, day_utc).
type Pair struct {
	Provider        string
	Day             string
	Metered         decimal.Decimal
	Calls           int
	UnpricedCalls   int // cost_usd is null
	UnversionedRows int // price_table_version is null: rule 1
	DistinctModels  int
	MaxCall         decimal.Decimal // the single most expensive call, for DeepSeek
	NewestRow       *time.Time
	HasSDKEstimate  bool
	HasCacheWrite   bool
	HasThoughts     bool
	Report          *Report // the preferred USD report, or nil
	OnlyForeign     bool    // the only report is in a currency other than USD
	Method          string  // the method this provider uses now
	Now             time.Time
}

// Automatic reports whether a method is one the core fetches itself.
func Automatic(method string) bool {
	return method == MethodCostReport || method == MethodBalance
}

// Tolerance for the pair = per model cents times distinct models, plus,
// for DeepSeek only, the pair's single most expensive call.
func Tolerance(p Pair, t Tolerances) decimal.Decimal {
	tol := t.PerModelCents.Mul(decimal.NewFromInt(int64(p.DistinctModels)))
	if p.Provider == "deepseek" {
		tol = tol.Add(p.MaxCall)
	}
	return tol
}

// Outcome is the computed status of a pair.
type Outcome struct {
	Status    string
	Delta     *decimal.Decimal
	Tolerance decimal.Decimal
	Causes    []string
	Inbox     bool // abs(delta) > max(inbox floor, inbox percent of reported)
	Estimated bool // no USD report for the pair yet
}

// Status applies the rules in the skill's order; the first that fires wins.
func Status(p Pair, t Tolerances) Outcome {
	out := Outcome{Tolerance: Tolerance(p, t), Estimated: p.Report == nil}
	if p.UnversionedRows > 0 {
		out.Status = StatusUnpriced
		return out
	}
	if p.Report == nil || p.OnlyForeign {
		if Automatic(p.Method) && !p.OnlyForeign {
			out.Status = StatusPending
		} else {
			out.Status = StatusNoReport
		}
		return out
	}
	if Automatic(p.Method) {
		if p.NewestRow != nil {
			if p.Now.Sub(*p.NewestRow) < t.PendingWindow || p.Report.AsOf.Before(p.NewestRow.Add(t.PendingWindow)) {
				out.Status = StatusPending
				return out
			}
		}
	}
	delta := p.Metered.Sub(p.Report.Reported)
	out.Delta = &delta
	if delta.Abs().LessThanOrEqual(out.Tolerance) {
		out.Status = StatusMatched
		return out
	}
	out.Status = StatusOffPrefix + FormatUSD(delta.Abs())
	out.Causes = Causes(p)
	threshold := decimal.Max(t.InboxFloor, t.InboxPercent.Div(decimal.NewFromInt(100)).Mul(p.Report.Reported))
	out.Inbox = delta.Abs().GreaterThan(threshold)
	return out
}

// Causes draws the mismatch checklist for an Off by row, most likely first.
func Causes(p Pair) []string {
	var c []string
	if p.HasSDKEstimate {
		c = append(c, "SDK estimate rows: calls priced by the SDK's local estimate, not the provider's usage")
	}
	if p.UnpricedCalls > 0 {
		c = append(c, fmt.Sprintf("%d unpriced calls: no usage or no price row, so the metered sum is short", p.UnpricedCalls))
	}
	if p.Provider == "deepseek" {
		c = append(c, "wrong tier: a call priced peak or off-peak across the boundary")
	}
	c = append(c, "wrong tier: cache hit or miss split differs from the provider's bill")
	if p.Provider == "anthropic" && !p.HasCacheWrite {
		c = append(c, "missing bucket: cache write tokens not reported on a row")
	}
	if p.Provider == "google" && !p.HasThoughts {
		c = append(c, "missing bucket: thoughts not reported on a row")
	}
	c = append(c, "runs that errored mid-flight and wrote no row")
	if p.Report != nil && p.Report.Currency != "USD" {
		c = append(c, "currency: the provider figure is not in USD")
	}
	c = append(c, "a bundle figure read as a day", "per-call rounding on the provider's side")
	return c
}

// FormatUSD prints the display form: three decimals below one dollar, two
// at or above, ROUND_HALF_UP on the decimal, never on a float. A known zero
// prints "$0.000"; a value above zero that would round to it prints
// "<$0.001"; a value just under a dollar that rounds up prints "$1.00".
// Negatives keep a hyphen-minus before the dollar sign.
func FormatUSD(d decimal.Decimal) string {
	sign := ""
	if d.IsNegative() {
		sign, d = "-", d.Neg()
	}
	if d.LessThan(decimal.NewFromInt(1)) {
		s := d.StringFixed(3)
		switch {
		case s == "1.000":
			return sign + "$1.00"
		case s == "0.000" && d.IsPositive():
			return sign + "<$0.001"
		}
		return sign + "$" + s
	}
	return sign + "$" + d.StringFixed(2)
}

// EstimateUSD prints an expected cost, the figure an estimate or a confirm
// quotes, in the sign-off and stage words: two decimals, three only under a
// cent ("$1.27", "$0.13", "$0.004"), and under a twentieth of a cent the
// first significant digit ("$0.0003"), so a small estimate still says how
// small instead of "under $0.001". Zero or less prints "$0.00".
func EstimateUSD(d decimal.Decimal) string {
	if !d.IsPositive() {
		return "$0.00"
	}
	if d.LessThan(decimal.NewFromFloat(0.0005)) {
		places := int32(4)
		for places < 8 && d.Round(places).IsZero() {
			places++
		}
		r := d.Round(places)
		if r.IsZero() {
			return "$0.00000001"
		}
		return "$" + r.StringFixed(places)
	}
	if d.LessThan(decimal.NewFromFloat(0.01)) {
		if s := d.StringFixed(3); s != "0.010" {
			return "$" + s
		}
	}
	return "$" + d.StringFixed(2)
}

// MethodNote is the method sentence printed beside the figure.
func MethodNote(method string, asOf *time.Time, provider string) string {
	clock := func(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }
	switch method {
	case MethodCostReport:
		if asOf != nil {
			return "cost_report, as of " + clock(*asOf) + ", typically 5 min behind"
		}
		return "cost_report, typically 5 min behind"
	case MethodBalance:
		if asOf != nil {
			return "balance-derived, sampled " + clock(*asOf)
		}
		return "balance-derived"
	default:
		if asOf != nil {
			return "manual, pasted " + clock(*asOf)
		}
		if provider == "google" {
			return "harness estimate only, paste the AI Studio figure"
		}
		return "manual, paste the provider's figure"
	}
}
