package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/github"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

type fakeGitHub struct {
	calls []github.Change
	err   error
}

func (g *fakeGitHub) ProposeChange(ctx context.Context, ch github.Change) (github.PullRequest, string, error) {
	paths := []string{}
	for p := range ch.Files {
		paths = append(paths, p)
	}
	if err := github.CheckPaths(append(paths, ch.Deletions...)...); err != nil {
		return github.PullRequest{}, "", err
	}
	g.calls = append(g.calls, ch)
	if g.err != nil {
		return github.PullRequest{}, "", g.err
	}
	return github.PullRequest{URL: "https://github.com/x/y/pull/7", Number: 7}, "abc123", nil
}

type testRig struct {
	t     *testing.T
	ctx   context.Context
	store *memStore
	clock *fakeClock
	gh    *fakeGitHub
	eng   *Engine
}

func newMandate(t *testing.T) *testRig {
	t.Helper()
	h := &testRig{t: t, ctx: context.Background(), store: newMemStore(), clock: &fakeClock{t: time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)}, gh: &fakeGitHub{}}
	h.restart()
	return h
}

// restart builds a fresh engine on the same store: what a core restart is.
func (h *testRig) restart() {
	h.t.Helper()
	eng, err := NewEngine(h.ctx, Deps{Store: h.store, Now: h.clock.now, GitHub: h.gh, BaseBranch: "main",
		Fetch: func(ctx context.Context, url string) ([]byte, error) { return []byte("v2\n- new feature\n"), nil }})
	if err != nil {
		h.t.Fatal(err)
	}
	h.eng = eng
}

func (h *testRig) tick() {
	h.t.Helper()
	if err := h.eng.Tick(h.ctx); err != nil {
		h.t.Fatal(err)
	}
}

