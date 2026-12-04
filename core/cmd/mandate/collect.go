package main

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/collect"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/watchset"
)

// useCollect runs the daily collection (internal/collect) inside the core
// while a CoinGecko key is present, so a self-hoster gets it with no extra
// service. Without a key (the sample preview) it makes no call. The
// collector container, when run, shares the same day's run and allowance.
func useCollect(ctx context.Context, st *store.Store, pool *pgxpool.Pool) {
	c := collect.FromEnv(pool, st,
		func() string { return keys.Value(keys.CoinGecko) },
		func() string { return keys.Value(keys.DemoWallet) })
	c.Logf = func(format string, args ...any) { log.Printf(app.Name+": "+format, args...) }
	c.NoteTokens = func(ctx context.Context) ([]string, error) { return watchset.CollectMints(ctx, pool) }
	loops.Go(ctx, "collect", func(ctx context.Context) {
		c.Loop(ctx, time.Hour, func() bool { return keys.Has(keys.CoinGecko) })
	})
}
