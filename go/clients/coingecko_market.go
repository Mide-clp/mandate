package clients

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CoinGecko market endpoints.
// Paths, parameters and shapes follow docs.coingecko.com/reference: simple-price, simple-token-price,
// coins-id-market-chart, coins-top-gainers-losers and insights.

// CGSimplePrices is /simple/price and /simple/token_price: coin id (or contract address) to fields.
// The field names are the currency ("usd").
// On request, they also include "usd_market_cap", "usd_24h_vol", "usd_24h_change" and "last_updated_at" (UNIX seconds).
// A null value from CoinGecko is nil. An example is an old 24h change.
type CGSimplePrices map[string]map[string]*float64

// Price returns the value of field for key, and reports if the value is present and not null.
func (p CGSimplePrices) Price(key, field string) (float64, bool) {
	v := p[key][field]
	if v == nil {
		return 0, false
	}
	return *v, true
}

// CGSimpleMax is the maximum number of ids or contract addresses in one simple price call.
// The docs give 515.
const CGSimpleMax = 515

// SimplePrice is GET /simple/price for coin ids in vsCurrencies. nil vsCurrencies means usd.
// q adds the optional parameters with the names from the docs:
// include_market_cap, include_24hr_vol, include_24hr_change, include_last_updated_at and precision.
// q can be nil.
func (g *CoinGecko) SimplePrice(ctx context.Context, ids, vsCurrencies []string, q url.Values) (CGSimplePrices, *Resp, error) {
	v := cloneValues(q)
	v.Set("ids", strings.Join(ids, ","))
	v.Set("vs_currencies", joinOr(vsCurrencies, "usd"))
	var out CGSimplePrices
	r, err := g.get(ctx, "/simple/price", v, &out)
	return out, r, err
}

// SimpleTokenPrice is GET /simple/token_price/{platform} for contract addresses on one asset platform.
// Examples of platforms are "solana" and "ethereum". The reply key is the address.
// nil vsCurrencies means usd. q is as for SimplePrice.
func (g *CoinGecko) SimpleTokenPrice(ctx context.Context, platform string, addresses, vsCurrencies []string, q url.Values) (CGSimplePrices, *Resp, error) {
	v := cloneValues(q)
	v.Set("contract_addresses", strings.Join(addresses, ","))
	v.Set("vs_currencies", joinOr(vsCurrencies, "usd"))
	var out CGSimplePrices
	r, err := g.get(ctx, "/simple/token_price/"+url.PathEscape(platform), v, &out)
	return out, r, err
}

// CGMarketChartOpts are the /coins/{id}/market_chart parameters.
type CGMarketChartOpts struct {
	VsCurrency string // default usd
	Days       string // a number of days or "max"; default 1
	Interval   string // "", 5m, hourly or daily ("" lets CoinGecko select)
	Precision  string // decimal places, or "full"
}

// MarketChartWith is GET /coins/{id}/market_chart: [ms, value] pairs of price, market cap and volume.
func (g *CoinGecko) MarketChartWith(ctx context.Context, id string, o CGMarketChartOpts) (*CGChart, *Resp, error) {
	v := url.Values{}
	v.Set("vs_currency", orDefault(o.VsCurrency, "usd"))
	v.Set("days", orDefault(o.Days, "1"))
	setIf(v, "interval", o.Interval)
	setIf(v, "precision", o.Precision)
	var out CGChart
	r, err := g.get(ctx, "/coins/"+url.PathEscape(id)+"/market_chart", v, &out)
	return &out, r, err
}

// CGMover is one top gainer or loser.
// Figures holds all numeric fields, with names from the vs_currency and window.
// Examples are "usd", "usd_24h_vol", "usd_24h_change" and "usd_7d_change".
// A value is nil when CoinGecko sends null.
type CGMover struct {
	ID            string
	Symbol        string
	Name          string
	Image         string
	MarketCapRank *int
	Figures       map[string]*float64
}

