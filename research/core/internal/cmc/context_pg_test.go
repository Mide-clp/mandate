package cmc

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func cleanContext(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, tbl := range []string{"cmc_endpoint_access", "cmc_backfill", "cmc_credit_jobs", "cmc_quote_daily", "cmc_regime_daily", "cmc_category_daily", "cmc_asset_info"} {
		exec(t, pool, `delete from `+tbl)
	}
	exec(t, pool, `delete from api_calls where host = $1`, Host)
}

// a subject matched to a CoinMarketCap id, with a status
func matched(t *testing.T, pool *pgxpool.Pool, cmcID int, status string) string {
	t.Helper()
	var id string
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	if err := pool.QueryRow(context.Background(), `insert into subjects (kind, identifier, name, status) values ('coin', $1, $2, $3) returning id::text`,
		"coin-"+tag, "[Coin "+tag+"]", status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into subject_tokens (subject_id, source, coingecko_id, cmc_id, cmc_slug, cmc_source) values ($1, 'coingecko', $2, $3, $4, 'map')`,
		id, "coin-"+tag, cmcID, fmt.Sprintf("coin-%d", cmcID))
	t.Cleanup(func() {
		exec(t, pool, `delete from subject_tokens where subject_id = $1`, id)
		exec(t, pool, `delete from subjects where id = $1`, id)
	})
	return id
}

// a client whose spend lands in cmc_credit_jobs and whose guard is the
// database's
func pgClient(t *testing.T, pool *pgxpool.Pool, h http.HandlerFunc) (*Client, *recorded) {
	t.Helper()
	c, rec, _ := newClient(t, h)
	c.Guard = PGGuard{Pool: pool}
	c.Spent = func(ctx context.Context, job string, n int) { RecordSpend(ctx, pool, job, n) }
	return c, rec
}

// The probe asks each endpoint once: an answer is allowed (1 credit), a
// refusal as not on the plan is not (no credit), anything else is asked
// again only after ProbeRetry; Settings reads the verdicts in order.
func TestProbe(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanContext(t, pool)
	t.Cleanup(func() { cleanContext(t, pool) })
	c, rec := pgClient(t, pool, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/fear-and-greed/latest":
			w.Write(fixture(t, "fear_greed.json"))
		case "/v1/cryptocurrency/categories":
			w.Write(fixture(t, "categories.json"))
		case "/v1/content/latest":
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"status":{"error_code":500,"error_message":"placeholder outage"}}`))
		default:
			w.WriteHeader(http.StatusForbidden)
			w.Write(fixture(t, "refused.json"))
		}
	})
	n, err := Probe(ctx, pool, c)
	if err != nil || n != len(Probes) || rec.n() != len(Probes) {
		t.Fatalf("first probe: %d asked, %d calls, %v", n, rec.n(), err)
	}
	if !Allowed(ctx, pool, "fear_greed") || !Allowed(ctx, pool, "categories") || Allowed(ctx, pool, "price_performance") || Allowed(ctx, pool, "content") {
		t.Fatal("verdicts")
	}
	acc, err := ReadAccess(ctx, pool)
	if err != nil || len(acc) != len(Probes) || acc[0].Endpoint != "categories" || acc[0].Label != "Categories" {
		t.Fatalf("access: %+v %v", acc, err)
	}
	for _, a := range acc {
		switch a.Endpoint {
		case "content":
			if a.Allowed != nil || !strings.Contains(a.Detail, "not known") {
				t.Fatalf("content: %+v", a)
			}
		case "dex_holders", "dex_security", "price_performance":
			if a.Allowed == nil || *a.Allowed || a.Credits != 0 || a.ErrorCode == nil || *a.ErrorCode != 1006 {
				t.Fatalf("%s: %+v", a.Endpoint, a)
			}
		}
	}
	// the answered calls are counted under the probe at what they cost:
	// fear and greed 1, categories 3 (reserved at 1, settled to the answer)
	jobs, _ := ReadJobs(ctx, pool)
	if len(jobs) != 1 || jobs[0].Job != JobProbe || jobs[0].Credits != 4 {
		t.Fatalf("probe credits by job: %+v", jobs)
	}
	// once: a second pass asks nothing; a not known one waits ProbeRetry
	if n, _ := Probe(ctx, pool, c); n != 0 || rec.n() != len(Probes) {
		t.Fatalf("second probe asked %d", n)
	}
	exec(t, pool, `update cmc_endpoint_access set probed_at = now() - interval '8 days'`)
	if n, _ := Probe(ctx, pool, c); n != 1 {
		t.Fatalf("only the not known one is asked again: %d", n)
	}
}

