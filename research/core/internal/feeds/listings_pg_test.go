package feeds

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func cleanListings(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{`delete from exchange_assets`, `delete from exchange_snapshots`, `delete from cg_coins`, `delete from coin_categories`, `delete from category_snapshots`} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func listingsRoute(day *int) route {
	return func(r *http.Request) (string, int) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v3/exchangeInfo":
			if q.Get("permissions") != "SPOT" {
				return "", 0
			}
			if *day == 1 {
				return "bn_day1.json", 0
			}
			return "bn_day2.json", 0
		case "/products":
			if *day == 1 {
				return "cb_day1.json", 0
			}
			return "cb_day2.json", 0
		case "/api/v5/public/instruments":
			return "okx.json", 0
		case "/api/v3/coins/list":
			return "cg_coins_list.json", 0
		case "/api/v3/coins/markets":
			if q.Get("symbols") == "twin" {
				return "cg_markets_twin.json", 0
			}
			if q.Get("ids") != "" {
				return "cg_markets_ids.json", 0
			}
			return "cg_markets_empty.json", 0
		}
		return "", 0
	}
}

func TestExchangeListingsSeedFirstThenFindNewListings(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanListings(t, pool)
	day := 1
	c, seen := fixtureServer(t, listingsRoute(&day))
	f := NewExchangeListings(pool, c)
	f.MinGap = 0 // three "days" in one test

	events, err := f.Poll(ctx)
	if err != nil || len(events) != 0 {
		t.Fatalf("the first snapshot only seeds: %v %+v", err, events)
	}
	var seeded, snaps int
	_ = pool.QueryRow(ctx, `select count(*) filter (where seeded), (select count(*) from exchange_snapshots where seeded) from exchange_assets`).Scan(&seeded, &snaps)
	if seeded != 7 || snaps != 3 {
		t.Fatalf("seeded rows %d (want 7: 3 Binance, 2 Coinbase, 2 OKX), seeded snapshots %d", seeded, snaps)
	}
	for _, s := range *seen {
		if strings.Contains(s, "coins/list") {
			t.Fatal("nothing pending, so the coin list is not fetched")
		}
	}

	day = 2
	events, err = f.Poll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Event{}
	for _, e := range events {
		got[e.Identifier] = e
	}
	if len(events) != 2 || got["quillmint"].Identifier == "" || got["twin-beta"].Identifier == "" {
		t.Fatalf("want quillmint and twin-beta (NOMATCH has no coin, EUR is fiat, HALT is not trading, SLEEPY is offline): %+v", events)
	}
	q := got["quillmint"]
	if q.Kind != "coin" || q.Name != "Quillmint" || q.Chain != "" {
		t.Fatalf("quillmint: %+v", q)
	}
	if q.Reason != "Newly listed on Binance (BTC, USDT pairs) and Coinbase (USD, USDC pairs)" {
		t.Fatalf("one find names both exchanges: %q", q.Reason)
	}
	if q.Signals["market_cap_usd"] != 41000000 {
		t.Fatalf("market figures in one call: %v", q.Signals)
	}
	tw := got["twin-beta"]
	if tw.Reason != "Newly listed on Binance (USDT pair); the ticker TWIN matches 2 CoinGecko coins, this is the largest" || tw.Signals["symbol_matches"] != 2 {
		t.Fatalf("an ambiguous ticker is flagged: %q %v", tw.Reason, tw.Signals)
	}
	var pending int
	_ = pool.QueryRow(ctx, `select count(*) from exchange_assets where not seeded and emitted_at is null`).Scan(&pending)
	if pending != 1 {
		t.Fatalf("NOMATCH waits for a match, EUR is set aside: %d pending", pending)
	}

	events, err = f.Poll(ctx)
	if err != nil || len(events) != 0 {
		t.Fatalf("the same market a day later finds nothing again: %v %+v", err, events)
	}
	lists := 0
	for _, s := range *seen {
		if strings.Contains(s, "coins/list") {
			lists++
		}
	}
	if lists != 1 {
		t.Fatalf("the coin list is cached for a day: fetched %d times", lists)
	}
}

