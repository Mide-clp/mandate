package db

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0062 adds the questions and their proposals, runs twice to
// the same result, refuses what the tables must not hold, adds the
// budget_asks row once without touching any other budget or switching Asks
// on, carries every earlier notification kind, and rolls back.
func TestMigration0062(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0062_asset_ask.sql")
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
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	budgetsBefore := one(`select coalesce(string_agg(key || '=' || (value->>'usd'), ',' order by key), '') from settings where key like 'budget\_%' and key <> 'budget_asks'`)
	capBefore := one(`select coalesce((select daily_usd::text from budgets where id = 1), 'none')`)
	// other tests clear every budget row; the migration puts this one back
	must(`delete from settings where key = 'budget_asks'`)
	must(string(body))

	// the budget row: once, at $1.00, and a second run keeps the operator's figure
	if got := one(`select (value->>'usd') from settings where key = 'budget_asks'`); got != "1.00" && got != "1.0" && got != "1" {
		t.Fatalf("budget_asks %s", got)
	}
	must(`update settings set value = jsonb_set(value, '{usd}', '0.3') where key = 'budget_asks'`)
	audits := one(`select count(*)::text from settings_audit where key = 'budget_asks'`)
	must(string(body))
	if n := one(`select count(*)::text from settings_audit where key = 'budget_asks'`); n != audits {
		t.Fatalf("a second run audited the budget again: %s to %s", audits, n)
	}
	if got := one(`select (value->>'usd') from settings where key = 'budget_asks'`); got != "0.3" {
		t.Fatalf("a second run overwrote the operator's Asks budget: %s", got)
	}
	must(`update settings set value = jsonb_set(value, '{usd}', '1.00') where key = 'budget_asks'`)
	if got := one(`select coalesce(string_agg(key || '=' || (value->>'usd'), ',' order by key), '') from settings where key like 'budget\_%' and key <> 'budget_asks'`); got != budgetsBefore {
		t.Fatalf("other budgets moved: %s to %s", budgetsBefore, got)
	}
	if got := one(`select coalesce((select daily_usd::text from budgets where id = 1), 'none')`); got != capBefore {
		t.Fatalf("the daily cap moved: %s to %s", capBefore, got)
	}
	if n := one(`select count(*)::text from settings where key in ('asks_enabled', 'asks_cap_usd', 'asks_cap_fresh_usd')`); n != "0" {
		t.Fatal("the migration switched Asks on or wrote a cap")
	}

	// the new kind beside every earlier one
	def := one(`select pg_get_constraintdef(oid) from pg_constraint where conname = 'notifications_kind_check'`)
	for _, k := range []string{"asset_ask", "lead_chain", "theme_upside", "paper_buy_prompt", "auto_exit", "price_move"} {
		if !strings.Contains(def, "'"+k+"'") {
			t.Fatalf("notifications_kind_check lost %s", k)
		}
	}
	must(`insert into notifications (kind, severity, title, dedupe_key) values ('asset_ask', 'worth_knowing', '[t]', 'asset_ask:test-0062')`)
	must(`delete from notifications where dedupe_key = 'asset_ask:test-0062'`)
	if one(`select in_app::text || ',' || external::text from notification_prefs where kind = 'asset_ask'`) != "true,false" {
		t.Fatal("asset_ask must be in the app only")
	}

	// what the tables refuse
	a := one(`insert into subjects (kind, identifier, name, status) values ('coin', 'example-coin-0062', '[Example Coin]', 'candidate') returning id::text`)
	b := one(`insert into subjects (kind, identifier, name, status) values ('coin', 'example-beta-0062', '[Example Beta]', 'candidate') returning id::text`)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `delete from subjects where id = any($1::uuid[])`, []string{a, b}) })
	if exec(`insert into asset_asks (subject_id, question, cap_usd) values ($1, '   ', 0.1)`, a) == nil {
		t.Fatal("an empty question was stored")
	}
	if exec(`insert into asset_asks (subject_id, question, cap_usd) values ($1, $2, 0.1)`, a, strings.Repeat("q", 1001)) == nil {
		t.Fatal("a question over 1,000 characters was stored")
	}
	if exec(`insert into asset_asks (subject_id, compare_subject_id, question, cap_usd) values ($1, $1, 'q', 0.1)`, a) == nil {
		t.Fatal("an asset compared with itself was stored")
	}
	if exec(`insert into asset_asks (subject_id, question, cap_usd) values ($1, 'q', 0)`, a) == nil {
		t.Fatal("a question without a cap was stored")
	}
	ask := one(`insert into asset_asks (subject_id, compare_subject_id, question, cap_usd) values ($1, $2, '[Question]', 0.4) returning id::text`, a, b)
	if one(`select fresh::text || ',' || status from asset_asks where id = $1`, ask) != "true,queued" {
		t.Fatal("fresh research is on by default and a question starts queued")
	}
	if exec(`insert into asset_ask_proposals (ask_id, seq, action, title, reason) values ($1, 1, 'set_budget', '[t]', '[r]')`, ask) == nil {
		t.Fatal("a proposal outside the closed list was stored")
	}
	if exec(`insert into asset_ask_proposals (ask_id, seq, action, title, reason) values ($1, 6, 'watch', '[t]', '[r]')`, ask) == nil {
		t.Fatal("a sixth proposal was stored")
	}
	must(`insert into asset_ask_proposals (ask_id, seq, action, subject_id, title, reason) values ($1, 1, 'watch', $2, '[t]', '[r]')`, ask, a)
	if one(`select status from asset_ask_proposals where ask_id = $1`, ask) != "pending" {
		t.Fatal("a proposal must start pending")
	}
	must(`delete from subjects where id = $1`, b)
	if one(`select coalesce(compare_subject_id::text, 'none') from asset_asks where id = $1`, ask) != "none" {
		t.Fatal("a removed compare asset must leave the question")
	}
	must(`delete from asset_asks where id = $1`, ask)
	if n := one(`select count(*)::text from asset_ask_proposals where ask_id = $1`, ask); n != "0" {
		t.Fatal("a proposal outlived its question")
	}

	// the rollback in the file's header, then the migration again
	must(`drop table if exists asset_ask_proposals, asset_asks`)
	must(string(body))
	if n := one(`select count(*)::text from information_schema.tables where table_name in ('asset_asks', 'asset_ask_proposals')`); n != "2" {
		t.Fatalf("%s tables after the rollback and rerun", n)
	}
}
