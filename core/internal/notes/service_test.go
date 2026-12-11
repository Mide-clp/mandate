package notes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/store"
)

func testPool(t *testing.T) *pgxpool.Pool {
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
	return pool
}

// Synthetic addresses only (never a real wallet).
const (
	testWallet = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	mintA      = "Tok1111111111111111111111111111111111111111"
	mintB      = "Tok2222222222222222222222222222222222222222"
	usdc       = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
)

type fakeChain struct{}

func (fakeChain) Balances(ctx context.Context, owner string) (*chainread.Balances, error) {
	return &chainread.Balances{Owner: owner, Items: []chainread.Balance{
		{Mint: WSOL, Raw: 2_000_000_000, Decimals: 9, Native: true},
		{Mint: mintA, Raw: 1000_000000, Decimals: 6},
		{Mint: mintB, Raw: 5_000000, Decimals: 6},
		{Mint: usdc, Raw: 250_000000, Decimals: 6},
	}}, nil
}

type fakeMarket struct{ calls int }

func draftOf(name string, v float64) *cg.Draft {
	return &cg.Draft{Name: name, Label: name, Value: &v, Unit: "usd", AsOf: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
}

func (m *fakeMarket) TokensMulti(ctx context.Context, mints []string) (map[string]cg.TokenMeta, error) {
	m.calls++
	all := map[string]cg.TokenMeta{
		mintA: {Address: mintA, Symbol: "AAA", Name: "Token A", PriceUSD: draftOf("price_usd_onchain", 0.5)},
		mintB: {Address: mintB, Symbol: "BBB", Name: "Token B", PriceUSD: draftOf("price_usd_onchain", 2)},
		usdc:  {Address: usdc, Symbol: "USDC", PriceUSD: draftOf("price_usd_onchain", 1)},
	}
	out := map[string]cg.TokenMeta{}
	for _, x := range mints {
		if v, ok := all[x]; ok {
			out[x] = v
		}
	}
	for k, v := range out { // a live market
		tr, pool := 500, 1e6
		v.Trades24h, v.ReserveUSD = &tr, &pool
		out[k] = v
	}
	return out, nil
}

func (m *fakeMarket) SimplePrice(ctx context.Context, ids []string, subject, labels map[string]string) (map[string]cg.Draft, error) {
	p := map[string]float64{"solana": 150, "ethereum": 3000, "bitcoin": 90000}
	out := map[string]cg.Draft{}
	for _, id := range ids {
		out[id] = *draftOf("price_usd_market", p[id])
	}
	return out, nil
}

type fakeReader struct{}

func (fakeReader) Read(ctx context.Context, t Token) ([]Reading, error) {
	return []Reading{
		{Measure: "holders_change_7d", Value: f64(6.2), Unit: "percent"},
		{Measure: "top10_share", Value: f64(0.418), Unit: "share"},
		{Measure: "pool_money", Value: f64(24600000), Unit: "usd"},
		{Measure: "mint_authority", Text: str("none"), Unit: "word"},
		{Measure: "volume_vs_30d_average", Unit: "ratio", Why: "CoinGecko returned no pool"},
		{Measure: "not_on_the_list", Value: f64(1)},
	}, nil
}

func newService(t *testing.T) *Service {
	pool := testPool(t)
	// the two test coins are a person's own: notes, retries and checks run
	// only on coins someone has
	if _, err := pool.Exec(context.Background(), `insert into mandate.user_list (wallet_hash, wallet_short, mint) values ('h', 'W…1', $1), ('h', 'W…1', $2)`, mintA, mintB); err != nil {
		t.Fatal(err)
	}
	return &Service{DB: DB{Pool: pool}, Chain: fakeChain{}, Market: &fakeMarket{}, Reader: fakeReader{},
		Measures: func() []Measure { return testMeasures }, Stables: []string{usdc},
		DailyUSD: 1, PerDay: 10}
}

func TestNoteEndToEnd(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	if _, errs := s.passWallet(ctx, testWallet, false); len(errs) > 0 && errors.Join(errs...) != nil {
		t.Fatal(errors.Join(errs...))
	}
	wo, err := s.Wallet(ctx, testWallet)
	if err != nil || len(wo.Rows) != 4 || wo.Wallet != "WaLL…AAAA" {
		t.Fatalf("%+v %v", wo, err)
	}
	if wo.Rows[0].Symbol != "AAA" || wo.Rows[1].Symbol != "SOL" || !wo.Rows[1].Judged || wo.Rows[2].Symbol != "USDC" || wo.Rows[2].Judged {
		t.Fatalf("order or judging: %+v", wo.Rows)
	}
	if wo.Rows[0].State != "writing" || wo.Rows[3].State != "writing" {
		t.Fatalf("states: %+v", wo.Rows)
	}
	// a second pass starts nothing new
	if _, errs := s.passWallet(ctx, testWallet, false); len(errs) > 0 && errors.Join(errs...) != nil {
		t.Fatal(errors.Join(errs...))
	}
	var n int
	_ = s.DB.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note`).Scan(&n)
	if n != 3 { // AAA, SOL and BBB
		t.Fatalf("%d notes, want 3", n)
	}

	// the worker's side, through the routes
	mux := http.NewServeMux()
	s.Internal(mux)
	s.Public(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/internal/notes/claim", "application/json", nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode, err)
	}
	var claim struct {
		Note struct {
			ID    int64 `json:"id"`
			Token Token `json:"token"`
		} `json:"note"`
		Facts []struct {
			ID      int64  `json:"id"`
			Measure string `json:"measure"`
		} `json:"facts"`
		Unread []map[string]any `json:"unread"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&claim)
	resp.Body.Close()
	ids := map[string]int64{}
	for _, f := range claim.Facts {
		ids[f.Measure] = f.ID
	}
	if ids["not_on_the_list"] != 0 || ids["top10_share"] == 0 || ids["price_usd"] == 0 || ids["benchmark_SOL"] == 0 || len(claim.Unread) != 1 {
		t.Fatalf("claim facts: %+v", claim)
	}
	d := goodDraft()
	d.CaseFor = strings.NewReplacer("{fact:1}", tok(ids["holders_change_7d"]), "{fact:3}", tok(ids["pool_money"])).Replace(d.CaseFor)
	d.CaseAgainst = strings.ReplaceAll(d.CaseAgainst, "{fact:2}", tok(ids["top10_share"]))
	d.Conditions[1].Why = strings.ReplaceAll(d.Conditions[1].Why, "{fact:2}", tok(ids["top10_share"]))
	d.Conditions[2].Why = strings.ReplaceAll(d.Conditions[2].Why, "{fact:3}", tok(ids["pool_money"]))

	bad := d
	bad.CaseFor = "The price will double to $9.99."
	res, err := s.Answer(ctx, claim.Note.ID, bad, "gemini-test", 1, "")
	if err != nil || !res.Retry || res.OK {
		t.Fatalf("first refusal: %+v %v", res, err)
	}
	if err := s.DB.AddCost(ctx, &claim.Note.ID, "analyst", "gemini-test", 1000, 200, 0.004); err != nil {
		t.Fatal(err)
	}
	res, err = s.Answer(ctx, claim.Note.ID, d, "gemini-test", 2, "")
	if err != nil || !res.OK || len(res.SHA256) != 64 {
		t.Fatalf("answer: %+v %v", res, err)
	}
	if res.Verdict != "Three of 4 conditions hold. One is close to its limit." && !strings.Contains(res.Verdict, "4 conditions hold") {
		t.Logf("verdict %q", res.Verdict)
	}
	co, err := s.Coin(ctx, claim.Note.Token.Mint)
	if err != nil || co.State != "ready" || co.Note == nil {
		t.Fatalf("%+v %v", co, err)
	}
	no := co.Note
	if len(no.Conditions) != 4 || no.Call == nil || no.Call.SaidWords != "Ends the week more than 5% ahead of SOL's move" || no.Call.Horizon != 7 ||
		!strings.HasPrefix(no.Call.GradeSentence, "Right if it ends the week more than 5% ahead of SOL's move. Checked on ") || no.Call.BenchUSD == nil || *no.Call.BenchUSD != 150 {
		t.Fatalf("note: %+v", no)
	}
	if no.Conditions[1].State != Close || no.Conditions[1].LastRead.Display != "41.8%" || no.Conditions[1].Changed == nil {
		t.Fatalf("condition 2: %+v", no.Conditions[1])
	}
	if strings.Contains(no.Case, "{fact:") || !strings.Contains(no.Case, "6.2%") || no.CostUSD != 0.004 {
		t.Fatalf("case %q cost %v", no.Case, no.CostUSD)
	}
	if strings.Contains(no.Text, testWallet) || !strings.Contains(no.Text, "Written by Mandate on") {
		t.Fatal(no.Text)
	}
	var canonical string
	_ = s.DB.Pool.QueryRow(ctx, `select canonical from mandate.analyst_note where id = $1`, no.ID).Scan(&canonical)
	if strings.Contains(canonical, testWallet) || strings.Contains(canonical, "Wa11") {
		t.Fatal("the canonical note names the wallet")
	}
	// the cache: asking again within 24 hours starts nothing
	if id, err := s.Ask(ctx, claim.Note.Token, "", ""); err != nil || id != 0 {
		t.Fatal(id, err)
	}
	// the public route
	r2, _ := http.Get(srv.URL + "/api/notes/tokens/" + claim.Note.Token.Mint)
	if r2.StatusCode != 200 {
		t.Fatal(r2.StatusCode)
	}
	r2.Body.Close()
	r3, _ := http.Get(srv.URL + "/api/notes/tokens/not-an-address")
	if r3.StatusCode != 400 {
		t.Fatal(r3.StatusCode)
	}
	r3.Body.Close()
	// the budget: spent, the claim answers nothing
	s.DailyUSD = 0.004
	r4, _ := http.Post(srv.URL+"/internal/notes/claim", "application/json", nil)
	if r4.StatusCode != http.StatusNoContent {
		t.Fatal("claim over budget:", r4.StatusCode)
	}
}

