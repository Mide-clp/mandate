package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// TestMigration0046 runs 0046 again over fixtures (it already ran in
// Migrate), twice: a hard condition on an open lock whose reading when it
// was written already broke its rule is marked faulty with the reason and
// kept for the rollback; a sound one, a soft one, a rule on a change and a
// released lock are left alone; the exit prompt, the "locked condition
// failed" row and the alert that rest only on the faulty condition are
// resolved and kept; the second run changes nothing; the rollback's
// updates put every row back. Placeholder assets only.
func TestMigration0046(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	body, err := migrations.ReadFile("migrations/0046_faulty_conditions.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return s
	}
	sid := one(`insert into subjects (kind, identifier, name, symbol, status) values ('coin', 'fixture-0046', '[Coin A]', 'CA', 'watchlist') returning id::text`)
	pid := one(`insert into portfolios (name) values ('[Book 0046]') returning id::text`)
	th := one(`insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
		values ($1, $2, 1, 'active', 'hold', 12, '[Coin A] claim', 'Body.') returning id::text`, sid, pid)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from notifications where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from trade_theses where portfolio_id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from thesis where subject_id = $1`, sid)
		_, _ = pool.Exec(ctx, `delete from portfolios where id = $1`, pid)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, sid)
	})
	open := one(`insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, lock_reason) values ($1, $2, $3, 1, 'book', 'opened') returning id::text`, pid, sid, th)
	gone := one(`insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, lock_reason, released_at, release_reason)
		values ($1, $2, $3, 1, 'book', 'opened', now(), 'position closed') returning id::text`, pid, sid, th)
	cond := func(lock, id, kind, sev, state, spec string) {
		exec(`insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity, state, trip_count, broken_at)
			values ($1, $2, $3, $4, '[a claim]', $5, $6, $7, case when $7 = 'broken' then 2 else 0 end, case when $7 = 'broken' then now() end)`,
			lock, id, th, kind, spec, sev, state)
	}
	// born under its floor, broken: the PUMP shape
	cond(open, "floor_at_freeze", "hard", "fatal", "broken", `{"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd", "value_at_freeze": 349670375.09}`)
	// born over its ceiling, tripping
	cond(open, "ceiling_at_freeze", "hard", "watch", "tripping", `{"metric": "supply.unlock_overhang_pct", "op": "gte", "threshold": 40, "value_at_freeze": 40}`)
	// sound, a change rule, a soft one, and the same breach on a released lock
	cond(open, "sound", "hard", "fatal", "holding", `{"metric": "price.spot", "op": "lt", "threshold": 2, "value_at_freeze": 3}`)
	cond(open, "change", "hard", "structural", "holding", `{"metric": "chain.tvl", "op": "pct_change_lt", "threshold": -20, "baseline": 100, "value_at_freeze": 50}`)
	cond(open, "soft_one", "soft", "fatal", "holding", `{"value_at_freeze": 1, "threshold": 2, "op": "lt"}`)
	cond(gone, "floor_at_freeze", "hard", "fatal", "broken", `{"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "value_at_freeze": 349670375.09}`)
	ev := one(`insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, 'floor_at_freeze', 'breach', '{}') returning id::text`, th)
	other := one(`insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, 'sound', 'trip', '{}') returning id::text`, th)
	note := func(kind, key, payload string) string {
		return one(`insert into notifications (kind, severity, title, body, subject_id, dedupe_key, payload) values ($1, 'needs_you', '[title]', '[body]', $2, $3, $4) returning id::text`,
			kind, sid, key, payload)
	}
	prompt := note("exit_prompt", "exit_prompt:"+open, `{}`)
	failed := note("thesis_broken", "thesis_broken:trade:"+open+":ceiling_at_freeze", `{}`)
	alert := note("thesis_broken", "alert:fixture-0046:event:"+ev, `{"event_id": `+ev+`}`)
	keep := note("thesis_broken", "alert:fixture-0046:event:"+other, `{"event_id": `+other+`}`)
	// a capped "more" row folds several alerts: left alone
	capped := one(`insert into notifications (kind, severity, title, body, subject_id, dedupe_key, group_key, payload)
		values ('thesis_broken', 'needs_you', '[title]', '[body]', $1, 'cap:thesis_broken:fixture-0046', 'cap:thesis_broken', $2) returning id::text`,
		sid, `{"event_id": `+ev+`}`)

	snapshot := func() map[string]string {
		rows, err := pool.Query(ctx, `select p.lock_id::text || '|' || p.predicate_id, p.state || '|' || coalesce(p.faulty_reason, '') || '|' || (p.broken_at is null)::text
			from trade_thesis_predicates p where p.lock_id = any($1::uuid[])`, []string{open, gone})
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		nrows, err := pool.Query(ctx, `select id::text, (resolved_at is not null)::text from notifications where subject_id = $1`, sid)
		if err != nil {
			t.Fatal(err)
		}
		defer nrows.Close()
		for nrows.Next() {
			var k, v string
			if err := nrows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out["note|"+k] = v
		}
		return out
	}
	before := snapshot()
	exec(string(body))
	first := snapshot()
	want := map[string]string{
		open + "|floor_at_freeze":   "faulty|Already below its floor when locked|true",
		open + "|ceiling_at_freeze": "faulty|Already above its ceiling when locked|true",
		open + "|sound":             "holding||true",
		open + "|change":            "holding||true",
		open + "|soft_one":          "holding||true",
		gone + "|floor_at_freeze":   "broken||false",
		"note|" + prompt:            "true",
		"note|" + failed:            "true",
		"note|" + alert:             "true",
		"note|" + keep:              "false",
		"note|" + capped:            "false",
	}
	for k, v := range want {
		if first[k] != v {
			t.Errorf("%s: got %q, want %q", k, first[k], v)
		}
	}
	var kept, resolved int
	_ = pool.QueryRow(ctx, `select count(*) from trade_condition_faults where lock_id = $1 and marked_by = 'migration 0046'`, open).Scan(&kept)
	_ = pool.QueryRow(ctx, `select count(*) from notification_resolves_0046 where notification_id = any($1::uuid[])`, []string{prompt, failed, alert, keep}).Scan(&resolved)
	if kept != 2 || resolved != 3 {
		t.Fatalf("rollback records: %d conditions, %d notifications", kept, resolved)
	}
	if one(`select old_state from trade_condition_faults f join trade_thesis_predicates p on p.id = f.condition_id where p.lock_id = $1 and p.predicate_id = 'floor_at_freeze'`, open) != "broken" {
		t.Fatal("the state before was not kept")
	}

	// the second run changes nothing
	exec(string(body))
	second := snapshot()
	for k, v := range first {
		if second[k] != v {
			t.Errorf("second run changed %s: %q to %q", k, v, second[k])
		}
	}

	// the rollback's updates put every row back as it was
	exec(`update trade_thesis_predicates p set state = f.old_state, broken_at = f.old_broken_at, faulty_reason = null, faulty_at = null
		from trade_condition_faults f where f.condition_id = p.id and f.lock_id = $1`, open)
	exec(`update notifications n set resolved_at = null from notification_resolves_0046 r
		where r.notification_id = n.id and n.resolved_at = r.resolved_at and n.subject_id = $1
		and not exists (select 1 from notifications o where o.dedupe_key = n.dedupe_key and o.id <> n.id and o.acted_at is null and o.resolved_at is null)`, sid)
	back := snapshot()
	for k, v := range before {
		if back[k] != v {
			t.Errorf("rollback: %s is %q, was %q", k, back[k], v)
		}
	}
	// and the migration marks them again
	exec(`delete from trade_condition_faults where lock_id = $1`, open)
	exec(`delete from notification_resolves_0046 where notification_id = any($1::uuid[])`, []string{prompt, failed, alert, keep})
	exec(string(body))
	again := snapshot()
	for k, v := range first {
		if again[k] != v {
			t.Errorf("after the rollback, a new run left %s at %q, want %q", k, again[k], v)
		}
	}
}
