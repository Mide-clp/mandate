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
	"github.com/mide-clp/mandate/internal/snapshot"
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

	// A visitor: the largest 5 of 8 (TF $60, TE $50, USDC $50, SOL $45, TD $40), worst first.
	p, err := s.Build(ctx, walletA, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.State != StateReady || p.Wallet != "WaLL…AAAA" || p.Count != 8 || p.Shown != 5 || p.Cap != 5 || !p.Capped || len(p.Judged) != 3 || len(p.Listed) != 2 {
		b, _ := json.Marshal(p)
		t.Fatalf("visitor page %s", b)
	}
	if p.Judged[0].Symbol != "TF" || p.Judged[0].Worst != "broken" || p.Judged[1].Symbol != "TE" || p.Judged[1].Worst != "close" ||
		p.Judged[2].Symbol != "TD" || p.Judged[2].State != RowNone || p.Judged[0].Tally != "1 of 2 within limit, 1 broken" {
		b, _ := json.Marshal(p.Judged)
		t.Fatalf("judged rows %s", b)
	}
	if p.Judged[0].BrokenID == nil || p.Judged[1].BrokenID != nil {
		t.Fatalf("the broken condition's id: %v %v", p.Judged[0].BrokenID, p.Judged[1].BrokenID)
	}
	if p.Sentence != "A warning sign went off on TF, one of this wallet's 3 judged holdings." ||
		p.Sub != "Share held by the 10 largest holders stays at or below 40%. TE is close to a limit. 1 more has no note yet. "+
			"Mandate does not start notes for visitors. If this is your wallet, sign in with it to get a note on each of its largest 12 holdings. SOL and stablecoins are listed, not judged." {
		t.Fatalf("headline %q / %q", p.Sentence, p.Sub)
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
	if p.Shown != 8 || p.Cap != 12 || p.Capped || len(p.Judged) != 6 || chain.calls != 1 || market.calls != 2 {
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
	// Since 5 Dec 12:00: TE became close on 6 Dec too, the broken one first.
	since = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	p, _ = s.Build(ctx, walletA, false, &since)
	if len(p.Since.Changes) != 2 || p.Since.Changes[0].State != "broken" || p.Since.Changes[1].Symbol != "TE" {
		b, _ := json.Marshal(p.Since)
		t.Fatalf("since 5 Dec %s", b)
	}

	// Only SOL and a stablecoin: nothing to judge.
	p, _ = s.Build(ctx, walletB, false, nil)
	if p.State != StateNothing || len(p.Listed) != 2 || p.Sentence != "This wallet holds only SOL and stablecoins, so Mandate has no call to make." {
		t.Fatalf("nothing %+v", p)
	}
	// No holdings at all.
	p, _ = s.Build(ctx, walletC, false, nil)
	if p.State != StateEmpty {
		t.Fatalf("empty %+v", p)
	}

	// A copy with no Solana connection: a wallet it never read gets the sample-only state.
	connected = false
	p, _ = s.Build(ctx, "WaLLetDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD", false, nil)
	if p.State != StateSampleOnly || p.Sentence != "Mandate is showing sample data only." {
		t.Fatalf("sample only %+v", p)
	}
	connected = true

	// Nothing is stored under the address: only its hash and short form.
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from mandate.analyst_holding where wallet_hash = $1 or wallet_short like '%AAAAAAAA%'`, walletA).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the address is stored: %d %v", n, err)
	}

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

	// The sample wallet opens by name, as a visitor sees it, with only its short form; none set: 404.
	if c, _ := get("/api/wallets/sample", ""); c != 404 || s.SampleWallet() != "" {
		t.Fatalf("no sample wallet %d", c)
	}
	s.Demo = func() []string { return []string{walletA, walletB} }
	if c, out := get("/api/wallets/sample", walletA); c != 200 || !out.Sample || out.Owner || out.Wallet != "WaLL…AAAA" || out.Shown != 8 {
		t.Fatalf("sample wallet %d %+v", c, out)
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
	if registered() || p.State != StateNoNotes || !strings.HasPrefix(p.Sub, "Mandate does not start notes for visitors. If this is your wallet, sign in with it") {
		t.Fatalf("visitor: added %v, %q", registered(), p.Sub)
	}
	get(walletB)
	if registered() {
		t.Fatal("another wallet's owner cannot add this wallet")
	}

	// The owner, before the analyst ever passed: no promise.
	p = get(walletA)
	if !registered() || !p.Owner || p.Sub != "Mandate is not starting new notes just now, so these holdings have no note yet. Each holding's value is below. SOL and stablecoins are listed, not judged." {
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
	if got := sub(); !strings.HasPrefix(got, "Mandate has started notes for as many signed-in wallets as it allows itself today (10). This wallet can get its notes after 00:00 UTC.") {
		t.Fatalf("full: %q", got)
	}
	pass(notes.PassDay, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, "Mandate has started as many notes as it allows itself today.") {
		t.Fatalf("day: %q", got)
	}
	pass(notes.PassRefused, now.Add(-5*time.Minute))
	if got := sub(); !strings.HasPrefix(got, "Mandate's AI provider is turning notes away just now") {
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

// A keyless copy showing a snapshot serves its sample wallet: labelled with
// the snapshot's line, read-only, never read again (no Solana or CoinGecko
// call), with the snapshot's notes.
func TestSnapshotSample(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	snap, err := snapshot.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := snapshot.Load(ctx, pool, snap); err != nil || !ok {
		t.Fatal(ok, err)
	}
	chain, market := &fakeChain{}, &fakeMarket{}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s := &Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}, Chain: chain, Market: market, Stables: []string{usdc}, Now: func() time.Time { return now }},
		Now: func() time.Time { return now }, Connected: func() bool { return false },
		Snapshot: func(ctx context.Context) (*snapshot.SampleWallet, string) {
			w, i, err := snapshot.Sample(ctx, pool)
			if err != nil || w == nil {
				return nil, ""
			}
			return w, i.Line()
		}}
	if !s.HasSample(ctx) || s.SampleWallet() != "" {
		t.Fatal("the snapshot's sample wallet is the sample wallet")
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	r, err := http.Get(srv.URL + "/api/wallets/sample")
	if err != nil || r.StatusCode != 200 {
		t.Fatal(err, r.StatusCode)
	}
	var p Page
	_ = json.NewDecoder(r.Body).Decode(&p)
	r.Body.Close()
	b, _ := json.Marshal(p)
	if !p.Sample || p.Owner || p.Wallet != "WaLL…AAAA" || !strings.HasPrefix(p.Snapshot, "A made-up snapshot for testing, taken 4 Dec 2026.") ||
		p.ReadAt == nil || p.ReadAt.Format(time.RFC3339) != "2026-11-26T09:12:00Z" || p.Count != 5 || p.Shown != 3 || len(p.Judged) != 2 || len(p.Listed) != 1 {
		t.Fatalf("snapshot sample %s", b)
	}
	var sync *Row
	for i := range p.Judged {
		if p.Judged[i].Symbol == "SYNC" {
			sync = &p.Judged[i]
		}
	}
	if sync == nil || sync.State != RowReady || sync.Note == nil || sync.Amount == nil || *sync.Amount != 493.8 || p.Listed[0].Symbol != "SOL" {
		t.Fatalf("rows %s", b)
	}
	if chain.calls != 0 || market.calls != 0 || strings.Contains(string(b), "WaLLetAAAA") {
		t.Fatalf("read again: %d Solana, %d CoinGecko calls", chain.calls, market.calls)
	}
	var stored int
	_ = pool.QueryRow(ctx, `select (select count(*) from mandate.analyst_holding) + (select count(*) from mandate.owner_wallet)`).Scan(&stored)
	if stored != 0 {
		t.Fatal("serving the snapshot's sample wallet stored something")
	}
	// No snapshot wallet and no demo wallet: none.
	s.Snapshot = func(context.Context) (*snapshot.SampleWallet, string) { return nil, "" }
	if r, _ := http.Get(srv.URL + "/api/wallets/sample"); r.StatusCode != 404 || s.HasSample(ctx) {
		t.Fatalf("no sample wallet %d", r.StatusCode)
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
	if got := Tally(cs); got != "2 of 4 within limit, 1 broken, 1 not checked today" {
		t.Fatal(got)
	}
	if Worst(cs) != "broken" || Worst(nil) != "holds" {
		t.Fatal("worst")
	}
}
