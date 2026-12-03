package check

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

func testStore(t *testing.T) *store.Store {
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
	return store.New(pool)
}

func TestReplayedChecksBreachLargestPosition(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Demo(ctx, s, sc); err != nil { // idempotent
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 10, 5, 0, 0, time.UTC)
	r := &Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		AgentFor: func(context.Context, int64) string { return sc.Agent }, Window: time.Hour, BreachBudgetUSD: 1.5,
		Now: func() time.Time { return now }}

	var out Outcome
	for i := 0; i < 3; i++ {
		out, err = r.Run(ctx, team, "scheduled")
		if err != nil {
			t.Fatalf("check %d: %v", i+1, err)
		}
		now = now.Add(time.Hour)
	}
	if out.TotalUSD == nil {
		t.Fatal("no total")
	}
	states := map[string]string{}
	for _, l := range out.Lines {
		states[l.Metric] = l.State
		t.Logf("§%d %s %s: %s", l.Number, l.Metric, l.State, l.Sentence)
	}
	if states["largest_position_share"] != "breached" {
		t.Fatalf("largest position = %s, want breached", states["largest_position_share"])
	}
	if states["runway_months"] != "holding" {
		t.Fatalf("runway = %s, want holding", states["runway_months"])
	}
	if len(out.Breaches) != 1 {
		t.Fatalf("breaches = %v, want one new", out.Breaches)
	}
	// A fourth check does not open a second breach.
	out, err = r.Run(ctx, team, "scheduled")
	if err != nil || len(out.Breaches) != 0 {
		t.Fatalf("fourth check: %v %v", err, out.Breaches)
	}
	// The clause recovers: a looser limit holds at once and the breach closes.
	pol, _ := s.ActivePolicy(ctx, team.ID)
	var lines []store.NewLine
	for _, l := range pol.Lines {
		nl := store.NewLine{LineID: l.LineID, Metric: l.Metric, Params: l.Params, Op: l.Op, Threshold: l.Threshold, Unit: l.Unit,
			Sentence: l.Sentence, Severity: l.Severity, ConsecutiveChecks: l.ConsecutiveChecks, MinHours: l.MinHours}
		if l.Metric == "largest_position_share" {
			nl.Threshold = 0.60
		}
		lines = append(lines, nl)
	}
	tr, _ := s.TreasuryOf(ctx, team.ID)
	if _, err := s.SavePolicy(ctx, team.ID, tr.ID, pol.MonthlyBurnUSD, pol.StableMints, lines, "test"); err != nil {
		t.Fatal(err)
	}
	// The edited clause starts fresh (its limit changed), so mark it breached
	// as it was, to see the recovery close the breach.
	if _, err := s.Pool.Exec(ctx, `update mandate.policy_line set state = 'breached', trip_count = 3 where team_id = $1 and line_id = 'largest' and policy_id = (select id from mandate.policy where team_id = $1 and status = 'active')`, team.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `update mandate.breach set policy_line_id = (select id from mandate.policy_line where team_id = $1 and line_id = 'largest' and policy_id = (select id from mandate.policy where team_id = $1 and status = 'active')) where team_id = $1`, team.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if _, err := r.Run(ctx, team, "scheduled"); err != nil {
		t.Fatal(err)
	}
	var open int
	_ = s.Pool.QueryRow(ctx, `select count(*) from mandate.breach where team_id = $1 and closed_at is null`, team.ID).Scan(&open)
	if open != 0 {
		t.Fatalf("open breaches after recovery = %d, want 0", open)
	}

	// Watch paused: the check is skipped and says so.
	if err := s.SetSetting(ctx, team.ID, "pause_watch", true, "test"); err != nil {
		t.Fatal(err)
	}
	out, err = r.Run(ctx, team, "scheduled")
	if err != nil || out.Status != "skipped_paused" {
		t.Fatalf("paused check: %v %s", err, out.Status)
	}
}
