package live

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

// fakePrices answers simple price with the price at the last check times
// factor, for every mint asked.
type fakePrices struct {
	base   map[string]float64
	factor float64
	calls  int
}

func (f *fakePrices) Replaying() bool { return false }
func (f *fakePrices) SimpleTokenPrice(_ context.Context, mints []string, _ map[string]string) (map[string]cg.Draft, error) {
	f.calls++
	out := map[string]cg.Draft{}
	for _, m := range mints {
		v := f.base[m] * f.factor
		out[m] = cg.Draft{Name: "price_usd_market", Subject: m, Value: &v}
	}
	return out, nil
}

func setup(t *testing.T) (*store.Store, store.Team, *check.Runner, *time.Time, string) {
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
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	team, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 10, 5, 0, 0, time.UTC)
	r := &check.Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	if _, err := r.Run(ctx, team, "scheduled"); err != nil {
		t.Fatal(err)
	}
	return s, team, r, &now, dir
}

func liveChecks(t *testing.T, s *store.Store, teamID int64) int {
	var n int
	if err := s.Pool.QueryRow(context.Background(), `select count(*) from mandate."check" where team_id = $1 and trigger = 'live'`, teamID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A move over the team's percentage starts one live check; another move in
// the same hour does not start a second; after the hour it can again. A
// small move starts nothing, and 0 turns live checks off.
func TestLiveMoveFiresOncePerHour(t *testing.T) {
	s, team, r, now, _ := setup(t)
	ctx := context.Background()
	snap, err := s.LatestSnapshot(ctx, team.ID)
	if err != nil {
		t.Fatal(err)
	}
	base := map[string]float64{}
	for _, h := range snap.Holdings {
		if h.PriceUSD != nil {
			base[h.Mint] = *h.PriceUSD
		}
	}
	prices := &fakePrices{base: base, factor: 1.03}
	p := &Poller{Store: s, Prices: prices, Now: func() time.Time { return *now },
		Check: func(ctx context.Context, team store.Team, trigger string) error {
			_, err := r.Run(ctx, team, trigger)
			return err
		}}

	*now = now.Add(5 * time.Minute)
	if fired, err := p.Tick(ctx); err != nil || len(fired) != 0 {
		t.Fatalf("a 3%% move fired: %v %v", fired, err)
	}
	prices.factor = 0.85 // a 15% fall, over the default 8%
	*now = now.Add(5 * time.Minute)
	if fired, err := p.Tick(ctx); err != nil || len(fired) != 1 {
		t.Fatalf("a 15%% fall: fired %v, %v", fired, err)
	}
	if n := liveChecks(t, s, team.ID); n != 1 {
		t.Fatalf("live checks = %d, want 1", n)
	}
	var ev int
	_ = s.Pool.QueryRow(ctx, `select count(*) from mandate.event where team_id = $1 and kind = 'live_move'`, team.ID).Scan(&ev)
	if ev != 1 {
		t.Fatalf("live_move events = %d", ev)
	}
	// Still moved (the replayed check's price is the old one) but within the hour.
	for i := 0; i < 5; i++ {
		*now = now.Add(10 * time.Minute)
		if fired, err := p.Tick(ctx); err != nil || len(fired) != 0 {
			t.Fatalf("second fire within the hour at %s: %v %v", now.Format("15:04"), fired, err)
		}
	}
	if n := liveChecks(t, s, team.ID); n != 1 {
		t.Fatalf("live checks within the hour = %d, want 1", n)
	}
	*now = now.Add(15 * time.Minute) // past the hour since the live check
	if fired, err := p.Tick(ctx); err != nil || len(fired) != 1 {
		t.Fatalf("after the hour: %v %v", fired, err)
	}
	// Off.
	if err := s.SetSetting(ctx, team.ID, Setting, 0.0, "test"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(2 * time.Hour)
	if fired, _ := p.Tick(ctx); len(fired) != 0 {
		t.Fatal("live checks are off but one fired")
	}
}

// In replay mode the poll asks nothing and starts nothing.
func TestReplayStartsNoLiveCheck(t *testing.T) {
	s, team, _, now, dir := setup(t)
	ctx := context.Background()
	called := 0
	p := &Poller{Store: s, Prices: cg.New(func() string { return "" }, dir, s), Now: func() time.Time { return *now },
		Check: func(context.Context, store.Team, string) error { called++; return nil }}
	for i := 0; i < 3; i++ {
		*now = now.Add(2 * time.Hour)
		if fired, err := p.Tick(ctx); err != nil || len(fired) != 0 {
			t.Fatalf("replay fired: %v %v", fired, err)
		}
		if ok, err := p.Team(ctx, team); err != nil || ok {
			t.Fatalf("replay fired for the team: %v %v", ok, err)
		}
	}
	if called != 0 || liveChecks(t, s, team.ID) != 0 {
		t.Fatalf("checks started in replay: %d", called)
	}
}

func TestBiggest(t *testing.T) {
	v := func(x float64) cg.Draft { return cg.Draft{Value: &x} }
	base := map[string]float64{"A": 1, "B": 10, "C": 2}
	now := map[string]cg.Draft{"A": v(1.05), "B": v(8.8), "C": v(2.3)}
	m, ok := Biggest(base, now, map[string]string{"B": "BBB"}, 8)
	if !ok || m.Mint != "C" || m.Pct < 14.9 || m.Pct > 15.1 {
		t.Fatalf("biggest = %+v %v", m, ok)
	}
	if _, ok := Biggest(base, now, nil, 20); ok {
		t.Fatal("nothing moved 20%")
	}
	if s := (Move{Symbol: "BBB", Pct: -12}).Sentence(8); s != "BBB fell 12.0% since the last check, more than the 8% move that starts a check early, so Mandate checks your rules again." {
		t.Fatalf("sentence: %s", s)
	}
}
