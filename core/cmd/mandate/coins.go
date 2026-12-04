package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/coinpage"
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
//	MANDATE_COIN_CG_PER_DAY  CoinGecko calls all coin pages may make a day (60, about 8 coins)
//
// Call after useResolve: a ticker Mandate has no note on is found through
// the paste box's resolver and its allowance.
func useCoins(srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("COIN_CG_PER_DAY", 60)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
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
	svc.Reader = &tokenmeasures.Reader{CG: cgc} // keyless: answers only from recordings, else the page says it could not check
	srv.Coins = svc.Handler()
}
