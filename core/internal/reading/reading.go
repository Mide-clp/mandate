// Package reading says what a clause compared, in plain words. Every place a
// clause appears (the Policy page, the line page, Activity, Telegram) reads
// one Reading built here by code, never by a model.
//
// Ported from the harness's core/internal/figures/figures.go (commit
// 6053522e, pick H7). Changes: the metric table is Mandate's eight measures
// (metrics.go) instead of the embedded metric_labels.json; soft conditions,
// faults.go and loose.go are dropped; and op now states the rule that must
// hold ("gte 9" is "stays at or above 9"), where the harness's op named the
// breaking condition. Breaches is therefore the negation of Holds.
package reading

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ---- numbers as people say them ----

func trim(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func commas(v float64) string {
	s := strconv.FormatFloat(math.Abs(math.Round(v)), 'f', 0, 64)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if v < 0 && math.Round(v) != 0 {
		return "-" + b.String()
	}
	return b.String()
}

// small is a number under one to four significant digits, rounded, with no
// exponent: 0.4803, 0.004413.
func small(v float64) string {
	if v == 0 {
		return "0"
	}
	d := 3 - int(math.Floor(math.Log10(math.Abs(v))))
	if d < 0 {
		d = 0
	}
	return trim(strconv.FormatFloat(v, 'f', d, 64))
}

// sig2 is a number under one to two significant figures, with no
// exponent: 0.048, 0.0071.
func sig2(v float64) string {
	if v == 0 {
		return "0"
	}
	d := 1 - int(math.Floor(math.Log10(math.Abs(v))))
	if d < 0 {
		d = 0
	}
	return trim(strconv.FormatFloat(v, 'f', d, 64))
}

// Money is a dollar amount as people write it: $16.0 billion,
// $24.6 million, $148,900 (commas and no cents from $100), $21.92, $0.048
// (two significant figures under a dollar), $0.
func Money(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%s$%.1f billion", sign, v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%s$%.1f million", sign, v/1e6)
	case v >= 100:
		return sign + "$" + commas(math.Round(v))
	case v >= 1:
		return fmt.Sprintf("%s$%.2f", sign, v)
	case v >= 0.1:
		return fmt.Sprintf("%s$%.2f", sign, v)
	case v == 0:
		return "$0"
	}
	return sign + "$" + sig2(v)
}

// Price is a token's price: Money from a dollar, and four significant
// figures below, so a stablecoin off its peg reads $0.9994, not $1.
func Price(v float64) string {
	if math.Abs(v) >= 1 || v == 0 {
		return Money(v)
	}
	if v < 0 {
		return "-$" + small(-v)
	}
	return "$" + small(v)
}

// Exact is a dollar amount to the dollar however large, for a line-by-line
// working the user opened ("$2,183,726"): cents under $100, and four
// significant figures below a dollar.
func Exact(v float64) string {
	if math.Abs(v) >= 100 {
		if v < 0 {
			return "-$" + commas(-v)
		}
		return "$" + commas(v)
	}
	return Price(v)
}

// Times is how many times, as a sentence says it: "1 time", "2 times",
// "1.5 times".
func Times(v float64) string {
	s := trim(strconv.FormatFloat(v, 'f', 2, 64))
	if s == "1" {
		return "1 time"
	}
	return s + " times"
}

// Months is a runway in months: "11.2 months", and "under a week" below
// 0.1 months, never "0.0 months".
func Months(v float64, fixed bool) string {
	if v >= 0 && v < 0.1 {
		return "under a week"
	}
	n := fmt.Sprintf("%.1f", v)
	if !fixed {
		n = trim(n)
	}
	return plural(n, "month", "months")
}

// Percent is a percent in the precision its size allows: one
// decimal from 1% ("52.0%", "7.1%"), two below ("0.49%"), words under 0.01%.
func Percent(p float64) string {
	a := math.Abs(p)
	switch {
	case a == 0:
		return "0%"
	case a < 0.01:
		return "under 0.01%"
	case a < 1:
		return fmt.Sprintf("%.2f%%", p)
	}
	return fmt.Sprintf("%.1f%%", p)
}

// Cost is an AI cost in dollars: two decimals from one cent to $100 ("$0.90",
// "$1.20"), whole dollars above ("$1,205"), else Money's significant digits
// ("$0.0042").
func Cost(v float64) string {
	a := math.Abs(v)
	sign := ""
	if v < 0 {
		sign = "-"
	}
	switch {
	case a >= 100:
		return Money(v)
	case a >= 0.01:
		return fmt.Sprintf("%s$%.2f", sign, a)
	}
	return Money(v)
}

func plural(n string, one, many string) string {
	if n == "1" || n == "-1" || n == "1.0" {
		return n + " " + one
	}
	return n + " " + many
}

