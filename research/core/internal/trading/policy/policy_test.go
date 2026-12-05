package policy

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

// good is a set of inputs that promotes under the default parameters; each
// test changes one thing.
func good() Inputs {
	return Inputs{
		Report: Report{ID: "r1", ScoreTotal: 72, Confidence: 0.7, Direction: "long", CreatedAt: t0.Add(-2 * time.Hour),
			Components: map[string]float64{"liquidity": 8, "onchain": 7}},
		Subject: Subject{ID: "s1", Kind: "memecoin", Chain: "solana", Mint: "Mint111"},
		Token: Token{Known: true, MintAuthorityDisabled: true, FreezeAuthorityDisabled: true, TopHoldersPct: 12,
			OrganicScore: 60, Holders: 1500, LiquidityUSD: 50000, SOLPriceUSD: 200, Decimals: 6},
		Quote:  &Quote{InAmountLamports: 50_000_000, OutAmount: 1_000_000_000, PriceImpactPct: 0.3, SlippageBps: 100},
		Book:   Book{OpenPositions: 1, ExposureSOL: 0.1, RealisedTodaySOL: 0, WalletSOL: 1, WalletKnown: true},
		Params: DefaultParams(),
		Mode:   ModePaper,
		Now:    t0,
	}
}

func gateByName(d Decision, name string) GateResult {
	for _, g := range d.Gates {
		if g.Name == name {
			return g
		}
	}
	return GateResult{Name: name, Detail: "missing"}
}

func TestGoodInputsPromote(t *testing.T) {
	d := V1(good())
	if !d.Promote() {
		t.Fatalf("expected promote, got %s: %v", d.Decision, d.Reasons)
	}
	if d.SizeSOL <= 0 || d.SizeSOL > 0.1 {
		t.Fatalf("size %v out of range", d.SizeSOL)
	}
	if len(d.Gates) != 14 {
		t.Fatalf("expected 14 gates, got %d", len(d.Gates))
	}
	for _, g := range d.Gates {
		if !g.Passed {
			t.Errorf("gate %s failed: %s", g.Name, g.Detail)
		}
	}
	if d.Components["liquidity"] != 8 {
		t.Errorf("components not carried: %v", d.Components)
	}
}

func TestEachGate(t *testing.T) {
	cases := []struct {
		name string
		gate string
		mut  func(*Inputs)
	}{
		{"halt on", GateHalt, func(in *Inputs) { in.Halt = true }},
		{"mode off", GateMode, func(in *Inputs) { in.Mode = "off" }},
		{"mode empty", GateMode, func(in *Inputs) { in.Mode = "" }},
		{"open position on subject", GateCaps, func(in *Inputs) { in.Book.HasOpenPosition = true }},
		{"too many open", GateCaps, func(in *Inputs) { in.Book.OpenPositions = 5 }},
		{"exposure at cap", GateCaps, func(in *Inputs) { in.Book.ExposureSOL = 0.5 }},
		{"daily loss reached", GateCaps, func(in *Inputs) { in.Book.RealisedTodaySOL = -0.2 }},
		{"report too old", GateAge, func(in *Inputs) { in.Report.CreatedAt = t0.Add(-49 * time.Hour) }},
		{"report from the future", GateAge, func(in *Inputs) { in.Report.CreatedAt = t0.Add(time.Hour) }},
		{"score below minimum", GateScore, func(in *Inputs) { in.Report.ScoreTotal = 54.9 }},
		{"confidence below minimum", GateConfidence, func(in *Inputs) { in.Report.Confidence = 0.49 }},
		{"bearish report", GateDirection, func(in *Inputs) { in.Report.Direction = "short" }},
		{"mint authority live", GateAuthorities, func(in *Inputs) { in.Token.MintAuthorityDisabled = false }},
		{"freeze authority live", GateAuthorities, func(in *Inputs) { in.Token.FreezeAuthorityDisabled = false }},
		{"top holders over cap", GateTopHolders, func(in *Inputs) { in.Token.TopHoldersPct = 25.1 }},
		{"suspicious", GateSuspicious, func(in *Inputs) { in.Token.Suspicious = true }},
		{"organic score low", GateOrganic, func(in *Inputs) { in.Token.OrganicScore = 29 }},
		{"holders low", GateHolders, func(in *Inputs) { in.Token.Holders = 199 }},
		{"liquidity low", GateLiquidity, func(in *Inputs) { in.Token.LiquidityUSD = 1999 }},
		{"sol price unknown", GateLiquidity, func(in *Inputs) { in.Token.SOLPriceUSD = 0 }},
		{"no route", GateImpact, func(in *Inputs) { in.Quote = nil }},
		{"impact over hard cap", GateImpact, func(in *Inputs) { in.Quote.PriceImpactPct = 3.01 }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := good()
			c.mut(&in)
			d := V1(in)
			if d.Promote() {
				t.Fatalf("expected no, got promote: %v", d.Reasons)
			}
			g := gateByName(d, c.gate)
			if g.Passed {
				t.Fatalf("gate %s should have failed; gates %+v", c.gate, d.Gates)
			}
			found := false
			for _, r := range d.Reasons {
				if strings.HasPrefix(r, c.gate+":") {
					found = true
				}
			}
			if !found {
				t.Fatalf("reasons do not name gate %s: %v", c.gate, d.Reasons)
			}
			if len(d.Gates) != 14 {
				t.Fatalf("every gate must be reported even after a failure, got %d", len(d.Gates))
			}
		})
	}
}

