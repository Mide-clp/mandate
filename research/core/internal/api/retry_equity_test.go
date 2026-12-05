package api

import (
	"reflect"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/roles"
)

// A stock's deep dive (fictional: Harbor Lantern Systems) where the
// fundamentals analyst failed: the retry keeps the equity devil's advocate
// (contrarian_equity) instead of calling it missing, reruns only the
// fundamentals and the final review, and names the roles plainly.
func stockShape() retryBundle {
	return retryBundle{
		ID: "b2", SubjectID: "s2", Subject: "Harbor Lantern Systems", JobID: "j2", JobKind: "research", JobStatus: "failed", Status: "failed",
		Market: roles.Equity, Expected: expectedFor(retryBundle{Market: roles.Equity}, []string{"project", "social"}),
		Runs: []retryRun{
			{ID: "r1", Role: "business", Status: "done", Report: true},
			{ID: "r2", Role: "fundamentals", Status: "failed", Error: "Timed out"},
			{ID: "r3", Role: "ownership", Status: "done", Report: true},
			{ID: "r4", Role: "news", Status: "done", Report: true},
			{ID: "r5", Role: "technicals", Status: "done", Report: true},
			{ID: "r6", Role: "contrarian_equity", Status: "done", Report: true},
			{ID: "r7", Role: "synthesis", Status: "failed", Error: "stopped"},
		},
	}
}

func TestStockRetryKeepsTheEquityDevilsAdvocate(t *testing.T) {
	b := stockShape()
	if !reflect.DeepEqual(b.Expected, []string{"business", "fundamentals", "ownership", "news"}) {
		t.Fatalf("expected = %v", b.Expected)
	}
	st := rolesOf(b)
	if st.Contrarian != "done" {
		t.Fatalf("contrarian state = %s", st.Contrarian)
	}
	p, err := planBundle(b, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Runs, []string{"fundamentals", "synthesis"}) {
		t.Fatalf("runs = %v", p.Runs)
	}
	if !reflect.DeepEqual(p.Kept, []string{"business", "ownership", "news", "contrarian_equity"}) {
		t.Fatalf("kept = %v", p.Kept)
	}
	if got := keptClause(p.Kept); got != "the work of 3 researchers and the devil's advocate is kept" {
		t.Fatal(got)
	}
	if got := andList(nouns([]string{"fundamentals", "contrarian_equity", "synthesis"})); got != "the fundamentals analyst, the devil's advocate and the final review" {
		t.Fatal(got)
	}
	if _, err := planBundle(b, StepRole, "contrarian_equity"); err == nil {
		t.Fatal("a finished equity devil's advocate should be kept, not run again")
	}
	if _, err := planBundle(b, StepRole, "onchain"); err == nil {
		t.Fatal("a crypto role is not a stock's")
	}
	if _, err := planBundle(b, StepRole, "fundamentals"); err != nil {
		t.Fatal(err)
	}
}
