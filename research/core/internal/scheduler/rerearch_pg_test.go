package scheduler

import (
	"context"
	"strings"
	"testing"
)

func TestRerearchTrigger(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	tag := strings.ReplaceAll(t.Name(), "/", "")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// the AI switches as they were, put back after
	var enabled []string
	rows, _ := pool.Query(ctx, `select provider from provider_settings where enabled`)
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		enabled = append(enabled, p)
	}
	rows.Close()
	exec(`update provider_settings set enabled = false`)
	var wl string
	_ = pool.QueryRow(ctx, `select id::text from watchlists where owner = 'mandate'`).Scan(&wl)

	type seeded struct{ id, job, run, thesis string }
	var all []seeded
	subject := func(name string, watched bool, reportAgo string) seeded {
		var s seeded
		if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', $1, $1, 'researched') returning id::text`, name+tag).Scan(&s.id); err != nil {
			t.Fatal(err)
		}
		if watched {
			exec(`insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, wl, s.id)
		}
		_ = pool.QueryRow(ctx, `insert into jobs (kind, subject, status, created_at) values ('stage', '{}', 'done', now() - interval '30 days') returning id::text`).Scan(&s.job)
		_ = pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, s.job).Scan(&s.run)
		exec(`insert into reports (subject_id, run_id, created_at) values ($1, $2, now() - $3::interval)`, s.id, s.run, reportAgo)
		if err := pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body) values ($1, 1, 'active', 'long', 6, 'h', 'b') returning id::text`, s.id).Scan(&s.thesis); err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
		return s
	}
	breached := subject("breached", true, "5 days")
	exec(`insert into thesis_event (thesis_id, predicate_id, kind, created_at) values ($1, 'p1', 'breach', now() - interval '1 day')`, breached.thesis)
	facts := subject("facts", true, "10 days")
	exec(`insert into fact_pack_runs (subject_id, fact_hash, trigger_hash, changed, built_at) values ($1, 'a', 'a', true, now() - interval '20 days'), ($1, 'b', 'b', true, now() - interval '1 hour')`, facts.id)
	stale := subject("stale", true, "1 hour") // the breach is older than the last case
	exec(`insert into thesis_event (thesis_id, predicate_id, kind, created_at) values ($1, 'p1', 'breach', now() - interval '1 day')`, stale.thesis)
	unwatched := subject("unwatched", false, "5 days")
	exec(`insert into thesis_event (thesis_id, predicate_id, kind, created_at) values ($1, 'p1', 'breach', now() - interval '1 day')`, unwatched.thesis)
	firstPack := subject("firstpack", true, "10 days") // a first pack is not a change
	exec(`insert into fact_pack_runs (subject_id, fact_hash, trigger_hash, changed, built_at) values ($1, 'a', 'a', true, now() - interval '1 hour')`, firstPack.id)
	// never researched: a breach does not start its first research
	never := subject("never", true, "5 days")
	exec(`delete from reports where subject_id = $1`, never.id)
	exec(`insert into thesis_event (thesis_id, predicate_id, kind, created_at) values ($1, 'p1', 'breach', now() - interval '1 day')`, never.thesis)

	t.Cleanup(func() {
		for _, s := range all {
			_, _ = pool.Exec(ctx, `delete from rerearch_log where subject_id = $1`, s.id)
			_, _ = pool.Exec(ctx, `delete from events where entity_id = $1`, s.id)
			_, _ = pool.Exec(ctx, `delete from thesis where id = $1`, s.thesis)
			_, _ = pool.Exec(ctx, `delete from fact_pack_runs where subject_id = $1`, s.id)
			_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, s.id)
			_, _ = pool.Exec(ctx, `delete from reports where subject_id = $1`, s.id)
			_, _ = pool.Exec(ctx, `delete from runs where id = $1`, s.run)
			_, _ = pool.Exec(ctx, `delete from jobs where subject_id = $1 or id = $2`, s.id, s.job)
			_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, s.id)
		}
		_, _ = pool.Exec(ctx, `delete from settings where key in ('rerearch_enabled', 'rerearch_daily_cap', 'kept_subjects')`)
		_, _ = pool.Exec(ctx, `update provider_settings set enabled = (provider = any($1))`, enabled)
	})

	if _, why, _ := RerearchPlan(ctx, pool); why != "off (rerearch_enabled)" {
		t.Fatalf("off by default: %q", why)
	}
	exec(`insert into settings (key, value) values ('rerearch_enabled', 'true') on conflict (key) do update set value = excluded.value`)
	if n, why, _ := RerearchOnce(ctx, pool); n != 0 || !strings.Contains(why, "AI service is off") {
		t.Fatalf("with every AI off: %d %q", n, why)
	}
	exec(`update provider_settings set enabled = true where provider = 'deepseek'`)
	plan, _, err := RerearchPlan(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range plan {
		got[d.SubjectID] = d.Reason
	}
	// only a breach on a coin researched before: changed facts alone, and a
	// coin never researched, start nothing
	if len(got) != 1 || got[breached.id] != "thesis_breach" {
		t.Fatalf("plan %+v", plan)
	}
	// a coin no user still has is not researched again
	exec(`insert into settings (key, value) values ('kept_subjects', $1::jsonb) on conflict (key) do update set value = excluded.value`, `["`+breached.id+`"]`)
	kept, _, err := RerearchPlan(ctx, pool)
	if err != nil || len(kept) != 1 || kept[0].SubjectID != breached.id {
		t.Fatalf("with only %s kept: %+v %v", breached.id, kept, err)
	}
	exec(`delete from settings where key = 'kept_subjects'`)
	exec(`insert into settings (key, value) values ('rerearch_daily_cap', '1') on conflict (key) do update set value = excluded.value`)
	n, _, err := RerearchOnce(ctx, pool)
	if err != nil || n != 1 {
		t.Fatalf("queued %d %v", n, err)
	}
	var kind, trigger, reason string
	if err := pool.QueryRow(ctx, `select j.kind, j.subject->>'trigger', l.reason from rerearch_log l join jobs j on j.id = l.job_id where l.subject_id = $1`, breached.id).
		Scan(&kind, &trigger, &reason); err != nil {
		t.Fatalf("the oldest trigger was not queued first: %v", err)
	}
	if kind != "research" || trigger != "rerearch" || reason != "thesis_breach" {
		t.Fatalf("%s %s %s", kind, trigger, reason)
	}
	var te int
	_ = pool.QueryRow(ctx, `select count(*) from thesis_event where thesis_id = $1 and kind = 'rerearch_queued'`, breached.thesis).Scan(&te)
	if te != 1 {
		t.Fatalf("thesis events %d", te)
	}
	if n, why, _ := RerearchOnce(ctx, pool); n != 0 || !strings.Contains(why, "limit of 1") {
		t.Fatalf("over the cap: %d %q", n, why)
	}
	// with room again, the queued coin is not queued twice (its job waits)
	exec(`update settings set value = '5' where key = 'rerearch_daily_cap'`)
	plan, _, _ = RerearchPlan(ctx, pool)
	if len(plan) != 0 {
		t.Fatalf("second plan %+v", plan)
	}
}
