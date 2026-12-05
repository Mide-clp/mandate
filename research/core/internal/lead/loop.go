package lead

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/workflow"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Loop names in loop_runs.
const (
	DailyLoopName = "lead.daily"
	TickLoopName  = "lead.tick"
)

// Loop runs the daily reading at schedule_lead (22:30 UTC, after the
// portfolio review) while the lead is on, and every 20 seconds stores
// finished readings as chains, expires what was not decided in time, keeps
// running chains in step with their workflow runs, and once an hour grades
// accepted proposals. Blocks until ctx ends.
func Loop(ctx context.Context, pool *pgxpool.Pool) {
	eng, err := workflow.NewEngine(ctx, workflow.Deps{Store: workflow.NewPGStore(pool)})
	if err != nil {
		log.Printf("lead: not started: %v", err)
		return
	}
	loops.Go(ctx, DailyLoopName, func(ctx context.Context) {
		loops.DailyAt(ctx, pool, DailyLoopName, knobs.SlotOf(pool, "schedule_lead", 22, 30), nil,
			func(ctx context.Context, now time.Time) error {
				res, err := StartRun(ctx, pool, "daily", now.UTC())
				switch {
				case errors.Is(err, ErrOff), errors.Is(err, ErrHalted), errors.Is(err, ErrBudget), errors.Is(err, ErrRunning):
					log.Printf("lead: daily reading skipped: %v", err)
					return nil
				case err != nil:
					return err
				}
				log.Printf("lead: daily reading %s: %s", res.Status, res.Line)
				return nil
			})
	})
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	var scored time.Time
	for {
		now := time.Now().UTC()
		Tick(ctx, pool, eng, now)
		if now.Sub(scored) > time.Hour {
			if n, err := Score(ctx, pool, now); err != nil {
				log.Printf("lead: score: %v", err)
			} else if n > 0 {
				log.Printf("lead: graded %d outcome(s)", n)
			}
			scored = now
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick is one pass of the 20 second loop.
func Tick(ctx context.Context, pool *pgxpool.Pool, eng Engine, now time.Time) {
	ids, err := Ingest(ctx, pool, now)
	if err != nil {
		log.Printf("lead: ingest: %v", err)
	}
	if len(ids) > 0 {
		AutoAccept(ctx, pool, eng, ids, now)
	}
	if err := Sweep(ctx, pool, eng, now); err != nil {
		log.Printf("lead: sweep: %v", err)
	}
}
