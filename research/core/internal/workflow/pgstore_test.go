package workflow

import (
	"context"
	"encoding/json"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

// TestPGResearchRun drives a research run through the real SQL, with the
// worker played by inserts, and restarts the engine between ticks. It needs
// MANDATE_RESEARCH_TEST_DSN pointing at a Postgres the test may migrate; it is
// skipped otherwise.
func TestPGResearchRun(t *testing.T) {
	ctx := context.Background()
	pool := pgTestPool(t)
	store := NewPGStore(pool)
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('workflow_auto_priority', '2') on conflict (key) do update set value = '2'`); err != nil {
		t.Fatal(err)
	}
	newEng := func() *Engine {
		e, err := NewEngine(ctx, Deps{Store: store})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	eng := newEng()
	name := "wf-pg-" + time.Now().UTC().Format("150405.000")
	run, err := eng.Start(ctx, "research", StartRequest{Subject: map[string]any{"name": name, "kind": "token"}})
	if err != nil {
		t.Fatal(err)
	}
	// The worker: claim every queued stage job of this run and finish it.
	work := func() int {
		rows, err := pool.Query(ctx, `select j.id::text, j.subject->>'agent' from jobs j join stage_runs s on s.job_id = j.id
			where s.run_id = $1 and j.status = 'queued'`, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		type job struct{ id, agent string }
		var jobs []job
		for rows.Next() {
			var j job
			_ = rows.Scan(&j.id, &j.agent)
			jobs = append(jobs, j)
		}
		rows.Close()
		for _, j := range jobs {
			report, _ := json.Marshal(agentOutput(j.agent))
			var runID string
			if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id, cost_usd, report, finished_at)
				values (gen_random_uuid(), $1, 'done', 'm', $2, $3, 0.02, $4, now()) returning id::text`, j.id, j.agent, run.SubjectID, report).Scan(&runID); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `insert into evidence (run_id, subject, subject_id, component, source_type, source_url, claim, reliability, supports)
				values ($1, '{}', $2, 'traction', 'primary', 'https://x.example', 'c', 'primary', true)`, runID, run.SubjectID); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `update jobs set status = 'done', run_id = $2, finished_at = now() where id = $1`, j.id, runID); err != nil {
				t.Fatal(err)
			}
		}
		return len(jobs)
	}
	for i := 0; i < 10; i++ {
		eng = newEng() // a restart every tick
		if err := eng.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		work()
	}
	got, err := store.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	var dupes int
	if err := pool.QueryRow(ctx, `select count(*) from (select stage, fan_index, count(*) from stage_runs where run_id = $1 group by 1, 2 having count(*) > 1) x`, run.ID).Scan(&dupes); err != nil {
		t.Fatal(err)
	}
	if dupes != 0 {
		t.Fatalf("%d duplicated stage slots", dupes)
	}
	var reports int
	_ = pool.QueryRow(ctx, `select count(*) from reports where subject_id = $1`, run.SubjectID).Scan(&reports)
	if reports != 1 {
		t.Fatalf("reports %d", reports)
	}
	if got.SpentUSD < 0.139 || got.SpentUSD > 0.141 {
		t.Fatalf("spent %.4f", got.SpentUSD)
	}
	// Guarded transitions: a second move from the old status loses.
	if won, err := store.TransitionRun(ctx, run.ID, []string{RunRunning}, RunFailed, RunPatch{}); err != nil || won {
		t.Fatalf("transition from a stale status won=%v err=%v", won, err)
	}
	srs, _ := store.StageRuns(ctx, run.ID)
	if _, created, err := store.CreateStageRun(ctx, StageRun{RunID: run.ID, Stage: srs[0].Stage, FanIndex: srs[0].FanIndex, Attempt: srs[0].Attempt}); err != nil || created {
		t.Fatalf("duplicate stage run created=%v err=%v", created, err)
	}
	// The read side the API uses.
	if _, err := store.ListRuns(ctx, "", "research", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListGates(ctx, "pending", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := store.OutcomeRows(ctx, 30, 5); err != nil {
		t.Fatal(err)
	}
	// An outcome for the committed report: the eval finds the evidence of
	// the workflow's agent runs through the commit stage's report id.
	reportID := str(asMap(got.State["commit"])["report_id"])
	if _, err := pool.Exec(ctx, `insert into retro_outcomes (report_id, horizon_days, excess_return_pct, cost_usd) values ($1, 30, 12.5, 0.14)
		on conflict do nothing`, reportID); err != nil {
		t.Fatal(err)
	}
	items, err := store.EvalItems(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if it.ReportID == reportID {
			found = true
			if len(it.Rows) != 7 { // every agent run of the workflow wrote one row in this simulation
				t.Fatalf("eval item rows %d", len(it.Rows))
			}
		}
	}
	if !found {
		t.Fatal("eval item for the committed report missing")
	}
	if _, err := store.RecordEval(ctx, "", "", EvaluateRescore(nil, Proposal{Metric: "spearman"})); err != nil {
		t.Fatal(err)
	}
}

// TestPGStoreImproveSide exercises the rows the improve and watch
// workflows write: proposals, gates, code commands, tool calls, watch.
func TestPGStoreImproveSide(t *testing.T) {
	ctx := context.Background()
	pool := pgTestPool(t)
	store := NewPGStore(pool)
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('improve_weekly_budget_usd', '100') on conflict (key) do update set value = '100'`); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(ctx, Deps{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.CreateProposal(ctx, Proposal{Title: "t", Metric: "spearman", ExpectedDelta: 0.01, ChangeKind: "weights", Scope: map[string]any{"weights": map[string]any{"primary": 1.1}}})
	if err != nil {
		t.Fatal(err)
	}
	run, err := eng.Start(ctx, "improve", StartRequest{ProposalID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if spent, err := store.WorkflowSpendSince(ctx, "improve", time.Now().Add(-time.Hour)); err != nil || spent < run.BudgetUSD {
		t.Fatalf("spend since %v %v", spent, err)
	}
	for i := 0; i < 5; i++ {
		if err := eng.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	gates, err := store.GatesForRun(ctx, run.ID)
	if err != nil || len(gates) != 1 || gates[0].Status != GateOpen || gates[0].ExpiresAt == nil {
		t.Fatalf("gates %+v %v", gates, err)
	}
	if _, err := eng.DecideGate(ctx, gates[0].ID, true, 0, "console", "go"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := eng.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var cmdID string
	if err := pool.QueryRow(ctx, `select c.id::text from codeworker_commands c join stage_runs s on s.id = c.stage_run_id where s.run_id = $1`, run.ID).Scan(&cmdID); err != nil {
		t.Fatal(err)
	}
	cmd, err := store.Command(ctx, cmdID)
	if err != nil || cmd.Stage != "research" || cmd.Status != "queued" || len(cmd.Cmd) == 0 || cmd.Input["read_only"] != true {
		t.Fatalf("command %+v %v", cmd, err)
	}
	pp, _ := store.GetProposal(ctx, p.ID)
	if pp.Status != "implementing" || pp.ImproveRunID != run.ID {
		t.Fatalf("proposal %+v", pp)
	}
	if err := store.WatchRecord(ctx, "https://w.example/"+run.ID, "w", "h1", "a", "+ a", run.ID, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if h, b, err := store.WatchLast(ctx, "https://w.example/"+run.ID); err != nil || h != "h1" || b != "a" {
		t.Fatalf("watch %s %s %v", h, b, err)
	}
	if _, err := store.RetroOutcomes(ctx, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListProposals(ctx, "", 5); err != nil {
		t.Fatal(err)
	}
}

// pgTestPool connects to MANDATE_RESEARCH_TEST_DSN and migrates it, skipping without
// one. It refuses the database named research: these tests write rows.
func pgTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := dbtest.DSN(t) // the shared guard: skips without a DSN, refuses the live "mandate" database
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

// TestPGExpireCommandAndVerbs checks the guarded expiry in SQL and that
// migration 0023 lets the workflow verbs into events.
func TestPGExpireCommandAndVerbs(t *testing.T) {
	ctx := context.Background()
	pool := pgTestPool(t)
	store := NewPGStore(pool)
	eng, err := NewEngine(ctx, Deps{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	run, err := eng.Start(ctx, "weekly_watch", StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	sr, _, err := store.CreateStageRun(ctx, StageRun{RunID: run.ID, Stage: "fetch", Attempt: 1, Status: StagePending})
	if err != nil {
		t.Fatal(err)
	}
	id, won, err := store.DispatchCommand(ctx, CodeCommand{StageRunID: sr.ID, Stage: "research", RunDir: "/tmp/runs/x", Cmd: []string{"true"}})
	if err != nil || !won {
		t.Fatalf("dispatch %v %v", won, err)
	}
	if won, err := store.ExpireCommand(ctx, id, "timed out"); err != nil || !won {
		t.Fatalf("expire %v %v", won, err)
	}
	if won, _ := store.ExpireCommand(ctx, id, "again"); won {
		t.Fatal("second expiry must not win")
	}
	// A consumer finishing late uses the guarded update and changes nothing.
	tag, err := pool.Exec(ctx, `update codeworker_commands set status = 'done' where id = $1 and status = 'running'`, id)
	if err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("late write landed: %v %d", err, tag.RowsAffected())
	}
	c, err := store.Command(ctx, id)
	if err != nil || c.Status != "failed" || c.Error != "timed out" {
		t.Fatalf("command %+v %v", c, err)
	}
	for _, v := range []string{"gated", "approved", "rejected", "proposed", "paused", "opened_pr"} {
		if _, err := pool.Exec(ctx, `insert into events (topic, entity, entity_id, payload, actor, verb) values ('test.verb', 'test', 'x', '{}', 'Workflow', $1)`, v); err != nil {
			t.Fatalf("verb %s: %v", v, err)
		}
	}
	if _, err := pool.Exec(ctx, `insert into events (topic, entity, entity_id, payload, actor, verb) values ('test.verb', 'test', 'x', '{}', 'Workflow', 'merged')`); err == nil {
		t.Fatal("an unknown verb must still be refused")
	}
}
