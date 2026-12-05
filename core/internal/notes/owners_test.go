package notes

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Synthetic owner wallets (never a real wallet).
const (
	ownerOne   = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	ownerTwo   = "WaLLetCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
	ownerThree = "WaLLetDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	ownerOld   = testWallet
)

func ownerService(t *testing.T, now *time.Time) *Service {
	s := newService(t)
	s.Wallets = nil
	s.PerDay = 100
	s.DailyUSD = 10
	s.OwnersPerDay = 2
	s.Now = func() time.Time { return *now }
	return s
}

func noteCount(t *testing.T, s *Service) int {
	t.Helper()
	var n int
	if err := s.DB.Pool.QueryRow(context.Background(), `select count(*) from mandate.analyst_note`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Owners who signed in within 7 days are passed; an older one is not, and
// is removed. Each wallet once in 24 hours; at most OwnersPerDay a day.
func TestOwnerPass(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	s := ownerService(t, &now)
	ctx := context.Background()
	if err := s.DB.AddOwner(ctx, ownerOld, now.Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{ownerOne, ownerTwo, ownerThree} {
		if err := s.DB.AddOwner(ctx, w, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.PassOwners(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// every wallet holds the same two judged tokens: the notes are the coins', shared
	if n != 2 || noteCount(t, s) != 2 {
		t.Fatalf("started %d, %d notes", n, noteCount(t, s))
	}
	if _, err := s.DB.Owner(ctx, WalletHash(ownerOld)); err != ErrNotFound {
		t.Fatal("a wallet not visited for 7 days is removed", err)
	}
	passed := 0
	for _, w := range []string{ownerOne, ownerTwo, ownerThree} {
		o, err := s.DB.Owner(ctx, WalletHash(w))
		if err != nil {
			t.Fatal(err)
		}
		if o.PassedAt != nil {
			passed++
		}
		if o.Short != ShortAddress(w) {
			t.Fatal(o.Short)
		}
	}
	if passed != 2 {
		t.Fatalf("%d wallets passed, the day's limit is 2", passed)
	}
	lp, err := s.DB.LastOwnerPass(ctx)
	if err != nil || lp.Kind != PassFull || lp.PassedToday != 2 || lp.PerDay != 2 || lp.Every != OwnerEvery {
		t.Fatalf("%+v %v", lp, err)
	}
	// The same day: the third wallet waits for tomorrow, the first two are not passed again.
	now = now.Add(2 * time.Hour)
	if _, err := s.PassOwners(ctx); err != nil {
		t.Fatal(err)
	}
	if o, _ := s.DB.Owner(ctx, WalletHash(ownerThree)); o.PassedAt != nil {
		t.Fatal("the day's limit holds")
	}
	// Tomorrow at 01:00: the third is passed; the first two not, 24 hours have not gone by.
	now = time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	if _, err := s.PassOwners(ctx); err != nil {
		t.Fatal(err)
	}
	o1, _ := s.DB.Owner(ctx, WalletHash(ownerOne))
	o3, _ := s.DB.Owner(ctx, WalletHash(ownerThree))
	if o3.PassedAt == nil || !o3.PassedAt.Equal(now) || !o1.PassedAt.Equal(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("passes: %v %v", o1.PassedAt, o3.PassedAt)
	}
	// Nothing in the notes or the logs' sources holds a full address.
	var hits int
	_ = s.DB.Pool.QueryRow(ctx, `select count(*) from mandate.analyst_note where wallet_short like '%BBBBBBBB%' or canonical like '%WaLLet%'`).Scan(&hits)
	if hits != 0 {
		t.Fatal("a note holds a wallet address")
	}
}

// No owner wallet is passed, and nothing is read, when canQueue says no.
func TestNoOwnerPassWhenCanQueueSaysNo(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	s := ownerService(t, &now)
	ctx := context.Background()
	m := &fakeMarket{}
	s.Market = m
	if err := s.DB.AddOwner(ctx, ownerOne, now); err != nil {
		t.Fatal(err)
	}
	s.Ready = func() (bool, string) { return false, "no Gemini key; no note is written" }
	if n, err := s.PassOwners(ctx); err != nil || n != 0 || m.calls != 0 || noteCount(t, s) != 0 {
		t.Fatalf("started %d, %d CoinGecko calls, %v", n, m.calls, err)
	}
	if o, _ := s.DB.Owner(ctx, WalletHash(ownerOne)); o.PassedAt != nil {
		t.Fatal("a wallet is not marked passed when notes cannot start")
	}
	if lp, _ := s.DB.LastOwnerPass(ctx); lp.Kind != PassOff {
		t.Fatalf("kind %q", lp.Kind)
	}
	// The AI provider refused the last two notes: refused, before any call.
	s.Ready = nil
	billing := `The analyst gave no usable note: google 403: [{"error": {"code": 403, "message": "Your billing account has an outstanding balance."}}]`
	for _, mint := range []string{mintA, mintB} {
		if _, err := s.DB.Pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, error, created_at, claimed_at)
			values ($1, 'X', 'failed', $2, $3, $3)`, mint, billing, now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := s.PassOwners(ctx); n != 0 || m.calls != 0 {
		t.Fatalf("started %d, %d CoinGecko calls", n, m.calls)
	}
	if lp, _ := s.DB.LastOwnerPass(ctx); lp.Kind != PassRefused {
		t.Fatalf("kind %q", lp.Kind)
	}
	// The day's AI limit is spent.
	now = now.Add(RefusalWindow + time.Minute)
	s.DailyUSD = 0
	if n, _ := s.PassOwners(ctx); n != 0 || m.calls != 0 {
		t.Fatalf("started %d", n)
	}
	if lp, _ := s.DB.LastOwnerPass(ctx); lp.Kind != PassDay {
		t.Fatalf("kind %q", lp.Kind)
	}
	// Owner wallets off (0 a day): nothing is passed.
	s.DailyUSD, s.OwnersPerDay = 10, 0
	if n, _ := s.PassOwners(ctx); n != 0 || m.calls != 0 {
		t.Fatal("0 a day passes none")
	}
}

// Pass covers the demo wallet, then the owners' wallets.
func TestPassCoversOwners(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	s := ownerService(t, &now)
	s.Wallets = func() []string { return []string{testWallet} }
	ctx := context.Background()
	if err := s.DB.AddOwner(ctx, ownerOne, now); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.AddOwner(ctx, testWallet, now); err != nil { // the demo wallet's owner signed in too
		t.Fatal(err)
	}
	if _, err := s.Pass(ctx, false); err != nil {
		t.Fatal(err)
	}
	o, _ := s.DB.Owner(ctx, WalletHash(ownerOne))
	d, _ := s.DB.Owner(ctx, WalletHash(testWallet))
	if o.PassedAt == nil || d.PassedAt != nil {
		t.Fatalf("owner passed %v, demo passed as an owner %v", o.PassedAt, d.PassedAt)
	}
	if !strings.HasPrefix(o.Short, "WaLL") {
		t.Fatal(o.Short)
	}
}
