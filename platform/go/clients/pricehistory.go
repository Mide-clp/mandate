package clients

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DailyBar is one UTC day of price history, in a shape that all sources use.
// LiquidityUSD is nil when the source has no liquidity series (CoinGecko).
type DailyBar struct {
	Day          time.Time
	Open         float64
	Close        float64
	High         float64
	Low          float64
	VolumeUSD    float64
	LiquidityUSD *float64
}

// Benchmark is the asset that the tokens of a chain are compared with.
type Benchmark struct {
	Symbol      string
	CoinGeckoID string
}

// ChainBenchmark gives the benchmark asset of a chain.
// ethereum, base, arbitrum and robinhood use ETH. Robinhood Chain pays gas in ETH.
// solana uses SOL, and bnb uses BNB. All other chains use BTC.
func ChainBenchmark(chain string) Benchmark {
	switch normaliseChain(chain) {
	case "ethereum", "base", "arbitrum", "robinhood":
		return Benchmark{"ETH", "ethereum"}
	case "solana":
		return Benchmark{"SOL", "solana"}
	case "bnb":
		return Benchmark{"BNB", "binancecoin"}
	}
	return Benchmark{"BTC", "bitcoin"}
}

// BenchmarkBySymbol gives the CoinGecko id for the benchmark field of a report (BTC, ETH, SOL, BNB).
// If the field is not known, it uses the chain benchmark.
func BenchmarkBySymbol(symbol, chain string) Benchmark {
	switch strings.ToUpper(strings.TrimSpace(symbol)) {
	case "BTC":
		return Benchmark{"BTC", "bitcoin"}
	case "ETH":
		return Benchmark{"ETH", "ethereum"}
	case "SOL":
		return Benchmark{"SOL", "solana"}
	case "BNB":
		return Benchmark{"BNB", "binancecoin"}
	}
	return ChainBenchmark(chain)
}

func normaliseChain(chain string) string {
	switch strings.ToLower(strings.TrimSpace(chain)) {
	case "ethereum", "eth", "mainnet":
		return "ethereum"
	case "solana", "sol":
		return "solana"
	case "base":
		return "base"
	case "bnb", "bsc", "binance-smart-chain", "binance":
		return "bnb"
	case "arbitrum", "arbitrum-one", "arb":
		return "arbitrum"
	case "robinhood", "robinhood-chain", "robinhood chain":
		return "robinhood"
	}
	return strings.ToLower(strings.TrimSpace(chain))
}

// CoinGeckoPlatform returns the CoinGecko asset platform id of a chain.
// It returns "" for a chain that is not in the map.
func CoinGeckoPlatform(chain string) string {
	switch normaliseChain(chain) {
	case "ethereum":
		return "ethereum"
	case "solana":
		return "solana"
	case "base":
		return "base"
	case "bnb":
		return "binance-smart-chain"
	case "arbitrum":
		return "arbitrum-one"
	case "robinhood":
		return "robinhood"
	}
	return ""
}

// GeckoTerminalNetwork returns the GeckoTerminal network id of a chain.
// It returns "" for a chain that is not in the map.
func GeckoTerminalNetwork(chain string) string {
	switch normaliseChain(chain) {
	case "ethereum":
		return "eth"
	case "solana":
		return "solana"
	case "base":
		return "base"
	case "bnb":
		return "bsc"
	case "arbitrum":
		return "arbitrum"
	case "robinhood":
		return "robinhood"
	}
	return ""
}

// SetRate changes the interval between calls for a host.
// If the host already has a limiter, the client builds it again at the next use.
func (c *Client) SetRate(host string, every time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rates[host] = every
	delete(c.limiters, host)
}

// PriceHistory reads daily price history from the CoinGecko market chart range endpoints.
// These have a coin id form and a contract address form.
// For tokens without a CoinGecko id, it reads the GeckoTerminal pool OHLCV.
type PriceHistory struct {
	c      *Client
	key    string
	cgBase string
	gtBase string
}

// NewPriceHistory wraps the shared client. coingeckoKey can be "".
func NewPriceHistory(c *Client, coingeckoKey string) *PriceHistory {
	if !c.noLimit {
		c.SetRate("api.geckoterminal.com", 2*time.Second) // the docs give 30 a minute
	}
	return &PriceHistory{c: c, key: coingeckoKey}
}

// NewTestPriceHistory connects the two services to one base URL, for tests.
func NewTestPriceHistory(c *Client, base string) *PriceHistory {
	return &PriceHistory{c: c, cgBase: base, gtBase: base}
}

func (p *PriceHistory) cgRoot() string {
	if p.cgBase != "" {
		return p.cgBase
	}
	return "https://api.coingecko.com"
}

func (p *PriceHistory) gtRoot() string {
	if p.gtBase != "" {
		return p.gtBase
	}
	return "https://api.geckoterminal.com"
}

func (p *PriceHistory) cgHeaders() map[string]string {
	if p.key == "" {
		return nil
	}
	return map[string]string{"x-cg-demo-api-key": p.key}
}

type cgMarketChart struct {
	Prices       [][2]float64 `json:"prices"`
	MarketCaps   [][2]float64 `json:"market_caps"`
	TotalVolumes [][2]float64 `json:"total_volumes"`
}

// CoinRange returns daily bars for a CoinGecko coin id between from and to.
func (p *PriceHistory) CoinRange(ctx context.Context, coinID string, from, to time.Time) ([]DailyBar, *Resp, error) {
	u := fmt.Sprintf("%s/api/v3/coins/%s/market_chart/range?vs_currency=usd&from=%d&to=%d",
		p.cgRoot(), url.PathEscape(coinID), from.Unix(), to.Unix())
	var out cgMarketChart
	r, err := p.c.GetJSON(ctx, u, p.cgHeaders(), &out)
	if err != nil {
		return nil, r, err
	}
	return bucketChart(out), r, nil
}

