package checkup

import (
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
