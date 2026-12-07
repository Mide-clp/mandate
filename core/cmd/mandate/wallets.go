package main

import (
	"context"
	"net/http"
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
	"github.com/mide-clp/mandate/internal/research"
	"github.com/mide-clp/mandate/internal/store"
)

// useWallets turns on Holdings, GET /api/wallets/{address}
// (internal/holdings), public. It never starts a note; it adds a signed-in
// owner's own wallet for the analyst's notes (notes.PassOwners). A wallet
// not read in the last 24 hours is read within its own CoinGecko daily cap,
// from the environment:
//
//	MANDATE_WALLET_CG_PER_DAY  CoinGecko calls all wallet reads may make a day (50, 12 to 50 wallets)
func useWallets(srv *api.Server, st *store.Store, pool *pgxpool.Pool) {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("WALLET_CG_PER_DAY", 50)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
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
	// No Reader: this service reads wallets and serves notes; notes start
	// through StartNote, on the notes' own service and limits.
	reader := &notes.Service{DB: notes.DB{Pool: pool}, Chain: chain, Market: cgc, Stables: check.DefaultStables}
	reader.Bring = bringHolding(pool) // a wallet's researched holdings go to the research engine
	svc := &holdings.Service{Notes: reader,
		Connected: func() bool { return keys.Has(keys.SolanaRPC) && cgc.Live() },
		Signed: func(r *http.Request) string {
			if srv.Guard == nil {
				return ""
			}
			if id, ok := srv.Guard.Identify(r); ok {
				return id.Subject
			}
			return ""
		}}
	// Opening a wallet, signed in or not, starts its researched holdings'
	// notes, a few at a time, inside the notes' limits and the visitor's share.
	ns, _ := notesService(st, pool)
	svc.StartNote = startNote(ns, true)
	if rs := useResearch(pool); rs != nil {
		svc.Subject = func(ctx context.Context, mint string) string {
			id, _, _, _ := rs.Added(ctx, mint)
			return id
		}
	}
	srv.Wallets = svc.Handler()
	myWallets(srv, st, pool, svc) // the switcher: a signed-in wallet's checked wallets, labels and teams
	useSquads(srv, st, pool, svc) // a Squads treasury's coins, and whether a team keeps rules on it
	mySquads(srv, st, pool, svc)  // Your Squads: saved with a name, and the ones the signed-in wallet is a member of
}

// bringHolding sends a researched holding to the research engine; nil when
// research is off.
func bringHolding(pool *pgxpool.Pool) func(ctx context.Context, mint, symbol string) {
	rs := useResearch(pool)
	if rs == nil {
		return nil
	}
	return func(ctx context.Context, mint, symbol string) { rs.Bring(ctx, mint, symbol, research.ViaWallet) }
}