// UnmarshalJSON reads the named fields and keeps all other fields in Figures.
func (m *CGMover) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*m = CGMover{Figures: map[string]*float64{}}
	for k, v := range raw {
		var err error
		switch k {
		case "id":
			err = json.Unmarshal(v, &m.ID)
		case "symbol":
			err = json.Unmarshal(v, &m.Symbol)
		case "name":
			err = json.Unmarshal(v, &m.Name)
		case "image":
			err = json.Unmarshal(v, &m.Image)
		case "market_cap_rank":
			err = json.Unmarshal(v, &m.MarketCapRank)
		default:
			var f *float64
			if json.Unmarshal(v, &f) == nil {
				m.Figures[k] = f
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CGTopMovers is /coins/top_gainers_losers.
type CGTopMovers struct {
	TopGainers []CGMover `json:"top_gainers"`
	TopLosers  []CGMover `json:"top_losers"`
}

// TopGainersLosers is GET /coins/top_gainers_losers. It needs the Analyst plan or higher.
// The default vsCurrency is usd.
// The default duration is 24h. Other values are 1h, 7d, 14d, 30d, 60d and 1y.
// q adds top_coins and price_change_percentage. q can be nil.
func (g *CoinGecko) TopGainersLosers(ctx context.Context, vsCurrency, duration string, q url.Values) (*CGTopMovers, *Resp, error) {
	v := cloneValues(q)
	v.Set("vs_currency", orDefault(vsCurrency, "usd"))
	setIf(v, "duration", duration)
	var out CGTopMovers
	r, err := g.get(ctx, "/coins/top_gainers_losers", v, &out)
	return &out, r, err
}

// CGInsight is one coin insight.
type CGInsight struct {
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	RelatedCoinIDs []string `json:"related_coin_ids"`
	PostedAt       string   `json:"posted_at"` // RFC 3339
}

// CGInsightsOpts are the /insights parameters. The request leaves out zero values.
type CGInsightsOpts struct {
	Page    int    // 1 to 20
	PerPage int    // 1 to 20
	CoinID  string // only this coin
	From    string // YYYY-MM-DD
	To      string // YYYY-MM-DD
}

// Insights is GET /insights: the latest coin insights. It needs the Analyst plan or higher.
func (g *CoinGecko) Insights(ctx context.Context, o CGInsightsOpts) ([]CGInsight, *Resp, error) {
	v := url.Values{}
	setInt(v, "page", o.Page)
	setInt(v, "per_page", o.PerPage)
	setIf(v, "coin_id", o.CoinID)
	setIf(v, "from", o.From)
	setIf(v, "to", o.To)
	var out []CGInsight
	r, err := g.get(ctx, "/insights", v, &out)
	return out, r, err
}

func cloneValues(q url.Values) url.Values {
	v := url.Values{}
	for k, vs := range q {
		v[k] = append([]string(nil), vs...)
	}
	return v
}

func joinOr(s []string, def string) string {
	if len(s) == 0 {
		return def
	}
	return strings.Join(s, ",")
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func setIf(v url.Values, k, s string) {
	if s != "" {
		v.Set(k, s)
	}
}

func setInt(v url.Values, k string, n int) {
	if n != 0 {
		v.Set(k, strconv.Itoa(n))
	}
}

func setBool(v url.Values, k string, b bool) {
	if b {
		v.Set(k, "true")
	}
}

func setFloat(v url.Values, k string, f float64) {
	if f != 0 {
		v.Set(k, strconv.FormatFloat(f, 'f', -1, 64))
	}
}

// CGFearGreedDay is one day of the Fear and Greed index.
type CGFearGreedDay struct {
	At        time.Time
	Value     int
	Sentiment string
}

// FearGreed returns the daily history of the Fear and Greed index (/global/fear_and_greed_chart).
// It needs the Analyst plan or higher.
// The history starts on 14 Aug 2024. The last UTC day is usually present by 03:00 UTC.
// days is 1, 7, 14, 30, 90, 180, 365 or max. "" means 1.
// For the value of today on all plans, read FearAndGreedIndex of Global.
func (g *CoinGecko) FearGreed(ctx context.Context, days string) ([]CGFearGreedDay, *Resp, error) {
	if days == "" {
		days = "1"
	}
	var raw struct {
		FearAndGreed [][]json.RawMessage `json:"fear_and_greed"`
	}
	r, err := g.get(ctx, "/global/fear_and_greed_chart", url.Values{"days": {days}}, &raw)
	if err != nil {
		return nil, r, err
	}
	out := make([]CGFearGreedDay, 0, len(raw.FearAndGreed))
	for _, row := range raw.FearAndGreed {
		if len(row) < 3 {
			continue
		}
		var ms float64
		var v float64
		var word string
		if json.Unmarshal(row[0], &ms) != nil || json.Unmarshal(row[1], &v) != nil || json.Unmarshal(row[2], &word) != nil {
			continue
		}
		out = append(out, CGFearGreedDay{At: time.UnixMilli(int64(ms)).UTC(), Value: int(v), Sentiment: word})
	}
	return out, r, nil
}
