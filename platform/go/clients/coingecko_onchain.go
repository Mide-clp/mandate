package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CoinGecko onchain endpoints (C3), the GeckoTerminal data on the CoinGecko
// host under /api/v3/onchain with the client's key. Paths, parameters and
// shapes follow docs.coingecko.com/reference (pool-address,
// pools-addresses, pool-trades-contract-address and its -range,
// pool-ohlcv-contract-address, pool-liquidity-events-contract-address,
// token-info-contract-address, top-pools-contract-address,
// top-token-holders-token-address, pools-megafilter, latest-pools-network,
// onchain-simple-price, tokens-data-contract-addresses, dexes-list,
// categories-list, wallet-token-balances, wallet-trades). Replies are
// JSON:API documents (data, attributes, relationships, included), kept in
// that shape: CGOne and CGList with typed attributes.
//
// Every method takes the network id ("solana", "eth", "base"); "" means
// CGNetworkSolana.

// CGNetworkSolana is the default network.
const CGNetworkSolana = "solana"

func cgNetwork(n string) string {
	if n == "" {
		return CGNetworkSolana
	}
	return n
}

// CGDec is a decimal CoinGecko sends as a JSON string (sometimes a number),
// kept exactly as sent; "" for null. Float parses it.
type CGDec string

// UnmarshalJSON accepts a string, a number or null.
func (d *CGDec) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case string(b) == "null":
		*d = ""
	case len(b) > 0 && b[0] == '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*d = CGDec(s)
	default:
		var n json.Number
		if err := json.Unmarshal(b, &n); err != nil {
			return fmt.Errorf("coingecko: decimal %s: %w", b, err)
		}
		*d = CGDec(n.String())
	}
	return nil
}

// Float is d as a float64; false for null or text that is not a number.
func (d CGDec) Float() (float64, bool) {
	if d == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(d), 64)
	return f, err == nil
}

// CGRef is a JSON:API resource identifier ("solana_<mint>", "token").
type CGRef struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// CGRelationship is one relationship; its data is one CGRef or a list.
type CGRelationship struct {
	Data json.RawMessage `json:"data"`
}

// Refs is every identifier in the relationship.
func (r CGRelationship) Refs() []CGRef {
	b := bytes.TrimSpace(r.Data)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '[' {
		var out []CGRef
		_ = json.Unmarshal(b, &out)
		return out
	}
	var one CGRef
	if json.Unmarshal(b, &one) != nil {
		return nil
	}
	return []CGRef{one}
}

// Ref is the first identifier, or the zero CGRef.
func (r CGRelationship) Ref() CGRef {
	if refs := r.Refs(); len(refs) > 0 {
		return refs[0]
	}
	return CGRef{}
}

// CGResource is one JSON:API resource with attributes of type A.
type CGResource[A any] struct {
	ID            string                    `json:"id"`
	Type          string                    `json:"type"`
	Attributes    A                         `json:"attributes"`
	Relationships map[string]CGRelationship `json:"relationships,omitempty"`
}

// Rel is the first identifier of the named relationship ("base_token",
// "quote_token", "dex").
func (r CGResource[A]) Rel(name string) CGRef { return r.Relationships[name].Ref() }

// CGIncluded is a resource from the top-level included list, attributes
// left raw; DecodeIncluded reads them.
type CGIncluded = CGResource[json.RawMessage]

// DecodeIncluded unmarshals an included resource's attributes into v
// (CGIncludedToken for a token).
func DecodeIncluded(in CGIncluded, v any) error { return json.Unmarshal(in.Attributes, v) }

// CGIncludedToken is the attributes of an included token.
type CGIncludedToken struct {
	Address         string  `json:"address"`
	Name            string  `json:"name"`
	Symbol          string  `json:"symbol"`
	Decimals        int     `json:"decimals"`
	ImageURL        string  `json:"image_url"`
	CoinGeckoCoinID *string `json:"coingecko_coin_id"`
}

// CGMeta is the cursor the paginated onchain endpoints return; NextCursor
// is nil on the last page.
type CGMeta struct {
	NextCursor *string `json:"next_cursor"`
}

// CGOne is a JSON:API document with one resource.
type CGOne[A any] struct {
	Data     CGResource[A] `json:"data"`
	Included []CGIncluded  `json:"included,omitempty"`
}

// CGList is a JSON:API document with a list of resources.
type CGList[A any] struct {
	Data     []CGResource[A] `json:"data"`
	Included []CGIncluded    `json:"included,omitempty"`
	Meta     CGMeta          `json:"meta"`
}

// Find is the included resource with this type and id.
func (l *CGList[A]) Find(typ, id string) (CGIncluded, bool) {
	for _, in := range l.Included {
		if in.Type == typ && in.ID == id {
			return in, true
		}
	}
	return CGIncluded{}, false
}

