package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/quota"
)

// CoinGeckoCount is the api_calls host every CoinGecko call of this process
// is counted under, whichever CoinGecko address it goes to. The research
// worker counts its own CoinGecko calls under the same host against the
// same ceiling (worker/worker/quota.py), so the two share one day.
const CoinGeckoCount = "coingecko"

// cgCeiling counts every request this process sends to CoinGecko in
// api_calls (quota.Take) and refuses it once the UTC day's count reaches
// the ceiling, before anything leaves. Every client here that sets no
// transport of its own goes through http.DefaultTransport, so wrapping it
// covers the price loop, the token resolver, the safety check and the
// feeds alike.
type cgCeiling struct {
	next    http.RoundTripper
	pool    *pgxpool.Pool
	ceiling int
}

func (c cgCeiling) RoundTrip(r *http.Request) (*http.Response, error) {
	host := strings.ToLower(r.URL.Hostname())
	if host == "coingecko.com" || strings.HasSuffix(host, ".coingecko.com") {
		ok, _, err := quota.Take(r.Context(), c.pool, CoinGeckoCount, c.ceiling)
		if err != nil {
			return nil, fmt.Errorf("CoinGecko call not counted, so not sent: %w", err)
		}
		if !ok {
			return nil, fmt.Errorf("CoinGecko: research's %d calls for today are used; it resumes at 00:00 UTC", c.ceiling)
		}
	}
	return c.next.RoundTrip(r)
}

// installCoinGeckoCeiling wraps http.DefaultTransport with the daily
// ceiling MANDATE_RESEARCH_CG_PER_DAY (default 150; 0 sends no CoinGecko
// call at all), shared with the research worker.
func installCoinGeckoCeiling(_ context.Context, pool *pgxpool.Pool) {
	n, err := strconv.Atoi(env("MANDATE_RESEARCH_CG_PER_DAY", "150"))
	if err != nil || n < 0 {
		n = 150
	}
	http.DefaultTransport = cgCeiling{next: http.DefaultTransport, pool: pool, ceiling: n}
	log.Printf("coingecko: at most %d calls a day for research, core and worker together", n)
}
