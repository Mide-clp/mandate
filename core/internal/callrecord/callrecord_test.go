package callrecord

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// Synthetic notes and made-up prices only.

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

const (
	mintA = "Tok1111111111111111111111111111111111111111"
	mintB = "Tok2222222222222222222222222222222222222222"
	mintC = "Tok3333333333333333333333333333333333333333"
	mintD = "Tok4444444444444444444444444444444444444444"
)

func f(v float64) *float64 { return &v }

func addNote(t *testing.T, pool *pgxpool.Pool, mint, sym, coinID, said, bench string, tok, bp float64, written time.Time) int64 {
	t.Helper()
	call := notes.CanonicalCall{Benchmark: bench, Said: said, Confidence: 60, HorizonDays: 7, BandPoints: 5, TokenPriceUSD: f(tok), BenchPriceUSD: f(bp)}
	raw, _ := json.Marshal(call)
	sum := sha256.Sum256([]byte(mint + written.String()))
	var id int64
	err := pool.QueryRow(context.Background(), `insert into mandate.analyst_note (mint, symbol, name, coin_id, status, call, sha256, written_at)
		values ($1, $2, $2, $3, 'ready', $4, $5, $6) returning id`, mint, sym, coinID, raw, hex.EncodeToString(sum[:]), written).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// fakeCG answers market_chart/range with hourly prices from price(path, t),
// and stores each answer as the real client does.
type fakeCG struct {
	pool  *pgxpool.Pool
	calls []string
	price func(path string, at time.Time) float64
}

func (c *fakeCG) Get(ctx context.Context, endpoint, path string, q url.Values) (cg.Answer, error) {
	c.calls = append(c.calls, path)
	var body []byte
	if strings.Contains(path, "/onchain/") {
		// hourly candles [open time, o, h, l, c, v], newest first, closing an hour after they open
		before, _ := strconv.ParseInt(q.Get("before_timestamp"), 10, 64)
		n, _ := strconv.Atoi(q.Get("limit"))
		var rows [][]float64
		for i := 1; i <= n; i++ {
			open := time.Unix(before, 0).UTC().Add(-time.Duration(i) * time.Hour)
			if p := c.price(path, open.Add(time.Hour)); p > 0 {
				rows = append(rows, []float64{float64(open.Unix()), p, p, p, p, 1000})
			}
		}
		body, _ = json.Marshal(map[string]any{"data": map[string]any{"attributes": map[string]any{"ohlcv_list": rows}}})
	} else {
		from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
		to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
		var ps [][2]float64
		for s := from; s <= to; s += 3600 {
			at := time.Unix(s, 0).UTC().Add(90 * time.Second) // CoinGecko's hourly points are a little after the hour
			if p := c.price(path, at); p > 0 {
				ps = append(ps, [2]float64{float64(at.UnixMilli()), p})
			}
		}
		body, _ = json.Marshal(map[string]any{"prices": ps})
	}
	sum := sha256.Sum256(body)
	a := cg.Answer{Endpoint: endpoint, URL: clients.SafeURL(clients.CoinGeckoProRoot + path + "?" + q.Encode()), Status: 200, Body: body,
		Hash: hex.EncodeToString(sum[:]), FetchedAt: time.Now().UTC()}
	_, err := c.pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded)
		values ($1, 'coingecko', $2, $3, 200, $4, $5, '', $6, false) on conflict (hash) do nothing`, a.Hash, a.URL, endpoint, a.FetchedAt, len(body), body)
	return a, err
}

var day5 = time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)

func prices(path string, at time.Time) float64 {
	after := at.After(day5.Add(Horizon - 2*time.Hour))
	switch {
	case strings.Contains(path, "/coins/aaa/"): // +10%
		if after {
			return 1.10
		}
		return 1
	case strings.Contains(path, "/tokens/"+mintB+"/"): // on-chain, +1%
		if after {
			return 2.02
		}
		return 2
	case strings.Contains(path, "/coins/solana/"), strings.Contains(path, "/tokens/"+notes.WSOL+"/"): // +2%
		if after {
			return 102
		}
		return 100
	case strings.Contains(path, "/coins/bitcoin/"): // -3%
		if after {
			return 97000
		}
		return 100000
	}
	return 0 // CoinGecko has no price for anything else
}

func TestSpanAndNearest(t *testing.T) {
	from, to := Span(time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC))
	if !from.Equal(time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)) || !to.Equal(time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("span %s to %s", from, to)
	}
	body, _ := json.Marshal(map[string]any{"prices": [][2]float64{
		{float64(time.Date(2026, 12, 12, 8, 1, 0, 0, time.UTC).UnixMilli()), 1},
		{float64(time.Date(2026, 12, 12, 9, 1, 0, 0, time.UTC).UnixMilli()), 2},
		{float64(time.Date(2026, 12, 12, 10, 1, 0, 0, time.UTC).UnixMilli()), 3}}})
	p, ok := Nearest(cg.Answer{Body: body, Hash: "h"}, SourceMarket, time.Date(2026, 12, 12, 9, 12, 0, 0, time.UTC))
	if !ok || p.USD != 2 || p.JSONPath != "prices[1][1]" {
		t.Fatalf("nearest: %+v %v", p, ok)
	}
	if _, ok := Nearest(cg.Answer{Body: body}, SourceMarket, time.Date(2026, 12, 12, 11, 50, 0, 0, time.UTC)); ok {
		t.Fatal("a price more than 45 minutes away was used")
	}
	// an on-chain candle opening at 09:00 closes at 10:00
	oc, _ := json.Marshal(map[string]any{"data": map[string]any{"attributes": map[string]any{"ohlcv_list": [][]float64{
		{float64(time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC).Unix()), 1, 1, 1, 4, 9}}}}})
	p, ok = Nearest(cg.Answer{Body: oc}, SourceOnchain, time.Date(2026, 12, 12, 9, 50, 0, 0, time.UTC))
	if !ok || p.USD != 4 || p.JSONPath != "data.attributes.ohlcv_list[0][4]" || p.At.Hour() != 10 {
		t.Fatalf("on-chain: %+v %v", p, ok)
	}
}

func TestGradePass(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	a := addNote(t, pool, mintA, "AAA", "aaa", notes.Ahead, "SOL", 0.99, 100, day5)                                // +10% against +2%: ahead, right
	b := addNote(t, pool, mintB, "BBB", "", notes.Behind, "SOL", 2, 100, day5.Add(18*time.Minute))                 // +1% against +2%: within, wrong
	s := addNote(t, pool, notes.WSOL, "SOL", "solana", notes.Within, "BTC", 100, 100000, day5.Add(30*time.Minute)) // +2% against -3%: 5 points, within, right
	c := addNote(t, pool, mintC, "CCC", "ccc", notes.Ahead, "SOL", 1, 100, day5.Add(40*time.Minute))               // no price: waits
	addNote(t, pool, mintD, "DDD", "ddd", notes.Ahead, "SOL", 1, 100, day5.Add(48*time.Hour))                      // 7 Dec: not due yet

	fake := &fakeCG{pool: pool, price: prices}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	g := &Grader{Pool: pool, CG: fake, Now: func() time.Time { return now }}
	res, err := g.Pass(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Graded != 3 || res.Right != 2 || res.Waiting != 1 {
		t.Fatalf("pass: %s", res)
	}
	// AAA, CCC, SOL's history (shared by the SOL benchmark and SOL's own note) and BTC's by coin id;
	// BBB has no coin id, so BBB and SOL on-chain
	if res.Calls != 6 {
		t.Fatalf("calls %d: %v", res.Calls, fake.calls)
	}
	type row struct {
		came   string
		right  bool
		gap    float64
		hash   string
		path   string
		source string
		stated float64
		then   float64
	}
	get := func(id int64) row {
		var r row
		if err := pool.QueryRow(ctx, `select came, is_right, gap_points::float8, token_response_hash, token_json_path, source, token_start_usd::float8,
			token_then_usd::float8 from mandate.analyst_grade where note_id = $1`, id).
			Scan(&r.came, &r.right, &r.gap, &r.hash, &r.path, &r.source, &r.stated, &r.then); err != nil {
			t.Fatalf("note %d: %v", id, err)
		}
		return r
	}
	// graded on the history at both ends (1.00 then), never on the 0.99 the note stated
	if r := get(a); r.came != notes.Ahead || !r.right || r.gap != 8 || r.hash == "" || r.path == "" || r.source != SourceMarket || r.stated != 0.99 || r.then != 1 {
		t.Fatalf("AAA: %+v", r)
	}
	if r := get(b); r.came != notes.Within || r.right || r.gap != -1 || r.source != SourceOnchain || !strings.HasPrefix(r.path, "data.attributes") {
		t.Fatalf("BBB: %+v", r)
	}
	if r := get(s); r.came != notes.Within || !r.right || r.gap != 5 {
		t.Fatalf("SOL: %+v", r)
	}
	var why string
	if err := pool.QueryRow(ctx, `select why from mandate.analyst_grade_try where note_id = $1`, c).Scan(&why); err != nil || !strings.Contains(why, "no price") {
		t.Fatalf("CCC try: %q %v", why, err)
	}

	// A second pass changes nothing and makes no call; CCC waits RetryEvery.
	fake.calls = nil
	res, err = g.Pass(ctx)
	if err != nil || res.Graded != 0 || res.Calls != 0 || len(fake.calls) != 0 {
		t.Fatalf("second pass: %s %v %v", res, err, fake.calls)
	}
	// A stored result never changes.
	if _, err := pool.Exec(ctx, `update mandate.analyst_grade set is_right = not is_right where note_id = $1`, a); err == nil {
		t.Fatal("a stored result was changed")
	}
	// Later, CCC is tried again (one call, its token's window is not stored).
	now = now.Add(RetryEvery + time.Minute)
	res, err = g.Pass(ctx)
	if err != nil || res.Graded != 0 || res.Waiting != 1 || res.Calls != 1 {
		t.Fatalf("retry: %s %v", res, err)
	}

	// No key: nothing is tried.
	g.Live = func() bool { return false }
	if res, _ := g.Pass(ctx); res.Off == "" {
		t.Fatal("graded without a key")
	}

	// The Record.
	rec := &Record{Pool: pool, Now: func() time.Time { return now }}
	out, err := rec.Build(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	cn := out.Counts
	if cn.Notes != 5 || cn.Graded != 3 || cn.Right != 2 || cn.Wrong != 1 {
		t.Fatalf("counts %+v", cn)
	}
	if out.RecordingSince == nil || !out.RecordingSince.Equal(day5) {
		t.Fatalf("since %v", out.RecordingSince)
	}
	if out.RateState != "counts" || out.Rate.Value != nil || out.Rate.N != 3 {
		t.Fatalf("rate %+v", out.Rate)
	}
	if out.Sentence != "3 of Mandate's calls are a week old, and 2 of them were right." {
		t.Fatalf("sentence %q", out.Sentence)
	}
	if !strings.Contains(out.Sub, "The next calls are checked on 14 Dec.") {
		t.Fatalf("sub %q", out.Sub)
	}
	if !strings.Contains(out.ThirtyDays, "4 January 2027") {
		t.Fatalf("30 days %q", out.ThirtyDays)
	}
	if out.Filters["all"] != 5 || out.Filters["right"] != 2 || out.Filters["wrong"] != 1 || out.Filters["broken"] != 0 {
		t.Fatalf("filters %v", out.Filters)
	}
	if out.Notes[0].Coin.Symbol != "DDD" || out.Notes[0].CheckOn != "2026-12-14" || out.Notes[0].Result != nil {
		t.Fatalf("newest first: %+v", out.Notes[0])
	}
	for _, x := range out.Notes {
		if x.Coin.Symbol == "AAA" && (x.Result == nil || x.Result.Words != "8.0 points ahead of SOL" || x.Result.Token.StartUSD != 0.99 || !strings.Contains(x.Result.SourceWords, "hourly market prices")) {
			t.Fatalf("AAA row %+v %+v", x, x.Result)
		}
		if x.Coin.Symbol == "CCC" && x.Waiting == "" {
			t.Fatal("CCC does not say it is waiting")
		}
	}
	wrong, _ := rec.Build(ctx, "wrong")
	if len(wrong.Notes) != 1 || wrong.Notes[0].Coin.Symbol != "BBB" {
		t.Fatalf("wrong filter: %+v", wrong.Notes)
	}

	// The route and a stored answer behind a price.
	srv := httptest.NewServer(rec.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/record/responses/" + get(a).hash)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("answer: %v %v", resp, err)
	}
	resp.Body.Close()
	// no wallet: the proof's counts only, never a note or a coin
	resp, _ = http.Get(srv.URL + "/api/record?f=right")
	var got map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&got)
	resp.Body.Close()
	if _, ok := got["notes"]; ok || got["line"] == nil {
		t.Fatalf("route: %v", got)
	}
}

func TestRecordEmptyAndRate(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	first := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	rec := &Record{Pool: pool, Now: func() time.Time { return first.Add(-time.Hour) }}
	out, err := rec.Build(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	if out.RecordingSince != nil || out.Sentence != "Mandate has not written a note yet." || out.Sub != "Each call is checked when it is 7 days old." || out.RateState != "none" {
		t.Fatalf("empty: %+v", out)
	}
	// 30 graded, 18 right: a rate with its range.
	for i := 0; i < 30; i++ {
		id := addNote(t, pool, fmt.Sprintf("Mint%039d", i), "T", "", notes.Ahead, "SOL", 1, 100, first.Add(time.Duration(i)*time.Minute))
		var hash string
		body := []byte(fmt.Sprintf(`{"prices":[[0,%d]]}`, i))
		sum := sha256.Sum256(body)
		hash = hex.EncodeToString(sum[:])
		if _, err := pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body, recorded)
			values ($1, 'coingecko', 'u', 'e', 200, now(), 1, '', $2, false)`, hash, body); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into mandate.analyst_grade (note_id, target_at, benchmark, said, came, is_right, gap_points, token_start_usd, bench_start_usd,
			token_usd, token_at, token_response_hash, token_json_path, bench_usd, bench_at, bench_response_hash, bench_json_path)
			values ($1, now(), 'SOL', 'ahead', 'ahead', $2, 6, 1, 100, 1.1, now(), $3, 'prices[0][1]', 104, now(), $3, 'prices[0][1]')`, id, i < 18, hash); err != nil {
			t.Fatal(err)
		}
	}
	// Scoped to a wallet: only its researched coins (two of the 30); a coin
	// it holds and is left out of research is not counted.
	wa := "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	v := 50.0
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(wa), notes.ShortAddress(wa), first, []notes.Holding{
		{Rank: 1, Mint: fmt.Sprintf("Mint%039d", 0), ValueUSD: &v, Judged: true},
		{Rank: 2, Mint: fmt.Sprintf("Mint%039d", 1), ValueUSD: &v, Judged: true},
		{Rank: 3, Mint: fmt.Sprintf("Mint%039d", 2), ValueUSD: &v, Rule: "value"},
	}, 0); err != nil {
		t.Fatal(err)
	}
	rec.Now = func() time.Time { return first.AddDate(0, 0, 8) }
	if w, err := rec.ForWallet(ctx, "all", wa); err != nil || w.Counts.Notes != 2 || len(w.Notes) != 2 || w.Counts.Graded != 2 || w.Wallet != notes.ShortAddress(wa) {
		t.Fatalf("scoped: %+v %v", w.Counts, err)
	}
	// the signed-in wallet's own Record also counts the coins it brought: a
	// held coin left out of research and a coin on its list
	if w, err := rec.ForWallet(ctx, "all", wa, fmt.Sprintf("Mint%039d", 2), fmt.Sprintf("Mint%039d", 5), fmt.Sprintf("Mint%039d", 0)); err != nil || w.Counts.Notes != 4 {
		t.Fatalf("own coins: %+v %v", w.Counts, err)
	}
	if w, err := rec.ForWallet(ctx, "all", "WaLLetCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC", fmt.Sprintf("Mint%039d", 5)); err != nil || w.Counts.Notes != 1 || w.Sentence == "Mandate has not read this wallet." {
		t.Fatalf("own coins, wallet not read: %+v %q %v", w.Counts, w.Sentence, err)
	}
	// a note the old watch set wrote on a coin is still the person's own
	// once they bring that coin; Mandate's overall figure leaves it out
	ws := fmt.Sprintf("Mint%039d", 7)
	before, _ := rec.ProofOf(ctx, nil)
	if _, err := pool.Exec(ctx, `insert into mandate.watchset_coin (rank, coin_id, symbol, mint, market_cap_usd, frozen_at, response_hash) values (1, 'ws', 'WS', $1, 1, now(), 'h')`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.watchset_batch (day, started_at, finished_at, ranks)
		select 1, min(created_at) - interval '1 minute', max(created_at) + interval '1 minute', '1' from mandate.analyst_note where mint = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if w, err := rec.ForWallet(ctx, "all", "WaLLetDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD", ws); err != nil || w.Counts.Notes != 1 {
		t.Fatalf("a watch-set note on the person's own coin: %+v %v", w.Counts, err)
	}
	if after, _ := rec.ProofOf(ctx, nil); after.Graded != before.Graded-1 {
		t.Fatalf("the overall figure counts a watch-set note: %d then %d", before.Graded, after.Graded)
	}
	if _, err := pool.Exec(ctx, `delete from mandate.watchset_batch; delete from mandate.watchset_coin`); err != nil {
		t.Fatal(err)
	}
	if w, err := rec.ForWallet(ctx, "all", "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"); err != nil || w.Counts.Notes != 0 || w.Sentence != "Mandate has not read this wallet." {
		t.Fatalf("unread: %+v %v", w, err)
	}
	out, err = rec.Build(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Plot) != 30 || out.Plot[0].E7 != out.Notes[29].Result.GapPoints || !out.Plot[0].Right || out.Plot[29].Right {
		t.Fatalf("plot: %+v", out.Plot)
	}
	if out.RateState != "rate" || out.Rate.Value == nil || out.Sentence != "Mandate was right on 18 of its 30 calls that are a week old." || !strings.Contains(out.Sub, "That is 60%, and the true rate is likely between") {
		t.Fatalf("rate: %q %q %+v", out.Sentence, out.Sub, out.Rate)
	}
}

// Before the first note, once the first notes failed: "on their way" while
// today's turned-away notes on a person's coin wait for their one retry,
// then no promise at all (no note is written on a schedule).
func TestRecordFirstNotesFailed(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	first := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	now := first.Add(3 * time.Hour)
	rec := &Record{Pool: pool, Now: func() time.Time { return now }}
	if _, err := pool.Exec(ctx, `insert into mandate.user_list (wallet_hash, wallet_short, mint) values ('h', 'W…1', 'Tok1111111111111111111111111111111111111111')`); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, error, created_at, claimed_at)
		values ('Tok1111111111111111111111111111111111111111', 'X', 'failed', 'google 403: billing account has an outstanding balance', $1, $1) returning id`,
		first.Add(time.Minute)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	out, err := rec.Build(ctx, "")
	if err != nil || out.FirstLine != "The first notes are on their way." || !strings.HasPrefix(out.Sub, "The first notes are on their way. ") {
		t.Fatalf("waiting for its retry: %q %q %v", out.FirstLine, out.Sub, err)
	}
	if strings.Contains(out.Sub, "provider") || strings.Contains(out.Sub, "again") {
		t.Fatalf("no internals: %q", out.Sub)
	}
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set retried_at = $2 where id = $1`, id, now); err != nil {
		t.Fatal(err)
	}
	out, _ = rec.Build(ctx, "")
	if out.FirstLine != "" || out.Sub != "Each call is checked when it is 7 days old." {
		t.Fatalf("no promise: %q %q", out.FirstLine, out.Sub)
	}
}

// Before any call is a week old, the Record says when the first is.
func TestFirstResultsOn(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	addNote(t, pool, fmt.Sprintf("Mint%039d", 1), "T", "", notes.Ahead, "SOL", 1, 100, at.Add(time.Hour))
	addNote(t, pool, fmt.Sprintf("Mint%039d", 2), "U", "", notes.Ahead, "SOL", 1, 100, at)
	rec := &Record{Pool: pool, Now: func() time.Time { return at.Add(48 * time.Hour) }}
	out, err := rec.Build(ctx, "all")
	if err != nil || out.FirstResultsOn != "2026-12-12" {
		t.Fatalf("%q %v", out.FirstResultsOn, err)
	}
}
