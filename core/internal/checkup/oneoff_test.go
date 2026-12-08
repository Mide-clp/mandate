package checkup

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/store"
)

// Drift's shape: about $54,000 in stablecoins, small payments every few
// weeks, and one transfer of 3,114,379 USDT 69 days ago in a window of 70
// days read. The transfer is larger than the whole treasury, so it is a
// one-off: monthly spending is the typical 30-day window without it.
func TestOneOffPaymentLeftOutOfMonthlySpending(t *testing.T) {
	now := time.Date(2026, 12, 8, 14, 52, 0, 0, time.UTC)
	usdt := check.DefaultStables[1]
	pay := func(daysAgo float64, amount float64) Payment {
		return Payment{At: now.Add(-time.Duration(daysAgo * 24 * float64(time.Hour))), Out: map[string]float64{usdt: amount}}
	}
	sp := Spend{Now: now, Days: 70.2, Capped: true, Payments: []Payment{
		pay(3, 2_000), pay(18, 2_500), pay(35, 1_800), pay(50, 2_200), pay(69, 3_114_379),
	}}
	v := sp.Value(map[string]float64{usdt: 1}, 54_126)
	if one := v.OneOffs(); len(one) != 1 || v.USD[one[0]] != 3_114_379 {
		t.Fatalf("one-offs %v of %v", one, v.USD)
	}
	// windows: 4,500 (0-30 days), 4,000 (30-60), nothing in the last 10.2
	// days once the one-off is out; the median is 4,000
	if v.MonthlyUSD == nil || *v.MonthlyUSD != 4_000 || len(v.Windows) != 3 {
		t.Fatalf("monthly %v windows %v", v.MonthlyUSD, v.Windows)
	}
	// more than 3 times a typical month is a one-off too, even when the
	// treasury could pay it
	v = Spend{Now: now, Days: 90, Payments: []Payment{pay(5, 1_000), pay(40, 1_100), pay(70, 900), pay(75, 3_500)}}.Value(map[string]float64{usdt: 1}, 1_000_000)
	if one := v.OneOffs(); len(one) != 1 || v.USD[one[0]] != 3_500 {
		t.Fatalf("3x one-off %v of %v (windows %v)", one, v.USD, v.Windows)
	}
	// a payment up to 3 typical months is spending
	v = Spend{Now: now, Days: 90, Payments: []Payment{pay(5, 1_000), pay(40, 1_100), pay(70, 2_900)}}.Value(map[string]float64{usdt: 1}, 1_000_000)
	if len(v.OneOffs()) != 0 {
		t.Fatalf("no one-off expected: %v", v.USD)
	}

	// The runway names the one-off on its own line and shows both figures.
	st := testStore(t)
	cu, err := st.CreateCheckup(context.Background(), key("drift shape").String(), nil, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	stables, monthly := 54_126.0, 4_000.0
	sc := store.Scope{CheckupID: cu.ID}
	burn, err := st.AddDerived(context.Background(), sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending", Unit: "usd", Value: &monthly, At: now})
	if err != nil {
		t.Fatal(err)
	}
	price := 1.0
	pr := &check.Priced{Labels: map[string]string{usdt: "USDT"}, By: map[string]*check.Token{}, Stable: map[string]bool{usdt: true},
		Holdings: []store.SnapshotHolding{{Mint: usdt, Symbol: "USDT", Amount: stables, PriceUSD: &price, ValueUSD: &stables, Stable: true}}}
	g := &gathered{found: &Found{Kind: KindSquads}, now: now, spendFrom: "estimated", spend: &sp, spendUSD: &monthly, spendFact: burn,
		oneOffs: []oneOff{{Words: "3,114,379 USDT", At: now.AddDate(0, 0, -69), USD: 3_114_379}}}
	in := measures.Inputs{Holdings: []measures.Holding{{Mint: usdt, Symbol: "USDT", Amount: stables, PriceUSD: &price, ValueUSD: &stables}},
		StableMints: []string{usdt}, MonthlyBurnUSD: &monthly, BurnFactID: burn, Now: now}
	b := &builder{s: &Service{Store: st}, sc: sc, g: g, pr: pr, in: in, r: &Report{}}
	b.limits.runway = 9
	b.r.Runway.MonthlySpend = fig(monthly, "usd", burn)
	b.r.Runway.Minimum = limitFig(9, "months")
	if err := b.runway(); err != nil {
		t.Fatal(err)
	}
	rw := b.r.Runway
	if len(rw.OneOffs) != 1 || rw.OneOffs[0] != "One payment of 3,114,379 USDT on 30 Sep 2026 is left out of monthly spending as a one-off." {
		t.Fatalf("one-off line %q", rw.OneOffs)
	}
	if !rw.Known || rw.IfAgain == nil || rw.Line != "This treasury's stablecoins cover about 13.5 months at the usual spending; under a week if a payment that size happens again." {
		t.Fatalf("line %q (months %+v, if again %+v)", rw.Line, rw.Months, rw.IfAgain)
	}
	if rw.Grade != GradeGood || !strings.Contains(rw.Say, "a typical month of what left") {
		t.Fatalf("grade %s say %q", rw.Grade, rw.Say)
	}
}

// Money moved to another vault of the same team is never spending, even a
// vault that held nothing (so the check-up did not read it).
func TestMoveToAnEmptyVaultIsNotSpending(t *testing.T) {
	f := newFake()
	v0, v3 := key("vault zero").String(), key("vault three").String()
	usdc := check.DefaultStables[0]
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	at := now.AddDate(0, 0, -5).Unix()
	f.sigs[v0] = []sigInfo{{Signature: "move", BlockTime: &at}}
	f.txs["move"] = makeTx(at, []string{v0, v3}, nil, []map[string]any{tokenBal(0, usdc, v0, 9_000_000_000, 6), tokenBal(1, usdc, v3, 0, 6)},
		[]map[string]any{tokenBal(0, usdc, v0, 1_000_000_000, 6), tokenBal(1, usdc, v3, 8_000_000_000, 6)})
	sp, err := EstimateSpendTeam(context.Background(), f, []string{v0}, []string{v0, v3}, now, 50, nil)
	if err != nil || len(sp.Payments) != 0 {
		t.Fatalf("team move: %+v %v", sp.Payments, err)
	}
	sp, err = EstimateSpendAll(context.Background(), f, []string{v0}, now, 50, nil)
	if err != nil || len(sp.Payments) != 1 {
		t.Fatalf("without the team, the move reads as a payment: %+v %v", sp.Payments, err)
	}
	if got := len(allVaults(key("a multisig").String())); got != 256 {
		t.Fatalf("all vaults: %d", got)
	}
}

// Drift's actual shape: the one-off is the only payment read. There is no
// usual spending, so the runway is not graded, and the line says what a
// payment that size would leave.
func TestOnlyAOneOff(t *testing.T) {
	now := time.Date(2026, 12, 8, 15, 33, 0, 0, time.UTC)
	usdt := check.DefaultStables[1]
	st := testStore(t)
	cu, err := st.CreateCheckup(context.Background(), key("only one-off").String(), nil, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	stables, zero, price := 53_755.0, 0.0, 1.0
	sp := Spend{Now: now, Days: 70.2, Capped: true, Read: 60, Payments: []Payment{{At: now.AddDate(0, 0, -69), Out: map[string]float64{usdt: 3_114_379}}}}
	if v := sp.Value(map[string]float64{usdt: 1}, 54_126); len(v.OneOffs()) != 1 || v.MonthlyUSD == nil || *v.MonthlyUSD != 0 {
		t.Fatalf("valued %+v", v)
	}
	pr := &check.Priced{Labels: map[string]string{usdt: "USDT"}, By: map[string]*check.Token{}, Stable: map[string]bool{usdt: true},
		Holdings: []store.SnapshotHolding{{Mint: usdt, Symbol: "USDT", Amount: stables, PriceUSD: &price, ValueUSD: &stables, Stable: true}}}
	g := &gathered{found: &Found{Kind: KindSquads}, now: now, spendFrom: "estimated", spend: &sp, spendUSD: &zero,
		oneOffs: []oneOff{{Words: "3,114,379 USDT", At: now.AddDate(0, 0, -69), USD: 3_114_379}}}
	b := &builder{s: &Service{Store: st}, sc: store.Scope{CheckupID: cu.ID}, g: g, pr: pr, in: measures.Inputs{StableMints: []string{usdt}}, r: &Report{}}
	if err := b.runway(); err != nil {
		t.Fatal(err)
	}
	rw := b.r.Runway
	if rw.Known || rw.Grade != GradeUnknown || rw.IfAgain == nil || len(rw.OneOffs) != 1 || rw.MonthlySpend != nil ||
		rw.Line != "Nothing regular left the treasury in the last 70 days; its stablecoins cover under a week if a payment that size happens again." {
		t.Fatalf("runway %q %q known %v grade %s", rw.Line, rw.Say, rw.Known, rw.Grade)
	}
}
