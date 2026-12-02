// Package loops keeps the core's background work alive and on schedule.
//
// Go runs a loop in a goroutine that survives a panic: the panic is logged
// with its stack and the loop starts again after a short backoff, so one bad
// row cannot stop the scheduler, the gate or the price poller. Safe does the
// same for one-off goroutines, without the restart.
//
// The loop_runs table (migration 0017) records when each scheduled pass last
// started and finished. A daily pass whose slot went by while the core was
// down is Overdue and runs at start instead of waiting for the next slot.
package loops

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is the part of a pgx pool these helpers use.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Backoff bounds the wait before a panicked loop starts again; the wait
// doubles on each consecutive panic. Variables so tests can shorten them.
var (
	BackoffMin = 5 * time.Second
	BackoffMax = 5 * time.Minute
)

// OnRestart, when set, hears every loop that panicked and is about to
// start again, with the panic in words; OnOverdue hears a daily pass that
// runs late because its slot went by while the core was down. The core
// points both at its in-app notifications (core/internal/notify/watch).
// Each is called in its own goroutine, so a slow listener never holds a
// loop.
var (
	OnRestart func(name, why string)
	OnOverdue func(name string, last time.Time)
)

// Go starts fn in its own goroutine. A panic inside fn is recovered, logged
// with its stack, and fn is started again after the backoff unless ctx has
// ended. When fn returns normally (its ctx ended) the goroutine exits.
func Go(ctx context.Context, name string, fn func(context.Context)) {
	go Supervise(ctx, name, fn)
}

// Supervise is Go without the goroutine: it blocks until fn returns
// normally or ctx ends.
func Supervise(ctx context.Context, name string, fn func(context.Context)) {
	wait := BackoffMin
	for {
		panicked, why := runRecovered(name, func() { fn(ctx) })
		if !panicked {
			return
		}
		log.Printf("loops: %s restarts in %s", name, wait)
		if f := OnRestart; f != nil && ctx.Err() == nil {
			go f(name, why)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait *= 2
		if wait > BackoffMax {
			wait = BackoffMax
		}
	}
}

// Safe runs fn in a goroutine with the panic recovered and logged, and no
// restart: for one-off background work such as a manual refresh.
func Safe(name string, fn func()) {
	go runRecovered(name, fn)
}

// runRecovered calls fn and reports whether it panicked, and with what.
func runRecovered(name string, fn func()) (panicked bool, why string) {
	defer func() {
		if r := recover(); r != nil {
			panicked, why = true, fmt.Sprint(r)
			log.Printf("loops: %s panicked: %v\n%s", name, r, debug.Stack())
		}
	}()
	fn()
	return false, ""
}

// Call runs fn, turning a panic into an error, so a scheduled pass that
// panics is still recorded as a failed run.
func Call(name string, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("loops: %s panicked: %v\n%s", name, r, debug.Stack())
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}

// PrevSlot is the most recent daily hh:mm UTC at or before now.
func PrevSlot(now time.Time, hh, mm int) time.Time {
	now = now.UTC()
	slot := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, time.UTC)
	if slot.After(now) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}

// Overdue reports whether a daily pass at hh:mm UTC is owed: it has never
// finished (known false), or it last finished before the most recent slot.
func Overdue(last time.Time, known bool, now time.Time, hh, mm int) bool {
	if !known {
		return true
	}
	return last.Before(PrevSlot(now, hh, mm))
}

// LastFinished reads when the named pass last finished. known is false when
// it has never finished or the table is missing.
func LastFinished(ctx context.Context, db DB, name string) (last time.Time, known bool) {
	var t *time.Time
	err := db.QueryRow(ctx, `select last_finished from loop_runs where name = $1`, name).Scan(&t)
	if err != nil || t == nil {
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("loops: %s: last run: %v", name, err)
		}
		return time.Time{}, false
	}
	return t.UTC(), true
}

// Started records the start of a pass.
func Started(ctx context.Context, db DB, name string, at time.Time) {
	if _, err := db.Exec(ctx, `insert into loop_runs (name, last_started, updated_at) values ($1, $2, now())
		on conflict (name) do update set last_started = excluded.last_started, updated_at = now()`, name, at.UTC()); err != nil {
		log.Printf("loops: %s: record start: %v", name, err)
	}
}

