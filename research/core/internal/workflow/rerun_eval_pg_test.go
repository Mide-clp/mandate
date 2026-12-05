package workflow

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

func replayPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if pool.Config().ConnConfig.Database == "research" {
		t.Fatal("refusing to run against the database named research")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// replayMetrics is the shape worker/worker/evals.py writes.
func replayMetrics(direction []bool, excess []float64) []byte {
	var items []map[string]any
	for i := range direction {
		items = append(items, map[string]any{"slug": "case-" + string(rune('a'+i)), "status": "scored",
			"rows":              []map[string]any{{"component": "traction", "reliability": "primary", "supports": true}, {"component": "mispricing", "reliability": "secondary", "supports": direction[i]}},
			"excess_return_pct": excess[i], "brier": 0.2, "direction_correct": direction[i], "metrics": map[string]any{"cost_usd": 0.03}})
	}
	items = append(items, map[string]any{"slug": "stale", "status": "needs_recording"})
	b, _ := json.Marshal(map[string]any{"items": items})
	return b
}

func TestReplayEvalHook(t *testing.T) {
	pool := replayPool(t)
	ctx := context.Background()
	set := "replay-test-" + t.Name()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from eval_runs where set_tag = $1`, set)
		_, _ = pool.Exec(ctx, `delete from jobs where kind = 'eval_replay' and subject->>'set_tag' = $1`, set)
	})
	hook := ReplayEvalFrom(pool)
	p := Proposal{ID: "", Metric: "direction_accuracy", ExpectedDelta: 0.1, ChangeKind: "prompt", Scope: map[string]any{"set_tag": set}}

	r, err := hook(ctx, p, Run{})
	if err != nil || r.Verdict != VerdictReplayPending {
		t.Fatalf("no prompt hash: %+v %v", r, err)
	}
	p.Scope["prompt_hash"] = "cand00000000"
	r, err = hook(ctx, p, Run{})
	if err != nil || r.Verdict != VerdictReplayPending {
		t.Fatalf("no runs: %+v %v", r, err)
	}
	_, _ = hook(ctx, p, Run{}) // a second call queues nothing more
	var queued int
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'eval_replay' and status = 'queued' and subject->>'set_tag' = $1`, set).Scan(&queued)
	if queued != 1 {
		t.Fatalf("queued %d eval_replay job(s)", queued)
	}
	ins := func(hash string, m []byte) {
		if _, err := pool.Exec(ctx, `insert into eval_runs (kind, set_tag, prompt_hash, metrics, items, finished_at) values ('replay', $1, $2, $3, 3, now())`, set, hash, m); err != nil {
			t.Fatal(err)
		}
	}
	ins("cand00000000", replayMetrics([]bool{true, true, true}, []float64{30, -40, 2}))
	if r, _ = hook(ctx, p, Run{}); r.Verdict != VerdictReplayPending {
		t.Fatalf("no baseline: %+v", r)
	}
	ins("base00000000", replayMetrics([]bool{false, true, false}, []float64{30, -40, 2}))
	r, err = hook(ctx, p, Run{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != "" || r.Items != 3 || r.Kind != "replay" {
		t.Fatalf("%+v", r)
	}
	judged := ApplyPassRule(*r)
	if judged.Verdict != VerdictTooFewItems {
		t.Fatalf("three cases are under the item floor: %+v", judged)
	}
	if r.Candidate.DirectionAccuracy == nil || *r.Candidate.DirectionAccuracy != 1 || r.Baseline.DirectionAccuracy == nil || *r.Baseline.DirectionAccuracy >= 1 {
		t.Fatalf("metrics baseline %+v candidate %+v", r.Baseline, r.Candidate)
	}
}
