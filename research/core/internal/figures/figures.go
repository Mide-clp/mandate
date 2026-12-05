// Package figures says what a thesis condition compared, in plain words
// (operator, 18 Oct 2026: "for when thesis breaks, we don't see the data
// compared, for instance pump thesis just broke, but I don't know by what
// figures it does").
//
// Every place a condition appears (the position card, the position file, the
// asset page, the exit prompt and condition notifications, the daily review)
// reads one Reading: what the condition measures (the facts registry's plain
// label, so a revenue claim measured by total value locked shows it), the
// rule, the latest reading and when it was read, the reading at lock, the
// gap to the bar and the streak. The numbers travel as numbers and the
// words beside them, so the console never parses text.
//
// The worker formats the same way (worker/worker/thesis/figures.py); the
// cases in testdata/readings.json keep the two equal.
package figures

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed metric_labels.json
var labelsJSON []byte

// Metric is one registry metric as the core knows it: its plain label and
// its unit. Written by the worker (python -m worker.facts.labels).
type Metric struct {
	Label string `json:"label"`
	Unit  string `json:"unit"`
	// Retired is why a metric is no longer read ("" for a live one): a
	// condition on it is faulty and the thesis compiler may not choose it.
	Retired string `json:"retired,omitempty"`
}

var (
	metricsOnce sync.Once
	metrics     map[string]Metric
)

// Metrics is the registry's table of labels and units.
func Metrics() map[string]Metric {
	metricsOnce.Do(func() {
		metrics = map[string]Metric{}
		_ = json.Unmarshal(labelsJSON, &metrics)
	})
	return metrics
}

// MetricLabel is what a metric measures in plain words; the metric name
// itself when the registry does not know it.
func MetricLabel(metric string) string {
	if m, ok := Metrics()[metric]; ok && m.Label != "" {
		return m.Label
	}
	return metric
}

// MetricUnit is the registry's unit for a metric, else the fallback.
func MetricUnit(metric, fallback string) string {
	if m, ok := Metrics()[metric]; ok && m.Unit != "" {
		return m.Unit
	}
	return fallback
}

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

// Money is a dollar figure: $347.5M, $1.20B, $23,700, $4.95, $0.004413.
func Money(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	switch {
	case v >= 1e12:
		return fmt.Sprintf("%s$%.2fT", sign, v/1e12)
	case v >= 1e9:
		return fmt.Sprintf("%s$%.2fB", sign, v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%s$%.1fM", sign, v/1e6)
	case v >= 1000:
		return sign + "$" + commas(v)
	case v >= 1:
		return fmt.Sprintf("%s$%.2f", sign, v)
	case v == 0:
		return "$0"
	}
	return sign + "$" + small(v)
}

// small is a number under one to four significant digits, rounded, with no
// exponent: 0.004413.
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

// Value is a reading in its unit: money, a percent, a multiple, an index,
// a count, days, or yes and no.
func Value(v float64, unit string) string {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "usd", "$", "dollars":
		return Money(v)
	case "percent", "pct", "%", "percentage", "pct_change", "percentile":
		if math.Abs(v) >= 100 {
			return fmt.Sprintf("%.0f%%", v)
		}
		return trim(fmt.Sprintf("%.1f", v)) + "%"
	case "ratio", "x", "multiple":
		a := math.Abs(v)
		switch {
		case a >= 100:
			return fmt.Sprintf("%.0fx", v)
		case a >= 10:
			return trim(fmt.Sprintf("%.1f", v)) + "x"
		}
		return trim(fmt.Sprintf("%.2f", v)) + "x"
	case "index":
		return trim(fmt.Sprintf("%.1f", v))
	case "score":
		return fmt.Sprintf("%.2f", v)
	case "count":
		return commas(v)
	case "days", "day":
		n := commas(v)
		if n == "1" || n == "-1" {
			return n + " day"
		}
		return n + " days"
	case "boolean", "bool":
		if v >= 0.5 {
			return "yes"
		}
		return "no"
	}
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return fmt.Sprintf("%.2fB", v/1e9)
	case a >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case a >= 1000:
		return commas(v)
	case a >= 1:
		return trim(fmt.Sprintf("%.2f", v))
	}
	return small(v)
}

// When is a reading's time: "16 Oct 22:11" (UTC).
func When(t time.Time) string { return t.UTC().Format("2 Jan 15:04") }