// merge appends o's resources and o's included resources not yet present.
func (l *CGList[A]) merge(o *CGList[A]) {
	l.Data = append(l.Data, o.Data...)
	seen := make(map[string]bool, len(l.Included))
	for _, in := range l.Included {
		seen[in.Type+"\x00"+in.ID] = true
	}
	for _, in := range o.Included {
		if k := in.Type + "\x00" + in.ID; !seen[k] {
			seen[k] = true
			l.Included = append(l.Included, in)
		}
	}
	l.Meta = o.Meta
}

// CGTxCounts is one window's transaction counts.
type CGTxCounts struct {
	Buys    int `json:"buys"`
	Sells   int `json:"sells"`
	Buyers  int `json:"buyers"`
	Sellers int `json:"sellers"`
}

// CGPoolAttrs is a pool's attributes. The maps are keyed by window (m5,
// m15, m30, h1, h6, h24).
type CGPoolAttrs struct {
	Address                  string                `json:"address"`
	Name                     string                `json:"name"`
	PoolName                 string                `json:"pool_name"`
	PoolFeePct               CGDec                 `json:"pool_fee_percentage"`
	PoolCreatedAt            string                `json:"pool_created_at"`
	BaseTokenPriceUSD        CGDec                 `json:"base_token_price_usd"`
	BaseTokenPriceNative     CGDec                 `json:"base_token_price_native_currency"`
	BaseTokenPriceQuoteToken CGDec                 `json:"base_token_price_quote_token"`
	QuoteTokenPriceUSD       CGDec                 `json:"quote_token_price_usd"`
	QuoteTokenPriceNative    CGDec                 `json:"quote_token_price_native_currency"`
	QuoteTokenPriceBaseToken CGDec                 `json:"quote_token_price_base_token"`
	BaseTokenBalance         CGDec                 `json:"base_token_balance"`
	BaseTokenLiquidityUSD    CGDec                 `json:"base_token_liquidity_usd"`
	QuoteTokenBalance        CGDec                 `json:"quote_token_balance"`
	QuoteTokenLiquidityUSD   CGDec                 `json:"quote_token_liquidity_usd"`
	FDVUSD                   CGDec                 `json:"fdv_usd"`
	MarketCapUSD             CGDec                 `json:"market_cap_usd"`
	ReserveUSD               CGDec                 `json:"reserve_in_usd"`
	LockedLiquidityPct       CGDec                 `json:"locked_liquidity_percentage"`
	PriceChangePct           map[string]CGDec      `json:"price_change_percentage"`
	VolumeUSD                map[string]CGDec      `json:"volume_usd"`
	Transactions             map[string]CGTxCounts `json:"transactions"`
	// LaunchpadDetails is set for bonding curve (not yet graduated) pools.
	LaunchpadDetails json.RawMessage `json:"launchpad_details,omitempty"`
}

// CGPools is a list of pools (pools multi, token pools, megafilter, new pools).
type CGPools = CGList[CGPoolAttrs]

// CGPool is one pool.
type CGPool = CGOne[CGPoolAttrs]

// CGOnchainMultiMax is the most addresses one pools multi or tokens multi
// call takes; the methods split longer lists into calls of this size.
const CGOnchainMultiMax = 50

// CGOnchainPriceMax is the most addresses one onchain token price call takes.
const CGOnchainPriceMax = 100

func (g *CoinGecko) onchain(ctx context.Context, path string, q url.Values, out any) (*Resp, error) {
	return g.get(ctx, "/onchain"+path, q, out)
}

func netPath(network string) string { return "/networks/" + url.PathEscape(cgNetwork(network)) }

func escJoin(addrs []string) string {
	esc := make([]string, len(addrs))
	for i, a := range addrs {
		esc[i] = url.PathEscape(a)
	}
	return strings.Join(esc, ",")
}

