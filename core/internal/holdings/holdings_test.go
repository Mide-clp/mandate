package holdings

import (
	"context"
	"encoding/json"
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
	"github.com/mide-clp/mandate/internal/notes"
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
	walletA = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	walletB = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	walletC = "WaLLetCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
	usdc    = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
)

var mints = []string{
	"Tok1111111111111111111111111111111111111111",
	"Tok2222222222222222222222222222222222222222",
	"Tok3333333333333333333333333333333333333333",
	"Tok4444444444444444444444444444444444444444",
	"Tok5555555555555555555555555555555555555555",
	"Tok6666666666666666666666666666666666666666",
}

// fakeChain: walletA holds SOL, USDC and six tokens; walletB only SOL and
// USDC; walletC nothing.
type fakeChain struct{ calls int }

func (c *fakeChain) Balances(ctx context.Context, owner string) (*chainread.Balances, error) {
	c.calls++
	b := &chainread.Balances{Owner: owner}
	switch owner {
	case walletA:
		b.Items = append(b.Items, chainread.Balance{Mint: notes.WSOL, Raw: 2_250_000_000, Decimals: 9, Native: true},
			chainread.Balance{Mint: usdc, Raw: 50_000000, Decimals: 6})
		for i, m := range mints {
			b.Items = append(b.Items, chainread.Balance{Mint: m, Raw: uint64((i + 1) * 10_000000), Decimals: 6})
		}
	case walletB:
		b.Items = append(b.Items, chainread.Balance{Mint: notes.WSOL, Raw: 1_000_000_000, Decimals: 9, Native: true},
			chainread.Balance{Mint: usdc, Raw: 50_000000, Decimals: 6})
	}
	return b, nil
}

type fakeMarket struct{ calls int }

