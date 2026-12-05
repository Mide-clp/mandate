package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/resolve"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

// useCoins turns on the coin door, GET /api/coins/{q} (internal/coinpage),
// public and read-only. It never starts a note. A coin with no note reads
// its measures through its own CoinGecko allowance, from the environment:
//
//	MANDATE_COIN_CG_PER_DAY  CoinGecko calls all coin pages may make a day (50, about 7 coins)
//
// Call after useResolve: a ticker Mandate has no note on is found through
// the paste box's resolver and its allowance.
func useCoins(srv *api.Server, st *store.Store, pool *pgxpool.Pool) *desk.Service {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("COIN_CG_PER_DAY", 50)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "coins", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the coin pages' CoinGecko calls for today are used")
		}
		return nil
	}
	var rs *resolve.Resolver
	if h, ok := srv.Resolve.(*resolve.Handler); ok {
		rs = h.Resolver
	}
	svc := &coinpage.Service{Pool: pool, Notes: &notes.Service{DB: notes.DB{Pool: pool}}, Resolver: rs}
	svc.Reader = &tokenmeasures.Reader{CG: cgc} // without a key the page says it could not check
	srv.Coins = svc.Handler()
	// The coin desk reads the same coins; at the notes' daily count or AI
	// allowance it says so in one line.
	ns, _ := notesService(st, pool)
	dk := &desk.Service{Pool: pool, Coins: svc, CheckHour: dailyHour(), Limited: func(ctx context.Context) bool {
		if ns.BudgetLeft(ctx) <= 0 {
			return true
		}
		n, err := ns.DB.WrittenToday(ctx, time.Now().UTC())
		return err == nil && ns.PerDay > 0 && n >= ns.PerDay
	}}
	dk.PriceNow = priceCache(cgc)
	srv.Desk = dk.Handler()
	return dk
}

// priceCache reads a coin's price on CoinGecko for a coin with no note,
// kept 30 minutes so a busy page spends one call, on the coin pages' calls.
func priceCache(c *cg.Client) func(ctx context.Context, mint string) (float64, bool) {
	type hit struct {
		v  float64
		at time.Time
	}
	var mu sync.Mutex
	seen := map[string]hit{}
	return func(ctx context.Context, mint string) (float64, bool) {
		mu.Lock()
		h, ok := seen[mint]
		mu.Unlock()
		if ok && time.Since(h.at) < 30*time.Minute {
			return h.v, h.v > 0
		}
		if !c.Live() {
			return 0, false
		}
		d, err := c.OnchainTokenPrice(ctx, []string{mint}, nil)
		var v float64
		if err == nil {
			if dr, ok := d[mint]; ok && dr.Value != nil {
				v = *dr.Value
			}
		}
		mu.Lock()
		seen[mint] = hit{v, time.Now()}
		mu.Unlock()
		return v, v > 0
	}
}