// batches splits s into runs of at most n.
func batches(s []string, n int) [][]string {
	var out [][]string
	for len(s) > n {
		out = append(out, s[:n])
		s = s[n:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return out
}

// OnchainPool is GET /onchain/networks/{network}/pools/{address}. q adds
// include (base_token,quote_token,dex), include_volume_breakdown and
// include_composition; it may be nil.
func (g *CoinGecko) OnchainPool(ctx context.Context, network, address string, q url.Values) (*CGPool, *Resp, error) {
	var out CGPool
	r, err := g.onchain(ctx, netPath(network)+"/pools/"+url.PathEscape(address), q, &out)
	return &out, r, err
}

// OnchainPoolsMulti is GET /onchain/networks/{network}/pools/multi/{addresses},
// one call per 50 addresses, merged in order (included resources once
// each). Addresses CoinGecko does not know are absent from the reply. It
// stops at the first failed call and returns what it has with the error.
func (g *CoinGecko) OnchainPoolsMulti(ctx context.Context, network string, addresses []string, q url.Values) (*CGPools, []*Resp, error) {
	out := &CGPools{}
	var resps []*Resp
	for _, b := range batches(addresses, CGOnchainMultiMax) {
		var page CGPools
		r, err := g.onchain(ctx, netPath(network)+"/pools/multi/"+escJoin(b), q, &page)
		resps = append(resps, r)
		if err != nil {
			return out, resps, err
		}
		out.merge(&page)
	}
	return out, resps, nil
}

// CGTradeAttrs is one trade. Amounts and prices are decimal strings.
type CGTradeAttrs struct {
	BlockNumber              int64  `json:"block_number"`
	BlockTimestamp           string `json:"block_timestamp"`
	TxHash                   string `json:"tx_hash"`
	TxFromAddress            string `json:"tx_from_address"`
	Kind                     string `json:"kind"` // buy or sell
	FromTokenAddress         string `json:"from_token_address"`
	FromTokenAmount          CGDec  `json:"from_token_amount"`
	ToTokenAddress           string `json:"to_token_address"`
	ToTokenAmount            CGDec  `json:"to_token_amount"`
	PriceFromInCurrencyToken CGDec  `json:"price_from_in_currency_token"`
	PriceToInCurrencyToken   CGDec  `json:"price_to_in_currency_token"`
	PriceFromInUSD           CGDec  `json:"price_from_in_usd"`
	PriceToInUSD             CGDec  `json:"price_to_in_usd"`
	VolumeInUSD              CGDec  `json:"volume_in_usd"`
	IsAnomalous              bool   `json:"is_anomalous"`
}

// CGTrades is a page of trades; Meta.NextCursor is the next page's cursor.
type CGTrades = CGList[CGTradeAttrs]

// CGTradesOpts are the optional pool trades parameters; zero values are
// left out.
type CGTradesOpts struct {
	TradeVolumeUSDGreaterThan float64
	// Token is base, quote or a token address (inverts the view).
	Token string
	// TradingPeriod is 1d, 7d or 30d (OnchainPoolTrades only).
	TradingPeriod    string
	IncludeAnomalous bool
	Cursor           string
	PerPage          int // 1 to 300
}

func (o CGTradesOpts) values() url.Values {
	v := url.Values{}
	setFloat(v, "trade_volume_in_usd_greater_than", o.TradeVolumeUSDGreaterThan)
	setIf(v, "token", o.Token)
	setIf(v, "trading_period", o.TradingPeriod)
	setBool(v, "include_anomalous", o.IncludeAnomalous)
	setIf(v, "cursor", o.Cursor)
	setInt(v, "per_page", o.PerPage)
	return v
}

// OnchainPoolTrades is GET /onchain/networks/{network}/pools/{pool}/trades.
func (g *CoinGecko) OnchainPoolTrades(ctx context.Context, network, pool string, o CGTradesOpts) (*CGTrades, *Resp, error) {
	var out CGTrades
	r, err := g.onchain(ctx, netPath(network)+"/pools/"+url.PathEscape(pool)+"/trades", o.values(), &out)
	return &out, r, err
}

// CGTimeLayout is the ISO form the onchain from and to parameters take
// (minute resolution, UTC); CGTime formats a time in it.
const CGTimeLayout = "2006-01-02T15:04"

// CGTime is t in CGTimeLayout, in UTC.
func CGTime(t time.Time) string { return t.UTC().Format(CGTimeLayout) }

// OnchainPoolTradesRange is GET
// /onchain/networks/{network}/pools/{pool}/trades/range between from and
// to, both inclusive (YYYY-MM-DD, YYYY-MM-DDTHH:MM as CGTime writes, or
// UNIX seconds). Analyst plan and up. o.TradingPeriod is ignored.
func (g *CoinGecko) OnchainPoolTradesRange(ctx context.Context, network, pool, from, to string, o CGTradesOpts) (*CGTrades, *Resp, error) {
	o.TradingPeriod = ""
	v := o.values()
	v.Set("from", from)
	v.Set("to", to)
	var out CGTrades
	r, err := g.onchain(ctx, netPath(network)+"/pools/"+url.PathEscape(pool)+"/trades/range", v, &out)
	return &out, r, err
}

// CGOHLCVOpts are the pool OHLCV parameters; zero values are left out.
type CGOHLCVOpts struct {
	// Aggregate: day 1; hour 1, 4, 12; minute 1, 5, 15; second 1, 15, 30.
	Aggregate int
	// BeforeTimestamp (UNIX seconds) ends the series at the candle holding it.
	BeforeTimestamp int64
	Limit           int    // up to 1000, default 100
	Currency        string // usd or token
	Token           string // base, quote or a token address
	IncludeEmpty    bool   // include_empty_intervals
}

// CGOHLCVToken is one side of the pool in the OHLCV meta.
type CGOHLCVToken struct {
	Address         string  `json:"address"`
	Name            string  `json:"name"`
	Symbol          string  `json:"symbol"`
	CoinGeckoCoinID *string `json:"coingecko_coin_id"`
}

// CGOHLCV is a pool's candles, each [unix seconds, open, high, low, close,
// volume]; Candles reads them.
type CGOHLCV struct {
	Data CGResource[struct {
		OHLCVList [][]float64 `json:"ohlcv_list"`
	}] `json:"data"`
	Meta struct {
		Base  CGOHLCVToken `json:"base"`
		Quote CGOHLCVToken `json:"quote"`
	} `json:"meta"`
}

// CGCandle is one OHLCV candle.
type CGCandle struct {
	Time                   time.Time
	Open, High, Low, Close float64
	Volume                 float64
}

// Candles is the series as CGCandle, in the order sent (newest first);
// rows shorter than six values are skipped.
func (o *CGOHLCV) Candles() []CGCandle {
	out := make([]CGCandle, 0, len(o.Data.Attributes.OHLCVList))
	for _, row := range o.Data.Attributes.OHLCVList {
		if len(row) < 6 {
			continue
		}
		out = append(out, CGCandle{Time: time.Unix(int64(row[0]), 0).UTC(), Open: row[1], High: row[2], Low: row[3], Close: row[4], Volume: row[5]})
	}
	return out
}

// OnchainPoolOHLCV is GET
// /onchain/networks/{network}/pools/{pool}/ohlcv/{timeframe}, timeframe
// day, hour, minute or second.
func (g *CoinGecko) OnchainPoolOHLCV(ctx context.Context, network, pool, timeframe string, o CGOHLCVOpts) (*CGOHLCV, *Resp, error) {
	v := url.Values{}
	setInt(v, "aggregate", o.Aggregate)
	if o.BeforeTimestamp != 0 {
		v.Set("before_timestamp", strconv.FormatInt(o.BeforeTimestamp, 10))
	}
	setInt(v, "limit", o.Limit)
	setIf(v, "currency", o.Currency)
	setIf(v, "token", o.Token)
	setBool(v, "include_empty_intervals", o.IncludeEmpty)
	var out CGOHLCV
	r, err := g.onchain(ctx, netPath(network)+"/pools/"+url.PathEscape(pool)+"/ohlcv/"+url.PathEscape(orDefault(timeframe, "day")), v, &out)
	return &out, r, err
}

// CGLiquidityEventAttrs is one add or remove liquidity event. Amounts are
// always positive; Kind carries the direction.
type CGLiquidityEventAttrs struct {
	BlockNumber          int64  `json:"block_number"`
	BlockTimestamp       string `json:"block_timestamp"`
	TxHash               string `json:"tx_hash"`
	TxFromAddress        string `json:"tx_from_address"`
	Kind                 string `json:"kind"` // add or remove
	BaseTokenAddress     string `json:"base_token_address"`
	BaseTokenAmount      CGDec  `json:"base_token_amount"`
	QuoteTokenAddress    string `json:"quote_token_address"`
	QuoteTokenAmount     CGDec  `json:"quote_token_amount"`
	BaseTokenPriceInUSD  CGDec  `json:"base_token_price_in_usd"`
	QuoteTokenPriceInUSD CGDec  `json:"quote_token_price_in_usd"`
	VolumeInUSD          CGDec  `json:"volume_in_usd"`
}

// CGLiquidityEvents is a page of liquidity events.
type CGLiquidityEvents = CGList[CGLiquidityEventAttrs]

// CGLiquidityOpts are the liquidity events parameters; zero values are left out.
type CGLiquidityOpts struct {
	Kind                 string // add or remove; "" for both
	VolumeUSDGreaterThan float64
	Cursor               string
	PerPage              int // 1 to 50
}

// OnchainPoolLiquidityEvents is GET
// /onchain/networks/{network}/pools/{pool}/liquidity_events. The docs list
// Solana PumpSwap and Meteora DAMM v2 pools only; others answer 400.
func (g *CoinGecko) OnchainPoolLiquidityEvents(ctx context.Context, network, pool string, o CGLiquidityOpts) (*CGLiquidityEvents, *Resp, error) {
	v := url.Values{}
	setIf(v, "kind", o.Kind)
	setFloat(v, "volume_in_usd_greater_than", o.VolumeUSDGreaterThan)
	setIf(v, "cursor", o.Cursor)
	setInt(v, "per_page", o.PerPage)
	var out CGLiquidityEvents
	r, err := g.onchain(ctx, netPath(network)+"/pools/"+url.PathEscape(pool)+"/liquidity_events", v, &out)
	return &out, r, err
}

// CGTokenInfoAttrs is a token's metadata (/tokens/{address}/info).
type CGTokenInfoAttrs struct {
	Address  string  `json:"address"`
	Name     string  `json:"name"`
	Symbol   string  `json:"symbol"`
	Decimals int     `json:"decimals"`
	ImageURL *string `json:"image_url"`
	Image    struct {
		Thumb string `json:"thumb"`
		Small string `json:"small"`
		Large string `json:"large"`
	} `json:"image"`
	BannerImageURL  *string            `json:"banner_image_url"`
	CoinGeckoCoinID *string            `json:"coingecko_coin_id"`
	Websites        []string           `json:"websites"`
	DiscordURL      *string            `json:"discord_url"`
	FarcasterURL    *string            `json:"farcaster_url"`
	ZoraURL         *string            `json:"zora_url"`
	TelegramHandle  *string            `json:"telegram_handle"`
	TwitterHandle   *string            `json:"twitter_handle"`
	Description     *string            `json:"description"`
	GTScore         *float64           `json:"gt_score"`
	GTScoreDetails  map[string]float64 `json:"gt_score_details"`
	GTVerified      bool               `json:"gt_verified"`
	Categories      []string           `json:"categories"`
	GTCategoryIDs   []string           `json:"gt_category_ids"`
	Holders         struct {
		Count *int64 `json:"count"`
		// DistributionPct is keyed by band (top_10, 11_30, 31_50, rest; varies by chain).
		DistributionPct map[string]CGDec `json:"distribution_percentage"`
		LastUpdated     string           `json:"last_updated"`
	} `json:"holders"`
	MintAuthority   *string `json:"mint_authority"`
	FreezeAuthority *string `json:"freeze_authority"`
	// IsHoneypot is true, false or the string "unknown".
	IsHoneypot          json.RawMessage `json:"is_honeypot"`
	IsNSFW              bool            `json:"is_nsfw"`
	DeveloperAddress    *string         `json:"developer_address"`
	DeveloperHoldingPct CGDec           `json:"developer_holding_percentage"`
	LaunchpadDetails    json.RawMessage `json:"launchpad_details,omitempty"`
}

// CGTokenInfo is one token's metadata.
type CGTokenInfo = CGOne[CGTokenInfoAttrs]

// OnchainTokenInfo is GET /onchain/networks/{network}/tokens/{address}/info.
func (g *CoinGecko) OnchainTokenInfo(ctx context.Context, network, address string) (*CGTokenInfo, *Resp, error) {
	var out CGTokenInfo
	r, err := g.onchain(ctx, netPath(network)+"/tokens/"+url.PathEscape(address)+"/info", nil, &out)
	return &out, r, err
}

// OnchainTokenPools is GET /onchain/networks/{network}/tokens/{token}/pools,
// the token's top pools. q adds include, include_inactive_source, page,
// sort and include_gt_community_data; it may be nil.
func (g *CoinGecko) OnchainTokenPools(ctx context.Context, network, token string, q url.Values) (*CGPools, *Resp, error) {
	var out CGPools
	r, err := g.onchain(ctx, netPath(network)+"/tokens/"+url.PathEscape(token)+"/pools", q, &out)
	return &out, r, err
}

// CGHolder is one top holder. The PnL fields are set only with
// include_pnl_details.
type CGHolder struct {
	Rank               int     `json:"rank"`
	Address            string  `json:"address"`
	Label              *string `json:"label"`
	Amount             CGDec   `json:"amount"`
	Percentage         CGDec   `json:"percentage"`
	Value              CGDec   `json:"value"` // USD
	AverageBuyPriceUSD CGDec   `json:"average_buy_price_usd"`
	TotalBuyCount      *int64  `json:"total_buy_count"`
	TotalSellCount     *int64  `json:"total_sell_count"`
	UnrealizedPnLUSD   CGDec   `json:"unrealized_pnl_usd"`
	UnrealizedPnLPct   CGDec   `json:"unrealized_pnl_percentage"`
	RealizedPnLUSD     CGDec   `json:"realized_pnl_usd"`
	RealizedPnLPct     CGDec   `json:"realized_pnl_percentage"`
	ExplorerURL        string  `json:"explorer_url"`
}

// CGTopHolders is a token's top holders.
type CGTopHolders = CGOne[struct {
	LastUpdatedAt string     `json:"last_updated_at"`
	Holders       []CGHolder `json:"holders"`
}]

// OnchainTopHolders is GET
// /onchain/networks/{network}/tokens/{address}/top_holders. holders is a
// count or "max" ("" for the default 10; the docs cap it at 40 on Solana,
// 50 elsewhere).
func (g *CoinGecko) OnchainTopHolders(ctx context.Context, network, address, holders string, includePnL bool) (*CGTopHolders, *Resp, error) {
	v := url.Values{}
	setIf(v, "holders", holders)
	setBool(v, "include_pnl_details", includePnL)
	var out CGTopHolders
	r, err := g.onchain(ctx, netPath(network)+"/tokens/"+url.PathEscape(address)+"/top_holders", v, &out)
	return &out, r, err
}

// CGMegafilter is the /onchain/pools/megafilter query; zero values are
// left out. Min and Max take the range filters by stem, sent as
// <stem>_min and <stem>_max: fdv_usd, reserve_in_usd, h24_volume_usd,
// pool_created_hour, tx_count, buys, sells, price_change_percentage,
// buy_tax_percentage, sell_tax_percentage, holder_count,
// top_10_holders_percentage. Extra adds any other parameter as is.
type CGMegafilter struct {
	Networks                     []string
	Dexes                        []string // only with one network
	QuoteTokenAddresses          []string
	QuoteTokenPreset             string   // rwa_stock
	Include                      []string // base_token, quote_token, dex, network
	Page                         int
	Sort                         string   // h6_trending by default; see the docs for the list
	Checks                       []string // no_honeypot, good_gt_score, on_coingecko, has_social
	IncludeUnknownHoneypotTokens bool
	Min, Max                     map[string]float64
	// Durations for the count and change filters: 5m, 1h, 6h or 24h.
	TxCountDuration, BuysDuration, SellsDuration, PriceChangeDuration string
	Extra                                                             url.Values
}

// Values is the query the filter sends.
func (f CGMegafilter) Values() url.Values {
	v := cloneValues(f.Extra)
	setIf(v, "networks", strings.Join(f.Networks, ","))
	setIf(v, "dexes", strings.Join(f.Dexes, ","))
	setIf(v, "quote_token_addresses", strings.Join(f.QuoteTokenAddresses, ","))
	setIf(v, "quote_token_preset", f.QuoteTokenPreset)
	setIf(v, "include", strings.Join(f.Include, ","))
	setInt(v, "page", f.Page)
	setIf(v, "sort", f.Sort)
	setIf(v, "checks", strings.Join(f.Checks, ","))
	setBool(v, "include_unknown_honeypot_tokens", f.IncludeUnknownHoneypotTokens)
	for k, x := range f.Min {
		v.Set(k+"_min", strconv.FormatFloat(x, 'f', -1, 64))
	}
	for k, x := range f.Max {
		v.Set(k+"_max", strconv.FormatFloat(x, 'f', -1, 64))
	}
	setIf(v, "tx_count_duration", f.TxCountDuration)
	setIf(v, "buys_duration", f.BuysDuration)
	setIf(v, "sells_duration", f.SellsDuration)
	setIf(v, "price_change_percentage_duration", f.PriceChangeDuration)
	return v
}

// OnchainMegafilter is GET /onchain/pools/megafilter, 20 pools a page
// across networks (Analyst plan and up).
func (g *CoinGecko) OnchainMegafilter(ctx context.Context, f CGMegafilter) (*CGPools, *Resp, error) {
	var out CGPools
	r, err := g.onchain(ctx, "/pools/megafilter", f.Values(), &out)
	return &out, r, err
}

// OnchainNewPools is GET /onchain/networks/{network}/new_pools, the
// network's newest pools. q adds include, page and
// include_gt_community_data; it may be nil.
func (g *CoinGecko) OnchainNewPools(ctx context.Context, network string, q url.Values) (*CGPools, *Resp, error) {
	var out CGPools
	r, err := g.onchain(ctx, netPath(network)+"/new_pools", q, &out)
	return &out, r, err
}

// CGOnchainPriceAttrs is the onchain token price reply, every map keyed by
// token address as sent.
type CGOnchainPriceAttrs struct {
	TokenPrices        map[string]CGDec `json:"token_prices"`
	MarketCapUSD       map[string]CGDec `json:"market_cap_usd,omitempty"`
	H24VolumeUSD       map[string]CGDec `json:"h24_volume_usd,omitempty"`
	H24PriceChangePct  map[string]CGDec `json:"h24_price_change_percentage,omitempty"`
	TotalReserveInUSD  map[string]CGDec `json:"total_reserve_in_usd,omitempty"`
	LastTradeTimestamp map[string]CGDec `json:"last_trade_timestamp,omitempty"`
}

// CGOnchainPrices is the onchain token price reply.
type CGOnchainPrices = CGOne[CGOnchainPriceAttrs]

func mergeDec(dst *map[string]CGDec, src map[string]CGDec) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = map[string]CGDec{}
	}
	for k, v := range src {
		(*dst)[k] = v
	}
}

