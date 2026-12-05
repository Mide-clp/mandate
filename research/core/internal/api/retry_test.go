package api

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Try this step again: which step each deep dive and each session maps to,
// what it redoes and keeps, and the sentences, without a database. The
// shapes are synthetic; rheaShape is the run of 11 Oct 2026 (run 0faf121a)
// that stopped at the final review on a schema error after its researchers
// and the devil's advocate had finished.

func rheaShape() retryBundle {
	return retryBundle{
		ID: "b1", SubjectID: "s1", Subject: "Rhea Dex", JobID: "j1", JobKind: "research", JobStatus: "failed", Status: "failed",
		Error:    "ValidationError: 4 validation errors for Report\nscenarios.0.assumption\n  Field required",
		Expected: []string{"project", "social", "narrative", "onchain"},
		Current:  map[string]string{"project": "project-v4", "social": "social-v5", "narrative": "narrative-v5", "contrarian": "contrarian-v4"},
		Runs: []retryRun{
			{ID: "r0", Role: "onchain", Status: "skipped", Error: "skipped: chain near is not covered by the data tools"},
			{ID: "r1", Role: "project", Status: "done", Version: "project-v4", Report: true},
			{ID: "r2", Role: "social", Status: "done", Version: "social-v5", Report: true},
			{ID: "r3", Role: "narrative", Status: "done", Version: "narrative-v5", Report: true},
			{ID: "r4", Role: "contrarian", Status: "done", Version: "contrarian-v4", Report: true},
			{ID: "r5", Role: "synthesis", Status: "failed", Error: "ValidationError: 4 validation errors for Report"},
		},
	}
}

