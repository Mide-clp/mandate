package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/coinresearch"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/store"
)

// useCoinResearch turns on GET /api/coin/{q}/research (internal/coinresearch):
// the research on a coin that everyone who opens it shares, built from what
// Mandate has stored. Opening a coin starts nothing. Mandate reads each
// coin's facts once a day on its own, inside its own ceiling:
//
//	MANDATE_CORE_COIN_RESEARCH      off: the read is served, nothing new is gathered (on)
//	MANDATE_RESEARCH_FACTS_CG_PER_DAY  CoinGecko calls the facts may make a day (600; about 9 a coin)
//
// Call after useCoins: the read sits in front of the coin desk's routes.
// diveStarter is the coin door's Starter (useCoins), set before useCoinResearch.
var diveStarter *desk.Starter

func useCoinResearch(ctx context.Context, srv *api.Server, st *store.Store, pool *pgxpool.Pool, dk *desk.Service) {
	if dk == nil || srv.Desk == nil {
		return
	}
	perDay := envInt("RESEARCH_FACTS_CG_PER_DAY", 600)
	counter := fairuse.PGCounter{Pool: pool}
	c := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	c.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "research_facts", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return coinresearch.ErrStop
		}
		return nil
	}
	cs := &coinresearch.Store{Pool: pool}
	svc := &coinresearch.Service{Store: cs, Desk: dk.Coin, Kick: cs.Kick, AsksPerDay: 5}
	if u := env("RESEARCH_URL", ""); u != "" {
		svc.Engine = &coinresearch.Engine{BaseURL: u, HTTP: &http.Client{Timeout: 8 * time.Second},
			Token: func() string { return keys.Value(keys.Research) }}
		// only coins a user still has get the engine's daily check and research again
		loops.Go(ctx, "kept-coins", func(ctx context.Context) {
			svc.KeepLoop(ctx, 15*time.Minute, func(format string, args ...any) { log.Printf(app.Name+": "+format, args...) })
		})
	}
	srv.Desk = svc.Handler(srv.Desk)
	// a wallet's or treasury's row counts the same conditions as the coin's page
	srv.CoinConditions = func(ctx context.Context, mint string) (holdings.ConditionsSum, bool) {
		o, err := svc.Research(ctx, mint)
		if err != nil || o.AllConditions.Total == 0 {
			return holdings.ConditionsSum{}, false
		}
		c := o.AllConditions
		return holdings.ConditionsSum{State: c.State, Total: c.Total, Holding: c.Holding, Close: c.Close, Broken: c.Broken, NotChecked: c.NotChecked}, true
	}
	if diveStarter != nil && svc.Engine != nil {
		diveStarter.Progress = svc.Progress // POST and GET /api/coin/{q}/dive read the research as it stands
	}
	if env("CORE_COIN_RESEARCH", "on") == "off" {
		return
	}
	g := &coinresearch.Gatherer{CG: c, RPC: func() string { return keys.Value(keys.SolanaRPC) }}
	loops.Go(ctx, "coin-research", func(ctx context.Context) {
		cs.Loop(ctx, g, 2*time.Minute, func() bool { return keys.Has(keys.CoinGecko) },
			func(format string, args ...any) { log.Printf(app.Name+": "+format, args...) })
	})
}
