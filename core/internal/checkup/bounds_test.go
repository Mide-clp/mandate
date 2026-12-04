package checkup

import (
	"testing"

	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/valuation"
)

func f(v float64) *float64 { return &v }

// SOL priced $56.87 (market) and $60.79 (pools), beside $1 of USDC: the
// share is over 40% at either price.
func TestShareBoundsAtBothPrices(t *testing.T) {
	sol, usdc := "So11111111111111111111111111111111111111112", "USDCmint"
	pr := &check.Priced{
		By: map[string]*check.Token{sol: {A: f(60.79), B: f(56.87)}, usdc: {A: f(1), B: f(1)}},
		Holdings: []store.SnapshotHolding{
			{Mint: sol, Symbol: "SOL", Amount: 0.001, ValueUSD: f(0.05687), Flag: valuation.FlagPricesDisagree, GapPct: f(6.89)},
			{Mint: usdc, Symbol: "USDC", Amount: 0.01, ValueUSD: f(0.01), Stable: true, Flag: valuation.FlagOK},
		},
	}
	b := &builder{pr: pr}
	bd, ok := b.shareBounds()
	if !ok || bd.sym != "SOL" || bd.lo < 0.84 || bd.lo > 0.86 || bd.hi < 0.85 || bd.hi > 0.87 || bd.gap < 0.068 {
		t.Fatalf("%+v %v", bd, ok)
	}
	// No disagreement: nothing to bound.
	pr.Holdings[0].Flag = valuation.FlagOK
	if _, ok := b.shareBounds(); ok {
		t.Fatal("bounds without a disagreement")
	}
}
