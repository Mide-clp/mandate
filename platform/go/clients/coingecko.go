package clients

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// CoinGecko is the CoinGecko API client.
// NewClients makes the Demo client from COINGECKO_API_KEY.
// NewCoinGeckoDemo, NewCoinGeckoPro and NewCoinGeckoProFrom make a client for an app with its own key.
type CoinGecko struct {
	c    *Client
	key  string
	base string
	pro  bool
	// keyFn, if set, is read at each call instead of key.
	// The operator can fill in or change the key file while the app runs.
	keyFn func() string
}

// CoinGecko hosts. Each path of the client starts with /api/v3.
// Thus the Pro calls go to https://pro-api.coingecko.com/api/v3/...
const (
	CoinGeckoDemoRoot = "https://api.coingecko.com"
	CoinGeckoProRoot  = "https://pro-api.coingecko.com"
)

// NewCoinGeckoDemo is the Demo (free key) client on api.coingecko.com.
// It sends x-cg-demo-api-key. key can be "" for the public limit without a key.
func NewCoinGeckoDemo(c *Client, key string) *CoinGecko {
	return &CoinGecko{c: c, key: key}
}

// NewCoinGeckoPro is the paid client on pro-api.coingecko.com. It sends x-cg-pro-api-key.
// All calls in the process share one pro-api.coingecko.com limiter (sharedRates).
func NewCoinGeckoPro(c *Client, key string) *CoinGecko {
	return &CoinGecko{c: c, key: key, base: CoinGeckoProRoot, pro: true}
}

// NewCoinGeckoProFrom is the Pro client. It reads its key from key() at each call.
// An example is SecretFunc("COINGECKO_API_KEY"), which reads COINGECKO_API_KEY_FILE, then COINGECKO_API_KEY.
// Each call is live. When a key appears in the file, the client uses it without a restart.
func NewCoinGeckoProFrom(c *Client, key func() string) *CoinGecko {
	g := NewCoinGeckoPro(c, "")
	g.keyFn = key
	return g
}

func (g *CoinGecko) currentKey() string {
	if g.keyFn != nil {
		return strings.TrimSpace(g.keyFn())
	}
	return g.key
}

// route selects the client and headers for one call from one read of the key.
func (g *CoinGecko) route() (*Client, map[string]string) {
	return g.c, g.headersFor(g.currentKey())
}

func (g *CoinGecko) root() string {
	if g.base != "" {
		return g.base
	}
	return CoinGeckoDemoRoot
}

func (g *CoinGecko) headersFor(key string) map[string]string {
	if key == "" {
		return nil
	}
	if g.pro {
		return map[string]string{"x-cg-pro-api-key": key}
	}
	return map[string]string{"x-cg-demo-api-key": key}
}

// Get calls a CoinGecko endpoint on the host of this client and decodes the body into out.
// out can be nil.
// It uses the same auth header, limiter, memo and snapshot store as the built-in methods.
//
// pathAndQuery is relative to the host and starts with /api/v3/...
// An example is "/api/v3/onchain/networks/solana/dexes?page=2".
// Get adds /api/v3 to a path without it ("/onchain/categories", "simple/price?ids=bitcoin").
// Get refuses absolute URLs.
// It also refuses a credential in the query (x_cg_pro_api_key and the names of IsCredentialParam).
// The key goes only in the header, never in a URL that a store can keep.
func (g *CoinGecko) Get(ctx context.Context, pathAndQuery string, out any) (*Resp, error) {
	u, err := g.apiURL(pathAndQuery)
	if err != nil {
		return nil, err
	}
	return g.getJSON(ctx, u, out)
}

