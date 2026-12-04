package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/resolve"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// useResolve turns on GET /api/resolve?q= for the front door's paste box
// (internal/resolve), public. Fair use, from the environment:
//
//	MANDATE_RESOLVE_PER_DAY     texts a visitor may resolve a day; unknown ones are not counted (100)
//	MANDATE_RESOLVE_CG_PER_DAY  CoinGecko calls all resolves may make a day (150)
func useResolve(srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	counter := fairuse.PGCounter{Pool: pool}
	cgPerDay := envInt("RESOLVE_CG_PER_DAY", 150)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "resolve", "coingecko", cgPerDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the paste box's CoinGecko calls for today are used")
		}
		return nil
	}
	r := &resolve.Resolver{CG: cgc, RPC: func() vault.Caller {
		u := keys.Value(keys.SolanaRPC)
		if u == "" {
			u = chainread.PublicRPC
		}
		return vault.NewClient(u, &http.Client{Timeout: 20 * time.Second})
	}}
	srv.Resolve = &resolve.Handler{Resolver: r, Counter: counter, PerDay: envInt("RESOLVE_PER_DAY", resolve.DefaultPerDay),
		Key: func() []byte {
			if srv.RequesterKey != nil {
				return srv.RequesterKey()
			}
			return nil
		}}
}
