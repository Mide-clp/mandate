package main

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/sale"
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
//	MANDATE_SALE               on: mount the sale routes (off: parked, no route answers)
//	MANDATE_JUPITER_URL        Jupiter's Swap API (lite-api.jup.ag/swap/v1)
func useSales(srv *api.Server, pool *pgxpool.Pool) {
	if !strings.EqualFold(env("SALE", "off"), "on") {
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
			return wallet.NewClient(u, hc)
		},
		MaxDropPct:       float64(envInt("SALE_MAX_DROP_BPS", 100)) / 100,
		ComputeUnitPrice: uint64(envInt("SALE_CU_PRICE", sale.DefaultComputeUnitPrice)),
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
	srv.Sales = svc.Handler(signed, limits, srv.RequesterKey)
}
