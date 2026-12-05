package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0060 adds the lead agent's tables, runs twice to the same
// result (an operator's trust switch and cap survive the second run, the
// labels come back), refuses what the tables must not hold, adds the
// budget_lead row once without touching any other budget, and rolls back.
func TestMigration0060(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0060_lead_agent.sql")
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
	budgetsBefore := one(`select coalesce(string_agg(key || '=' || (value->>'usd'), ',' order by key), '') from settings where key like 'budget\_%' and key <> 'budget_lead'`)
	capBefore := one(`select coalesce((select daily_usd::text from budgets where id = 1), 'none')`)

	// every type starts propose only, with the never_auto ones marked
	if n := one(`select count(*)::text from lead_action_types where auto_accept`); n != "0" {
		t.Fatalf("%s types start trusted", n)
	}
	if got := one(`select string_agg(action_type, ',' order by action_type) from lead_action_types where never_auto`); got !=
		"idea_accept,paper_close_prompt,paper_open_prompt,signoff_approve,theme_adopt,theme_dismiss,thesis_accept,thesis_reject,watchlist_remove" {
		t.Fatalf("never_auto %s", got)
	}
	// an operator's switch and cap survive a second run; labels are restored
	must(`update lead_action_types set auto_accept = true, daily_cap = 7, label = 'x' where action_type = 'book_review'`)
	must(string(body))
	if got := one(`select auto_accept::text || ',' || daily_cap::text || ',' || label from lead_action_types where action_type = 'book_review'`); got != "true,7,Queue the book review" {
		t.Fatalf("after the second run %s", got)
	}
	must(`update lead_action_types set auto_accept = false, daily_cap = 1 where action_type = 'book_review'`)
	// a never_auto type can never be switched on, in the schema too
	if exec(`update lead_action_types set auto_accept = true where action_type = 'paper_close_prompt'`) == nil {
		t.Fatal("a close prompt was trusted")
	}
	// the budget row: once, at $0.15, and no other budget or the cap moved
	if got := one(`select (value->>'usd') from settings where key = 'budget_lead'`); got != "0.15" {
		t.Fatalf("budget_lead %s", got)
	}
	must(`update settings set value = jsonb_set(value, '{usd}', '0.4') where key = 'budget_lead'`)
	must(string(body))
	if got := one(`select (value->>'usd') from settings where key = 'budget_lead'`); got != "0.4" {
		t.Fatalf("a second run overwrote the operator's lead budget: %s", got)
	}
	must(`update settings set value = jsonb_set(value, '{usd}', '0.15') where key = 'budget_lead'`)
	if got := one(`select coalesce(string_agg(key || '=' || (value->>'usd'), ',' order by key), '') from settings where key like 'budget\_%' and key <> 'budget_lead'`); got != budgetsBefore {
		t.Fatalf("other budgets moved: %s to %s", budgetsBefore, got)
	}
	if got := one(`select coalesce((select daily_usd::text from budgets where id = 1), 'none')`); got != capBefore {
		t.Fatalf("the daily cap moved: %s to %s", capBefore, got)
	}
	if n := one(`select count(*)::text from settings where key = 'lead_enabled'`); n != "0" {
		t.Fatal("the migration switched the lead on or wrote its switch")
	}
	// the new kinds and the queued_by value
	must(`insert into notifications (kind, severity, title, dedupe_key) values ('lead_chain', 'needs_you', '[t]', 'lead_chain:test-0060')`)
	must(`delete from notifications where dedupe_key = 'lead_chain:test-0060'`)
	must(`insert into jobs (kind, subject, queued_by, status) values ('lead_plan', '{}', 'lead', 'cancelled')`)
	must(`delete from jobs where kind = 'lead_plan' and queued_by = 'lead' and status = 'cancelled'`)
	if exec(`insert into jobs (kind, subject, queued_by) values ('research', '{}', 'robot')`) == nil {
		t.Fatal("an unknown queued_by was stored")
	}
	// a proposal needs evidence and a reason; a chain kind is closed
	run := one(`insert into lead_runs (day, trigger, digest_hash, digest) values (current_date, 'replay', 'h', '{}') returning id::text`)
	chain := one(`insert into lead_chains (run_id, kind, title, reason, expires_at) values ($1, 'single', '[t]', '[r]', now() + interval '1 day') returning id::text`, run)
	if exec(`insert into lead_chains (run_id, kind, title, reason, expires_at) values ($1, 'tree', '[t]', '[r]', now())`, run) == nil {
		t.Fatal("an unknown chain kind was stored")
	}
	if exec(`insert into lead_proposals (chain_id, seq, action_type, reason, if_denied, evidence, expires_at) values ($1, 1, 'research', '[r]', '[d]', '[]', now())`, chain) == nil {
		t.Fatal("a proposal without evidence was stored")
	}
	if exec(`insert into lead_proposals (chain_id, seq, action_type, reason, if_denied, evidence, expires_at) values ($1, 1, 'budget_set', '[r]', '[d]', '[{"ref":"E1"}]', now())`, chain) == nil {
		t.Fatal("a proposal outside the allowlist was stored")
	}
	must(`insert into lead_proposals (chain_id, seq, action_type, reason, if_denied, evidence, expires_at) values ($1, 1, 'research', '[r]', '[d]', '[{"ref":"E1"}]', now())`, chain)
	must(`insert into lead_events (run_id, chain_id, kind, actor, reason) values ($1, $2, 'proposed', 'lead', '[r]')`, run, chain)
	if exec(`insert into lead_events (run_id, kind, actor) values ($1, 'proposed', 'robot')`, run) == nil {
		t.Fatal("an unknown actor was stored")
	}
	must(`delete from lead_runs where id = $1`, run)
	if n := one(`select count(*)::text from lead_chains where id = $1`, chain); n != "0" {
		t.Fatal("a chain outlived its run")
	}

	// the rollback in the file's header, then the migration again
	must(`drop table if exists lead_events, lead_watch, lead_proposals, lead_chains, lead_runs, lead_action_types`)
	must(`alter table workflow_runs drop column if exists inline_def`)
	must(string(body))
	if n := one(`select count(*)::text from lead_action_types`); n != "15" {
		t.Fatalf("%s types after the rollback and rerun", n)
	}
}
