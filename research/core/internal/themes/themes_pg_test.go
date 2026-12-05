package themes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/core/internal/feeds"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

const testToken = "test-token-not-a-secret"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	reset(t, pool)
	t.Cleanup(func() { reset(t, pool) })
	return pool
}

func reset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`delete from thesis_event where thesis_id in (select x.id from thesis x join subjects s on s.id = x.subject_id where s.kind = 'theme' or s.identifier like 'tt-%' or s.identifier in ('zcash', 'near', 'monero', 'dash'))`,
		`delete from thesis_predicate where thesis_id in (select x.id from thesis x join subjects s on s.id = x.subject_id where s.kind = 'theme' or s.identifier like 'tt-%' or s.identifier in ('zcash', 'near', 'monero', 'dash'))`,
		`delete from thesis where subject_id in (select id from subjects where kind = 'theme' or identifier like 'tt-%' or identifier in ('zcash', 'near', 'monero', 'dash'))`,
		`delete from theme_reviews`, `delete from theme_scan_runs`, `delete from notifications where kind in ('theme_condition', 'theme_review')`,
		`delete from themes`, `delete from theme_signals`, `delete from theme_member_daily`, `delete from market_daily`, `delete from tvl_category_daily`,
		`delete from jobs where kind in ('theme_draft', 'thesis_build', 'fact_pack') or subject_id in (select id from subjects where kind = 'theme')`,
		`delete from events where entity = 'theme'`,
		`delete from watchlist_items where subject_id in (select id from subjects where identifier like 'tt-%' or identifier in ('zcash', 'near'))`,
		`delete from candidate_sightings where candidate_id in (select id from candidates where identifier like 'tt-%' or identifier in ('zcash', 'near', 'monero', 'dash'))`,
		`delete from candidates where identifier like 'tt-%' or identifier in ('zcash', 'near', 'monero', 'dash')`,
		`delete from subjects where kind = 'theme' or identifier like 'tt-%' or identifier in ('zcash', 'near', 'monero', 'dash')`,
		`delete from category_snapshots where category_id in ('privacy-coins', 'layer-1', 'tt-cat')`,
		`delete from cg_coins where id in ('zcash', 'near', 'tt-dup-a', 'tt-dup-b')`,
		`delete from api_calls where host = '` + QuotaHost + `'`,
		`delete from coingecko_reads`, `delete from coin_categories where category_id in ('privacy-coins', 'layer-1', 'tt-cat', 'decentralized-perpetuals', 'decentralized-derivatives')`,
		`delete from settings where key in ('themes_enabled', 'themes_daily_ai_cap', 'themes_max_members_to_signoff', 'feeds_enabled', 'feed_theme_enabled', 'kill_switch')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// fakeServices answers CoinGecko, DefiLlama and GDELT from the recorded
// privacy fixture as it stood on day.
func fakeServices(t *testing.T, day time.Time) (*httptest.Server, *int) {
	t.Helper()
	s, _ := loadFixture(t)
	calls := 0
	upTo := func(id string) Series {
		var out Series
		for _, b := range s[id] {
			if !b.Day.After(day) {
				out = append(out, b)
			}
		}
		return out
	}
	change30 := func(id string) float64 {
		now, _ := s[id].At(day)
		then, _ := s[id].At(day.AddDate(0, 0, -30))
		return (now.Price/then.Price - 1) * 100
	}
	market := func(id, symbol, name string) map[string]any {
		b, _ := s[id].At(day)
		return map[string]any{"id": id, "symbol": symbol, "name": name, "current_price": b.Price, "market_cap": b.MarketCap,
			"total_volume": b.Volume, "price_change_percentage_30d_in_currency": change30(id), "price_change_percentage_7d_in_currency": 0}
	}
	coins := [][3]string{{"bitcoin", "btc", "Bitcoin"}, {"zcash", "zec", "Zcash"}, {"near", "near", "NEAR Protocol"}, {"monero", "xmr", "Monero"}, {"dash", "dash", "Dash"}}
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, v any) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/v3/coins/categories", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{
			{"id": "privacy-coins", "name": "Privacy Coins", "market_cap": 3e10, "market_cap_change_24h": 4.2, "volume_24h": 2e9, "top_3_coins_id": []string{"zcash", "monero", "dash"}},
			{"id": "layer-1", "name": "Layer 1 (L1)", "market_cap": 2e12, "market_cap_change_24h": 1.0, "volume_24h": 5e10, "top_3_coins_id": []string{"bitcoin"}},
		})
	})
	mux.HandleFunc("/api/v3/global", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{"data": map[string]any{"total_market_cap": map[string]float64{"usd": 3.2e12}, "market_cap_percentage": map[string]float64{"btc": 56}}})
	})
	mux.HandleFunc("/protocols", func(w http.ResponseWriter, r *http.Request) {
		write(w, []map[string]any{{"name": "Shielded Pool", "category": "Privacy", "tvl": 4e7}, {"name": "Big Dex", "category": "Dexs", "tvl": 9e9}})
	})
	mux.HandleFunc("/api/v3/coins/markets", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var out []map[string]any
		switch {
		case q.Get("category") == "privacy-coins":
			for _, c := range coins[1:] {
				out = append(out, market(c[0], c[1], c[2]))
			}
		case q.Get("page") == "1":
			for _, c := range coins {
				out = append(out, market(c[0], c[1], c[2]))
			}
		}
		if out == nil {
			out = []map[string]any{}
		}
		write(w, out)
	})
	mux.HandleFunc("/api/v3/coins/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v3/coins/"), "/")
		id := parts[0]
		if len(parts) == 2 && parts[1] == "market_chart" {
			var p, m, v [][2]float64
			for _, b := range upTo(id) {
				ms := float64(b.Day.UnixMilli())
				p, m, v = append(p, [2]float64{ms, b.Price}), append(m, [2]float64{ms, b.MarketCap}), append(v, [2]float64{ms, b.Volume})
			}
			write(w, map[string]any{"prices": p, "market_caps": m, "total_volumes": v})
			return
		}
		cats := map[string][]string{"zcash": {"Privacy Coins", "Layer 1 (L1)", "Proof of Work (PoW)"}, "near": {"Layer 1 (L1)", "Privacy Coins"}}[id]
		write(w, map[string]any{"id": id, "categories": cats})
	})
	mux.HandleFunc("/api/v2/doc/doc", func(w http.ResponseWriter, r *http.Request) {
		write(w, map[string]any{"timeline": []any{}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func scanAt(t *testing.T, pool *pgxpool.Pool, day time.Time) (Result, *int) {
	t.Helper()
	srv, calls := fakeServices(t, day)
	s := &Scanner{Pool: pool, C: clients.NewTestClients(srv.URL), Now: func() time.Time { return day.Add(21 * time.Hour) },
		Quota: func(context.Context) bool { return true }, Logf: t.Logf}
	res, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res, calls
}

// The detector on the recorded privacy data, the day NEAR first ranks as a
// catch-up: ZEC's leader breakout opens a Privacy theme with ZEC leading and
// NEAR catching up, the signal is kept with its numbers, one draft is
// queued under the cap, and Activity says what was found.
func TestScanFindsThePrivacyTheme(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := testPool(t)
	ctx := context.Background()
	res, calls := scanAt(t, pool, day("2026-08-25"))
	t.Logf("scan: %+v (%d calls to the fake services)", res, *calls)
	if strings.Join(res.Leaders, ",") != "zcash" {
		t.Fatalf("leaders %v", res.Leaders)
	}
	if len(res.New) != 1 || res.New[0] != "privacy-coins" {
		t.Fatalf("new themes %v", res.New)
	}
	th, err := Get(ctx, pool, "privacy-coins")
	if err != nil || th.Status != "candidate" || th.Name != "Privacy Coins" || th.Source != "category" {
		t.Fatalf("theme %+v %v", th, err)
	}
	ms, _ := Members(ctx, pool, th.ID, false)
	roles := map[string]string{}
	for _, m := range ms {
		roles[m.Coin] = m.Role
	}
	if roles["zcash"] != "leader" || roles["near"] != "catch_up" || roles["monero"] == "catch_up" {
		t.Fatalf("roles %v", roles)
	}
	var sig int
	if err := pool.QueryRow(ctx, `select count(*) from theme_signals where theme_id = $1 and kind = 'leader_breakout' and key = 'zcash' and day = '2026-08-25'`, th.ID).Scan(&sig); err != nil || sig != 1 {
		t.Fatalf("leader signal %d %v", sig, err)
	}
	var subjKind, subjStatus string
	_ = pool.QueryRow(ctx, `select kind, status from subjects where id = $1`, th.SubjectID).Scan(&subjKind, &subjStatus)
	if subjKind != "theme" || subjStatus != "theme" {
		t.Fatalf("subject %s %s", subjKind, subjStatus)
	}
	if res.Drafts != 1 {
		t.Fatalf("drafts queued %d", res.Drafts)
	}
	var line string
	if err := pool.QueryRow(ctx, `select payload->>'line' from events where entity = 'theme' and entity_id = $1 order by seq desc limit 1`, th.ID).Scan(&line); err != nil ||
		!strings.Contains(line, "Found a possible theme: Privacy Coins") || !strings.Contains(line, "NEAR") || !strings.Contains(line, "ZEC") {
		t.Fatalf("narration %q %v", line, err)
	}
	// the market and TVL snapshots the share and rotation signals divide by
	var total, tvl float64
	_ = pool.QueryRow(ctx, `select total_market_cap, defi_tvl from market_daily where day = '2026-08-25'`).Scan(&total, &tvl)
	if total != 3.2e12 || tvl != 9.04e9 {
		t.Fatalf("market_daily %v %v", total, tvl)
	}

	// The next day's scan refreshes the same theme rather than opening another,
	// and the draft is not queued twice.
	res2, _ := scanAt(t, pool, day("2026-08-26"))
	if len(res2.New) != 0 || !contains(res2.Updated, "privacy-coins") || res2.Drafts != 0 {
		t.Fatalf("second scan %+v", res2)
	}
}

// At most themes_daily_ai_cap drafts a day; 0 drafts none.
func TestDraftsAreCapped(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		tx, _ := pool.Begin(ctx)
		if _, err := Create(ctx, tx, NewTheme{Slug: fmt.Sprintf("tt-cap-%d", i), Name: fmt.Sprintf("Cap %d", i), Source: "category", Score: float64(i)}); err != nil {
			t.Fatal(err)
		}
		_ = tx.Commit(ctx)
	}
	now := time.Now().UTC()
	exec(t, pool, `insert into settings (key, value) values ('themes_daily_ai_cap', '0')`)
	if n, err := QueueDrafts(ctx, pool, now); err != nil || n != 0 {
		t.Fatalf("cap 0 queued %d %v", n, err)
	}
	exec(t, pool, `update settings set value = '2' where key = 'themes_daily_ai_cap'`)
	if n, err := QueueDrafts(ctx, pool, now); err != nil || n != 2 {
		t.Fatalf("cap 2 queued %d %v", n, err)
	}
	if n, _ := QueueDrafts(ctx, pool, now); n != 0 {
		t.Fatalf("a second pass the same day queued %d", n)
	}
	var top string
	_ = pool.QueryRow(ctx, `select t.slug from jobs j join themes t on t.id::text = j.subject->>'theme_id' where j.kind = 'theme_draft' order by t.score desc limit 1`).Scan(&top)
	if top != "tt-cap-3" {
		t.Fatalf("strongest first: %s", top)
	}
}

type client struct {
	t   *testing.T
	url string
}

func (c client) do(method, path string, body any, bearer bool) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+testToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func apiServer(t *testing.T, pool *pgxpool.Pool) client {
	return apiServerOn(t, pool, nil)
}

// apiServerOn serves the routes on a clock (nil is the wall clock), for a
// test that reads back what it seeded on a recorded day.
func apiServerOn(t *testing.T, pool *pgxpool.Pool, clock func() time.Time) client {
	t.Helper()
	guard := authz.New(testToken, authz.PGStore{Pool: pool})
	mux := http.NewServeMux()
	registerRoutes(mux, pool, guard, clock)
	srv := httptest.NewServer(guard.Middleware(mux))
	t.Cleanup(srv.Close)
	return client{t: t, url: srv.URL}
}

// Adopt and dismiss over the API: writes need the token; adopting a
// proposal makes it active and queues its thesis once its coins have
// history; a dismissed theme cannot be adopted; the page reads back.
func TestAdoptDismissAndTheAPI(t *testing.T) {
	t.Skip("needs recorded public market history, left out of this repository")
	pool := testPool(t)
	ctx := context.Background()
	scanned := day("2026-08-25")
	scanAt(t, pool, scanned)
	exec(t, pool, `update themes set status = 'proposed', draft = '{"claim": "Privacy coins are re-rating against BTC."}' where slug = 'privacy-coins'`)
	tx, _ := pool.Begin(ctx)
	other, err := Create(ctx, tx, NewTheme{Slug: "tt-other", Name: "Other Theme", Source: "category", Status: "proposed"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	c := apiServerOn(t, pool, func() time.Time { return scanned.Add(21 * time.Hour) })

	if code, _ := c.do("POST", "/api/themes/privacy-coins/adopt", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("adopt without the token: %d", code)
	}
	code, body := c.do("POST", "/api/themes/privacy-coins/adopt", nil, true)
	if code != http.StatusOK {
		t.Fatalf("adopt %d %v", code, body)
	}
	row := body["theme"].(map[string]any)
	if row["status"] != "active" || row["status_word"] != "Active" || row["adopted_at"] == nil {
		t.Fatalf("adopted row %v", row)
	}
	var job map[string]any
	var raw []byte
	if err := pool.QueryRow(ctx, `select subject from jobs where kind = 'thesis_build' and subject_id = (select subject_id from themes where slug = 'privacy-coins')`).Scan(&raw); err != nil {
		t.Fatalf("thesis_build not queued: %v", err)
	}
	_ = json.Unmarshal(raw, &job)
	if job["reason"] != "theme_adopted" || job["status"] != "active" {
		t.Fatalf("thesis job %v", job)
	}
	if code, body := c.do("POST", "/api/themes/privacy-coins/adopt", nil, true); code != http.StatusConflict {
		t.Fatalf("adopting twice %d %v", code, body)
	}

	if code, _ := c.do("POST", "/api/themes/"+other.ID+"/dismiss", map[string]any{"note": "not a theme"}, false); code != http.StatusUnauthorized {
		t.Fatalf("dismiss without the token: %d", code)
	}
	code, body = c.do("POST", "/api/themes/"+other.ID+"/dismiss", map[string]any{"note": "not a theme"}, true)
	if code != http.StatusOK || body["theme"].(map[string]any)["status"] != "dismissed" {
		t.Fatalf("dismiss %d %v", code, body)
	}
	if code, _ := c.do("POST", "/api/themes/"+other.ID+"/adopt", nil, true); code != http.StatusConflict {
		t.Fatalf("adopting a dismissed theme: %d", code)
	}
	if code, _ := c.do("POST", "/api/themes/no-such-theme/adopt", nil, true); code != http.StatusNotFound {
		t.Fatalf("unknown theme: %d", code)
	}

	code, list := c.do("GET", "/api/themes", nil, false)
	if code != http.StatusOK {
		t.Fatalf("list %d", code)
	}
	ts := list["themes"].([]any)
	if len(ts) != 2 || ts[0].(map[string]any)["slug"] != "privacy-coins" || list["enabled"] != false {
		t.Fatalf("list %v", list)
	}
	first := ts[0].(map[string]any)
	if first["leader"].(map[string]any)["symbol"] != "ZEC" || len(first["spark"].([]any)) < 30 || first["basket_rel_btc_30d"] == nil {
		t.Fatalf("row numbers %v", first)
	}
	if !strings.Contains(first["line"].(string), "NEAR") {
		t.Fatalf("row line %v", first["line"])
	}
	code, d := c.do("GET", "/api/themes/privacy-coins", nil, false)
	if code != http.StatusOK || d["building"] != true || len(d["members"].([]any)) < 4 || len(d["signals"].([]any)) == 0 || len(d["basket"].([]any)) < 30 {
		t.Fatalf("detail %d %v", code, d)
	}
	var sawAdopt bool
	for _, e := range d["events"].([]any) {
		if e.(map[string]any)["kind"] == "adopted" {
			sawAdopt = true
		}
	}
	if !sawAdopt {
		t.Fatalf("history %v", d["events"])
	}
	for _, m := range d["members"].([]any) {
		mm := m.(map[string]any)
		if mm["coingecko_id"] == "near" && (mm["role"] != "catch_up" || mm["stage_word"] != "Not sent yet") {
			t.Fatalf("near %v", mm)
		}
	}

	// the operator excludes a coin
	if code, body := c.do("PUT", "/api/themes/privacy-coins/members/monero", map[string]any{"role": "excluded"}, true); code != http.StatusOK ||
		body["member"].(map[string]any)["role"] != "excluded" {
		t.Fatalf("exclude %d %v", code, body)
	}
	if code, _ := c.do("PUT", "/api/themes/privacy-coins/members/monero", map[string]any{"role": "king"}, true); code != http.StatusBadRequest {
		t.Fatalf("a bad role: %d", code)
	}
}

// A theme the operator types skips the detector's evidence, is marked
// operator-sourced and starts adopted; its coins are matched to CoinGecko.
func TestOperatorTheme(t *testing.T) {
	pool := testPool(t)
	exec(t, pool, `insert into cg_coins (id, symbol, name) values ('zcash', 'zec', 'Zcash'), ('near', 'near', 'NEAR Protocol'),
		('tt-dup-a', 'dupx', 'Dup A'), ('tt-dup-b', 'dupx', 'Dup B') on conflict (id) do nothing`)
	c := apiServer(t, pool)
	if code, _ := c.do("POST", "/api/themes", map[string]any{"name": "Privacy", "coins": "zcash, near"}, false); code != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", code)
	}
	if code, body := c.do("POST", "/api/themes", map[string]any{"name": "", "coins": "zcash"}, true); code != http.StatusBadRequest || body["error"] == nil {
		t.Fatalf("no name %d %v", code, body)
	}
	if code, body := c.do("POST", "/api/themes", map[string]any{"name": "Dups", "coins": "dupx"}, true); code != http.StatusBadRequest ||
		!strings.Contains(body["error"].(string), "tt-dup-a") {
		t.Fatalf("an ambiguous symbol %d %v", code, body)
	}
	if code, body := c.do("POST", "/api/themes", map[string]any{"name": "Nothing", "coins": "notacoinatall"}, true); code != http.StatusBadRequest ||
		!strings.Contains(body["error"].(string), "No coin called notacoinatall") {
		t.Fatalf("an unknown coin %d %v", code, body)
	}
	code, body := c.do("POST", "/api/themes", map[string]any{"name": "Privacy", "coins": []string{"ZEC", "near"}, "note": "zec flew on privacy, near too"}, true)
	if code != http.StatusCreated {
		t.Fatalf("create %d %v", code, body)
	}
	row := body["theme"].(map[string]any)
	if row["operator_sourced"] != true || row["source"] != "operator" || row["status"] != "active" || row["members"].(float64) != 2 {
		t.Fatalf("operator theme %v", row)
	}
	var signals int
	_ = pool.QueryRow(context.Background(), `select count(*) from theme_signals where theme_id = $1`, row["id"]).Scan(&signals)
	if signals != 0 {
		t.Fatalf("an operator theme needs no detector evidence, got %d signals", signals)
	}
}

// The theme feed: a proposed theme's leader and catch-ups become finds with
// the theme in their reason ("theme not adopted yet"), each sent once,
// catch-ups capped per theme per week; nothing while the stage is off.
func TestThemeFeedIntoCandidates(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	th, err := Create(ctx, tx, NewTheme{Slug: "tt-feed", Name: "Feed Theme", Source: "category", Status: "proposed"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, name, role, rank, numbers) values
		($1, 'tt-lead', 'lead', 'Lead Coin', 'leader', 1, '{"rel_btc_30d": 63}')`, th.ID)
	for i := 1; i <= 7; i++ {
		exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, name, role, rank, numbers) values ($1, $2, $3, $4, 'catch_up', $5, '{"rel_btc_30d": -11, "corr_leader": 0.43}')`,
			th.ID, fmt.Sprintf("tt-catch-%d", i), fmt.Sprintf("cu%d", i), fmt.Sprintf("Catch %d", i), i+1)
	}
	// an unverified shovel CoinGecko does not know is never sent
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role, rank, set_by, numbers) values ($1, 'tt-made-up', 'mup', 'shovel', 20, 'draft', '{"unverified": true}')`, th.ID)
	src := feeds.NewTheme(pool)
	if n := feeds.PollOnce(ctx, pool, src); n != 0 {
		t.Fatalf("stage off sent %d", n)
	}
	exec(t, pool, `insert into settings (key, value) values ('themes_enabled', 'true')`)
	if n := feeds.PollOnce(ctx, pool, src); n != 6 {
		t.Fatalf("sent %d, want the leader and 5 catch-ups", n)
	}
	var reason string
	var fs []string
	if err := pool.QueryRow(ctx, `select reason, feeds from candidates where identifier = 'tt-catch-1'`).Scan(&reason, &fs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "Theme Feed Theme (theme not adopted yet)") || !strings.Contains(reason, "LEAD") || fs[0] != "theme" {
		t.Fatalf("reason %q feeds %v", reason, fs)
	}
	var status, kind string
	_ = pool.QueryRow(ctx, `select status, kind from candidates where identifier = 'tt-lead'`).Scan(&status, &kind)
	if status != "new" || kind != "coin" {
		t.Fatalf("leader candidate %s %s", status, kind)
	}
	if n := feeds.PollOnce(ctx, pool, src); n != 0 {
		t.Fatalf("a second poll the same week sent %d", n)
	}
	var made int
	_ = pool.QueryRow(ctx, `select count(*) from candidates where identifier = 'tt-made-up'`).Scan(&made)
	if made != 0 {
		t.Fatal("an unverified shovel CoinGecko does not know was sent")
	}
	// a dismissed theme sends nothing more
	exec(t, pool, `update theme_members set emitted_at = null where theme_id = $1`, th.ID)
	exec(t, pool, `update themes set status = 'dismissed' where id = $1`, th.ID)
	exec(t, pool, `delete from candidates where identifier like 'tt-catch-%'`)
	if n := feeds.PollOnce(ctx, pool, src); n != 0 {
		t.Fatalf("a dismissed theme sent %d", n)
	}
}

