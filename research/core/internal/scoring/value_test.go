package scoring

import (
	"math"
	"strings"
	"testing"
)

func f64(v float64) *float64 { return &v }

func TestValueFromScenarios(t *testing.T) {
	v := Value(ValueInput{Direction: "undervalued", Confidence: 0.8, Mispricing: 1,
		Scenarios: []Scenario{{Name: "bear", Probability: 0.25, ImpliedChangePct: f64(-30)}, {Name: "base", Probability: 0.5, ImpliedChangePct: f64(60)}, {Name: "bull", Probability: 0.25, ImpliedChangePct: f64(150)}}})
	if v.Basis != "scenarios" || v.GapPct != 60 {
		t.Fatalf("basis %s gap %.1f", v.Basis, v.GapPct)
	}
	if v.Band != "likely" || v.Confidence != 0.8 {
		t.Fatalf("band %s confidence %.3f", v.Band, v.Confidence)
	}
	// the scenarios spread (63.6) is wider than the likely band (32.5): it wins
	if math.Abs(v.WidthPct-63.6) > 0.1 {
		t.Fatalf("width %.1f", v.WidthPct)
	}
	if v.LowPct == nil || *v.LowPct > 0 {
		t.Fatalf("a range that wide reaches below the price: low %v", v.LowPct)
	}
	if v.Word != Undervalued {
		t.Fatalf("word %s (the range crosses the price, so not strongly)", v.Word)
	}
	if v.Score <= 50 {
		t.Fatalf("score %.1f", v.Score)
	}
}

func TestValueStronglyNeedsTheRangeAbovePrice(t *testing.T) {
	v := Value(ValueInput{Direction: "undervalued", Confidence: 0.95, Mispricing: 1, GapText: "undervalued by about 80%"})
	if v.Basis != "gap_text" || v.GapPct != 80 || v.Band != "very likely" {
		t.Fatalf("%+v", v)
	}
	if v.LowPct == nil || *v.LowPct <= 0 || v.Word != StronglyUndervalued {
		t.Fatalf("word %s low %v", v.Word, v.LowPct)
	}
}

func TestValueOvervaluedSentence(t *testing.T) {
	// price 100% above fair value: fair value is half the price
	v := Value(ValueInput{Direction: "overvalued", Confidence: 0.7, Mispricing: 1, GapText: "trades at 2x its peers"})
	if v.GapPct != -50 {
		t.Fatalf("gap %.1f", v.GapPct)
	}
	if v.Word != StronglyOvervalued {
		t.Fatalf("word %s high %v", v.Word, v.HighPct)
	}
	if v.Score >= 50 {
		t.Fatalf("score %.1f", v.Score)
	}
}

func TestValueDirectionOnlyIsOneBand(t *testing.T) {
	v := Value(ValueInput{Direction: "undervalued", Confidence: 0.55, GapText: "undervalued, size unclear"})
	if v.Basis != "direction" || v.GapPct != DefaultBandPct || v.Word != Undervalued {
		t.Fatalf("%+v", v)
	}
	// no mispricing evidence halves the confidence
	if v.Confidence != 0.275 || v.Band != "unlikely" {
		t.Fatalf("confidence %.3f band %s", v.Confidence, v.Band)
	}
}

func TestValueUnratedHasNoRange(t *testing.T) {
	v := Value(ValueInput{Direction: "undervalued", Confidence: 0.1, GapText: "a third"})
	if v.Band != "unrated" || v.LowPct != nil || v.HighPct != nil {
		t.Fatalf("%+v", v)
	}
	if v.Word != Undervalued || v.GapPct != 33.3 {
		t.Fatalf("word %s gap %.1f", v.Word, v.GapPct)
	}
}

func TestValueNeutralAndEmpty(t *testing.T) {
	if v := Value(ValueInput{Direction: "neutral", Confidence: 0.9, Mispricing: 1}); v.Word != Neutral || v.Score != 50 || v.GapPct != 0 {
		t.Fatalf("%+v", v)
	}
	if v := Value(ValueInput{}); v.Word != Neutral || v.Basis != "none" || v.Band != "unrated" {
		t.Fatalf("%+v", v)
	}
}

func TestValueRiskPenaltyLowersOnlyUpside(t *testing.T) {
	in := ValueInput{Direction: "undervalued", Confidence: 0.8, Mispricing: 1, GapText: "40%"}
	clean := Value(in)
	in.RiskPenalty = 30
	risky := Value(in)
	if !(risky.Score < clean.Score) || risky.Word != clean.Word {
		t.Fatalf("clean %.1f risky %.1f", clean.Score, risky.Score)
	}
	over := Value(ValueInput{Direction: "overvalued", Confidence: 0.8, Mispricing: 1, GapText: "40%", RiskPenalty: 30})
	over0 := Value(ValueInput{Direction: "overvalued", Confidence: 0.8, Mispricing: 1, GapText: "40%"})
	if over.Score != over0.Score {
		t.Fatalf("risk changed an overvalued figure: %.1f vs %.1f", over.Score, over0.Score)
	}
}