func draft(v float64) *cg.Draft {
	return &cg.Draft{Name: "price_usd", Label: "price", Value: &v, Unit: "usd", AsOf: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
}

func (m *fakeMarket) TokensMulti(ctx context.Context, ms []string) (map[string]cg.TokenMeta, error) {
	m.calls++
	out := map[string]cg.TokenMeta{}
	for _, x := range ms {
		if x == usdc {
			out[x] = cg.TokenMeta{Address: x, Symbol: "USDC", PriceUSD: draft(1)}
		}
		for i, y := range mints {
			if x == y {
				out[x] = cg.TokenMeta{Address: x, Symbol: "T" + string(rune('A'+i)), PriceUSD: draft(1)}
			}
		}
	}
	for k, v := range out { // a live market
		tr, pool := 500, 1e6
		v.Trades24h, v.ReserveUSD = &tr, &pool
		out[k] = v
	}
	return out, nil
}

func (m *fakeMarket) SimplePrice(ctx context.Context, ids []string, subject map[string]string, labels map[string]string) (map[string]cg.Draft, error) {
	m.calls++
	return map[string]cg.Draft{"solana": *draft(20)}, nil
}

func TestHoldings(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// A note on the largest token (TF, $60) with one broken and one held
	// condition, and a note on TE ($50) with all held.
	call := `{"benchmark":"SOL","said":"ahead","confidence":58,"horizon_days":7,"band_points":5}`
	note := func(mint, sym string, written time.Time) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, fact_ids, case_for, case_against, call, verdict, sha256, written_at)
			values ($1, $2, 'Token', 'ready', '{}', 'For.', 'Against.', $3, 'v', 'sha-' || $2, $4) returning id`, mint, sym, call, written).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	cond := func(nid int64, n int, sentence string, reads ...any) {
		var cid int64
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence, fact_ids)
			values ($1, $2, 'top10_share', 'lte', 0.4, 'share', $3, '{}') returning id`, nid, n, sentence).Scan(&cid); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(reads); i += 2 {
			exec(`insert into mandate.analyst_reading (condition_id, value, state, read_at) values ($1, 0.3, $2, $3)`, cid, reads[i], reads[i+1])
		}
	}
	d5 := time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)
	d6 := time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC)
	d7 := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)
	nf := note(mints[5], "TF", d5)
	cond(nf, 1, "Share held by the 10 largest holders stays at or below 40%", "holds", d5, "holds", d6, "broken", d7)
	cond(nf, 2, "Holders keep growing", "holds", d5, "holds", d6, "holds", d7)
	ne := note(mints[4], "TE", d5)
	cond(ne, 1, "Money in pools stays above $1 million", "holds", d5, "close", d6, "close", d7)

	chain, market := &fakeChain{}, &fakeMarket{}
	connected := true
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}, Chain: chain, Market: market, Stables: []string{usdc}, Now: func() time.Time { return now }},
		Connected: func() bool { return connected }, Now: func() time.Time { return now }}

	// A visitor: the largest 5 of 8 (TF $60, TE $50, USDC $50, SOL $45, TD $40), worst first;
	// USDC is shown and not researched; SOL is researched like any coin.
	p, err := s.Build(ctx, walletA, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.State != StateReady || p.Wallet != "WaLL…AAAA" || p.Count != 8 || p.Shown != 5 || p.Cap != 5 || !p.Capped || len(p.Judged) != 4 || len(p.Listed) != 1 {
		b, _ := json.Marshal(p)
		t.Fatalf("visitor page %s", b)
	}
	if p.Judged[0].Symbol != "TF" || p.Judged[0].Worst != "broken" || p.Judged[1].Symbol != "TE" || p.Judged[1].Worst != "holds" ||
		p.Judged[2].Symbol != "SOL" || p.Judged[3].Symbol != "TD" || p.Judged[3].State != RowNone || p.Listed[0].Symbol != "USDC" || p.Judged[0].Tally != "1 of 2 within limit, 1 broken" {
		b, _ := json.Marshal(p.Judged)
		t.Fatalf("judged rows %s", b)
	}
	if p.Judged[0].BrokenID == nil || p.Judged[1].BrokenID != nil {
		t.Fatalf("the broken condition's id: %v %v", p.Judged[0].BrokenID, p.Judged[1].BrokenID)
	}
	if p.Sentence != "A condition broke on TF, one of the 5 coins in this wallet." ||
		p.Sub != "Share held by the 10 largest holders stays at or below 40%. 2 more have no note yet. "+
			"Mandate does not start notes for visitors. If this is your wallet, sign in with it to get a note on each of its largest 25 holdings." {
		t.Fatalf("headline %q / %q", p.Sentence, p.Sub)
	}
	if p.Skipped != "Mandate researches 7 of the 8 coins in this wallet. 1 is shown and not researched: a stablecoin." || len(p.LeftOut) != 0 {
		t.Fatalf("skipped %q %+v", p.Skipped, p.LeftOut)
	}
	if c := p.Judged[0].Note.Conditions[0]; c.Changed == nil || !c.Changed.Equal(d7) {
		t.Fatalf("broken condition changed %+v", c.Changed)
	}
	if p.Since != nil {
		t.Fatal("a first visit has no since")
	}
	if chain.calls != 1 || market.calls != 2 {
		t.Fatalf("a new read: %d Solana, %d CoinGecko calls", chain.calls, market.calls)
	}

	// The owner, signed in with the wallet, sees all 8, from the stored read (no new calls).
	p, _ = s.Build(ctx, walletA, true, nil)
	if p.Shown != 8 || p.Cap != 25 || p.Capped || len(p.Judged) != 7 || chain.calls != 1 || market.calls != 2 {
		t.Fatalf("owner: shown %d cap %d calls %d/%d", p.Shown, p.Cap, chain.calls, market.calls)
	}

	// Since the last visit on 6 Dec 12:00: TF broke on 7 Dec; TE was close already.
	since := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	p, _ = s.Build(ctx, walletA, false, &since)
	if p.Since == nil || len(p.Since.Changes) != 1 || p.Since.Changes[0].Symbol != "TF" || p.Since.Changes[0].State != "broken" ||
		!strings.HasPrefix(p.Since.Changes[0].Words, "TF broke a condition: share held by the 10 largest holders") {
		b, _ := json.Marshal(p.Since)
		t.Fatalf("since %s", b)
	}
	// Since 5 Dec 12:00: TE came near its limit on 6 Dec, which is within it and not a change.
	since = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	p, _ = s.Build(ctx, walletA, false, &since)
	if len(p.Since.Changes) != 1 || p.Since.Changes[0].State != "broken" {
		b, _ := json.Marshal(p.Since)
		t.Fatalf("since 5 Dec %s", b)
	}

	// Only SOL and a stablecoin: SOL is researched, with no note yet.
	p, _ = s.Build(ctx, walletB, false, nil)
	if p.State != StateNothing || len(p.Listed) != 1 || len(p.Judged) != 1 || p.Judged[0].Symbol != "SOL" || p.Sentence != "This wallet has 2 coins. Mandate has no note on any of them yet." {
		t.Fatalf("nothing %+v", p)
	}
	// No holdings at all.
	p, _ = s.Build(ctx, walletC, false, nil)
	if p.State != StateEmpty {
		t.Fatalf("empty %+v", p)
	}

	// A copy with no Solana connection: a wallet it never read cannot be read now.
	connected = false
	p, _ = s.Build(ctx, "WaLLetDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD", false, nil)
	if p.State != StateUnavailable || p.Sentence != "Mandate cannot read wallets right now." {
		t.Fatalf("unavailable %+v", p)
	}
	connected = true

	// Nothing is stored under the address: only its hash and short form.
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from mandate.analyst_holding where wallet_hash = $1 or wallet_short like '%AAAAAAAA%'`, walletA).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the address is stored: %d %v", n, err)
	}

	// Opening a wallet starts the notes its researched holdings lack, up to
	// StartsPerOpen; SOL and TD have none. A day's limit says so.
	var startedMints []string
	s.StartNote = func(ctx context.Context, tk notes.Token) error {
		startedMints = append(startedMints, tk.Mint)
		_, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, $2, 'writing', now())`, tk.Mint, tk.Symbol)
		return err
	}
	p, _ = s.Build(ctx, walletA, false, nil)
	if len(startedMints) != 2 || startedMints[0] != notes.WSOL || startedMints[1] != mints[3] || p.Writing != 2 || strings.Contains(p.Sub, "does not start notes") {
		t.Fatalf("start on open: %v writing %d sub %q", startedMints, p.Writing, p.Sub)
	}
	if _, err := pool.Exec(ctx, `delete from mandate.analyst_note where status = 'writing'`); err != nil {
		t.Fatal(err)
	}
	s.StartNote = func(ctx context.Context, tk notes.Token) error { return notes.ErrDayLimit }
	p, _ = s.Build(ctx, walletA, false, nil)
	if !strings.Contains(p.Sub, NotesLimitLine) {
		t.Fatalf("day limit sub %q", p.Sub)
	}
	s.StartNote = nil

	// The route: since from the browser, a bad address, the owner by sign-in.
	s.Signed = func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") }
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	get := func(path, signed string) (int, Page) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("X-Test-Wallet", signed)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out Page
		_ = json.NewDecoder(r.Body).Decode(&out)
		return r.StatusCode, out
	}
	if c, _ := get("/api/wallets/not-an-address", ""); c != 400 {
		t.Fatalf("bad address %d", c)
	}
	if c, out := get("/api/wallets/"+walletA+"?since=2026-12-06T12:00:00Z", ""); c != 200 || out.Shown != 5 || out.Since == nil || len(out.Since.Changes) != 1 {
		t.Fatalf("route %d %+v", c, out)
	}
	if _, out := get("/api/wallets/"+walletA, walletA); !out.Owner || out.Shown != 8 {
		t.Fatalf("signed in %+v", out)
	}
	if _, out := get("/api/wallets/"+walletA, walletB); out.Owner || out.Shown != 5 {
		t.Fatalf("signed in as another wallet %+v", out)
	}
}