// The daily pass: due once a slot, the latest quotes (Essential) of every
// matched coin, then the regime with CoinMarketCap's fear and greed when
// allowed, and the categories when allowed; a second pass the same day asks
// nothing.
func TestDailyPass(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanContext(t, pool)
	t.Cleanup(func() { cleanContext(t, pool) })
	exec(t, pool, `delete from subject_tokens where cmc_id is not null`)
	matched(t, pool, 101, "watchlist")
	matched(t, pool, 102, "scouted")
	var mu sync.Mutex
	paths := map[string]int{}
	c, _ := pgClient(t, pool, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/v3/cryptocurrency/quotes/latest":
			w.Write(fixture(t, "quotes_full.json"))
		case "/v1/global-metrics/quotes/latest":
			w.Write(fixture(t, "global.json"))
		case "/v3/fear-and-greed/latest":
			w.Write(fixture(t, "fear_greed.json"))
		case "/v1/cryptocurrency/categories":
			w.Write(fixture(t, "categories.json"))
		default:
			w.WriteHeader(http.StatusForbidden)
			w.Write(fixture(t, "refused.json"))
		}
	})
	yes := true
	_ = recordAccess(ctx, pool, "fear_greed", "/v3/fear-and-greed/latest", &yes, 200, 0, "", 1)
	_ = recordAccess(ctx, pool, "categories", "/v1/cryptocurrency/categories", &yes, 200, 0, "", 1)
	now := time.Now().UTC()
	res, err := DailyPass(ctx, pool, c, now)
	if err != nil || res.Quotes != 2 || !res.Regime || res.Categories != 2 {
		t.Fatalf("daily: %+v %v", res, err)
	}
	var circ *float64
	var note *string
	day := DailySlot(now).Format("2006-01-02")
	if err := pool.QueryRow(ctx, `select circulating_supply::float8, supply_note from cmc_quote_daily where cmc_id = 102 and day = $1::date`, day).Scan(&circ, &note); err != nil {
		t.Fatal(err)
	}
	if circ != nil || note == nil || !strings.Contains(*note, "not verified") {
		t.Fatalf("an unverified supply is null with its reason, never 0: %v %v", circ, note)
	}
	var fg int
	var btc float64
	if err := pool.QueryRow(ctx, `select fear_greed, btc_dominance::float8 from cmc_regime_daily where day = $1::date`, day).Scan(&fg, &btc); err != nil || fg != 38 || btc != 58.21 {
		t.Fatalf("regime: %d %v %v", fg, btc, err)
	}
	if _, err := DailyPass(ctx, pool, c, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if paths["/v3/cryptocurrency/quotes/latest"] != 1 || paths["/v1/global-metrics/quotes/latest"] != 1 || paths["/v1/cryptocurrency/categories"] != 1 {
		t.Fatalf("asked again the same day: %v", paths)
	}
	jobs, _ := ReadJobs(ctx, pool)
	by := map[string]int{}
	for _, j := range jobs {
		by[j.Job] = j.Credits
	}
	if by[JobDaily] != 1 || by[JobRegime] != 2 || by[JobCategories] != 3 {
		t.Fatalf("credits by job: %v", by)
	}
	// the stored view
	v, err := ReadSubject(ctx, pool, matched(t, pool, 101, "watchlist"))
	if err != nil || v.Quote == nil || f(v.Quote.Price) != 0.0042 || v.HistoryDays != 1 || v.Regime == nil || v.Profile != nil {
		t.Fatalf("view: %+v %v", v, err)
	}
}