// apiURL returns the full URL for a path relative to the host.
// It adds /api/v3 when it is missing.
func (g *CoinGecko) apiURL(pathAndQuery string) (string, error) {
	p := strings.TrimSpace(pathAndQuery)
	if p == "" || strings.Contains(p, "://") || strings.HasPrefix(p, "//") {
		return "", fmt.Errorf("coingecko: Get takes a path relative to the host, got %q", SafeURL(p))
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if p != "/api/v3" && !strings.HasPrefix(p, "/api/v3/") && !strings.HasPrefix(p, "/api/v3?") {
		p = "/api/v3" + p
	}
	if i := strings.IndexByte(p, '?'); i >= 0 {
		q, err := url.ParseQuery(p[i+1:])
		if err != nil {
			return "", fmt.Errorf("coingecko: bad query in %q: %w", SafeURL(g.root()+p), err)
		}
		for k := range q {
			if IsCredentialParam(k) {
				return "", fmt.Errorf("coingecko: credential parameter %q in the URL; the key is sent as a header", k)
			}
		}
	}
	return g.root() + p, nil
}

// get is Get for the built-in methods: a path below /api/v3 and a query.
// The query is sorted by name (url.Values.Encode).
func (g *CoinGecko) get(ctx context.Context, path string, q url.Values, out any) (*Resp, error) {
	u := g.root() + "/api/v3" + path
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	return g.getJSON(ctx, u, out)
}

// KeyUsage holds the plan and monthly credit use of the Pro key (GET /api/v3/key).
type KeyUsage struct {
	Plan                         string `json:"plan"`
	RateLimitRequestPerMinute    int64  `json:"rate_limit_request_per_minute"`
	MonthlyCallCredit            int64  `json:"monthly_call_credit"`
	CurrentTotalMonthlyCalls     int64  `json:"current_total_monthly_calls"`
	CurrentRemainingMonthlyCalls int64  `json:"current_remaining_monthly_calls"`
}

// Key reads the plan, rate limit and monthly credit use of the key.
// It is a Pro endpoint. The client never keeps its reply in the memo.
func (g *CoinGecko) Key(ctx context.Context) (KeyUsage, error) {
	var out KeyUsage
	_, err := g.getJSON(Fresh(NoSnapshot(ctx)), g.root()+"/api/v3/key", &out)
	if err != nil {
		return KeyUsage{}, err
	}
	return out, nil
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
	// AssetPlatformID is the platform of the coin, for example ethereum for BAT and arbitrum-one for ARB.
	// It is null for the own coin of a layer 1.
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
	r, err := g.getJSON(ctx, g.root()+"/api/v3/search/trending", &out)
	return &out, r, err
}

func (g *CoinGecko) Markets(ctx context.Context, ids []string) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&per_page=250&ids=" + url.QueryEscape(strings.Join(ids, ","))
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

func (g *CoinGecko) Coin(ctx context.Context, id string) (*CGCoin, *Resp, error) {
	var out CGCoin
	u := g.root() + "/api/v3/coins/" + url.PathEscape(id) + "?localization=false&tickers=false&community_data=false&developer_data=false&sparkline=false"
	r, err := g.getJSON(ctx, u, &out)
	return &out, r, err
}

// CGListCoin is one row of the full coin list (id, symbol, name).
type CGListCoin struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

// CGCategory is one category with its market values.
type CGCategory struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	MarketCap       *float64 `json:"market_cap"`
	MarketCapChange *float64 `json:"market_cap_change_24h"`
	Volume24h       *float64 `json:"volume_24h"`
	Top3            []string `json:"top_3_coins_id"`
	UpdatedAt       string   `json:"updated_at"`
}

// CoinsList returns all coins that CoinGecko knows.
// It is approximately 20,000 rows in one call, free on the Demo key.
// Callers keep it for a day.
func (g *CoinGecko) CoinsList(ctx context.Context) ([]CGListCoin, *Resp, error) {
	var out []CGListCoin
	r, err := g.getJSON(ctx, g.root()+"/api/v3/coins/list", &out)
	return out, r, err
}

// Categories returns all categories with their market cap and 24-hour change.
func (g *CoinGecko) Categories(ctx context.Context) ([]CGCategory, *Resp, error) {
	var out []CGCategory
	r, err := g.getJSON(ctx, g.root()+"/api/v3/coins/categories", &out)
	return out, r, err
}

