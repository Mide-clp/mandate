package workflow

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// fakeApplier stands in for package lead: each step queues a job named by
// its proposal, which the test then finishes or fails.
type fakeApplier struct {
	mu      sync.Mutex
	held    string
	applied map[string]int    // proposal id to Apply calls
	jobs    map[string]string // job id to status
	refuse  map[string]string // proposal id to an Apply error
}

func newFakeApplier() *fakeApplier {
	return &fakeApplier{applied: map[string]int{}, jobs: map[string]string{}, refuse: map[string]string{}}
}

func (f *fakeApplier) Held(ctx context.Context, step map[string]any) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held
}

func (f *fakeApplier) Apply(ctx context.Context, step map[string]any) (LeadStep, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := str(step["proposal_id"])
	if msg := f.refuse[id]; msg != "" {
		return LeadStep{}, fmt.Errorf("%s", msg)
	}
	f.applied[id]++
	job := "job-" + id
	if _, ok := f.jobs[job]; !ok {
		f.jobs[job] = "queued"
	}
	return LeadStep{JobID: job, Line: "queued"}, nil
}

func (f *fakeApplier) Poll(ctx context.Context, step map[string]any, jobID string) (LeadStep, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch f.jobs[jobID] {
	case "done":
		return LeadStep{JobID: jobID, Done: true, Line: "done", Output: map[string]any{"status": "done"}}, nil
	case "failed":
		return LeadStep{JobID: jobID, Failed: true, Line: "the job failed"}, nil
	}
	return LeadStep{JobID: jobID}, nil
}

func (f *fakeApplier) finish(job, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[job] = status
}

func newLeadMandate(t *testing.T) (*testRig, *fakeApplier) {
	t.Helper()
	h := newMandate(t)
	fa := newFakeApplier()
	eng, err := NewEngine(h.ctx, Deps{Store: h.store, Now: h.clock.now, LeadApply: fa})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = eng
	h.store.settings["lead_enabled"] = true
	return h, fa
}

// chainDef is a two step chain with a review gate after the first.
func chainDef(gate bool, skipSecond bool) *Definition {
	d := &Definition{Name: LeadChainWorkflow, Version: 1}
	d.Stages = append(d.Stages, Stage{Name: "step_1", Type: TypeBuiltin, Builtin: LeadApplyBuiltin, Config: map[string]any{"proposal_id": "p1", "action_type": "research"}})
	dep := "step_1"
	if gate {
		d.Stages = append(d.Stages, Stage{Name: "review_1", Type: TypeGate, DependsOn: []string{"step_1"}, Gate: &GateSpec{Kind: GateKindApprove, ExpiresHours: 168}})
		dep = "review_1"
	}
	s2 := Stage{Name: "step_2", Type: TypeBuiltin, Builtin: LeadApplyBuiltin, DependsOn: []string{dep}, Config: map[string]any{"proposal_id": "p2", "action_type": "thesis_rebuild"}}
	if skipSecond {
		s2.SkipIf = "true"
	}
	d.Stages = append(d.Stages, s2)
	return d
}

func TestParseInlineAllowsOnlyLeadStepsAndGates(t *testing.T) {
	if err := ParseInline(chainDef(true, false), DefaultAgents); err != nil {
		t.Fatal(err)
	}
	bad := []*Definition{
		{Name: "research", Stages: []Stage{{Name: "a", Type: TypeBuiltin, Builtin: LeadApplyBuiltin}}},
		{Name: LeadChainWorkflow, BudgetUSD: 1, Stages: []Stage{{Name: "a", Type: TypeBuiltin, Builtin: LeadApplyBuiltin}}},
		{Name: LeadChainWorkflow, Stages: []Stage{{Name: "a", Type: TypeAgent, Agent: "scout"}}},
		{Name: LeadChainWorkflow, Stages: []Stage{{Name: "a", Type: TypeCode, CodeStage: "implement", Command: []string{"x"}}}},
		{Name: LeadChainWorkflow, Stages: []Stage{{Name: "a", Type: TypeBuiltin, Builtin: "commit"}}},
		{Name: LeadChainWorkflow, Stages: []Stage{{Name: "a", Type: TypeGitHubPR}}},
		{Name: LeadChainWorkflow, Stages: []Stage{{Name: "a", Type: TypeBuiltin, Builtin: LeadApplyBuiltin, DependsOn: []string{"b"}},
			{Name: "b", Type: TypeBuiltin, Builtin: LeadApplyBuiltin, DependsOn: []string{"a"}}}},
	}
	for i, d := range bad {
		if err := ParseInline(d, DefaultAgents); err == nil {
			t.Errorf("case %d: refused nothing", i)
		}
	}
}

