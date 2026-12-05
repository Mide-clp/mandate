package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/snapshot"
	"github.com/mide-clp/mandate/internal/store"
)

// snapshotSample is the loaded snapshot's sample wallet and line, cached
// for a minute like the snapshot's state.
var snapSample struct {
	sync.Mutex
	at   time.Time
	w    *snapshot.SampleWallet
	line string
}

func snapshotSample(ctx context.Context, pool *pgxpool.Pool) (*snapshot.SampleWallet, string) {
	snapSample.Lock()
	defer snapSample.Unlock()
	if time.Since(snapSample.at) < time.Minute {
		return snapSample.w, snapSample.line
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	w, i, err := snapshot.Sample(cctx, pool)
	if err != nil {
		log.Printf("%s: snapshot: the sample wallet: %v", app.Name, err)
		return snapSample.w, snapSample.line
	}
	snapSample.at, snapSample.w, snapSample.line = time.Now(), w, ""
	if w != nil {
		snapSample.line = i.Line()
	}
	return snapSample.w, snapSample.line
}

// useWallets turns on Holdings, GET /api/wallets/{address}
// (internal/holdings), public. It never starts a note; it adds a signed-in
// owner's own wallet for the analyst's notes (notes.PassOwners), and on a
// keyless copy showing a snapshot it serves the snapshot's sample wallet. A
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
		},
		// a keyless copy showing a snapshot: the snapshot's sample wallet
		Snapshot: func(ctx context.Context) (*snapshot.SampleWallet, string) {
			if keys.Has(keys.CoinGecko) {
				return nil, ""
			}
			return snapshotSample(ctx, pool)
		}}
	srv.Wallets = svc.Handler()
	srv.HasSampleWallet = func() bool { return svc.HasSample(context.Background()) }
}
