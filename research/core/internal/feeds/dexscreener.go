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

// DexScreenerFeed reads the latest paid token profiles and the top boosts.
// Both are paid placements: projects pay DexScreener to appear there, so the
// lists are mostly memecoins. Since 12 Oct 2026 (1,288 finds in 7 days, 3
// past the safety check) each listed token's pools are read in batches of
// 30 per chain, and only a token whose best pool clears the liquidity and
// 24 hour volume floors is kept; the poller also caps new DexScreener finds
// a day (feed_dexscreener_daily_cap). The gate and the Scout discount what
// is left as attention, not value.
type DexScreenerFeed struct {
	c    *clients.Clients
	opts func(context.Context) DexOptions
}

// DexOptions are the feed's floors (feed_dexscreener_min_*).
type DexOptions struct {
	MinLiquidityUSD float64
	MinVolumeUSD    float64
}

func dexOptions(pool *pgxpool.Pool) func(context.Context) DexOptions {
	return func(ctx context.Context) DexOptions {
		if pool == nil {
			return DexOptions{MinLiquidityUSD: 50000, MinVolumeUSD: 50000}
		}
		return DexOptions{MinLiquidityUSD: knobs.Float(ctx, pool, "feed_dexscreener_min_liquidity_usd"),
			MinVolumeUSD: knobs.Float(ctx, pool, "feed_dexscreener_min_volume_usd")}
	}
}

func (f *DexScreenerFeed) Name() string            { return "dexscreener" }
func (f *DexScreenerFeed) Interval() time.Duration { return 10 * time.Minute }

var chainAlias = map[string]string{"solana": "solana", "ethereum": "ethereum", "base": "base", "bsc": "bsc",
	"arbitrum": "arbitrum", "polygon": "polygon", "avalanche": "avalanche", "sui": "sui", "ton": "ton", "robinhood": "robinhood"}

func (f *DexScreenerFeed) Poll(ctx context.Context) ([]Event, error) {
	ctx = clients.Fresh(ctx) // a list that changes every few minutes must not come from the per-run memo
	var events []Event
	seen := map[string]bool{}
	add := func(list []clients.DSProfile, r *clients.Resp, boosted bool) {
		for _, p := range list {
			chain, ok := chainAlias[strings.ToLower(p.ChainID)]
			if !ok || p.TokenAddress == "" {
				continue
			}
			key := chain + ":" + strings.ToLower(p.TokenAddress)
			if seen[key] {
				continue
			}
			seen[key] = true
			links := map[string]string{}
			for _, l := range p.Links {
				t := strings.ToLower(l.Type)
				if t == "" {
					t = strings.ToLower(l.Label)
				}
				if t == "" {
					t = "website"
				}
				if _, dup := links[t]; !dup {
					links[t] = l.URL
				}
			}
			sig := map[string]float64{}
			reason := "Paid DexScreener profile"
			if boosted {
				sig["boost_amount"] = p.Amount
				reason = "Paid DexScreener boost"
				if p.Amount > 0 {
					reason = fmt.Sprintf("Paid DexScreener boost (%s boosts)", plainCount(p.Amount))
				}
			}
			raw, _ := json.Marshal(p)
			events = append(events, Event{
				Feed: f.Name(), Kind: "token", Chain: chain, Identifier: p.TokenAddress,
				URL: p.URL, SourceURL: r.URL, BodyHash: r.Hash, SeenAt: r.FetchedAt,
				Signals: sig, Links: links, Raw: raw, Reason: reason, Description: p.Description,
			})
		}
	}
	profiles, r1, err := f.c.DexScreener.ProfilesLatest(ctx)
	if err != nil {
		return nil, err
	}
	add(profiles, r1, false)
	boosts, r2, err := f.c.DexScreener.BoostsTop(ctx)
	if err == nil {
		add(boosts, r2, true)
	}
	kept, perr := f.floor(ctx, events)
	if err == nil {
		err = perr
	}
	return kept, err
}

// floor reads each listed token's pools (30 tokens per call, per chain),
// fills in its name, symbol, liquidity and volume from its best pool, and
// keeps only the tokens above both floors. A chain whose call fails keeps
// its tokens unread rather than dropping them, and the error is returned.
func (f *DexScreenerFeed) floor(ctx context.Context, events []Event) ([]Event, error) {
	o := DexOptions{MinLiquidityUSD: 50000, MinVolumeUSD: 50000}
	if f.opts != nil {
		o = f.opts(ctx)
	}
	byChain := map[string][]int{}
	for i, e := range events {
		byChain[e.Chain] = append(byChain[e.Chain], i)
	}
	keep := make([]bool, len(events))
	var firstErr error
	for chain, idx := range byChain {
		for start := 0; start < len(idx); start += 30 {
			end := min(start+30, len(idx))
			addrs := make([]string, 0, end-start)
			for _, i := range idx[start:end] {
				addrs = append(addrs, events[i].Identifier)
			}
			pairs, _, err := f.c.DexScreener.TokensPairs(ctx, chain, addrs)
			if err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("dexscreener pools on %s: %w", chain, err)
				}
				for _, i := range idx[start:end] {
					keep[i] = true
				}
				continue
			}
			for _, i := range idx[start:end] {
				ps := pairs[events[i].Identifier]
				if len(ps) == 0 {
					continue
				}
				best := ps[0]
				for _, p := range ps[1:] {
					if p.Liquidity.Usd > best.Liquidity.Usd {
						best = p
					}
				}
				e := &events[i]
				tok := best.BaseToken
				if !strings.EqualFold(tok.Address, e.Identifier) {
					tok.Name, tok.Symbol = "", best.QuoteToken.Symbol
				}
				e.Name, e.Symbol = tok.Name, tok.Symbol
				e.Signals["liquidity_usd"] = best.Liquidity.Usd
				e.Signals["volume_24h_usd"] = best.Volume.H24
				if best.MarketCap > 0 {
					e.Signals["market_cap_usd"] = best.MarketCap
				}
				if best.PairCreatedAt > 0 {
					e.Signals["pair_created_at"] = float64(best.PairCreatedAt / 1000)
				}
				e.Reason += fmt.Sprintf(": %s in its pool, %s traded in 24h", compactUSD(best.Liquidity.Usd), compactUSD(best.Volume.H24))
				keep[i] = best.Liquidity.Usd >= o.MinLiquidityUSD && best.Volume.H24 >= o.MinVolumeUSD
			}
		}
	}
	out := events[:0:0]
	for i, e := range events {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out, firstErr
}
