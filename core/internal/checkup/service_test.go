package checkup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

func testStore(t *testing.T) *store.Store {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	return store.New(pool)
}

func runOne(t *testing.T, s *Service, address string, spend *float64) (store.Checkup, Report) {
	t.Helper()
	ctx := context.Background()
	cu, err := s.Store.CreateCheckup(ctx, address, spend, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Run(ctx, cu); err != nil {
		t.Fatalf("run: %v", err)
	}
	cu, err = s.Store.Checkup(ctx, cu.ID)
	if err != nil || cu.Status != store.CheckupReady {
		t.Fatalf("check-up %s %v", cu.Status, err)
	}
	var r Report
	if err := json.Unmarshal(cu.Report, &r); err != nil {
		t.Fatal(err)
	}
	return cu, r
}

// Any other address with no CoinGecko key: Solana is read and the setup
// graded; amounts without dollar values; the runway says why it is not
// known.
func TestLiveCheckupWithoutPrices(t *testing.T) {
	st := testStore(t)
	f := newFake()
	agent := squads.Member{Key: key("agent"), Permissions: squads.PermInitiate | squads.PermVote | squads.PermExecute}
	ms := f.multisig("ms", 1, 0, wallet.PublicKey{}, append(signers(1, "s"), agent)...)
	v0, _, _ := squads.VaultAddress(ms, 0)
	f.lamports[v0.String()] = 2_500_000_000
	usdc := check.DefaultStables[0]
	f.tokens[v0.String()] = []fakeTokenAc{{mint: usdc, amount: 12_000_000_000, decimals: 6}, {mint: key("other mint").String(), amount: 5, decimals: 0}}
	s := &Service{Store: st, Queue: fairuse.NewQueue(1), CG: cg.New(func() string { return "" }, st), RPC: func() vault.Caller { return f }}
	_, r := runOne(t, s, ms.String(), nil)
	if r.Kind != KindSquads || r.Vault != v0.String() {
		t.Fatalf("kind %s vault %s", r.Kind, r.Vault)
	}
	if sg := r.Signing; sg == nil || sg.Grade.Grade != GradeWork || sg.Line != "1 of this team's 2 signers must approve before money moves." || sg.ValueKnown || sg.Retry || len(sg.Facts["limits"]) != 1 {
		t.Fatalf("signing %+v", r.Signing)
	}
	if r.Money.PricesKnown || r.Money.Line != SentenceNoCoinGecko || r.Money.Grade != GradeUnknown || r.Money.Total != nil || len(r.Money.Holdings) != 3 {
		t.Fatalf("money %+v", r.Money)
	}
	syms := map[string]string{}
	for _, h := range r.Money.Holdings {
		syms[h.Symbol] = h.Amount.Display
		if h.Value != nil || h.Price != nil || len(h.Amount.FactIDs) != 1 {
			t.Fatalf("holding %+v", h)
		}
	}
	if syms["USDC"] != "12,000" || syms["SOL"] != "2.5" {
		t.Fatalf("amounts %v", syms)
	}
	if r.Runway.Known || r.Runway.Grade != GradeUnknown || r.Runway.Say != SentenceNoCoinGecko || r.Runway.Retry || r.Parts[1].Retry || r.Fix.Status != "none" {
		t.Fatalf("runway %+v fix %+v", r.Runway, r.Fix)
	}
	if r.Verdict.Sentence != "1 of 4 parts of this Squads needs work." || !strings.HasPrefix(r.Verdict.Sentence+" "+r.Verdict.Sub,
		"1 of 4 parts of this Squads needs work. Too few signers must approve. Money, runway and") {
		t.Fatalf("verdict %q %q", r.Verdict.Sentence, r.Verdict.Sub)
	}
	// Never a key or a setup step in what a person reads about the money.
	b, _ := json.Marshal([]any{r.Money, r.Runway, r.Verdict})
	for _, w := range []string{"key", "Key", "setup"} {
		if strings.Contains(string(b), w) {
			t.Fatalf("report mentions %q", w)
		}
	}

	// A second vault holding money is the same treasury: its coins are
	// added to the first's (USDC with USDC, SOL with SOL), pasted by the
	// multisig or by either vault.
	v1, _, _ := squads.VaultAddress(ms, 1)
	f.lamports[v1.String()] = 500_000_000
	f.tokens[v1.String()] = []fakeTokenAc{{mint: usdc, amount: 3_000_000_000, decimals: 6}, {mint: key("third mint").String(), amount: 7, decimals: 0}}
	f.vaultTxs[v1.String()] = ms
	for _, pasted := range []string{ms.String(), v1.String()} {
		_, rv := runOne(t, s, pasted, nil)
		got := map[string]string{}
		for _, h := range rv.Money.Holdings {
			got[h.Symbol] = h.Amount.Display
		}
		if rv.Vaults != 2 || got["USDC"] != "15,000" || got["SOL"] != "3" || len(rv.Money.Holdings) != 4 {
			t.Fatalf("two vaults, pasted %s: %d vaults %v", pasted[:4], rv.Vaults, got)
		}
	}
	delete(f.lamports, v1.String())
	delete(f.tokens, v1.String())
	delete(f.vaultTxs, v1.String())

	// Spending limits that could not be read: not known, with a retry.
	f.noLimits = true
	_, r2 := runOne(t, s, ms.String(), nil)
	if r2.Signing == nil || !r2.Signing.Retry || len(r2.Signing.Facts["limits"]) != 0 {
		t.Fatalf("limits unread %+v", r2.Signing)
	}
	f.noLimits = false

	// A plain wallet with a monthly spend given: signing not graded.
	w := key("wallet")
	f.lamports[w.String()] = 1_000_000_000
	spend := 1000.0
	_, rw := runOne(t, s, w.String(), &spend)
	if rw.Kind != KindWallet || rw.Signing != nil || rw.Runway.SpendFrom != "given" || rw.Parts[0].Grade != GradeNone ||
		rw.Parts[0].Line != "One key controls this wallet." {
		t.Fatalf("wallet %+v", rw)
	}

	// A plain wallet holding nothing: nothing to check.
	cu, err := st.CreateCheckup(context.Background(), key("nothing").String(), nil, "test", "maker")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Run(context.Background(), cu); err != errNotFound {
		t.Fatalf("empty wallet: %v", err)
	}
}

// Why a check-up stopped: Solana's words only when Solana was asked and
// did not answer.
func TestFailSentence(t *testing.T) {
	at := time.Date(2026, 12, 5, 14, 23, 0, 0, time.UTC)
	s := &Service{Now: func() time.Time { return at }}
	sol := solanaCaller{c: deadCaller{}}.Call(context.Background(), "getAccountInfo", nil, nil)
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("balances: %w", sol), "The check-up could not finish at 14:23 UTC. Nothing was saved. Try again in a minute."},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), "The check-up took longer than 3 minutes, so Mandate stopped it at 14:23 UTC."},
		{errors.New("store: connection reset"), "Mandate could not finish this check-up at 14:23 UTC because of a problem on its own side."},
	}
	for _, c := range cases {
		if got := s.failSentence(c.err); !strings.HasPrefix(got, c.want) {
			t.Errorf("%v: %q", c.err, got)
		}
	}
	if !s.ReadsAddresses() {
		t.Fatal("no Connected: reads addresses")
	}
	s.Connected = func() bool { return false }
	if s.ReadsAddresses() {
		t.Fatal("not connected: reads no address")
	}
}

type deadCaller struct{}

func (deadCaller) Call(context.Context, string, any, any) error {
	return errors.New("connection refused")
}