// OnchainTokenPrice is GET
// /onchain/simple/networks/{network}/token_price/{addresses} (USD), one
// call per 100 addresses with the maps merged. q adds include_market_cap,
// mcap_fdv_fallback, include_24hr_vol, include_24hr_price_change,
// include_total_reserve_in_usd and include_inactive_source; it may be nil.
// Unknown addresses are absent from the maps.
func (g *CoinGecko) OnchainTokenPrice(ctx context.Context, network string, addresses []string, q url.Values) (*CGOnchainPrices, []*Resp, error) {
	out := &CGOnchainPrices{}
	out.Data.Attributes.TokenPrices = map[string]CGDec{}
	var resps []*Resp
	for _, b := range batches(addresses, CGOnchainPriceMax) {
		var page CGOnchainPrices
		r, err := g.onchain(ctx, "/simple"+netPath(network)+"/token_price/"+escJoin(b), q, &page)
		resps = append(resps, r)
		if err != nil {
			return out, resps, err
		}
		out.Data.ID, out.Data.Type = page.Data.ID, page.Data.Type
		a, p := &out.Data.Attributes, page.Data.Attributes
		mergeDec(&a.TokenPrices, p.TokenPrices)
		mergeDec(&a.MarketCapUSD, p.MarketCapUSD)
		mergeDec(&a.H24VolumeUSD, p.H24VolumeUSD)
		mergeDec(&a.H24PriceChangePct, p.H24PriceChangePct)
		mergeDec(&a.TotalReserveInUSD, p.TotalReserveInUSD)
		mergeDec(&a.LastTradeTimestamp, p.LastTradeTimestamp)
	}
	return out, resps, nil
}