// ContractRange returns daily bars for a token by contract address on a CoinGecko asset platform.
// See CoinGeckoPlatform.
func (p *PriceHistory) ContractRange(ctx context.Context, platform, address string, from, to time.Time) ([]DailyBar, *Resp, error) {
	if platform == "" {
		return nil, nil, fmt.Errorf("coingecko: no platform for contract %s", address)
	}
	u := fmt.Sprintf("%s/api/v3/coins/%s/contract/%s/market_chart/range?vs_currency=usd&from=%d&to=%d",
		p.cgRoot(), url.PathEscape(platform), url.PathEscape(address), from.Unix(), to.Unix())
	var out cgMarketChart
	r, err := p.c.GetJSON(ctx, u, p.cgHeaders(), &out)
	if err != nil {
		return nil, r, err
	}
	return bucketChart(out), r, nil
}

// CoinMarket is the current market row for one coin. Daily snapshots use it.
type CoinMarket struct {
	ID          string  `json:"id"`
	Price       float64 `json:"current_price"`
	MarketCap   float64 `json:"market_cap"`
	FDV         float64 `json:"fully_diluted_valuation"`
	TotalVolume float64 `json:"total_volume"`
}

// CoinMarketNow returns the current price, market cap, FDV and 24h volume for one coin id.
func (p *PriceHistory) CoinMarketNow(ctx context.Context, coinID string) (*CoinMarket, *Resp, error) {
	var out []CoinMarket
	u := p.cgRoot() + "/api/v3/coins/markets?vs_currency=usd&per_page=1&ids=" + url.QueryEscape(coinID)
	r, err := p.c.GetJSON(ctx, u, p.cgHeaders(), &out)
	if err != nil {
		return nil, r, err
	}
	if len(out) == 0 {
		return nil, r, fmt.Errorf("coingecko: no market row for %s", coinID)
	}
	return &out[0], r, nil
}

// bucketChart puts the CoinGecko point series into UTC day bars.
// The series is hourly for ranges under 90 days, and daily for longer ranges.
// open is the first point of the day, and close is the last point.
// volume is the last value of the rolling 24h volume in the day.
func bucketChart(in cgMarketChart) []DailyBar {
	type acc struct {
		bar   DailyBar
		first int64
		last  int64
	}
	days := map[int64]*acc{}
	for _, pt := range in.Prices {
		ms := int64(pt[0])
		price := pt[1]
		if price <= 0 {
			continue
		}
		day := dayOf(time.UnixMilli(ms).UTC())
		k := day.Unix()
		a, ok := days[k]
		if !ok {
			a = &acc{bar: DailyBar{Day: day, Open: price, Close: price, High: price, Low: price}, first: ms, last: ms}
			days[k] = a
			continue
		}
		if ms < a.first {
			a.first, a.bar.Open = ms, price
		}
		if ms >= a.last {
			a.last, a.bar.Close = ms, price
		}
		if price > a.bar.High {
			a.bar.High = price
		}
		if price < a.bar.Low {
			a.bar.Low = price
		}
	}
	lastVol := map[int64]int64{}
	for _, pt := range in.TotalVolumes {
		ms := int64(pt[0])
		k := dayOf(time.UnixMilli(ms).UTC()).Unix()
		a, ok := days[k]
		if !ok {
			continue
		}
		if prev, seen := lastVol[k]; !seen || ms >= prev {
			lastVol[k] = ms
			a.bar.VolumeUSD = pt[1]
		}
	}
	out := make([]DailyBar, 0, len(days))
	for _, a := range days {
		out = append(out, a.bar)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day.Before(out[j].Day) })
	return out
}

func dayOf(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

type gtOHLCV struct {
	Data struct {
		Attributes struct {
			OHLCVList [][]float64 `json:"ohlcv_list"`
		} `json:"attributes"`
	} `json:"data"`
}

// PoolOHLCV returns daily candles for a pool on a GeckoTerminal network (see GeckoTerminalNetwork).
// The candles end at or before `before`. There are limit rows or fewer.
// GeckoTerminal allows up to 1000 rows on a page. The oldest candle is first.
func (p *PriceHistory) PoolOHLCV(ctx context.Context, network, pool string, before time.Time, limit int) ([]DailyBar, *Resp, error) {
	if network == "" {
		return nil, nil, fmt.Errorf("geckoterminal: no network for pool %s", pool)
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	u := fmt.Sprintf("%s/api/v2/networks/%s/pools/%s/ohlcv/day?aggregate=1&limit=%d&currency=usd&before_timestamp=%d",
		p.gtRoot(), url.PathEscape(network), url.PathEscape(pool), limit, before.Unix())
	var out gtOHLCV
	r, err := p.c.GetJSON(ctx, u, nil, &out)
	if err != nil {
		return nil, r, err
	}
	bars := make([]DailyBar, 0, len(out.Data.Attributes.OHLCVList))
	for _, row := range out.Data.Attributes.OHLCVList {
		if len(row) < 6 {
			continue
		}
		bars = append(bars, DailyBar{
			Day: dayOf(time.Unix(int64(row[0]), 0)), Open: row[1], High: row[2], Low: row[3], Close: row[4], VolumeUSD: row[5],
		})
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].Day.Before(bars[j].Day) })
	return bars, r, nil
}

// ParsePrice reads the DexScreener string price into a float. It returns 0 on failure.
func ParsePrice(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return f
}
