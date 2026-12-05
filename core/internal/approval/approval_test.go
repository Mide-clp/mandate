package approval

import (
	"errors"
	"testing"
	"time"
)

var caps = []float64{0.40, 0.40, 0.60, 0.60}

func TestQuote(t *testing.T) {
	cases := []struct {
		name    string
		recent  []float64
		usd     float64
		max     float64
		typical bool
		basis   string
	}{
		{"no history uses caps", nil, 2, 2, false,
			"The agent has not looked into a problem yet, fewer than 3, so the estimate is the most the agent's limits allow, $2.00."},
		{"one row uses caps", []float64{0.5}, 2, 2, false,
			"The agent has looked into a problem only once, fewer than 3, so the estimate is the most the agent's limits allow, $2.00."},
		{"three rows use the median", []float64{0.9, 0.7, 1.1}, 0.9, 2, true,
			"Estimated from the middle cost of the last 3 times the agent looked into a problem, $0.90. The most it cost was $1.10, and the agent's limits allow at most $2.00."},
		{"even count averages the middle", []float64{0.6, 0.8, 1.0, 3.0}, 0.9, 3, true,
			"Estimated from the middle cost of the last 4 times the agent looked into a problem, $0.90. The most it cost was $3.00, and the agent's limits allow at most $2.00."},
	}
	for _, c := range cases {
		e := Quote(c.recent, caps)
		if e.USD != c.usd || e.MaxUSD != c.max || e.Typical != c.typical || e.Basis != c.basis {
			t.Errorf("%s: %+v", c.name, e)
		}
	}
}

func TestNeeds(t *testing.T) {
	e := Estimate{USD: 1.2}
	cases := []struct {
		s    Setting
		wait bool
	}{
		{Setting{On: false, USD: 0}, false},
		{Setting{On: true, USD: 0}, true},
		{Setting{On: true, USD: 1}, true},
		{Setting{On: true, USD: 1.5}, false},
	}
	for _, c := range cases {
		if w, s := Needs(e, c.s); w != c.wait || s == "" {
			t.Errorf("%+v: wait %v %q", c.s, w, s)
		}
	}
}

func TestDecide(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 2, 0, 0, time.UTC)
	o, err := Decide(Approve, Open, Estimate{USD: 1.2}, "", now)
	if err != nil || o.Status != Approved || o.Sentence != "You approved the agent's look at an estimated $1.20." {
		t.Errorf("approve %+v %v", o, err)
	}
	o, err = Decide(Skip, Open, Estimate{}, "[Operator Name]", now)
	if err != nil || o.Status != Rejected || o.By != "[Operator Name]" || o.Sentence != "[Operator Name] skipped the agent's look. The rule stays broken." {
		t.Errorf("skip %+v %v", o, err)
	}
	if _, err := Decide("reopen", Open, Estimate{}, "", now); !errors.Is(err, ErrBadDecision) {
		t.Errorf("bad decision %v", err)
	}
	if _, err := Decide(Approve, Approved, Estimate{}, "", now); !errors.Is(err, ErrNotOpen) {
		t.Errorf("closed gate %v", err)
	}
}
