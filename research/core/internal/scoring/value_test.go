package scoring

import (
	"math"
	"testing"
)

func f64(v float64) *float64 { return &v }

func TestValueFromScenarios(t *testing.T) {
	v := Value(ValueInput{Direction: "undervalued", Confidence: 0.8, Mispricing: 1,
		Scenarios: []Scenario{{"bear", 0.25, f64(-30)}, {"base", 0.5, f64(60)}, {"bull", 0.25, f64(150)}}})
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
