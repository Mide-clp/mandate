package scheduler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A broken condition of a coin's daily note queues the coin's research
// again: only a coin with a report, only inside the trigger's limits, and
// not once Mandate reads the condition as holding again.
func TestNoteBreakTrigger(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	tag := strings.ReplaceAll(t.Name(), "/", "")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var enabled []string
	rows, _ := pool.Query(ctx, `select provider from provider_settings where enabled`)
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		enabled = append(enabled, p)
	}
	rows.Close()
	exec(`update provider_settings set enabled = (provider = 'deepseek')`)
	var wl string
	_ = pool.QueryRow(ctx, `select id::text from watchlists where owner = 'mandate'`).Scan(&wl)

	var ids []string
	// a watched coin; reportAgo "" leaves it with a research job and no report
	subject := func(name, reportAgo string) string {
		var id, job, run string
		if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', $1, $1, 'researched') returning id::text`, name+tag).Scan(&id); err != nil {
			t.Fatal(err)
		}
		exec(`insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, wl, id)
		ago := reportAgo
		if ago == "" {
			ago = "10 days"
		}
		if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status, subject_id, created_at) values ('research', '{}', 'done', $1, now() - $2::interval) returning id::text`, id, ago).Scan(&job); err != nil {
			t.Fatal(err)
		}
		if reportAgo != "" {
			_ = pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'done', 'recorded', 'test') returning id::text`, job).Scan(&run)
			exec(`insert into reports (subject_id, run_id, created_at) values ($1, $2, now() - $3::interval)`, id, run, reportAgo)
		}
		ids = append(ids, id)
		return id
	}
	t.Cleanup(func() {
		for _, id := range ids {
			_, _ = pool.Exec(ctx, `delete from rerearch_log where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from events where entity_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from note_breaks where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from reports where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from runs where job_id in (select id from jobs where subject_id = $1)`, id)
			_, _ = pool.Exec(ctx, `delete from jobs where subject_id = $1`, id)
			_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, id)
		}
		_, _ = pool.Exec(ctx, `delete from settings where key in ('rerearch_enabled', 'rerearch_daily_cap', 'rerearch_min_gap_hours', 'kept_subjects')`)
		_, _ = pool.Exec(ctx, `update provider_settings set enabled = (provider = any($1))`, enabled)
	})
	exec(`delete from rerearch_log where created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`)
	exec(`insert into settings (key, value) values ('rerearch_enabled', 'true'), ('rerearch_daily_cap', '2'), ('rerearch_min_gap_hours', '72')
		on conflict (key) do update set value = excluded.value`)

	now := time.Now().UTC()
	broke := subject("broke", "5 days")    // researched 5 days ago, a condition broke yesterday
	older := subject("older", "6 days")    // the same, broke two days ago: first in line
	third := subject("third", "7 days")    // a third, broke an hour ago: over the day's cap of 2
	recent := subject("recent", "5 hours") // researched 5 hours ago: inside the 72 hour gap
	never := subject("never", "")          // no report: a break never starts its first research
	before := subject("before", "1 day")   // broke before its last research
	healed := subject("healed", "5 days")  // broke, and holds again
	// only this test's coins count as kept, so rows other tests left in the
	// database take no place in the plan or the day's cap
	keptJSON, _ := json.Marshal(ids)
	exec(`insert into settings (key, value) values ('kept_subjects', $1::jsonb) on conflict (key) do update set value = excluded.value`, string(keptJSON))
	b := func(id string, cond int64, ago time.Duration) NoteBreak {
		return NoteBreak{SubjectID: id, ConditionID: cond, Sentence: "Holders stay above 1,000", Limit: "1,000", Reading: "640", BrokeAt: now.Add(-ago).Truncate(time.Microsecond)}
	}
	all := []NoteBreak{b(broke, 1, 24*time.Hour), b(older, 2, 48*time.Hour), b(third, 3, time.Hour), b(recent, 4, time.Hour),
		b(never, 5, time.Hour), b(before, 6, 48*time.Hour), b(healed, 7, 24*time.Hour),
		{SubjectID: "00000000-0000-0000-0000-000000000000", ConditionID: 8, Sentence: "A coin not held here", BrokeAt: now}}
	if n, err := SetNoteBreaks(ctx, pool, all); err != nil || n != 7 {
		t.Fatalf("first set: %d new, %v", n, err)
	}
	// the same set again adds nothing: a condition that stays broken is one break
	if n, err := SetNoteBreaks(ctx, pool, all); err != nil || n != 0 {
		t.Fatalf("same set again: %d new, %v", n, err)
	}
	// healed is no longer in the set: cleared
	if _, err := SetNoteBreaks(ctx, pool, all[:6]); err != nil {
		t.Fatal(err)
	}
	if _, err := SetNoteBreaks(ctx, pool, []NoteBreak{{SubjectID: broke}}); err != ErrNoteBreak {
		t.Fatalf("a break with no condition: %v", err)
	}

	mine := func(plan []RerearchDue) []RerearchDue {
		var out []RerearchDue
		for _, d := range plan {
			for _, id := range ids {
				if d.SubjectID == id {
					out = append(out, d)
				}
			}
		}
		return out
	}
	exec(`update settings set value = '50' where key = 'rerearch_daily_cap'`)
	plan, why, err := RerearchPlan(ctx, pool)
	if err != nil {
		t.Fatal(err, why)
	}
	got := mine(plan)
	if len(got) != 3 || got[0].SubjectID != older || got[1].SubjectID != broke || got[2].SubjectID != third {
		t.Fatalf("plan: want older, broke, third; got %+v", got)
	}
	if got[0].Reason != NoteConditionBroken || got[0].Detail["sentence"] != "Holders stay above 1,000" || got[0].Detail["reading"] != "640" || got[0].Detail["limit"] != "1,000" {
		t.Fatalf("reason and detail: %+v", got[0])
	}

	// the day's cap: two of the three are queued, oldest break first
	exec(`update settings set value = $1 where key = 'rerearch_daily_cap'`, "2")
	var used int
	_ = pool.QueryRow(ctx, `select count(*) from rerearch_log where created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`).Scan(&used)
	if used != 0 {
		t.Skipf("%d other cases were logged today; the cap cannot be checked here", used)
	}
	n, _, err := RerearchOnce(ctx, pool)
	if err != nil || n != 2 {
		t.Fatalf("queued %d, %v", n, err)
	}
	var kind, trigger, reason, sentence string
	if err := pool.QueryRow(ctx, `select j.kind, j.subject->>'trigger', l.reason, l.detail->>'sentence' from rerearch_log l join jobs j on j.id = l.job_id where l.subject_id = $1`, older).
		Scan(&kind, &trigger, &reason, &sentence); err != nil {
		t.Fatalf("the oldest break was not queued: %v", err)
	}
	if kind != "research" || trigger != "rerearch" || reason != NoteConditionBroken || sentence != "Holders stay above 1,000" {
		t.Fatalf("%s %s %s %q", kind, trigger, reason, sentence)
	}
	var logged int
	_ = pool.QueryRow(ctx, `select count(*) from rerearch_log where subject_id = any($1)`, []string{third, recent, never, before, healed}).Scan(&logged)
	if logged != 0 {
		t.Fatalf("%d cases logged for coins that must wait or never start", logged)
	}
	if n, why, _ := RerearchOnce(ctx, pool); n != 0 || !strings.Contains(why, "limit of 2") {
		t.Fatalf("over the cap: %d %q", n, why)
	}
	// with room again: a queued coin is not queued twice, and the same
	// break, sent again, starts nothing new for a coin researched since
	exec(`update settings set value = '50' where key = 'rerearch_daily_cap'`)
	if _, err := SetNoteBreaks(ctx, pool, all[:6]); err != nil {
		t.Fatal(err)
	}
	plan, _, _ = RerearchPlan(ctx, pool)
	if got := mine(plan); len(got) != 1 || got[0].SubjectID != third {
		t.Fatalf("second plan: want third only; got %+v", got)
	}
	exec(`update jobs set status = 'done' where subject_id = $1`, older)
	plan, _, _ = RerearchPlan(ctx, pool)
	if got := mine(plan); len(got) != 1 || got[0].SubjectID != third {
		t.Fatalf("after the new research finished: want third only; got %+v", got)
	}
	// the kill switch stops it
	exec(`insert into settings (key, value) values ('kill_switch', 'true') on conflict (key) do update set value = excluded.value`)
	_, why, _ = RerearchPlan(ctx, pool)
	exec(`update settings set value = 'false' where key = 'kill_switch'`)
	if !strings.Contains(why, "kill switch") {
		t.Fatalf("under the kill switch: %q", why)
	}
}