// Display is a figure in its unit as a fact shows it, with fixed decimals:
// usd "$148,900" or "$0.48", share "52.0%", months "11.2 months", days
// "3.1 days", count "2", tokens "2,686,445".
func Display(v float64, unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "usd", "$":
		return Money(v)
	case "share":
		return Percent(v * 100)
	case "percent", "pct", "%":
		return Percent(v)
	case "months", "month":
		return Months(v, true)
	case "days", "day":
		if h, ok := Hours(v); ok {
			return h
		}
		return plural(fmt.Sprintf("%.1f", v), "day", "days")
	case "hours", "hour":
		return plural(fmt.Sprintf("%.1f", v), "hour", "hours")
	case "count":
		return commas(v)
	case "tokens":
		if math.Abs(v) >= 1000 {
			return commas(v)
		}
		if math.Abs(v) >= 1 {
			return trim(fmt.Sprintf("%.2f", v))
		}
		return small(v)
	}
	a := math.Abs(v)
	switch {
	case a >= 1000:
		return commas(v)
	case a >= 1:
		return trim(fmt.Sprintf("%.2f", v))
	}
	return small(v)
}

// Value is a figure as a sentence says it: Display with trailing zeros
// dropped, so 0.52 is "52%" and 0.496 is "49.6%", 9 months is "9 months".
func Value(v float64, unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "share":
		return trim(fmt.Sprintf("%.1f", v*100)) + "%"
	case "percent", "pct", "%":
		return trim(fmt.Sprintf("%.1f", v)) + "%"
	case "months", "month":
		return Months(v, false)
	case "days", "day":
		if h, ok := Hours(v); ok {
			return h
		}
		return plural(trim(fmt.Sprintf("%.1f", v)), "day", "days")
	case "hours", "hour":
		return plural(trim(fmt.Sprintf("%.1f", v)), "hour", "hours")
	}
	return Display(v, unit)
}

// Hours says a figure in days that is under one day in hours, as a person
// would (cross-check finding 9): "about 2 hours", "about 1 hour", "under an
// hour". ok is false from one day up, where the figure stays in days.
func Hours(days float64) (string, bool) {
	if days < 0 || days >= 1 {
		return "", false
	}
	h := int(math.Round(days * 24))
	switch {
	case days*24 < 1:
		return "under an hour", true
	case h == 1:
		return "about 1 hour", true
	case h >= 24:
		return "", false
	}
	return fmt.Sprintf("about %d hours", h), true
}

// AtLimit reports whether a reading prints the same as its limit, so it is
// said to be at the limit rather than a 0.0 of room on either side
// (cross-check finding 9).
func AtLimit(v, threshold float64, unit string) bool {
	return same(v, threshold) || Display(v, unit) == Display(threshold, unit)
}

// When is a time as the app prints it: "2 Dec 10:02" (UTC; sentences never
// print the time zone).
func When(t time.Time) string { return t.UTC().Format("2 Jan 15:04") }

// Day is a day as the app prints it: "2 December 2026" (UTC).
func Day(t time.Time) string { return t.UTC().Format("2 January 2006") }

// ---- the rule ----

// OpWords is how a clause holds: "at or above", "below".
func OpWords(op string) string {
	switch op {
	case "lt":
		return "below"
	case "lte":
		return "at or below"
	case "gt":
		return "above"
	case "gte":
		return "at or above"
	case "eq":
		return "at"
	}
	return "at"
}

// KnownOp says whether op is one of lt, lte, gt, gte, eq.
func KnownOp(op string) bool {
	switch op {
	case "lt", "lte", "gt", "gte", "eq":
		return true
	}
	return false
}

// Floor says the limit is a floor: the clause breaks when the figure falls
// under it.
func Floor(op string) bool { return op == "gt" || op == "gte" }

// Ceiling says the limit is a ceiling: the clause breaks when the figure
// rises over it.
func Ceiling(op string) bool { return op == "lt" || op == "lte" }

func same(v, t float64) bool { return math.Abs(v-t) <= 1e-9*math.Max(1, math.Abs(t)) }

// Holds says whether a value keeps the clause (ok is false for an unknown op).
func Holds(op string, v, threshold float64) (holds, ok bool) {
	switch op {
	case "lt":
		return v < threshold, true
	case "lte":
		return v <= threshold || same(v, threshold), true
	case "gt":
		return v > threshold, true
	case "gte":
		return v >= threshold || same(v, threshold), true
	case "eq":
		return same(v, threshold), true
	}
	return false, false
}

// Breaches says whether a value breaks the clause (ok is false for an
// unknown op, which the monitor treats as could not check).
func Breaches(op string, v, threshold float64) (breach, ok bool) {
	h, ok := Holds(op, v, threshold)
	if !ok {
		return false, false
	}
	return !h, true
}

