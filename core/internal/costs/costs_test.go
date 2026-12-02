package costs

import (
	"math"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)

func rows() []Row {
	return []Row{
		{Role: "market", USD: 0.30, At: now.Add(-2 * time.Hour), RunID: 27},
		{Role: "token", USD: 0.25, At: now.Add(-2 * time.Hour), RunID: 27},
		{Role: "challenger", USD: 0.40, At: now.Add(-time.Hour), RunID: 27},
		{Role: "memo", USD: 0.35, At: now.Add(-time.Hour), RunID: 27},
		{Role: "market", USD: 0.20, At: now.AddDate(0, 0, -1), RunID: 26},
		{Role: "ask", USD: 0.05, At: now.AddDate(0, -1, 0)},
	}
}

func TestSpend(t *testing.T) {
	sp := SpendToday(rows(), now)
	if math.Abs(sp.Total-1.30) > 1e-9 || sp.ByRole["market"] != 0.30 || sp.Calls["market"] != 1 {
		t.Errorf("spend %+v", sp)
	}
	if m := MonthToDate(rows(), now); math.Abs(m-1.50) > 1e-9 {
		t.Errorf("month %v", m)
	}
	avg, n, ok := AveragePerRun(rows())
	if !ok || n != 2 || math.Abs(avg-0.75) > 1e-9 {
		t.Errorf("avg %v %d %v", avg, n, ok)
	}
}

func TestHolds(t *testing.T) {
	sp := SpendToday(rows(), now)
	l := Compute(Budget{DailyUSD: 5, RoleShare: map[string]float64{"challenger": 0.08}}, sp, now)
	h := l.Holds()
	if len(h) != 1 || h["challenger"].Sentence != "The challenger role reached its $0.40 share of today's budget, so it is waiting for budget until 14 Dec 00:00 UTC." {
		t.Errorf("holds %+v", h)
	}
	l = Compute(Budget{DailyUSD: 1.30}, sp, now)
	h = l.Holds()
	if !l.AtCap || len(h) != len(Roles) || h["memo"].Sentence != "Today's AI budget of $1.30 is spent, so new work is waiting for budget until 14 Dec 00:00 UTC." {
		t.Errorf("at cap %+v", h)
	}
	l = Compute(Budget{DailyUSD: 2}, sp, now)
	if ok, s := l.CanStart(1.0); ok || s == "" {
		t.Errorf("can start over the left: %v %q", ok, s)
	}
	if ok, _ := l.CanStart(0.5); !ok {
		t.Error("cannot start within the left")
	}
}

func TestProposalCap(t *testing.T) {
	cases := []struct {
		filed, max int
		ok         bool
		want       string
	}{
		{0, 2, true, "0 of 2 proposals filed today."},
		{1, 2, true, "1 of 2 proposals filed today."},
		{2, 2, false, "2 proposals were filed today, the cap of 2 proposals a day, so this one is not filed."},
		{0, 0, false, "The cap on proposals per day is zero, so no proposal can be filed."},
	}
	for _, c := range cases {
		ok, s := ProposalCap(c.filed, c.max)
		if ok != c.ok || s != c.want {
			t.Errorf("%d/%d: %v %q", c.filed, c.max, ok, s)
		}
	}
}
