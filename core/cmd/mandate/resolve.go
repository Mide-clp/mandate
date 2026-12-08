package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/resolve"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// useResolve turns on GET /api/resolve?q= for the front door's paste box
// (internal/resolve), public. Fair use, from the environment:
//
//	MANDATE_RESOLVE_PER_DAY     texts a visitor may resolve a day; unknown ones are not counted (100)
//	MANDATE_RESOLVE_CG_PER_DAY  CoinGecko calls all resolves may make a day (40)
func useResolve(srv *api.Server, st *store.Store, pool *pgxpool.Pool) {
	counter := fairuse.PGCounter{Pool: pool}
	cgPerDay := envInt("RESOLVE_CG_PER_DAY", 40)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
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
	keyOf := func(key string) string {
		h := sha256.Sum256([]byte("resolved\x00" + key))
		return hex.EncodeToString(h[:])
	}
	// a ticker's coin may change hands over time: kept a week; an address
	// is what it is for good
	r.Kept = func(ctx context.Context, key string) (resolve.Result, bool) {
		var x resolve.Result
		var at time.Time
		if err := pool.QueryRow(ctx, `select kind, id, symbol, name, mint, at from mandate.resolved where key_hash = $1`, keyOf(key)).
			Scan(&x.Kind, &x.ID, &x.Symbol, &x.Name, &x.Mint, &at); err != nil {
			return resolve.Result{}, false
		}
		if x.Kind == resolve.KindCoin && time.Since(at) > 7*24*time.Hour {
			return resolve.Result{}, false
		}
		return x, true
	}
	r.Keep = func(ctx context.Context, key string, x resolve.Result) {
		_, _ = pool.Exec(ctx, `insert into mandate.resolved (key_hash, kind, id, symbol, name, mint) values ($1,$2,$3,$4,$5,$6)
			on conflict (key_hash) do update set kind = excluded.kind, id = excluded.id, symbol = excluded.symbol,
			name = excluded.name, mint = excluded.mint, at = now()`, keyOf(key), x.Kind, x.ID, x.Symbol, x.Name, x.Mint)
	}
	// a coin Mandate already follows or has collected
	r.Known = func(ctx context.Context, addr string) (resolve.Result, bool) {
		x := resolve.Result{Kind: resolve.KindMint, ID: addr}
		err := pool.QueryRow(ctx, `select symbol, name from mandate.collect_token where network = 'solana' and address = $1 limit 1`,
			addr).Scan(&x.Symbol, &x.Name)
		return x, err == nil
	}
	// a Squads Mandate already has: a team's multisig or vault, or one a
	// wallet keeps; a vault answers as its multisig, as a read of it does
	r.KnownSquads = func(ctx context.Context, addr string) (resolve.Result, bool) {
		var ms string
		err := pool.QueryRow(ctx, `select multisig from mandate.treasury where multisig = $1 or vault = $1
			union all select multisig from mandate.user_squads where multisig = $1 limit 1`, addr).Scan(&ms)
		if err != nil || ms == "" {
			return resolve.Result{}, false
		}
		return resolve.Result{Kind: resolve.KindSquads, ID: ms}, true
	}
	// a check-up runs on a Squads only: the paste box's own reading of the
	// address says what it is, kept answers first
	srv.CheckupKind = func(ctx context.Context, address string) (string, string, error) {
		a, err := checkup.ParseAddress(address)
		if err != nil {
			return "", "", err
		}
		got, err := r.Address(ctx, a)
		if err != nil {
			return "", "", err
		}
		return got.Kind, got.ID, nil
	}
	srv.Resolve = &resolve.Handler{Resolver: r, Counter: counter, PerDay: envInt("RESOLVE_PER_DAY", resolve.DefaultPerDay),
		Key: func() []byte {
			if srv.RequesterKey != nil {
				return srv.RequesterKey()
			}
			return nil
		}}
}
