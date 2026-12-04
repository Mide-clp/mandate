package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
)

// A check-up's facts and answers and a team's never cross: a team cannot
// read a check-up's fact or the answer only a check-up used, and a
// check-up reads only its own facts and the answers behind them.
func TestCheckupScope(t *testing.T) {
	s := freshStore(t)
	ctx := context.Background()
	team, err := s.CreateTeam(ctx, "Team A", "MuLtisigAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", 0, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	cu, err := s.CreateCheckup(ctx, "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", nil, "req")
	if err != nil {
		t.Fatal(err)
	}
	if len(cu.ID) < 22 || cu.Status != CheckupWorking {
		t.Fatalf("new check-up %+v", cu)
	}
	now := time.Now().UTC()
	answer := func(body string) string {
		a := cg.Answer{Endpoint: "/simple/price", URL: "/simple/price?" + body, Status: 200, Body: []byte(`{"x":"` + body + `"}`), FetchedAt: now}
		a.Hash = body + "-hash"
		if err := s.SaveAnswer(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a.Hash
	}
	teamHash, cuHash, sharedHash := answer("team"), answer("checkup"), answer("shared")
	v := 1.0
	teamFact, _ := s.AddDraft(ctx, Scope{TeamID: team.ID}, cg.Draft{Name: "price", Subject: "m", Unit: "usd", Value: &v, AsOf: now, ResponseHash: teamHash})
	teamShared, _ := s.AddDraft(ctx, Scope{TeamID: team.ID}, cg.Draft{Name: "price", Subject: "m", Unit: "usd", Value: &v, AsOf: now, ResponseHash: sharedHash})
	cuFact, err := s.AddDraft(ctx, Scope{CheckupID: cu.ID}, cg.Draft{Name: "price", Subject: "m", Unit: "usd", Value: &v, AsOf: now, ResponseHash: cuHash})
	if err != nil {
		t.Fatal(err)
	}
	cuShared, _ := s.AddDraft(ctx, Scope{CheckupID: cu.ID}, cg.Draft{Name: "price", Subject: "m", Unit: "usd", Value: &v, AsOf: now, ResponseHash: sharedHash})
	derived, _ := s.AddDerived(ctx, Scope{CheckupID: cu.ID}, Derived{Name: "total", Subject: "t", Unit: "usd", Value: &v, Parents: []int64{cuFact, teamFact}})

	if _, err := s.GetFact(ctx, team.ID, cuFact); !errors.Is(err, ErrNotFound) {
		t.Fatalf("team read a check-up fact: %v", err)
	}
	if refs, _ := s.FactRefs(ctx, team.ID, []int64{cuFact, teamFact}); len(refs) != 1 {
		t.Fatalf("team fact refs %v", refs)
	}
	if _, err := s.CheckupFact(ctx, cu.ID, teamFact); !errors.Is(err, ErrNotFound) {
		t.Fatalf("check-up read a team fact: %v", err)
	}
	f, err := s.CheckupFact(ctx, cu.ID, derived)
	if err != nil || len(f.Parents) != 1 || f.Parents[0].ID != cuFact {
		t.Fatalf("check-up fact %+v %v (the team's parent must be left out)", f.Parents, err)
	}
	if _, err := s.GetResponse(ctx, team.ID, cuHash); !errors.Is(err, ErrNotFound) {
		t.Fatalf("team read a check-up's answer: %v", err)
	}
	if _, err := s.GetResponse(ctx, team.ID, sharedHash); err != nil {
		t.Fatalf("team could not read its own answer that a check-up also used: %v", err)
	}
	if _, err := s.CheckupResponse(ctx, cu.ID, teamHash); !errors.Is(err, ErrNotFound) {
		t.Fatalf("check-up read a team's answer: %v", err)
	}
	if r, err := s.CheckupResponse(ctx, cu.ID, cuHash); err != nil || r.Hash != cuHash {
		t.Fatalf("check-up answer %v", err)
	}
	_, _ = teamShared, cuShared

	// A reused check-up opens the first one's facts; another check-up does not.
	if err := s.FinishCheckup(ctx, cu.ID, map[string]any{"ok": true}); err != nil {
		t.Fatal(err)
	}
	recent, err := s.RecentCheckup(ctx, cu.Address, nil, now.Add(-15*time.Minute))
	if err != nil || recent.ID != cu.ID {
		t.Fatalf("recent %v %v", recent.ID, err)
	}
	spend := 100.0
	if _, err := s.RecentCheckup(ctx, cu.Address, &spend, now.Add(-15*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a check-up with another monthly spend was reused: %v", err)
	}
	re, err := s.ReuseCheckup(ctx, recent, "req2")
	if err != nil || re.ID == cu.ID || re.Status != CheckupReady {
		t.Fatalf("reuse %+v %v", re, err)
	}
	if _, err := s.CheckupFact(ctx, re.ID, cuFact); err != nil {
		t.Fatalf("reused check-up fact: %v", err)
	}
	other, _ := s.CreateCheckup(ctx, "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", nil, "req")
	if _, err := s.CheckupFact(ctx, other.ID, cuFact); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another check-up read this one's fact: %v", err)
	}
	if n, _ := s.CheckupsSince(ctx, "req", now.Add(-time.Hour)); n != 2 {
		t.Fatalf("requester count %d, want 2", n)
	}
	if n, _ := s.AbandonCheckups(ctx, "stopped"); n != 1 {
		t.Fatalf("abandoned %d, want 1", n)
	}
}