func TestUnknownTokenFailsEveryTokenGate(t *testing.T) {
	in := good()
	in.Token = Token{}
	d := V1(in)
	if d.Promote() {
		t.Fatal("unknown token must not promote")
	}
	for _, name := range []string{GateAuthorities, GateTopHolders, GateSuspicious, GateOrganic, GateHolders, GateLiquidity} {
		if gateByName(d, name).Passed {
			t.Errorf("gate %s passed without token data", name)
		}
	}
}

func TestCapsClipSize(t *testing.T) {
	t.Run("exposure clips", func(t *testing.T) {
		in := good()
		in.Book.ExposureSOL = 0.47 // 0.03 left under the 0.5 cap
		d := V1(in)
		if !d.Promote() || d.SizeSOL != 0.03 {
			t.Fatalf("expected promote at 0.03, got %s %v: %v", d.Decision, d.SizeSOL, d.Reasons)
		}
	})
	t.Run("daily loss clips", func(t *testing.T) {
		in := good()
		in.Book.RealisedTodaySOL = -0.17 // 0.03 of loss left under the 0.2 cap
		d := V1(in)
		if !d.Promote() || d.SizeSOL != 0.03 {
			t.Fatalf("expected promote at 0.03, got %s %v: %v", d.Decision, d.SizeSOL, d.Reasons)
		}
	})
	t.Run("wallet clips", func(t *testing.T) {
		in := good()
		in.Book.WalletSOL = 0.05 // minus the 0.02 reserve
		d := V1(in)
		if !d.Promote() || d.SizeSOL != 0.03 {
			t.Fatalf("expected promote at 0.03, got %s %v: %v", d.Decision, d.SizeSOL, d.Reasons)
		}
	})
	t.Run("unknown wallet does not clip", func(t *testing.T) {
		in := good()
		in.Book.WalletKnown = false
		in.Book.WalletSOL = 0
		if d := V1(in); !d.Promote() {
			t.Fatalf("unknown wallet must not block: %v", d.Reasons)
		}
	})
	t.Run("below minimum position is a no", func(t *testing.T) {
		in := good()
		in.Book.ExposureSOL = 0.495 // 0.005 left, under the 0.01 minimum
		d := V1(in)
		if d.Promote() {
			t.Fatal("expected no")
		}
		if gateByName(d, GateCaps).Passed == false {
			t.Fatal("caps gate itself should pass; the clip is the reason")
		}
		if !strings.Contains(strings.Join(d.Reasons, " "), "below the minimum position") {
			t.Fatalf("reason missing: %v", d.Reasons)
		}
	})
	t.Run("max position holds", func(t *testing.T) {
		in := good()
		in.Report.ScoreTotal = 100
		in.Report.Confidence = 1
		d := V1(in)
		if d.SizeSOL != 0.1 {
			t.Fatalf("size %v should be the max position", d.SizeSOL)
		}
	})
}

func TestImpactHalvesOnce(t *testing.T) {
	in := good()
	base := V1(in).SizeSOL
	in.Quote.PriceImpactPct = 1.5 // over the 1.0 soft cap, under the 3.0 hard cap
	d := V1(in)
	if !d.Promote() || !d.Halved {
		t.Fatalf("expected a halved promote, got %s halved=%v: %v", d.Decision, d.Halved, d.Reasons)
	}
	if d.SizeSOL != round9(base/2) {
		t.Fatalf("size %v is not half of %v", d.SizeSOL, base)
	}
	in.Quote.PriceImpactPct = 2.9
	if d2 := V1(in); d2.SizeSOL != d.SizeSOL {
		t.Fatalf("halving must happen once, got %v then %v", d.SizeSOL, d2.SizeSOL)
	}
}

