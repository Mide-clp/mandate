package feeds

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// DefiLlamaFeed emits protocols listed in the last 60 days and the strongest
// seven-day TVL movers above a floor: usage before attention.
type DefiLlamaFeed struct{ c *clients.Clients }

func (f *DefiLlamaFeed) Name() string            { return "defillama" }
func (f *DefiLlamaFeed) Interval() time.Duration { return time.Hour }

const (
	llamaNewDays   = 60
	llamaMoverMin  = 5_000_000.0
	llamaMoverTopN = 20
)

func (f *DefiLlamaFeed) Poll(ctx context.Context) ([]Event, error) {
	ctx = clients.Fresh(ctx)
	all, r, err := f.c.DefiLlama.Protocols(ctx)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-llamaNewDays * 24 * time.Hour).Unix()
	var picked []clients.LlamaProtocol
	seen := map[string]bool{}
	for _, p := range all {
		if p.ListedAt >= cutoff && p.TVL >= 100_000 {
			picked = append(picked, p)
			seen[p.Slug] = true
		}
	}
	movers := make([]clients.LlamaProtocol, 0, len(all))
	for _, p := range all {
		if p.TVL >= llamaMoverMin && p.Change7d != nil && !seen[p.Slug] {
			movers = append(movers, p)
		}
	}
	sort.Slice(movers, func(i, j int) bool { return *movers[i].Change7d > *movers[j].Change7d })
	if len(movers) > llamaMoverTopN {
		movers = movers[:llamaMoverTopN]
	}
	picked = append(picked, movers...)

	var events []Event
	for _, p := range picked {
		sig := map[string]float64{"tvl_usd": p.TVL}
		if p.Change7d != nil {
			sig["tvl_change_7d_pct"] = *p.Change7d
		}
		if p.ListedAt > 0 {
			sig["listed_at"] = float64(p.ListedAt)
		}
		links := llamaLinks(p)
		raw, _ := json.Marshal(p)
		chain := ""
		if len(p.Chains) == 1 {
			chain = p.Chains[0]
		}
		reason := ""
		if p.ListedAt >= cutoff {
			reason = "New on DefiLlama, listed " + daysWord(r.FetchedAt.Sub(time.Unix(p.ListedAt, 0)))
			if p.TVL > 0 {
				reason += ", " + compactUSD(p.TVL) + " locked"
			}
		} else if p.Change7d != nil {
			reason = tvlWords(*p.Change7d, p.TVL)
		}
		events = append(events, Event{
			Feed: f.Name(), Kind: "protocol", Chain: chain, Identifier: p.Slug, Name: p.Name, Symbol: p.Symbol,
			URL: p.URL, SourceURL: r.URL, BodyHash: r.Hash, SeenAt: r.FetchedAt, Signals: sig, Links: links, Raw: raw,
			Reason: reason, Category: p.Category,
		})
	}
	return events, nil
}

// llamaLinks are a protocol's website, X account, code and CoinGecko page.
func llamaLinks(p clients.LlamaProtocol) map[string]string {
	links := map[string]string{}
	if p.URL != "" {
		links["website"] = p.URL
	}
	if p.Twitter != "" {
		links["twitter"] = "https://x.com/" + p.Twitter
	}
	if len(p.Github) > 0 {
		links["github"] = "https://github.com/" + p.Github[0]
	}
	if p.GeckoID != "" {
		links["coingecko"] = "https://www.coingecko.com/en/coins/" + p.GeckoID
	}
	return links
}
