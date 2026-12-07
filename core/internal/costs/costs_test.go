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
	if len(h) != 1 || h["challenger"].Sentence != "Doubter is paused until 14 Dec 00:00 UTC. Hourly checks still run." {
		t.Errorf("holds %+v", h)
	}
	l = Compute(Budget{DailyUSD: 1.30}, sp, now)
	h = l.Holds()
	if !l.AtCap || len(h) != len(Roles) || h["memo"].Sentence != "Closer looks are paused until 14 Dec 00:00 UTC. Hourly checks still run." {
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
