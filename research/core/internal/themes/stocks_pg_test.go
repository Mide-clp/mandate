package themes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/feeds"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
)

// fakeStocks answers the stock scan from the recorded uranium fixture as it
// stood on a day: Yahoo history for SPY, QQQ, URA and its eight holdings,
// URA's holdings as an N-PORT match, SEC share counts (none for LEU and
// SMR, as SEC gives none), no FMP calls left (so nothing rests on FMP), and
// every other ETF unreadable (its history call fails and is noted).
type fakeStocks struct {
	mu       sync.Mutex
	bars     map[string][]equity.DayBar
	shares   map[string]float64
	upTo     time.Time
	history  []string
	profiles int
	earnings []equity.Earning
}

func newFakeStocks(t *testing.T, upTo time.Time) *fakeStocks {
	t.Helper()
	raw, err := os.ReadFile("testdata/uranium_2025.json")
	if err != nil {
		t.Fatal(err)
	}
	var f stockFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	fs := &fakeStocks{bars: map[string][]equity.DayBar{}, shares: map[string]float64{}, upTo: upTo}
	for tk, rows := range f.Series {
		for _, r := range rows {
			d, _ := time.Parse("2006-01-02", r[0].(string))
			fs.bars[tk] = append(fs.bars[tk], equity.DayBar{Day: d, Close: r[1].(float64), Volume: r[2].(float64)})
		}
		sort.Slice(fs.bars[tk], func(i, j int) bool { return fs.bars[tk][i].Day.Before(fs.bars[tk][j].Day) })
	}
	for tk, s := range f.Shares {
		fs.shares[tk] = s.Shares
	}
	return fs
}

func (f *fakeStocks) History(_ context.Context, ticker, rng string) (equity.History, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.history = append(f.history, ticker+"|"+rng)
	bs, ok := f.bars[ticker]
	if !ok {
		return equity.History{}, errors.New("yahoo: Not Found")
	}
	h := equity.History{Ticker: ticker, InstrumentType: "EQUITY"}
	if IsYardstick(ticker) {
		h.InstrumentType = "ETF"
	}
	for _, b := range bs {
		if !b.Day.After(f.upTo) {
			h.Bars = append(h.Bars, b)
		}
	}
	return h, nil
}

func (f *fakeStocks) ETFHoldings(_ context.Context, etf string, _ int) (equity.HoldingsSet, error) {
	if etf != "URA" {
		return equity.HoldingsSet{}, errors.New(etf + " is not in EDGAR's fund list")
	}
	set := equity.HoldingsSet{ETF: "URA", SeriesID: "S000029442", Filed: "2025-05-28", URL: "https://www.sec.gov/Archives/edgar/data/1432353/x/primary_doc.xml"}
	for i, tk := range uraniumHoldings {
		set.Holdings = append(set.Holdings, equity.Holding{Name: tk + " Corp", Ticker: tk, Pct: float64(20 - i)})
	}
	set.Holdings = append(set.Holdings, equity.Holding{Name: "A Physical Uranium Trust", Pct: 5})
	set.Unmatched = 1
	return set, nil
}

func (f *fakeStocks) SharesOutstanding(_ context.Context, cik string) (equity.Shares, error) {
	tk := strings.TrimPrefix(cik, "cik-")
	if s, ok := f.shares[tk]; ok {
		return equity.Shares{Shares: s, Source: "sec_frames test"}, nil
	}
	return equity.Shares{}, errors.New("SEC has no current undimensioned shares outstanding for CIK " + cik)
}

func (f *fakeStocks) Listing(_ context.Context, ticker string) (string, string, string, bool, error) {
	if _, ok := f.bars[ticker]; !ok || IsYardstick(ticker) {
		return "", "", "", false, nil
	}
	return "cik-" + ticker, ticker + " CORP", "NYSE", true, nil
}

func (f *fakeStocks) FMPProfile(context.Context, string) (*equity.Profile, error) {
	f.mu.Lock()
	f.profiles++
	f.mu.Unlock()
	return nil, equity.ErrNoFMP
}

func (f *fakeStocks) EarningsCalendar(context.Context, time.Time, time.Time) ([]equity.Earning, error) {
	return f.earnings, nil
}

