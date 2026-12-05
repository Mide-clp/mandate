package retro

import (
	"testing"
)

func deref(f *float64) float64 {
	if f == nil {
		return -999
	}
	return *f
}

func TestSpearman(t *testing.T) {
	cases := []struct {
		name string
		xs   []float64
		ys   []float64
		want float64
		ok   bool
	}{
		{"perfect", []float64{1, 2, 3, 4}, []float64{10, 20, 30, 40}, 1, true},
		{"inverse", []float64{1, 2, 3, 4}, []float64{40, 30, 20, 10}, -1, true},
		{"monotone not linear", []float64{1, 2, 3, 4}, []float64{1, 100, 101, 10000}, 1, true},
		{"ties share ranks", []float64{1, 1, 2, 3}, []float64{5, 5, 7, 9}, 1, true},
		{"constant side", []float64{1, 1, 1}, []float64{1, 2, 3}, 0, false},
		{"too short", []float64{1}, []float64{1}, 0, false},
		{"length mismatch", []float64{1, 2}, []float64{1}, 0, false},
	}
	for _, c := range cases {
		got, ok := Spearman(c.xs, c.ys)
		if ok != c.ok || (ok && !near(got, c.want)) {
			t.Errorf("%s: got %v,%v want %v,%v", c.name, got, ok, c.want, c.ok)
		}
	}
	// A known textbook value: ranks (1,2,3,4,5) against (2,1,4,3,5) gives 0.8.
	if got, _ := Spearman([]float64{1, 2, 3, 4, 5}, []float64{2, 1, 4, 3, 5}); !near(got, 0.8) {
		t.Errorf("textbook case: got %v want 0.8", got)
	}
}

func TestRanksWithTies(t *testing.T) {
	got := ranks([]float64{10, 20, 20, 30})
	want := []float64{1, 2.5, 2.5, 4}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ranks = %v want %v", got, want)
		}
	}
}

func TestMetrics(t *testing.T) {
	b := func(v bool) *bool { return &v }
	t.Run("empty", func(t *testing.T) {
		r := Metrics(nil)
		if r.Items != 0 || r.Spearman != nil || r.MeanBrier != nil || r.PrecisionTopDecile != nil || r.CostPerReport != 0 {
			t.Errorf("empty metrics must be zero: %+v", r)
		}
	})
	t.Run("synthetic batch", func(t *testing.T) {
		// Twenty items: score i*5, excess return rises with score except the
		// two best, which lost; so the top decile (2 items) has precision 0.
		var items []Graded
		for i := 0; i < 20; i++ {
			score := float64(i * 5)
			excess := float64(i) - 5
			if i >= 18 {
				excess = -20
			}
			correct := excess > 0
			brier := Brier(0.5, correct)
			items = append(items, Graded{ReportID: string(rune('a' + i)), HorizonDays: 30, Score: ptr(score),
				ExcessReturnPct: ptr(excess), Brier: ptr(brier), DirectionCorrect: b(correct), CostUSD: 1.5})
		}
		r := Metrics(items)
		if r.Items != 20 || r.Scored != 20 {
			t.Errorf("counts: %+v", r)
		}
		// Eighteen of twenty in rank order and two outliers at the top give a
		// tie-adjusted rho near 0.46.
		if r.Spearman == nil || *r.Spearman < 0.4 || *r.Spearman > 0.5 {
			t.Errorf("mostly monotone batch should have rho near 0.46: %v", deref(r.Spearman))
		}
		if r.PrecisionTopDecile == nil || *r.PrecisionTopDecile != 0 {
			t.Errorf("top decile (2 items) both lost: %v", r.PrecisionTopDecile)
		}
		if r.MeanBrier == nil || !near(*r.MeanBrier, 0.25) {
			t.Errorf("confidence 0.5 gives brier 0.25 whichever way: %v", r.MeanBrier)
		}
		if !near(r.CostPerReport, 1.5) {
			t.Errorf("cost per report: %v", r.CostPerReport)
		}
		// 20 items, excess > 0 for i = 6..17, so 12 of 20 right.
		if r.DirectionAccuracy == nil || !near(*r.DirectionAccuracy, 0.6) {
			t.Errorf("direction accuracy: %v", r.DirectionAccuracy)
		}
	})
	t.Run("missing values are skipped not zeroed", func(t *testing.T) {
		items := []Graded{
			{Score: ptr(10), ExcessReturnPct: ptr(5), CostUSD: 1},
			{Score: nil, ExcessReturnPct: ptr(50), CostUSD: 3},
			{Score: ptr(90), ExcessReturnPct: nil, Brier: ptr(0.1), DirectionCorrect: b(true)},
		}
		r := Metrics(items)
		if r.Scored != 1 || r.Spearman != nil {
			t.Errorf("one scored pair cannot correlate: %+v", r)
		}
		if r.PrecisionTopDecile == nil || *r.PrecisionTopDecile != 1 {
			t.Errorf("single scored item with positive excess: %v", r.PrecisionTopDecile)
		}
		if r.MeanBrier == nil || *r.MeanBrier != 0.1 || r.DirectionAccuracy == nil || *r.DirectionAccuracy != 1 {
			t.Errorf("brier and accuracy over judged items only: %+v", r)
		}
		if !near(r.CostPerReport, 4.0/3) {
			t.Errorf("cost: %v", r.CostPerReport)
		}
	})
	t.Run("top decile rounds up", func(t *testing.T) {
		var items []Graded
		for i := 0; i < 11; i++ {
			items = append(items, Graded{Score: ptr(float64(i)), ExcessReturnPct: ptr(float64(i%2*2 - 1))})
		}
		// 11 items: decile is ceil(1.1) = 2 items, scores 10 and 9 with excess 1 and -1.
		r := Metrics(items)
		if r.PrecisionTopDecile == nil || !near(*r.PrecisionTopDecile, 0.5) {
			t.Errorf("want 0.5, got %v", r.PrecisionTopDecile)
		}
	})
}
