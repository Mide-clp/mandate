package controls_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/controls"
	"github.com/mide-clp/longtail-platform/go/dbtest"
)

func TestPausesAndKillSwitch(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	alice, bob := controls.UserScope("FakeWalletA"), controls.UserScope("FakeWalletB")
	loop := controls.LoopScope("sampler")

	if s, _, err := controls.Stopped(ctx, pool, alice, loop); err != nil || s {
		t.Fatalf("fresh: %v %v", s, err)
	}
	if err := controls.Pause(ctx, pool, alice, alice, "on holiday"); err != nil {
		t.Fatal(err)
	}
	s, info, err := controls.Stopped(ctx, pool, alice, loop)
	if err != nil || !s || info.Scope != alice || info.Reason != "on holiday" {
		t.Fatalf("alice paused: %v %+v %v", s, info, err)
	}
	// The pause of one user never stops the work of a different user.
	if s, _, _ := controls.Stopped(ctx, pool, bob, loop); s {
		t.Fatal("bob stopped by alice's pause")
	}
	// The operator pauses a loop for all users.
	controls.Pause(ctx, pool, loop, "admin", "upstream outage")
	if s, info, _ := controls.Stopped(ctx, pool, bob, loop); !s || info.Scope != loop {
		t.Fatalf("loop pause: %+v", info)
	}
	if list, err := controls.Paused(ctx, pool, "user:"); err != nil || len(list) != 1 || list[0].Scope != alice {
		t.Fatalf("user list %+v %v", list, err)
	}
	controls.Resume(ctx, pool, loop)
	controls.Resume(ctx, pool, alice)
	if s, _, _ := controls.Stopped(ctx, pool, alice, loop); s {
		t.Fatal("still stopped after resume")
	}
	// The kill switch stops every scope, also when the call names no scope.
	controls.SetKill(ctx, pool, true)
	if s, info, _ := controls.Stopped(ctx, pool); !s || info.Scope != controls.KillScope {
		t.Fatalf("kill: %+v", info)
	}
	if err := controls.Pause(ctx, pool, "", "x", ""); err == nil {
		t.Fatal("empty scope accepted")
	}
}