func (h *testRig) run(id string) Run {
	h.t.Helper()
	r, err := h.store.GetRun(h.ctx, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

// agentOutputs is the worker's answer per agent.
func agentOutput(agent string) map[string]any {
	switch agent {
	case "scout":
		return map[string]any{"priority": 3, "one_line": "x", "confidence": 0.7}
	case "contrarian":
		return map[string]any{"counter_thesis": "c", "attacks": []any{}, "confidence_haircut": 0.1}
	case "synthesis":
		return map[string]any{"subject": "Foo", "summary": "s", "thesis": "t", "counter_thesis": "c", "direction": "undervalued", "confidence": 0.6, "claims": []any{}}
	case "proposer":
		return map[string]any{"title": "Raise primary weight", "metric": "spearman", "expected_delta": 0.01, "change_kind": "weights", "rationale": "r"}
	case "watch_analyst":
		return map[string]any{"proposals": []any{map[string]any{"title": "Adopt new SDK hook", "metric": "cost_per_report", "expected_delta": 0.05, "change_kind": "prompt"}}}
	}
	return map[string]any{"role": agent, "summary": "s", "claims": []any{}}
}

// work plays the worker: every queued job finishes with fail(agent) deciding
// which agents fail.
func (h *testRig) work(cost float64, fail func(agent string) bool) int {
	n := 0
	for _, j := range h.store.queuedJobs() {
		agent := str(j.Payload["agent"])
		if fail != nil && fail(agent) {
			h.store.completeJob(j.ID, nil, cost)
		} else {
			runID := h.store.completeJob(j.ID, agentOutput(agent), cost)
			h.store.evidence[runID] = []scoring.Row{{Component: "traction", Reliability: "primary", Supports: true}}
		}
		n++
	}
	return n
}

func (h *testRig) drive(rounds int, cost float64, fail func(string) bool) {
	for i := 0; i < rounds; i++ {
		h.tick()
		h.work(cost, fail)
		h.clock.advance(time.Minute)
	}
	h.tick()
}

func (h *testRig) startResearch() Run {
	h.t.Helper()
	r, err := h.eng.Start(h.ctx, "research", StartRequest{Subject: map[string]any{"name": "Foo", "kind": "token"}})
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func TestResearchRunCompletesWithAutoGate(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.drive(8, 0.05, nil)
	got := h.run(r.ID)
	if got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	if asMap(got.State["gate"])["decided_by"] != "auto" {
		t.Fatalf("gate should be auto-approved: %v", got.State["gate"])
	}
	if len(h.store.reports) != 1 {
		t.Fatalf("reports %d", len(h.store.reports))
	}
	if asMap(got.State["score"])["total"] == nil {
		t.Fatal("no score in state")
	}
	// scout 1, research 4, contrarian 1, synthesis 1
	if want := 0.05 * 7; got.SpentUSD < want-1e-9 || got.SpentUSD > want+1e-9 {
		t.Fatalf("spent %.4f want %.4f", got.SpentUSD, want)
	}
}

func TestCrashMidStageNoDuplicates(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.tick() // scout dispatched
	if len(h.store.queuedJobs()) != 1 {
		t.Fatalf("want one scout job")
	}
	// The core dies while the worker runs the scout; a new engine resumes.
	h.restart()
	h.tick()
	h.tick()
	if n := len(h.store.queuedJobs()); n != 1 {
		t.Fatalf("restart duplicated the scout job: %d queued", n)
	}
	h.work(0.01, nil)
	h.restart()
	h.tick() // scout done, gate auto, fan-out dispatched
	h.restart()
	h.tick()
	if n := len(h.store.queuedJobs()); n != 4 {
		t.Fatalf("want 4 researcher jobs after restarts, got %d", n)
	}
	for i := 0; i < 6; i++ {
		h.restart()
		h.tick()
		h.work(0.01, nil)
	}
	h.tick()
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	for _, st := range []string{"scout", "gate", "contrarian", "synthesis", "score", "commit"} {
		if n := h.store.stageRunCount(r.ID, st); n != 1 {
			t.Fatalf("stage %s has %d stage runs", st, n)
		}
	}
	if n := h.store.stageRunCount(r.ID, "research"); n != 4 {
		t.Fatalf("research has %d stage runs", n)
	}
	if len(h.store.reports) != 1 {
		t.Fatalf("reports %d", len(h.store.reports))
	}
}

func TestCrashBetweenCreateAndDispatch(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	// A stage run created by a driver that died before dispatching it.
	if _, _, err := h.store.CreateStageRun(h.ctx, StageRun{RunID: r.ID, Stage: "scout", Attempt: 1, Status: StagePending}); err != nil {
		t.Fatal(err)
	}
	h.tick()
	h.tick()
	if n := h.store.stageRunCount(r.ID, "scout"); n != 1 {
		t.Fatalf("scout stage runs %d", n)
	}
	if n := len(h.store.queuedJobs()); n != 1 {
		t.Fatalf("jobs %d", n)
	}
}

func TestFanOutOneFailureTolerated(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.drive(10, 0.01, func(a string) bool { return a == "social" })
	got := h.run(r.ID)
	if got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	research := asMap(got.State["research"])
	if _, ok := research["social"]; ok {
		t.Fatal("failed agent output in state")
	}
	if f := toList(research["_failed"]); len(f) != 1 || f[0] != "social" {
		t.Fatalf("_failed %v", research["_failed"])
	}
	// retries: 1 means a second attempt for the failing slot
	if n := h.store.stageRunCount(r.ID, "research"); n != 5 {
		t.Fatalf("research stage runs %d, want 5 (4 plus one retry)", n)
	}
}

func TestFanOutTwoFailuresFailRun(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	for i := 0; i < 10; i++ {
		h.tick()
		h.work(0.01, func(a string) bool { return a == "social" || a == "onchain" })
		h.clock.advance(5 * time.Minute)
	}
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "research/social") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
}

func TestStageWithoutRetriesFailsAtOnce(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.tick()
	h.work(0.01, func(string) bool { return true }) // the scout fails; research.yaml gives it no retries
	h.tick()
	if got := h.run(r.ID); got.Status != RunFailed || !strings.Contains(got.Error, "scout") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	if n := h.store.stageRunCount(r.ID, "scout"); n != 1 {
		t.Fatalf("scout stage runs %d", n)
	}
}

func TestRetryWaitsForBackoff(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.tick()
	h.work(0.01, nil) // scout
	h.tick()          // gate auto, four researchers dispatched
	h.work(0.01, func(a string) bool { return a == "social" })
	h.tick() // the failure is seen
	h.tick() // the retry row for social is created with not_before
	if n := len(h.store.queuedJobs()); n != 0 {
		t.Fatalf("retry dispatched before its backoff: %d", n)
	}
	h.clock.advance(31 * time.Second)
	h.tick()
	jobs := h.store.queuedJobs()
	if len(jobs) != 1 || str(jobs[0].Payload["agent"]) != "social" {
		t.Fatalf("want the social retry, got %d jobs", len(jobs))
	}
	if n := h.store.stageRunCount(r.ID, "research"); n != 5 {
		t.Fatalf("research stage runs %d", n)
	}
}

func lowPriority(h *testRig) {
	h.store.settings["workflow_auto_priority"] = 4.0 // scout priority 3 no longer clears it
}

func TestGateApprove(t *testing.T) {
	h := newMandate(t)
	lowPriority(h)
	r := h.startResearch()
	h.drive(3, 0.01, nil)
	got := h.run(r.ID)
	if got.Status != RunWaitingGate {
		t.Fatalf("status %s", got.Status)
	}
	gates, _ := h.store.GatesForRun(h.ctx, r.ID)
	if len(gates) != 1 || gates[0].Status != GateOpen {
		t.Fatalf("gates %+v", gates)
	}
	if _, err := h.eng.DecideGate(h.ctx, gates[0].ID, true, 0, "console", "go"); err != nil {
		t.Fatal(err)
	}
	h.drive(8, 0.01, nil)
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
}

func TestGateReject(t *testing.T) {
	h := newMandate(t)
	lowPriority(h)
	r := h.startResearch()
	h.drive(3, 0.01, nil)
	gates, _ := h.store.GatesForRun(h.ctx, r.ID)
	if _, err := h.eng.DecideGate(h.ctx, gates[0].ID, false, 0, "console", "not interesting"); err != nil {
		t.Fatal(err)
	}
	h.tick()
	got := h.run(r.ID)
	if got.Status != RunRejected || !strings.Contains(got.Error, "not interesting") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	if len(h.store.queuedJobs()) != 0 {
		t.Fatal("rejected run dispatched work")
	}
}

func TestGateExpiryPausesAndCanStillBeDecided(t *testing.T) {
	h := newMandate(t)
	lowPriority(h)
	r := h.startResearch()
	h.drive(3, 0.01, nil)
	h.clock.advance(49 * time.Hour)
	h.tick()
	gates, _ := h.store.GatesForRun(h.ctx, r.ID)
	if gates[0].Status != GateExpired {
		t.Fatalf("gate %s", gates[0].Status)
	}
	if got := h.run(r.ID); got.Status != RunWaitingGate {
		t.Fatalf("expiry must pause, not fail: %s", got.Status)
	}
	h.tick()
	if got := h.run(r.ID); got.Status != RunWaitingGate {
		t.Fatalf("status %s", got.Status)
	}
	if _, err := h.eng.DecideGate(h.ctx, gates[0].ID, true, 0, "console", "late yes"); err != nil {
		t.Fatal(err)
	}
	h.drive(8, 0.01, nil)
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
}

func TestBudgetExhaustionAndTopUp(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	// The scout spends the whole budget.
	h.tick()
	h.work(1.0, nil)
	h.tick()
	got := h.run(r.ID)
	if got.Status != RunBudgetExhausted {
		t.Fatalf("status %s", got.Status)
	}
	gates, _ := h.store.GatesForRun(h.ctx, r.ID)
	var topup *Gate
	for i := range gates {
		if gates[i].Kind == GateKindTopUp {
			topup = &gates[i]
		}
	}
	if topup == nil || topup.Status != GateOpen {
		t.Fatalf("no open top-up gate: %+v", gates)
	}
	h.tick()
	gates2, _ := h.store.GatesForRun(h.ctx, r.ID)
	if len(gates2) != len(gates) {
		t.Fatal("a second tick opened another top-up gate")
	}
	if len(h.store.queuedJobs()) != 0 {
		t.Fatal("exhausted run dispatched work")
	}
	if _, err := h.eng.DecideGate(h.ctx, topup.ID, true, 0, "console", ""); err == nil {
		t.Fatal("top-up approve without an amount must be refused")
	}
	if _, err := h.eng.DecideGate(h.ctx, topup.ID, true, 5, "console", "more"); err != nil {
		t.Fatal(err)
	}
	if got := h.run(r.ID); got.Status != RunRunning || got.BudgetUSD != 6 {
		t.Fatalf("after top-up: %s budget %.2f", got.Status, got.BudgetUSD)
	}
	h.drive(8, 0.01, nil)
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
}

func TestStageBudgetIsLesserOfShareAndRemainder(t *testing.T) {
	h := newMandate(t)
	h.startResearch()
	h.tick()
	jobs := h.store.queuedJobs()
	in := asMap(jobs[0].Payload["input"])
	if b, _ := number(in["budget_usd"]); b < 0.0199 || b > 0.0201 { // 0.02 of 1.0
		t.Fatalf("scout budget %v", b)
	}
	h.work(0.9, nil)
	h.tick()
	jobs = h.store.queuedJobs()
	if len(jobs) == 0 {
		t.Fatal("expected researcher jobs")
	}
	total := 0.0
	for _, j := range jobs {
		b, _ := number(asMap(j.Payload["input"])["budget_usd"])
		total += b
	}
	if total > 0.1+1e-9 {
		t.Fatalf("researchers dispatched with %.4f, only 0.10 left", total)
	}
}

// Improve workflow helpers.

func validBrief() map[string]any {
	return map[string]any{"summary": "brief", "findings": []any{"f"}, "sources": []any{
		map[string]any{"url": "https://a.example/one", "retrieved_at": "2026-10-09T10:00:00Z", "excerpt": "e1"},
		map[string]any{"url": "https://b.example/two", "retrieved_at": "2026-10-09T10:00:00Z", "excerpt": "e2"},
		map[string]any{"url": "https://c.example/three", "retrieved_at": "2026-10-09", "excerpt": "e3"},
	}}
}

func briefCalls() []ToolCall {
	return []ToolCall{{Tool: "fetch", URL: "https://a.example/one"}, {Tool: "WebFetch", URL: "https://b.example/two/"}, {Tool: "read", URL: "https://c.example/three"}}
}

func validPlan() map[string]any {
	return map[string]any{"summary": "p", "code_map": []any{"core/internal/scoring/scoring.go: weights"}, "tests": []any{"go test ./internal/scoring"},
		"completion_criteria": []any{"spearman up"}}
}

func (h *testRig) startImprove() Run {
	h.t.Helper()
	p, _ := h.store.CreateProposal(h.ctx, Proposal{Title: "Raise primary weight", Metric: "spearman", ExpectedDelta: 0.01, ChangeKind: "weights",
		Scope: map[string]any{"weights": map[string]any{"primary": 1.2}}})
	r, err := h.eng.Start(h.ctx, "improve", StartRequest{ProposalID: p.ID})
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *testRig) approveOpen(runID string) {
	h.t.Helper()
	gates, _ := h.store.GatesForRun(h.ctx, runID)
	for _, g := range gates {
		if g.Status == GateOpen && g.Kind == GateKindApprove {
			if _, err := h.eng.DecideGate(h.ctx, g.ID, true, 0, "console", ""); err != nil {
				h.t.Fatal(err)
			}
		}
	}
}

// codeWork completes queued code commands with out(stage).
func (h *testRig) codeWork(out func(stage string) (map[string]any, []ToolCall)) {
	for _, c := range h.store.queuedCommands() {
		o, calls := out(c.Stage)
		h.store.completeCommand(c.ID, true, o, 0.1, calls...)
	}
}

func improveOutputs(patch map[string]any, brief map[string]any, calls []ToolCall) func(string) (map[string]any, []ToolCall) {
	return func(stage string) (map[string]any, []ToolCall) {
		switch stage {
		case "research":
			return brief, calls
		case "plan":
			return validPlan(), nil
		case "implement":
			return patch, nil
		case "test":
			return map[string]any{"ok": true, "log_tail": "ok  core/internal/scoring"}, nil
		}
		return nil, nil
	}
}

func (h *testRig) driveImprove(runID string, outs func(string) (map[string]any, []ToolCall)) {
	for i := 0; i < 12; i++ {
		h.tick()
		h.approveOpen(runID)
		h.work(0.01, nil)
		h.codeWork(outs)
	}
	h.tick()
}

func goodPatch() map[string]any {
	return map[string]any{"files": map[string]any{"core/internal/scoring/scoring.go": "package scoring\n"}, "summary": "weights"}
}

func TestImproveRunOpensPRWithComposedBody(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	h.driveImprove(r.ID, improveOutputs(goodPatch(), validBrief(), briefCalls()))
	got := h.run(r.ID)
	if got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	if asMap(got.State["proposer"])["skipped"] == nil {
		t.Fatal("proposer should be skipped when the run starts with a proposal")
	}
	if len(h.gh.calls) != 1 {
		t.Fatalf("PR calls %d", len(h.gh.calls))
	}
	ch := h.gh.calls[0]
	for _, want := range []string{"## Research brief", "https://a.example/one", "## Plan", "core/internal/scoring/scoring.go", "## Test log", "ok  core/internal/scoring", "## Eval", "too-few-items"} {
		if !strings.Contains(ch.Body, want) {
			t.Fatalf("PR body lacks %q:\n%s", want, ch.Body)
		}
	}
	if ch.Base != "main" || ch.Branch == "main" {
		t.Fatalf("base %s branch %s", ch.Base, ch.Branch)
	}
	if !containsStr(ch.Labels, "eval-failed") {
		t.Fatalf("labels %v: a too-few-items verdict must label eval-failed", ch.Labels)
	}
	p, _ := h.store.GetProposal(h.ctx, got.ProposalID)
	if p.Status != "pr_opened" || p.PRNumber != 7 || p.EvalVerdict != VerdictTooFewItems {
		t.Fatalf("proposal %+v", p)
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestImproveCrossCheckFailureStopsAtResearch(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	calls := briefCalls()[:2] // the session never opened c.example
	h.driveImprove(r.ID, improveOutputs(goodPatch(), validBrief(), calls))
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "research") || !strings.Contains(got.Error, "never opened") ||
		!strings.Contains(got.Error, "https://c.example/three") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	if h.store.stageRunCount(r.ID, "plan") != 0 || h.store.stageRunCount(r.ID, "implement") != 0 {
		t.Fatal("plan or implement ran after a failed research stage")
	}
	if len(h.gh.calls) != 0 {
		t.Fatal("PR opened")
	}
}

func TestImproveForbiddenPatchRefused(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	bad := map[string]any{"files": map[string]any{"secrets/anthropic_api_key": "x", "core/x.go": "y"}}
	h.driveImprove(r.ID, improveOutputs(bad, validBrief(), briefCalls()))
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "implement") || !strings.Contains(got.Error, "forbidden") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	if len(h.gh.calls) != 0 {
		t.Fatal("PR opened for a forbidden patch")
	}
}

func TestPRStageRefusesForbiddenPathOnItsOwn(t *testing.T) {
	// The implement validator is bypassed by writing the state directly:
	// the PR stage must still refuse.
	h := newMandate(t)
	run := &Run{ID: "run-x", Name: "improve", State: map[string]any{
		"research": validBrief(), "plan": validPlan(), "implement": map[string]any{"files": map[string]any{"trader/x.go": "y"}},
	}}
	def, _ := h.eng.reg.Get("improve")
	st, _ := def.Stage("pr")
	c := &tickCtx{run: run, def: def, v: newView(nil)}
	_, err := h.eng.openPR(h.ctx, c, *st, "mandate/improve-x")
	if !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), "trader") {
		t.Fatalf("err %v", err)
	}
	if len(h.gh.calls) != 0 {
		t.Fatal("client called")
	}
}

