package themes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var radarNow = time.Date(2026, 10, 20, 20, 40, 0, 0, time.UTC)

// radarCategory stores a placeholder category: its snapshot (volume), its
// cached member list (n members of capUSD each) and 70 days of history for
// each, flat until jumpDaysAgo days ago and then up jump percent (0 never).
func radarCategory(t *testing.T, pool *pgxpool.Pool, key string, n int, capUSD, vol float64, jumpDaysAgo int, jump float64) {
	t.Helper()
	ctx := context.Background()
	day := Day(radarNow)
	exec(t, pool, `insert into category_snapshots (day, category_id, name, market_cap, volume_24h) values ($1, $2, $3, $4, $5)
		on conflict (day, category_id) do update set volume_24h = excluded.volume_24h`, day, key, "[Category "+key+"]", capUSD*float64(n), vol)
	var ms []cachedMarket
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s-m%d", key, i)
		ms = append(ms, cachedMarket{ID: id, Symbol: fmt.Sprintf("m%d", i), Name: id, Price: 1, MarketCap: capUSD, Volume: vol / float64(n)})
		var bars []Bar
		for k := 69; k >= 0; k-- {
			p := 1.0
			if jumpDaysAgo > 0 && k < jumpDaysAgo {
				p = 1 + jump/100
			}
			bars = append(bars, Bar{Day: day.AddDate(0, 0, -k), Price: p, MarketCap: capUSD * p, Volume: vol / float64(n)})
		}
		if err := SaveBars(ctx, pool, id, bars); err != nil {
			t.Fatal(err)
		}
	}
	cachePut(ctx, pool, "category_members", key, radarNow, ms)
}

func radarReset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{`delete from trend_radar`, `delete from trend_radar_dismissals`, `delete from category_snapshots where category_id like 'tt-%'`,
		`delete from theme_member_daily where coingecko_id like 'tt-%' or coingecko_id = 'bitcoin'`, `delete from coingecko_reads`,
		`delete from notifications where kind = 'trend_emerging'`, `delete from market_daily`} {
		exec(t, pool, q)
	}
}

func radarScanner(pool *pgxpool.Pool) *Scanner {
	return &Scanner{Pool: pool, Now: func() time.Time { return radarNow }, Quota: func(context.Context) bool { return false }}
}

