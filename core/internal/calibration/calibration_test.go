package calibration

import (
	"testing"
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
}
