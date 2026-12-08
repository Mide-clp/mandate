package checkup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/squads"
)

func TestParseAddress(t *testing.T) {
	good := key("wallet").String()
	if _, err := ParseAddress("  " + good + "\n"); err != nil {
		t.Fatalf("a whole address with spaces around it: %v", err)
	}
	for _, bad := range []string{"", "abc", good[:30], good + "xyz1234567", strings.Replace(good, good[3:4], "0", 1)} {
		if _, err := ParseAddress(bad); !errors.Is(err, ErrAddress) {
			t.Errorf("%q: %v, want the address sentence", bad, err)
		}
	}
	// whole, but Solana's own: its own sentence
	if _, err := ParseAddress(strings.Repeat("1", 32)); !errors.Is(err, ErrNotChecked) {
		t.Errorf("the all-ones address: %v", err)
	}
	if Short(good) != good[:4]+"…"+good[len(good)-4:] {
		t.Fatalf("short %s", Short(good))
	}
}

func TestClassifyMultisig(t *testing.T) {
	f := newFake()
	cfg := key("config")
	ms := f.multisig("ms", 2, 0, cfg, signers(5, "s")...)
	got, err := Classify(context.Background(), f, ms, 0)
	if err != nil {
		t.Fatal(err)
	}
	v0, _, _ := squads.VaultAddress(ms, 0)
	if got.Kind != KindSquads || got.Multisig != ms.String() || got.Vault != v0.String() {
		t.Fatalf("got %+v", got)
	}
	tr := got.Treasury
	if tr.Threshold != 2 || tr.Signers != 5 || tr.TimeLock != 0 || tr.ConfigAuthority == nil || *tr.ConfigAuthority != cfg.String() {
		t.Fatalf("treasury %+v", tr)
	}
	if f.calls["getSignaturesForAddress"] != 0 {
		t.Fatal("a multisig needs no transactions read")
	}
}

