package portfolio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

// The book's server routes against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN): undo
// tickets for the three removals, tickers on log rows, the shaped price
// series, the batched watchlist history and the meta edit history. Every row
// is synthetic and named with a random suffix so runs never collide.

const testToken = "test-token-placeholder"

func pgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Config().ConnConfig.Database == "research" {
		pool.Close()
		t.Fatal("refusing to run against the live research database")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type fixture struct {
	pool   *pgxpool.Pool
	srv    *httptest.Server
	pid    string
	sid    string
	ticker string
	list   string
}

func newFixture(t *testing.T) *fixture {
	pool := pgPool(t)
	ctx := context.Background()
	f := &fixture{pool: pool, ticker: fmt.Sprintf("TST%04d", rand.Intn(10000))}
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('stock', $1, $1, $1, 'candidate') returning id::text`,
		f.ticker+fmt.Sprint(time.Now().UnixNano())).Scan(&f.sid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update subjects set symbol = $2 where id = $1`, f.sid, f.ticker); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into portfolios (name) values ('Synthetic book') returning id::text`).Scan(&f.pid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', 'Synthetic list') returning id::text`).Scan(&f.list); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, pool, authz.Bearer(testToken))
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fixture) call(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, f.srv.URL+path, rd)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func f64(v float64) *float64 { return &v }

func (f *fixture) log3(t *testing.T) []LogRow {
	ctx := context.Background()
	for i, d := range []float64{10, 5, -3} {
		if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(d), Price: float64(i + 1), Source: "manual"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	rows, err := LogRows(ctx, f.pool, f.pid, f.sid)
	if err != nil || len(rows) != 3 {
		t.Fatalf("log rows: %v %d", err, len(rows))
	}
	return rows // newest first
}

func TestLogRowsCarryTicker(t *testing.T) {
	f := newFixture(t)
	f.log3(t)
	var rows []LogRow
	if code := f.call(t, "GET", "/api/portfolio/log?portfolioId="+f.pid, nil, &rows); code != 200 {
		t.Fatalf("status %d", code)
	}
	for _, r := range rows {
		if r.Ticker != f.ticker {
			t.Fatalf("row %d ticker %q, want %q", r.ID, r.Ticker, f.ticker)
		}
	}
}

func TestLogUndoRestoresLineAndTotals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	before := f.log3(t)
	var posBefore Position
	_ = f.pool.QueryRow(ctx, `select qty::float8, invested::float8 from portfolio_positions where portfolio_id = $1 and subject_id = $2`, f.pid, f.sid).Scan(&posBefore.Qty, &posBefore.Invested)
	middle := before[1]
	var del map[string]any
	if code := f.call(t, "DELETE", fmt.Sprintf("/api/portfolio/log/%d", middle.ID), nil, &del); code != 200 {
		t.Fatalf("delete status %d %v", code, del)
	}
	token, _ := del["undo_token"].(string)
	if token == "" || del["undo_ms"] == nil {
		t.Fatalf("no undo ticket in %v", del)
	}
	after, _ := LogRows(ctx, f.pool, f.pid, f.sid)
	if len(after) != 2 || after[0].QtyTotal != before[0].QtyTotal-middle.QtyDelta {
		t.Fatalf("delete did not shift the later line: %+v", after)
	}
	var out map[string]any
	if code := f.call(t, "POST", "/api/portfolio/undo/"+token, nil, &out); code != 200 {
		t.Fatalf("undo status %d %v", code, out)
	}
	restored, _ := LogRows(ctx, f.pool, f.pid, f.sid)
	if len(restored) != 3 {
		t.Fatalf("want 3 lines back, got %d", len(restored))
	}
	for i := range before {
		if restored[i].ID != before[i].ID || restored[i].QtyTotal != before[i].QtyTotal || restored[i].QtyDelta != before[i].QtyDelta {
			t.Fatalf("line %d: got %+v want %+v", i, restored[i], before[i])
		}
	}
	var posAfter Position
	_ = f.pool.QueryRow(ctx, `select qty::float8, invested::float8 from portfolio_positions where portfolio_id = $1 and subject_id = $2`, f.pid, f.sid).Scan(&posAfter.Qty, &posAfter.Invested)
	if posAfter.Qty != posBefore.Qty || posAfter.Invested != posBefore.Invested {
		t.Fatalf("cache: got %+v want %+v", posAfter, posBefore)
	}
	if code := f.call(t, "POST", "/api/portfolio/undo/"+token, nil, nil); code != http.StatusConflict {
		t.Fatalf("second undo: status %d, want 409", code)
	}
}

