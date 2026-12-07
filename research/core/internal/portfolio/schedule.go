package portfolio

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Daily times (UTC) of the fact pack sweep and the thesis monitor pass. The
// legacy monitor ran at 21:30, shortly after the US close; packs build half
// an hour earlier so the pass reads fresh numbers from subject_facts.
const (
	FactsHour, FactsMinute     = 21, 0
	MonitorHour, MonitorMinute = 21, 30
)

// DueToday reports whether a daily slot at hh:mm has been reached today and
// was not already run today (last is the day it last ran, YYYY-MM-DD).
func DueToday(now time.Time, hh, mm int, last string) bool {
	now = now.UTC()
	day := now.Format("2006-01-02")
	if last == day {
		return false
	}
	return now.Hour()*60+now.Minute() >= hh*60+mm
}

// killSwitchOn is the kill switch or Pause everything (migration 0032):
// the nightly sweeps queue nothing while either is on.
func killSwitchOn(ctx context.Context, pool *pgxpool.Pool) bool {
	var on bool
	_ = pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)
		or coalesce((select (value->>'paused')::boolean from settings where key = 'pause_all'), false)`).Scan(&on)
	return on
}

// EnqueueFactPacks queues one fact_pack job per watched or held subject
// (and per theme proposed, adopted or weakening: its theme.* metrics),
// an asset only on Portfolio ideas left out (the review ranks those in code,
// and a daily pack each would grow the Portfolio jobs spend with the list),
// stalest first, capped by settings.fact_pack_daily_cap, skipping subjects
// that already have one queued or running.
func EnqueueFactPacks(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	tag, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id)
		select 'fact_pack', jsonb_build_object('subject_id', s.id::text, 'reason', 'daily'), 1, s.id
		from subjects s left join subject_facts f on f.subject_id = s.id
		where s.kind not in ('fx', 'cash') and (s.kind = 'theme' or ` + settings.Kept("s.id") + `)
		  and (s.status in ('watchlist', 'promoted', 'position')
		       or (s.kind = 'theme' and exists (select 1 from themes t where t.subject_id = s.id and t.status in ('proposed', 'active', 'weakening')))
		       or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open')
		       or exists (select 1 from watchlist_items w join watchlists l on l.id = w.watchlist_id
		                  where w.subject_id = s.id and l.purpose is distinct from 'portfolio_ideas'))
		  and not exists (select 1 from jobs j where j.kind = 'fact_pack' and j.subject_id = s.id and j.status in ('queued', 'running'))
		order by f.built_at nulls first
		limit coalesce((select (value #>> '{}')::int from settings where key = 'fact_pack_daily_cap'), 40)`)
	return int(tag.RowsAffected()), err
}

// EnqueueMonitorPass queues the daily predicate_check over every active
// thesis of a coin a user still has (settings.Kept; the worker skips the
// rest).
func EnqueueMonitorPass(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	b, _ := json.Marshal(map[string]any{"scope": "all", "reason": "daily pass"})
	tag, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority)
		select 'predicate_check', $1::jsonb, 1
		where exists (select 1 from thesis t where t.status = 'active' and `+settings.Kept("t.subject_id")+`)
		  and not exists (select 1 from jobs where kind = 'predicate_check' and status in ('queued', 'running') and subject_id is null)`, b)
	return tag.RowsAffected() > 0, err
}

// Loop names of the two daily passes in loop_runs.
const (
	FactsLoopName   = "portfolio.fact_packs"
	MonitorLoopName = "portfolio.monitor_pass"
)

// lastJob is the fallback "last run" for a database that predates loop_runs:
// when the newest scheduled job of this kind and reason was queued.
func lastJob(pool *pgxpool.Pool, kind, reason string) func(context.Context) (time.Time, bool) {
	return func(ctx context.Context) (time.Time, bool) {
		var t *time.Time
		if err := pool.QueryRow(ctx, `select max(created_at) from jobs where kind = $1 and subject->>'reason' = $2`, kind, reason).Scan(&t); err != nil || t == nil {
			return time.Time{}, false
		}
		return t.UTC(), true
	}
}

// FactPass is one daily fact pack sweep; the kill switch skips it.
func FactPass(ctx context.Context, pool *pgxpool.Pool) error {
	if killSwitchOn(ctx, pool) {
		logf("schedule: kill switch on, no data snapshots queued")
		return nil
	}
	n, err := EnqueueFactPacks(ctx, pool)
	if err != nil {
		logf("schedule: data snapshots: %v", err)
		return err
	}
	logf("schedule: %d data snapshot job(s) queued", n)
	return nil
}

// MonitorPass queues the daily thesis monitor pass; the kill switch skips it.
func MonitorPass(ctx context.Context, pool *pgxpool.Pool) error {
	if killSwitchOn(ctx, pool) {
		logf("schedule: kill switch on, no monitor pass queued")
		return nil
	}
	ok, err := EnqueueMonitorPass(ctx, pool)
	if err != nil {
		logf("schedule: monitor pass: %v", err)
		return err
	}
	if ok {
		logf("schedule: monitor pass queued")
	}
	return nil
}

// ScheduleLoop enqueues the daily fact packs (21:00 UTC) and the monitor
// pass (21:30 UTC), and at start either pass whose slot went by while the
// core was down (loop_runs, else the newest daily job). The daily portfolio
// review (22:00 UTC, review.go) runs beside them while its switch is on.
// The kill switch skips all three; prices and alerts are not research spend and keep running in
// their own loops. Blocks until ctx ends.
func ScheduleLoop(ctx context.Context, pool *pgxpool.Pool) {
	loops.Go(ctx, FactsLoopName, func(ctx context.Context) {
		loops.DailyAt(ctx, pool, FactsLoopName, knobs.SlotOf(pool, "schedule_fact_packs", FactsHour, FactsMinute), lastJob(pool, "fact_pack", "daily"),
			func(ctx context.Context, _ time.Time) error { return FactPass(ctx, pool) })
	})
	loops.Go(ctx, ReviewLoopName, func(ctx context.Context) { reviewLoop(ctx, pool) })
	loops.Go(ctx, MonitorLoopName, func(ctx context.Context) {
		loops.DailyAt(ctx, pool, MonitorLoopName, knobs.SlotOf(pool, "schedule_monitor", MonitorHour, MonitorMinute), lastJob(pool, "predicate_check", "daily pass"),
			func(ctx context.Context, _ time.Time) error { return MonitorPass(ctx, pool) })
	})
	<-ctx.Done()
}