// Day is a reading's day: "16 Oct" (UTC).
func Day(t time.Time) string { return t.UTC().Format("2 Jan") }

// Name is a condition's id as a name: revenue_floor is "Revenue floor".
func Name(id string) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(id, "_", " "), "-", " "))
	if s == "" {
		return "A condition"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- the rule ----

// OpWords is how a rule breaks: "breaks below", "breaks on a fall past".
func OpWords(op string) string {
	switch op {
	case "lt":
		return "breaks below"
	case "lte":
		return "breaks at or below"
	case "gt":
		return "breaks above"
	case "gte":
		return "breaks at or above"
	case "eq":
		return "breaks at"
	case "ne":
		return "breaks away from"
	case "pct_change_lt":
		return "breaks on a fall past"
	case "pct_change_gt":
		return "breaks on a rise past"
	}
	return "breaks at"
}

// Under says a rule breaks when the figure goes under its bar (a floor).
func Under(op string) bool { return op == "lt" || op == "lte" }

// Over says a rule breaks when the figure goes over its bar (a ceiling).
func Over(op string) bool { return op == "gt" || op == "gte" }

// PctOp is a rule on the change from a baseline.
func PctOp(op string) bool { return op == "pct_change_lt" || op == "pct_change_gt" }

// Breaches says whether a value breaks the rule (lt, lte, gt, gte, eq,
// ne; a pct_change rule on the change from its baseline).
func Breaches(op string, v, threshold float64, baseline *float64) (bool, bool) {
	switch op {
	case "lt":
		return v < threshold, true
	case "lte":
		return v <= threshold, true
	case "gt":
		return v > threshold, true
	case "gte":
		return v >= threshold, true
	case "eq":
		return math.Abs(v-threshold) <= 1e-9*math.Max(1, math.Abs(threshold)), true
	case "ne":
		return math.Abs(v-threshold) > 1e-9*math.Max(1, math.Abs(threshold)), true
	case "pct_change_lt", "pct_change_gt":
		if baseline == nil || *baseline == 0 {
			return false, false
		}
		ch := (v - *baseline) / math.Abs(*baseline) * 100
		if op == "pct_change_lt" {
			return ch < threshold, true
		}
		return ch > threshold, true
	}
	return false, false
}

// ---- the reading ----

// Words are a reading's parts as the screen says them.
type Words struct {
	// Measures: "Measures: total value locked".
	Measures string `json:"measures"`
	// Rule: "breaks below $400.0M".
	Rule string `json:"rule"`
	// Latest: "$347.5M on 16 Oct 22:11"; "" before the first reading.
	Latest string `json:"latest"`
	// AtLock: "$349.7M at lock" ("when written" for a thesis version).
	AtLock string `json:"at_lock"`
	// Gap: "13.1% below the floor".
	Gap string `json:"gap"`
	// Streak: "2 of 2 checks below".
	Streak string `json:"streak"`
	// Line: the whole of it in one sentence, the body of a notification.
	Line string `json:"line"`
}

// Reading is what one condition compared. Hard conditions fill the
// figures; a soft one carries the judge's verdict and its reason.
type Reading struct {
	Kind          string     `json:"kind"`
	MetricLabel   string     `json:"metric_label"`
	OpWords       string     `json:"op_words"`
	Threshold     *float64   `json:"threshold"`
	Unit          string     `json:"unit"`
	LastValue     *float64   `json:"last_value"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	ValueAtLock   *float64   `json:"value_at_lock"`
	// GapPct is how far the latest reading sits from the bar, as a percent
	// of the bar (negative under it); for a rule on the change from a
	// baseline, the change itself.
	GapPct   *float64 `json:"gap_pct"`
	Streak   int      `json:"streak"`
	Needed   int      `json:"needed"`
	Baseline *float64 `json:"baseline,omitempty"`
	// Verdict and Reason: a soft condition's judge ("not occurred", and
	// why, or the source it read).
	Verdict string `json:"verdict,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Words   Words  `json:"words"`
}

// Input is a condition as stored: its claim, kind, spec and live state.
type Input struct {
	ID          string
	Kind        string
	Claim       string
	Spec        []byte
	State       string
	LastValue   *string
	LastChecked *time.Time
	LastReason  string
	TripCount   int
	Needed      int
	// AtWord names the reading kept from when the condition was set: "at
	// lock" for a trade's lock, "when written" for a thesis version.
	AtWord string
}

// Spec is the part of a condition's spec the figures read.
type Spec struct {
	Metric      string   `json:"metric"`
	Op          string   `json:"op"`
	Unit        string   `json:"unit"`
	Threshold   *float64 `json:"-"`
	AtFreeze    *float64 `json:"-"`
	Baseline    *float64 `json:"-"`
	Persistence struct {
		Checks *int `json:"consecutive_checks"`
	} `json:"persistence"`
}

func num(raw json.RawMessage) *float64 {
	var f float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if g, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				return &g
			}
		}
		return nil
	}
	return &f
}