// CGTokenAttrs is a token's market data (tokens multi). Relationships
// carry top_pools; with include=top_pools the pools are in Included.
type CGTokenAttrs struct {
	Address               string           `json:"address"`
	Name                  string           `json:"name"`
	Symbol                string           `json:"symbol"`
	Decimals              int              `json:"decimals"`
	ImageURL              *string          `json:"image_url"`
	CoinGeckoCoinID       *string          `json:"coingecko_coin_id"`
	TotalSupply           CGDec            `json:"total_supply"`
	NormalizedTotalSupply CGDec            `json:"normalized_total_supply"`
	PriceUSD              CGDec            `json:"price_usd"`
	FDVUSD                CGDec            `json:"fdv_usd"`
	TotalReserveInUSD     CGDec            `json:"total_reserve_in_usd"`
	VolumeUSD             map[string]CGDec `json:"volume_usd"`
	MarketCapUSD          CGDec            `json:"market_cap_usd"`
	LastTradeTimestamp    CGDec            `json:"last_trade_timestamp"`
	LaunchpadDetails      json.RawMessage  `json:"launchpad_details,omitempty"`
}

// CGTokens is a list of tokens.
type CGTokens = CGList[CGTokenAttrs]

// OnchainTokensMulti is GET
// /onchain/networks/{network}/tokens/multi/{addresses}, one call per 50
// addresses, merged in order. q adds include (top_pools),
// include_composition and include_inactive_source; it may be nil.
func (g *CoinGecko) OnchainTokensMulti(ctx context.Context, network string, addresses []string, q url.Values) (*CGTokens, []*Resp, error) {
	out := &CGTokens{}
	var resps []*Resp
	for _, b := range batches(addresses, CGOnchainMultiMax) {
		var page CGTokens
		r, err := g.onchain(ctx, netPath(network)+"/tokens/multi/"+escJoin(b), q, &page)
		resps = append(resps, r)
		if err != nil {
			return out, resps, err
		}
		out.merge(&page)
	}
	return out, resps, nil
}

