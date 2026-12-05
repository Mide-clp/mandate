package clients

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

type CoinGecko struct {
	c    *Client
	key  string
	base string
}

func (g *CoinGecko) root() string {
	if g.base != "" {
		return g.base
	}
	return "https://api.coingecko.com"
}

func (g *CoinGecko) headers() map[string]string {
	if g.key == "" {
		return nil
	}
	return map[string]string{"x-cg-demo-api-key": g.key}
}

type CGTrending struct {
	Coins []struct {
		Item struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			Symbol        string `json:"symbol"`
			MarketCapRank int    `json:"market_cap_rank"`
		} `json:"item"`
	} `json:"coins"`
}

type CGMarket struct {
	ID          string  `json:"id"`
	Symbol      string  `json:"symbol"`
	Name        string  `json:"name"`
	Price       float64 `json:"current_price"`
	MarketCap   float64 `json:"market_cap"`
	TotalVolume float64 `json:"total_volume"`
}

type CGCoin struct {
	ID        string            `json:"id"`
	Symbol    string            `json:"symbol"`
	Name      string            `json:"name"`
	Platforms map[string]string `json:"platforms"`
	// AssetPlatformID is the platform the coin is issued on (ethereum for
	// BAT, arbitrum-one for ARB); null for a layer 1's own coin.
	AssetPlatformID *string `json:"asset_platform_id"`
	Links           struct {
		Homepage          []string `json:"homepage"`
		TwitterScreenName string   `json:"twitter_screen_name"`
		TelegramChannel   string   `json:"telegram_channel_identifier"`
		ReposURL          struct {
			Github []string `json:"github"`
		} `json:"repos_url"`
	} `json:"links"`
	MarketData struct {
		MarketCap   map[string]float64 `json:"market_cap"`
		TotalVolume map[string]float64 `json:"total_volume"`
	} `json:"market_data"`
}

func (g *CoinGecko) Trending(ctx context.Context) (*CGTrending, *Resp, error) {
	var out CGTrending
	r, err := g.c.GetJSON(ctx, g.root()+"/api/v3/search/trending", g.headers(), &out)
	return &out, r, err
}

func (g *CoinGecko) Markets(ctx context.Context, ids []string) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&per_page=250&ids=" + url.QueryEscape(strings.Join(ids, ","))
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

func (g *CoinGecko) Coin(ctx context.Context, id string) (*CGCoin, *Resp, error) {
	var out CGCoin
	u := g.root() + "/api/v3/coins/" + url.PathEscape(id) + "?localization=false&tickers=false&community_data=false&developer_data=false&sparkline=false"
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return &out, r, err
}

// CGListCoin is one row of the full coin list (id, symbol, name).
type CGListCoin struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

// CGCategory is one category with its market figures.
type CGCategory struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	MarketCap       *float64 `json:"market_cap"`
	MarketCapChange *float64 `json:"market_cap_change_24h"`
	Volume24h       *float64 `json:"volume_24h"`
	Top3            []string `json:"top_3_coins_id"`
	UpdatedAt       string   `json:"updated_at"`
}

// CoinsList is every coin CoinGecko knows (about 20,000 rows, one call,
// free on the Demo key). Callers cache it for a day.
func (g *CoinGecko) CoinsList(ctx context.Context) ([]CGListCoin, *Resp, error) {
	var out []CGListCoin
	r, err := g.c.GetJSON(ctx, g.root()+"/api/v3/coins/list", g.headers(), &out)
	return out, r, err
}

// Categories is every category with its market cap and 24 hour change.
func (g *CoinGecko) Categories(ctx context.Context) ([]CGCategory, *Resp, error) {
	var out []CGCategory
	r, err := g.c.GetJSON(ctx, g.root()+"/api/v3/coins/categories", g.headers(), &out)
	return out, r, err
}

// MarketsByCategory is the largest coins of one category by market cap.
func (g *CoinGecko) MarketsByCategory(ctx context.Context, category string, perPage int) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=" + strconv.Itoa(perPage) + "&category=" + url.QueryEscape(category)
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

// MarketsBySymbol is every coin trading under one symbol, largest first,
// to tell apart coins that share a ticker.
func (g *CoinGecko) MarketsBySymbol(ctx context.Context, symbol string) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=50&include_tokens=all&symbols=" + url.QueryEscape(strings.ToLower(symbol))
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

// CGMarketChange is a markets row with the 7 and 30 day price changes the
// theme scan reads (price_change_percentage=7d,30d).
type CGMarketChange struct {
	CGMarket
	Change24h *float64 `json:"price_change_percentage_24h"`
	Change7d  *float64 `json:"price_change_percentage_7d_in_currency"`
	Change30d *float64 `json:"price_change_percentage_30d_in_currency"`
}

// MarketsTop is one page of the largest coins by market cap with their 7
// and 30 day changes (page from 1, 250 a page).
func (g *CoinGecko) MarketsTop(ctx context.Context, page int) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=250&page=" + strconv.Itoa(page) + "&price_change_percentage=7d,30d"
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

// MarketsInCategory is a category's members by market cap with their 7 and
// 30 day changes.
func (g *CoinGecko) MarketsInCategory(ctx context.Context, category string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=100&price_change_percentage=7d,30d&category=" + url.QueryEscape(category)
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

// MarketsChange is the given coins with their 7 and 30 day changes.
func (g *CoinGecko) MarketsChange(ctx context.Context, ids []string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&per_page=250&price_change_percentage=7d,30d&ids=" + url.QueryEscape(strings.Join(ids, ","))
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

// CGGlobal is the whole market's figures.
type CGGlobal struct {
	Data struct {
		TotalMarketCap      map[string]float64 `json:"total_market_cap"`
		MarketCapPercentage map[string]float64 `json:"market_cap_percentage"`
	} `json:"data"`
}

// Global is the total market cap and dominance (one call).
func (g *CoinGecko) Global(ctx context.Context) (*CGGlobal, *Resp, error) {
	var out CGGlobal
	r, err := g.c.GetJSON(ctx, g.root()+"/api/v3/global", g.headers(), &out)
	return &out, r, err
}

// CGChart is a coin's daily price, market cap and volume, [ms, value] pairs.
type CGChart struct {
	Prices       [][2]float64 `json:"prices"`
	MarketCaps   [][2]float64 `json:"market_caps"`
	TotalVolumes [][2]float64 `json:"total_volumes"`
}

// MarketChart is a coin's last days of daily data (the Demo key allows 365).
func (g *CoinGecko) MarketChart(ctx context.Context, id string, days int) (*CGChart, *Resp, error) {
	var out CGChart
	u := g.root() + "/api/v3/coins/" + url.PathEscape(id) + "/market_chart?vs_currency=usd&interval=daily&days=" + strconv.Itoa(days)
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return &out, r, err
}

// CGCoinCategories is the category names CoinGecko gives a coin.
type CGCoinCategories struct {
	ID         string   `json:"id"`
	Symbol     string   `json:"symbol"`
	Name       string   `json:"name"`
	Categories []string `json:"categories"`
}

// CoinCategories is a coin's category names (one call).
func (g *CoinGecko) CoinCategories(ctx context.Context, id string) (*CGCoinCategories, *Resp, error) {
	var out CGCoinCategories
	u := g.root() + "/api/v3/coins/" + url.PathEscape(id) + "?localization=false&tickers=false&market_data=false&community_data=false&developer_data=false&sparkline=false"
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return &out, r, err
}
