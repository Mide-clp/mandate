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

// Money is a dollar figure: $148,900, $165.40, $0.4803, $0.
func Money(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	switch {
	case v >= 1000:
		return sign + "$" + commas(v)
	case v >= 1:
		return fmt.Sprintf("%s$%.2f", sign, v)
	case v == 0:
		return "$0"
	}
	return sign + "$" + small(v)
}

// Cost is an AI cost in dollars: two decimals from one cent up ("$0.90",
// "$1.20", "$1,204.50"), else Money's significant digits ("$0.0042").
func Cost(v float64) string {
	a := math.Abs(v)
	sign := ""
	if v < 0 {
		sign = "-"
	}
	switch {
	case a >= 1000:
		cents := int64(math.Round(a * 100))
		return fmt.Sprintf("%s$%s.%02d", sign, commas(float64(cents/100)), cents%100)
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
// usd "$148,900" or "$0.4803", share "52.0%", months "11.2 months", days
// "3.1 days", count "2", tokens "2,686,445".
func Display(v float64, unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "usd", "$":
		return Money(v)
	case "share":
		return fmt.Sprintf("%.1f%%", v*100)
	case "percent", "pct", "%":
		return fmt.Sprintf("%.1f%%", v)
	case "months", "month":
		return plural(fmt.Sprintf("%.1f", v), "month", "months")
	case "days", "day":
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
		return plural(trim(fmt.Sprintf("%.1f", v)), "month", "months")
	case "days", "day":
		return plural(trim(fmt.Sprintf("%.1f", v)), "day", "days")
	case "hours", "hour":
		return plural(trim(fmt.Sprintf("%.1f", v)), "hour", "hours")
	}
	return Display(v, unit)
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

// barNoun: a floor or a limit (an upper bound is "the limit", never "the
// ceiling").
func barNoun(op string) string {
	if Floor(op) {
		return "floor"
	}
	return "limit"
}

// bar names the limit: "the 40% limit", "the floor of 9 months".
func bar(op string, threshold float64, unit string) string {
	if unit == "share" || unit == "percent" || unit == "usd" {
		return "the " + Value(threshold, unit) + " " + barNoun(op)
	}
	return "the " + barNoun(op) + " of " + Value(threshold, unit)
}

// Clause is the clause as a sentence: "The largest position stays at or
// below 40% of the treasury."
func Clause(metric, op string, threshold float64, unit string) string {
	m, ok := Lookup(metric)
	if !ok {
		return fmt.Sprintf("The measure %q stays %s %s.", metric, OpWords(op), Value(threshold, unit))
	}
	if unit == "" {
		unit = m.Unit
	}
	if metric == "authority_live" && op == "eq" && threshold == 0 {
		return "No token the treasury holds can still be minted or frozen."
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
	// Gap: "30% above the limit".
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
		r.Words.Latest = Value(v, unit)
		if in.CheckedAt != nil {
			r.Words.Latest += " on " + When(*in.CheckedAt)
		}
		if (Floor(in.Op) || Ceiling(in.Op)) && in.Threshold != 0 {
			g := (v - in.Threshold) / math.Abs(in.Threshold) * 100
			r.GapPct = &g
			side := "above"
			if g < 0 {
				side = "below"
			}
			r.Words.Gap = fmt.Sprintf("%s %s the %s", Value(math.Abs(g), "percent"), side, barNoun(in.Op))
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

// line: "Read 52%, above the 40% limit, on 3 checks in a row over 2
// hours." / "Could not check: prices disagree. The count stays at 3 checks
// in a row."
func line(in Input, r Reading, unit string) string {
	if in.Value == nil {
		if in.State == "unevaluable" || strings.TrimSpace(in.Reason) != "" {
			s := CouldNotCheck(in.Reason)
			if in.TripCount > 0 {
				s += " The count stays at " + r.Words.Streak + "."
			}
			return s
		}
		return "Not checked yet."
	}
	v := *in.Value
	s := "Read " + Value(v, unit)
	if in.Subject != "" {
		s += " for " + in.Subject
	}
	side := "above"
	switch {
	case same(v, in.Threshold):
		side = "at"
	case v < in.Threshold:
		side = "below"
	}
	s += ", " + side + " " + bar(in.Op, in.Threshold, unit)
	if in.TripCount > 0 {
		s += ", on " + r.Words.Streak
	}
	s += "."
	if in.NotCounted {
		s += " This check fell in a window already counted, so the count did not change."
	}
	return s
}
