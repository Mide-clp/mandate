package replay

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/calibration"
	"github.com/mide-clp/mandate/internal/sizing"
)

const (
	orbt = "Orbt1111PlaceholderMint11111111111111111111"
	usdx = "Usdx1111PlaceholderMint11111111111111111111"
)

var start = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

// history: $1.00 for 40 days, $2.00 for 20 days, then $0.60.
func history() []Point {
	var out []Point
	for i := 0; i < 130; i++ {
		p := 1.0
		switch {
		case i > 60:
			p = 0.6
		case i > 40:
			p = 2.0
		}
		out = append(out, Point{At: start.AddDate(0, 0, i).Add(23 * time.Hour), PriceUSD: p, FactID: int64(1000 + i)})
	}
	return out
}

func inputs(lines ...Line) Inputs {
	return Inputs{
		Tokens: []Token{
			{Mint: orbt, Symbol: "ORBT", Amount: 1000, History: history(), PriceUSD: 0.6, PoolAddress: "Pool1111Placeholder", PoolDepthUSD: 2_000_000, Volume24hUSD: 1_000_000, FeeRate: 0.0025},
			{Mint: usdx, Symbol: "USDX", Amount: 1000, Stable: true, PriceUSD: 1},
		},
		Lines:      lines,
		StableMint: usdx,
		Caps:       sizing.Caps{MaxUSD: 500},
		Now:        start.AddDate(0, 0, 130),
	}
}

var ceiling = Line{Metric: "largest_position_share", Op: "lte", Threshold: 0.6}
var floor = Line{Metric: "price_change_30d", Op: "gte", Threshold: -0.3}

func TestBuildFindsMoments(t *testing.T) {
	cases := []struct {
		name   string
		line   Line
		moment time.Time
		title  string
		sell   float64 // USD of the plan
		limit  string
	}{
		{"over the ceiling", ceiling, start.AddDate(0, 0, 41), "ORBT over the 60% ceiling on 12 July 2026", 200, "today's amounts held at that day's prices"},
		{"under the floor", floor, start.AddDate(0, 0, 61), "ORBT under the -30% floor on 1 August 2026", 500, "largest step the caps allow"},
	}
	for _, c := range cases {
		got := Build(inputs(c.line))
		if len(got) != 1 {
			t.Fatalf("%s: %d cases", c.name, len(got))
		}
		in := got[0].Input
		if !in.Moment.Equal(c.moment) || in.Title != c.title {
			t.Errorf("%s: %s %q", c.name, in.Moment, in.Title)
		}
		if len(in.Plans) != 1 || int(in.Plans[0].SellUSD+0.5) != int(c.sell) || len(in.Plans[0].FactIDs) != 0 {
			t.Errorf("%s: plans %+v", c.name, in.Plans)
		}
		lim := strings.Join(in.Limits, " ")
		if !strings.Contains(lim, "Pool depth and holders are not available for past dates") || !strings.Contains(lim, c.limit) {
			t.Errorf("%s: limits %v", c.name, in.Limits)
		}
	}
}

func TestCaseHoldsNoFactAfterItsMoment(t *testing.T) {
	for _, c := range Build(inputs(ceiling, floor)) {
		end := c.Input.Moment.AddDate(0, 0, 1)
		if len(c.Input.Facts) == 0 {
			t.Fatal("no facts")
		}
		for _, f := range c.Input.Facts {
			if !f.At.Before(end) {
				t.Errorf("%s: fact %d dated %s is after the moment", c.Input.Title, f.ID, f.At)
			}
		}
		b, _ := json.Marshal(c.Input)
		for _, w := range []string{"value_7d", "value_30d", "line_ok", "results"} {
			if strings.Contains(string(b), w) {
				t.Errorf("%s: the input shows %s", c.Input.Title, w)
			}
		}
	}
}

func TestOutcomesAndScore(t *testing.T) {
	c := Build(inputs(ceiling))[0]
	byAction := map[calibration.Action]Outcome{}
	for _, o := range c.Outcomes {
		byAction[o.Action] = o
	}
	p, d, e := byAction[calibration.Propose], byAction[calibration.Decline], byAction[calibration.Escalate]
	if p.Value30d == nil || d.Value30d == nil || *d.Value30d != 1600 || *e.Value30d != *d.Value30d {
		t.Fatalf("outcomes %+v %+v", p, d)
	}
	if *p.Value30d <= *d.Value30d {
		t.Errorf("selling before the fall should keep more value: %v vs %v", *p.Value30d, *d.Value30d)
	}
	if *d.Value7d != 3000 {
		t.Errorf("7-day hold %v", *d.Value7d)
	}
	s := Score(c, calibration.Propose)
	if !s.Agent.Passed || s.Baseline.Passed {
		t.Errorf("score %+v", s)
	}
	b := Tally([]Scored{s, Score(c, calibration.Decline)})
	if b.Passed != 1 || b.Total != 2 || b.DoNothingPassed != 0 {
		t.Errorf("board %+v", b)
	}
	if b.Sentence != "The agent passed 1 of 2 replayed cases; doing nothing passed 0 of 2." {
		t.Errorf("%q", b.Sentence)
	}
}

func TestNoCaseWithoutThirtyDaysAfter(t *testing.T) {
	in := inputs(ceiling)
	in.Now = start.AddDate(0, 0, 60) // the breach on day 41 has only 19 days after it
	if got := Build(in); len(got) != 0 {
		t.Errorf("%d cases", len(got))
	}
	if Tally(nil).Sentence != "No replayed case has been run yet." {
		t.Error("empty tally")
	}
}
