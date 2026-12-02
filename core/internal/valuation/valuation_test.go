package valuation

import (
	"math"
	"testing"
)

func p(v float64, id int64) *Price { return &Price{USD: v, FactID: id} }

func TestOne(t *testing.T) {
	cases := []struct {
		name string
		in   Input
		flag string
		val  float64 // -1 for none
	}{
		{"agree", Input{Symbol: "ORBT", Raw: 2686445_000000, Decimals: 6, A: p(0.4810, 1), B: p(0.4803, 2)}, FlagOK, 2686445 * 0.4803},
		{"gap at the tolerance", Input{Symbol: "ORBT", Raw: 1_000000, Decimals: 6, A: p(1.03, 1), B: p(1.00, 2)}, FlagOK, 1},
		{"gap over the tolerance", Input{Symbol: "ORBT", Raw: 1_000000, Decimals: 6, A: p(1.031, 1), B: p(1.00, 2)}, FlagPricesDisagree, 1},
		{"market only", Input{Symbol: "SOL", Raw: 1500_000000000, Decimals: 9, B: p(165.40, 3)}, FlagOneSource, 248100},
		{"pools only", Input{Symbol: "SOL", Raw: 1500_000000000, Decimals: 9, A: p(165.40, 3)}, FlagOneSource, 248100},
		{"zero price is no price", Input{Symbol: "DUST", Raw: 5, A: p(0, 1)}, FlagUnpriced, -1},
		{"none", Input{Symbol: "DUST", Raw: 5}, FlagUnpriced, -1},
	}
	for _, c := range cases {
		h := One(c.in, 0)
		if h.Flag != c.flag {
			t.Errorf("%s: flag %s, want %s", c.name, h.Flag, c.flag)
		}
		if c.val < 0 {
			if h.ValueUSD != nil {
				t.Errorf("%s: valued %v", c.name, *h.ValueUSD)
			}
			continue
		}
		if h.ValueUSD == nil || math.Abs(*h.ValueUSD-c.val) > 0.01 {
			t.Errorf("%s: value %v, want %v", c.name, h.ValueUSD, c.val)
		}
		if h.Flag != FlagOK && h.FlagSentence == "" {
			t.Errorf("%s: no flag sentence", c.name)
		}
	}
}

func TestVaultSyntheticScenario(t *testing.T) {
	ins := []Input{
		{Symbol: "USDC", Raw: 612400_000000, Decimals: 6, A: p(1, 1), B: p(1, 2)},
		{Symbol: "USDT", Raw: 330500_000000, Decimals: 6, A: p(1, 3), B: p(1, 4)},
		{Symbol: "ORBT", Raw: 2686445_000000, Decimals: 6, A: p(0.4805, 5), B: p(0.4803, 6)},
		{Symbol: "SOL", Raw: 1500_000000000, Decimals: 9, A: p(165.40, 7), B: p(165.40, 8)},
		{Symbol: "DUST", Raw: 100, Decimals: 0},
	}
	v := Value(ins, 0)
	if v.TotalUSD == nil || math.Abs(*v.TotalUSD-2481300) > 1 {
		t.Fatalf("total %v, want about 2481300", v.TotalUSD)
	}
	if v.TotalNote != "1 holding is unpriced and left out of the total." {
		t.Errorf("note %q", v.TotalNote)
	}
	sum := 0.0
	for _, h := range v.Holdings {
		if h.Share != nil {
			sum += *h.Share
		}
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("shares sum to %v", sum)
	}
	if s := *v.Holdings[2].Share; math.Abs(s-0.52) > 0.001 {
		t.Errorf("ORBT share %v, want 0.52", s)
	}
}