// The owner, signed in with the wallet, is added to the signed-in wallets
// and told when its notes come; a visitor is not added and is told that
// Mandate does not start notes for visitors.
func TestOwnerNotes(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	db := notes.DB{Pool: pool}
	s := &Service{Notes: &notes.Service{DB: db, Chain: &fakeChain{}, Market: &fakeMarket{}, Stables: []string{usdc}, Now: func() time.Time { return now }},
		Now: func() time.Time { return now }, Signed: func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") }}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	get := func(signed string) Page {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+"/api/wallets/"+walletA, nil)
		req.Header.Set("X-Test-Wallet", signed)
		r, err := http.DefaultClient.Do(req)
		if err != nil || r.StatusCode != 200 {
			t.Fatal(err, r.StatusCode)
		}
		defer r.Body.Close()
		var out Page
		_ = json.NewDecoder(r.Body).Decode(&out)
		return out
	}
	registered := func() bool {
		_, err := db.Owner(ctx, notes.WalletHash(walletA))
		return err == nil
	}

	// A visitor, and someone signed in with another wallet: not added.
	p := get("")
	if registered() || p.State != StateNothing || !strings.HasPrefix(p.Sub, "Mandate does not start notes for visitors. If this is your wallet, sign in with it") {
		t.Fatalf("visitor: added %v, %q", registered(), p.Sub)
	}
	get(walletB)
	if registered() {
		t.Fatal("another wallet's owner cannot add this wallet")
	}

	// The owner, before the analyst ever passed: no promise.
	p = get(walletA)
	if !registered() || !p.Owner || p.Sub != "Mandate is not starting new notes just now, so these holdings have no note yet." {
		t.Fatalf("owner, no pass: %q", p.Sub)
	}
	var addr string
	_ = pool.QueryRow(ctx, `select address from mandate.owner_wallet`).Scan(&addr)
	if addr != walletA {
		t.Fatal("the owner's wallet is kept, as a session keeps it")
	}

	pass := func(kind string, at time.Time) {
		t.Helper()
		if err := db.SaveOwnerPass(ctx, notes.OwnerPass{At: at, Kind: kind, PerDay: 10, Every: notes.OwnerEvery}); err != nil {
			t.Fatal(err)
		}
	}
	sub := func() string { return get(walletA).Sub }
	pass(notes.PassOK, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, "Mandate writes a note on each of these holdings at its next pass, within the hour.") {
		t.Fatalf("ok: %q", got)
	}
	pass(notes.PassFull, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, NotesLimitLine) {
		t.Fatalf("full: %q", got)
	}
	pass(notes.PassDay, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, NotesLimitLine) {
		t.Fatalf("day: %q", got)
	}
	pass(notes.PassRefused, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, "Mandate is not starting new notes just now") {
		t.Fatalf("refused: %q", got)
	}
	pass(notes.PassOK, now.Add(-2*time.Hour)) // the analyst stopped: no promise
	if got := sub(); !strings.HasPrefix(got, "Mandate is not starting new notes just now") {
		t.Fatalf("stale: %q", got)
	}
	// Passed today: once a day, the next time said.
	pass(notes.PassOK, now.Add(-5*time.Minute))
	if err := db.MarkOwnerPassed(ctx, notes.WalletHash(walletA), time.Date(2026, 12, 8, 9, 15, 0, 0, time.UTC), 0); err != nil {
		t.Fatal(err)
	}
	if got := sub(); !strings.HasPrefix(got, "Mandate last started notes for this wallet at 09:15 UTC, and does so once a day. The holdings without a note can get one after 09:15 UTC on Wed 9 Dec.") {
		t.Fatalf("passed: %q", got)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	if p := ParseSince("2026-12-06T10:00:00Z", now); p == nil || p.Hour() != 10 {
		t.Fatal("RFC 3339")
	}
	if p := ParseSince("1765015200000", now); p == nil {
		t.Fatal("milliseconds")
	}
	if ParseSince("2027-01-01T00:00:00Z", now) != nil || ParseSince("soon", now) != nil || ParseSince("", now) != nil {
		t.Fatal("a future or unreadable time is no last visit")
	}
}

func TestTally(t *testing.T) {
	cs := []notes.ConditionOut{{State: "holds"}, {State: "holds"}, {State: "broken"}, {State: "unknown"}}
	if got := Tally(cs); got != "2 of 4 within limit, 1 broken, 1 could not be checked" {
		t.Fatal(got)
	}
	if Worst(cs) != "broken" || Worst(nil) != "holds" {
		t.Fatal("worst")
	}
}

// The wallet's value and shares cover every priced coin, left out or not;
// the left out come largest first; one worth the least value or more can
// be researched anyway, and is a researched row once it has a note.
func TestTotalsCoverLeftOut(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now }}
	v := func(x float64) *float64 { return &x }
	hs := []notes.Holding{
		{Rank: 1, Mint: notes.WSOL, Symbol: "SOL", Name: "Solana", ValueUSD: v(4000), Judged: true},
		{Rank: 2, Mint: mints[0], Symbol: "TA", ValueUSD: v(245), Judged: true},
		{Rank: 3, Mint: mints[1], Symbol: "SMALL", ValueUSD: v(3), Rule: "value", WhyNot: "Worth under $10"},
		{Rank: 4, Mint: mints[2], Symbol: "BET", ValueUSD: v(80), Rule: "market", WhyNot: "No live market: 2 trades in 24 hours, under 10"},
		{Rank: 5, Mint: mints[3], Symbol: "GONE", Rule: "delisted", WhyNot: "No longer listed"},
		{Rank: 6, Mint: mints[4], Symbol: "BF", ValueUSD: v(43), Rule: "market", WhyNot: "No live market: 0 trades in 24 hours, under 10"},
	}
	build := func() Page {
		p, err := s.fill(ctx, Page{Judged: []Row{}, Listed: []Row{}, LeftOut: []Left{}, Rules: s.Notes.HoldingRules(), Cap: FullCap}, walletA, append([]notes.Holding(nil), hs...), &now, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := build()
	if p.TotalUSD == nil || *p.TotalUSD != 4371 || p.TotalOf != 5 {
		t.Fatalf("total %v of %d", p.TotalUSD, p.TotalOf)
	}
	if len(p.Judged) != 2 || p.Judged[0].Symbol != "SOL" || p.Judged[0].Share == nil || *p.Judged[0].Share != 4000.0/4371 {
		b, _ := json.Marshal(p.Judged)
		t.Fatalf("judged %s", b)
	}
	var order []string
	for _, l := range p.LeftOut {
		order = append(order, l.Symbol)
	}
	if strings.Join(order, " ") != "BET BF SMALL GONE" || !p.LeftOut[0].Anyway || !p.LeftOut[1].Anyway || p.LeftOut[2].Anyway || p.LeftOut[3].Anyway ||
		p.LeftOut[0].Share == nil || *p.LeftOut[0].Share != 80.0/4371 || p.LeftOut[3].Share != nil {
		b, _ := json.Marshal(p.LeftOut)
		t.Fatalf("left out %s", b)
	}
	// researched anyway: BET has a note being written
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, 'BET', 'writing', now())`, mints[2]); err != nil {
		t.Fatal(err)
	}
	p = build()
	if len(p.Judged) != 3 || len(p.LeftOut) != 3 || p.Counts.Researched != 3 || p.Counts.NoMarket != 1 || *p.TotalUSD != 4371 {
		b, _ := json.Marshal(p)
		t.Fatalf("after anyway %s", b)
	}
	if !strings.HasPrefix(p.Skipped, "Mandate researches 3 of the 6 coins in this wallet.") {
		t.Fatalf("skipped %q", p.Skipped)
	}
}

// The count of researched coins is always the number of researched rows,
// in every state a row can be in, and for a read stored before each coin
// carried its rule (SOL "listed, with no call").
func TestResearchedCoinsAreRows(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now }}
	v := func(x float64) *float64 { return &x }
	build := func(hs []notes.Holding) Page {
		t.Helper()
		p, err := s.fill(ctx, Page{Judged: []Row{}, Listed: []Row{}, LeftOut: []Left{}, Rules: s.Notes.HoldingRules(), Cap: FullCap}, walletA, append([]notes.Holding(nil), hs...), &now, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if p.Counts.Researched != len(p.Judged) || p.Counts.Stable != len(p.Listed) || p.Counts.LeftOut() != len(p.LeftOut) {
			b, _ := json.Marshal(p)
			t.Fatalf("counts and rows differ: %s", b)
		}
		return p
	}
	// each state of a researched row: none, writing, ready
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, 'TB', 'writing', now())`, mints[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, fact_ids, case_for, case_against, call, verdict, sha256, written_at)
		values ($1, 'TC', 'Token', 'ready', '{}', 'For.', 'Against.', '{"benchmark":"SOL","said":"ahead","confidence":58,"horizon_days":7,"band_points":5}', 'v', 'sha-tc', $2)`,
		mints[2], now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// a try that ended with no note leaves the row with no note yet
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, error, created_at) values ($1, 'TD', 'failed', 'gemini 403', now())`, mints[3]); err != nil {
		t.Fatal(err)
	}
	p := build([]notes.Holding{
		{Rank: 1, Mint: mints[0], Symbol: "TA", ValueUSD: v(40), Judged: true},
		{Rank: 2, Mint: mints[1], Symbol: "TB", ValueUSD: v(30), Judged: true},
		{Rank: 3, Mint: mints[2], Symbol: "TC", ValueUSD: v(20), Judged: true},
		{Rank: 4, Mint: mints[3], Symbol: "TD", ValueUSD: v(15), Judged: true},
		{Rank: 5, Mint: usdc, Symbol: "USDC", ValueUSD: v(10), Rule: "stablecoin", WhyNot: "A stablecoin"},
	})
	states := map[string]string{}
	for _, r := range p.Judged {
		states[r.Symbol] = r.State
	}
	if len(p.Judged) != 4 || states["TA"] != RowNone || states["TB"] != RowWriting || states["TC"] != RowReady || states["TD"] != RowNone {
		t.Fatalf("states %v", states)
	}

	// The older stored read: SOL and a stablecoin not researched, no rule.
	old := []notes.Holding{
		{Rank: 1, Mint: notes.WSOL, Symbol: "SOL", ValueUSD: v(2.55), WhyNot: "SOL is listed, with no call"},
		{Rank: 2, Mint: usdc, Symbol: "USDC", ValueUSD: v(1), WhyNot: "USDC is listed, with no call"},
	}
	if !notes.Outdated(old) || !notes.Outdated(old[:1]) {
		t.Fatal("an older read is not read again")
	}
	p = build(old)
	if len(p.Judged) != 1 || p.Judged[0].Symbol != "SOL" || p.Judged[0].State != RowNone || len(p.Listed) != 1 || p.Listed[0].Symbol != "USDC" ||
		!strings.HasPrefix(p.Skipped, "Mandate researches 1 of the 2 coins in this wallet.") {
		b, _ := json.Marshal(p)
		t.Fatalf("older read %s", b)
	}
	// every coin left out: the wallet is not empty
	p = build([]notes.Holding{{Rank: 1, Mint: notes.WSOL, Symbol: "SOL", ValueUSD: v(2.72), Rule: "value", WhyNot: "Worth under $10"}})
	if p.State != StateLeftOut || p.Sentence != "This wallet has 1 coin, and Mandate does not research it." || len(p.LeftOut) != 1 {
		t.Fatalf("all left out: %s %q", p.State, p.Sentence)
	}
	if p = build(nil); p.State != StateEmpty {
		t.Fatalf("no coins: %s", p.State)
	}
	// a read of today's kind is not read again for this
	if notes.Outdated([]notes.Holding{{Mint: notes.WSOL, Judged: true}, {Mint: usdc, Rule: "stablecoin"}, {Mint: mints[0], Rule: "value"}}) {
		t.Fatal("a current read is read again")
	}
}