func TestImplementRequiresValidPlan(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	outs := func(stage string) (map[string]any, []ToolCall) {
		if stage == "plan" {
			return map[string]any{"summary": "p", "code_map": []any{}, "tests": []any{"t"}, "completion_criteria": []any{"c"}}, nil
		}
		return improveOutputs(goodPatch(), validBrief(), briefCalls())(stage)
	}
	h.driveImprove(r.ID, outs)
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "plan") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	if h.store.stageRunCount(r.ID, "implement") != 0 {
		t.Fatal("implement ran without a valid plan")
	}
}

func TestReadOnlyStagesGetNoWritingTools(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	for i := 0; i < 6; i++ {
		h.tick()
		h.approveOpen(r.ID)
	}
	cmds := h.store.queuedCommands()
	if len(cmds) != 1 || cmds[0].Stage != "research" {
		t.Fatalf("commands %+v", cmds)
	}
	for _, tool := range toList(cmds[0].Input["tools"]) {
		if writingTool(str(tool)) {
			t.Fatalf("research stage carries writing tool %v", tool)
		}
	}
	if cmds[0].Input["read_only"] != true {
		t.Fatal("research not marked read-only")
	}
}

func TestReadOnlyViolationFailsStage(t *testing.T) {
	h := newMandate(t)
	r := h.startImprove()
	for i := 0; i < 6; i++ {
		h.tick()
		h.approveOpen(r.ID)
	}
	c := h.store.queuedCommands()[0]
	h.store.completeCommand(c.ID, false, nil, 0.1)
	h.tick()
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "read-only") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
}

