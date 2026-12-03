package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CoinGecko is the CoinGecko API client. NewClients makes the Demo one from
// COINGECKO_API_KEY; NewCoinGeckoDemo, NewCoinGeckoPro and
// NewCoinGeckoProReplay make one for an app that holds its own key.
type CoinGecko struct {
	c    *Client
	key  string
	base string
	pro  bool
	// keyFn, when set, is read on every call instead of key (a key file the
	// operator may fill in or change while the app runs).
	keyFn func() string
	// replay answers calls from replayDir whenever the current key is empty.
	replay    *Client
	replayDir string
}

// CoinGecko hosts. Every path the client builds starts with /api/v3, so the
// Pro calls go to https://pro-api.coingecko.com/api/v3/...
const (
	CoinGeckoDemoRoot = "https://api.coingecko.com"
	CoinGeckoProRoot  = "https://pro-api.coingecko.com"
)

// NewCoinGeckoDemo is the Demo (free key) client on api.coingecko.com,
// sending x-cg-demo-api-key; key may be "" for the keyless public limit.
func NewCoinGeckoDemo(c *Client, key string) *CoinGecko {
	return &CoinGecko{c: c, key: key}
}

// NewCoinGeckoPro is the paid client on pro-api.coingecko.com, sending
// x-cg-pro-api-key. Calls share the process-wide pro-api.coingecko.com
// limiter (sharedRates).
func NewCoinGeckoPro(c *Client, key string) *CoinGecko {
	return &CoinGecko{c: c, key: key, base: CoinGeckoProRoot, pro: true}
}

// NewCoinGeckoProReplay is NewCoinGeckoPro, except that when key is "" and
// fixturesDir is not, every call is answered from fixturesDir by a
// ReplayTransport (see ReplayName for the file names) and Replaying reports
// true. Replayed calls skip the rate limiter and the snapshot store and keep
// c's User-Agent override. With a key, fixturesDir is ignored and the
// client calls the network.
func NewCoinGeckoProReplay(c *Client, key, fixturesDir string) *CoinGecko {
	if key != "" || fixturesDir == "" {
		return NewCoinGeckoPro(c, key)
	}
	g := NewCoinGeckoPro(c, "")
	g.replay = NewReplayClient(c, fixturesDir)
	g.replayDir = fixturesDir
	return g
}

// NewCoinGeckoProFrom is the Pro client with its key read from key() on
// every call (for example SecretFunc("COINGECKO_API_KEY"), which reads
// COINGECKO_API_KEY_FILE, then COINGECKO_API_KEY). While the key is empty
// and fixturesDir is set, calls are answered from fixturesDir and Replaying
// reports true; once the key appears, calls go live without a restart.
func NewCoinGeckoProFrom(c *Client, key func() string, fixturesDir string) *CoinGecko {
	g := NewCoinGeckoPro(c, "")
	g.keyFn = key
	if fixturesDir != "" {
		g.replay = NewReplayClient(c, fixturesDir)
		g.replayDir = fixturesDir
	}
	return g
}

func (g *CoinGecko) currentKey() string {
	if g.keyFn != nil {
		return strings.TrimSpace(g.keyFn())
	}
	return g.key
}

// route picks the client and headers for one call from one read of the key.
func (g *CoinGecko) route() (*Client, map[string]string) {
	k := g.currentKey()
	if k == "" && g.replay != nil {
		return g.replay, nil
	}
	return g.c, g.headersFor(k)
}

// Replaying reports whether calls are answered from fixtures, not the network,
// right now (the key is read again on each call).
func (g *CoinGecko) Replaying() bool { return g.replay != nil && g.currentKey() == "" }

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

// Get fetches any CoinGecko endpoint on this client's host and decodes the
// body into out (out may be nil), with the same auth header, limiter, memo,
// snapshot store and replay transport as the built-in methods.
//
// pathAndQuery is relative to the host and starts with /api/v3/...
// ("/api/v3/onchain/networks/solana/dexes?page=2"); a path without the
// /api/v3 prefix ("/onchain/categories", "simple/price?ids=bitcoin") gets it
// added. Absolute URLs are refused, and so is a credential in the query
// (x_cg_pro_api_key and the names IsCredentialParam reports): the key only
// ever travels in the header, never in a URL that could be stored.
func (g *CoinGecko) Get(ctx context.Context, pathAndQuery string, out any) (*Resp, error) {
	u, err := g.apiURL(pathAndQuery)
	if err != nil {
		return nil, err
	}
	return g.getJSON(ctx, u, out)
}

// apiURL is the full URL for a path relative to the host, with /api/v3
// added when missing.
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

// get is Get for the built-in methods: path below /api/v3 plus a query,
// encoded sorted by name (url.Values.Encode).
func (g *CoinGecko) get(ctx context.Context, path string, q url.Values, out any) (*Resp, error) {
	u := g.root() + "/api/v3" + path
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	return g.getJSON(ctx, u, out)
}

// KeyUsage is the Pro key's plan and monthly credit use (GET /api/v3/key).
type KeyUsage struct {
	Plan                         string `json:"plan"`
	RateLimitRequestPerMinute    int64  `json:"rate_limit_request_per_minute"`
	MonthlyCallCredit            int64  `json:"monthly_call_credit"`
	CurrentTotalMonthlyCalls     int64  `json:"current_total_monthly_calls"`
	CurrentRemainingMonthlyCalls int64  `json:"current_remaining_monthly_calls"`
}

