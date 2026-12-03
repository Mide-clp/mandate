package draft

import (
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/memo"
	"github.com/mide-clp/mandate/internal/safety"
)

func p(v float64) *float64 { return &v }

const (
	usdc = "Usdc1111PlaceholderMint11111111111111111111"
	usdt = "Usdt1111PlaceholderMint11111111111111111111"
	orbt = "Orbt1111PlaceholderMint11111111111111111111"
	sol  = "Sol11111PlaceholderMint111111111111111111111"
)

var now = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

// vault is the synthetic scenario in docs/API.md (stables $942,900, ORBT
// 52%, burn $84,000 a month).
func vault() measures.Inputs {
	h := func(mint, sym string, amount, price float64, id int64) measures.Holding {
		return measures.Holding{Mint: mint, Symbol: sym, Amount: amount, PriceUSD: p(price), ValueUSD: p(amount * price), Flag: "ok", FactIDs: []int64{id}}
	}
	s := h(sol, "SOL", 1500, 165.40, 4)
	s.Native = true
	return measures.Inputs{
		Holdings:       []measures.Holding{h(usdc, "USDC", 612400, 1, 1), h(usdt, "USDT", 330500, 0.9995, 2), h(orbt, "ORBT", 2686445, 0.4803, 3), s},
		StableMints:    []string{usdc, usdt},
		MonthlyBurnUSD: p(84000),
		BurnFactID:     10,
		Pools: []measures.Pool{
			{Address: "Pool1111A", Mint: orbt, ReserveUSD: 2_980_000, Volume24hUSD: 3_000_000, FactIDs: []int64{20}},
			{Address: "Pool1111C", Mint: sol, ReserveUSD: 90_000_000, Volume24hUSD: 50_000_000, FactIDs: []int64{22}},
		},
		Safety: []safety.Result{safety.Assess(orbt, "ORBT", safety.Chain{OK: true}, safety.CoinGecko{Found: true, Top10Share: p(0.41), FactIDs: []int64{30}}, 0.6)},
		History: map[string][]measures.PricePoint{
			orbt: {{At: now.AddDate(0, 0, -31), PriceUSD: 0.40, FactID: 40}, {At: now, PriceUSD: 0.4803, FactID: 41}},
			sol:  {{At: now.AddDate(0, 0, -30), PriceUSD: 200, FactID: 42}, {At: now.AddDate(0, 0, -1), PriceUSD: 165.40, FactID: 43}},
		},
		Now: now,
	}
}

var shown = map[int64]memo.Fact{
	3:  {Value: p(0.4803), Unit: "usd", Display: "$0.4803"},
	10: {Value: p(84000), Unit: "usd", Display: "$84,000"},
	30: {Value: p(0.41), Unit: "share", Display: "41%"},
}

func cl(metric, op string, thr float64, unit string) Clause {
	return Clause{Metric: metric, Op: op, Threshold: thr, Unit: unit, Rationale: "Set from the vault's facts.", FactIDs: []int64{10}}
}