// barNoun: a minimum or a limit (an upper bound is "the limit", never "the
// ceiling"; a lower bound is "the minimum", never "the floor").
func barNoun(op string) string {
	if Floor(op) {
		return "minimum"
	}
	return "limit"
}

// bar names the limit: "the 40% limit", "the 25% minimum", "the minimum of 9
// months".
func bar(op string, threshold float64, unit string) string {
	if unit == "share" || unit == "percent" || unit == "usd" {
		return "the " + Value(threshold, unit) + " " + barNoun(op)
	}
	return "the " + barNoun(op) + " of " + Value(threshold, unit)
}

// Clause is the rule as a sentence: "The biggest token stays at or below
// 40% of the treasury."
func Clause(metric, op string, threshold float64, unit string) string {
	m, ok := Lookup(metric)
	if !ok {
		return fmt.Sprintf("The measure %q stays %s %s.", metric, OpWords(op), Value(threshold, unit))
	}
	if unit == "" {
		unit = m.Unit
	}
	if metric == "authority_live" && op == "eq" && threshold == 0 {
		return "Nobody else can make more of a token you hold, or freeze it."
	}
	return fmt.Sprintf("%s stays %s %s%s.", m.Subject, OpWords(op), Value(threshold, unit), m.Suffix)
}

// ---- the reading ----

// Words are a reading's parts as the screen says them.
type Words struct {
	// Measures: "Measures: largest position".
	Measures string `json:"measures"`
	// Rule: "stays at or below 40%".
	Rule string `json:"rule"`
	// Latest: "52% on 2 Dec 10:02"; "" before the first reading.
	Latest string `json:"latest"`
	// Gap: "52.0%, your limit is 40%".
	Gap string `json:"gap"`
	// Streak: "3 checks in a row over 2 hours".
	Streak string `json:"streak"`
	// Line: the whole reading in one sentence, the body of a message.
	Line string `json:"line"`
}