// CGDexes is the dexes on a network (id and name).
type CGDexes = CGList[struct {
	Name string `json:"name"`
}]

// OnchainDexes is GET /onchain/networks/{network}/dexes (page from 1; 0
// for the first).
func (g *CoinGecko) OnchainDexes(ctx context.Context, network string, page int) (*CGDexes, *Resp, error) {
	v := url.Values{}
	setInt(v, "page", page)
	var out CGDexes
	r, err := g.onchain(ctx, netPath(network)+"/dexes", v, &out)
	return &out, r, err
}

// CGOnchainCategoryAttrs is one GeckoTerminal category (not a CoinGecko
// coin category).
type CGOnchainCategoryAttrs struct {
	Name            string           `json:"name"`
	Description     string           `json:"description"`
	VolumeChangePct map[string]CGDec `json:"volume_change_percentage"`
	ReserveInUSD    CGDec            `json:"reserve_in_usd"`
	FDVUSD          CGDec            `json:"fdv_usd"`
	H24VolumeUSD    CGDec            `json:"h24_volume_usd"`
	H24TxCount      int64            `json:"h24_tx_count"`
}

// CGOnchainCategories is a page of 50 categories.
type CGOnchainCategories = CGList[CGOnchainCategoryAttrs]

// OnchainCategories is GET /onchain/categories (Analyst plan and up).
// page 0 and sort "" use the defaults (1, h6_volume_percentage_desc).
func (g *CoinGecko) OnchainCategories(ctx context.Context, page int, sort string) (*CGOnchainCategories, *Resp, error) {
	v := url.Values{}
	setInt(v, "page", page)
	setIf(v, "sort", sort)
	var out CGOnchainCategories
	r, err := g.onchain(ctx, "/categories", v, &out)
	return &out, r, err
}