// A wallet's stored read under an hour old is used as it is; an older one
// is read from Solana again when the wallet is opened.
func TestWalletReadAgainAfterAnHour(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	v := 10.0
	save := func(w string, at time.Time) {
		if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(w), notes.ShortAddress(w), at,
			[]notes.Holding{{Rank: 1, Mint: usdc, Symbol: "USDC", ValueUSD: &v, Amount: &v, Judged: true}}, 0); err != nil {
			t.Fatal(err)
		}
	}
	asked := false
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Now: func() time.Time { return now },
		Connected: func() bool { asked = true; return false }}
	save(walletA, now.Add(-30*time.Minute))
	if _, at, _, _, err := s.read(ctx, walletA); err != nil || at == nil || asked {
		t.Fatalf("a read 30 minutes old: asked Solana %v, %v", asked, err)
	}
	save(walletB, now.Add(-2*time.Hour))
	if _, _, _, _, err := s.read(ctx, walletB); err != nil || !asked {
		t.Fatalf("a read 2 hours old was not read again: %v", err)
	}
}

// usedMarket is CoinGecko with today's wallet allowance used.
type usedMarket struct{ fakeMarket }

func (m *usedMarket) TokensMulti(context.Context, []string) (map[string]cg.TokenMeta, error) {
	return nil, cg.ErrAllowanceUsed
}

