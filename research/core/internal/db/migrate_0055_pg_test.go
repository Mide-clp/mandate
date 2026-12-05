package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0055 adds the CoinMarketCap context tables, runs twice to the
// same result (stored rows survive the second run), refuses what the tables
// must not hold, hands an open lock's condition on a retired reddit metric
// back to the fault check, and rolls back.
func TestMigration0055(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0055_cmc_context.sql")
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
	t.Cleanup(func() {
		_ = exec(`delete from cmc_quote_daily where cmc_id = 9101`)
		_ = exec(`delete from cmc_asset_info where cmc_id = 9101`)
		_ = exec(`delete from cmc_regime_daily where day = '2001-01-01'`)
	})
	must(`insert into cmc_asset_info (cmc_id, slug, tags) values (9101, 'coin-a', '[{"slug":"defi"}]')`)
	must(`insert into cmc_quote_daily (cmc_id, day, price, circulating_supply, supply_note) values (9101, '2026-10-20', 1.5, null, 'circulating: not verified')`)
	must(`insert into cmc_regime_daily (day, fear_greed) values ('2001-01-01', 40)`)
	must(string(body))
	var price float64
	if err := pool.QueryRow(ctx, `select price::float8 from cmc_quote_daily where cmc_id = 9101`).Scan(&price); err != nil || price != 1.5 {
		t.Fatalf("after the second run: %v %v", price, err)
	}
	if exec(`insert into cmc_quote_daily (cmc_id, day, source) values (9101, '2026-10-21', 'guess')`) == nil {
		t.Fatal("an unknown source was stored")
	}
	if exec(`insert into cmc_regime_daily (day, fear_greed) values ('2001-01-02', 140)`) == nil {
		t.Fatal("a fear and greed past 100 was stored")
	}
	if exec(`update cmc_asset_info set description = repeat('x', 601) where cmc_id = 9101`) == nil {
		t.Fatal("a description past 600 characters was stored")
	}
	if exec(`insert into cmc_quote_daily (cmc_id, day) values (9101, '2026-10-20')`) == nil {
		t.Fatal("two rows for one coin and day")
	}

	// an open lock's hard condition on a retired reddit metric goes back to
	// the fault check; one on another metric is left alone
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	pid := one(`insert into portfolios (name) values ('[Book 0055]') returning id::text`)
	subj := one(`insert into subjects (kind, identifier, name, status) values ('coin', 'coin-r', '[Coin R] ' || gen_random_uuid(), 'position') returning id::text`)
	thesis := one(`insert into thesis (subject_id, version, status, stance, horizon_months, headline, body) values ($1, 1, 'active', 'long', 6, '[h]', '[b]') returning id::text`, subj)
	lock := one(`insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, lock_reason) values ($1, $2, $3, 1, 'book', 'opened') returning id::text`, pid, subj, thesis)
	t.Cleanup(func() {
		_ = exec(`delete from trade_theses where portfolio_id::text = $1`, pid)
		_ = exec(`delete from thesis where id::text = $1`, thesis)
		_ = exec(`delete from subjects where id::text = $1`, subj)
		_ = exec(`delete from portfolios where id::text = $1`, pid)
	})
	must(`insert into trade_thesis_predicates (lock_id, predicate_id, kind, claim, spec, severity, state, fault_checked_at)
		values ($1, 'reddit', 'hard', 'Reddit stays busy', '{"metric":"social.reddit_active_48h","op":"lt","threshold":100}', 'watch', 'holding', now()),
		       ($1, 'price', 'hard', 'Price holds', '{"metric":"price.spot","op":"lt","threshold":1}', 'watch', 'holding', now())`, lock)
	must(string(body))
	var redditChecked, priceChecked bool
	if err := pool.QueryRow(ctx, `select bool_or(fault_checked_at is not null) filter (where predicate_id = 'reddit'),
			bool_or(fault_checked_at is not null) filter (where predicate_id = 'price')
		from trade_thesis_predicates where lock_id::text = $1`, lock).Scan(&redditChecked, &priceChecked); err != nil {
		t.Fatal(err)
	}
	if redditChecked || !priceChecked {
		t.Fatalf("reddit handed back %v, price left %v", !redditChecked, priceChecked)
	}

	// the rollback in the file's header, then the migration again
	must(`drop table if exists cmc_asset_info, cmc_quote_daily, cmc_regime_daily, cmc_category_daily,
		cmc_endpoint_access, cmc_backfill, cmc_credit_jobs`)
	must(string(body))
}
