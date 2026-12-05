package feeds

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// CoinGeckoFeed reads trending search coins and enriches them with market
// numbers in one markets call.
type CoinGeckoFeed struct{ c *clients.Clients }

func (f *CoinGeckoFeed) Name() string            { return "coingecko" }
func (f *CoinGeckoFeed) Interval() time.Duration { return 30 * time.Minute }

func (f *CoinGeckoFeed) Poll(ctx context.Context) ([]Event, error) {
	ctx = clients.Fresh(ctx)
	tr, r, err := f.c.CoinGecko.Trending(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range tr.Coins {
		if c.Item.ID != "" {
			ids = append(ids, c.Item.ID)
		}
	}
	markets := map[string]clients.CGMarket{}
	if len(ids) > 0 {
		if ms, _, err := f.c.CoinGecko.Markets(ctx, ids); err == nil {
			for _, m := range ms {
				markets[m.ID] = m
			}
		}
	}
	var events []Event
	for i, c := range tr.Coins {
		it := c.Item
		if it.ID == "" {
			continue
		}
		sig := map[string]float64{}
		if it.MarketCapRank > 0 {
			sig["market_cap_rank"] = float64(it.MarketCapRank)
		}
		if m, ok := markets[it.ID]; ok {
			sig["market_cap_usd"] = m.MarketCap
			sig["volume_24h_usd"] = m.TotalVolume
			sig["price_usd"] = m.Price
		}
		raw, _ := json.Marshal(it)
		events = append(events, Event{
			Feed: f.Name(), Kind: "coin", Identifier: it.ID, Name: it.Name, Symbol: it.Symbol,
			URL: "https://www.coingecko.com/en/coins/" + it.ID, SourceURL: r.URL, BodyHash: r.Hash,
			SeenAt: r.FetchedAt, Signals: sig, Links: map[string]string{}, Raw: raw,
			Reason: fmt.Sprintf("Trending search on CoinGecko (#%d of %d)", i+1, len(tr.Coins)),
		})
	}
	return events, nil
}
