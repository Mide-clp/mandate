package station

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

// breached seeds the demo team and runs three replayed checks an hour
// apart, so §2 (largest position) is breached with one open breach.
func breached(t *testing.T) (*store.Store, store.Team) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 8, 5, 0, 0, time.UTC)
	r := &check.Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := r.Run(ctx, team, "scheduled"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
	}
	return s, team
}

func TestTickOpensOneRunWithPlans(t *testing.T) {
	s, team := breached(t)
	ctx := context.Background()
	st := &Station{Store: s}
	opened, err := st.Tick(ctx)
	if err != nil || len(opened) != 1 {
		t.Fatalf("tick: %v %v", opened, err)
	}
	run, err := s.Run(ctx, team.ID, opened[0])
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "queued" {
		t.Fatalf("status %s (waiting for %v), want queued under the default approval amount", run.Status, run.WaitingFor)
	}
	sess, _ := s.Sessions(ctx, team.ID, run.ID)
	if len(sess) != 4 {
		t.Fatalf("sessions = %d", len(sess))
	}
	plans, err := s.Plans(ctx, team.ID, run.ID)
	if err != nil || len(plans) == 0 {
		t.Fatalf("plans: %v %v", plans, err)
	}
	within := 0
	for _, p := range plans {
		if p.WithinCaps {
			within++
			if p.PoolShare > 0.0201 {
				t.Fatalf("plan %s takes %.3f of the pool, over the 2%% cap", p.Label, p.PoolShare)
			}
		}
	}
	if within == 0 {
		t.Fatal("no plan within the caps on the synthetic pool")
	}
	// A second tick opens nothing more.
	again, err := st.Tick(ctx)
	if err != nil || len(again) != 0 {
		t.Fatalf("second tick: %v %v", again, err)
	}
}

func TestApprovalGateAndPause(t *testing.T) {
	s, team := breached(t)
	ctx := context.Background()
	// Investigate paused: no run opens.
	if err := s.SetSetting(ctx, team.ID, "pause_investigate", true, "test"); err != nil {
		t.Fatal(err)
	}
	st := &Station{Store: s}
	if opened, err := st.Tick(ctx); err != nil || len(opened) != 0 {
		t.Fatalf("paused tick: %v %v", opened, err)
	}
	if err := s.SetSetting(ctx, team.ID, "pause_investigate", false, "test"); err != nil {
		t.Fatal(err)
	}
	// Approval at zero: every run waits for you.
	if err := s.SetSetting(ctx, team.ID, "approval", map[string]any{"on": true, "usd": 0}, "test"); err != nil {
		t.Fatal(err)
	}
	opened, err := st.Tick(ctx)
	if err != nil || len(opened) != 1 {
		t.Fatalf("tick: %v %v", opened, err)
	}
	run, _ := s.Run(ctx, team.ID, opened[0])
	if run.Status != "waiting" || run.WaitingFor == nil || *run.WaitingFor != "you" {
		t.Fatalf("run %s %v, want waiting for you", run.Status, run.WaitingFor)
	}
	if err := st.Approve(ctx, team.ID, run.ID, true, "test"); err != nil {
		t.Fatal(err)
	}
	run, _ = s.Run(ctx, team.ID, run.ID)
	if run.Status != "queued" {
		t.Fatalf("after approval: %s", run.Status)
	}
	if err := st.Approve(ctx, team.ID, run.ID, true, "test"); err == nil {
		t.Fatal("a second decision on a closed gate was accepted")
	}
}

// coin_insights sits above Mandate's CoinGecko plan: it answers that Mandate
// does not read news, with no facts, so the agent never claims a news finding.
func TestInsightsAnswerNoNews(t *testing.T) {
	s, team := breached(t)
	ctx := context.Background()
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	tools := &Tools{Store: s, CG: cg.New(func() string { return "" }, dir, s)}
	v, err := tools.vault(ctx, team.ID)
	if err != nil {
		t.Fatal(err)
	}
	for mint := range v.label {
		got, err := tools.Call(ctx, Scope{TeamID: team.ID}, "coin_insights", map[string]any{"mint": mint})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Facts) != 0 || !strings.Contains(got.Text, "Mandate does not read news") {
			t.Fatalf("coin_insights answered %+v", got)
		}
	}
}