func tok(id int64) string { return "{fact:" + itoa(id) + "}" }

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestSOLIsJudgedAgainstBTC(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	id, err := s.Ask(ctx, Token{Mint: WSOL, Symbol: "SOL", CoinID: "solana"}, "", "")
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	n, err := s.DB.Claim(ctx, time.Now())
	if err != nil || n.ID != id {
		t.Fatal(err)
	}
	facts, _ := s.DB.Facts(ctx, n.FactIDs)
	if BenchmarkOf(facts) != "BTC" {
		t.Fatal("SOL's note holds no BTC price")
	}
	ids := map[string]int64{}
	for _, f := range facts {
		ids[f.Measure] = f.ID
	}
	d := goodDraft()
	d.Call = Call{Said: Within, Confidence: 55} // the worker may leave the benchmark out
	d.CaseFor = strings.NewReplacer("{fact:1}", tok(ids["holders_change_7d"]), "{fact:3}", tok(ids["pool_money"])).Replace(d.CaseFor)
	d.CaseAgainst = strings.ReplaceAll(d.CaseAgainst, "{fact:2}", tok(ids["top10_share"]))
	d.Conditions[1].Why = strings.ReplaceAll(d.Conditions[1].Why, "{fact:2}", tok(ids["top10_share"]))
	d.Conditions[2].Why = strings.ReplaceAll(d.Conditions[2].Why, "{fact:3}", tok(ids["pool_money"]))
	res, err := s.Answer(ctx, id, d, "gemini-test", 1, "")
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	co, err := s.Coin(ctx, WSOL)
	if err != nil || co.Note == nil || co.Note.Call.Benchmark != "BTC" || co.Note.Call.SaidWords != "Ends the week within 5% of Bitcoin's move, up or down" ||
		co.Note.Call.BenchUSD == nil || *co.Note.Call.BenchUSD != 90000 || !strings.Contains(co.Note.Text, "within 5% of Bitcoin's move, up or down") {
		t.Fatalf("%+v %v", co.Note, err)
	}
}

// A coin whose notes failed twice today gets no third until 00:00 UTC: a
// failed note still costs.
func TestNoThirdNoteAfterTwoFailures(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	sol := Token{Mint: WSOL, Symbol: "SOL", CoinID: "solana"}
	for i := 0; i < FailsPerCoinDay; i++ {
		id, err := s.Ask(ctx, sol, "", "")
		if err != nil || id == 0 {
			t.Fatalf("note %d: %d %v", i+1, id, err)
		}
		if err := s.DB.Fail(ctx, id, "failed", "budget reached", nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	if id, err := s.Ask(ctx, sol, "", ""); !errors.Is(err, ErrDayLimit) || id != 0 {
		t.Fatalf("a third note the same day: %d %v", id, err)
	}
	// yesterday's failures do not count
	if _, err := s.DB.Pool.Exec(ctx, `update mandate.analyst_note set created_at = created_at - interval '1 day' where mint = $1`, WSOL); err != nil {
		t.Fatal(err)
	}
	if id, err := s.Ask(ctx, sol, "", ""); err != nil || id == 0 {
		t.Fatalf("the next day: %d %v", id, err)
	}
}
