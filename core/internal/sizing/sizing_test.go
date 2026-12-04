package sizing

import (
	"math"
	"strings"
	"testing"
)

func orbtInput() Input {
	return Input{
		Metric: "largest_position_share", Op: "lte", Threshold: 0.4,
		Sell:     Asset{Mint: "Orbt1111", Symbol: "ORBT", PriceUSD: 0.4803, ValueUSD: 1290300, FactIDs: []int64{3}},
		Buy:      Asset{Mint: "Usdc1111", Symbol: "USDC", PriceUSD: 1, FactIDs: []int64{1}},
		TotalUSD: 2481300, StableUSD: 942900, MonthlyBurnUSD: 84000,
		Pool: Pool{Address: "Pool1111A", DepthUSD: 2_980_000, Volume24hUSD: 4_162_258, FeeRate: 0.0025, FactIDs: []int64{20}},
		Caps: Caps{MaxUSD: 100_000},
	}
}

func checkCaps(t *testing.T, in Input, r Result) {
	t.Helper()
	c := in.Caps.withDefaults()
	for _, p := range r.Plans {
		if !p.WithinCaps {
			if p.RefusedReason == "" {
				t.Errorf("plan %s refused without a reason", p.Label)
			}
			continue
		}
		if p.PoolShare > c.MaxPoolShare+1e-9 || p.VolumeShare > c.MaxVolumeShare+1e-9 || p.SellUSD > c.MaxUSD+1e-6 {
			t.Errorf("plan %s breaks a cap: pool %v volume %v usd %v", p.Label, p.PoolShare, p.VolumeShare, p.SellUSD)
		}
		if p.Sentence == "" || p.ReadingAfter == nil {
			t.Errorf("plan %s has no sentence or reading after", p.Label)
		}
	}
}

func TestStepWhenFullFixDoesNotFit(t *testing.T) {
	in := orbtInput()
	r := Size(in)
	if r.NoPlan {
		t.Fatalf("no plan: %s", r.Reason)
	}
	checkCaps(t, in, r)
	if len(r.Plans) != 3 || r.Plans[0].WithinCaps || r.Plans[0].Label != "A" {
		t.Fatalf("plans %+v", r.Plans)
	}
	b := r.Plans[1]
	if b.Label != "B" || math.Abs(b.PoolShare-0.02) > 1e-9 || r.CapLimit != "2% of what the pool holds" {
		t.Errorf("plan B %+v, cap %s", b, r.CapLimit)
	}
	if b.RestoresLine || b.Step != 1 || b.Steps < 2 || *b.ReadingAfter < 0.49 || *b.ReadingAfter > 0.5 {
		t.Errorf("plan B step %d of %d after %v", b.Step, b.Steps, *b.ReadingAfter)
	}
	if !strings.Contains(b.Sentence, "still outside the 40% limit: sale 1 of") {
		t.Errorf("plan B sentence %q", b.Sentence)
	}
	if want := "Sells $59,600 of ORBT. The sale itself would push ORBT's price down about 4.1%."; !strings.HasPrefix(b.Sentence, want) {
		t.Errorf("plan B sentence %q, want it to open %q", b.Sentence, want)
	}
	if b.Name != "Largest sale allowed" || r.Plans[0].Name != "Full sale" || r.Plans[2].Name != "Half of that" {
		t.Errorf("names %q, %q, %q", r.Plans[0].Name, b.Name, r.Plans[2].Name)
	}
	if !strings.HasPrefix(r.Plans[0].RefusedReason, "Too big: this sale is $") || !strings.Contains(r.Plans[0].RefusedReason, ", and your limit for one fix is $59,600.") {
		t.Errorf("refused %q", r.Plans[0].RefusedReason)
	}
	if b.PriceImpactPct <= 0 || b.PriceImpactPct > 5 {
		t.Errorf("impact %v", b.PriceImpactPct)
	}
}

func TestFullFixFits(t *testing.T) {
	in := orbtInput()
	in.TotalUSD, in.Sell.ValueUSD = 2481300, 1000000 // 40.3%, just over
	in.Caps.MaxUSD = 1_000_000
	r := Size(in)
	checkCaps(t, in, r)
	if r.NoPlan || len(r.Plans) != 2 || !r.Plans[0].RestoresLine || r.Plans[0].Steps != 1 {
		t.Fatalf("result %+v", r)
	}
	if after := *r.Plans[0].ReadingAfter; after > 0.4 || after < 0.399 {
		t.Errorf("after %v", after)
	}
	if r.Plans[1].Steps != 2 || r.Plans[1].RestoresLine {
		t.Errorf("half plan %+v", r.Plans[1])
	}
}

func TestRunway(t *testing.T) {
	in := orbtInput()
	in.Metric, in.Op, in.Threshold = "runway_months", "gte", 12
	in.Caps.MaxUSD = 1_000_000
	in.Pool.DepthUSD = 20_000_000
	r := Size(in)
	checkCaps(t, in, r)
	if r.NoPlan || !r.Plans[0].RestoresLine || *r.Plans[0].ReadingAfter < 12 {
		t.Fatalf("runway %+v", r)
	}
}

func TestNoPlan(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*Input)
		reason string
	}{
		{"thin pool", func(in *Input) { in.Pool.DepthUSD = 4000 }, "the largest sale allowed (2% of what the pool holds) is $80, under the smallest sale worth proposing, $100."},
		{"no volume", func(in *Input) { in.Pool.Volume24hUSD = 0 }, "the largest sale allowed (10% of a day's trading) is $0, under the smallest sale worth proposing, $100."},
		{"no proposal cap", func(in *Input) { in.Caps.MaxUSD = 0 }, "the largest sale allowed (your limit for one fix) is $0, under the smallest sale worth proposing, $100."},
		{"inside", func(in *Input) { in.Threshold = 0.6 }, "the rule is within its limit, so no sale is needed."},
		{"other measure", func(in *Input) { in.Metric = "days_to_exit" }, "sales are sized only for \"Runway\" and \"No token too big\", and \"Can sell within a week\" has no sale that brings it back within its limit."},
	}
	for _, c := range cases {
		in := orbtInput()
		c.edit(&in)
		r := Size(in)
		if !r.NoPlan || r.Reason != c.reason || len(r.Plans) != 0 {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
}

func TestImpactConstantProduct(t *testing.T) {
	p := Pool{ReserveSell: 1000, ReserveBuy: 1000}
	out, imp := Impact(p, 1, 1, 10)
	if math.Abs(out-1000*10/1010.0) > 1e-9 || math.Abs(imp-(1-out/10)*100) > 1e-9 {
		t.Errorf("out %v impact %v", out, imp)
	}
}

func TestPriceMove(t *testing.T) {
	// $1,000,000 deep at $1: 500,000 tokens a side. Selling 25,000 moves the
	// price by 1 − (500,000 / 525,000)² ≈ 9.3%.
	p := Pool{DepthUSD: 1_000_000}
	got, ok := PriceMove(p, 1, 25_000)
	if !ok || math.Abs(got-9.297) > 0.01 {
		t.Fatalf("move %.3f %v", got, ok)
	}
	if _, ok := PriceMove(Pool{}, 1, 10); ok {
		t.Fatal("no depth must not be known")
	}
	if got, ok := PriceMove(p, 1, 0); !ok || got != 0 {
		t.Fatalf("nothing sold %v %v", got, ok)
	}
}
