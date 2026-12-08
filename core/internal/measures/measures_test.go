package measures

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/safety"
)

func ptr2(v float64) *float64 { return &v }

const (
	usdc = "Usdc1111PlaceholderMint11111111111111111111"
	usdt = "Usdt1111PlaceholderMint11111111111111111111"
	orbt = "Orbt1111PlaceholderMint11111111111111111111"
	sol  = "Sol11111PlaceholderMint111111111111111111111"
)

var now = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

// scenario is the synthetic scenario: stables $942,900,
// ORBT $1,290,300, SOL $248,100, total $2,481,300, burn $84,000 a month.
func scenario() Inputs {
	h := func(mint, sym string, amount, price float64, id int64) Holding {
		return Holding{Mint: mint, Symbol: sym, Amount: amount, PriceUSD: ptr2(price), ValueUSD: ptr2(amount * price), Flag: "ok", FactIDs: []int64{id}}
	}
	solH := h(sol, "SOL", 1500, 165.40, 4)
	solH.Native = true
	return Inputs{
		Holdings:       []Holding{h(usdc, "USDC", 612400, 1, 1), h(usdt, "USDT", 330500, 0.9995, 2), h(orbt, "ORBT", 2686445, 0.4803, 3), solH},
		StableMints:    []string{usdc, usdt},
		MonthlyBurnUSD: ptr2(84000),
		BurnFactID:     10,
		Pools: []Pool{
			{Address: "Pool1111A", Mint: orbt, ReserveUSD: 2_980_000, Volume24hUSD: 3_000_000, FactIDs: []int64{20}},
			{Address: "Pool1111B", Mint: orbt, ReserveUSD: 500_000, Volume24hUSD: 1_162_258, FactIDs: []int64{21}},
			{Address: "Pool1111C", Mint: sol, ReserveUSD: 90_000_000, Volume24hUSD: 50_000_000, FactIDs: []int64{22}},
		},
		Safety: []safety.Result{
			safety.Assess(orbt, "ORBT", safety.Chain{OK: true}, safety.CoinGecko{Found: true, Top10Share: ptr2(0.41), FactIDs: []int64{30}}, 0.6),
		},
		History: map[string][]PricePoint{
			orbt: {{At: now.AddDate(0, 0, -31), PriceUSD: 0.40, FactID: 40}, {At: now, PriceUSD: 0.4803, FactID: 41}},
			sol:  {{At: now.AddDate(0, 0, -30), PriceUSD: 200, FactID: 42}, {At: now.AddDate(0, 0, -1), PriceUSD: 165.40, FactID: 43}},
		},
		Now: now,
	}
}

func near(t *testing.T, name string, r Result, want float64, tol float64) {
	t.Helper()
	if r.Value == nil {
		t.Fatalf("%s: could not check: %s", name, r.Reason)
	}
	if math.Abs(*r.Value-want) > tol {
		t.Errorf("%s: %v, want %v (%s)", name, *r.Value, want, r.Worked)
	}
	if r.Worked == "" || r.Formula == "" || len(r.FactIDs) == 0 && want != 0 {
		t.Errorf("%s: missing worked %q formula %q or facts %v", name, r.Worked, r.Formula, r.FactIDs)
	}
}

func TestRecordedScenario(t *testing.T) {
	in := scenario()
	near(t, "runway", Compute("runway_months", nil, in), 942734.75/84000, 0.001)
	// a stablecoin valued at $1 counts though a thin pool prices it otherwise
	held := in
	held.Holdings = append([]Holding{}, in.Holdings...)
	held.Holdings[0].Flag = "prices_disagree"
	near(t, "runway, pegged stable with two prices", Compute("runway_months", nil, held), 942734.75/84000, 0.001)
	lp := Compute("largest_position_share", nil, in)
	near(t, "largest", lp, 0.52, 0.001)
	if lp.Subject != "ORBT" {
		t.Errorf("largest subject %q", lp.Subject)
	}
	dte := Compute("days_to_exit", nil, in)
	near(t, "days to exit", dte, 3.1, 0.01)
	if dte.Subject != "ORBT" || !strings.Contains(dte.Worked, "10%") {
		t.Errorf("days to exit %+v", dte)
	}
	near(t, "authority", Compute("authority_live", nil, in), 0, 0)
	near(t, "top10", Compute("top10_holder_share", nil, in), 0.41, 1e-9)
	near(t, "stable share", Compute("stable_share", nil, in), 942734.75/2481134.75, 0.0001)
	peg := Compute("stable_peg_gap", nil, in)
	near(t, "peg", peg, 0.0005, 1e-9)
	if peg.Subject != "USDT" {
		t.Errorf("peg subject %q", peg.Subject)
	}
	ch := Compute("price_change_30d", nil, in)
	near(t, "30d", ch, 165.40/200-1, 1e-9)
	if ch.Subject != "SOL" {
		t.Errorf("30d subject %q", ch.Subject)
	}
	one := Compute("price_change_30d", Params{"mint": orbt}, in)
	near(t, "30d ORBT", one, 0.4803/0.40-1, 1e-9)
}