func TestImproveWeeklyBudgetRefused(t *testing.T) {
	h := newMandate(t)
	h.startImprove()
	h.startImprove() // 24 of 25 committed
	p, _ := h.store.CreateProposal(h.ctx, Proposal{Title: "t", Metric: "spearman", ChangeKind: "weights"})
	_, err := h.eng.Start(h.ctx, "improve", StartRequest{ProposalID: p.ID})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "weekly budget") {
		t.Fatalf("err %v", err)
	}
}

func TestImproveWithProposerCreatesProposal(t *testing.T) {
	h := newMandate(t)
	r, err := h.eng.Start(h.ctx, "improve", StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		h.tick()
		h.work(0.01, nil)
	}
	got := h.run(r.ID)
	if got.ProposalID == "" || got.Status != RunWaitingGate {
		t.Fatalf("proposal %q status %s", got.ProposalID, got.Status)
	}
	p, _ := h.store.GetProposal(h.ctx, got.ProposalID)
	if p.Source != "retro" || p.Metric != "spearman" {
		t.Fatalf("proposal %+v", p)
	}
}

func TestWeeklyWatch(t *testing.T) {
	h := newMandate(t)
	r, err := h.eng.Start(h.ctx, "weekly_watch", StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		h.tick()
		h.approveOpen(r.ID)
		h.work(0.01, nil)
	}
	got := h.run(r.ID)
	if got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	if n := len(toList(asMap(got.State["fetch"])["changed"])); n != 6 {
		t.Fatalf("changed %d", n)
	}
	if ids := toList(asMap(got.State["propose"])["proposal_ids"]); len(ids) != 1 {
		t.Fatalf("proposals %v", ids)
	}
}
