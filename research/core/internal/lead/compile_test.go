package lead

import (
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/workflow"
)

func TestCompileFollowsTheFlow(t *testing.T) {
	steps := []stepRow{
		{ID: "p1", Action: "research", Status: "accepted", Seq: 1},
		{ID: "p2", Action: "thesis_rebuild", Status: "accepted", Seq: 2, DependsOn: []int{1}, ReviewGate: true},
		{ID: "p3", Action: "watchlist_add", Status: "denied", Seq: 3, DependsOn: []int{2}},
	}
	d := Compile("c1", steps)
	if err := workflow.ParseInline(d, workflow.DefaultAgents); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, s := range d.Stages {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "step_1,step_2,review_2,step_3" {
		t.Fatalf("stages %v", names)
	}
	s3, _ := d.Stage("step_3")
	if s3.SkipIf != "true" || s3.DependsOn[0] != "review_2" {
		t.Fatalf("step 3 %+v", s3)
	}
	s2, _ := d.Stage("step_2")
	if s2.DependsOn[0] != "step_1" || s2.Config["proposal_id"] != "p2" {
		t.Fatalf("step 2 %+v", s2)
	}
	// a denied gated step leaves no gate, and its dependant points at it
	steps[1].Status = "denied"
	d = Compile("c1", steps)
	if _, ok := d.Stage("review_2"); ok {
		t.Fatal("a gate after a denied step")
	}
	s3, _ = d.Stage("step_3")
	if s3.DependsOn[0] != "step_2" {
		t.Fatalf("step 3 deps %v", s3.DependsOn)
	}
	if err := workflow.ParseInline(d, workflow.DefaultAgents); err != nil {
		t.Fatal(err)
	}
}
