package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

func pausePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := gatePool(t)
	ctx := context.Background()
	reset := func() {
		_, _ = pool.Exec(ctx, `delete from settings where key like 'pause\_%' or key in ('deep_dive_signoff', 'kill_switch', 'feeds_enabled')`)
	}
	reset()
	t.Cleanup(reset)
	return pool
}

// run runs a loop for a few of its ticks.
func run(loop func(ctx context.Context)) { runFor(250*time.Millisecond, loop) }

// runFor runs a loop for d: the scorer takes the oldest 20 unscored reports
// first, and other tests leave theirs, so it needs longer than a claim.
func runFor(d time.Duration, loop func(ctx context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	loop(ctx)
}

// The safety check loop claims nothing while Safety check or everything is
// paused; Find new (feeds_enabled) does not hold it.
func TestGateLoopHonoursItsPause(t *testing.T) {
	pool := pausePool(t)
	ctx := context.Background()
	tag := time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status) values ('solana', $1, 'Paused', 'pause-test', 'token', 'new')
		returning id::text`, "PAUSE"+tag).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `update candidates set status = 'dropped' where id::text = $1`, cid) })
	status := func() string {
		var s string
		_ = pool.QueryRow(ctx, `select status from candidates where id::text = $1`, cid).Scan(&s)
		return s
	}
	for _, stage := range []string{"screen", controls.All} {
		if _, _, err := controls.Set(ctx, pool, stage, true, "you", ""); err != nil {
			t.Fatal(err)
		}
		run(func(ctx context.Context) { Gate(ctx, pool, nil, 20*time.Millisecond) })
		if s := status(); s != "new" {
			t.Fatalf("%s paused: the gate claimed the find (%s)", stage, s)
		}
		if _, _, err := controls.Set(ctx, pool, stage, false, "you", ""); err != nil {
			t.Fatal(err)
		}
	}
	// Find new off alone does not stop the safety check any more: it claims
	// (and with no services the find goes back to new with a retry time)
	if _, _, err := controls.Set(ctx, pool, "find", true, "you", ""); err != nil {
		t.Fatal(err)
	}
	if controls.Stopped(ctx, pool, "screen") {
		t.Fatal("Find new paused must not stop the safety check")
	}
}

// The scout loop queues no scout job while Scouting or everything is paused,
// and does once resumed.
func TestScoutLoopHonoursItsPause(t *testing.T) {
	pool := pausePool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `update candidates set status = 'dropped' where status = 'gated'`); err != nil {
		t.Fatal(err)
	}
	tag := time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status) values ('solana', $1, 'Gated', 'pause-test', 'token', 'gated')
		returning id::text`, "GATED"+tag).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `update candidates set status = 'dropped' where id::text = $1`, cid)
		_, _ = pool.Exec(ctx, `update jobs set status = 'cancelled' where status = 'queued' and subject->>'candidate_id' = $1`, cid)
	})
	scouts := func() int {
		var n int
		_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'scout' and subject->>'candidate_id' = $1`, cid).Scan(&n)
		return n
	}
	for _, stage := range []string{"scout", controls.All} {
		_, _, _ = controls.Set(ctx, pool, stage, true, "you", "")
		run(func(ctx context.Context) { Scout(ctx, pool, 20*time.Millisecond) })
		if scouts() != 0 {
			t.Fatalf("%s paused: a scout job was queued", stage)
		}
		_, _, _ = controls.Set(ctx, pool, stage, false, "you", "")
	}
	run(func(ctx context.Context) { Scout(ctx, pool, 20*time.Millisecond) })
	if scouts() != 1 {
		t.Fatalf("resumed: scout jobs %d, want 1", scouts())
	}
}

// The scout loop never queues research for a picked find, with sign-off on
// (the default) or off: a deep dive starts only when someone asks for it.
func TestScoutLoopNeverBackfillsResearch(t *testing.T) {
	pool := pausePool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `update candidates set status = 'dropped' where status = 'picked'`); err != nil {
		t.Fatal(err)
	}
	tag := time.Now().UTC().Format("150405.000000")
	var cid string
	if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, priority, scout, picked_at)
		values ('solana', $1, 'Stuck', 'pause-test', 'token', 'picked', 3, '{}', now()) returning id::text`, "STUCKS"+tag).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update provider_settings set enabled = (provider = 'deepseek')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `update provider_settings set enabled = true`)
		_, _ = pool.Exec(ctx, `update candidates set status = 'dropped' where id::text = $1`, cid)
		_, _ = pool.Exec(ctx, `update jobs set status = 'cancelled' where status = 'queued' and subject->>'candidate_id' = $1`, cid)
	})
	research := func() int {
		var n int
		_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'research' and subject->>'candidate_id' = $1`, cid).Scan(&n)
		return n
	}
	run(func(ctx context.Context) { Scout(ctx, pool, 20*time.Millisecond) })
	if research() != 0 {
		t.Fatal("sign-off on: research was backfilled without the operator")
	}
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('deep_dive_signoff', 'false')`); err != nil {
		t.Fatal(err)
	}
	run(func(ctx context.Context) { Scout(ctx, pool, 20*time.Millisecond) })
	if research() != 0 {
		t.Fatalf("sign-off off: research jobs %d, want 0", research())
	}
}

// The scorer leaves finished reports unscored while Verdict is paused.
func TestScorerHonoursVerdictPause(t *testing.T) {
	pool := pausePool(t)
	ctx := context.Background()
	var sid, jid, rid, report string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, name, status) values ('project', $1, 'researched') returning id::text`,
		"Verdict "+time.Now().UTC().Format("150405.000000")).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('research', '{}', 'done') returning id::text`).Scan(&jid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), $1, 'done', 'm', 'p', $2) returning id::text`, jid, sid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, direction, horizon_days, confidence) values ($1, $2, 'undervalued', 60, 0.6) returning id::text`, sid, rid).Scan(&report); err != nil {
		t.Fatal(err)
	}
	scored := func() bool {
		var ok bool
		_ = pool.QueryRow(ctx, `select score_total is not null from reports where id::text = $1`, report).Scan(&ok)
		return ok
	}
	_, _, _ = controls.Set(ctx, pool, "verdict", true, "you", "")
	run(func(ctx context.Context) { ScoreReports(ctx, pool, 20*time.Millisecond) })
	if scored() {
		t.Fatal("Verdict paused: the report was scored")
	}
	_, _, _ = controls.Set(ctx, pool, "verdict", false, "you", "")
	runFor(5*time.Second, func(ctx context.Context) { ScoreReports(ctx, pool, 20*time.Millisecond) })
	if !scored() {
		t.Fatal("Verdict resumed: the report is still unscored")
	}
}
