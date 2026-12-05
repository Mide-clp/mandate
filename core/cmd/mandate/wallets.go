package main

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// useWallets turns on Holdings, GET /api/wallets/{address}
// (internal/holdings), public and read-only. It never starts a note. A
// wallet not read in the last 24 hours is read through its own CoinGecko
// allowance, from the environment:
//
//	MANDATE_WALLET_CG_PER_DAY  CoinGecko calls all wallet reads may make a day (50, 12 to 50 wallets)
func useWallets(srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("WALLET_CG_PER_DAY", 50)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "wallets", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return cg.ErrAllowanceUsed
		}
		return nil
	}
	chain := &chainread.Live{URLFn: func() string { return keys.Value(keys.SolanaRPC) }}
	// No Reader: this service reads wallets and serves notes, and can never start one.
	reader := &notes.Service{DB: notes.DB{Pool: pool}, Chain: chain, Market: cgc, Stables: check.DefaultStables}
	svc := &holdings.Service{Notes: reader,
		Connected: func() bool { return keys.Has(keys.SolanaRPC) && !cgc.Replaying() },
		Demo:      func() []string { return strings.Fields(strings.ReplaceAll(keys.Value(keys.DemoWallet), ",", " ")) },
		Signed: func(r *http.Request) string {
			if srv.Guard == nil {
				return ""
			}
			if id, ok := srv.Guard.Identify(r); ok {
				return id.Subject
			}
			return ""
		}}
	srv.Wallets = svc.Handler()
	srv.HasSampleWallet = func() bool { return svc.SampleWallet() != "" }
}