// Status from the thesis: a structural predicate tripping weakens the
// theme; a fatal one breached invalidates it, breaks its thesis and tells
// the watched member coin's own thesis. Each flip is an event with a line.
func TestStatusFromPredicates(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	th, err := Create(ctx, tx, NewTheme{Slug: "tt-status", Name: "Privacy", Source: "operator", Status: "active", CreatedBy: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	var thesis, coin, coinThesis string
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body)
		values ($1, 1, 'active', 'accumulate', 3, 'Privacy coins re-rate against BTC.', 'body') returning id::text`, th.SubjectID).Scan(&thesis); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values
		($1, 'basket', 'hard', 'The basket holds against BTC', '{"metric": "theme.basket_rel_btc_30d", "op": "lt", "threshold": -15, "persistence": {"consecutive_checks": 5}}', 'structural', 'holding'),
		($1, 'delist', 'soft', 'No top 5 exchange delists ZEC', '{"cadence": "weekly"}', 'fatal', 'holding'),
		($1, 'news', 'hard', 'Attention stays', '{"metric": "theme.news_velocity_7v28", "op": "lt", "threshold": 0.7, "persistence": {"consecutive_checks": 7}}', 'watch', 'holding')`, thesis)
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', 'tt-zec', 'Zcash', 'ZEC', 'watchlist') returning id::text`).Scan(&coin); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role, subject_id) values ($1, 'tt-zec', 'zec', 'leader', $2)`, th.ID, coin)
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body)
		values ($1, 1, 'active', 'hold', 12, 'ZEC thesis.', 'body') returning id::text`, coin).Scan(&coinThesis); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if n, err := StatusPass(ctx, pool, now); err != nil || n != 0 {
		t.Fatalf("all holding changed %d %v", n, err)
	}
	exec(t, pool, `update thesis_predicate set state = 'tripping', trip_count = 2, last_value = '-17.2' where thesis_id = $1 and predicate_id = 'basket'`, thesis)
	if n, err := StatusPass(ctx, pool, now); err != nil || n != 1 {
		t.Fatalf("weakening %d %v", n, err)
	}
	got, _ := Get(ctx, pool, th.ID)
	if got.Status != "weakening" || got.Reason == nil || !strings.Contains(*got.Reason, "Privacy theme weakening: the basket holds against BTC is failing (2 of 5 checks; last read -17.2)") {
		t.Fatalf("weakening %s %v", got.Status, *got.Reason)
	}
	exec(t, pool, `update thesis_predicate set state = 'holding', trip_count = 0 where thesis_id = $1 and predicate_id = 'basket'`, thesis)
	if n, _ := StatusPass(ctx, pool, now); n != 1 {
		t.Fatal("recovery to active")
	}
	exec(t, pool, `update thesis_predicate set state = 'breached' where thesis_id = $1 and predicate_id = 'delist'`, thesis)
	if n, err := StatusPass(ctx, pool, now); err != nil || n != 1 {
		t.Fatalf("invalidated %d %v", n, err)
	}
	got, _ = Get(ctx, pool, th.ID)
	var tstatus string
	_ = pool.QueryRow(ctx, `select status from thesis where id = $1`, thesis).Scan(&tstatus)
	if got.Status != "invalidated" || tstatus != "broken" {
		t.Fatalf("invalidated %s thesis %s", got.Status, tstatus)
	}
	var told int
	_ = pool.QueryRow(ctx, `select count(*) from thesis_event where thesis_id = $1 and kind = 'theme_invalidated'`, coinThesis).Scan(&told)
	if told != 1 {
		t.Fatalf("the member coin's thesis was told %d times", told)
	}
	var flips int
	_ = pool.QueryRow(ctx, `select count(*) from theme_event where theme_id = $1 and kind = 'status'`, th.ID).Scan(&flips)
	if flips != 3 {
		t.Fatalf("status events %d", flips)
	}
	// the asset page and the watchlist see the theme
	if ts, err := ForSubject(ctx, pool, coin); err != nil || len(ts) != 1 || ts[0].Name != "Privacy" || ts[0].Role != "leader" {
		t.Fatalf("subject themes %+v %v", ts, err)
	}
}

func TestDerive(t *testing.T) {
	cases := []struct {
		ps   []PredState
		want string
	}{
		{nil, "active"},
		{[]PredState{{Severity: "watch", State: "tripping"}}, "active"},
		{[]PredState{{Severity: "watch", State: "tripping"}, {Severity: "watch", State: "tripping"}}, "weakening"},
		{[]PredState{{Severity: "structural", State: "tripping"}}, "weakening"},
		{[]PredState{{Severity: "structural", State: "breached"}}, "weakening"},
		{[]PredState{{Severity: "structural", State: "breached"}, {Severity: "structural", State: "breached"}}, "invalidated"},
		{[]PredState{{Severity: "fatal", State: "breached"}}, "invalidated"},
		{[]PredState{{Severity: "fatal", State: "unevaluable"}}, "active"},
	}
	for i, c := range cases {
		if got, _ := Derive(c.ps); got != c.want {
			t.Fatalf("case %d: %s want %s", i, got, c.want)
		}
	}
	if !Generic("solana-ecosystem") || !Generic("layer-1") || Generic("privacy-coins") || Generic("artificial-intelligence") {
		t.Fatal("generic categories")
	}
}

// The watchlist's Group by Theme gets its data: an item carries the names of
// the live themes its coin belongs to.
func TestWatchlistCarriesThemes(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	th, err := Create(ctx, tx, NewTheme{Slug: "tt-watch", Name: "Privacy", Source: "category", Status: "proposed"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	var coin, list string
	_ = pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', 'tt-near', 'NEAR Protocol', 'NEAR', 'watchlist') returning id::text`).Scan(&coin)
	exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role) values ($1, 'tt-near', 'near', 'catch_up')`, th.ID)
	if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', $1) returning id::text`, fmt.Sprintf("tt list %d", time.Now().UnixNano())).Scan(&list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from watchlists where id = $1`, list) })
	exec(t, pool, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, list, coin)
	items, err := portfolio.Items(ctx, pool, list)
	if err != nil || len(items) != 1 || strings.Join(items[0].Themes, ",") != "Privacy" {
		t.Fatalf("items %+v %v", items, err)
	}
	exec(t, pool, `update themes set status = 'dismissed' where id = $1`, th.ID)
	items, _ = portfolio.Items(ctx, pool, list)
	if len(items[0].Themes) != 0 {
		t.Fatalf("a dismissed theme still groups: %v", items[0].Themes)
	}
}

// Migration 0037's budget: $0.05 for Themes, taken from Deep research only
// while research holds Mandate's own default; an operator's budget is
// left alone. Re-running it changes nothing more.
func TestMigrationTakesTheBudgetFromResearch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	sql, err := os.ReadFile("../db/migrations/0037_themes.sql")
	if err != nil {
		t.Fatal(err)
	}
	var before []byte
	_ = pool.QueryRow(ctx, `select value from settings where key = 'budget_research'`).Scan(&before)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from settings where key = 'budget_themes'`)
		if before != nil {
			_, _ = pool.Exec(ctx, `update settings set value = $1 where key = 'budget_research'`, before)
		}
	})
	read := func(key string) (float64, string) {
		var usd float64
		var note string
		_ = pool.QueryRow(ctx, `select (value->>'usd')::float8, coalesce(value->>'note', '') from settings where key = $1`, key).Scan(&usd, &note)
		return usd, note
	}
	exec(t, pool, `delete from settings where key = 'budget_themes'`)
	exec(t, pool, `insert into settings (key, value) values ('budget_research', '{"usd": 1.70, "by": "mandate"}') on conflict (key) do update set value = excluded.value`)
	exec(t, pool, string(sql))
	if r, _ := read("budget_research"); r != 1.65 {
		t.Fatalf("research %v", r)
	}
	if th, note := read("budget_themes"); th != 0.05 || !strings.Contains(note, "taken from Deep research") {
		t.Fatalf("themes %v %q", th, note)
	}
	exec(t, pool, string(sql)) // re-runnable: nothing moves twice
	if r, _ := read("budget_research"); r != 1.65 {
		t.Fatalf("research after a second run %v", r)
	}
	exec(t, pool, `delete from settings where key = 'budget_themes'`)
	exec(t, pool, `update settings set value = '{"usd": 1.70, "by": "you"}' where key = 'budget_research'`)
	exec(t, pool, string(sql))
	if r, _ := read("budget_research"); r != 1.70 {
		t.Fatalf("the operator's research budget moved: %v", r)
	}
	if th, note := read("budget_themes"); th != 0.05 || !strings.Contains(note, "left alone") {
		t.Fatalf("themes %v %q", th, note)
	}
}
