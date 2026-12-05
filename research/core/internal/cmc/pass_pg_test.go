package cmc

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// The guard over api_calls: Optional calls stop at the reserve, Essential
// ones at the ceiling, a settle corrects the count, and the month's use
// from /v1/key/info counts when it is higher.
func TestPGGuard(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	exec(t, pool, `delete from api_calls where host = $1`, Host)
	exec(t, pool, `delete from cmc_key_usage`)
	t.Cleanup(func() {
		exec(t, pool, `delete from api_calls where host = $1`, Host)
		exec(t, pool, `delete from cmc_key_usage`)
	})
	g := PGGuard{Pool: pool}
	if ok, why, err := g.Take(ctx, Optional, 1); !ok || err != nil {
		t.Fatalf("first: %v %q %v", ok, why, err)
	}
	g.Settle(ctx, 1, 2)
	u, _ := ReadUsage(ctx, pool)
	if u.Today != 2 || u.Month != 2 {
		t.Fatalf("after settle: %+v", u)
	}
	exec(t, pool, `update api_calls set calls = $2 where host = $1`, Host, DailyCeiling-DailyReserve)
	if ok, why, _ := g.Take(ctx, Optional, 1); ok || why == "" {
		t.Fatal("optional past the reserve")
	}
	if ok, _, _ := g.Take(ctx, Essential, 1); !ok {
		t.Fatal("essential within the ceiling")
	}
	exec(t, pool, `update api_calls set calls = $2 where host = $1`, Host, DailyCeiling)
	if ok, _, _ := g.Take(ctx, Essential, 1); ok {
		t.Fatal("essential past the ceiling")
	}
	// the key used elsewhere: /v1/key/info says the month is nearly spent
	exec(t, pool, `update api_calls set calls = 0 where host = $1`, Host)
	if err := SaveKeyInfo(ctx, pool, &KeyInfo{MonthLimit: 15000, MinuteLimit: 50, DayUsed: 0, MonthUsed: 14000}); err != nil {
		t.Fatal(err)
	}
	u, _ = ReadUsage(ctx, pool)
	if u.Month != 14000 || u.MonthLimit != 15000 || u.KeyInfoAt == nil {
		t.Fatalf("key info counted: %+v", u)
	}
	if ok, _, _ := g.Take(ctx, Optional, 1); ok {
		t.Fatal("optional under the month's reserve")
	}
	if ok, _, _ := g.Take(ctx, Essential, 1); !ok {
		t.Fatal("essential above the month's floor")
	}
}

// The identity pass: the map is read once and stored, each due asset is
// matched locally, a ticker alone is refused, and an operator's choice is
// never touched. A second pass the same day reads no map.
func TestIdentityPass(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	exec(t, pool, `delete from api_calls where host = $1`, Host)
	exec(t, pool, `delete from cmc_map`)
	exec(t, pool, `delete from cmc_key_usage`)
	mapCalls := 0
	c, _, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/cryptocurrency/map":
			mapCalls++
			w.Write(fixture(t, "map.json"))
		case "/v1/key/info":
			w.Write(fixture(t, "key_info.json"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	c.Guard = PGGuard{Pool: pool}
	mk := func(kind, chain, ident, name, sym string) string {
		var id string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, symbol, status) values ($1, nullif($2, ''), $3, $4 || ' ' || gen_random_uuid(), $5, 'watchlist') returning id::text`,
			kind, chain, ident, name, sym).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	coin := mk("coin", "", "coin-c", "[Coin C]", "TWIN")
	twin := mk("coin", "", "TWIN", "[Unknown]", "TWIN")
	token := mk("token", "solana", fakeMint, "[Token E]", "XYZ")
	chosen := mk("coin", "", "coin-a", "[Coin A]", "CNA")
	ids := []string{coin, twin, token, chosen}
	t.Cleanup(func() {
		exec(t, pool, `delete from subject_tokens where subject_id = any($1::uuid[])`, ids)
		exec(t, pool, `delete from subjects where id = any($1::uuid[])`, ids)
		exec(t, pool, `delete from api_calls where host = $1`, Host)
		exec(t, pool, `delete from cmc_map`)
		exec(t, pool, `delete from cmc_key_usage`)
	})
	// only these four are due
	exec(t, pool, `update subject_tokens set cmc_checked_at = now() where subject_id <> all($1::uuid[])`, ids)
	for _, id := range ids {
		exec(t, pool, `insert into subject_tokens (subject_id, source, coingecko_id) values ($1, 'coingecko', nullif($2, ''))`, id,
			map[string]string{coin: "coin-c", chosen: "coin-a"}[id])
	}
	exec(t, pool, `update subject_tokens set cmc_id = 999, cmc_slug = 'my-choice', cmc_source = 'operator', source = 'operator' where subject_id = $1`, chosen)

	n, err := IdentityPass(ctx, pool, c, 50)
	if err != nil || n != 2 {
		t.Fatalf("pass: %d %v", n, err)
	}
	var rows int
	_ = pool.QueryRow(ctx, `select count(*) from cmc_map`).Scan(&rows)
	if rows != 5 || mapCalls != 1 { // the row with a bad slug is not stored
		t.Fatalf("map rows %d, calls %d", rows, mapCalls)
	}
	read := func(id string) (cmcID *int, slug, src, note *string) {
		if err := pool.QueryRow(ctx, `select cmc_id, cmc_slug, cmc_source, cmc_note from subject_tokens where subject_id = $1`, id).Scan(&cmcID, &slug, &src, &note); err != nil {
			t.Fatal(err)
		}
		return
	}
	if id, slug, src, _ := read(coin); id == nil || *id != 103 || *slug != "coin-c" || *src != "map" {
		t.Fatalf("coin: %v %v %v", id, slug, src)
	}
	if id, _, _, note := read(twin); id != nil || note == nil || *note == "" {
		t.Fatalf("a ticker alone: %v %v", id, note)
	}
	if id, slug, _, _ := read(token); id == nil || *id != 103 || *slug != "coin-c" {
		t.Fatalf("token by mint: %v %v", id, slug)
	}
	if id, slug, src, _ := read(chosen); *id != 999 || *slug != "my-choice" || *src != "operator" {
		t.Fatalf("the operator's choice changed: %v %v %v", *id, *slug, *src)
	}
	var credits int
	_ = pool.QueryRow(ctx, `select coalesce(sum(calls), 0) from api_calls where host = $1`, Host).Scan(&credits)
	if credits != 1 {
		t.Fatalf("credits %d, want 1 for the map", credits)
	}
	// again: no map call, nothing due but the unmatched (after a day)
	if n, err := IdentityPass(ctx, pool, c, 50); err != nil || n != 0 || mapCalls != 1 {
		t.Fatalf("second pass: %d %v, map calls %d", n, err, mapCalls)
	}
	// a match is due again after the resolver changes the CoinGecko id
	exec(t, pool, `update subject_tokens set cmc_checked_at = null where subject_id = $1`, coin)
	exec(t, pool, `delete from cmc_map where id = 103`)
	if _, err := IdentityPass(ctx, pool, c, 50); err != nil {
		t.Fatal(err)
	}
	if id, _, _, note := read(coin); id != nil || note == nil {
		t.Fatalf("a coin gone from the map is unmatched: %v", id)
	}
}