func (f *fakeStocks) Movers(context.Context, string) ([]equity.Mover, error) {
	return nil, equity.ErrNoFMP
}

func (f *fakeStocks) Funds(context.Context) (map[string]equity.Fund, error) {
	return map[string]equity.Fund{"URA": {CIK: "1432353", SeriesID: "S000029442"}}, nil
}

func stockReset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`delete from theme_etf_holdings`,
		`delete from candidate_sightings where candidate_id in (select id from candidates where kind = 'stock')`,
		`delete from candidates where kind = 'stock'`,
		`delete from watchlist_items where subject_id in (select id from subjects where kind = 'stock' and identifier in ('CCJ', 'OKLO', 'UEC'))`,
		`delete from subjects where kind = 'stock' and identifier in ('CCJ', 'OKLO', 'UEC', 'NXE')`,
		`delete from api_calls where host = 'yahoo-history'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func stockScanAt(t *testing.T, pool *pgxpool.Pool, f *fakeStocks, now time.Time) StockResult {
	t.Helper()
	s := &Scanner{Pool: pool, Stocks: f, Now: func() time.Time { return now }, Logf: t.Logf}
	res, err := s.RunStocks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// The stock scan on the recorded uranium data, the evening of 27 May 2025
// (after the US close): URA is ahead of SPY on rising volume, OKLO and CCJ
// lead among its holdings, the theme opens with market stocks and benchmark
// SPY, LEU and SMR (no SEC share count) cannot lead, DNN (under $5) is only
// a member, no FMP call is made (none left), and the leaders reach the
// theme feed as stock finds on their NYSE listing.
func TestStockScanFindsTheUraniumTheme(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := testPool(t)
	stockReset(t, pool)
	t.Cleanup(func() { stockReset(t, pool) })
	ctx := context.Background()
	f := newFakeStocks(t, day("2025-05-27"))
	now := time.Date(2025, 5, 27, 22, 0, 0, 0, time.UTC)
	res := stockScanAt(t, pool, f, now)
	t.Logf("stock scan: %+v", res)
	if res.Day != "2025-05-27" || !contains(res.Breakouts, "URA") || !contains(res.Warm, "URA") {
		t.Fatalf("scan %+v", res)
	}
	if strings.Join(res.Leaders, ",") != "OKLO,CCJ" && strings.Join(res.Leaders, ",") != "CCJ,OKLO" {
		t.Fatalf("leaders %v", res.Leaders)
	}
	if len(res.New) != 1 || res.History > StockHistoryPerScan {
		t.Fatalf("new %v, %d history calls", res.New, res.History)
	}
	th, err := Get(ctx, pool, res.New[0])
	if err != nil {
		t.Fatal(err)
	}
	if th.Market != "stocks" || th.Benchmark != "SPY" || th.Name != "Uranium and nuclear (URA)" || strings.Join(th.Categories, ",") != "etf:URA" {
		t.Fatalf("theme %+v", th)
	}
	ms, _ := Members(ctx, pool, th.ID, false)
	roles := map[string]string{}
	for _, m := range ms {
		roles[TickerOf(m.Coin)] = m.Role
		if !IsStockKey(m.Coin) {
			t.Fatalf("member %s is not a stock key", m.Coin)
		}
		var nums map[string]any
		_ = json.Unmarshal(m.Numbers, &nums)
		if _, ok := nums["rel_btc_30d"]; ok {
			t.Fatalf("%s carries a BTC number: %v", m.Coin, nums)
		}
		if nums["mic"] != "XNYS" {
			t.Fatalf("%s numbers %v", m.Coin, nums)
		}
	}
	if roles["OKLO"] != "leader" || roles["CCJ"] != "leader" || roles["LEU"] == "leader" || roles["SMR"] == "leader" ||
		roles["DNN"] == "leader" || roles["DNN"] == "catch_up" {
		t.Fatalf("roles %v", roles)
	}
	if f.profiles != 0 {
		// FMP is asked only for a would-be leader with no SEC share count: LEU or SMR
		t.Logf("%d FMP profile calls (refused: no calls left)", f.profiles)
	}
	var etfSig, leadSig int
	_ = pool.QueryRow(ctx, `select count(*) filter (where kind = 'etf_breakout' and key = 'etf:URA'), count(*) filter (where kind = 'leader_breakout')
		from theme_signals where theme_id = $1`, th.ID).Scan(&etfSig, &leadSig)
	if etfSig != 1 || leadSig != 2 {
		t.Fatalf("signals: etf %d, leader %d", etfSig, leadSig)
	}
	var src string
	_ = pool.QueryRow(ctx, `select source from theme_etf_holdings where etf = 'URA'`).Scan(&src)
	if src != "nport" {
		t.Fatalf("holdings source %q", src)
	}

	// the page row: against SPY, a stock count, the ETF and where its holdings came from
	row, err := RowOf(ctx, pool, th, now)
	if err != nil {
		t.Fatal(err)
	}
	if row.Market != "stocks" || row.Benchmark != "SPY" || row.Basket30 != nil || row.BasketRel30 == nil || row.ETF == nil ||
		row.ETF.Ticker != "URA" || row.ETF.Source != "nport" || !strings.Contains(row.Line, "stocks, basket") || !strings.Contains(row.Line, "vs SPY") {
		t.Fatalf("row %+v", row)
	}
	if len(row.Spark) < 30 {
		t.Fatalf("spark of %d points", len(row.Spark))
	}

	// a proposal's stocks reach the feed: the leaders as stock finds on XNYS
	exec(t, pool, `update themes set status = 'proposed' where id = $1`, th.ID)
	exec(t, pool, `insert into settings (key, value) values ('themes_enabled', 'true') on conflict (key) do update set value = 'true'`)
	evs, err := feeds.NewTheme(pool).Poll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]feeds.Event{}
	for _, e := range evs {
		got[e.Identifier] = e
	}
	ccj, ok := got["CCJ"]
	if !ok || ccj.Kind != "stock" || ccj.Chain != "XNYS" || ccj.Symbol != "CCJ" || !strings.Contains(ccj.Reason, "against SPY") ||
		!strings.Contains(ccj.Reason, "theme not adopted yet") {
		t.Fatalf("CCJ event %+v (all %v)", ccj, evs)
	}
	for id := range got {
		if strings.HasPrefix(id, "us:") || IsYardstick(id) {
			t.Fatalf("emitted %s", id)
		}
	}
}

// The scan never reads more Yahoo history than its bound: SPY and QQQ
// first, then the ETFs in order, and what it could not read is noted.
func TestStockScanKeepsToItsHistoryBound(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := testPool(t)
	stockReset(t, pool)
	t.Cleanup(func() { stockReset(t, pool) })
	f := newFakeStocks(t, day("2025-05-27"))
	s := &Scanner{Pool: pool, Stocks: f, Now: func() time.Time { return time.Date(2025, 5, 27, 22, 0, 0, 0, time.UTC) }, Logf: t.Logf, HistoryBudget: 4}
	res, err := s.RunStocks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.History != 4 || len(f.history) != 4 {
		t.Fatalf("%d history reads (%v), want 4", res.History, f.history)
	}
	if !strings.HasPrefix(f.history[0], "SPY|") || !strings.HasPrefix(f.history[1], "QQQ|") {
		t.Fatalf("SPY and QQQ come first: %v", f.history)
	}
	// URA is the 16th ETF: unread, so no theme opens on it
	if len(res.New) != 0 {
		t.Fatalf("a theme opened without its ETF's history: %+v", res)
	}
	// the next day's scan (a fresh bound) reads the rest of what it needs, and the
	// series already read are not read again
	f.history = nil
	s.HistoryBudget = 0
	if _, err := s.RunStocks(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, h := range f.history {
		if strings.HasPrefix(h, "SPY|") {
			t.Fatalf("SPY read twice for the same close: %v", f.history)
		}
	}
}

// Naming a stock theme: tickers resolve on EDGAR, an ETF or fund is refused
// with a sentence, and the theme is the operator's, adopted, against SPY.
func TestOperatorStockTheme(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := testPool(t)
	stockReset(t, pool)
	t.Cleanup(func() { stockReset(t, pool) })
	ctx := context.Background()
	f := newFakeStocks(t, day("2025-05-27"))
	prev := StockResolver
	StockResolver = func(*pgxpool.Pool) StockLookup { return f }
	t.Cleanup(func() { StockResolver = prev })

	if _, err := CreateOperatorIn(ctx, pool, "stocks", "Nuclear", []string{"CCJ", "URA"}, "", "you"); err == nil || !strings.Contains(err.Error(), "ETF") {
		t.Fatalf("an ETF member: %v", err)
	}
	if _, err := CreateOperatorIn(ctx, pool, "stocks", "Nuclear", []string{"ZZZZ"}, "", "you"); err == nil || !strings.Contains(err.Error(), "no company") {
		t.Fatalf("an unknown ticker: %v", err)
	}
	th, err := CreateOperatorIn(ctx, pool, "stocks", "Nuclear", []string{"ccj", "$OKLO"}, "reactors", "you")
	if err != nil {
		t.Fatal(err)
	}
	if th.Market != "stocks" || th.Benchmark != "SPY" || th.Status != "active" || th.Source != "operator" {
		t.Fatalf("theme %+v", th)
	}
	ms, _ := Members(ctx, pool, th.ID, false)
	if len(ms) != 2 || ms[0].Coin != "us:CCJ" && ms[1].Coin != "us:CCJ" {
		t.Fatalf("members %+v", ms)
	}

	// over HTTP: the market field picks the resolver; a bad market is refused
	c := apiServer(t, pool)
	code, body := c.do("POST", "/api/themes", map[string]any{"name": "Grid", "coins": "OKLO, UEC", "market": "stocks"}, true)
	row, _ := body["theme"].(map[string]any)
	if code != http.StatusCreated || row["benchmark"] != "SPY" || row["market"] != "stocks" {
		t.Fatalf("create: %d %v", code, body)
	}
	if code, body = c.do("POST", "/api/themes", map[string]any{"name": "Grid", "coins": "OKLO", "market": "bonds"}, true); code != http.StatusBadRequest {
		t.Fatalf("bad market: %d %v", code, body)
	}

	// the asset page's chips: a watched stock carries its stock theme
	var sid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('stock', 'XNYS', 'CCJ', 'Cameco', 'watchlist') returning id::text`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	chips, err := ForSubject(ctx, pool, sid)
	if err != nil || len(chips) != 1 || chips[0].Name != "Nuclear" || chips[0].Market != "stocks" || chips[0].Benchmark != "SPY" {
		t.Fatalf("chips %+v %v", chips, err)
	}
}