// CGWalletTradeAttrs is one trade by a wallet, with the pool it was in.
type CGWalletTradeAttrs struct {
	PoolAddress string `json:"pool_address"`
	PoolDex     string `json:"pool_dex"`
	CGTradeAttrs
}

// CGWalletTrades is a page of a wallet's trades.
type CGWalletTrades = CGList[CGWalletTradeAttrs]

// CGWalletTradesOpts are the wallet trades parameters; zero values are
// left out. From and To go together, at most 30 days apart (omit both for
// the last 7 days).
type CGWalletTradesOpts struct {
	Token            string
	From, To         string // YYYY-MM-DD, CGTime or UNIX seconds
	IncludeAnomalous bool
	Cursor           string
	PerPage          int
}

// OnchainWalletTrades is GET
// /onchain/networks/{network}/wallets/{address}/trades (Analyst plan and up).
func (g *CoinGecko) OnchainWalletTrades(ctx context.Context, network, wallet string, o CGWalletTradesOpts) (*CGWalletTrades, *Resp, error) {
	if (o.From == "") != (o.To == "") {
		return nil, nil, fmt.Errorf("coingecko: wallet trades need both from and to, or neither")
	}
	v := url.Values{}
	setIf(v, "token", o.Token)
	setIf(v, "from", o.From)
	setIf(v, "to", o.To)
	setBool(v, "include_anomalous", o.IncludeAnomalous)
	setIf(v, "cursor", o.Cursor)
	setInt(v, "per_page", o.PerPage)
	var out CGWalletTrades
	r, err := g.onchain(ctx, netPath(network)+"/wallets/"+url.PathEscape(wallet)+"/trades", v, &out)
	return &out, r, err
}