// The radar on stored data: four categories strong and broad for 30 days
// are running and persistent; one that jumped two days ago is seen 2 of 5
// and stays a radar entry only; a live theme's category, a dismissed one
// and one with two members above $20M are left out. Three of the four
// become candidate themes (source radar), the fourth waits; a drafted one
// is announced once.
func TestRadarPassAndThemes(t *testing.T) {
	pool := testPool(t)
	radarReset(t, pool)
	t.Cleanup(func() { radarReset(t, pool) })
	ctx := context.Background()
	seedSeries(t, pool, Day(radarNow), 70, map[string]float64{}, 1)
	for _, k := range []string{"tt-rcat-a", "tt-rcat-b", "tt-rcat-c", "tt-rcat-d"} {
		radarCategory(t, pool, k, 5, 50e6, 90e6, 20, 30)
	}
	radarCategory(t, pool, "tt-rcat-late", 5, 50e6, 90e6, 2, 30)
	radarCategory(t, pool, "tt-rcat-live", 5, 50e6, 90e6, 20, 30)
	radarCategory(t, pool, "tt-rcat-no", 5, 50e6, 90e6, 20, 30)
	radarCategory(t, pool, "tt-rcat-small", 2, 50e6, 90e6, 20, 30)
	tx, _ := pool.Begin(ctx)
	if _, err := Create(ctx, tx, NewTheme{Slug: "tt-live", Name: "[Live]", Source: "category", Categories: []string{"tt-rcat-live"}, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	exec(t, pool, `insert into trend_radar_dismissals (market, key) values ('crypto', 'tt-rcat-no')`)

	res, err := radarScanner(pool).RadarPass(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Now != 5 || len(res.Opened) != 3 {
		t.Fatalf("result %+v", res)
	}
	v, err := ReadRadar(ctx, pool, radarNow)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]RadarEntry{}
	for _, e := range append(v.Now, v.Next...) {
		byKey[e.Key] = e
	}
	for _, k := range []string{"tt-rcat-live", "tt-rcat-no", "tt-rcat-small"} {
		if _, ok := byKey[k]; ok {
			t.Fatalf("%s should be off the radar", k)
		}
	}
	late := byKey["tt-rcat-late"]
	if late.Kind != "now" || late.DaysSeen != 2 || late.Persistent || late.ThemeID != nil || !strings.Contains(late.Label, "needs 3") {
		t.Fatalf("late %+v", late)
	}
	a := byKey["tt-rcat-a"]
	if a.DaysSeen != 5 || !a.Persistent || a.Evidence["basket_30d"] != 30.0 || a.Evidence["breadth_30d"] != 100.0 {
		t.Fatalf("a %+v", a)
	}
	drafted := 0
	for _, k := range []string{"tt-rcat-a", "tt-rcat-b", "tt-rcat-c", "tt-rcat-d"} {
		if byKey[k].ThemeID != nil {
			drafted++
		}
	}
	if drafted != 3 || v.Counts.Persistent != 4 {
		t.Fatalf("drafted %d persistent %d", drafted, v.Counts.Persistent)
	}
	th, err := Get(ctx, pool, *a.ThemeID)
	if err != nil || th.Source != "radar" || th.Status != "candidate" || th.Categories[0] != "tt-rcat-a" {
		t.Fatalf("theme %+v %v", th, err)
	}
	ms, _ := Members(ctx, pool, th.ID, false)
	if len(ms) != 5 {
		t.Fatalf("members %d", len(ms))
	}
	// the same day again opens nothing more: 3 a day
	if res, _ := radarScanner(pool).RadarPass(ctx); len(res.Opened) != 0 {
		t.Fatalf("a second pass opened %v", res.Opened)
	}
	if _, err := DraftFromRadar(ctx, pool, byKey["tt-rcat-a"], "you", radarNow); err == nil || !strings.Contains(err.Error(), "already a theme") {
		t.Fatalf("the stored entry has its theme: %v", err)
	}

	// drafted: announced once, as worth knowing
	exec(t, pool, `update themes set status = 'proposed', draft = '{"claim": "[Category A] coins re-rate against BTC."}' where id = $1`, th.ID)
	if n, err := TrendNotices(ctx, pool); err != nil || n != 1 {
		t.Fatalf("notices %d %v", n, err)
	}
	if n, _ := TrendNotices(ctx, pool); n != 0 {
		t.Fatal("announced twice")
	}
	ns := openNotes(t, pool, "trend_emerging")
	if len(ns) != 1 || !strings.Contains(ns[0], "A trend is emerging: ") || !strings.Contains(ns[0], "Nothing is adopted until you say so") {
		t.Fatalf("notes %v", ns)
	}
	if got, _ := Get(ctx, pool, th.ID); got.Status != "proposed" {
		t.Fatal("never adopted on its own")
	}
}

// The routes: the radar read, the operator's Draft (a non persistent entry
// too, it is his call) and Dismiss (30 days off the radar).
func TestRadarRoutes(t *testing.T) {
	pool := testPool(t)
	radarReset(t, pool)
	t.Cleanup(func() { radarReset(t, pool) })
	ctx := context.Background()
	seedSeries(t, pool, Day(radarNow), 70, map[string]float64{}, 1)
	radarCategory(t, pool, "tt-rcat-late", 5, 50e6, 90e6, 2, 30)
	radarCategory(t, pool, "tt-rcat-b", 5, 50e6, 90e6, 2, 30)
	if _, err := radarScanner(pool).RadarPass(ctx); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerRoutes(mux, pool, nil, func() time.Time { return radarNow })
	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}
	if rec := do("GET", "/api/themes/radar"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tt-rcat-late"`) {
		t.Fatalf("read %d %s", rec.Code, rec.Body.String())
	}
	if rec := do("POST", "/api/themes/radar/crypto/tt-rcat-late/draft"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"source":"radar"`) {
		t.Fatalf("draft %d %s", rec.Code, rec.Body.String())
	}
	if rec := do("POST", "/api/themes/radar/crypto/tt-rcat-late/draft"); rec.Code != http.StatusConflict {
		t.Fatalf("a second draft %d", rec.Code)
	}
	if rec := do("POST", "/api/themes/radar/crypto/tt-rcat-b/dismiss"); rec.Code != 200 {
		t.Fatalf("dismiss %d %s", rec.Code, rec.Body.String())
	}
	if rec := do("GET", "/api/themes/radar"); strings.Contains(rec.Body.String(), `"tt-rcat-b"`) {
		t.Fatal("a dismissed entry left the radar")
	}
	if rec := do("POST", "/api/themes/radar/crypto/tt-nope/dismiss"); rec.Code != 404 {
		t.Fatalf("unknown %d", rec.Code)
	}
}
