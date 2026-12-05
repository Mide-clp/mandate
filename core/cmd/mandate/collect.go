package main

import (
	"context"
	"log"
	"strings"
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
// service. Without a key it makes no call. The collector container, when
// run, shares the same day's run and daily cap.
func useCollect(ctx context.Context, st *store.Store, pool *pgxpool.Pool) {
	// MANDATE_CORE_COLLECT=off: the collector service (compose profile
	// collect) does the daily collection instead.
	if strings.EqualFold(env("CORE_COLLECT", "on"), "off") {
		log.Printf("%s: collect: runs elsewhere (MANDATE_CORE_COLLECT=off)", app.Name)
		return
	}
	c := collect.FromEnv(pool, st, func() string { return keys.Value(keys.CoinGecko) })
	c.Logf = func(format string, args ...any) { log.Printf(app.Name+": "+format, args...) }
	c.NoteTokens = func(ctx context.Context) ([]string, error) { return watchset.CollectMints(ctx, pool) }
	// Every 5 minutes: once the day's run has finished a pass is one
	// query, and a first start collects soon after the watch set exists.
	loops.Go(ctx, "collect", func(ctx context.Context) {
		c.Loop(ctx, 5*time.Minute, func() bool { return keys.Has(keys.CoinGecko) })
	})
}