func TestRheaShapeMapsToTheFinalReviewAlone(t *testing.T) {
	p, err := planBundle(rheaShape(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != StepSynthesis || !reflect.DeepEqual(p.Runs, []string{"synthesis"}) {
		t.Fatalf("plan = %+v", p)
	}
	if !reflect.DeepEqual(p.Kept, []string{"project", "social", "narrative", "contrarian"}) {
		t.Fatalf("kept = %v", p.Kept)
	}
	if !reflect.DeepEqual(p.Parts, []settings.StepPart{{Task: "compile", Sessions: 1}}) {
		t.Fatalf("parts = %v", p.Parts)
	}
	if got := keptClause(p.Kept); got != "the work of 3 researchers and the devil's advocate is kept" {
		t.Fatal(got)
	}
	w := bundleWhy(rheaShape(), p)
	if w == nil || w.Cause != "The final review's answer was missing fields the report needs" || !strings.HasPrefix(w.Raw, "ValidationError") {
		t.Fatalf("why = %+v", w)
	}
}

func TestFailedResearchersRunAgainWithWhatFollowsThem(t *testing.T) {
	b := rheaShape()
	b.Runs = []retryRun{
		{Role: "project", Status: "done", Version: "project-v4", Report: true},
		{Role: "social", Status: "done", Version: "social-v5", Report: true},
		{Role: "narrative", Status: "failed", Error: "no JSON object in the final answer (final answer truncated at 16000 tokens)"},
	}
	b.Error = "2 researcher(s) failed, 24 claims"
	p, err := planBundle(b, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != StepFailedRoles {
		t.Fatalf("step = %s", p.Step)
	}
	if !reflect.DeepEqual(p.Runs, []string{"narrative", "onchain", "contrarian", "synthesis"}) || !reflect.DeepEqual(p.Kept, []string{"project", "social"}) {
		t.Fatalf("plan = %+v", p)
	}
	want := []settings.StepPart{{Task: "agent_research", Sessions: 2}, {Task: "contrarian", Sessions: 1}, {Task: "compile", Sessions: 1}}
	if !reflect.DeepEqual(p.Parts, want) {
		t.Fatalf("parts = %v", p.Parts)
	}
	if w := bundleWhy(b, p); w == nil || w.Cause != "Too many researchers stopped before they finished" {
		t.Fatalf("why = %+v", w)
	}
	// the final review alone is asked for: it reads the two that finished
	s, err := planBundle(b, StepSynthesis, "")
	if err != nil || s.Step != StepSynthesis || !reflect.DeepEqual(s.Kept, []string{"project", "social"}) {
		t.Fatalf("synthesis plan = %+v %v", s, err)
	}
}

func TestAPartialDeepDiveRerunsOnlyTheRoleThatStopped(t *testing.T) {
	b := rheaShape()
	b.Status, b.HasReport, b.Error = "done", true, ""
	b.Runs = []retryRun{
		{Role: "project", Status: "done", Version: "project-v4", Report: true},
		{Role: "social", Status: "done", Version: "social-v5", Report: true},
		{Role: "narrative", Status: "done", Version: "narrative-v5", Report: true},
		{Role: "onchain", Status: "failed", Error: "Timed out"},
		{Role: "contrarian", Status: "done", Version: "contrarian-v4", Report: true},
		{Role: "synthesis", Status: "done", Report: true},
	}
	p, err := planBundle(b, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != StepFailedRoles || !reflect.DeepEqual(p.Runs, []string{"onchain", "synthesis"}) {
		t.Fatalf("plan = %+v", p)
	}
	if !reflect.DeepEqual(p.Parts, []settings.StepPart{{Task: "agent_research", Sessions: 1}, {Task: "compile", Sessions: 1}}) {
		t.Fatalf("parts = %v", p.Parts)
	}
	if _, err := planBundle(b, StepSynthesis, ""); !isBlocked(err, "already wrote a report") {
		t.Fatalf("synthesis on a reported deep dive: %v", err)
	}
	// finished whole: nothing to run
	b.Runs[3] = retryRun{Role: "onchain", Status: "done", Version: "x", Report: true}
	b.Current["onchain"] = "x"
	if _, err := planBundle(b, "", ""); !isBlocked(err, "no failed step") {
		t.Fatalf("finished deep dive: %v", err)
	}
}

func TestChangedInstructionsRunAgainUnderFailedRolesOnly(t *testing.T) {
	b := rheaShape()
	b.Current["project"] = "project-v5"
	p, err := planBundle(b, "", "")
	if err != nil || p.Step != StepSynthesis {
		t.Fatalf("a stale role does not stop the cheap final review: %+v %v", p, err)
	}
	f, err := planBundle(b, StepFailedRoles, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Runs, []string{"project", "synthesis"}) || !reflect.DeepEqual(f.Kept, []string{"social", "narrative", "contrarian"}) {
		t.Fatalf("plan = %+v", f)
	}
}

func TestOneRoleIsTheReopenAndNamesEveryRoleThatRuns(t *testing.T) {
	b := rheaShape()
	b.Runs = []retryRun{
		{Role: "project", Status: "failed", Error: "Timed out"},
		{Role: "social", Status: "failed", Error: "Timed out"},
		{Role: "narrative", Status: "done", Version: "narrative-v5", Report: true},
	}
	p, err := planBundle(b, StepRole, "project")
	if err != nil {
		t.Fatal(err)
	}
	if p.Step != StepRole || p.Role != "project" || !reflect.DeepEqual(p.Runs, []string{"project", "social", "onchain", "contrarian", "synthesis"}) {
		t.Fatalf("plan = %+v", p)
	}
	if storedStep(p.Step) != StepFailedRoles {
		t.Fatal("one role is stored as the failed roles job")
	}
	if _, err := planBundle(b, StepRole, "narrative"); !isBlocked(err, "The market story researcher finished") {
		t.Fatalf("a finished role: %v", err)
	}
	var bad retryBad
	if _, err := planBundle(b, StepRole, "astrologer"); !errors.As(err, &bad) {
		t.Fatalf("unknown role: %v", err)
	}
	if _, err := planBundle(b, StepRole, ""); !errors.As(err, &bad) {
		t.Fatalf("no role: %v", err)
	}
	if _, err := planBundle(b, "everything", ""); !errors.As(err, &bad) {
		t.Fatalf("unknown step: %v", err)
	}
	b.Runs = append(b.Runs, retryRun{Role: "onchain", Status: "skipped"})
	if _, err := planBundle(b, StepRole, "onchain"); !isBlocked(err, "left out") {
		t.Fatalf("a skipped role: %v", err)
	}
}

func TestStepsThatCannotRun(t *testing.T) {
	for status, want := range map[string]string{"running": "running now", "waiting": "waiting for an AI service", "queued": "queued again already"} {
		b := rheaShape()
		b.Status = status
		if _, err := planBundle(b, "", ""); !isBlocked(err, want) {
			t.Fatalf("%s: %v", status, err)
		}
	}
	b := rheaShape()
	b.Runs = []retryRun{{Role: "project", Status: "failed"}, {Role: "social", Status: "failed"}}
	if _, err := planBundle(b, StepSynthesis, ""); !isBlocked(err, "nothing to read") {
		t.Fatalf("synthesis with no researcher done: %v", err)
	}
	b.JobKind = "stage"
	if _, err := planBundle(b, StepFailedRoles, ""); !isBlocked(err, "not started by a research job") {
		t.Fatalf("failed roles without a research job: %v", err)
	}
}

func TestEachSessionMapsToItsStep(t *testing.T) {
	cases := []struct {
		t          retryRunTarget
		step, role string
		ok         bool
	}{
		{retryRunTarget{BundleID: "b", Role: "synthesis"}, StepSynthesis, "", true},
		{retryRunTarget{BundleID: "b", Role: "onchain"}, StepRole, "onchain", true},
		{retryRunTarget{BundleID: "b", Role: "contrarian"}, StepRole, "contrarian", true},
		{retryRunTarget{JobKind: "scout", CandidateID: "c"}, StepScout, "", true},
		{retryRunTarget{Model: "code:gate", GateCandidate: "c"}, StepGate, "", true},
		{retryRunTarget{JobKind: "research_single"}, "", "", false},
		{retryRunTarget{JobKind: "thesis_build"}, "", "", false},
	}
	for _, c := range cases {
		step, role, ok := runStep(c.t)
		if step != c.step || role != c.role || ok != c.ok {
			t.Fatalf("%+v: got %s %s %v", c.t, step, role, ok)
		}
	}
}

func TestCandidateSteps(t *testing.T) {
	f, tr := false, true
	if candidateBlocked(retryCandidate{Status: "dropped", GatePassed: &tr}, StepScout) != "" {
		t.Fatal("a candidate the scout dropped goes back to the scout")
	}
	if candidateBlocked(retryCandidate{Status: "gated", GatePassed: &tr}, StepScout) != "" {
		t.Fatal("a candidate whose scout stopped goes back to the scout")
	}
	if !strings.Contains(candidateBlocked(retryCandidate{Status: "dropped", GatePassed: &f}, StepScout), "safety checks dropped it") {
		t.Fatal("a gate drop is not the scout's")
	}
	if candidateBlocked(retryCandidate{Status: "dropped", GatePassed: &f}, StepGate) != "" {
		t.Fatal("a gate drop can be checked again")
	}
	if !strings.Contains(candidateBlocked(retryCandidate{Status: "picked", GatePassed: &tr}, StepGate), "passed") {
		t.Fatal("a passed candidate is not checked again")
	}
	if !strings.Contains(candidateBlocked(retryCandidate{Status: "picked", GatePassed: &tr}, StepScout), "picked it already") {
		t.Fatal("a picked candidate is not scouted again")
	}
}

func TestRetryWords(t *testing.T) {
	d := func(s string) *decimal.Decimal { v := decimal.RequireFromString(s); return &v }
	for in, want := range map[string]string{"0.0508": "about 5 cents", "0.004": "about $0.004", "0.00032": "about $0.0003",
		"0.012": "about 1 cent", "1.2": "about $1.20"} {
		if got := costWords(d(in)); got != want {
			t.Fatalf("%s: %s", in, got)
		}
	}
	q := settings.DeepDiveQuote{USD: d("0.0508"), Model: "DeepSeek V4 Pro"}
	if got := costClause(q); got != "about 5 cents with DeepSeek V4 Pro" {
		t.Fatal(got)
	}
	if got := costClause(settings.DeepDiveQuote{Model: "DeepSeek V4 Pro"}); !strings.Contains(got, "not known yet") || !strings.Contains(got, "runs with DeepSeek V4 Pro") {
		t.Fatal(got)
	}
	if got := stateLines(settings.DeepDiveQuote{AllOff: true, Waiting: true}, false); !strings.HasPrefix(got[0], "No AI service is on: it waits in the queue") {
		t.Fatal(got)
	}
	if got := stateLines(settings.DeepDiveQuote{KillSwitch: true}, false); len(got) != 1 || !strings.Contains(got[0], "kill switch") {
		t.Fatal(got)
	}
	for _, s := range []string{keptClause(nil), keptClause([]string{"project"}), costClause(q)} {
		if strings.ContainsAny(s, "–—") {
			t.Fatalf("dash in %q", s)
		}
	}
}

func isBlocked(err error, part string) bool {
	var b retryBlocked
	return errors.As(err, &b) && strings.Contains(b.why, part)
}

// The tape says what you queued again and what it is expected to cost, with
// a blank cost column (nothing is spent yet); taking it back is a cancel row.
func TestRetryRowsOnTheTape(t *testing.T) {
	r := narrate.Render(narrate.Event{Actor: events.ActorYou, Verb: events.Retried, Entity: "bundle", EntityID: "b1",
		Payload: map[string]any{"step": "synthesis", "what": "the final review", "subject": "Rhea Dex", "expected": "about 5 cents with DeepSeek V4 Pro"}})
	if r.Sentence != "You queued the final review again for Rhea Dex (about 5 cents with DeepSeek V4 Pro)" || r.Cost != "" {
		t.Fatalf("%q cost %q", r.Sentence, r.Cost)
	}
	u := narrate.Render(narrate.Event{Actor: events.ActorYou, Verb: events.Cancelled, Entity: "job", EntityID: "0b6f3f8e-0000-0000-0000-000000000000",
		Payload: map[string]any{"subject": "Rhea Dex", "queued_min": 0}})
	if !strings.HasPrefix(u.Sentence, "You cancelled job") || !strings.Contains(u.Sentence, "Rhea Dex") {
		t.Fatal(u.Sentence)
	}
}
