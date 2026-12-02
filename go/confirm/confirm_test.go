package confirm

import (
	"errors"
	"testing"
	"time"
)

func TestRedeem(t *testing.T) {
	s := New(time.Minute)
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }

	tok, exp := s.Issue(Budget, "a")
	if !exp.Equal(now.Add(time.Minute)) {
		t.Fatalf("expiry %v", exp)
	}
	if err := s.Redeem(tok, Budget, "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Redeem(tok, Budget, "a"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("second use: %v", err)
	}
	if err := s.Redeem("", Budget, "a"); !errors.Is(err, ErrMissing) {
		t.Fatalf("empty: %v", err)
	}
	tok, _ = s.Issue(Budget, "a")
	if err := s.Redeem(tok, Live, "a"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("other action: %v", err)
	}
	if err := s.Redeem(tok, Budget, "a"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a refused token must be spent: %v", err)
	}
	tok, _ = s.Issue(Budget, "a")
	if err := s.Redeem(tok, Budget, "b"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("other binding: %v", err)
	}
	tok, _ = s.Issue(Halt, "")
	now = now.Add(time.Minute)
	if err := s.Redeem(tok, Halt, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expired: %v", err)
	}
}

func TestBounded(t *testing.T) {
	s := New(time.Hour)
	for i := 0; i < maxLive+50; i++ {
		s.Issue(Halt, "")
	}
	if len(s.items) > maxLive {
		t.Fatalf("%d live tokens", len(s.items))
	}
}