// The backfill: held and watchlist coins only, once each, at most
// BackfillPerDay credits a UTC day however often the loop runs; the
// history never overwrites a fuller latest quote; a refusal as not on the
// plan stops it.
func TestBackfillPacing(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanContext(t, pool)
	t.Cleanup(func() { cleanContext(t, pool) })
	exec(t, pool, `delete from subject_tokens where cmc_id is not null`)
	for i := 0; i < 15; i++ {
		matched(t, pool, 200+i, []string{"watchlist", "position"}[i%2])
	}
	matched(t, pool, 999, "scouted") // neither held nor on a watchlist
	c, rec := pgClient(t, pool, func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		body := strings.ReplaceAll(string(fixture(t, "historical.json")), `"101"`, `"`+id+`"`)
		w.Write([]byte(body))
	})
	now := time.Now().UTC()
	// a latest quote already held for one of the days: kept
	exec(t, pool, `insert into cmc_quote_daily (cmc_id, day, source, price) values (200, '2026-10-18', 'latest', 1.23)`)
	total := 0
	for pass := 0; pass < 4; pass++ { // the resolver loop runs four times a day
		n, err := BackfillPass(ctx, pool, c, now)
		if err != nil {
			t.Fatal(err)
		}
		total += n
	}
	if total != BackfillPerDay/BackfillCost || rec.n() != total {
		t.Fatalf("a day's backfill: %d coins, %d calls", total, rec.n())
	}
	spent, _ := jobToday(ctx, pool, JobBackfill)
	if spent > BackfillPerDay {
		t.Fatalf("spent %d of %d", spent, BackfillPerDay)
	}
	for _, q := range rec.calls {
		if q.URL.Query().Get("id") == "999" {
			t.Fatal("a coin neither held nor watched was backfilled")
		}
	}
	var price float64
	var src string
	if err := pool.QueryRow(ctx, `select price::float8, source from cmc_quote_daily where cmc_id = 200 and day = '2026-10-18'`).Scan(&price, &src); err != nil || price != 1.23 || src != "latest" {
		t.Fatalf("the history replaced a latest quote: %v %s %v", price, src, err)
	}
	// the next day takes the next share; completed coins are never asked again
	exec(t, pool, `update cmc_credit_jobs set day = day - 1`)
	n, _ := BackfillPass(ctx, pool, c, now)
	if n != 3 {
		t.Fatalf("day two: %d", n)
	}
	exec(t, pool, `update cmc_credit_jobs set day = day - 1`)
	if n, _ := BackfillPass(ctx, pool, c, now); n != 0 {
		t.Fatalf("all done, yet %d", n)
	}
	// a refusal as not on the plan stops it for good
	cleanContext(t, pool)
	cr, rec2 := pgClient(t, pool, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write(fixture(t, "refused.json"))
	})
	if n, _ := BackfillPass(ctx, pool, cr, now); n != 0 || rec2.n() != 1 {
		t.Fatalf("refused: %d coins, %d calls", n, rec2.n())
	}
	if n, _ := BackfillPass(ctx, pool, cr, now); n != 0 || rec2.n() != 1 {
		t.Fatal("asked again after a refusal")
	}
	acc, _ := ReadAccess(ctx, pool)
	if len(acc) != 1 || acc[0].Endpoint != HistoryEndpoint || acc[0].Allowed == nil || *acc[0].Allowed {
		t.Fatalf("history access: %+v", acc)
	}
}

// The weekly profile pass stores what Info read, and the stored view gives
// links one per kind and the claims note.
func TestInfoPassAndView(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanContext(t, pool)
	t.Cleanup(func() { cleanContext(t, pool) })
	exec(t, pool, `delete from subject_tokens where cmc_id is not null`)
	sid := matched(t, pool, 101, "watchlist")
	matched(t, pool, 102, "watchlist")
	c, rec := pgClient(t, pool, func(w http.ResponseWriter, r *http.Request) { w.Write(fixture(t, "info.json")) })
	n, err := InfoPass(ctx, pool, c)
	if err != nil || n != 2 {
		t.Fatalf("profiles: %d %v", n, err)
	}
	if n, _ := InfoPass(ctx, pool, c); n != 0 || rec.n() != 1 {
		t.Fatal("asked again within the week")
	}
	v, err := ReadSubject(ctx, pool, sid)
	if err != nil || v.Profile == nil {
		t.Fatalf("view: %v", err)
	}
	p := v.Profile
	if len(p.Links) != 5 || p.Links[0].Kind != "website" || len(p.Contracts) != 2 || p.Contracts[0].Chain != "arbitrum" ||
		!strings.Contains(p.Claims, "not verified") || v.Source != "coinmarketcap.com/currencies/coin-101" {
		t.Fatalf("profile: %+v", p)
	}
	if _, err := ReadSubject(ctx, pool, "00000000-0000-0000-0000-000000000000"); err != ErrNoSubject {
		t.Fatalf("missing subject: %v", err)
	}
}