func TestExchangeListingsTreatAFloodAsASeed(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanListings(t, pool)
	day := 1
	var b strings.Builder
	b.WriteString(`{"symbols":[`)
	for i := 0; i < MaxNewPerSnapshot+5; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"status":"TRADING","baseAsset":"FLOOD%d","quoteAsset":"USDT"}`, i)
	}
	b.WriteString(`]}`)
	base := listingsRoute(&day)
	// The fixture server reads under testdata; the flood lives there for the test's life.
	flood := filepath.Join("testdata", "flood_tmp.json")
	if err := os.WriteFile(flood, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(flood) })
	c2, _ := fixtureServer(t, func(r *http.Request) (string, int) {
		if r.URL.Path == "/api/v3/exchangeInfo" && day == 2 {
			return "flood_tmp.json", 0
		}
		return base(r)
	})
	f := NewExchangeListings(pool, c2)
	f.MinGap = 0
	if _, err := f.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	day = 2
	events, err := f.Poll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if strings.HasPrefix(strings.ToUpper(e.Symbol), "FLOOD") {
			t.Fatalf("a flood of new assets is a changed API, not listings: %+v", e)
		}
	}
	var added int
	var seeded bool
	_ = pool.QueryRow(ctx, `select added, seeded from exchange_snapshots where exchange = 'binance' order by id desc limit 1`).Scan(&added, &seeded)
	if added <= MaxNewPerSnapshot || !seeded {
		t.Fatalf("the snapshot records the flood as a reseed: added %d seeded %v", added, seeded)
	}
}

func TestCategoriesSnapshotAndTags(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanListings(t, pool)
	c, seen := fixtureServer(t, func(r *http.Request) (string, int) {
		switch r.URL.Path {
		case "/api/v3/coins/categories":
			return "cg_categories.json", 0
		case "/api/v3/coins/markets":
			switch r.URL.Query().Get("category") {
			case "meme-token":
				return "cg_markets_meme.json", 0
			case "layer-1":
				return "cg_markets_l1.json", 0
			}
			return "cg_markets_empty.json", 0
		}
		return "", 0
	})
	relabelled := false
	f := NewCategories(pool, c)
	f.Relabel = func(context.Context, *pgxpool.Pool) error { relabelled = true; return nil }
	f.MinGap = 0
	events, err := f.Poll(ctx)
	if err != nil || len(events) != 0 {
		t.Fatalf("categories find nothing themselves: %v %+v", err, events)
	}
	var cats int
	_ = pool.QueryRow(ctx, `select count(*) from category_snapshots where day = (now() at time zone 'utc')::date`).Scan(&cats)
	if cats != 3 {
		t.Fatalf("every category is snapshotted, nulls included: %d", cats)
	}
	tags := map[string]bool{}
	rows, _ := pool.Query(ctx, `select coin_id || ':' || category_id from coin_categories`)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		tags[s] = true
	}
	rows.Close()
	if len(tags) != 3 || !tags["glowpup:meme-token"] || !tags["twin-beta:meme-token"] || !tags["bitcoin:layer-1"] {
		t.Fatalf("tags: %v", tags)
	}
	if len(*seen) != 1+len(TagCategories()) || !relabelled {
		t.Fatalf("one categories call, one markets call per tag category, then the relabel: %d calls", len(*seen))
	}
	// a second run on the same day updates in place
	if _, err := f.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	// a restart within the gap does not snapshot again
	calls := len(*seen)
	f.MinGap = time.Hour
	if _, err := f.Poll(ctx); err != nil || len(*seen) != calls {
		t.Fatalf("a recent snapshot skips the poll: %v, %d calls after %d", err, len(*seen), calls)
	}
	_ = pool.QueryRow(ctx, `select count(*) from category_snapshots`).Scan(&cats)
	if cats != 3 {
		t.Fatalf("one snapshot row per category a day: %d", cats)
	}
}

func TestExchangeListingsSkipARecentSnapshot(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanListings(t, pool)
	day := 1
	c, seen := fixtureServer(t, listingsRoute(&day))
	f := NewExchangeListings(pool, c)
	if _, err := f.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	n := len(*seen)
	if _, err := f.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if len(*seen) != n {
		t.Fatalf("a restart within 12 hours fetches no market again: %d calls after %d", len(*seen), n)
	}
}
