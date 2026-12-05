package scoring

import "testing"

func TestNoEvidenceScoresZero(t *testing.T) {
	r := Score(nil)
	if r.Total != 0 || r.Penalty != 0 {
		t.Fatalf("want 0/0, got %+v", r)
	}
	if len(r.Components) != len(Components) {
		t.Fatalf("every component must be reported, got %d", len(r.Components))
	}
}

func TestFullPrimaryCoverageEarnsMax(t *testing.T) {
	var rows []Row
	for i := 0; i < 3; i++ {
		rows = append(rows, Row{"project_quality", "primary", true})
	}
	r := Score(rows)
	if got := r.Components["project_quality"].Points; got != 14 {
		t.Fatalf("want 14, got %v", got)
	}
	if r.Total != 14 {
		t.Fatalf("want total 14, got %v", r.Total)
	}
}

func TestContradictionDiscounts(t *testing.T) {
	rows := []Row{
		{"liquidity", "primary", true},
		{"liquidity", "primary", true},
		{"liquidity", "primary", false},
	}
	r := Score(rows)
	// coverage 1.0 (2 of target 2), factor 2/3 -> 10 * 0.667 = 6.7
	if got := r.Components["liquidity"].Points; got != 6.7 {
		t.Fatalf("want 6.7, got %v", got)
	}
}

func TestSocialOnlyEvidenceIsWeak(t *testing.T) {
	rows := []Row{{"traction", "social", true}, {"traction", "social", true}}
	r := Score(rows)
	// support 0.5 of target 3 -> coverage 0.167 -> 15 * 0.167 = 2.5
	if got := r.Components["traction"].Points; got != 2.5 {
		t.Fatalf("want 2.5, got %v", got)
	}
}

func TestRiskPenaltyIsCapped(t *testing.T) {
	var rows []Row
	for i := 0; i < 10; i++ {
		rows = append(rows, Row{"risk", "primary", true})
	}
	for i := 0; i < 3; i++ {
		rows = append(rows, Row{"traction", "primary", true})
	}
	r := Score(rows)
	if r.Penalty != MaxRiskPenalty {
		t.Fatalf("want penalty %v, got %v", MaxRiskPenalty, r.Penalty)
	}
	if r.Total != 0 {
		t.Fatalf("total cannot go below zero, got %v", r.Total)
	}
}

func TestUnsupportedRiskDoesNotPenalise(t *testing.T) {
	r := Score([]Row{{"risk", "primary", false}})
	if r.Penalty != 0 {
		t.Fatalf("a contradicted risk must not penalise, got %v", r.Penalty)
	}
}

// A stock is scored on the equity components (summing to 100), a coin on
// the crypto ones; the same rows score differently by what they inform.
func TestScoreForStock(t *testing.T) {
	sum := 0.0
	for _, c := range EquityComponents {
		sum += c.Max
	}
	if sum != 100 {
		t.Fatalf("equity components sum to %v", sum)
	}
	rows := []Row{{"fundamentals", "primary", true}, {"fundamentals", "primary", true}, {"fundamentals", "primary", true},
		{"valuation", "primary", true}, {"insider_flows", "primary", false}, {"risk", "primary", true}}
	st := ScoreFor("stock", rows)
	if st.Version != EquityVersion || st.Components["fundamentals"].Points != 16 || st.Penalty != 5 {
		t.Fatalf("stock %+v", st)
	}
	if _, ok := st.Components["traction"]; ok {
		t.Fatal("a crypto component on a stock")
	}
	cr := ScoreFor("token", rows)
	if cr.Version != Version || cr.Components["traction"].Max == 0 || cr.Total != 0 {
		t.Fatalf("token %+v", cr)
	}
}