// ParseSpec reads a stored spec.
func ParseSpec(raw []byte) Spec {
	var s Spec
	_ = json.Unmarshal(raw, &s)
	var r struct {
		Threshold json.RawMessage `json:"threshold"`
		AtFreeze  json.RawMessage `json:"value_at_freeze"`
		Baseline  json.RawMessage `json:"baseline"`
		Params    struct {
			Baseline json.RawMessage `json:"baseline"`
		} `json:"params"`
	}
	_ = json.Unmarshal(raw, &r)
	s.Threshold, s.AtFreeze, s.Baseline = num(r.Threshold), num(r.AtFreeze), num(r.Baseline)
	if s.Baseline == nil {
		s.Baseline = num(r.Params.Baseline)
	}
	return s
}

// unitOf is the unit a reading is said in: the registry's, else the spec's.
func unitOf(s Spec) string { return MetricUnit(s.Metric, s.Unit) }

// sideWord is where a reading sits against the bar, for the streak.
func sideWord(op string) string {
	switch {
	case Under(op):
		return "below"
	case Over(op):
		return "above"
	}
	return "past the bar"
}

// barNoun: a floor, a ceiling or a bar.
func barNoun(op string) string {
	switch {
	case Under(op):
		return "floor"
	case Over(op):
		return "ceiling"
	}
	return "bar"
}

func checksWord(n int) string {
	if n == 1 {
		return "1 check"
	}
	return fmt.Sprintf("%d checks", n)
}

// Build is the reading of one condition.
func Build(in Input) Reading {
	at := in.AtWord
	if at == "" {
		at = "at lock"
	}
	if in.Kind == "soft" {
		r := Reading{Kind: "soft", MetricLabel: "judged from the news", Unit: "event", LastCheckedAt: in.LastChecked, Streak: in.TripCount, Needed: max(in.Needed, 1)}
		if in.LastValue != nil {
			r.Verdict = *in.LastValue
		}
		r.Reason = strings.TrimSpace(in.LastReason)
		r.Words.Measures = "Judged from the news against its rubric"
		switch {
		case r.Verdict == "" && in.LastChecked == nil:
			r.Words.Latest = ""
		case in.LastChecked != nil:
			v := r.Verdict
			if v == "" {
				v = "no verdict"
			}
			r.Words.Latest = "The judge said " + v + " on " + When(*in.LastChecked)
		}
		if r.Streak > 0 {
			r.Words.Streak = fmt.Sprintf("%d of %d checks", r.Streak, r.Needed)
		}
		line := Name(in.ID) + ": "
		if r.Words.Latest == "" {
			line += "not judged yet."
		} else {
			line += strings.ToLower(r.Words.Latest[:1]) + r.Words.Latest[1:] + "."
		}
		if r.Reason != "" {
			line += " " + strings.TrimSuffix(r.Reason, ".") + "."
		}
		r.Words.Line = line
		return r
	}
	s := ParseSpec(in.Spec)
	unit := unitOf(s)
	r := Reading{Kind: "hard", MetricLabel: MetricLabel(s.Metric), OpWords: OpWords(s.Op), Threshold: s.Threshold, Unit: unit,
		LastCheckedAt: in.LastChecked, ValueAtLock: s.AtFreeze, Streak: in.TripCount, Needed: max(in.Needed, 1), Baseline: s.Baseline}
	if in.LastValue != nil {
		if f, err := strconv.ParseFloat(strings.TrimSpace(*in.LastValue), 64); err == nil {
			r.LastValue = &f
		}
	}
	if s.Metric == "" {
		r.MetricLabel = "no metric named"
	}
	r.Words.Measures = "Measures: " + r.MetricLabel
	// the rule
	if s.Threshold != nil {
		if PctOp(s.Op) {
			r.Words.Rule = fmt.Sprintf("%s %s", r.OpWords, Value(math.Abs(*s.Threshold), "percent"))
			if s.Baseline != nil {
				r.Words.Rule += " from " + Value(*s.Baseline, unit)
			}
		} else {
			r.Words.Rule = r.OpWords + " " + Value(*s.Threshold, unit)
		}
	} else {
		r.Words.Rule = "has no number to break at"
	}
	if r.LastValue != nil {
		r.Words.Latest = Value(*r.LastValue, unit)
		if in.LastChecked != nil {
			r.Words.Latest += " on " + When(*in.LastChecked)
		}
	}
	if s.AtFreeze != nil {
		r.Words.AtLock = Value(*s.AtFreeze, unit) + " " + at
	}
	// the gap
	if r.LastValue != nil && s.Threshold != nil {
		v, t := *r.LastValue, *s.Threshold
		switch {
		case PctOp(s.Op) && s.Baseline != nil && *s.Baseline != 0:
			ch := (v - *s.Baseline) / math.Abs(*s.Baseline) * 100
			r.GapPct = &ch
			dir := "up"
			if ch < 0 {
				dir = "down"
			}
			r.Words.Gap = fmt.Sprintf("%s %s from %s", dir, Value(math.Abs(ch), "percent"), Value(*s.Baseline, unit))
		case (Under(s.Op) || Over(s.Op)) && t != 0:
			g := (v - t) / math.Abs(t) * 100
			r.GapPct = &g
			side := "above"
			if g < 0 {
				side = "below"
			}
			r.Words.Gap = fmt.Sprintf("%s %s the %s", Value(math.Abs(g), "percent"), side, barNoun(s.Op))
		}
	}
	r.Words.Streak = fmt.Sprintf("%d of %d checks %s", r.Streak, r.Needed, sideWord(s.Op))
	r.Words.Line = hardLine(in, s, r, at)
	return r
}

