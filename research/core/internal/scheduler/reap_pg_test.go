package scheduler

import (
	"context"
	"testing"
)

// The reaper is for a worker that stopped responding while it held a job:
// its session fails with LostReason (not the old "worker lost (reaped)"),
// the job goes back with an attempt counted, and a session a restart
// interrupted (the worker put that job back itself) is left alone, as is a
// bundle whose job is running again.
func TestReapLabelsLostWorkers(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	var lostJob, lostRun, intRun, liveJob, liveBundle string
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status, started_at, worker, attempts)
		values ('scout', '{"name": "Reaped Coin"}', 'running', now() - interval '3 hours', 'gone-worker', 0) returning id::text`).Scan(&lostJob); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, started_at)
		values (gen_random_uuid(), $1, 'running', 'deepseek-flash', 'test', now() - interval '3 hours') returning id::text`, lostJob).Scan(&lostRun); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, started_at, finished_at, error)
		values (gen_random_uuid(), $1, 'interrupted', 'deepseek-flash', 'test', now() - interval '4 hours', now() - interval '3 hours',
		        'interrupted by a restart, picked up again') returning id::text`, lostJob).Scan(&intRun); err != nil {
		t.Fatal(err)
	}
	// a deep dive resumed after a restart: its bundle started hours ago, its job runs now
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status, started_at, worker)
		values ('research', '{"name": "Resumed Coin"}', 'running', now(), 'live-worker') returning id::text`).Scan(&liveJob); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into run_bundles (job_id, status, started_at, budget_usd)
		values ($1, 'running', now() - interval '3 hours', 1) returning id::text`, liveJob).Scan(&liveBundle); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from run_bundles where id = $1`, liveBundle)
		_, _ = pool.Exec(ctx, `delete from runs where job_id = any($1::uuid[])`, []string{lostJob, liveJob})
		_, _ = pool.Exec(ctx, `delete from events where entity_id = any($1)`, []string{lostJob, liveJob})
		_, _ = pool.Exec(ctx, `delete from jobs where id = any($1::uuid[])`, []string{lostJob, liveJob})
	})

	runs, jobs := ReapOnce(ctx, pool, 60)
	if runs < 1 || jobs < 1 {
		t.Fatalf("reaped %d runs, %d jobs; want at least one of each", runs, jobs)
	}
	var status, errText string
	if err := pool.QueryRow(ctx, `select status, coalesce(error, '') from runs where id = $1`, lostRun).Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || errText != LostReason {
		t.Fatalf("lost run %s %q, want failed %q", status, errText, LostReason)
	}
	var attempts int
	if err := pool.QueryRow(ctx, `select status, coalesce(error, ''), attempts from jobs where id = $1`, lostJob).Scan(&status, &errText, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "queued" || errText != LostReason || attempts != 1 {
		t.Fatalf("lost job %s %q attempts %d, want queued %q 1", status, errText, attempts, LostReason)
	}
	if err := pool.QueryRow(ctx, `select status, coalesce(error, '') from runs where id = $1`, intRun).Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	if status != "interrupted" {
		t.Fatalf("an interrupted run became %s %q", status, errText)
	}
	if err := pool.QueryRow(ctx, `select status from run_bundles where id = $1`, liveBundle).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "running" {
		t.Fatalf("a resumed bundle whose job is running was reaped: %s", status)
	}
}

// The run status set is closed (migration 0031): a status the console has
// no word for is refused.
func TestRunStatusIsClosed(t *testing.T) {
	pool := gatePool(t)
	ctx := context.Background()
	var job string
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('scout', '{}', 'done') returning id::text`).Scan(&job); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from runs where job_id = $1`, job)
		_, _ = pool.Exec(ctx, `delete from jobs where id = $1`, job)
	})
	for _, st := range []string{"running", "done", "failed", "skipped", "interrupted"} {
		if _, err := pool.Exec(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, $2, 'x', 'test')`, job, st); err != nil {
			t.Fatalf("status %s refused: %v", st, err)
		}
	}
	if _, err := pool.Exec(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1, 'reaped', 'x', 'test')`, job); err == nil {
		t.Fatal("a run status outside the set was accepted")
	}
}
