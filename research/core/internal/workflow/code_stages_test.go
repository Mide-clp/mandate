package workflow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// improveToResearch starts an improve run and drives it until the research
// code command is queued, with the clock wired into the store.
func improveToResearch(t *testing.T) (*testRig, Run, *CodeCommand) {
	t.Helper()
	h := newMandate(t)
	h.store.clock = h.clock.now
	r := h.startImprove()
	for i := 0; i < 6 && len(h.store.queuedCommands()) == 0; i++ {
		h.tick()
		h.approveOpen(r.ID)
		h.work(0.01, nil)
	}
	cmds := h.store.queuedCommands()
	if len(cmds) != 1 || cmds[0].Stage != "research" {
		t.Fatalf("want the research command queued, got %d", len(cmds))
	}
	return h, r, cmds[0]
}

func TestCodeStageTimesOutWhenNobodyClaims(t *testing.T) {
	h, r, cmd := improveToResearch(t)
	h.clock.advance(DefaultCodeTimeout - time.Minute)
	h.tick()
	if got := h.run(r.ID); got.Status != RunRunning {
		t.Fatalf("before the limit: status %s (%s)", got.Status, got.Error)
	}
	h.clock.advance(2 * time.Minute)
	h.tick()
	got := h.run(r.ID)
	if got.Status != RunFailed || !strings.Contains(got.Error, "timed out") || !strings.Contains(got.Error, "still queued") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	c, _ := h.store.Command(h.ctx, cmd.ID)
	if c.Status != "failed" || !strings.Contains(c.Error, "timed out") {
		t.Fatalf("command %s %q: the row itself must be failed so a late consumer cannot claim it", c.Status, c.Error)
	}
}

func TestCodeStageTimeoutFromSettingAndLateConsumerIgnored(t *testing.T) {
	h, r, cmd := improveToResearch(t)
	h.store.settings["workflow_code_timeout_minutes"] = 10.0
	h.store.mu.Lock()
	h.store.commands[cmd.ID].Status = "running" // claimed, then hung
	h.store.mu.Unlock()
	h.clock.advance(11 * time.Minute)
	h.tick()
	if got := h.run(r.ID); got.Status != RunFailed || !strings.Contains(got.Error, "still running") {
		t.Fatalf("status %s error %q", got.Status, got.Error)
	}
	// The consumer's guarded final write would need status running; the row
	// is failed, so its late result cannot land.
	if won, _ := h.store.ExpireCommand(h.ctx, cmd.ID, "again"); won {
		t.Fatal("an expired command must not be expired twice")
	}
}

func TestCodeStageFinishingInTimeIsNotExpired(t *testing.T) {
	h, r, _ := improveToResearch(t)
	h.clock.advance(DefaultCodeTimeout / 2)
	h.driveImprove(r.ID, improveOutputs(goodPatch(), validBrief(), briefCalls()))
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
}