// hardLine: "Revenue floor: total value locked read $347.5M on 16 Oct,
// below the $400.0M floor (2 checks in a row). At lock it read $349.7M."
func hardLine(in Input, s Spec, r Reading, at string) string {
	name := Name(in.ID)
	unit := r.Unit
	if r.LastValue == nil {
		line := fmt.Sprintf("%s: %s has no reading yet; it %s.", name, r.MetricLabel, r.Words.Rule)
		if in.State == "unevaluable" && strings.TrimSpace(in.LastReason) != "" {
			line = fmt.Sprintf("%s: %s could not be read (%s); it %s.", name, r.MetricLabel, strings.TrimSuffix(strings.TrimSpace(in.LastReason), "."), r.Words.Rule)
		}
		return line
	}
	line := fmt.Sprintf("%s: %s read %s", name, r.MetricLabel, Value(*r.LastValue, unit))
	if in.LastChecked != nil {
		line += " on " + Day(*in.LastChecked)
	}
	if s.Threshold != nil {
		t := *s.Threshold
		switch {
		case PctOp(s.Op):
			if r.Words.Gap != "" {
				line += ", " + r.Words.Gap
			}
			limit := "fall"
			if s.Op == "pct_change_gt" {
				limit = "rise"
			}
			line += fmt.Sprintf(", against a %s limit of %s", limit, Value(math.Abs(t), "percent"))
		case Under(s.Op) || Over(s.Op):
			side := "above"
			if *r.LastValue < t || (*r.LastValue == t && s.Op == "lte") {
				side = "below"
			}
			if *r.LastValue == t && s.Op != "lte" && s.Op != "gte" {
				side = "at"
			}
			line += fmt.Sprintf(", %s the %s %s", side, Value(t, unit), barNoun(s.Op))
		default:
			line += fmt.Sprintf(", against a bar of %s", Value(t, unit))
		}
	}
	if r.Streak > 0 {
		if r.Streak == 1 {
			line += " (1 check)"
		} else {
			line += fmt.Sprintf(" (%s in a row)", checksWord(r.Streak))
		}
	}
	line += "."
	if s.AtFreeze != nil {
		w := "At lock"
		if at != "at lock" {
			w = strings.ToUpper(at[:1]) + at[1:]
		}
		line += fmt.Sprintf(" %s it read %s.", w, Value(*s.AtFreeze, unit))
	}
	return line
}