// Reading is what one clause compared.
type Reading struct {
	MetricLabel   string     `json:"metric_label"`
	OpWords       string     `json:"op_words"`
	Threshold     float64    `json:"threshold"`
	Unit          string     `json:"unit"`
	Value         *float64   `json:"value"`
	Display       string     `json:"display"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	// GapPct is how far the reading sits from the limit, as a percent of
	// the limit (negative under it).
	GapPct *float64 `json:"gap_pct"`
	Streak int      `json:"streak"`
	Needed int      `json:"needed"`
	Words  Words    `json:"words"`
}

// Input is a clause and its live state, as the store keeps it.
type Input struct {
	Metric    string
	Op        string
	Threshold float64
	// Unit defaults to the metric's.
	Unit string
	// State is holding, tripping, breached or unevaluable.
	State string
	// Value is the latest reading; nil before the first one or when it
	// could not be read.
	Value *float64
	// Subject names the holding the reading is about ("ORBT"), if any.
	Subject string
	// Reason is why it could not be checked.
	Reason      string
	TripCount   int
	Needed      int
	FirstTripAt *time.Time
	CheckedAt   *time.Time
	// NotCounted marks a breaching reading in a window already counted.
	NotCounted bool
}

func checksWord(n int) string {
	if n == 1 {
		return "1 check"
	}
	return fmt.Sprintf("%d checks", n)
}

// Span says how long since the first trip: "over 2 hours", "over 3 days";
// "" under one hour.
func Span(from, to time.Time) string {
	d := to.Sub(from)
	if d < time.Hour {
		return ""
	}
	h := int(math.Round(d.Hours()))
	if h < 48 {
		if h == 1 {
			return "over 1 hour"
		}
		return fmt.Sprintf("over %d hours", h)
	}
	return fmt.Sprintf("over %d days", int(math.Round(d.Hours()/24)))
}

// CouldNotCheck is the sentence for a missing reading: "Could not check:
// prices disagree." A reason that already starts with the phrase is kept.
func CouldNotCheck(reason string) string {
	r := strings.TrimSpace(reason)
	r = strings.TrimSuffix(r, ".")
	low := strings.ToLower(r)
	if strings.HasPrefix(low, "could not check") {
		r = strings.TrimSpace(strings.TrimLeft(r[len("could not check"):], ":"))
	}
	if r == "" {
		return "Could not check."
	}
	return "Could not check: " + r + "."
}

// Build is the reading of one clause.
func Build(in Input) Reading {
	unit := in.Unit
	if unit == "" {
		unit = MetricUnit(in.Metric, "")
	}
	r := Reading{MetricLabel: MetricLabel(in.Metric), OpWords: OpWords(in.Op), Threshold: in.Threshold, Unit: unit,
		Value: in.Value, LastCheckedAt: in.CheckedAt, Streak: in.TripCount, Needed: max(in.Needed, 1)}
	r.Words.Measures = "Measures: " + strings.ToLower(r.MetricLabel)
	r.Words.Rule = "stays " + r.OpWords + " " + Value(in.Threshold, unit)
	if in.Value != nil {
		v := *in.Value
		r.Display = Display(v, unit)
		r.Words.Latest = Display(v, unit)
		if in.CheckedAt != nil {
			r.Words.Latest += " on " + When(*in.CheckedAt)
		}
		if (Floor(in.Op) || Ceiling(in.Op)) && in.Threshold != 0 {
			g := (v - in.Threshold) / math.Abs(in.Threshold) * 100
			r.GapPct = &g
			r.Words.Gap = fmt.Sprintf("%s, your %s is %s", Display(v, unit), barNoun(in.Op), Value(in.Threshold, unit))
			if AtLimit(v, in.Threshold, unit) {
				// within the limit (at most and at least include it), said as the web's atLimit says it
				r.Words.Gap = fmt.Sprintf("Right at your %s: %s, and your %s is %s", barNoun(in.Op), Display(v, unit), barNoun(in.Op), Value(in.Threshold, unit))
			}
		}
	}
	if in.TripCount > 0 {
		r.Words.Streak = checksWord(in.TripCount)
		if in.TripCount > 1 {
			r.Words.Streak += " in a row"
		}
		if in.FirstTripAt != nil && in.CheckedAt != nil {
			if s := Span(*in.FirstTripAt, *in.CheckedAt); s != "" {
				r.Words.Streak += " " + s
			}
		}
	}
	r.Words.Line = line(in, r, unit)
	return r
}

// line: "JUP was 52.0% of the treasury, above the 40% limit, on 3 checks in
// a row." / "Could not check: prices disagree. The count stays at 3 checks
// in a row." A reading against its limit keeps one decimal ("52.0%"); the
// limit is said as set ("40%").
func line(in Input, r Reading, unit string) string {
	if in.Value == nil {
		if in.State == "unevaluable" || strings.TrimSpace(in.Reason) != "" {
			s := CouldNotCheck(in.Reason)
			if in.TripCount > 0 {
				s += " The count stays at " + streak(in.TripCount) + "."
			}
			return s
		}
		return "Not checked yet."
	}
	v := *in.Value
	s := was(in.Metric, in.Subject, v, unit)
	if in.Metric == "authority_live" && in.Threshold == 0 {
		if v != 0 {
			s += ", and none are allowed"
		}
	} else {
		side := "above"
		switch {
		case AtLimit(v, in.Threshold, unit):
			side = "at"
		case v < in.Threshold:
			side = "below"
		}
		s += ", " + side + " " + bar(in.Op, in.Threshold, unit)
	}
	if in.TripCount > 0 {
		s += ", on " + streak(in.TripCount)
	}
	s += "."
	if in.NotCounted {
		s += " This check came too soon after the last one counted, so the count did not change."
	}
	return s
}

// streak: "1 check", "3 checks in a row".
func streak(n int) string {
	if n > 1 {
		return checksWord(n) + " in a row"
	}
	return checksWord(n)
}

// was opens a reading's sentence with what was read, in the treasurer's
// words: "JUP was 52.0% of the treasury", "Runway was 11.2 months".
func was(metric, subject string, v float64, unit string) string {
	d := Display(v, unit)
	or := func(def string) string {
		if strings.TrimSpace(subject) != "" {
			return subject
		}
		return def
	}
	switch metric {
	case "largest_position_share":
		return or("The biggest token") + " was " + d + " of the treasury"
	case "stable_share":
		return "Stablecoins were " + d + " of the treasury"
	case "runway_months":
		return "Stablecoins covered " + d + " of spending"
	case "days_to_exit":
		return or("The slowest token") + " would take " + d + " to sell"
	case "authority_live":
		switch n := int(math.Round(v)); n {
		case 0:
			return "Nobody else can make more of any token you hold, or freeze it"
		case 1:
			return "Someone else can still make more of 1 token you hold, or freeze it"
		default:
			return fmt.Sprintf("Someone else can still make more of %d tokens you hold, or freeze them", n)
		}
	case "top10_holder_share":
		return "The ten largest holders of " + or("a token you hold") + " owned " + d + " of it"
	case "stable_peg_gap":
		return or("A stablecoin") + " was " + d + " away from $1"
	case "price_change_30d":
		if v < 0 {
			return or("A token you hold") + " fell " + Display(-v, unit) + " in 30 days"
		}
		return or("Every token you hold") + " rose " + d + " in 30 days"
	}
	if m, ok := Lookup(metric); ok {
		return m.Label + " was " + d
	}
	return "The number was " + d
}
