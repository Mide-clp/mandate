package lead

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/workflow"
)

// engine is a workflow engine with the lead's applier, as the core's
// driver runs it.
func (f *fx) engine() *workflow.Engine {
	f.t.Helper()
	if f.eng == nil {
		e, err := workflow.NewEngine(f.ctx, workflow.Deps{Store: workflow.NewPGStore(f.pool), LeadApply: &Applier{Pool: f.pool}})
		if err != nil {
			f.t.Fatal(err)
		}
		f.eng = e
	}
	return f.eng
}

func (f *fx) tick(n int) {
	for i := 0; i < n; i++ {
		_ = f.engine().Tick(f.ctx)
		if err := Sweep(f.ctx, f.pool, f.engine(), time.Now().UTC()); err != nil {
			f.t.Fatal(err)
		}
	}
}
func TestPGAcceptWholeFlowWithReviewGate(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	chain := f.chainByKind("asset")
	if err := DecideChain(f.ctx, f.pool, f.engine(), chain, Decision{Accept: true, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if st := f.one(`select status from lead_chains where id = $1`, chain); st != "running" {
		t.Fatalf("chain %s", st)
	}
	run := f.one(`select workflow_run_id::text from lead_chains where id = $1`, chain)
	if f.one(`select (inline_def->>'name') from workflow_runs where id = $1`, run) != workflow.LeadChainWorkflow {
		t.Fatal("the run does not carry its inline definition")
	}
	f.tick(2)
	job := f.one(`select coalesce(job_id::text, '') from lead_proposals where chain_id = $1 and seq = 1`, chain)
	if job == "" || f.one(`select queued_by || ':' || kind from jobs where id = $1`, job) != "lead:thesis_build" {
		t.Fatalf("job %q", job)
	}
	if f.one(`select subject->>'status' from jobs where id = $1`, job) != "proposed" {
		t.Fatal("the rebuild is not a proposal")
	}
	f.exec(`update jobs set status = 'done', finished_at = now() where id = $1`, job)
	f.tick(3)
	if st := f.one(`select status from lead_proposals where chain_id = $1 and seq = 1`, chain); st != "waiting_review" {
		t.Fatalf("step 1 %s", st)
	}
	if st := f.one(`select status from lead_chains where id = $1`, chain); st != "waiting_review" {
		t.Fatalf("chain %s", st)
	}
	if f.one(`select severity from notifications where dedupe_key = 'lead_chain:' || $1 and resolved_at is null`, chain) != "needs_you" {
		t.Fatal("a waiting review does not need you")
	}
	if n := f.one(`select count(*)::text from notifications where dedupe_key like 'lead_prompt:%'`); n != "0" {
		t.Fatal("step 2 ran past the review gate")
	}
	p1 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 1`, chain)
	if err := Review(f.ctx, f.pool, f.engine(), p1, true, ""); err != nil {
		t.Fatal(err)
	}
	f.tick(3)
	// the close prompt is the operator's own prompt; nothing closed
	if f.one(`select count(*)::text from notifications where dedupe_key like 'lead_prompt:%' and severity = 'needs_you' and title like 'Close your paper position%'`) != "1" {
		t.Fatal("no close prompt")
	}
	if f.one(`select status from portfolio_positions where subject_id = $1`, f.held) != "open" {
		t.Fatal("the lead closed a position")
	}
	if st := f.one(`select status from lead_chains where id = $1`, chain); st != "done" {
		t.Fatalf("chain %s", st)
	}
	if n := f.one(`select count(*)::text from notifications where dedupe_key = 'lead_chain:' || $1 and resolved_at is null`, chain); n != "0" {
		t.Fatal("the notification stayed open after the chain ended")
	}
	for _, k := range []string{"proposed", "accepted", "queued", "result", "gated", "reviewed"} {
		if n := f.one(`select count(*)::text from lead_events where chain_id = $1 and kind = $2`, chain, k); n == "0" {
			t.Errorf("no %s event", k)
		}
	}
}
func TestPGSingleStepsDependantsAndPartlyAccepted(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	chain := f.chainByKind("asset")
	p1 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 1`, chain)
	if err := DecideStep(f.ctx, f.pool, f.engine(), p1, Decision{Accept: false, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if st := f.one(`select status || ':' || coalesce(result_line, '') from lead_proposals where chain_id = $1 and seq = 2`, chain); !strings.HasPrefix(st, "skipped:Skipped: it depends on step 1") {
		t.Fatalf("step 2 %s", st)
	}
	if st := f.one(`select status from lead_chains where id = $1`, chain); st != "denied" {
		t.Fatalf("chain %s", st)
	}
	// batch: accept one, deny the other: partly accepted, and it runs
	batch := f.chainByKind("batch")
	b1 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 1`, batch)
	b2 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 2`, batch)
	if err := DecideStep(f.ctx, f.pool, f.engine(), b1, Decision{Accept: true, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if st := f.one(`select status from lead_chains where id = $1`, batch); st != "pending" {
		t.Fatalf("chain settled with a step pending: %s", st)
	}
	if err := DecideStep(f.ctx, f.pool, f.engine(), b2, Decision{Accept: false, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if st := f.one(`select status from lead_chains where id = $1`, batch); st != "running" {
		t.Fatalf("batch %s", st)
	}
	f.tick(2)
	if f.one(`select count(*)::text from jobs where queued_by = 'lead' and kind = 'research' and subject_id = $1`, f.held) != "1" {
		t.Fatal("the accepted research was not queued")
	}
	if f.one(`select count(*)::text from jobs where queued_by = 'lead' and kind = 'research' and subject_id = $1`, f.watch) != "0" {
		t.Fatal("the denied research ran")
	}
	// a decided step cannot be decided again
	var c Conflict
	if err := DecideStep(f.ctx, f.pool, f.engine(), b2, Decision{Accept: true, By: "you"}, time.Now().UTC()); !errors.As(err, &c) {
		t.Fatalf("decided twice: %v", err)
	}
}
func TestPGReorderAndEdit(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	batch := f.chainByKind("batch")
	b1 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 1`, batch)
	b2 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 2`, batch)
	if err := PatchChain(f.ctx, f.pool, batch, Patch{Order: []string{b2, b1}}); err != nil {
		t.Fatal(err)
	}
	if f.one(`select seq::text from lead_proposals where id = $1`, b2) != "1" {
		t.Fatal("not reordered")
	}
	if err := PatchChain(f.ctx, f.pool, batch, Patch{Params: map[string]map[string]any{b1: {"questions": []any{"[What changed in fees?]"}}}}); err != nil {
		t.Fatal(err)
	}
	if f.one(`select (params->'questions'->>0) || '|' || (original_params is not null)::text from lead_proposals where id = $1`, b1) != "What changed in fees?|true" {
		t.Fatal("edit not kept with its original")
	}
	var c Conflict
	if err := PatchChain(f.ctx, f.pool, batch, Patch{Params: map[string]map[string]any{b1: {"budget_usd": 9}}}); !errors.As(err, &c) {
		t.Fatalf("a budget edit: %v", err)
	}
	if err := PatchChain(f.ctx, f.pool, batch, Patch{Gates: map[string]bool{b2: true}}); err != nil {
		t.Fatal(err)
	}
	// an asset chain whose step 2 depends on step 1 cannot be flipped
	asset := f.chainByKind("asset")
	a1 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 1`, asset)
	a2 := f.one(`select id::text from lead_proposals where chain_id = $1 and seq = 2`, asset)
	if err := PatchChain(f.ctx, f.pool, asset, Patch{Order: []string{a2, a1}}); !errors.As(err, &c) || !strings.Contains(err.Error(), "depends on") {
		t.Fatalf("a dependency broken by a reorder: %v", err)
	}
	for _, k := range []string{"reordered", "edited", "gated"} {
		if f.one(`select count(*)::text from lead_events where chain_id = $1 and kind = $2`, batch, k) == "0" {
			t.Errorf("no %s event", k)
		}
	}
}
func TestPGExpiry(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	chain := f.chainByKind("single")
	f.exec(`update lead_chains set expires_at = now() - interval '1 minute' where id = $1`, chain)
	var c Conflict
	if err := DecideChain(f.ctx, f.pool, f.engine(), chain, Decision{Accept: true, By: "you"}, time.Now().UTC()); !errors.As(err, &c) || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("accepted after expiry: %v", err)
	}
	if err := Sweep(f.ctx, f.pool, f.engine(), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if f.one(`select status from lead_chains where id = $1`, chain) != "expired" || f.one(`select status from lead_proposals where chain_id = $1`, chain) != "expired" {
		t.Fatal("not expired")
	}
	if f.one(`select count(*)::text from notifications where dedupe_key = 'lead_chain:' || $1 and resolved_at is null`, chain) != "0" {
		t.Fatal("an expired chain still asks for you")
	}
	if f.one(`select status from themes where id = $1`, f.theme) != "proposed" {
		t.Fatal("an expired proposal ran")
	}
}
func TestPGDailyCapOnAccept(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	f.exec(`update lead_action_types set daily_cap = 1 where action_type = 'research'`)
	batch := f.chainByKind("batch")
	var c Conflict
	err := DecideChain(f.ctx, f.pool, f.engine(), batch, Decision{Accept: true, By: "you"}, time.Now().UTC())
	if !errors.As(err, &c) || !strings.Contains(err.Error(), "daily cap") {
		t.Fatalf("over the cap: %v", err)
	}
	if f.one(`select status from lead_chains where id = $1`, batch) != "pending" {
		t.Fatal("a refused accept changed the chain")
	}
	if f.one(`select count(*)::text from lead_events where kind = 'cap_hit'`) == "0" {
		t.Fatal("no cap_hit event")
	}
}
func TestPGKillSwitchHoldsAnAcceptedChain(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	single := f.chainByKind("single")
	f.set("kill_switch", `true`)
	if err := DecideChain(f.ctx, f.pool, f.engine(), single, Decision{Accept: true, By: "you"}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	f.tick(3)
	if f.one(`select status from themes where id = $1`, f.theme) != "proposed" || f.one(`select status from lead_proposals where chain_id = $1`, single) != "accepted" {
		t.Fatal("a step ran while the kill switch was on")
	}
	f.set("kill_switch", `false`)
	f.set("pause_all", `{"paused": true}`)
	f.tick(2)
	if f.one(`select status from themes where id = $1`, f.theme) != "proposed" {
		t.Fatal("a step ran while everything was paused")
	}
	f.set("pause_all", `{"paused": false}`)
	f.tick(3)
	if f.one(`select status from themes where id = $1`, f.theme) != "active" {
		t.Fatal("the accepted step did not run after the hold lifted")
	}
	if f.one(`select status from lead_chains where id = $1`, single) != "done" {
		t.Fatal("chain not done")
	}
	f.exec(`update themes set status = 'proposed', adopted_at = null where id = $1`, f.theme)
}

// The applier refuses a heavy step on an asset that stopped being
// validated, and anything outside the allowlist.
func TestPGApplierRechecks(t *testing.T) {
	f := setup(t)
	startAndIngest(f)
	batch := f.chainByKind("batch")
	p2 := f.one(`select id::text from lead_proposals where chain_id = $1 and subject_id = $2`, batch, f.watch)
	f.exec(`update lead_proposals set status = 'accepted' where id = $1`, p2)
	f.exec(`delete from watchlist_items where subject_id = $1 and watchlist_id = $2`, f.watch, f.list)
	f.exec(`update subjects set status = 'scouted' where id = $1`, f.watch)
	a := &Applier{Pool: f.pool}
	if _, err := a.Apply(f.ctx, map[string]any{"proposal_id": p2}); err == nil || !strings.Contains(err.Error(), "no longer validated") {
		t.Fatalf("applied on an unvalidated asset: %v", err)
	}
	if f.one(`select count(*)::text from jobs where subject_id = $1 and queued_by = 'lead'`, f.watch) != "0" {
		t.Fatal("a job was queued")
	}
	// not accepted: nothing runs
	p1 := f.one(`select id::text from lead_proposals where chain_id = $1 and subject_id = $2`, batch, f.held)
	if _, err := a.Apply(f.ctx, map[string]any{"proposal_id": p1}); err == nil || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("applied a pending proposal: %v", err)
	}
	f.exec(`update subjects set status = 'watchlist' where id = $1`, f.watch)
}