func TestValidateClauses(t *testing.T) {
	good := []Clause{
		cl("runway_months", "gte", 6, "months"),
		cl("largest_position_share", "lte", 0.6, "share"),
		cl("top10_holder_share", "lte", 0.6, "share"),
	}
	with := func(c Clause) []Clause { return append(append([]Clause{}, good...), c) }
	cases := []struct {
		name    string
		clauses []Clause
		status  string
		refused string // reason of the last clause, "" when all accepted
		offence string
	}{
		{"three good clauses", good, StatusReady, "", ""},
		{"unknown measure", with(cl("market_mood", "gte", 1, "count")), StatusReady, `no measure called "market_mood"`, ""},
		{"wrong unit", with(cl("runway_months", "gte", 6, "days")), StatusReady, "measured as months, not as days", ""},
		{"already broken with its reading", with(cl("largest_position_share", "lte", 0.4, "share")), StatusReady, "already outside its limit: Biggest token's share is 52.0%", ""},
		{"not readable today", with(Clause{Metric: "days_to_exit", Op: "lte", Threshold: 5, Unit: "days", Params: measures.Params{"mint": "None1111PlaceholderMint11111111111111111111"}, FactIDs: []int64{10}}), StatusReady, "could never be tested", ""},
		{"duplicate", with(good[0]), StatusReady, "repeats suggestion 1", ""},
		{"cites nothing", with(Clause{Metric: "stable_share", Op: "gte", Threshold: 0.2, Unit: "share"}), StatusReady, "names no figure", ""},
		{"cites a fact not shown", with(Clause{Metric: "stable_share", Op: "gte", Threshold: 0.2, Unit: "share", FactIDs: []int64{999}}), StatusReady, "figure 999", ""},
		{"unsourced number in rationale", with(Clause{Metric: "stable_share", Op: "gte", Threshold: 0.2, Unit: "share", FactIDs: []int64{10}, Rationale: "Peers keep 35% in stables."}), StatusReady, "quotes 35%", ""},
		{"too few", good[:2], StatusRefused, "", "at least 3"},
		{"one measure only", []Clause{cl("runway_months", "gte", 6, "months"), cl("runway_months", "gte", 5, "months"), cl("runway_months", "gte", 4, "months")}, StatusRefused, "", "at least 2 different kinds of rule"},
	}
	for _, c := range cases {
		d := Validate(SourceAgent, c.clauses, vault(), shown)
		if d.Status != c.status {
			t.Errorf("%s: status %s %v", c.name, d.Status, d.Offences)
			continue
		}
		last := d.Clauses[len(d.Clauses)-1]
		if c.refused == "" && c.offence == "" && len(d.Refused) > 0 {
			t.Errorf("%s: refused %+v", c.name, d.Refused)
		}
		if c.refused != "" && (last.Accepted || !strings.Contains(last.Refused, c.refused)) {
			t.Errorf("%s: %q", c.name, last.Refused)
		}
		if c.offence != "" && !strings.Contains(strings.Join(d.Offences, " "), c.offence) {
			t.Errorf("%s: offences %v", c.name, d.Offences)
		}
	}
	many := make([]Clause, 0, 11)
	for i := 0; i < 11; i++ {
		many = append(many, cl("runway_months", "gte", float64(i), "months"))
	}
	many[10] = cl("top10_holder_share", "lte", 0.9, "share")
	if d := Validate(SourceAgent, many, vault(), shown); d.Status != StatusRefused || !strings.Contains(d.Offences[0], "10 or fewer") {
		t.Errorf("eleven clauses: %v", d.Offences)
	}
	d := Validate(SourceAgent, with(cl("largest_position_share", "lte", 0.4, "share")), vault(), shown)
	if d.Sentence != "The agent's suggestions: 4 rules; 3 can be used and 1 was left out." {
		t.Errorf("sentence %q", d.Sentence)
	}
}

func TestTemplate(t *testing.T) {
	d := Template(vault())
	if d.Source != SourceTemplate || d.Status != StatusReady || len(d.Refused) != 0 {
		t.Fatalf("%+v", d)
	}
	want := map[string]struct {
		op  string
		thr float64
	}{
		"runway_months":          {"gte", 8},
		"largest_position_share": {"lte", 0.6},
		"days_to_exit":           {"lte", 7}, // 4.3 days today, times 1.5, rounded up
		"authority_live":         {"lte", 0},
		"top10_holder_share":     {"lte", 0.6},
		"stable_share":           {"gte", 0.25},
		"stable_peg_gap":         {"lte", 0.01},
		"price_change_30d":       {"gte", -0.3},
	}
	if len(d.Clauses) != len(want) {
		t.Fatalf("%d clauses", len(d.Clauses))
	}
	for _, c := range d.Clauses {
		w := want[c.Metric]
		if c.Op != w.op || c.Threshold != w.thr || !c.Accepted || len(c.FactIDs) == 0 && c.Metric != "authority_live" {
			t.Errorf("%s: %s %v accepted %v facts %v", c.Metric, c.Op, c.Threshold, c.Accepted, c.FactIDs)
		}
	}
	if !strings.HasPrefix(d.Sentence, "The starter rules, worked out from the treasury's figures:") {
		t.Errorf("sentence %q", d.Sentence)
	}
	// With no spend declared and no stables, runway and stable share are left out.
	in := vault()
	in.MonthlyBurnUSD, in.StableMints = nil, nil
	for _, c := range Template(in).Clauses {
		if c.Metric == "runway_months" || c.Metric == "stable_share" || c.Metric == "stable_peg_gap" {
			t.Errorf("%s should be left out", c.Metric)
		}
	}
}
