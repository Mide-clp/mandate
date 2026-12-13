package notes

import (
	"context"
	"testing"
	"time"
)

// A condition is a break only on the check that first found it broken
// after it held; staying broken, never having held, holding again, an
// older note and a coin nobody has are not.
func TestBreaks(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	p := s.DB.Pool
	now := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.Add(-time.Duration(days) * 24 * time.Hour) }
	note := func(mint string, written time.Time) int64 {
		t.Helper()
		var id int64
		if err := p.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status, written_at, sha256)
			values ($1, 'AAA', 'ready', $2, md5($3)) returning id`, mint, written, mint+written.String()).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	type check struct {
		state string
		days  int
		value any
	}
	n := 0
	cond := func(noteID int64, sentence, unit string, limit float64, checks ...check) int64 {
		t.Helper()
		n++
		var id int64
		if err := p.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
			values ($1, $2, 'holders', 'gt', $3, $4, $5) returning id`, noteID, n, limit, unit, sentence).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, c := range checks {
			if _, err := p.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at, value) values ($1, $2, $3, $4)`,
				id, c.state, ago(c.days), c.value); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	a := note(mintA, ago(6))
	stays := cond(a, "Holders stay above 1,000", "count", 1000, check{Holds, 3, 1200}, check{Broken, 2, 640}, check{Broken, 1, 610})
	unread := cond(a, "Pool money stays above $30 million", "usd", 30e6, check{Close, 3, 31e6}, check{Broken, 2, 24.6e6}, check{Unknown, 1, nil})
	cond(a, "Broken when the note was written", "count", 1000, check{Broken, 3, 900}, check{Broken, 1, 800})
	cond(a, "Broke and holds again", "count", 1000, check{Holds, 3, 1200}, check{Broken, 2, 900}, check{Holds, 1, 1100})
	twice := cond(a, "Broke a second time", "count", 1000, check{Broken, 5, 900}, check{Holds, 4, 1100}, check{Broken, 2, 950}, check{Broken, 1, 940})
	cond(a, "Never found a number", "count", 1000, check{Holds, 3, 1200}, check{Unknown, 2, nil}, check{Unknown, 1, nil})
	// B has an older note with a break and a newer one without: only the newest note counts
	cond(note(mintB, ago(9)), "An older note's condition", "count", 1000, check{Holds, 8, 1200}, check{Broken, 7, 900})
	cond(note(mintB, ago(2)), "The newest note holds", "count", 1000, check{Holds, 2, 1200}, check{Holds, 1, 1300})
	// a coin nobody has
	cond(note("Tok3333333333333333333333333333333333333333", ago(6)), "Nobody has this coin", "count", 1000, check{Holds, 3, 1200}, check{Broken, 2, 900})

	got, err := s.DB.Breaks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 breaks, got %+v", got)
	}
	by := map[int64]Break{}
	for _, b := range got {
		by[b.ConditionID] = b
	}
	for _, id := range []int64{stays, unread, twice} {
		b, ok := by[id]
		if !ok || !b.BrokeAt.Equal(ago(2)) || b.Mint != mintA {
			t.Fatalf("condition %d: %+v (found %v); want it broken 2 days ago", id, b, ok)
		}
	}
	if b := by[stays]; b.Sentence != "Holders stay above 1,000" || b.Limit != "1,000" || b.Number != "640" || b.Symbol != "AAA" {
		t.Fatalf("the break's words: %+v", b)
	}
	// the same answer the next day: the break is still the first broken check
	if _, err := p.Exec(ctx, `insert into mandate.analyst_reading (condition_id, state, read_at, value) values ($1, 'broken', $2, 600)`, stays, now); err != nil {
		t.Fatal(err)
	}
	again, err := s.DB.Breaks(ctx)
	if err != nil || len(again) != 3 {
		t.Fatalf("%+v %v", again, err)
	}
	for _, b := range again {
		if b.ConditionID == stays && (!b.BrokeAt.Equal(ago(2)) || b.Number != "640") {
			t.Fatalf("a condition that stays broken moved its break: %+v", b)
		}
	}
}