// A vault pasted from the Squads app: its recent transactions name the
// multisig in a Squads instruction, and vault index 1 of it is this address.
func TestClassifyVault(t *testing.T) {
	f := newFake()
	ms := f.multisig("ms", 3, 86400, wallet.PublicKey{}, signers(5, "s")...)
	v1, _, _ := squads.VaultAddress(ms, 1)
	member := key("s 0").String()
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	f.sigs[v1.String()] = []sigInfo{{Signature: "failed", Err: []byte(`{"x":1}`)}, {Signature: "plain"}, {Signature: "squads"}}
	// A plain transfer names other accounts but no Squads instruction.
	f.txs["plain"] = makeTx(at, []string{member, v1.String(), key("other").String(), wallet.SystemProgram.String()},
		[]map[string]any{{"programIdIndex": 3, "accounts": []int{0, 2}}}, nil, nil)
	f.txs["squads"] = makeTx(at, []string{member, ms.String(), key("proposal").String(), v1.String(), squads.ProgramID.String()},
		[]map[string]any{{"programIdIndex": 4, "accounts": []int{1, 2, 0}}}, nil, nil)
	got, err := Classify(context.Background(), f, v1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != KindSquadsVault || got.Multisig != ms.String() || got.Vault != v1.String() || got.VaultIndex != 1 {
		t.Fatalf("got %+v", got)
	}
	if got.Treasury.TimeLock != 86400 || got.Treasury.ConfigAuthority != nil {
		t.Fatalf("treasury %+v", got.Treasury)
	}
	if got.TransactionsRead != 2 || f.calls["getTransaction"] != 2 {
		t.Fatalf("read %d (%d calls), want 2: the failed one is skipped", got.TransactionsRead, f.calls["getTransaction"])
	}
}

// A vault with an open Squads vault transaction is found from it, with no
// transaction of its own read.
func TestClassifyVaultFromOpenTransaction(t *testing.T) {
	f := newFake()
	ms := f.multisig("ms", 2, 0, wallet.PublicKey{}, signers(3, "s")...)
	v0, _, _ := squads.VaultAddress(ms, 0)
	f.vaultTxs[v0.String()] = ms
	got, err := Classify(context.Background(), f, v0, 0)
	if err != nil || got.Kind != KindSquadsVault || got.Multisig != ms.String() || got.VaultIndex != 0 {
		t.Fatalf("got %+v %v", got, err)
	}
	if f.calls["getSignaturesForAddress"] != 0 || f.calls["getTransaction"] != 0 {
		t.Fatalf("read transactions: %v", f.calls)
	}
	// an open transaction naming a multisig whose vault this is not is not believed
	other := key("not a vault")
	f.vaultTxs[other.String()] = ms
	if got, err := Classify(context.Background(), f, other, 0); err != nil || got.Kind != KindWallet {
		t.Fatalf("other %+v %v", got, err)
	}
}

// A vault that receives bursts of small deposits: one transaction a second
// is read, so the Squads call behind 40 deposits in one second is reached
// within the reads allowed.
func TestClassifyVaultBehindDeposits(t *testing.T) {
	f := newFake()
	ms := f.multisig("ms", 2, 0, wallet.PublicKey{}, signers(3, "s")...)
	v0, _, _ := squads.VaultAddress(ms, 0)
	burst := int64(1796000000)
	var sigs []sigInfo
	for i := range 40 {
		bt := burst
		sigs = append(sigs, sigInfo{Signature: fmt.Sprintf("dust %d", i), BlockTime: &bt})
		f.txs[fmt.Sprintf("dust %d", i)] = makeTx(burst, []string{key("spammer").String(), v0.String(), wallet.SystemProgram.String()},
			[]map[string]any{{"programIdIndex": 2, "accounts": []int{0, 1}}}, nil, nil)
	}
	at := burst - 60
	sigs = append(sigs, sigInfo{Signature: "squads", BlockTime: &at})
	f.txs["squads"] = makeTx(at, []string{key("s 0").String(), ms.String(), v0.String(), squads.ProgramID.String()},
		[]map[string]any{{"programIdIndex": 3, "accounts": []int{1, 0}}}, nil, nil)
	f.sigs[v0.String()] = sigs
	got, err := Classify(context.Background(), f, v0, 5)
	if err != nil || got.Kind != KindSquadsVault || got.Multisig != ms.String() {
		t.Fatalf("got %+v %v", got, err)
	}
	if got.TransactionsRead != 2 {
		t.Fatalf("read %d, want 2 (one of the burst, then the Squads call)", got.TransactionsRead)
	}
}

// When Solana hands back none of an address's transactions, the cause is
// said, never "a wallet".
func TestClassifyVaultReadFails(t *testing.T) {
	f := newFake()
	f.sigsFail = true
	_, err := Classify(context.Background(), f, key("busy vault"), 0)
	if !errors.Is(err, ErrVaultRead) {
		t.Fatalf("err %v, want ErrVaultRead", err)
	}
}

// A wallet with Squads activity that is not a vault of any multisig named,
// and a wallet with no history, are plain wallets.
func TestClassifyWallet(t *testing.T) {
	f := newFake()
	ms := f.multisig("ms", 2, 0, wallet.PublicKey{}, signers(3, "s")...)
	w := key("wallet")
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	f.sigs[w.String()] = []sigInfo{{Signature: "squads"}}
	f.txs["squads"] = makeTx(at, []string{w.String(), ms.String(), squads.ProgramID.String()},
		[]map[string]any{{"programIdIndex": 2, "accounts": []int{1, 0}}}, nil, nil)
	got, err := Classify(context.Background(), f, w, 0)
	if err != nil || got.Kind != KindWallet || got.Vault != w.String() || got.Treasury != nil {
		t.Fatalf("got %+v %v", got, err)
	}
	empty := key("empty")
	got, err = Classify(context.Background(), f, empty, 0)
	if err != nil || got.Kind != KindWallet {
		t.Fatalf("empty %+v %v", got, err)
	}
	// An account owned by Squads that is not a multisig is not one.
	f.accounts[key("proposal").String()] = fakeAccount{owner: squads.ProgramID, data: make([]byte, 64)}
	got, err = Classify(context.Background(), f, key("proposal"), 0)
	if err != nil || got.Kind != KindWallet {
		t.Fatalf("squads-owned %+v %v", got, err)
	}
}

func TestEstimateSpend(t *testing.T) {
	f := newFake()
	owner := key("treasury").String()
	usdc, usdt := check.DefaultStables[0], check.DefaultStables[1]
	other := key("other mint").String()
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	day := func(d int) int64 { return now.AddDate(0, 0, -d).Unix() }
	keys := []string{owner, key("payee").String()}
	sig := func(name string, d int) sigInfo { b := day(d); return sigInfo{Signature: name, BlockTime: &b} }
	f.sigs[owner] = []sigInfo{sig("pay1", 5), sig("swap", 10), {Signature: "bad", Err: []byte(`{"e":1}`)}, sig("in", 20), sig("pay2", 40), sig("both", 60), sig("old", 120)}
	// 3,000 USDC paid out.
	f.txs["pay1"] = makeTx(day(5), keys, nil, []map[string]any{tokenBal(0, usdc, owner, 10_000_000_000, 6)}, []map[string]any{tokenBal(0, usdc, owner, 7_000_000_000, 6)})
	// USDC swapped for another token: not a payment.
	f.txs["swap"] = makeTx(day(10), keys, nil, []map[string]any{tokenBal(0, usdc, owner, 7_000_000_000, 6), tokenBal(1, other, owner, 0, 6)},
		[]map[string]any{tokenBal(0, usdc, owner, 6_000_000_000, 6), tokenBal(1, other, owner, 5_000_000, 6)})
	// Money in: not a payment.
	f.txs["in"] = makeTx(day(20), keys, nil, []map[string]any{tokenBal(0, usdc, owner, 1_000_000, 6)}, []map[string]any{tokenBal(0, usdc, owner, 9_000_000, 6)})
	// 1,500 USDT paid out.
	f.txs["pay2"] = makeTx(day(40), keys, nil, []map[string]any{tokenBal(0, usdt, owner, 2_000_000_000, 6)}, []map[string]any{tokenBal(0, usdt, owner, 500_000_000, 6)})
	// 600 USDC and 5 of another token out, with another owner's balances
	// that are not read: one payment of two tokens.
	f.txs["both"] = makeTx(day(60), keys, nil, []map[string]any{tokenBal(0, usdc, owner, 1_000_000_000, 6), tokenBal(1, other, owner, 5_000_000, 6), tokenBal(2, usdc, keys[1], 0, 6)},
		[]map[string]any{tokenBal(0, usdc, owner, 400_000_000, 6), tokenBal(1, other, owner, 0, 6), tokenBal(2, usdc, keys[1], 900_000_000, 6)})
	var last [2]int
	sp, err := EstimateSpend(context.Background(), f, owner, now, 50, func(r, of int) { last = [2]int{r, of} })
	if err != nil {
		t.Fatal(err)
	}
	if len(sp.Payments) != 3 || sp.Read != 5 || sp.Capped || sp.Days != 90 {
		t.Fatalf("payments %d read %d capped %v days %v", len(sp.Payments), sp.Read, sp.Capped, sp.Days)
	}
	if sp.Payments[0].Signature != "pay1" || sp.Payments[2].Out[usdc] != 600 || sp.Payments[2].Out[other] != 5 || sp.Payments[0].Hash == "" {
		t.Fatalf("payments %+v", sp.Payments)
	}
	if last != [2]int{5, 5} {
		t.Fatalf("progress %v", last)
	}
	// Valued at today's prices; a token with no price is left out.
	// The typical month is the median of the three 30-day windows: 3,000,
	// 1,500 and 600.
	v := sp.Value(map[string]float64{usdc: 1, usdt: 1}, 0)
	if v.TotalUSD != 5100 || v.MonthlyUSD == nil || *v.MonthlyUSD != 1500 || len(v.Counted) != 3 || len(v.LeftOut) != 1 || v.LeftOut[0] != other || len(v.OneOffs()) != 0 {
		t.Fatalf("valued %+v", v)
	}
	// A cap of 2 stops before the window's start: the estimate covers the
	// 10 days the two transactions span.
	sp, err = EstimateSpend(context.Background(), f, owner, now, 2, nil)
	if err != nil || !sp.Capped || sp.Read != 2 || sp.Days != 10 || len(sp.Payments) != 1 {
		t.Fatalf("capped: %+v %v", sp, err)
	}
	if v := sp.Value(map[string]float64{usdc: 1}, 0); v.MonthlyUSD == nil || *v.MonthlyUSD != 9000 {
		t.Fatalf("capped value %+v", v)
	}
	// No payments: no monthly figure.
	sp, err = EstimateSpend(context.Background(), f, key("quiet").String(), now, 50, nil)
	if err != nil || len(sp.Payments) != 0 || sp.Read != 0 || sp.Value(nil, 0).MonthlyUSD != nil {
		t.Fatalf("quiet: %+v %v", sp, err)
	}
}