func TestHaircutWidensTheRange(t *testing.T) {
	a := Value(ValueInput{Direction: "undervalued", Confidence: 0.7, Mispricing: 1, GapText: "50%"})
	b := Value(ValueInput{Direction: "undervalued", Confidence: 0.7, Mispricing: 1, GapText: "50%", Haircut: 0.2})
	if !(b.WidthPct > a.WidthPct) {
		t.Fatalf("haircut width %.1f vs %.1f", b.WidthPct, a.WidthPct)
	}
}

func TestGapNumber(t *testing.T) {
	cases := map[string]float64{"undervalued by about a third": 33.3, "35 percent upside": 35, "3x peers": 200, "half": 50, "12.5%": 12.5}
	for s, want := range cases {
		if got, ok := gapNumber(s); !ok || got != want {
			t.Errorf("%q: %.1f %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "none", "no gap found", "unclear"} {
		if _, ok := gapNumber(s); ok {
			t.Errorf("%q read a number", s)
		}
	}
}

func TestBandFor(t *testing.T) {
	cases := map[float64]string{0.95: "very likely", 0.9: "likely", 0.7: "likely", 0.66: "as likely as not", 0.33: "as likely as not", 0.2: "unlikely", 0.1: "unlikely", 0.05: "unrated"}
	for c, want := range cases {
		if got := BandFor(c).Word; got != want {
			t.Errorf("%.2f: %s, want %s", c, got, want)
		}
	}
}

func TestFairValueIsTheWeightedTarget(t *testing.T) {
	g := &Grounding{PriceUSD: 0.20, Bases: map[string]float64{"fees": 0.29, "fdv_fees": 0.21, "volume": 0.17}}
	sc := []Scenario{
		{Name: "bear", Probability: 0.3, TargetUSD: f64(0.12), TargetBasis: "volume: peers' median applied to its trading"},
		{Name: "base", Probability: 0.5, TargetUSD: f64(0.21), TargetBasis: "fdv_fees at the peer median"},
		{Name: "bull", Probability: 0.2, TargetUSD: f64(0.29), TargetBasis: "fees, peer median 3.3x"},
	}
	v := Value(ValueInput{Confidence: 0.6, Mispricing: 1, Scenarios: sc, Grounding: g})
	if !v.Grounded || v.FairUSD == nil || math.Abs(*v.FairUSD-0.199) > 1e-9 {
		t.Fatalf("%+v", v)
	}
	if *v.LowUSD != 0.12 || *v.HighUSD != 0.29 || *v.PriceUSD != 0.20 || v.Basis != "targets" {
		t.Fatalf("range %+v", v)
	}
	if strings.Join(v.BasesUsed, ",") != "volume,fdv_fees,fees" {
		t.Fatalf("bases %v", v.BasesUsed)
	}
	if v.Word != Neutral || v.GapPct != -0.5 {
		t.Fatalf("%s %v", v.Word, v.GapPct)
	}
}

func TestNoGroundedTargetNoFairValue(t *testing.T) {
	g := &Grounding{PriceUSD: 0.16, Bases: map[string]float64{"fees": 0.7}}
	moves := []Scenario{{Name: "bear", Probability: 0.33, ImpliedChangePct: f64(-10)}, {Name: "base", Probability: 0.33, ImpliedChangePct: f64(0)},
		{Name: "bull", Probability: 0.34, ImpliedChangePct: f64(10)}}
	unbased := []Scenario{{Name: "bear", Probability: 0.3, TargetUSD: f64(0.1), TargetBasis: "gut feel"},
		{Name: "base", Probability: 0.4, TargetUSD: f64(0.16), TargetBasis: "fees"}, {Name: "bull", Probability: 0.3, TargetUSD: f64(0.3), TargetBasis: "fees"}}
	disordered := []Scenario{{Name: "bear", Probability: 0.3, TargetUSD: f64(0.3), TargetBasis: "fees"},
		{Name: "base", Probability: 0.4, TargetUSD: f64(0.16), TargetBasis: "fees"}, {Name: "bull", Probability: 0.3, TargetUSD: f64(0.1), TargetBasis: "fees"}}
	for name, c := range map[string]struct {
		sc []Scenario
		g  *Grounding
	}{
		"moves only": {moves, g}, "a target with no basis": {unbased, g}, "out of order": {disordered, g},
		"no bases": {unbased, &Grounding{PriceUSD: 0.16, Missing: []string{"DefiLlama has no fees for it"}}},
	} {
		v := Value(ValueInput{Confidence: 0.6, Scenarios: c.sc, Grounding: c.g})
		if v.Grounded || v.FairUSD != nil || v.Word != NotValued || v.NotValuedWhy == "" || v.Score != 50 {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
