package sure

import (
	"math/rand"
	"testing"
)

func c(kind string, supports bool, verdict string) Claim {
	return Claim{Kind: kind, Supports: supports, Kept: true, Verdict: verdict}
}

func TestKindsSumTo100(t *testing.T) {
	sum := 0.0
	for _, k := range Kinds {
		sum += k.Max
	}
	if sum != 100 {
		t.Fatalf("kinds sum to %v", sum)
	}
}

func TestScore(t *testing.T) {
	full := []Claim{c("price", true, ""), c("price", true, ""), c("depth", true, ""), c("depth", true, ""),
		c("flow", true, ""), c("flow", true, ""), c("holders", true, ""), c("context", true, "")}
	cases := []struct {
		name                      string
		claims                    []Claim
		support, deduction, total float64
	}{
		{"nothing", nil, 0, 0, 0},
		{"full coverage, no attacks", full, 100, 0, 100},
		{"half coverage of price", []Claim{c("price", true, "")}, 12.5, 0, 12.5},
		{"contra halves a kind", []Claim{c("depth", true, ""), c("depth", true, ""), c("depth", false, ""), c("depth", false, "")}, 12.5, 0, 12.5},
		{"one refuted of eight", append(append([]Claim{}, full[:7]...), c("context", true, "refuted")), 100, 12.5, 87.5},
		{"weakened counts half", append(append([]Claim{}, full[:7]...), c("context", true, "weakened")), 100, 6.3, 93.7},
		{"unverifiable takes nothing", append(append([]Claim{}, full[:7]...), c("context", true, "unverifiable")), 100, 0, 100},
		{"haircut capped at half", []Claim{c("holders", true, "refuted")}, 15, 7.5, 7.5},
		{"dropped claims do not count", []Claim{{Kind: "price", Supports: true, Kept: false}}, 0, 0, 0},
		{"unknown kind ignored", []Claim{c("vibes", true, "")}, 0, 0, 0},
	}
	for _, tc := range cases {
		r := Score(tc.claims)
		if r.Support != tc.support || r.Deduction != tc.deduction || r.Total != tc.total || r.Version != Version {
			t.Errorf("%s: support %v deduction %v total %v, want %v %v %v", tc.name, r.Support, r.Deduction, r.Total, tc.support, tc.deduction, tc.total)
		}
		if len(r.Parts) != len(Kinds) || r.Sentence == "" {
			t.Errorf("%s: parts %d sentence %q", tc.name, len(r.Parts), r.Sentence)
		}
	}
}

func TestDeterministic(t *testing.T) {
	claims := []Claim{c("price", true, ""), c("depth", false, ""), c("flow", true, "weakened"), c("holders", true, ""), c("context", false, "refuted")}
	want := Score(claims)
	for i := 0; i < 20; i++ {
		shuffled := append([]Claim{}, claims...)
		rand.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		if got := Score(shuffled); got.Total != want.Total || got.Sentence != want.Sentence {
			t.Fatalf("order changed the score: %v vs %v", got.Total, want.Total)
		}
	}
}