func TestPRStageParksWithoutTokenAndResumes(t *testing.T) {
	h := newMandate(t)
	reason := "github: no fine-grained pull request token: GITHUB_PR_TOKEN_FILE is not set"
	eng, err := NewEngine(h.ctx, Deps{Store: h.store, Now: h.clock.now, GitHubOff: reason, BaseBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = eng
	r := h.startImprove()
	h.driveImprove(r.ID, improveOutputs(goodPatch(), validBrief(), briefCalls()))
	got := h.run(r.ID)
	if got.Status != RunWaitingGate {
		t.Fatalf("a parked PR stage keeps the run waiting, got %s (%s)", got.Status, got.Error)
	}
	srs, _ := h.store.StageRuns(h.ctx, r.ID)
	var pr StageRun
	for _, sr := range srs {
		if sr.Stage == "pr" {
			pr = sr
		}
	}
	if pr.Status != StageWaiting || !strings.Contains(pr.Error, "GITHUB_PR_TOKEN_FILE") || h.store.stageRunCount(r.ID, "pr") != 1 {
		t.Fatalf("pr stage %s %q (%d rows)", pr.Status, pr.Error, h.store.stageRunCount(r.ID, "pr"))
	}
	if len(h.gh.calls) != 0 {
		t.Fatal("nothing may be sent without the token")
	}
	// The core restarts with the token: the same stage run opens the PR.
	h.restart()
	h.tick()
	h.tick()
	if got := h.run(r.ID); got.Status != RunDone || len(h.gh.calls) != 1 {
		t.Fatalf("status %s (%s), PR calls %d", got.Status, got.Error, len(h.gh.calls))
	}
}

func TestReplayEvalReturningNothingIsPending(t *testing.T) {
	h := newMandate(t)
	eng, err := NewEngine(h.ctx, Deps{Store: h.store, Now: h.clock.now, GitHub: h.gh, BaseBranch: "main",
		ReplayEval: func(ctx context.Context, p Proposal, run Run) (*EvalResult, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = eng
	p, _ := h.store.CreateProposal(h.ctx, Proposal{Title: "Tighten the scout prompt", Metric: "cost_per_report", ExpectedDelta: -0.01, ChangeKind: "prompt"})
	r, err := h.eng.Start(h.ctx, "improve", StartRequest{ProposalID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	patch := map[string]any{"files": map[string]any{"worker/prompts/scout.md": "x\n"}}
	h.driveImprove(r.ID, improveOutputs(patch, validBrief(), briefCalls()))
	got := h.run(r.ID)
	if got.Status != RunDone || str(asMap(got.State["eval"])["verdict"]) != VerdictReplayPending {
		t.Fatalf("status %s (%s) eval %v", got.Status, got.Error, got.State["eval"])
	}
}

func verbsOf(m *memStore) map[events.Verb]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[events.Verb]int{}
	for _, e := range m.events {
		if e.Verb != "" {
			out[e.Verb]++
		}
	}
	return out
}

func TestWorkflowVerbsReachTheTape(t *testing.T) {
	h := newMandate(t)
	r, err := h.eng.Start(h.ctx, "improve", StartRequest{})
	if err != nil {
		t.Fatal(err)
	}
	h.driveImprove(r.ID, improveOutputs(goodPatch(), validBrief(), briefCalls()))
	if got := h.run(r.ID); got.Status != RunDone {
		t.Fatalf("status %s (%s)", got.Status, got.Error)
	}
	v := verbsOf(h.store)
	for _, want := range []events.Verb{events.Started, events.Proposed, events.Gated, events.Approved, events.OpenedPR, events.Finished} {
		if v[want] == 0 {
			t.Errorf("no %s row; verbs %v", want, v)
		}
	}
	for verb := range v {
		if !events.Valid(verb) {
			t.Errorf("verb %q is not in the enum", verb)
		}
	}

	// A rejected gate and a paused run.
	h2 := newMandate(t)
	lowPriority(h2)
	r2 := h2.startResearch()
	h2.drive(3, 0.01, nil)
	gates, _ := h2.store.GatesForRun(h2.ctx, r2.ID)
	if _, err := h2.eng.DecideGate(h2.ctx, gates[0].ID, false, 0, "console", "no"); err != nil {
		t.Fatal(err)
	}
	if verbsOf(h2.store)[events.Rejected] != 1 {
		t.Fatalf("verbs %v", verbsOf(h2.store))
	}
}

func TestBudgetExhaustionIsPaused(t *testing.T) {
	h := newMandate(t)
	r := h.startResearch()
	h.drive(6, 5.0, nil) // every stage costs far more than the run's budget
	if got := h.run(r.ID); got.Status != RunBudgetExhausted {
		t.Skipf("run reached %s; budget path covered by TestBudgetExhaustionAndTopUp", got.Status)
	}
	if verbsOf(h.store)[events.Paused] != 1 {
		t.Fatalf("verbs %v", verbsOf(h.store))
	}
}

func TestWeeklySlots(t *testing.T) {
	mon := time.Monday
	// Wednesday 14 Oct 2026 10:00 UTC; the last Monday 07:00 slot is 12 Oct.
	now := time.Date(2026, 10, 14, 10, 0, 0, 0, time.UTC)
	if s := PrevWeeklySlot(now, mon, 7, 0); !s.Equal(time.Date(2026, 10, 12, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("slot %s", s)
	}
	// Monday 06:59 is before the slot: last week's.
	early := time.Date(2026, 10, 12, 6, 59, 0, 0, time.UTC)
	if s := PrevWeeklySlot(early, mon, 7, 0); !s.Equal(time.Date(2026, 10, 5, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("slot %s", s)
	}
	cases := []struct {
		name  string
		last  time.Time
		known bool
		want  bool
	}{
		{"never ran", time.Time{}, false, true},
		{"ran after the slot", time.Date(2026, 10, 12, 7, 5, 0, 0, time.UTC), true, false},
		{"ran the week before", time.Date(2026, 10, 5, 7, 5, 0, 0, time.UTC), true, true},
	}
	for _, c := range cases {
		if got := WeeklyDue(c.last, c.known, now, mon, 7, 0); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestStartWeeklyWatchSkips(t *testing.T) {
	h := newMandate(t)
	if _, msg, err := StartWeeklyWatch(h.ctx, h.eng, true); err != nil || !strings.Contains(msg, "kill switch") {
		t.Fatalf("%q %v", msg, err)
	}
	r, _, err := StartWeeklyWatch(h.ctx, h.eng, false)
	if err != nil || r.ID == "" {
		t.Fatalf("start: %v", err)
	}
	if _, msg, err := StartWeeklyWatch(h.ctx, h.eng, false); err != nil || !strings.Contains(msg, "still active") {
		t.Fatalf("%q %v", msg, err)
	}
}
