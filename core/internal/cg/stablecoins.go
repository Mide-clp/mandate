package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// EPMarkets is CoinGecko's coin list by market, here read for one category.
const EPMarkets = "/coins/markets"

// USDStablecoinCategory is CoinGecko's category of coins meant to hold $1.
const USDStablecoinCategory = "usd-stablecoin"

// StablecoinsFor is how long the category's coin list is kept.
const StablecoinsFor = 24 * time.Hour

// stablePages bounds the pages read (250 coins each).
const stablePages = 4

// USDStablecoins is the set of CoinGecko coin ids in its USD stablecoin
// category, read at most once a day.
func (c *Client) USDStablecoins(ctx context.Context) (map[string]bool, error) {
	c.mu.Lock()
	if c.stableIDs != nil && c.now().Sub(c.stableAt) < StablecoinsFor {
		ids := c.stableIDs
		c.mu.Unlock()
		return ids, nil
	}
	c.mu.Unlock()
	ids := map[string]bool{}
	for page := 1; page <= stablePages; page++ {
		a, err := c.Get(ctx, EPMarkets, "/api/v3/coins/markets", url.Values{"vs_currency": {"usd"}, "category": {USDStablecoinCategory},
			"per_page": {"250"}, "page": {strconv.Itoa(page)}})
		if err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		var body []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(a.Body, &body); err != nil {
			return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPMarkets)
		}
		for _, b := range body {
			if b.ID != "" {
				ids[b.ID] = true
			}
		}
		if len(body) < 250 {
			break
		}
	}
	c.mu.Lock()
	c.stableIDs, c.stableAt = ids, c.now()
	c.mu.Unlock()
	return ids, nil
}
