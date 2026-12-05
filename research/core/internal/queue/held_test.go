package queue

import (
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

// A job whose section is paused waits with that reason and is not in line;
// other kinds keep flowing. Pause everything blocks the line.
func TestBuildHoldsPausedKinds(t *testing.T) {
	now := time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)
	in := Input{Now: now, Env: Env{Lanes: 1, Paused: map[string]string{"research": "Deep research"}}, Queued: []Job{
		{ID: "a", Kind: "research", Subject: "NEAR", Priority: 3, Status: "queued", QueuedBy: ByYou, CreatedAt: now.Add(-time.Hour)},
		{ID: "b", Kind: "scout", Subject: "PEPE", Priority: 1, Status: "queued", CreatedAt: now.Add(-time.Minute)},
	}}
	b := Build(in)
	if b.NextTotal != 1 || b.Next[0].ID != "b" {
		t.Fatalf("in line %+v", b.Next)
	}
	if b.WaitTotal != 1 || !b.Waiting[0].Held || b.Waiting[0].Reason != "Deep research is paused" || b.Waiting[0].CanFront {
		t.Fatalf("waiting %+v", b.Waiting)
	}
	if s := SpotOf(b, "a"); s == nil || s.Words != "Waiting: deep research is paused" {
		t.Fatalf("spot %+v", s)
	}
	in.Env.PausedAll = true
	b = Build(in)
	if b.Blocked == "" || b.Next[0].StartsInS != nil {
		t.Fatalf("pause everything: blocked %q", b.Blocked)
	}
}

// A job whose stage reached its daily budget (migration 0033) waits with
// the budget's words and the reset time, apart from a paused one; the other
// stages keep flowing. A pause wins over a budget.
func TestBuildHoldsBudgetedKinds(t *testing.T) {
	now := time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)
	hold := controls.Hold{Stage: "scout", Label: "Scouting", Reason: "Scouting reached its $0.10 for today",
		Sentence: "Scouting reached its $0.10 for today, so it waits until 00:00 UTC (1:00 pm NZ)."}
	in := Input{Now: now, Env: Env{Lanes: 1, Budgeted: map[string]controls.Hold{"scout": hold}}, Queued: []Job{
		{ID: "a", Kind: "scout", Subject: "PEPE", Priority: 1, Status: "queued", CreatedAt: now.Add(-time.Hour)},
		{ID: "b", Kind: "research", Subject: "NEAR", Priority: 1, Status: "queued", CreatedAt: now.Add(-time.Minute)},
	}}
	b := Build(in)
	if b.NextTotal != 1 || b.Next[0].ID != "b" {
		t.Fatalf("in line %+v", b.Next)
	}
	w := b.Waiting[0]
	if !w.Held || !w.Budget || w.Stage != "Scouting" || w.Reason != hold.Reason || w.Sentence != hold.Sentence {
		t.Fatalf("waiting %+v", w)
	}
	if s := SpotOf(b, "a"); s == nil || s.Words != "Waiting: scouting reached its $0.10 for today" {
		t.Fatalf("spot %+v", s)
	}
	in.Env.Paused = map[string]string{"scout": "Scouting"}
	if w := Build(in).Waiting[0]; w.Budget || w.Reason != "Scouting is paused" {
		t.Fatalf("paused and at budget: %+v", w)
	}
}
