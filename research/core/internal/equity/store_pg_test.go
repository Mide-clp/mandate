package equity

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/core/internal/quota"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The identity backfill and the filings endpoint against a throwaway
// Postgres (MANDATE_RESEARCH_TEST_DSN) and the fake EDGAR and FMP of equity_test.go.
// Every row is synthetic; nothing reaches sec.gov or FMP.

func pgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seedStock(t *testing.T, pool *pgxpool.Pool, ticker string, watched bool) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('stock', $1, $1, $1, 'candidate')
		returning id::text`, ticker).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if watched {
		var list string
		if err := pool.QueryRow(ctx, `insert into watchlists (owner, name) values ('user', $1) returning id::text`,
			fmt.Sprintf("Synthetic stocks %d", rand.Intn(1e9))).Scan(&list); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price) values ($1, $2, 10)`, list, id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from watchlist_items where subject_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `delete from subjects where id = $1`, id)
	})
	return id
}

func TestBackfillWritesIdentityForWatchedStocks(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	// a clean slate for the synthetic tickers this test uses
	_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id in (select id from subjects where kind = 'stock' and identifier in ('HLSX', 'QBFC', 'NOPE'))`)
	_, _ = pool.Exec(ctx, `delete from subjects where kind = 'stock' and identifier in ('HLSX', 'QBFC', 'NOPE')`)
	_, c := newFake(t)
	hl := seedStock(t, pool, "HLSX", true)
	qb := seedStock(t, pool, "QBFC", false) // not watched: left alone
	nope := seedStock(t, pool, "NOPE", true)
	res, err := Backfill(ctx, pool, c)
	if err != nil {
		t.Fatal(err)
	}
	if res.Resolved < 1 || len(res.Failed) < 1 || !strings.Contains(strings.Join(res.Failed, ";"), "NOPE") {
		t.Fatalf("backfill %+v", res)
	}
	var chain, name string
	var meta map[string]any
	if err := pool.QueryRow(ctx, `select coalesce(chain, ''), name, meta from subjects where id = $1`, hl).Scan(&chain, &name, &meta); err != nil {
		t.Fatal(err)
	}
	if chain != "XNAS" || name != "Harbor Lantern Systems Inc." || meta["cik"] != "1990001" || meta["exchange"] != "Nasdaq" ||
		meta["sector"] != "Technology" || meta["sic_description"] != "Computer Storage Devices" || meta["identity_at"] == nil {
		t.Fatalf("written %q %q %v", chain, name, meta)
	}
	var qchain string
	_ = pool.QueryRow(ctx, `select coalesce(chain, '') from subjects where id = $1`, qb).Scan(&qchain)
	if qchain != "" {
		t.Fatalf("an unwatched stock was resolved: %q", qchain)
	}
	var nmeta map[string]any
	_ = pool.QueryRow(ctx, `select meta from subjects where id = $1`, nope).Scan(&nmeta)
	if nmeta["cik"] != nil {
		t.Fatalf("an unknown ticker got a cik: %v", nmeta)
	}
	// a second pass has nothing to do for the resolved one
	again, _ := Backfill(ctx, pool, c)
	if again.Resolved != 0 {
		t.Fatalf("resolved twice: %+v", again)
	}
}

func TestFilingsEndpoint(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id in (select id from subjects where kind = 'stock' and identifier = 'HLSX')`)
	_, _ = pool.Exec(ctx, `delete from subjects where kind = 'stock' and identifier = 'HLSX'`)
	_, c := newFake(t)
	id := seedStock(t, pool, "HLSX", true)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/subjects/{id}/filings", func(w http.ResponseWriter, r *http.Request) { filingsHandler(w, r, pool, c) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/subjects/" + id + "/filings")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var v FilingsView
	_ = json.NewDecoder(resp.Body).Decode(&v)
	if resp.StatusCode != 200 || v.CIK != "1990001" || v.EdgarURL != "https://www.sec.gov/edgar/browse/?CIK=1990001" || len(v.Filings) != 4 ||
		v.Filings[0].Form != "8-K" || v.Error != "" || v.Sector != "Technology" || v.Exchange != "Nasdaq" || v.MIC != "XNAS" ||
		v.SICDescription != "Computer Storage Devices" || v.LegalName != "Harbor Lantern Systems Inc." {
		t.Fatalf("filings %d %+v", resp.StatusCode, v)
	}
	// resolving on the way wrote the identity
	var cik string
	_ = pool.QueryRow(ctx, `select coalesce(meta->>'cik', '') from subjects where id = $1`, id).Scan(&cik)
	if cik != "1990001" {
		t.Fatalf("cik not written: %q", cik)
	}
	var coin string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name) values ('coin', $1, 'Synthetic coin') returning id::text`,
		fmt.Sprintf("synthetic-%d", time.Now().UnixNano())).Scan(&coin); err != nil {
		t.Fatal(err)
	}
	r2, _ := http.Get(srv.URL + "/api/subjects/" + coin + "/filings")
	if r2.StatusCode != 400 {
		t.Fatalf("a coin's filings: %d", r2.StatusCode)
	}
}

// The shared FMP day: research takes calls up to its ceiling, the price
// loop stops lower, and a refused call is not counted.
func TestQuotaSharedDay(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	host := fmt.Sprintf("synthetic-%d.example", rand.Intn(1e9))
	for i := 1; i <= 3; i++ {
		ok, n, err := quota.Take(ctx, pool, host, 3)
		if err != nil || !ok || n != i {
			t.Fatalf("take %d: %v %d %v", i, ok, n, err)
		}
	}
	if ok, _, err := quota.Take(ctx, pool, host, 3); ok || err != nil {
		t.Fatalf("over the ceiling: %v %v", ok, err)
	}
	if quota.Used(ctx, pool, host) != 3 {
		t.Fatalf("used %d", quota.Used(ctx, pool, host))
	}
	// a caller with a higher ceiling still gets its calls on the same day
	if ok, n, _ := quota.Take(ctx, pool, host, 5); !ok || n != 4 {
		t.Fatalf("higher ceiling: %v %d", ok, n)
	}
	if quota.FMPPriceCeiling >= quota.FMPCeiling || quota.FMPCeiling >= quota.FMPDailyLimit {
		t.Fatal("the price loop must stop below research, and research below FMP's limit")
	}
	_, _ = pool.Exec(ctx, `delete from api_calls where host = $1`, host)
}