func TestInlineChainRunsStepsThroughTheApplier(t *testing.T) {
	h, fa := newLeadMandate(t)
	run, err := h.eng.StartInline(h.ctx, chainDef(false, false), StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if run.InlineDef == nil {
		t.Fatal("the run does not carry its definition")
	}
	h.tick()
	if fa.applied["p1"] != 1 || fa.applied["p2"] != 0 {
		t.Fatalf("after one tick %v", fa.applied)
	}
	h.tick()
	if fa.applied["p1"] != 1 {
		t.Fatalf("step 1 applied again while its job ran: %v", fa.applied)
	}
	fa.finish("job-p1", "done")
	h.tick()
	h.tick()
	if fa.applied["p2"] != 1 {
		t.Fatalf("step 2 not started after step 1: %v", fa.applied)
	}
	fa.finish("job-p2", "done")
	h.tick()
	h.tick()
	if got := h.run(run.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	// a restarted engine resumes from the stored definition
	h.restart()
	if got := h.run(run.ID); got.InlineDef == nil || len(got.InlineDef.Stages) != 2 {
		t.Fatal("definition lost")
	}
}

func TestReviewGateHoldsTheChainUntilContinued(t *testing.T) {
	h, fa := newLeadMandate(t)
	run, err := h.eng.StartInline(h.ctx, chainDef(true, false), StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	h.tick()
	fa.finish("job-p1", "done")
	for i := 0; i < 4; i++ {
		h.tick()
	}
	if got := h.run(run.ID); got.Status != RunWaitingGate {
		t.Fatalf("status %s", got.Status)
	}
	if fa.applied["p2"] != 0 {
		t.Fatal("step 2 ran past the review gate")
	}
	gates, _ := h.store.GatesForRun(h.ctx, run.ID)
	if len(gates) != 1 {
		t.Fatalf("gates %v", gates)
	}
	if _, err := h.eng.DecideGate(h.ctx, gates[0].ID, true, 0, "console", "continue"); err != nil {
		t.Fatal(err)
	}
	h.tick()
	h.tick()
	if fa.applied["p2"] != 1 {
		t.Fatal("step 2 did not start after continue")
	}
}

func TestReviewGateStopEndsTheChain(t *testing.T) {
	h, fa := newLeadMandate(t)
	run, _ := h.eng.StartInline(h.ctx, chainDef(true, false), StartRequest{})
	h.tick()
	fa.finish("job-p1", "done")
	h.tick()
	h.tick()
	gates, _ := h.store.GatesForRun(h.ctx, run.ID)
	if _, err := h.eng.DecideGate(h.ctx, gates[0].ID, false, 0, "console", "stop"); err != nil {
		t.Fatal(err)
	}
	h.tick()
	h.tick()
	if got := h.run(run.ID); got.Status != RunRejected {
		t.Fatalf("status %s", got.Status)
	}
	if fa.applied["p2"] != 0 {
		t.Fatal("a stopped chain ran its next step")
	}
}

func TestDeniedStepIsSkipped(t *testing.T) {
	h, fa := newLeadMandate(t)
	run, _ := h.eng.StartInline(h.ctx, chainDef(false, true), StartRequest{})
	h.tick()
	fa.finish("job-p1", "done")
	for i := 0; i < 3; i++ {
		h.tick()
	}
	if got := h.run(run.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	if fa.applied["p2"] != 0 {
		t.Fatal("the denied step ran")
	}
}

func TestFailedStepFailsTheChain(t *testing.T) {
	h, fa := newLeadMandate(t)
	fa.refuse["p1"] = "the asset has no address to research"
	run, _ := h.eng.StartInline(h.ctx, chainDef(false, false), StartRequest{})
	h.tick()
	h.tick()
	got := h.run(run.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "no address") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
}

// The driver checks the kill switch, Pause everything, the section pause
// and the lead's own switch before any pending stage starts; a
// running stage is still polled to its end.
func TestDriverHoldsPendingStagesWhileHaltedOrPaused(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(m map[string]any)
	}{
		{"kill switch", func(m map[string]any) { m["kill_switch"] = true }},
		{"pause everything", func(m map[string]any) { m["pause_all"] = map[string]any{"paused": true, "by": "you"} }},
		{"lead switched off", func(m map[string]any) { m["lead_enabled"] = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, fa := newLeadMandate(t)
			run, _ := h.eng.StartInline(h.ctx, chainDef(false, false), StartRequest{})
			h.tick() // step 1 starts
			tc.set(h.store.settings)
			fa.finish("job-p1", "done")
			for i := 0; i < 4; i++ {
				h.tick()
			}
			if fa.applied["p2"] != 0 {
				t.Fatal("a pending step started while held")
			}
			srs, _ := h.store.StageRuns(h.ctx, run.ID)
			for _, sr := range srs {
				if sr.Stage == "step_1" && sr.Status != StageDone {
					t.Fatalf("the running step was not polled to its end: %s", sr.Status)
				}
			}
			delete(h.store.settings, "kill_switch")
			delete(h.store.settings, "pause_all")
			h.store.settings["lead_enabled"] = true
			h.tick()
			h.tick()
			if fa.applied["p2"] != 1 {
				t.Fatal("did not resume after the hold lifted")
			}
		})
	}
}

func TestDriverHoldsResearchWorkflowWhileResearchPaused(t *testing.T) {
	h := newMandate(t)
	h.store.settings["pause_research"] = map[string]any{"paused": true, "by": "you"}
	r := h.startResearch()
	h.drive(3, 0.01, nil)
	if len(h.store.jobs) != 0 {
		t.Fatalf("dispatched %d jobs while Deep research was paused", len(h.store.jobs))
	}
	delete(h.store.settings, "pause_research")
	h.drive(10, 0.01, nil)
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
}

func TestApplierHeldKeepsStepPending(t *testing.T) {
	h, fa := newLeadMandate(t)
	fa.held = "research budget is spent for today"
	run, _ := h.eng.StartInline(h.ctx, chainDef(false, false), StartRequest{})
	h.tick()
	h.tick()
	if fa.applied["p1"] != 0 {
		t.Fatal("applied while held")
	}
	srs, _ := h.store.StageRuns(h.ctx, run.ID)
	if len(srs) != 1 || srs[0].Status != StagePending || str(srs[0].Checkpoint["held"]) != fa.held {
		t.Fatalf("stage runs %+v", srs)
	}
	fa.held = ""
	h.tick()
	if fa.applied["p1"] != 1 {
		t.Fatal("did not apply once released")
	}
}

func TestHeldByWords(t *testing.T) {
	if HeldBy(map[string]any{"lead_enabled": true}, LeadChainWorkflow) != "" {
		t.Fatal("held with nothing on")
	}
	if HeldBy(map[string]any{}, "research") != "" {
		t.Fatal("research held with nothing on")
	}
	if HeldBy(map[string]any{"kill_switch": "true"}, "improve") == "" {
		t.Fatal("kill switch as text not seen")
	}
}
