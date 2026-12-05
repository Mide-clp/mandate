package workflow

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// WeeklyWatchLoopName is the loop_runs row of the weekly watch schedule.
const WeeklyWatchLoopName = "workflow.weekly_watch"

// weekdays maps the knob's choice values to time.Weekday.
var weekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday,
	"thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday,
}

// PrevWeeklySlot is the most recent day at hh:mm UTC at or before now.
func PrevWeeklySlot(now time.Time, day time.Weekday, hh, mm int) time.Time {
	now = now.UTC()
	slot := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, time.UTC)
	back := (int(now.Weekday()) - int(day) + 7) % 7
	slot = slot.AddDate(0, 0, -back)
	if slot.After(now) {
		slot = slot.AddDate(0, 0, -7)
	}
	return slot
}

// WeeklyDue reports whether a weekly pass is owed: it never finished, or it
// last finished before the most recent slot. Like the daily passes, a slot
// that went by while the core was down (or before the knob was turned on)
// is made up once, not once per missed week.
func WeeklyDue(last time.Time, known bool, now time.Time, day time.Weekday, hh, mm int) bool {
	if !known {
		return true
	}
	return last.Before(PrevWeeklySlot(now, day, hh, mm))
}

// weeklySchedule is the knobs the loop reads each minute.
type weeklySchedule struct {
	enabled bool
	day     time.Weekday
	hh, mm  int
}

func readWeeklySchedule(ctx context.Context, q knobs.Querier) weeklySchedule {
	s := weeklySchedule{enabled: knobs.Bool(ctx, q, "weekly_watch_enabled"), day: time.Monday, hh: 7}
	if d, ok := weekdays[strings.ToLower(knobs.String(ctx, q, "weekly_watch_day"))]; ok {
		s.day = d
	}
	if hh, mm, ok := knobs.ClockOf(ctx, q, "weekly_watch_time"); ok {
		s.hh, s.mm = hh, mm
	}
	return s
}

// WeeklyWatch starts one weekly_watch run a week at the knobs'
// weekly_watch_day and weekly_watch_time (UTC), only while
// weekly_watch_enabled is true (it ships false). It skips a slot while the
// kill switch is on or while a weekly_watch run is still active, and records
// each pass in loop_runs. Blocks until ctx ends; start it with loops.Go.
func WeeklyWatch(ctx context.Context, pool *pgxpool.Pool, e *Engine) {
	for {
		if err := weeklyTick(ctx, pool, e, loops.Now()); err != nil && ctx.Err() == nil {
			log.Printf("workflow: weekly watch: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

func weeklyTick(ctx context.Context, pool *pgxpool.Pool, e *Engine, now time.Time) error {
	s := readWeeklySchedule(ctx, pool)
	if !s.enabled {
		return nil
	}
	last, known := loops.LastFinished(ctx, pool, WeeklyWatchLoopName)
	if !WeeklyDue(last, known, now, s.day, s.hh, s.mm) {
		return nil
	}
	return loops.Run(ctx, pool, WeeklyWatchLoopName, loops.Now, func() error {
		_, started, err := StartWeeklyWatch(ctx, e, killSwitchOn(ctx, pool))
		if err == nil && started != "" {
			log.Printf("workflow: weekly watch: %s", started)
		}
		return err
	})
}

// StartWeeklyWatch starts the weekly_watch run unless the kill switch is on
// or one is already active. It returns the run (when started) and what it
// did, in a sentence for the log.
func StartWeeklyWatch(ctx context.Context, e *Engine, killed bool) (Run, string, error) {
	if killed {
		return Run{}, "kill switch on; this week's watch skipped", nil
	}
	active, err := e.store.ActiveRuns(ctx)
	if err != nil {
		return Run{}, "", err
	}
	for _, r := range active {
		if r.Name == "weekly_watch" {
			return Run{}, "run " + r.ID + " is still active; this week's watch skipped", nil
		}
	}
	r, err := e.Start(ctx, "weekly_watch", StartRequest{})
	if err != nil {
		return Run{}, "", err
	}
	return r, "started run " + r.ID, nil
}

func killSwitchOn(ctx context.Context, pool *pgxpool.Pool) bool {
	var on bool
	// the kill switch or Pause everything (migration 0032)
	if err := pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)
		or coalesce((select (value->>'paused')::boolean from settings where key = 'pause_all'), false)`).Scan(&on); err != nil {
		return true // unreadable: do not spend
	}
	return on
}
