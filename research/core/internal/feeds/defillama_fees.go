package feeds

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// DefiLlamaFeesFeed reads DefiLlama's fees overview (one call, every
// protocol) and emits the protocols whose fees over the last 7 days grew
// most against the 7 days before, above a weekly floor: people paying to
// use something is usage, not attention.
type DefiLlamaFeesFeed struct {
	c    *clients.Clients
	opts func(context.Context) FeesOptions
}

// FeesOptions are the feed's floors (feed_defillama_fees_min_*).
type FeesOptions struct {
	MinWeekUSD   float64
	MinGrowthPct float64
}

// feesTopN bounds one poll: the strongest growth first.
const feesTopN = 20

func feesOptions(pool *pgxpool.Pool) func(context.Context) FeesOptions {
	return func(ctx context.Context) FeesOptions {
		if pool == nil {
			return FeesOptions{MinWeekUSD: 50000, MinGrowthPct: 50}
		}
		return FeesOptions{MinWeekUSD: knobs.Float(ctx, pool, "feed_defillama_fees_min_usd"),
			MinGrowthPct: knobs.Float(ctx, pool, "feed_defillama_fees_min_growth_pct")}
	}
}

func (f *DefiLlamaFeesFeed) Name() string            { return "defillama_fees" }
func (f *DefiLlamaFeesFeed) Interval() time.Duration { return 6 * time.Hour }

type feeMover struct {
	p      clients.LlamaFeeProtocol
	growth float64
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func (f *DefiLlamaFeesFeed) Poll(ctx context.Context) ([]Event, error) {
	o := FeesOptions{MinWeekUSD: 50000, MinGrowthPct: 50}
	if f.opts != nil {
		o = f.opts(ctx)
	}
	all, r, err := f.c.DefiLlama.FeesOverview(clients.NoSnapshot(clients.Fresh(ctx)))
	if err != nil {
		return nil, err
	}
	var movers []feeMover
	for _, p := range all {
		if p.Slug == "" || (p.ProtocolType != "" && p.ProtocolType != "protocol") {
			continue // chains (Ethereum, Solana) list fees here too; they are not protocols
		}
		week, prior := val(p.Total7d), val(p.Prior7d)
		if week < o.MinWeekUSD || prior <= 0 {
			continue
		}
		g := (week/prior - 1) * 100
		if g < o.MinGrowthPct {
			continue
		}
		movers = append(movers, feeMover{p, g})
	}
	sort.Slice(movers, func(i, j int) bool {
		if movers[i].growth != movers[j].growth {
			return movers[i].growth > movers[j].growth
		}
		return movers[i].p.Slug < movers[j].p.Slug
	})
	if len(movers) > feesTopN {
		movers = movers[:feesTopN]
	}
	// The fees overview has no website or socials; the protocol list (the
	// DefiLlama feed's own call) does. Without it the finds go out bare.
	info := map[string]clients.LlamaProtocol{}
	if len(movers) > 0 {
		if list, _, err := f.c.DefiLlama.Protocols(clients.Fresh(ctx)); err == nil {
			for _, p := range list {
				info[p.Slug] = p
			}
		}
	}
	events := make([]Event, 0, len(movers))
	for _, m := range movers {
		p := m.p
		sig := map[string]float64{"fees_7d_usd": val(p.Total7d), "fees_prior_7d_usd": val(p.Prior7d), "fees_change_7d_pct": round2(m.growth)}
		if p.Total30d != nil {
			sig["fees_30d_usd"] = *p.Total30d
		}
		if p.Total24h != nil {
			sig["fees_24h_usd"] = *p.Total24h
		}
		chain := ""
		if len(p.Chains) == 1 {
			chain = p.Chains[0]
		}
		name := p.DisplayName
		if name == "" {
			name = p.Name
		}
		links, url, symbol := map[string]string{}, "", ""
		if lp, ok := info[p.Slug]; ok {
			url, symbol = lp.URL, lp.Symbol
			links = llamaLinks(lp)
			if lp.TVL > 0 {
				sig["tvl_usd"] = lp.TVL
			}
		}
		raw, _ := json.Marshal(p)
		events = append(events, Event{
			Feed: f.Name(), Kind: "protocol", Chain: chain, Identifier: p.Slug, Name: name, Symbol: symbol,
			URL: url, SourceURL: r.URL, BodyHash: r.Hash, SeenAt: r.FetchedAt,
			Signals: sig, Links: links, Raw: raw,
			Reason: feesWords(m.growth, val(p.Total7d)), Category: p.Category,
		})
	}
	return events, nil
}
