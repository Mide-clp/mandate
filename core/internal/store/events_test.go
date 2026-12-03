package store

import (
	"context"
	"testing"
	"time"
)

// TestEventIDsCommitInOrder: while one writer holds an event id uncommitted,
// a second writer waits, so a reader at the second id can never later find
// the first one appear below its cursor.
func TestEventIDsCommitInOrder(t *testing.T) {
	s := freshStore(t)
	ctx := context.Background()
	team, err := s.CreateTeam(ctx, "Team A", "MuLtisigAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", 0, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, err := insertEvent(ctx, tx, team.ID, "test", "first", "First.", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int64, 1)
	go func() {
		id, err := s.Emit(ctx, team.ID, "test", "second", "Second.")
		if err != nil {
			t.Error(err)
		}
		done <- id
	}()
	select {
	case id := <-done:
		t.Fatalf("second writer committed id %d while id %d was still open", id, first)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if second := <-done; second <= first {
		t.Fatalf("ids out of order: %d then %d", first, second)
	}
}
