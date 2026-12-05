// Package feeds turns external listings into candidate rows. A Source polls
// one service and returns normalised events; the poller upserts them.
package feeds

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Event is one observation of a possible subject on one feed.
type Event struct {
	Feed       string
	Kind       string // token, coin, protocol
	Chain      string
	Identifier string
	Name       string
	Symbol     string
	URL        string
	SourceURL  string
	BodyHash   string
	SeenAt     time.Time
	Signals    map[string]float64
	Links      map[string]string
	Raw        json.RawMessage
	// Reason is why this feed listed it, in one plain line ("Trending on
	// GeckoTerminal (Base): $1.2M 24h volume, +34% in 24h").
	Reason string
	// Description, Category and Categories feed the label rules: a
	// DexScreener profile's own words, a DefiLlama category, CoinGecko
	// category ids. None is stored as a column.
	Description string
	Category    string
	Categories  []string
}

// Source is one feed adapter.
type Source interface {
	Name() string
	Interval() time.Duration
	Poll(ctx context.Context) ([]Event, error)
}

// All lists the feeds that call a service, in the order they are started.
// pool is where the feeds read their knobs and keep their snapshots; nil
// (tests) leaves every knob at its default and the snapshot feeds out.
func All(c *clients.Clients, pool *pgxpool.Pool) []Source {
	out := []Source{
		&DexScreenerFeed{c: c, opts: dexOptions(pool)},
		&CoinGeckoFeed{c: c},
		&DefiLlamaFeed{c: c},
		&DefiLlamaFeesFeed{c: c, opts: feesOptions(pool)},
		&GeckoTerminalFeed{c: c, opts: geckoOptions(pool)},
	}
	if pool != nil {
		out = append(out, NewExchangeListings(pool, c), NewCategories(pool, c))
	}
	return out
}

// Reads says in plain words what each feed reads, for Find new. Keep it in
// step with the feed's Poll.
var Reads = map[string]string{
	"dexscreener":          "Paid DexScreener token profiles and top boosts (projects pay to appear there), kept only when the token's best pool clears the liquidity and volume floors, and at most a few new ones a day.",
	"coingecko":            "CoinGecko's trending searches: the 15 coins people searched most in the last 24 hours.",
	"defillama":            "DefiLlama protocols listed in the last 60 days, and the 20 with the biggest 7-day rise in money locked (above $5M).",
	"defillama_fees":       "DefiLlama's fees for every protocol: the ones whose fees grew most this week against the week before, above a weekly floor.",
	"geckoterminal":        "GeckoTerminal's trending pools on the chosen networks, kept only above the volume, liquidity and pool age floors; stablecoins and major coins are skipped.",
	"exchange_listings":    "Binance, Coinbase and OKX spot markets once a day: a coin newly listed on any of them, matched to its CoinGecko page.",
	"coingecko_categories": "Every CoinGecko category once a day (the theme scan's history), and which large coins sit in each category the labels use. Finds nothing itself.",
	"mispricing":           "Mandate's own reports: watched coins whose price today sits outside the fair value range their latest report drew.",
	"theme":                "Mandate's own theme scan: each theme's leader, the coins catching up to it and its picks and shovels, at most a few catch-up coins per theme a week.",
}
