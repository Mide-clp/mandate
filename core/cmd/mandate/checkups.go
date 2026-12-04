package main

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/vault"
)

// useCheckups turns on the public check-up (no sign-in). Fair use, from
// the environment:
//
//	MANDATE_CHECKUP_PER_DAY        check-ups a visitor may run a day (10; resets 00:00 UTC)
//	MANDATE_CHECKUP_RUNNING        check-ups read at once; the rest wait in turn (3)
//	MANDATE_CHECKUP_CG_PER_DAY     CoinGecko calls all check-ups may make a day (250)
//	MANDATE_CHECKUP_REUSE_MINUTES  a finished check-up of the same address is handed out again for this long (15)
//	MANDATE_CHECKUP_SPEND_TX       transactions read to work out the spending (60)
func useCheckups(ctx context.Context, srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	n, err := st.AbandonCheckups(ctx, "Mandate restarted while this check-up was being read. Nothing was counted. Try again.")
	if err != nil {
		log.Printf("%s: check-ups: %v", app.Name, err)
	} else if n > 0 {
		log.Printf("%s: %d check-ups stopped by the restart", app.Name, n)
	}
	cgPerDay := envInt("CHECKUP_CG_PER_DAY", 250)
	counter := fairuse.PGCounter{Pool: pool}
	// The check-ups' own CoinGecko client, with its own daily allowance so
	// they never use up the teams' calls.
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "checkups", "coingecko", cgPerDay); err != nil {
			return err
		} else if !ok {
			return cg.ErrAllowanceUsed
		}
		return nil
	}
	svc := &checkup.Service{Store: st, CG: cgc, Queue: fairuse.NewQueue(envInt("CHECKUP_RUNNING", 3)), Base: ctx,
		SpendTx: envInt("CHECKUP_SPEND_TX", checkup.DefaultSpendTx),
		// Without a Solana RPC URL this copy checks the sample only: it says
		// so, rather than blaming Solana for an answer it never asked for.
		Connected: func() bool { return keys.Has(keys.SolanaRPC) },
		RPC: func() vault.Caller {
			u := keys.Value(keys.SolanaRPC)
			if u == "" {
				u = chainread.PublicRPC
			}
			return vault.NewClient(u, &http.Client{Timeout: 20 * time.Second})
		}}
	// The sample team's address answers from its story whatever the mode.
	if sto, err := story.Load(story.Find()); err == nil {
		if sm, err := checkup.LoadSample(sto, "", st); err == nil {
			svc.Sample = sm
		} else {
			log.Printf("%s: sample check-up: %v", app.Name, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("%s: sample check-up: %v", app.Name, err)
	}
	srv.Checkups = svc
	srv.CheckupFair = api.CheckupFair{PerDay: envInt("CHECKUP_PER_DAY", api.DefaultCheckupsPerDay),
		Reuse: time.Duration(envInt("CHECKUP_REUSE_MINUTES", int(api.DefaultCheckupReuse/time.Minute))) * time.Minute}
	// Visitors and maker secrets are hashed with a key derived from the
	// master key, so the hashes stay the same across restarts.
	srv.RequesterKey = func() []byte {
		m, err := keystore.ParseMaster(keys.Value(keys.Master))
		if err != nil {
			return nil
		}
		k, err := hkdf.Key(sha256.New, m, nil, "mandate-checkup-hash-v1", 32)
		if err != nil {
			return nil
		}
		return k
	}
}
