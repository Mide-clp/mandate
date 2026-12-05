package loops

import (
	"context"
	"errors"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func at(day, hh, mm int) time.Time { return time.Date(2026, 10, day, hh, mm, 0, 0, time.UTC) }

func TestPrevSlot(t *testing.T) {
	if got := PrevSlot(at(11, 0, 49), 0, 50); !got.Equal(at(10, 0, 50)) {
		t.Fatalf("before the slot: %v", got)
	}
	if got := PrevSlot(at(11, 0, 50), 0, 50); !got.Equal(at(11, 0, 50)) {
		t.Fatalf("at the slot: %v", got)
	}
	if got := PrevSlot(at(11, 23, 0), 21, 30); !got.Equal(at(11, 21, 30)) {
		t.Fatalf("after the slot: %v", got)
	}
}

func TestOverdue(t *testing.T) {
	cases := []struct {
		name  string
		last  time.Time
		known bool
		now   time.Time
		want  bool
	}{
		{"never ran", time.Time{}, false, at(11, 10, 0), true},
		{"ran after the last slot", at(11, 0, 51), true, at(11, 10, 0), false},
		{"core down over the slot", at(10, 0, 51), true, at(11, 10, 0), true},
		{"before today's slot, yesterday done", at(10, 0, 51), true, at(11, 0, 30), false},
		{"down two days", at(8, 0, 51), true, at(11, 0, 30), true},
		{"caught up at start, slot later today", at(11, 0, 30), true, at(11, 0, 50), true},
	}
	for _, c := range cases {
		if got := Overdue(c.last, c.known, c.now, 0, 50); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSuperviseRestartsAfterPanic(t *testing.T) {
	BackoffMin, BackoffMax = time.Millisecond, 2*time.Millisecond
	defer func() { BackoffMin, BackoffMax = 5*time.Second, 5*time.Minute }()
	var calls int32
	done := make(chan struct{})
	go func() {
		Supervise(context.Background(), "test", func(ctx context.Context) {
			if atomic.AddInt32(&calls, 1) < 3 {
				panic("boom")
			}
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("loop not restarted")
	}
	if calls != 3 {
		t.Fatalf("calls %d, want 3", calls)
	}
}

// OnRestart hears each restart with the panic in words (the core's
// notifications); a loop that returns normally is not a restart.
func TestOnRestartHearsEachRestart(t *testing.T) {
	BackoffMin, BackoffMax = time.Millisecond, 2*time.Millisecond
	heard := make(chan string, 4)
	OnRestart = func(name, why string) { heard <- name + ": " + why }
	defer func() { BackoffMin, BackoffMax, OnRestart = 5*time.Second, 5*time.Minute, nil }()
	var calls int32
	Supervise(context.Background(), "hook", func(ctx context.Context) {
		if atomic.AddInt32(&calls, 1) < 3 {
			panic("boom")
		}
	})
	for i := 0; i < 2; i++ {
		select {
		case got := <-heard:
			if got != "hook: boom" {
				t.Fatalf("heard %q", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("restart %d not heard", i+1)
		}
	}
	select {
	case got := <-heard:
		t.Fatalf("a normal return was heard as a restart: %q", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestCallTurnsPanicIntoError(t *testing.T) {
	err := Call("x", func() error { panic("bad row") })
	if err == nil || err.Error() != "panic: bad row" {
		t.Fatalf("err %v", err)
	}
	want := errors.New("plain")
	if err := Call("x", func() error { return want }); err != want {
		t.Fatalf("err %v", err)
	}
}

// TestDailyCatchesUpAtStart runs Daily against MANDATE_RESEARCH_TEST_DSN with a fake
// clock: a pass whose slot went by runs at start, once, and is recorded.
func TestDailyCatchesUpAtStart(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	name := "test.daily." + time.Now().Format("150405.000000")
	defer pool.Exec(context.Background(), `delete from loop_runs where name = $1`, name)

	// recorded two days ago: overdue
	Finished(ctx, pool, name, at(9, 0, 51), nil)
	clock := at(11, 10, 0)
	Now = func() time.Time { return clock }
	defer func() { Now = time.Now }()

	ran := make(chan time.Time, 4)
	go Daily(ctx, pool, name, 0, 50, nil, func(ctx context.Context, now time.Time) error {
		ran <- now
		return errors.New("source down")
	})
	select {
	case got := <-ran:
		if !got.Equal(clock) {
			t.Fatalf("ran with %v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("overdue pass did not run at start")
	}
	select {
	case <-ran:
		t.Fatal("ran twice for one slot")
	case <-time.After(1500 * time.Millisecond):
	}
	cancel()
	var ok bool
	var msg string
	var runs int64
	if err := pool.QueryRow(context.Background(), `select last_ok, last_error, runs from loop_runs where name = $1`, name).Scan(&ok, &msg, &runs); err != nil {
		t.Fatal(err)
	}
	if ok || msg != "source down" || runs != 2 {
		t.Fatalf("recorded ok=%v err=%q runs=%d", ok, msg, runs)
	}
	last, known := LastFinished(context.Background(), pool, name)
	if !known || !last.Equal(clock) {
		t.Fatalf("last finished %v %v", last, known)
	}
}
