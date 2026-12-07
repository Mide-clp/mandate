package main

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/coinopen"
	"github.com/mide-clp/mandate/internal/desk"
)

// useCoinOpens bounds the new coins one visitor opens a day
// (MANDATE_COIN_OPENS_PER_DAY signed out, MANDATE_COIN_OPENS_SIGNED_PER_DAY
// signed in); a coin of theirs always opens.
func useCoinOpens(srv *api.Server, pool *pgxpool.Pool, dk *desk.Service) {
	if dk == nil || srv.Desk == nil {
		return
	}
	g := &coinopen.Gate{Pool: pool, MintOf: dk.MintOf,
		Mine:         func(r *http.Request) []string { return mineOf(r.Context(), pool, srv, r) },
		PerDay:       envZero("COIN_OPENS_PER_DAY", coinopen.DefaultPerDay),
		SignedPerDay: envZero("COIN_OPENS_SIGNED_PER_DAY", coinopen.DefaultSignedPerDay),
		Card: func(ctx context.Context, mint string) coinopen.Coin {
			c := coinopen.Coin{Mint: mint}
			c.Symbol, c.Name = dk.Named(ctx, mint)
			var sym, name, img string
			if pool.QueryRow(ctx, `select coalesce(pack->>'symbol', ''), coalesce(pack->>'name', ''), coalesce(pack->>'image', '')
				from mandate.coin_research where mint = $1`, mint).Scan(&sym, &name, &img) == nil {
				if c.Symbol == "" {
					c.Symbol = sym
				}
				if c.Name == "" {
					c.Name = name
				}
				if img != "" {
					c.Image = &img
				}
			}
			return c
		}}
	srv.Desk = g.Wrap(srv.Desk)
}
