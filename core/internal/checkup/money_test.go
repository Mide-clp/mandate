package checkup

import (
	"context"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/valuation"
)

// A treasury holding only a little SOL whose two prices disagree is not
// "everything in stablecoins": the share could not be worked out.
func TestMoneyPricesDisagree(t *testing.T) {
	v, p, gap := 0.05522, 55.22, 10.1
	total := v
	pr := &check.Priced{Labels: map[string]string{}, By: map[string]*check.Token{}, Stable: map[string]bool{},
		Vault:    valuation.Vault{TotalUSD: &total},
		Holdings: []store.SnapshotHolding{{Mint: check.WSOL, Symbol: "SOL", Amount: 0.001, PriceUSD: &p, ValueUSD: &v, Flag: valuation.FlagPricesDisagree, GapPct: &gap}},
		Measures: []measures.Holding{{Mint: check.WSOL, Symbol: "SOL", Amount: 0.001, PriceUSD: &p, ValueUSD: &v, Flag: valuation.FlagPricesDisagree}},
	}
	b := &builder{s: &Service{}, g: &gathered{found: &Found{Kind: KindSquads}}, pr: pr, r: &Report{},
		in: measures.Inputs{Holdings: pr.Measures, StableMints: check.DefaultStables}}
	b.limits.largest = 0.4
	if err := b.money(); err != nil {
		t.Fatal(err)
	}
	m := b.r.Money
	if m.Grade != GradeUnknown || m.Line == "Everything is in stablecoins" || !strings.HasPrefix(m.Line, "Mandate could not work out how much of this treasury is in one token") {
		t.Fatalf("money %q %q %s", m.Line, m.Say, m.Grade)
	}
	if m.TotalWords != "in the treasury" {
		t.Fatalf("total words %q", m.TotalWords)
	}
	if !strings.HasPrefix(m.Say, "The two prices Mandate got for SOL differ by 10.1%. That is more than the 3% it accepts, so it does not work out shares from them.") {
		t.Fatalf("say %q", m.Say)
	}
}

// A coin with no price may be most of the treasury: the line says Mandate
// cannot say how much is in one coin, and the priced coins' share follows.
func TestMoneyUnpricedLeads(t *testing.T) {
	v, p, total := 10.0, 100.0, 10.0
	other := "Unpr1ced1111111111111111111111111111111111"
	pr := &check.Priced{Labels: map[string]string{}, By: map[string]*check.Token{}, Stable: map[string]bool{},
		Vault: valuation.Vault{TotalUSD: &total},
		Holdings: []store.SnapshotHolding{{Mint: check.WSOL, Symbol: "SOL", Amount: 0.1, PriceUSD: &p, ValueUSD: &v},
			{Mint: other, Symbol: "", Amount: 5_000_000}},
		Measures: []measures.Holding{{Mint: check.WSOL, Symbol: "SOL", Amount: 0.1, PriceUSD: &p, ValueUSD: &v},
			{Mint: other, Amount: 5_000_000}},
	}
	st := testStore(t)
	cu, err := st.CreateCheckup(context.Background(), other, nil, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	b := &builder{s: &Service{Store: st}, sc: store.Scope{CheckupID: cu.ID}, g: &gathered{found: &Found{Kind: KindSquads}}, pr: pr, r: &Report{},
		in: measures.Inputs{Holdings: pr.Measures, StableMints: check.DefaultStables}}
	b.limits.largest = 1.01
	if err := b.money(); err != nil {
		t.Fatal(err)
	}
	m := b.r.Money
	if m.Grade != GradeUnknown || !strings.HasPrefix(m.Line, "Mandate cannot price ") || !strings.HasSuffix(m.Line, "so it cannot say how much of this treasury is in one coin.") ||
		!strings.HasPrefix(m.Say, "Of the coins it has prices for, 100% is in one coin, SOL.") {
		t.Fatalf("money %q %q %s", m.Line, m.Say, m.Grade)
	}
}

// A small coin whose two prices differ is named as the one that differs,
// never the largest coin whose price is fine.
func TestMoneyNamesTheCoinWhosePricesDiffer(t *testing.T) {
	big, bigP := 15_000_000.0, 1.08
	small, a, bb, gap := 142.0, 0.00000923, 0.0000229, 59.7
	usdc, one := 990_000.0, 1.0
	total := big + small + usdc
	smallMint := "Sma11111111111111111111111111111111111111111"
	pr := &check.Priced{Labels: map[string]string{}, By: map[string]*check.Token{smallMint: {A: &a, B: &bb}}, Stable: map[string]bool{check.DefaultStables[0]: true},
		Vault: valuation.Vault{TotalUSD: &total},
		Holdings: []store.SnapshotHolding{{Mint: "orcaMint1111111111111111111111111111111111", Symbol: "ORCA", Amount: big / bigP, PriceUSD: &bigP, ValueUSD: &big},
			{Mint: check.DefaultStables[0], Symbol: "USDC", Amount: usdc, PriceUSD: &one, ValueUSD: &usdc, Stable: true},
			{Mint: smallMint, Symbol: "ORCASM", Amount: small / a, PriceUSD: &a, ValueUSD: &small, Flag: valuation.FlagPricesDisagree, GapPct: &gap}},
	}
	for _, h := range pr.Holdings {
		pr.Measures = append(pr.Measures, measures.Holding{Mint: h.Mint, Symbol: h.Symbol, Amount: h.Amount, PriceUSD: h.PriceUSD, ValueUSD: h.ValueUSD, Flag: h.Flag})
	}
	st := testStore(t)
	cu, err := st.CreateCheckup(context.Background(), smallMint, nil, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	b := &builder{s: &Service{Store: st}, sc: store.Scope{CheckupID: cu.ID}, g: &gathered{found: &Found{Kind: KindSquads}}, pr: pr, r: &Report{},
		in: measures.Inputs{Holdings: pr.Measures, StableMints: check.DefaultStables}}
	b.limits.largest = 0.4
	if err := b.money(); err != nil {
		t.Fatal(err)
	}
	m := b.r.Money
	if strings.Contains(m.Say, "gives ORCA two prices") || !strings.Contains(m.Say, "ORCASM") {
		t.Fatalf("money %q %q", m.Line, m.Say)
	}
}