func TestPositionRemoveUndo(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.log3(t)
	if err := SetNote(ctx, f.pool, f.pid, f.sid, "synthetic note"); err != nil {
		t.Fatal(err)
	}
	var del map[string]any
	if code := f.call(t, "DELETE", "/api/portfolio/holdings/"+f.sid+"?portfolioId="+f.pid, nil, &del); code != 200 {
		t.Fatalf("delete status %d %v", code, del)
	}
	if n, _ := LogRows(ctx, f.pool, f.pid, f.sid); len(n) != 0 {
		t.Fatalf("rows left after remove: %d", len(n))
	}
	var out map[string]any
	if code := f.call(t, "POST", "/api/portfolio/undo/"+del["undo_token"].(string), nil, &out); code != 200 {
		t.Fatalf("undo status %d %v", code, out)
	}
	rows, _ := LogRows(ctx, f.pool, f.pid, f.sid)
	notes, _ := Notes(ctx, f.pool, f.pid)
	if len(rows) != 3 || notes[f.sid] != "synthetic note" {
		t.Fatalf("restored %d rows, note %q", len(rows), notes[f.sid])
	}
	var status string
	_ = f.pool.QueryRow(ctx, `select status from portfolio_positions where portfolio_id = $1 and subject_id = $2`, f.pid, f.sid).Scan(&status)
	if status != "open" {
		t.Fatalf("cache status %q", status)
	}
}

func TestUndoAfterWindowIsRefused(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	rows := f.log3(t)
	var del map[string]any
	f.call(t, "DELETE", fmt.Sprintf("/api/portfolio/log/%d", rows[0].ID), nil, &del)
	token := del["undo_token"].(string)
	if _, err := f.pool.Exec(ctx, `update book_undo set undo_until = now() - interval '1 second' where token = $1`, token); err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if code := f.call(t, "POST", "/api/portfolio/undo/"+token, nil, &out); code != http.StatusConflict {
		t.Fatalf("status %d %v, want 409", code, out)
	}
	if code := f.call(t, "POST", "/api/portfolio/undo/nosuchtoken", nil, nil); code != http.StatusNotFound {
		t.Fatalf("unknown token status %d, want 404", code)
	}
}

