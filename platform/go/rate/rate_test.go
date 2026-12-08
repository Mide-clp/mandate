package rate

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func TestWilson(t *testing.T) {
	// When k is 0, hi is z^2 / (n + z^2).
	if lo, hi := Wilson(0, 10, Z90); lo != 0 || !near(hi, Z90*Z90/(10+Z90*Z90)) {
		t.Fatalf("0 of 10: %v %v", lo, hi)
	}
	// The interval for k of n mirrors the interval for n-k of n.
	lo1, hi1 := Wilson(7, 20, Z90)
	lo2, hi2 := Wilson(13, 20, Z90)
	if !near(lo1, 1-hi2) || !near(hi1, 1-lo2) || !(lo1 < 0.35 && 0.35 < hi1) {
		t.Fatalf("7 of 20: %v %v; 13 of 20: %v %v", lo1, hi1, lo2, hi2)
	}
	if lo, hi := Wilson(0, 0, Z90); lo != 0 || hi != 1 {
		t.Fatal("n = 0 is the whole range")
	}
	if lo, hi := Wilson(12, 10, Z90); lo > 1 || hi != 1 {
		t.Fatal("k over n is clamped")
	}
}

func TestShareStates(t *testing.T) {
	if s := New(0, 0); s.State() != "none" || s.Reason != NoneYet || s.Value != nil {
		t.Fatalf("%+v", s)
	}
	if s := New(6, 20); s.State() != "counts" || s.Reason != TooFew || s.Value != nil || s.Range() != "" || s.K != 6 || s.N != 20 {
		t.Fatalf("%+v", s)
	}
	s := New(12, 30)
	if s.State() != "rate" || s.Reason != "" || *s.Value != 0.4 || s.Range() == "" {
		t.Fatalf("%+v", s)
	}
	if got := NewAt(3, 5, 5); got.State() != "rate" {
		t.Fatal("own minimum")
	}
	b, _ := json.Marshal(New(6, 20))
	if string(b) != `{"k":6,"n":20,"min":30,"value":null,"lo":null,"hi":null,"reason":"too few"}` {
		t.Fatal(string(b))
	}
}

func TestPct(t *testing.T) {
	for v, want := range map[float64]string{0: "0%", 1: "100%", 0.023: "2.3%", 0.096: "9.6%", 0.0996: "10%", 0.48: "48%",
		0.0004: "under 0.1%", 0.9996: "over 99%", 0.074: "7.4%", 0.355: "36%"} {
		if got := Pct(v); got != want {
			t.Errorf("Pct(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestSince(t *testing.T) {
	first := time.Date(2026, 12, 4, 23, 50, 0, 0, time.UTC)
	s := SinceOf(first, time.Date(2026, 12, 5, 0, 10, 0, 0, time.UTC))
	if s.Day != "2026-12-04" || s.Days != 2 || s.Words() != "4 Dec 2026" {
		t.Fatalf("%+v %s", s, s.Words())
	}
	if SinceOf(time.Time{}, first) != nil {
		t.Fatal("no record is nil")
	}
}