// CGWalletBalance is one token a wallet holds. Balance is nil when the
// token cannot be resolved; BalanceRaw / 10^Decimals is then the amount.
type CGWalletBalance struct {
	Network           string  `json:"network"`
	Address           string  `json:"address"`
	TokenType         string  `json:"token_type"` // native, erc20, spl
	Name              string  `json:"name"`
	Symbol            string  `json:"symbol"`
	Decimals          int     `json:"decimals"`
	CoinGeckoCoinID   *string `json:"coingecko_coin_id"`
	BalanceRaw        string  `json:"balance_raw"`
	Balance           CGDec   `json:"balance"`
	PriceUSD          CGDec   `json:"price_usd"`
	ValueUSD          CGDec   `json:"value_usd"`
	H24PriceChangePct CGDec   `json:"h24_price_change_percentage"`
	TotalReserveInUSD CGDec   `json:"total_reserve_in_usd"`
}

// CGWalletBalances is a wallet's balances; the totals cover only the
// networks and filters asked for.
type CGWalletBalances = CGOne[struct {
	WalletAddress string `json:"wallet_address"`
	TotalValueUSD CGDec  `json:"total_value_usd"`
	TotalHoldings int64  `json:"total_holdings"`
	Networks      []struct {
		Network       string `json:"network"`
		ValueUSD      CGDec  `json:"value_usd"`
		Holdings      int64  `json:"holdings"`
		LastUpdatedAt string `json:"last_updated_at"`
	} `json:"networks"`
	Balances []CGWalletBalance `json:"balances"`
}]

// OnchainWalletBalances is GET /onchain/wallets/{address}/balances on the
// given networks (nil means solana). q adds sort, token_type,
// value_usd_min, reserve_in_usd_min, page and per_page; it may be nil.
func (g *CoinGecko) OnchainWalletBalances(ctx context.Context, wallet string, networks []string, q url.Values) (*CGWalletBalances, *Resp, error) {
	v := cloneValues(q)
	v.Set("networks", joinOr(networks, CGNetworkSolana))
	var out CGWalletBalances
	r, err := g.onchain(ctx, "/wallets/"+url.PathEscape(wallet)+"/balances", v, &out)
	return &out, r, err
}