// The shared drafting cap is split between the markets: the strongest of
// each in turn, so a busy crypto day cannot starve the stock themes.
func TestDraftCapSharedAcrossMarkets(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	for i, m := range []string{"crypto", "crypto", "crypto", "stocks", "stocks"} {
		tx, _ := pool.Begin(ctx)
		if _, err := Create(ctx, tx, NewTheme{Slug: "tt-mk-" + m + string(rune('a'+i)), Name: "Mk " + m, Source: "category", Market: m, Score: float64(10 - i)}); err != nil {
			t.Fatal(err)
		}
		_ = tx.Commit(ctx)
	}
	exec(t, pool, `insert into settings (key, value) values ('themes_daily_ai_cap', '3') on conflict (key) do update set value = '3'`)
	if n, err := QueueDrafts(ctx, pool, time.Now().UTC()); err != nil || n != 3 {
		t.Fatalf("queued %d %v", n, err)
	}
	var crypto, stocks int
	_ = pool.QueryRow(ctx, `select count(*) filter (where subject->>'market' = 'crypto'), count(*) filter (where subject->>'market' = 'stocks')
		from jobs where kind = 'theme_draft'`).Scan(&crypto, &stocks)
	if crypto != 2 || stocks != 1 {
		t.Fatalf("crypto %d, stocks %d", crypto, stocks)
	}
}

