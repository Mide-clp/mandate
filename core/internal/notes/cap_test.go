package notes

import (
	"context"
	"testing"
	"time"
)

// One note never spends past its cap, and no note starts unless the day's
// limit has room for it and for every note still being written.
func TestNoteCap(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := &Service{DB: DB{Pool: pool}, DailyUSD: 5, PerNoteUSD: 0.06, Thesis: noQueue{}, Now: time.Now}
	var id int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ('m1', 'AAA', 'writing') returning id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	spend := func(note int64, usd float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `insert into mandate.analyst_cost (note_id, role, model, tokens_in, tokens_out, usd, at) values ($1, 'analyst', 'm', 1, 1, $2, now())`, note, usd); err != nil {
			t.Fatal(err)
		}
	}
	// fresh: the cap less the reserve for one call
	if got := s.NoteLeft(ctx, id); got < 0.029 || got > 0.031 {
		t.Fatalf("fresh note: %v", got)
	}
	spend(id, 0.02)
	if got := s.NoteLeft(ctx, id); got < 0.009 || got > 0.011 {
		t.Fatalf("after one call: %v", got)
	}
	spend(id, 0.02) // 0.04 spent: one more call could pass 0.06
	if got := s.NoteLeft(ctx, id); got > 0 {
		t.Fatalf("a call was allowed that could pass the cap: %v", got)
	}
	// the day's limit: 4.90 spent elsewhere leaves 0.06, not enough for a
	// second note while the first is still being written
	var other int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ('m2', 'BBB', 'ready') returning id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	spend(other, 4.90)
	if ok, why := s.canQueue(ctx); ok || why != "the notes' daily AI limit is spent" {
		t.Fatalf("a note could start with no room: %v %q", ok, why)
	}
	if got := s.NoteLeft(ctx, id); got > 0 {
		t.Fatalf("a call was allowed past the day's limit: %v", got)
	}
}

type noQueue struct{}

func (noQueue) QueueFactPack(context.Context, int64, Token) error { return nil }
