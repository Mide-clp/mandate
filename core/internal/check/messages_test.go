package check

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

// F31: a clause that stays breached for ten checks sends one message, and
// the message is announced on the team's stream.
func TestStayingBreachedSendsOneMessage(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 1, 5, 0, 0, time.UTC)
	r := &Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		AgentFor: func(context.Context, int64) string { return sc.Agent }, Window: time.Hour, BreachBudgetUSD: 1.5,
		Now: func() time.Time { return now }}
	for i := 0; i < 12; i++ { // breached from the third check on: ten breached checks
		if _, err := r.Run(ctx, team, "scheduled"); err != nil {
			t.Fatalf("check %d: %v", i+1, err)
		}
		now = now.Add(time.Hour)
	}
	ms, unread, err := s.Messages(ctx, team.ID, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || unread != 1 {
		t.Fatalf("messages = %+v (unread %d), want one", ms, unread)
	}
	m := ms[0]
	if m.Kind != "clause_state" || m.Ref != "line:largest" || m.Link != "/policy#line-largest" || m.Sentence == "" {
		t.Fatalf("message = %+v", m)
	}
	var events int
	_ = s.Pool.QueryRow(ctx, `select count(*) from mandate.event where team_id = $1 and kind = $2`, team.ID, store.MessageEvent).Scan(&events)
	if events != 1 {
		t.Fatalf("message_sent events = %d, want 1", events)
	}
	t.Logf("message: %s", m.Sentence)
}