func TestSizeCurve(t *testing.T) {
	p := DefaultParams()
	if f := curveFraction(p, p.MinScore, p.MinConfidence); f != p.SizeCurve.Floor {
		t.Fatalf("at the minimums the fraction is the floor, got %v", f)
	}
	if f := curveFraction(p, p.SizeCurve.ScoreFull, p.SizeCurve.ConfidenceFull); f != 1 {
		t.Fatalf("at full score and confidence the fraction is 1, got %v", f)
	}
	if f := curveFraction(p, 100, 1); f != 1 {
		t.Fatalf("above full it stays 1, got %v", f)
	}
	if f := curveFraction(p, 0, 0); f != p.SizeCurve.Floor {
		t.Fatalf("below the minimums it stays at the floor, got %v", f)
	}
	last := -1.0
	for s := 50.0; s <= 100; s += 2.5 {
		f := curveFraction(p, s, 0.7)
		if f < last {
			t.Fatalf("not monotone in score at %v: %v < %v", s, f, last)
		}
		last = f
	}
	last = -1
	for c := 0.4; c <= 1; c += 0.05 {
		f := curveFraction(p, 72, c)
		if f < last {
			t.Fatalf("not monotone in confidence at %v: %v < %v", c, f, last)
		}
		last = f
	}
	in := good()
	in.Report.ScoreTotal, in.Report.Confidence = 72, 0.7
	// score term (72-55)/(85-55) = 0.5667, confidence term (0.7-0.5)/(0.9-0.5) = 0.5
	want := round9(0.1 * (0.25 + 0.75*(17.0/30.0)*0.5))
	if d := V1(in); d.SizeSOL != want {
		t.Fatalf("size %v, want %v", d.SizeSOL, want)
	}
	convex := p
	convex.SizeCurve.Exponent = 2
	if a, b := curveFraction(convex, 72, 0.7), curveFraction(p, 72, 0.7); a >= b {
		t.Fatalf("exponent 2 should sit under exponent 1 mid-curve: %v >= %v", a, b)
	}
}

func TestManualOverridesSoftGatesOnly(t *testing.T) {
	in := good()
	in.Manual = true
	in.Report.ScoreTotal = 40
	in.Report.Confidence = 0.2
	in.Report.CreatedAt = t0.Add(-100 * time.Hour)
	d := V1(in)
	if !d.Promote() {
		t.Fatalf("manual promote should override score, confidence and age: %v", d.Reasons)
	}
	for _, name := range []string{GateScore, GateConfidence, GateAge} {
		g := gateByName(d, name)
		if g.Passed || !g.Overridden {
			t.Errorf("gate %s should be recorded as failed and overridden: %+v", name, g)
		}
	}
	in.Token.Suspicious = true
	if d := V1(in); d.Promote() {
		t.Fatal("manual promote must not override the suspicious flag")
	}
	in.Token.Suspicious = false
	in.Halt = true
	if d := V1(in); d.Promote() {
		t.Fatal("manual promote must not override the halt")
	}
	in.Halt = false
	in.Book.ExposureSOL = 0.5
	if d := V1(in); d.Promote() {
		t.Fatal("manual promote must not override the exposure cap")
	}
}

func TestDeterminism(t *testing.T) {
	in := good()
	a := V1(in)
	for i := 0; i < 50; i++ {
		b := V1(in)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("run %d differs:\n%+v\n%+v", i, a, b)
		}
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(V1(good()))
	if string(ja) != string(jb) {
		t.Fatal("JSON of two runs differs")
	}
}

func TestRegistry(t *testing.T) {
	fn, ok := Get("v1")
	if !ok || fn == nil {
		t.Fatal("v1 not registered")
	}
	if _, ok := Get("v999"); ok {
		t.Fatal("unknown version found")
	}
	if vs := Versions(); len(vs) == 0 || vs[0] != "v1" {
		t.Fatalf("versions %v", vs)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("double registration must panic")
		}
	}()
	Register("v1", V1)
}

func TestParamsJSONTags(t *testing.T) {
	b, _ := json.Marshal(DefaultParams())
	for _, key := range []string{"max_position_sol", "max_exposure_sol", "daily_loss_sol", "min_score", "min_confidence",
		"max_price_impact_pct", "min_liquidity_sol", "max_report_age_hours", "size_curve", "max_top_holder_pct", "slippage_bps"} {
		if !strings.Contains(string(b), `"`+key+`"`) {
			t.Errorf("params JSON lacks %s: %s", key, b)
		}
	}
	var back Params
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, DefaultParams()) {
		t.Fatalf("params do not round trip: %v", err)
	}
}

// v1 refused the final review's own words, so it refused every real report;
// v2 lets undervalued through and still refuses neutral and overvalued, with
// every other gate the same (22 Oct 2026).
func TestV2LetsUndervaluedThrough(t *testing.T) {
	for _, c := range []struct {
		dir    string
		v1, v2 bool
	}{{"undervalued", false, true}, {"neutral", false, false}, {"overvalued", false, false}, {"long", true, true}, {"", true, true}} {
		in := good()
		in.Report.Direction = c.dir
		if got := gateByName(V1(in), GateDirection).Passed; got != c.v1 {
			t.Errorf("v1 %q: %v", c.dir, got)
		}
		d2 := V2(in)
		if got := gateByName(d2, GateDirection).Passed; got != c.v2 {
			t.Errorf("v2 %q: %v", c.dir, got)
		}
		if d2.Version != "v2" {
			t.Errorf("version %q", d2.Version)
		}
	}
	in := good()
	in.Report.Direction = "undervalued"
	if !V2(in).Promote() {
		t.Fatal("v2 with good inputs and an undervalued report should promote")
	}
}
