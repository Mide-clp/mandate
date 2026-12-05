package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0048 adds the CoinMarketCap columns and tables, runs twice to
// the same result (a stored match survives the second run), refuses a slug
// that could not be a link and a source it does not know, and rolls back.
func TestMigration0048(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0048_coinmarketcap.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	must := func(sql string, args ...any) {
		t.Helper()
		if err := exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var id string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', 'coin-a', '[Coin A] ' || gen_random_uuid(), 'watchlist') returning id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec(`delete from subject_tokens where subject_id = $1`, id)
		_ = exec(`delete from subjects where id = $1`, id)
	})
	must(`insert into subject_tokens (subject_id, source, coingecko_id) values ($1, 'coingecko', 'coin-a')`, id)
	must(string(body))
	must(`update subject_tokens set cmc_id = 101, cmc_slug = 'coin-a', cmc_source = 'map', price_misses = 2 where subject_id = $1`, id)
	must(`insert into cmc_map (id, name, symbol, slug) values (101, '[Coin A]', 'CNA', 'coin-a') on conflict (id) do nothing`)
	must(string(body))
	var slug string
	var misses int
	if err := pool.QueryRow(ctx, `select cmc_slug, price_misses from subject_tokens where subject_id = $1`, id).Scan(&slug, &misses); err != nil || slug != "coin-a" || misses != 2 {
		t.Fatalf("after the second run: %q %d %v", slug, misses, err)
	}
	if err := exec(`update subject_tokens set cmc_slug = 'Bad/Slug' where subject_id = $1`, id); err == nil {
		t.Fatal("a slug that is not a slug was stored")
	}
	if err := exec(`update subject_tokens set cmc_source = 'guess' where subject_id = $1`, id); err == nil {
		t.Fatal("an unknown cmc_source was stored")
	}
	if err := exec(`insert into cmc_key_usage (one) values (false)`); err == nil {
		t.Fatal("cmc_key_usage holds one row")
	}
	// the rollback in the file's header, then the migration again
	must(`drop table if exists cmc_key_usage, cmc_map`)
	must(`alter table subject_tokens drop column if exists cmc_id, drop column if exists cmc_slug,
		drop column if exists cmc_source, drop column if exists cmc_note, drop column if exists cmc_checked_at,
		drop column if exists price_misses, drop column if exists cmc_main_since, drop column if exists cmc_probe_at`)
	must(string(body))
	must(`delete from cmc_map where id = 101`)
}
