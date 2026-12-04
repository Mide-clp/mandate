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
	_ = os.WriteFile(os.TempDir()+"/checkup-sample.json", b, 0o600)
	t.Logf("%s", b)
	if !r.Sample || r.Banner == nil || *r.Banner != sto.Team.SampleBanner || r.Kind != KindSquads {
		t.Fatalf("sample labels %+v", r)
	}
	if strings.Contains(string(b), sto.Team.Name) {
		t.Fatal("a check-up never names a team")
	}
	if r.Money.Total == nil || r.Money.Total.Display != "$62,779" || r.Money.Grade != GradeWork {
		t.Fatalf("total %+v", r.Money.Total)
	}
	if l := r.Money.Largest; l == nil || l.Symbol != "JUP" || l.Share.Display != "47.1%" || !l.Above || l.Limit.Display != "40%" {
		t.Fatalf("largest %+v", r.Money.Largest)
	}
	if r.Money.Line != "47.1% of your treasury is in one token, JUP." || !strings.HasPrefix(r.Money.Say, "Mandate suggests no token above 40% of the treasury. Selling 19,315 JUP (15% of it) would bring it to 40.0% and move its price about ") ||
		r.Parts[1].Say != r.Money.Say {
		t.Fatalf("money line %q say %q", r.Money.Line, r.Money.Say)
	}
	if rw := r.Runway; !rw.Known || rw.Months.Display != "11.5 months" || rw.MonthlySpend.Display != "$2,250" || rw.SpendFrom != "team" || rw.Grade != GradeGood {
		t.Fatalf("runway %+v", rw)
	}
	if sg := r.Signing; sg == nil || sg.Line != "3 of your 5 signers must approve before money moves." || len(sg.Rows) != 6 || len(sg.Facts["limits"]) != 1 || len(sg.Facts["std"]) != 1 || sg.Retry {
		t.Fatalf("signing %+v", r.Signing)
	}
	if e := r.Money.Exit; e == nil || e.PriceMove == nil || !strings.HasPrefix(e.Sentence, "If you sold a quarter of your JUP (31,875 JUP, about $") {
		t.Fatalf("exit %+v", r.Money.Exit)
	}
	if fx := r.Fix; fx.SellAmount != nil && !strings.Contains(fx.Title, "Sell "+fx.SellAmount.Display+" ") {
		t.Fatalf("the fix's amount %q must read as its title says it: %q", fx.SellAmount.Display, fx.Title)
	}
	if fx := r.Fix; fx.Status != "ready" || !strings.HasPrefix(fx.Title, "Sell ") || !strings.Contains(fx.Title, " JUP for at least ") || fx.SellAmount == nil {
		t.Fatalf("fix %+v", r.Fix)
	}
	if len(r.Parts) != 4 || r.Parts[3].Grade != GradeDays || len(r.MarketDays) != 2 || r.Verdict.Sentence == "" || !r.Verdict.FixReady {
		t.Fatalf("parts %+v verdict %+v", r.Parts, r.Verdict)
	}
	// Both market days carry numbers from the recorded CoinGecko answers;
	// JUP did not trade on 11 March 2023, so it stays at today's price.
	if p := r.Parts[3]; p.Name != "On a bad market day" || p.Line != "You would have lost about $9,100 on 10 October 2025." ||
		p.Say != "And about $2,530 on 11 March 2023, not counting JUP, which had no price that day. The fix would cut the first loss by about $1,220." ||
		r.MarketDays[0].Says != "Your treasury would have fallen 14.5%, to $53,700. JUP fell most." ||
		strings.Contains(p.Line, p.GradeWords) {
		t.Fatalf("days part %+v", p)
	}
	d0, d1 := r.MarketDays[0], r.MarketDays[1]
	if d0.Lost == nil || d0.Fall == nil || len(d0.Moves) != 4 || d0.Moves[0].Move == nil || d0.FixLine == "" || d1.Moves[0].Move != nil || d1.Note == "" ||
		d1.RunwayAfter == nil || d1.RunwayAfter.Display != "10.5 months" {
		t.Fatalf("days %+v %+v", d0, d1)
	}
	mf, err := st.CheckupFact(context.Background(), cu.ID, d0.Moves[0].Move.FactIDs[1])
	if err != nil || mf.ResponseHash == nil || *mf.ResponseHash == "" {
		t.Fatalf("a day's price opens its CoinGecko answer: %+v %v", mf, err)
	}
	for _, h := range r.Money.Holdings {
		if h.Value != nil && h.Share == nil {
			t.Fatalf("holding %+v", h)
		}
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
	if sg := r.Signing; sg == nil || sg.Grade.Grade != GradeWork || sg.Line != "1 of your 2 signers must approve before money moves." || sg.ValueKnown || sg.Retry || len(sg.Facts["limits"]) != 1 {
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
	for _, w := range []string{"key", "Key", "setup", "Example Co-op", "Co-op"} {
		if strings.Contains(string(b), w) {
			t.Fatalf("report mentions %q", w)
		}
	}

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
		{fmt.Errorf("balances: %w", sol), "Solana did not answer at 14:23 UTC. Nothing was saved, and this try does not use up one of your check-ups for today. Try again in a minute."},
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
		t.Fatal("not connected: sample only")
	}
}

type deadCaller struct{}

func (deadCaller) Call(context.Context, string, any, any) error {
	return errors.New("connection refused")
}
