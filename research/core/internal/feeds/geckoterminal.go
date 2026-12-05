package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// GeckoTerminalFeed reads the trending pools of each chosen network (one
// call per network, 4 seconds apart) and keeps a pool only when it traded
// enough in 24 hours, holds enough money and is old enough. The token kept
// is the pool's non-major side: a WETH, USDC or SOL leg is never a find.
// Unlike DexScreener's lists nobody pays to appear here.
type GeckoTerminalFeed struct {
	c    *clients.Clients
	opts func(context.Context) GeckoOptions
}

// GeckoOptions are the feed's networks and floors (feed_geckoterminal_*).
type GeckoOptions struct {
	Networks        []string
	MinVolumeUSD    float64
	MinLiquidityUSD float64
	MinAge          time.Duration
}

// DefaultGeckoOptions are the knob defaults.
var DefaultGeckoOptions = GeckoOptions{Networks: []string{"eth", "base", "arbitrum", "solana", "robinhood"},
	MinVolumeUSD: 250000, MinLiquidityUSD: 50000, MinAge: 24 * time.Hour}

func geckoOptions(pool *pgxpool.Pool) func(context.Context) GeckoOptions {
	return func(ctx context.Context) GeckoOptions {
		if pool == nil {
			return DefaultGeckoOptions
		}
		return GeckoOptions{Networks: knobs.Strings(ctx, pool, "feed_geckoterminal_networks"),
			MinVolumeUSD:    knobs.Float(ctx, pool, "feed_geckoterminal_min_volume_usd"),
			MinLiquidityUSD: knobs.Float(ctx, pool, "feed_geckoterminal_min_liquidity_usd"),
			MinAge:          time.Duration(knobs.Int(ctx, pool, "feed_geckoterminal_min_age_hours")) * time.Hour}
	}
}

func (f *GeckoTerminalFeed) Name() string            { return "geckoterminal" }
func (f *GeckoTerminalFeed) Interval() time.Duration { return 30 * time.Minute }

// geckoChain maps a GeckoTerminal network id to Mandate's chain name.
var geckoChain = map[string]string{"eth": "ethereum", "base": "base", "arbitrum": "arbitrum", "solana": "solana", "robinhood": "robinhood",
	"bsc": "bsc", "polygon_pos": "polygon", "avax": "avalanche", "sui-network": "sui", "ton": "ton"}

// geckoNetworkWord names a network in a reason.
var geckoNetworkWord = map[string]string{"eth": "Ethereum", "base": "Base", "arbitrum": "Arbitrum", "solana": "Solana", "robinhood": "Robinhood Chain",
	"bsc": "BNB Chain", "polygon_pos": "Polygon", "avax": "Avalanche", "sui-network": "Sui", "ton": "TON"}

// majors are the stablecoins, wrapped natives and large coins that sit on
// one side of most pools; neither side of a pool of two majors is a find.
var majors = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`usdc usdt dai usde usds usdg pyusd fdusd tusd usdbc usdc.e usdt0 usd0 usd1 frax lusd gho crvusd rlusd eurc
		eth weth steth wsteth reth cbeth weeth ezeth btc wbtc cbbtc tbtc lbtc sol wsol msol jitosol jupsol bnb wbnb pol wpol matic wmatic avax wavax
		arb op sui wsui ton`) {
		majors[s] = true
	}
}

// IsMajor reports whether a symbol is a stablecoin, a wrapped native or a
// large coin (the feeds skip it as a find).
func IsMajor(symbol string) bool { return majors[strings.ToLower(strings.TrimSpace(symbol))] }

func (f *GeckoTerminalFeed) Poll(ctx context.Context) ([]Event, error) {
	o := DefaultGeckoOptions
	if f.opts != nil {
		o = f.opts(ctx)
	}
	ctx = clients.Fresh(ctx)
	best := map[string]int{}
	var events []Event
	var errs []string
	for _, net := range o.Networks {
		chain, ok := geckoChain[net]
		if !ok {
			continue
		}
		pools, r, err := f.c.Gecko.TrendingPools(ctx, net)
		if err != nil {
			errs = append(errs, net+": "+err.Error())
			if ctx.Err() != nil {
				break
			}
			continue
		}
		for rank, p := range pools {
			tok := p.Base
			if IsMajor(tok.Symbol) {
				tok = p.Quote
			}
			if tok.Address == "" || IsMajor(tok.Symbol) {
				continue
			}
			if p.Volume24hUSD < o.MinVolumeUSD || p.ReserveUSD < o.MinLiquidityUSD {
				continue
			}
			if !p.CreatedAt.IsZero() && r.FetchedAt.Sub(p.CreatedAt) < o.MinAge {
				continue
			}
			key := chain + ":" + strings.ToLower(tok.Address)
			if i, dup := best[key]; dup {
				if events[i].Signals["volume_24h_usd"] >= p.Volume24hUSD {
					continue
				}
				events[i] = f.event(net, chain, rank, p, tok, r)
				continue
			}
			best[key] = len(events)
			events = append(events, f.event(net, chain, rank, p, tok, r))
		}
	}
	if len(errs) > 0 {
		return events, fmt.Errorf("geckoterminal: %s", strings.Join(errs, "; "))
	}
	return events, nil
}

func (f *GeckoTerminalFeed) event(net, chain string, rank int, p clients.GTPool, tok clients.GTToken, r *clients.Resp) Event {
	sig := map[string]float64{"liquidity_usd": p.ReserveUSD, "volume_24h_usd": p.Volume24hUSD, "price_change_24h_pct": p.Change24hPct,
		"trending_rank": float64(rank + 1)}
	if p.FDVUSD > 0 {
		sig["fdv_usd"] = p.FDVUSD
	}
	if p.MarketCapUSD > 0 {
		sig["market_cap_usd"] = p.MarketCapUSD
	}
	if !p.CreatedAt.IsZero() {
		sig["pair_created_at"] = float64(p.CreatedAt.Unix())
	}
	if p.Buys24h+p.Sells24h > 0 {
		sig["txns_24h"] = float64(p.Buys24h + p.Sells24h)
	}
	links := map[string]string{}
	if tok.CoinGeckoID != "" {
		links["coingecko"] = "https://www.coingecko.com/en/coins/" + tok.CoinGeckoID
	}
	raw, _ := json.Marshal(map[string]any{"network": net, "pool": p.Address, "pool_name": p.Name, "dex": p.DEX, "token": tok,
		"created_at": p.CreatedAt, "reserve_usd": p.ReserveUSD, "volume_24h_usd": p.Volume24hUSD, "change_24h_pct": p.Change24hPct})
	return Event{
		Feed: f.Name(), Kind: "token", Chain: chain, Identifier: tok.Address, Name: tok.Name, Symbol: tok.Symbol,
		URL: "https://www.geckoterminal.com/" + net + "/pools/" + p.Address, SourceURL: r.URL, BodyHash: r.Hash, SeenAt: r.FetchedAt,
		Signals: sig, Links: links, Raw: raw,
		Reason: fmt.Sprintf("Trending on GeckoTerminal (%s): %s 24h volume, %s in 24h", geckoNetworkWord[net], compactUSD(p.Volume24hUSD), signedPct(p.Change24hPct)),
	}
}
