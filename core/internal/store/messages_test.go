package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/messages"
)

func freshStore(t *testing.T) *Store {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, Folder); err != nil {
		t.Fatal(err)
	}
	return New(pool)
}

// The proposal hook: filed fires once however often it is observed; a
// decision after it fires again; another team never sees the message.
func TestFireMessageProposal(t *testing.T) {
	s := freshStore(t)
	ctx := context.Background()
	a, err := s.CreateTeam(ctx, "Team A", "MuLtisigAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", 0, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateTeam(ctx, "Team B", "MuLtisigBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", 0, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	steps := []struct {
		state string
		fire  bool
	}{{"drafted", false}, {"filed", true}, {"filed", false}, {"filed", false}, {"approved", true}, {"executed", true}}
	for i, st := range steps {
		got, err := s.FireMessage(ctx, a.ID, messages.ProposalState, "proposal:12", st.state, "Proposal 12 is "+st.state+".", now.Add(time.Duration(i)*time.Minute))
		if err != nil || got != st.fire {
			t.Fatalf("step %d (%s): fired %v, err %v; want %v", i, st.state, got, err, st.fire)
		}
	}
	ms, unread, err := s.Messages(ctx, a.ID, 10)
	if err != nil || len(ms) != 3 || unread != 3 {
		t.Fatalf("team A: %d messages, %d unread, %v", len(ms), unread, err)
	}
	if ms[0].Sentence != "Proposal 12 is executed." || ms[0].Link != "/proposals/12" {
		t.Fatalf("newest first: %+v", ms[0])
	}
	if n, err := s.MarkMessagesRead(ctx, a.ID, []int64{ms[0].ID}, now); err != nil || n != 1 {
		t.Fatalf("mark one: %d %v", n, err)
	}
	if n, err := s.MarkMessagesRead(ctx, b.ID, nil, now); err != nil || n != 0 {
		t.Fatalf("team B marked %d of team A's messages", n)
	}
	if _, unread, _ := s.Messages(ctx, a.ID, 10); unread != 2 {
		t.Fatalf("unread after one read = %d", unread)
	}
	if n, _ := s.MarkMessagesRead(ctx, a.ID, nil, now); n != 2 {
		t.Fatalf("mark all = %d", n)
	}
	if ms, _, _ := s.Messages(ctx, b.ID, 10); len(ms) != 0 {
		t.Fatalf("team B sees %d messages", len(ms))
	}
	if _, err := s.FireMessage(ctx, a.ID, "nope", "x:1", "filed", "x", now); err == nil {
		t.Fatal("an unknown kind must be refused")
	}
}
