package monitor

import (
	"slices"
	"testing"
	"time"
)

func f(v float64) *float64      { return &v }
func tp(t time.Time) *time.Time { return &t }

var (
	t0   = time.Date(2026, 12, 13, 8, 5, 0, 0, time.UTC)
	hour = time.Hour
	rule = Rule{Metric: "largest_position_share", Op: "lte", Threshold: 0.4, Required: 3}
)

func kinds(evs []Event) []string {
	out := []string{}
	for _, e := range evs {
		out = append(out, e.Kind)
	}
	return out
}

// TestThreeRules restates the three rules of evaluate_predicate in
// worker/worker/thesis/monitor.py (harness 6053522e), one case each, written
// from the harness lines before the Go code.
func TestThreeRules(t *testing.T) {
	building := State{State: Tripping, TripCount: 2, FirstTripAt: tp(t0), LastCountedAt: tp(t0.Add(hour))}

	// Rule 1 (lines 626-630): no reading means unevaluable; it returns
	// before any count changes. Never a breach, never a reset.
	r := Evaluate(rule, building, Observation{Reason: "prices disagree"}, t0.Add(2*hour), hour)
	if r.State.State != Unevaluable || r.State.TripCount != 2 || r.Counted || r.Compared ||
		!r.State.FirstTripAt.Equal(t0) || !r.State.LastCountedAt.Equal(t0.Add(hour)) {
		t.Fatalf("rule 1: %+v", r)
	}
	if r.Sentence != "Could not check: prices disagree. The count stays at 2 checks in a row." {
		t.Errorf("rule 1 sentence: %q", r.Sentence)
	}

	// Rule 2 (lines 659-665): a false comparison resets the streak to zero
	// and the state to holding.
	r = Evaluate(rule, building, Observation{Value: f(0.39)}, t0.Add(2*hour), hour)
	if r.State.State != Holding || r.State.TripCount != 0 || r.State.FirstTripAt != nil || !r.Compared || r.Breach {
		t.Fatalf("rule 2: %+v", r)
	}
	if !slices.Equal(kinds(r.Events), []string{EvReset}) {
		t.Errorf("rule 2 events: %v", kinds(r.Events))
	}

	// Rule 3 (lines 669 and 680): a true comparison counts at most once
	// per window and breaches when trip_count >= required and elapsed
	// hours >= min_hours.
	same := Evaluate(rule, building, Observation{Value: f(0.52)}, t0.Add(hour+30*time.Minute), hour)
	if same.Counted || same.State.TripCount != 2 || same.State.State != Tripping {
		t.Fatalf("rule 3, same window: %+v", same)
	}
	next := Evaluate(rule, building, Observation{Value: f(0.52)}, t0.Add(2*hour), hour)
	if !next.Counted || next.State.TripCount != 3 || next.State.State != Breached {
		t.Fatalf("rule 3, next window: %+v", next)
	}
	if !slices.Equal(kinds(next.Events), []string{EvBreached}) {
		t.Errorf("rule 3 events: %v", kinds(next.Events))
	}
	if next.Sentence != "The biggest token was 52.0% of the treasury, above the 40% limit, on 3 checks in a row." {
		t.Errorf("rule 3 sentence: %q", next.Sentence)
	}
}

func TestEvaluateTable(t *testing.T) {
	cases := []struct {
		name      string
		rule      Rule
		prev      State
		obs       Observation
		now       time.Time
		state     string
		count     int
		counted   bool
		events    []string
		firstTrip *time.Time
	}{
		{"first trip", rule, State{State: Holding}, Observation{Value: f(0.45)}, t0,
			Tripping, 1, true, []string{EvTripped}, tp(t0)},
		{"holding stays quiet", rule, State{State: Holding}, Observation{Value: f(0.3)}, t0,
			Holding, 0, false, []string{}, nil},
		{"min hours holds the breach back", Rule{Metric: "runway_months", Op: "gte", Threshold: 9, Required: 2, MinHours: 4},
			State{State: Tripping, TripCount: 1, FirstTripAt: tp(t0), LastCountedAt: tp(t0)}, Observation{Value: f(8)}, t0.Add(hour),
			Tripping, 2, true, []string{}, tp(t0)},
		{"min hours met", Rule{Metric: "runway_months", Op: "gte", Threshold: 9, Required: 2, MinHours: 4},
			State{State: Tripping, TripCount: 2, FirstTripAt: tp(t0), LastCountedAt: tp(t0.Add(hour))}, Observation{Value: f(8)}, t0.Add(4 * hour),
			Breached, 3, true, []string{EvBreached}, tp(t0)},
		{"recovered from breach", rule, State{State: Breached, TripCount: 3, FirstTripAt: tp(t0), LastCountedAt: tp(t0)},
			Observation{Value: f(0.39)}, t0.Add(hour), Holding, 0, false, []string{EvRecovered}, nil},
		{"breach continues without a second event", rule, State{State: Breached, TripCount: 3, FirstTripAt: tp(t0), LastCountedAt: tp(t0)},
			Observation{Value: f(0.5)}, t0.Add(hour), Breached, 4, true, []string{}, tp(t0)},
		{"data gap inside a breach does not re-breach", rule, State{State: Unevaluable, TripCount: 3, FirstTripAt: tp(t0), LastCountedAt: tp(t0)},
			Observation{Value: f(0.5)}, t0.Add(hour), Breached, 4, true, []string{}, tp(t0)},
		{"unevaluable event once", rule, State{State: Unevaluable, TripCount: 0}, Observation{Reason: "CoinGecko did not answer"}, t0,
			Unevaluable, 0, false, []string{}, nil},
		{"unknown op is could not check", Rule{Metric: "runway_months", Op: "ne", Threshold: 9, Required: 3},
			State{State: Holding}, Observation{Value: f(8)}, t0, Unevaluable, 0, false, []string{EvUnevaluable}, nil},
		{"required one breaches at once", Rule{Metric: "authority_live", Op: "eq", Threshold: 0, Required: 1},
			State{State: Holding}, Observation{Value: f(1)}, t0, Breached, 1, true, []string{EvTripped, EvBreached}, tp(t0)},
	}
	for _, c := range cases {
		r := Evaluate(c.rule, c.prev, c.obs, c.now, hour)
		if r.State.State != c.state || r.State.TripCount != c.count || r.Counted != c.counted {
			t.Errorf("%s: state %s count %d counted %v; want %s %d %v", c.name, r.State.State, r.State.TripCount, r.Counted, c.state, c.count, c.counted)
		}
		if !slices.Equal(kinds(r.Events), c.events) {
			t.Errorf("%s: events %v, want %v", c.name, kinds(r.Events), c.events)
		}
		if (c.firstTrip == nil) != (r.State.FirstTripAt == nil) || (c.firstTrip != nil && !c.firstTrip.Equal(*r.State.FirstTripAt)) {
			t.Errorf("%s: first trip %v, want %v", c.name, r.State.FirstTripAt, c.firstTrip)
		}
		if r.Sentence == "" {
			t.Errorf("%s: no sentence", c.name)
		}
	}
}

func TestSameWindow(t *testing.T) {
	a := time.Date(2026, 12, 13, 10, 0, 5, 0, time.UTC)
	if !SameWindow(a, a.Add(59*time.Minute), hour) {
		t.Error("10:00 and 10:59 share the hour")
	}
	if SameWindow(a, a.Add(time.Hour), hour) {
		t.Error("10:00 and 11:00 are different hours")
	}
	if !SameWindow(a, a.Add(5*hour), 0) {
		t.Error("a zero window falls back to one UTC day")
	}
}