// MarketsByCategory returns the largest coins of one category by market cap.
func (g *CoinGecko) MarketsByCategory(ctx context.Context, category string, perPage int) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=" + strconv.Itoa(perPage) + "&category=" + url.QueryEscape(category)
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsBySymbol returns all coins with one symbol, largest first.
// Use it to identify coins that have the same ticker.
func (g *CoinGecko) MarketsBySymbol(ctx context.Context, symbol string) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=50&include_tokens=all&symbols=" + url.QueryEscape(strings.ToLower(symbol))
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// CGMarketChange is a markets row with the 7-day and 30-day price changes.
// The theme scan reads them (price_change_percentage=7d,30d).
type CGMarketChange struct {
	CGMarket
	Change24h *float64 `json:"price_change_percentage_24h"`
	Change7d  *float64 `json:"price_change_percentage_7d_in_currency"`
	Change30d *float64 `json:"price_change_percentage_30d_in_currency"`
}

// MarketsTop returns one page of the largest coins by market cap, with their 7-day and 30-day changes.
// page starts at 1. A page has 250 rows.
func (g *CoinGecko) MarketsTop(ctx context.Context, page int) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=250&page=" + strconv.Itoa(page) + "&price_change_percentage=7d,30d"
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsInCategory returns the members of a category by market cap, with their 7-day and 30-day changes.
func (g *CoinGecko) MarketsInCategory(ctx context.Context, category string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=100&price_change_percentage=7d,30d&category=" + url.QueryEscape(category)
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsChange returns the given coins with their 7-day and 30-day changes.
func (g *CoinGecko) MarketsChange(ctx context.Context, ids []string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&per_page=250&price_change_percentage=7d,30d&ids=" + url.QueryEscape(strings.Join(ids, ","))
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// CGGlobal holds the values of the full market.
type CGGlobal struct {
	Data struct {
		TotalMarketCap      map[string]float64 `json:"total_market_cap"`
		MarketCapPercentage map[string]float64 `json:"market_cap_percentage"`
		// FearAndGreedIndex is the index of today (all plans). It is nil when missing.
		FearAndGreedIndex *CGFearGreedNow `json:"fear_and_greed_index"`
	} `json:"data"`
}

// CGFearGreedNow is the current Fear and Greed index: 0-100 and its word.
// The words are extreme_fear 0-30, fear 31-45, neutral 46-55, greed 56-70 and extreme_greed 71-100.
type CGFearGreedNow struct {
	Value     int    `json:"value"`
	Sentiment string `json:"sentiment"`
}

// Global returns the total market cap and dominance (one call).
func (g *CoinGecko) Global(ctx context.Context) (*CGGlobal, *Resp, error) {
	var out CGGlobal
	r, err := g.getJSON(ctx, g.root()+"/api/v3/global", &out)
	return &out, r, err
}

// CGChart holds the daily price, market cap and volume of a coin, as [ms, value] pairs.
type CGChart struct {
	Prices       [][2]float64 `json:"prices"`
	MarketCaps   [][2]float64 `json:"market_caps"`
	TotalVolumes [][2]float64 `json:"total_volumes"`
}

// MarketChart returns the daily USD data of a coin for the last days.
// The Demo key allows 365 days.
// MarketChartWith takes other currencies, intervals and "max".
func (g *CoinGecko) MarketChart(ctx context.Context, id string, days int) (*CGChart, *Resp, error) {
	return g.MarketChartWith(ctx, id, CGMarketChartOpts{Days: strconv.Itoa(days), Interval: "daily"})
}

// CGCoinCategories holds the category names that CoinGecko gives a coin.
type CGCoinCategories struct {
	ID         string   `json:"id"`
	Symbol     string   `json:"symbol"`
	Name       string   `json:"name"`
	Categories []string `json:"categories"`
}

// CoinCategories returns the category names of a coin (one call).
func (g *CoinGecko) CoinCategories(ctx context.Context, id string) (*CGCoinCategories, *Resp, error) {
	var out CGCoinCategories
	u := g.root() + "/api/v3/coins/" + url.PathEscape(id) + "?localization=false&tickers=false&market_data=false&community_data=false&developer_data=false&sparkline=false"
	r, err := g.getJSON(ctx, u, &out)
	return &out, r, err
}

// getJSON sends one GET with the current key.
func (g *CoinGecko) getJSON(ctx context.Context, u string, out any) (*Resp, error) {
	c, h := g.route()
	return c.GetJSON(ctx, u, h, out)
}

// headers returns the auth headers for a live call with the current key.
func (g *CoinGecko) headers() map[string]string { return g.headersFor(g.currentKey()) }