func TestCouldNotCheck(t *testing.T) {
	cases := []struct {
		name   string
		metric string
		params Params
		edit   func(*Inputs)
		reason string
	}{
		{"prices disagree on a stable off its peg", "runway_months", nil, func(in *Inputs) {
			off := 0.9
			in.Holdings[0].Flag, in.Holdings[0].PriceUSD = "prices_disagree", &off
		}, "Could not check: prices disagree on USDC."},
		{"no burn", "runway_months", nil, func(in *Inputs) { in.MonthlyBurnUSD = nil },
			"Could not check: no monthly spending is set."},
		{"no stables named", "runway_months", nil, func(in *Inputs) { in.StableMints = nil },
			"Could not check: your rules name no stablecoins."},
		{"disagreement anywhere blocks the largest position", "largest_position_share", nil, func(in *Inputs) { in.Holdings[3].Flag = "prices_disagree" },
			"Could not check: prices disagree on SOL."},
		{"no pool volume", "days_to_exit", nil, func(in *Inputs) { in.Pools = in.Pools[:2] },
			"Could not check: how much SOL trades in a day is not known."},
		{"unpriced holding to exit", "days_to_exit", nil, func(in *Inputs) { in.Holdings[2].ValueUSD = nil; in.Holdings[2].Flag = "unpriced" },
			"Could not check: ORBT has no price."},
		{"authorities disagree", "authority_live", nil, func(in *Inputs) {
			s := "Auth1111Placeholder"
			in.Safety[0] = safety.Assess(orbt, "ORBT", safety.Chain{OK: true, FreezeAuthority: &s}, safety.CoinGecko{Found: true}, 0)
		}, "Could not check: ORBT (sources disagree)."},
		{"no safety record", "top10_holder_share", nil, func(in *Inputs) { in.Safety = nil },
			"Could not check: no mint or freeze check for ORBT."},
		{"no CoinGecko record", "top10_holder_share", nil, func(in *Inputs) {
			in.Safety[0] = safety.Assess(orbt, "ORBT", safety.Chain{OK: true}, safety.CoinGecko{Found: false}, 0)
		}, "Could not check: the ten largest holders of ORBT are not known."},
		{"no history", "price_change_30d", nil, func(in *Inputs) { delete(in.History, sol) },
			"Could not check: no price 30 days ago for SOL."},
		{"peg with disagreement", "stable_peg_gap", nil, func(in *Inputs) { in.Holdings[1].Flag = "prices_disagree" },
			"Could not check: prices disagree on USDT."},
		{"stable share without stables", "stable_share", nil, func(in *Inputs) { in.StableMints = nil },
			"Could not check: your rules name no stablecoins."},
		{"unknown metric", "vibes", nil, func(in *Inputs) {}, `Could not check: there is no measure called "vibes".`},
	}
	for _, c := range cases {
		in := scenario()
		c.edit(&in)
		r := Compute(c.metric, c.params, in)
		if r.Value != nil || r.Reason != c.reason {
			t.Errorf("%s: value %v reason %q, want %q", c.name, r.Value, r.Reason, c.reason)
		}
	}
}

func TestLiveAuthorityNamesToken(t *testing.T) {
	in := scenario()
	a := "Auth1111Placeholder"
	in.Safety[0] = safety.Assess(orbt, "ORBT", safety.Chain{OK: true, MintAuthority: &a}, safety.CoinGecko{Found: true, MintAuthority: &a}, 0)
	r := Compute("authority_live", nil, in)
	if r.Value == nil || *r.Value != 1 || r.Subject != "ORBT" {
		t.Errorf("live authority %+v", r)
	}
}

func TestUnpricedLeftOutOfTotal(t *testing.T) {
	in := scenario()
	in.Holdings = append(in.Holdings, Holding{Mint: "Dust1111", Symbol: "DUST", Flag: "unpriced"})
	r := Compute("largest_position_share", nil, in)
	if r.Value == nil || !strings.Contains(r.Worked, "left out because they have no price: DUST") {
		t.Errorf("unpriced %+v", r)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		metric, op, unit string
		thr              float64
		want             string
	}{
		{"largest_position_share", "lte", "share", 0.4, ""},
		{"runway_months", "gte", "months", 9, ""},
		{"price_change_30d", "gte", "share", -0.3, ""},
		{"vibes", "lte", "share", 0.4, `There is no measure called "vibes". The measures are runway_months, largest_position_share, days_to_exit, authority_live, top10_holder_share, stable_share, stable_peg_gap, price_change_30d.`},
		{"largest_position_share", "lte", "days", 0.4, "Biggest token's share is given as a share, not as days."},
		{"runway_months", "gte", "share", 9, "Runway is given as months, not as a share."},
		{"runway_months", "ne", "months", 9, `The comparison "ne" is not one of lt, lte, gt, gte or eq.`},
		{"largest_position_share", "lte", "share", 40, "Biggest token's share is a share written as a fraction between 0 and 1, such as 0.4 for 40%."},
		{"days_to_exit", "lte", "days", -1, "Days to sell cannot be below zero."},
	}
	for _, c := range cases {
		if got := Validate(c.metric, c.op, c.thr, c.unit); got != c.want {
			t.Errorf("Validate(%s, %s, %v, %s) = %q, want %q", c.metric, c.op, c.thr, c.unit, got, c.want)
		}
	}
}

func TestRegistryMatchesReading(t *testing.T) {
	if len(Registry()) != 8 {
		t.Fatalf("registry has %d measures", len(Registry()))
	}
	for _, m := range Registry() {
		if m.Label == "" || m.Unit == "" || m.Formula == "" || m.compute == nil {
			t.Errorf("incomplete measure %+v", m.Metric)
		}
	}
}
