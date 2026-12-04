package checkup

import (
	"context"
	"encoding/json"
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
	"github.com/mide-clp/mandate/internal/story"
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
	cu, err := s.Store.CreateCheckup(ctx, address, spend, "test")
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

// The sample team's check-up, keyless: the story's treasury when the
// problem was found (before the fix: $62,779, JUP 47.1%) priced from
// the recorded answers, its setup from the story, labelled sample data, and
// every figure opening its facts.
func TestSampleCheckup(t *testing.T) {
	st := testStore(t)
	sto, err := story.Load("../../../fixtures/sample/story.json")
	if err != nil {
		t.Fatal(err)
	}
	sm, err := LoadSample(sto, "../../..", st)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: st, Sample: sm, Queue: fairuse.NewQueue(1), CG: cg.New(func() string { return "" }, "", st),
		RPC: func() vault.Caller { t.Fatal("the sample team needs no Solana read"); return nil }}
	cu, r := runOne(t, s, sm.Multisig, nil)
	b, _ := json.MarshalIndent(r, "", "  ")
	t.Logf("%s", b)
	if !r.Sample || r.Name != "Orbit Labs" || r.Banner == nil || *r.Banner != sto.Team.SampleBanner || r.Kind != KindSquads {
		t.Fatalf("sample labels %+v", r)
	}
	if r.Money.Total == nil || r.Money.Total.Display != "$62,779" {
		t.Fatalf("total %+v", r.Money.Total)
	}
	if l := r.Money.Largest; l == nil || l.Symbol != "JUP" || l.Share.Display != "47.1%" || !l.Above || l.Limit.Display != "40%" {
		t.Fatalf("largest %+v", r.Money.Largest)
	}
	if r.Headline.Sentence != "1 problem: 47.1% in one token (JUP), above the suggested 40% limit." {
		t.Fatalf("headline %q", r.Headline.Sentence)
	}
	if rw := r.Runway; !rw.Known || rw.Months.Display != "11.5 months" || rw.MonthlySpend.Display != "$2,250" || rw.SpendFrom != "team" {
		t.Fatalf("runway %+v", rw)
	}
	if su := r.Setup; su == nil || su.Grade.Setup != "3 of 5" || su.Grade.Result != "meets" || su.TimeLock.Display != "none" || su.Members.Display != "6" {
		t.Fatalf("setup %+v", r.Setup)
	}
	if e := r.Money.Exit; e == nil || !e.Known || !strings.HasPrefix(e.Sentence, "Selling a quarter of the JUP (31,875 JUP, about $") {
		t.Fatalf("exit %+v", r.Money.Exit)
	}
	if len(r.Replays) != 0 || r.Replays == nil {
		t.Fatal("replays must be an empty list")
	}
	// The total opens its fact, worked from each holding's value.
	f, err := st.CheckupFact(context.Background(), cu.ID, r.Money.Total.FactIDs[0])
	if err != nil || f.Name != "total_usd" || len(f.Parents) == 0 {
		t.Fatalf("total fact %+v %v", f, err)
	}
	var price *Figure
	for _, h := range r.Money.Holdings {
		if h.Symbol == "JUP" {
			price = h.Price
		}
	}
	pf, err := st.CheckupFact(context.Background(), cu.ID, price.FactIDs[0])
	if err != nil || pf.Source != "coingecko" || pf.ResponseHash == nil {
		t.Fatalf("price fact %+v %v", pf, err)
	}
	if resp, err := st.CheckupResponse(context.Background(), cu.ID, *pf.ResponseHash); err != nil || !resp.Recorded {
		t.Fatalf("stored answer %v", err)
	}
	// The vault's address is the sample team's too.
	_, rv := runOne(t, s, sm.Vault, nil)
	if rv.Kind != KindSquadsVault || rv.Money.Total.Display != "$62,779" {
		t.Fatalf("vault %s %+v", rv.Kind, rv.Money.Total)
	}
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
	s := &Service{Store: st, Queue: fairuse.NewQueue(1), CG: cg.New(func() string { return "" }, "", st), RPC: func() vault.Caller { return f }}
	_, r := runOne(t, s, ms.String(), nil)
	if r.Sample || r.Kind != KindSquads || r.Vault != v0.String() {
		t.Fatalf("kind %s vault %s", r.Kind, r.Vault)
	}
	if r.Setup == nil || r.Setup.Grade.Result != "below" || r.Setup.Grade.Setup != "1 of 2" || r.Setup.Grade.ValueKnown {
		t.Fatalf("setup %+v", r.Setup)
	}
	if r.Headline.Sentence != "1 problem: signing below the security standard." {
		t.Fatalf("headline %q", r.Headline.Sentence)
	}
	if r.Money.PricesKnown || r.Money.Sentence != SentenceNoPrices || r.Money.Total != nil || len(r.Money.Holdings) != 3 {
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
	if r.Runway.Known || !strings.HasPrefix(r.Runway.Sentence, "Runway is not known") || len(r.Sources) != 1 {
		t.Fatalf("runway %+v sources %v", r.Runway, r.Sources)
	}
	for _, w := range []string{"key", "Key", "CoinGecko key", "setup"} {
		b, _ := json.Marshal(r.Money)
		if strings.Contains(string(b), w+" ") {
			t.Fatalf("money part mentions %q", w)
		}
	}

	// A plain wallet with a monthly spend given: no setup part.
	w := key("wallet")
	f.lamports[w.String()] = 1_000_000_000
	spend := 1000.0
	_, rw := runOne(t, s, w.String(), &spend)
	if rw.Kind != KindWallet || rw.Setup != nil || rw.Runway.SpendFrom != "given" || rw.Headline.Sentence != "No problems found." {
		t.Fatalf("wallet %+v", rw)
	}
	_ = time.Now
}
