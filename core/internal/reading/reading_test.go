package reading

import (
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func TestDisplay(t *testing.T) {
	cases := []struct {
		v    float64
		unit string
		want string
	}{
		{148900, "usd", "$148,900"},
		{2481300, "usd", "$2.5 million"},
		{0.4803, "usd", "$0.48"},
		{0.04772, "usd", "$0.048"},
		{165.4, "usd", "$165"},
		{0, "usd", "$0"},
		{0.52, "share", "52.0%"},
		{0.496, "share", "49.6%"},
		{11.225, "months", "11.2 months"},
		{3.1, "days", "3.1 days"},
		{1, "days", "1.0 day"},
		{2, "count", "2"},
		{2686445, "tokens", "2,686,445"},
	}
	for _, c := range cases {
		if got := Display(c.v, c.unit); got != c.want {
			t.Errorf("Display(%v, %q) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
}

// Numbers as people write them: no "about under", commas from $1,000,
// billions and millions with one decimal, two significant figures under a
// dollar, "under a week", "1 time".
func TestNumberWords(t *testing.T) {
	cases := []struct{ got, want string }{
		{Money(16_037_700_000), "$16.0 billion"},
		{Money(24_600_000), "$24.6 million"},
		{Money(1_000), "$1,000"},
		{Money(148_912.4), "$148,912"},
		{Money(0.04772), "$0.048"},
		{Money(0.00771), "$0.0077"},
		{Price(0.9994), "$0.9994"},
		{Exact(0.04772), "$0.04772"},
		{Percent(0.004), "under 0.01%"},
		{Percent(99.96), "100%"},
		{Months(493605.9, true), "more than 10 years"},
		{Months(119.9, true), "119.9 months"},
		{Percent(100), "100%"},
		{Percent(99.94), "99.9%"},
		{Display(0.9997, "share"), "100%"},
		{Value(0.9997, "share"), "100%"},
		{Display(0.04, "months"), "under a week"},
		{Value(0, "months"), "under a week"},
		{Display(0.1, "months"), "0.1 months"},
		{Times(1), "1 time"},
		{Times(2), "2 times"},
		{Times(1.5), "1.5 times"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestValue(t *testing.T) {
	cases := []struct {
		v    float64
		unit string
		want string
	}{
		{0.52, "share", "52%"},
		{0.4, "share", "40%"},
		{0.496, "share", "49.6%"},
		{9, "months", "9 months"},
		{1, "months", "1 month"},
		{5, "days", "5 days"},
	}
	for _, c := range cases {
		if got := Value(c.v, c.unit); got != c.want {
			t.Errorf("Value(%v, %q) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
}

func TestBreaches(t *testing.T) {
	cases := []struct {
		op     string
		v, thr float64
		breach bool
		ok     bool
	}{
		{"lte", 0.52, 0.4, true, true},
		{"lte", 0.4, 0.4, false, true},
		{"lt", 0.4, 0.4, true, true},
		{"gte", 11.2, 9, false, true},
		{"gte", 8.9, 9, true, true},
		{"gt", 9, 9, true, true},
		{"eq", 0, 0, false, true},
		{"eq", 1, 0, true, true},
		{"ne", 1, 0, false, false},
	}
	for _, c := range cases {
		b, ok := Breaches(c.op, c.v, c.thr)
		if b != c.breach || ok != c.ok {
			t.Errorf("Breaches(%s, %v, %v) = %v, %v; want %v, %v", c.op, c.v, c.thr, b, ok, c.breach, c.ok)
		}
	}
}

func TestClause(t *testing.T) {
	cases := []struct {
		metric, op string
		thr        float64
		want       string
	}{
		{"largest_position_share", "lte", 0.4, "The biggest token stays at or below 40% of the treasury."},
		{"runway_months", "gte", 9, "Runway stays at or above 9 months."},
		{"days_to_exit", "lte", 5, "The time to sell the slowest token stays at or below 5 days."},
		{"authority_live", "eq", 0, "Nobody else can make more of a token you hold, or freeze it."},
		{"stable_share", "gte", 0.3, "The stablecoin share stays at or above 30% of the treasury."},
	}
	for _, c := range cases {
		if got := Clause(c.metric, c.op, c.thr, ""); got != c.want {
			t.Errorf("Clause(%s) = %q, want %q", c.metric, got, c.want)
		}
	}
}

func TestBuild(t *testing.T) {
	first := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	at := first.Add(2 * time.Hour)
	cases := []struct {
		name string
		in   Input
		want string
	}{
		{"breached streak", Input{Metric: "largest_position_share", Op: "lte", Threshold: 0.4, State: "breached", Value: f(0.52),
			TripCount: 3, Needed: 3, FirstTripAt: &first, CheckedAt: &at},
			"The biggest token was 52.0% of the treasury, above the 40% limit, on 3 checks in a row."},
		{"holding floor", Input{Metric: "runway_months", Op: "gte", Threshold: 9, State: "holding", Value: f(11.225), CheckedAt: &at},
			"Stablecoins covered 11.2 months of spending, above the minimum of 9 months."},
		{"one check", Input{Metric: "days_to_exit", Op: "lte", Threshold: 5, State: "tripping", Value: f(6.2), Subject: "ORBT",
			TripCount: 1, Needed: 3, FirstTripAt: &at, CheckedAt: &at},
			"ORBT would take 6.2 days to sell, above the limit of 5 days, on 1 check."},
		{"could not check keeps count", Input{Metric: "largest_position_share", Op: "lte", Threshold: 0.4, State: "unevaluable",
			Reason: "prices disagree", TripCount: 3, FirstTripAt: &first, CheckedAt: &at},
			"Could not check: prices disagree. The count stays at 3 checks in a row."},
		{"reason already phrased", Input{Metric: "runway_months", Op: "gte", Threshold: 9, State: "unevaluable",
			Reason: "Could not check: no monthly spend is declared."},
			"Could not check: no monthly spend is declared."},
		{"subject named", Input{Metric: "largest_position_share", Op: "lte", Threshold: 0.4, State: "breached", Value: f(0.52), Subject: "JUP",
			TripCount: 3, Needed: 3, FirstTripAt: &first, CheckedAt: &at},
			"JUP was 52.0% of the treasury, above the 40% limit, on 3 checks in a row."},
		{"stablecoins above minimum", Input{Metric: "stable_share", Op: "gte", Threshold: 0.25, State: "holding", Value: f(0.31), CheckedAt: &at},
			"Stablecoins were 31.0% of the treasury, above the 25% minimum."},
		{"none allowed", Input{Metric: "authority_live", Op: "eq", Threshold: 0, State: "holding", Value: f(0), CheckedAt: &at},
			"Nobody else can make more of any token you hold, or freeze it."},
		{"never read", Input{Metric: "runway_months", Op: "gte", Threshold: 9, State: "holding"}, "Waiting for its first check."},
	}
	for _, c := range cases {
		r := Build(c.in)
		if r.Words.Line != c.want {
			t.Errorf("%s: line = %q, want %q", c.name, r.Words.Line, c.want)
		}
	}
	r := Build(cases[0].in)
	if r.Display != "52.0%" || r.GapPct == nil || *r.GapPct < 29.9 || *r.GapPct > 30.1 {
		t.Errorf("display %q gap %v", r.Display, r.GapPct)
	}
}

func TestMetricsClosedList(t *testing.T) {
	want := []string{"runway_months", "largest_position_share", "days_to_exit", "authority_live",
		"top10_holder_share", "stable_share", "stable_peg_gap", "price_change_30d"}
	ms := Metrics()
	if len(ms) != len(want) {
		t.Fatalf("%d metrics, want %d", len(ms), len(want))
	}
	for i, k := range want {
		if ms[i].Key != k || ms[i].Label == "" || ms[i].Unit == "" {
			t.Errorf("metric %d = %+v, want key %s with label and unit", i, ms[i], k)
		}
	}
}

func TestCost(t *testing.T) {
	cases := map[float64]string{0.9: "$0.90", 1.2: "$1.20", 1204.5: "$1,205", 0.0042: "$0.0042", 0: "$0"}
	for v, want := range cases {
		if got := Cost(v); got != want {
			t.Errorf("Cost(%v) = %q, want %q", v, got, want)
		}
	}
}

// Cross-check finding 9: a figure in days under one day reads in hours, and a
// reading that prints the same as its limit is at the limit.
func TestHoursAndAtLimit(t *testing.T) {
	for _, c := range []struct {
		days float64
		want string
	}{{0.077, "about 2 hours"}, {0.03, "under an hour"}, {0.05, "about 1 hour"}, {0, "under an hour"}, {0.5, "about 12 hours"}} {
		if got := Display(c.days, "days"); got != c.want {
			t.Errorf("Display(%v days) = %q, want %q", c.days, got, c.want)
		}
		if got := Value(c.days, "days"); got != c.want {
			t.Errorf("Value(%v days) = %q, want %q", c.days, got, c.want)
		}
	}
	if got := Display(3.1, "days"); got != "3.1 days" {
		t.Errorf("3.1 days reads %q", got)
	}
	v := 0.39999570024070474
	r := Build(Input{Metric: "largest_position_share", Op: "lte", Threshold: 0.4, Unit: "share", Value: &v, Subject: "JUP", State: "holding"})
	if r.Words.Gap != "Right at your limit: 40.0%, and your limit is 40%" {
		t.Errorf("gap at the limit reads %q", r.Words.Gap)
	}
	if r.Words.Line != "JUP was 40.0% of the treasury, at the 40% limit." {
		t.Errorf("line at the limit reads %q", r.Words.Line)
	}
}
