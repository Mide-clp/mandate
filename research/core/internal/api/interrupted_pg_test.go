package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/scheduler"
)

// A restart is not a failure (worker/worker/shutdown.py, migration 0031):
// against a throwaway Postgres, a job a restart put back in line and its
// interrupted session are left out of Activity's failures and Home's
// failure count, say "Interrupted by a restart, picked up again" in the
// recent sessions, the queue groups and the queue page, while a session the
// reaper failed still counts, in its own words. Synthetic data; no worker
// runs.
func TestInterruptedIsNotAFailure(t *testing.T) {
	pool, _ := retrySrv(t)
	setKill(t, pool, false)
	dsOn(t, pool)
	ctx := context.Background()
	q := newQJobs(t, pool)
	job := q.add(t, "research", 2, 30, "", 0, "interrupted by a restart, picked up again")
	lost := q.add(t, "scout", 1, 120, "", 0, "")
	intRun := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, role, started_at, finished_at, error)
		values (gen_random_uuid(), $1, 'interrupted', 'deepseek-flash', 'test', 'project', now(), now(),
		        'interrupted by a restart, picked up again') returning id::text`, job)
	lostRun := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, started_at, finished_at, error)
		values (gen_random_uuid(), $1, 'failed', 'deepseek-flash', 'test', now() - interval '60 minutes', now() - interval '30 minutes',
		        $2) returning id::text`, lost, scheduler.LostReason)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from runs where id = any($1::uuid[])`, []string{intRun, lostRun})
	})
	// the recent list is the newest 40: started now, this one is among them

	b, err := (&Server{pool: pool}).buildActivity(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range b.Failures.Groups {
		if strings.Contains(strings.ToLower(g.Cause), "interrupted") || strings.Contains(g.Raw, "interrupted by a restart") {
			t.Fatalf("an interrupted session counted as a failure: %+v", g)
		}
	}
	var lostSeen bool
	for _, g := range b.Failures.Groups {
		if g.Source == "session" && g.Cause == "The worker stopped responding in the middle of the session" {
			lostSeen = true
			if !strings.HasSuffix(g.Sentence, "failed: the worker stopped responding in the middle of the session") {
				t.Fatalf("lost sentence %q", g.Sentence)
			}
		}
	}
	if !lostSeen {
		t.Fatalf("the reaped session is missing from the failures: %+v", b.Failures.Groups)
	}
	var recent *recentSession
	for i := range b.Recent {
		if b.Recent[i].RunID == intRun {
			recent = &b.Recent[i]
		}
	}
	if recent == nil || recent.Status != "interrupted" || recent.Cause != queue.InterruptedWords || recent.Fix == "" {
		t.Fatalf("recent interrupted session %+v", recent)
	}
	var group *queueGroup
	for i := range b.Queue.Groups {
		if b.Queue.Groups[i].State == "interrupted" {
			group = &b.Queue.Groups[i]
		}
	}
	if group == nil || !strings.HasSuffix(group.Sentence, ": interrupted by a restart, picked up again") || b.Queue.Interrupted < 1 {
		t.Fatalf("queue group %+v, interrupted %d", group, b.Queue.Interrupted)
	}

	// Home's pulse counts errors by verb: an interrupted job's row is not one
	hourErrors := func() int64 {
		var n int64
		if err := pool.QueryRow(ctx, `select count(*) from events where verb in ('errored', 'cooled_down') and ts >= date_trunc('hour', now())`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := hourErrors()
	if _, err := pool.Exec(ctx, `insert into events (topic, entity, entity_id, payload, actor, verb)
		values ('job.interrupted', 'job', $1, '{"kind": "research", "sessions": 1}', 'Scheduler', 'interrupted')`, job); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from events where entity_id = $1 and topic = 'job.interrupted'`, job)
	})
	srv := httptest.NewServer(New(pool, retryToken, t.TempDir()).Handler())
	t.Cleanup(srv.Close)
	code, pulse := call(t, srv, http.MethodGet, "/api/pulse?hours=1&days=1", nil)
	if code != http.StatusOK {
		t.Fatalf("pulse %d", code)
	}
	hours, _ := pulse["hours"].([]any)
	last, _ := hours[len(hours)-1].(map[string]any)
	if got, _ := last["errors"].(float64); int64(got) != before || hourErrors() != before {
		t.Fatalf("pulse errors %v, want %d: an interrupted job is not an error", last["errors"], before)
	}

	board := getBoard(t, pool)
	var row *queue.NextRow
	for i := range board.Next {
		if board.Next[i].ID == job {
			row = &board.Next[i]
		}
	}
	if row == nil || !row.Interrupted || row.WasWaiting != "Interrupted by a restart, picked up again. It keeps its place in line." || row.Cause != "" {
		t.Fatalf("queue row %+v", row)
	}
}
