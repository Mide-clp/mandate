package notes

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Two notes in a row turned away by the AI provider stop new notes before
// any CoinGecko call; a busy provider, or one success between, does not.
func TestProviderRefusedStopsNewNotes(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 9, 5, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	p := s.DB.Pool
	add := func(mint, status, errText string) {
		t.Helper()
		if _, err := p.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, error, created_at, claimed_at)
			values ($1, 'X', $2, $3, $4, $4)`, mint, status, errText, now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	billing := `The analyst gave no usable note: google 403: [{"error": {"code": 403, "message": "Your billing account has an outstanding balance."}}]`
	add("Tok1111111111111111111111111111111111111111", "failed", billing)
	if ok, _ := s.CanStart(ctx); !ok {
		t.Fatal("one refusal does not stop notes")
	}
	add("Tok2222222222222222222222222222222222222222", "failed", "No reply after three tries.")
	if ok, _ := s.CanStart(ctx); !ok {
		t.Fatal("a busy provider does not stop notes")
	}
	add("Tok3333333333333333333333333333333333333333", "failed", billing)
	add("Tok4444444444444444444444444444444444444444", "failed", billing)
	ok, why := s.CanStart(ctx)
	if ok || !strings.Contains(why, "refused") {
		t.Fatalf("two refusals in a row stop notes: %v %q", ok, why)
	}
	// After the window, a note may start again (one try, by hand or a visitor).
	now = now.Add(RefusalWindow + time.Minute)
	if ok, _ := s.CanStart(ctx); !ok {
		t.Fatal("the stop lasts only the window")
	}
}