// A read over an hour old that cannot be read again (today's allowance
// used, as for Orca from 13:55) is given with a line saying so, not as if
// it were fresh.
func TestOldReadSaysWhy(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Now().UTC()
	v := 10.0
	at := now.Add(-2 * time.Hour)
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(walletA), notes.ShortAddress(walletA), at,
		[]notes.Holding{{Rank: 1, Mint: usdc, Symbol: "USDC", ValueUSD: &v, Amount: &v, Judged: true}}, 0); err != nil {
		t.Fatal(err)
	}
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}, Chain: &fakeChain{}, Market: &usedMarket{}, Stables: []string{usdc}, Now: func() time.Time { return now }},
		Now: func() time.Time { return now }, Connected: func() bool { return true }}
	_, got, _, held, err := s.read(ctx, walletA)
	if err != nil || held != heldLimit || got == nil || !got.Equal(at) {
		t.Fatalf("held %q at %v: %v", held, got, err)
	}
	p, err := s.BuildAll(ctx, []string{walletA, walletB}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.ReadNote != "" {
		t.Fatalf("walletB has no read: the page is the limit page, not an old read: %q", p.ReadNote)
	}
	p, err = s.Build(ctx, walletA, false, nil)
	if err != nil || !strings.Contains(p.ReadNote, "Mandate has read all the wallets it can today, so these are the coins as read at ") ||
		!strings.Contains(p.ReadNote, at.Format("15:04")+" UTC. It reads them again after 00:00 UTC.") {
		t.Fatalf("read note %q: %v", p.ReadNote, err)
	}
	if p.ResetsAt == nil || !p.ResetsAt.Equal(now.Truncate(24*time.Hour).Add(24*time.Hour)) {
		t.Fatalf("resets_at %v", p.ResetsAt)
	}
	if readNote("", &at) != "" {
		t.Fatal("a fresh read has a note")
	}
}