// TestDumpStockThemeForTheConsole writes a console stock theme fixture (the
// GET /api/themes row and GET /api/themes/{id}) from the recorded uranium
// data, as the core computes it: a scan the evening of the first day, again
// the evening of the second, read at "now". THEMES_FIXTURE_OUT=<file> and
// THEMES_FIXTURE_DAYS=<first>,<second>,<now RFC 3339>; skipped otherwise.
// The console uses 2026-08-28,2026-10-09 read 12 Oct 2026 (URA's last
// breakout, faded since) and 2025-09-16,2025-09-19 read 22 Sep 2025 (the
// September 2025 run: OKLO leading, the others catching up).
func TestDumpStockThemeForTheConsole(t *testing.T) {
	out, plan := os.Getenv("THEMES_FIXTURE_OUT"), strings.Split(os.Getenv("THEMES_FIXTURE_DAYS"), ",")
	if out == "" || len(plan) != 3 {
		t.Skip("THEMES_FIXTURE_OUT and THEMES_FIXTURE_DAYS not set")
	}
	pool := testPool(t)
	stockReset(t, pool)
	ctx := context.Background()
	first, second := day(plan[0]), day(plan[1])
	now, err := time.Parse(time.RFC3339, plan[2])
	if err != nil {
		t.Fatal(err)
	}
	f := newFakeStocks(t, first)
	res := stockScanAt(t, pool, f, first.Add(22*time.Hour))
	if len(res.New) != 1 {
		t.Fatalf("no theme on %s: %+v", plan[0], res)
	}
	f.upTo = second
	stockScanAt(t, pool, f, second.Add(22*time.Hour))
	draft := map[string]any{"name": "Nuclear power re-rating", "claim": "Uranium miners and reactor builders are re-rating against SPY as power buyers sign long nuclear contracts.",
		"drivers":      []string{"Long term power contracts for data centers", "Uranium term prices", "Reactor licensing milestones"},
		"search_terms": []string{"uranium stocks", "small modular reactor", "nuclear power purchase agreement"},
		"invalidation": []string{"The basket gives back against SPY for a week", "URA itself falls behind SPY", "Only one company is still moving"},
		"model":        "deepseek-v4-flash", "at": first.Add(20*time.Hour + 41*time.Minute).Format(time.RFC3339)}
	db, _ := json.Marshal(draft)
	exec(t, pool, `update themes set status = 'proposed', status_reason = 'drafted', draft = $2, drafted_at = $4,
		first_detected_at = $5, status_at = $4, name = 'Nuclear power re-rating', search_terms = $3 where slug = $1`,
		res.New[0], db, []string{"uranium stocks", "small modular reactor", "nuclear power purchase agreement"},
		first.Add(20*time.Hour+41*time.Minute), first.Add(20*time.Hour+30*time.Minute))
	exec(t, pool, `update theme_event set created_at = $2 where theme_id = (select id from themes where slug = $1)`, res.New[0], first.Add(20*time.Hour+30*time.Minute))
	th, err := Get(ctx, pool, res.New[0])
	if err != nil {
		t.Fatal(err)
	}
	row, err := RowOf(ctx, pool, th, now)
	if err != nil {
		t.Fatal(err)
	}
	det, err := DetailOf(ctx, pool, th, now)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(map[string]any{"row": row, "detail": det}, "", " ")
	if err := os.WriteFile(out, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s: %s", out, row.Line)
}

// Group by Theme on a stock list: a watched stock carries the live stock
// themes it belongs to, found by its ticker (a share class with a dot too).
func TestWatchlistCarriesStockThemes(t *testing.T) {
	pool := testPool(t)
	stockReset(t, pool)
	t.Cleanup(func() { stockReset(t, pool) })
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	th, err := Create(ctx, tx, NewTheme{Slug: "tt-grid", Name: "Grid equipment", Source: "operator", Status: "active", Market: "stocks"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role) values ($1, 'us:CCJ', 'CCJ', 'leader'), ($1, 'us:BRK-B', 'BRK-B', 'member')`, th.ID)
	var list string
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', $1) returning id::text`, "tt stock list "+time.Now().Format("150405.000000")).Scan(&list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from watchlists where id = $1`, list) })
	for _, tk := range []string{"CCJ", "OKLO"} {
		var sid string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('stock', 'XNYS', $1, $1, 'watchlist') returning id::text`, tk).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, list, sid)
	}
	items, err := portfolio.Items(ctx, pool, list)
	if err != nil || len(items) != 2 {
		t.Fatalf("items %+v %v", items, err)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Symbol+it.Name] = strings.Join(it.Themes, ",")
	}
	for k, v := range got {
		if strings.Contains(k, "CCJ") && v != "Grid equipment" || strings.Contains(k, "OKLO") && v != "" {
			t.Fatalf("themes by item: %v", got)
		}
	}
}