func TestWatchItemRemoveUndo(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var item string
	if err := f.pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price, entry_price_at, note)
		values ($1, $2, 1.25, now(), 'synthetic') returning id::text`, f.list, f.sid).Scan(&item); err != nil {
		t.Fatal(err)
	}
	var del map[string]any
	if code := f.call(t, "DELETE", "/api/watchlist-items/"+item, nil, &del); code != 200 || del["undo_token"] == nil {
		t.Fatalf("delete status %d %v", code, del)
	}
	if its, _ := Items(ctx, f.pool, f.list); len(its) != 0 {
		t.Fatalf("item still listed")
	}
	if code := f.call(t, "POST", "/api/portfolio/undo/"+del["undo_token"].(string), nil, nil); code != 200 {
		t.Fatalf("undo status %d", code)
	}
	its, _ := Items(ctx, f.pool, f.list)
	if len(its) != 1 || its[0].ID != item || its[0].EntryPrice == nil || *its[0].EntryPrice != 1.25 || its[0].Note != "synthetic" {
		t.Fatalf("restored %+v", its)
	}
	// Mandate may not remove from a user list.
	if code := f.call(t, "DELETE", "/api/watchlist-items/"+item+"?actor=mandate", nil, nil); code != http.StatusForbidden {
		t.Fatalf("Mandate remove status %d, want 403", code)
	}
}

func TestPriceSeriesShapes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	day0 := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for d := 0; d < 3; d++ {
		for h := 0; h < 4; h++ {
			ts := day0.Add(time.Duration(d)*24*time.Hour + time.Duration(h*5)*time.Hour)
			if _, err := f.pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, $2, 'synthetic', $3)`,
				f.sid, float64(d*10+h+1), ts); err != nil {
				t.Fatal(err)
			}
		}
	}
	var all, daily, two, since []SeriesPoint
	f.call(t, "GET", "/api/portfolio/price-history/"+f.sid, nil, &all)
	f.call(t, "GET", "/api/portfolio/price-history/"+f.sid+"?rollup=day", nil, &daily)
	f.call(t, "GET", "/api/portfolio/price-history/"+f.sid+"?points=2", nil, &two)
	f.call(t, "GET", "/api/portfolio/price-history/"+f.sid+"?since=2026-09-02&rollup=day", nil, &since)
	if len(all) != 12 || len(daily) != 3 || len(two) != 2 || len(since) != 2 {
		t.Fatalf("lengths all %d daily %d two %d since %d", len(all), len(daily), len(two), len(since))
	}
	if daily[0].Price != 4 || daily[2].Price != 24 || two[0].Price != 1 || two[1].Price != 24 {
		t.Fatalf("values daily %+v two %+v", daily, two)
	}
	if code := f.call(t, "GET", "/api/portfolio/price-history/"+f.sid+"?points=1", nil, nil); code != 400 {
		t.Fatalf("points=1 status %d, want 400", code)
	}

	// The batched list history starts each line at its add date.
	var item string
	if err := f.pool.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, added_at) values ($1, $2, $3) returning id::text`,
		f.list, f.sid, day0.Add(36*time.Hour)).Scan(&item); err != nil {
		t.Fatal(err)
	}
	var hist map[string][]HistoryPoint
	if code := f.call(t, "GET", "/api/watchlists/"+f.list+"/history?points=64", nil, &hist); code != 200 {
		t.Fatalf("history status %d", code)
	}
	if got := hist[item]; len(got) != 5 || got[0].Price != 14 {
		t.Fatalf("since added: %+v", got)
	}
	f.call(t, "GET", "/api/watchlists/"+f.list+"/history?points=2", nil, &hist)
	if got := hist[item]; len(got) != 2 || got[1].Price != 24 {
		t.Fatalf("thinned: %+v", got)
	}
	if code := f.call(t, "GET", "/api/watchlists/00000000-0000-0000-0000-000000000000/history", nil, nil); code != 404 {
		t.Fatalf("unknown list status %d", code)
	}
}

func TestMetaEditsKeepHistory(t *testing.T) {
	f := newFixture(t)
	path := "/api/portfolio/assets/" + f.sid
	if code := f.call(t, "PUT", path+"/meta", map[string]any{"moon_target": 25}, nil); code != 200 {
		t.Fatalf("put status %d", code)
	}
	f.call(t, "PUT", path+"/meta", map[string]any{"moon_target": "30", "invalidation_price": "A weekly close under 12"}, nil)
	f.call(t, "PUT", path+"/meta", map[string]any{"moon_target": "30"}, nil) // unchanged: no history line
	var hist []map[string]any
	f.call(t, "GET", path+"/meta-history", nil, &hist)
	if len(hist) != 3 {
		t.Fatalf("history %+v", hist)
	}
	var meta map[string]any
	_ = f.pool.QueryRow(context.Background(), `select meta from subjects where id = $1`, f.sid).Scan(&meta)
	if meta["moon_target"] != "30" || meta["invalidation_price"] != "A weekly close under 12" {
		t.Fatalf("meta %+v", meta)
	}
	if m := parseMeta(mustJSON(meta)); ParseNum(m.MoonTarget) != 30 {
		t.Fatalf("holdings read the target as %q", m.MoonTarget)
	}
	if code := f.call(t, "PUT", path+"/meta", map[string]any{"moon_target": -1}, nil); code != 400 {
		t.Fatalf("negative target status %d", code)
	}
}

func mustJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
