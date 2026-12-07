package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/pattern"
	"github.com/mide-clp/mandate/internal/sale"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/teamread"
	"github.com/mide-clp/mandate/internal/vault"
)

// useSales turns on the prepared sale, POST /api/sales (internal/sale),
// public: a visitor gets the numbers only; the wallet
// signed in gets the unsigned transaction to sign in its own wallet.
// Mandate never signs or sends a sale. No CoinGecko call: the pool's money
// is the daily collection's, the price Jupiter's quote. From the
// environment:
//
//	MANDATE_SALE_MAX_DROP_BPS  the most a sale may drop the price, in hundredths of a percent (100, 1%)
//	MANDATE_SALE_CU_PRICE      the priority fee, microlamports a compute unit (100000; capped at 1000000)
//	MANDATE_SALE               on (the default): mount the sale routes; off: no route answers
//	MANDATE_PATTERN_PER_DAY    wallets' patterns found a day (12)
//	MANDATE_PATTERN_CG_PER_DAY CoinGecko calls all patterns may make a day (240, at most 30 a wallet)
//	MANDATE_PATTERN_MAX_TX     transactions read from Solana for one wallet's pattern (300)
//	MANDATE_JUPITER_URL        Jupiter's Swap API (lite-api.jup.ag/swap/v1)
func useSales(srv *api.Server, pool *pgxpool.Pool) {
	if !strings.EqualFold(env("SALE", "on"), "on") {
		return
	}
	var hc = &http.Client{Timeout: 20 * time.Second}
	svc := &sale.Service{Pool: pool, Notes: notes.DB{Pool: pool},
		Jupiter: &jupiter.Client{BaseURL: os.Getenv(jupiter.BaseURLEnv)},
		Chain: func() sale.Chain {
			u := keys.Value(keys.SolanaRPC)
			if u == "" {
				return nil
			}
			return vault.NewClient(u, hc)
		},
		MaxDropPct:       float64(envInt("SALE_MAX_DROP_BPS", 100)) / 100,
		ComputeUnitPrice: uint64(envInt("SALE_CU_PRICE", sale.DefaultComputeUnitPrice)),
	}
	// a coin the daily collection does not follow: its largest pool from
	// CoinGecko, within the patterns' daily calls (set below)
	var poolCG *cg.Client
	svc.PoolLookup = func(ctx context.Context, mint string) (string, string, float64, string, error) {
		return largestPoolCG(ctx, poolCG, mint)
	}
	limits := fairuse.New(fairuse.PGCounter{Pool: pool}, map[string]fairuse.Limit{"sale": sale.Limit})
	signed := func(r *http.Request) string {
		if srv.Guard == nil {
			return ""
		}
		if id, ok := srv.Guard.Identify(r); ok {
			return id.Subject
		}
		return ""
	}
	sales := svc.Handler(signed, limits, srv.RequesterKey)

	// Your pattern: the exit that would have made the signed-in wallet the
	// most on its own trades, and the sale that follows it (internal/pattern).
	counter := fairuse.PGCounter{Pool: pool}
	today := func() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, store.New(pool))
	cgPerDay := envInt("PATTERN_CG_PER_DAY", 240)
	cgc.Allow = func(ctx context.Context) error {
		if _, ok, err := counter.Incr(ctx, today(), "pattern", "coingecko", cgPerDay); err != nil {
			return err
		} else if !ok {
			return cg.ErrAllowanceUsed
		}
		return nil
	}
	poolCG = cgc
	runs := envInt("PATTERN_PER_DAY", 12)
	ps := &pattern.Service{Pool: pool, CG: cgc, MaxTx: envInt("PATTERN_MAX_TX", 300),
		Chain: &teamread.Reader{RPC: func() vault.Caller { return solanaRPC() }},
		Allow: func(ctx context.Context) error {
			if _, ok, err := counter.Incr(ctx, today(), "pattern", "runs", runs); err != nil {
				return err
			} else if !ok {
				return cg.ErrAllowanceUsed
			}
			return nil
		}}
	take := func(r *http.Request) error {
		h := sha256.New()
		if srv.RequesterKey != nil {
			h.Write(srv.RequesterKey())
		}
		h.Write([]byte("sale visitor " + fairuse.ClientIP(r)))
		return limits.Take(r.Context(), hex.EncodeToString(h.Sum(nil))[:32], "sale")
	}
	mux := http.NewServeMux()
	mux.Handle("/api/sales/pattern", ps.Handler(signed, svc, take))
	mux.Handle("/", sales)
	srv.Sales = mux
}

// largestPoolCG is a coin's largest pool by the money in it, from CoinGecko.
func largestPoolCG(ctx context.Context, c *cg.Client, mint string) (string, string, float64, string, error) {
	if c == nil {
		return "", "", 0, "", cg.ErrNoKey
	}
	ps, err := c.TokenPools(ctx, mint, mint)
	if err != nil {
		return "", "", 0, "", err
	}
	var best *cg.Pool
	for i := range ps {
		if ps[i].Reserve.Value != nil && (best == nil || *ps[i].Reserve.Value > *best.Reserve.Value) {
			best = &ps[i]
		}
	}
	if best == nil {
		return "", "", 0, "", cg.ErrNoData
	}
	return best.Address, best.Name, *best.Reserve.Value, best.Reserve.ResponseHash, nil
}
