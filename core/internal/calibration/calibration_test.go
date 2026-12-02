package calibration

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestScore(t *testing.T) {
	out := Outcome{Results: map[Action]float64{Propose: 0.08, Decline: -0.05, Escalate: 0.02}}
	cases := []struct {
		a      Action
		passed bool
		median float64
		reason string
	}{
		{Propose, true, -0.015, ""},
		{Escalate, true, 0.015, ""},
		{Decline, false, 0.05, ""},
		{"buy", false, 0, `"buy" is not one of propose, decline or escalate`},
	}
	for _, c := range cases {
		v := Score(out, c.a)
		if v.Passed != c.passed || v.Reason != c.reason || (c.reason == "" && (v.Median < c.median-1e-12 || v.Median > c.median+1e-12)) {
			t.Errorf("%s: %+v", c.a, v)
		}
	}
	if v := Score(Outcome{Results: map[Action]float64{Propose: 1}}, Propose); v.Passed || v.Reason != "the outcome has no alternative" {
		t.Errorf("no alternative %+v", v)
	}
	if v := Score(Outcome{Results: map[Action]float64{Propose: 1, Decline: 0}}, Escalate); v.Passed || v.Reason == "" {
		t.Errorf("missing result %+v", v)
	}
	if v := ScoreReply(out, json.RawMessage(`{"decision": "propose", "plan_id": 3}`)); !v.Passed {
		t.Errorf("reply %+v", v)
	}
	if v := ScoreReply(out, json.RawMessage(`not json`)); v.Reason != "the reply has no decision" {
		t.Errorf("bad reply %+v", v)
	}
}

func TestFreeze(t *testing.T) {
	moment := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	facts := []FactRef{
		{ID: 5, FetchedAt: moment.Add(-time.Hour)},
		{ID: 3, FetchedAt: moment.Add(-48 * time.Hour)},
		{ID: 9, FetchedAt: moment},                  // at the moment: not before
		{ID: 7, FetchedAt: moment.Add(time.Minute)}, // after: hidden
		{ID: 5, FetchedAt: moment.Add(-time.Hour)},
	}
	if got := Freeze(facts, moment); !slices.Equal(got, []int64{3, 5}) {
		t.Errorf("frozen %v", got)
	}
	c := NewCase(4, moment, facts, Outcome{})
	if !slices.Equal(c.FactIDs, []int64{3, 5}) || c.BreachID != 4 {
		t.Errorf("case %+v", c)
	}
}

func TestTally(t *testing.T) {
	p, n, s := Tally([]Verdict{{Passed: true}, {Passed: false}, {Passed: true}})
	if p != 2 || n != 3 || s != "Passed 2 of 3 cases." {
		t.Errorf("%d %d %q", p, n, s)
	}
	if _, _, s := Tally(nil); s != "No case has been run yet." {
		t.Errorf("%q", s)
	}
}