// KeyFixture is the fixture file Key reads first when replaying, before the
// ReplayName of the /api/v3/key request.
const KeyFixture = "key.json"

// Key reads the key's plan, rate limit and monthly credit use. It is a Pro
// endpoint; it is never memoised. When replaying it answers from KeyFixture
// in the fixtures directory if present, else from the request's ReplayName
// file, else an error wrapping ErrNoFixture.
func (g *CoinGecko) Key(ctx context.Context) (KeyUsage, error) {
	var out KeyUsage
	if g.Replaying() {
		b, err := os.ReadFile(filepath.Join(g.replayDir, KeyFixture))
		if err == nil {
			if err := json.Unmarshal(b, &out); err != nil {
				return KeyUsage{}, fmt.Errorf("decode replay %s: %w", KeyFixture, err)
			}
			return out, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return KeyUsage{}, fmt.Errorf("replay %s: %w", KeyFixture, err)
		}
	}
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
	r, err := g.getJSON(ctx, g.root()+"/api/v3/coins/list", &out)
	return out, r, err
}

// Categories is every category with its market cap and 24 hour change.
func (g *CoinGecko) Categories(ctx context.Context) ([]CGCategory, *Resp, error) {
	var out []CGCategory
	r, err := g.getJSON(ctx, g.root()+"/api/v3/coins/categories", &out)
	return out, r, err
}

// MarketsByCategory is the largest coins of one category by market cap.
func (g *CoinGecko) MarketsByCategory(ctx context.Context, category string, perPage int) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=" + strconv.Itoa(perPage) + "&category=" + url.QueryEscape(category)
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsBySymbol is every coin trading under one symbol, largest first,
// to tell apart coins that share a ticker.
func (g *CoinGecko) MarketsBySymbol(ctx context.Context, symbol string) ([]CGMarket, *Resp, error) {
	var out []CGMarket
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=50&include_tokens=all&symbols=" + url.QueryEscape(strings.ToLower(symbol))
	r, err := g.getJSON(ctx, u, &out)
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
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsInCategory is a category's members by market cap with their 7 and
// 30 day changes.
func (g *CoinGecko) MarketsInCategory(ctx context.Context, category string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=100&price_change_percentage=7d,30d&category=" + url.QueryEscape(category)
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// MarketsChange is the given coins with their 7 and 30 day changes.
func (g *CoinGecko) MarketsChange(ctx context.Context, ids []string) ([]CGMarketChange, *Resp, error) {
	var out []CGMarketChange
	u := g.root() + "/api/v3/coins/markets?vs_currency=usd&per_page=250&price_change_percentage=7d,30d&ids=" + url.QueryEscape(strings.Join(ids, ","))
	r, err := g.getJSON(ctx, u, &out)
	return out, r, err
}

// CGGlobal is the whole market's figures.
type CGGlobal struct {
	Data struct {
		TotalMarketCap      map[string]float64 `json:"total_market_cap"`
		MarketCapPercentage map[string]float64 `json:"market_cap_percentage"`
		// FearAndGreedIndex is today's index (all plans; nil when absent).
		FearAndGreedIndex *CGFearGreedNow `json:"fear_and_greed_index"`
	} `json:"data"`
}

// CGFearGreedNow is the current Fear and Greed index: 0-100 and its word
// (extreme_fear 0-30, fear 31-45, neutral 46-55, greed 56-70,
// extreme_greed 71-100).
type CGFearGreedNow struct {
	Value     int    `json:"value"`
	Sentiment string `json:"sentiment"`
}

// Global is the total market cap and dominance (one call).
func (g *CoinGecko) Global(ctx context.Context) (*CGGlobal, *Resp, error) {
	var out CGGlobal
	r, err := g.getJSON(ctx, g.root()+"/api/v3/global", &out)
	return &out, r, err
}

// CGChart is a coin's daily price, market cap and volume, [ms, value] pairs.
type CGChart struct {
	Prices       [][2]float64 `json:"prices"`
	MarketCaps   [][2]float64 `json:"market_caps"`
	TotalVolumes [][2]float64 `json:"total_volumes"`
}

// MarketChart is a coin's last days of daily USD data (the Demo key allows
// 365). MarketChartWith takes the other currencies, intervals and "max".
func (g *CoinGecko) MarketChart(ctx context.Context, id string, days int) (*CGChart, *Resp, error) {
	return g.MarketChartWith(ctx, id, CGMarketChartOpts{Days: strconv.Itoa(days), Interval: "daily"})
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
	r, err := g.getJSON(ctx, u, &out)
	return &out, r, err
}

// getJSON routes one GET through the live or replay client by the key now.
func (g *CoinGecko) getJSON(ctx context.Context, u string, out any) (*Resp, error) {
	c, h := g.route()
	return c.GetJSON(ctx, u, h, out)
}

// headers are the auth headers for a live call with the key as it is now.
func (g *CoinGecko) headers() map[string]string { return g.headersFor(g.currentKey()) }
