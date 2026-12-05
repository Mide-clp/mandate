// Package scheduler holds the periodic housekeeping the core runs: today only
// the reaper, which returns jobs whose worker died to the queue. Feed pollers
// and the retro job join it in later deep dives.
package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// LostReason is the error the reaper writes: the worker stopped responding
// while it held the job. A restart is not this: the worker puts its own job
// back in line on a graceful stop, and on start for one a previous instance
// left running ("interrupted by a restart, picked up again",
// worker/worker/shutdown.py), so what is left for the reaper is a worker
// that hung or vanished.
const LostReason = "lost: the worker stopped responding"

// Reap runs until ctx ends, calling ReapOnce every `every`.
func Reap(ctx context.Context, pool *pgxpool.Pool, wallSeconds int, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runs, jobs := ReapOnce(ctx, pool, wallSeconds)
			if runs+jobs > 0 {
				log.Printf("reaper: %d runs failed, %d jobs requeued or failed", runs, jobs)
			}
		}
	}
}

// ReapOnce is one pass. A job still "running" longer than the worker's
// wall-clock cap plus a margin has lost its worker; it goes back to the
// queue up to three attempts, and its run is marked failed with LostReason.
// It returns the runs and jobs it changed.
func ReapOnce(ctx context.Context, pool *pgxpool.Pool, wallSeconds int) (runs, jobs int64) {
	// never below the session limit set in Settings, so a long
	// session the operator allowed is not reaped mid-way
	wall := wallSeconds
	if k := knobs.Int(ctx, pool, "research_wall_seconds"); k > wall {
		wall = k
	}
	cutoff := time.Duration(wall+120) * time.Second
	// The worker writes each ledger row as its call returns, so a
	// reaped run's spend is already in cost_ledger; its cache follows.
	tag, err := pool.Exec(ctx, `update runs r set status = 'failed', finished_at = now(),
		error = $2, cost_usd = (select sum(l.cost_usd) from cost_ledger l where l.run_id = r.id)
		where status = 'running' and started_at < now() - $1::interval`, cutoff, LostReason)
	if err != nil {
		log.Printf("reaper: runs: %v", err)
	}
	tag2, err := pool.Exec(ctx, `update jobs set status = case when attempts < 2 then 'queued' else 'failed' end,
		attempts = attempts + 1, worker = null, error = $2
		where status = 'running' and started_at < now() - $1::interval`, cutoff, LostReason)
	if err != nil {
		log.Printf("reaper: jobs: %v", err)
	}
	// A bundle whose worker died keeps status running with no live runs.
	// A bundle resumed after a restart keeps its first started_at, so
	// one whose job is running (its worker is alive) is left alone.
	if _, err := pool.Exec(ctx, `update run_bundles b set status = 'failed', finished_at = now(), error = $2,
		cost_usd = (select sum(l.cost_usd) from cost_ledger l where l.bundle_id = b.id)
		where status = 'running' and started_at < now() - $1::interval
		  and not exists (select 1 from runs r where r.bundle_id = b.id and r.status = 'running')
		  and not exists (select 1 from jobs j where j.id = b.job_id and j.status = 'running')`, cutoff, LostReason); err != nil {
		log.Printf("reaper: bundles: %v", err)
	}
	return tag.RowsAffected(), tag2.RowsAffected()
}