// Finished records the end of a pass and its outcome.
func Finished(ctx context.Context, db DB, name string, at time.Time, runErr error) {
	var msg *string
	if runErr != nil {
		s := runErr.Error()
		if len(s) > 500 {
			s = s[:500]
		}
		msg = &s
	}
	if _, err := db.Exec(ctx, `insert into loop_runs (name, last_finished, last_ok, last_error, runs, updated_at)
		values ($1, $2, $3, $4, 1, now())
		on conflict (name) do update set last_finished = excluded.last_finished, last_ok = excluded.last_ok,
			last_error = excluded.last_error, runs = loop_runs.runs + 1, updated_at = now()`,
		name, at.UTC(), runErr == nil, msg); err != nil {
		log.Printf("loops: %s: record finish: %v", name, err)
	}
}

// Run records the start, calls fn with panic recovery, and records the end.
// now is the clock (time.Now in production).
func Run(ctx context.Context, db DB, name string, now func() time.Time, fn func() error) error {
	Started(ctx, db, name, now())
	err := Call(name, fn)
	Finished(ctx, db, name, now(), err)
	return err
}

// Now is the clock the daily passes read; tests replace it.
var Now = time.Now

// MaxSleep caps one wait inside Daily, so a host that slept (the monotonic
// clock stops on macOS) still notices a slot within a minute of waking.
var MaxSleep = time.Minute

// Daily runs pass once per day at hh:mm UTC under the loop_runs row name,
// and at start when the most recent slot went by without a finished pass.
// fallback, when not nil, answers "when did this last run" for a database
// that predates loop_runs (from the jobs the pass leaves behind, say). A
// failed pass is recorded and not retried until the next slot. Blocks until
// ctx ends; start it with loops.Go.
func Daily(ctx context.Context, db DB, name string, hh, mm int,
	fallback func(context.Context) (time.Time, bool), pass func(ctx context.Context, now time.Time) error) {
	DailyAt(ctx, db, name, func(context.Context) (int, int, *time.Location) { return hh, mm, time.UTC }, fallback, pass)
}

// Slot answers the daily time and zone of a pass; DailyAt asks it on every
// check, so a time changed in Settings applies without a restart.
type Slot func(ctx context.Context) (hh, mm int, loc *time.Location)

// PrevSlotIn is the most recent daily hh:mm in loc at or before now.
func PrevSlotIn(now time.Time, hh, mm int, loc *time.Location) time.Time {
	t := now.In(loc)
	slot := time.Date(t.Year(), t.Month(), t.Day(), hh, mm, 0, 0, loc)
	if slot.After(t) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}

// OverdueIn is Overdue for a slot in loc.
func OverdueIn(last time.Time, known bool, now time.Time, hh, mm int, loc *time.Location) bool {
	if !known {
		return true
	}
	return last.Before(PrevSlotIn(now, hh, mm, loc))
}

// DailyAt is Daily with the slot read from slot on every check.
func DailyAt(ctx context.Context, db DB, name string, slot Slot,
	fallback func(context.Context) (time.Time, bool), pass func(ctx context.Context, now time.Time) error) {
	last, known := LastFinished(ctx, db, name)
	if !known && fallback != nil {
		last, known = fallback(ctx)
	}
	hh, mm, loc := slot(ctx)
	if OverdueIn(last, known, Now(), hh, mm, loc) {
		if known {
			log.Printf("loops: %s last finished %s, before the %02d:%02d %s slot; running now", name, last.Format(time.RFC3339), hh, mm, loc)
			if f := OnOverdue; f != nil {
				go f(name, last)
			}
		} else {
			log.Printf("loops: %s has no recorded run; running now", name)
		}
	}
	for {
		now := Now()
		hh, mm, loc = slot(ctx)
		if OverdueIn(last, known, now, hh, mm, loc) {
			_ = Run(ctx, db, name, Now, func() error { return pass(ctx, now) })
			last, known = Now(), true
		}
		wait := PrevSlotIn(now, hh, mm, loc).AddDate(0, 0, 1).Sub(Now())
		if wait > MaxSleep {
			wait = MaxSleep
		}
		if wait < time.Second {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
