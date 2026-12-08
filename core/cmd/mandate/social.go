package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/news"
	"github.com/mide-clp/mandate/internal/social"
	"github.com/mide-clp/mandate/internal/store"
)

// useSocial takes one reading a day of the public Telegram channel and
// Discord server (internal/social) of every coin users hold, list or
// research, while a CoinGecko key is present (the channels are found from
// CoinGecko's coin links).
//
//	MANDATE_CORE_SOCIAL         off: no readings (on)
//	MANDATE_SOCIAL_HOUR         the UTC hour from which the day's readings start (18)
//	MANDATE_SOCIAL_CG_PER_DAY   CoinGecko link lookups a day (70; links are kept a week)
func useSocial(ctx context.Context, st *store.Store, pool *pgxpool.Pool) {
	if strings.EqualFold(env("CORE_SOCIAL", "on"), "off") {
		return
	}
	perDay := envInt("SOCIAL_CG_PER_DAY", 70)
	counter := fairuse.PGCounter{Pool: pool}
	c := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	c.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "social", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return cg.ErrAllowanceUsed
		}
		return nil
	}
	r := social.New(pool, c)
	if h := envInt("SOCIAL_HOUR", social.DefaultHour); h >= 0 && h <= 23 {
		r.Hour = h
	}
	r.Logf = func(format string, args ...any) { log.Printf(app.Name+": "+format, args...) }
	nr := news.New(pool)
	nr.Logf = r.Logf
	loops.Go(ctx, "news", func(ctx context.Context) { nr.Loop(ctx, 30*time.Minute) })
	loops.Go(ctx, "social", func(ctx context.Context) {
		r.Loop(ctx, time.Hour, func() bool { return keys.Has(keys.CoinGecko) })
	})
}
