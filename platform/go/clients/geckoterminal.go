package clients

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// GeckoTerminal is the free on-chain DEX API of CoinGecko. It needs no key.
// It allows approximately 30 calls a minute, so the client keeps calls 4 seconds apart.
// A client from NewVendors uses the gated transport instead.
// Its rate is the app's share of the 10 a minute that the plan sets for the shared IP.
type GeckoTerminal struct {
	c    *Client
	base string
	vx   *vendorCaller
}

func (g *GeckoTerminal) root() string {
	if g.base != "" {
		return g.base
	}
	return "https://api.geckoterminal.com"
}

// GTToken is one side of a pool.
type GTToken struct {
	Address     string
	Name        string
	Symbol      string
	CoinGeckoID string
}

// GTPool is one pool with the values that the floors of the feed read.
type GTPool struct {
	Network      string
	Address      string
	Name         string
	Base         GTToken
	Quote        GTToken
	DEX          string
	CreatedAt    time.Time
	ReserveUSD   float64
	Volume24hUSD float64
	Change24hPct float64
	FDVUSD       float64
	MarketCapUSD float64
	Buys24h      int
	Sells24h     int
}

type gtPoolsBody struct {
	Data []struct {
		ID         string `json:"id"`
		Attributes struct {
			Address     string             `json:"address"`
			Name        string             `json:"name"`
			CreatedAt   string             `json:"pool_created_at"`
			FDV         *string            `json:"fdv_usd"`
			MarketCap   *string            `json:"market_cap_usd"`
			Reserve     *string            `json:"reserve_in_usd"`
			PriceChange map[string]*string `json:"price_change_percentage"`
			Volume      map[string]*string `json:"volume_usd"`
			Txns        map[string]struct {
				Buys  int `json:"buys"`
				Sells int `json:"sells"`
			} `json:"transactions"`
		} `json:"attributes"`
		Relationships struct {
			Base  gtRel `json:"base_token"`
			Quote gtRel `json:"quote_token"`
			DEX   gtRel `json:"dex"`
		} `json:"relationships"`
	} `json:"data"`
	Included []struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			Address     string  `json:"address"`
			Name        string  `json:"name"`
			Symbol      string  `json:"symbol"`
			CoinGeckoID *string `json:"coingecko_coin_id"`
		} `json:"attributes"`
	} `json:"included"`
}

type gtRel struct {
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

func num(p *string) float64 {
	if p == nil {
		return 0
	}
	f, _ := strconv.ParseFloat(*p, 64)
	return f
}

// TrendingPools reads the trending pools of one network: the first page of 20 pools.
// The reply includes the two tokens.
func (g *GeckoTerminal) TrendingPools(ctx context.Context, network string) ([]GTPool, *Resp, error) {
	return g.pools(ctx, network, "trending_pools")
}

func (g *GeckoTerminal) pools(ctx context.Context, network, list string) ([]GTPool, *Resp, error) {
	var body gtPoolsBody
	u := g.root() + "/api/v2/networks/" + url.PathEscape(network) + "/" + list + "?include=base_token,quote_token"
	r, err := getJSONVia(ctx, g.c, g.vx, list, 0, u, nil, &body)
	if err != nil {
		return nil, r, err
	}
	tokens := map[string]GTToken{}
	for _, in := range body.Included {
		if in.Type != "token" {
			continue
		}
		t := GTToken{Address: in.Attributes.Address, Name: in.Attributes.Name, Symbol: in.Attributes.Symbol}
		if in.Attributes.CoinGeckoID != nil {
			t.CoinGeckoID = *in.Attributes.CoinGeckoID
		}
		tokens[in.ID] = t
	}
	out := make([]GTPool, 0, len(body.Data))
	for _, d := range body.Data {
		a := d.Attributes
		p := GTPool{Network: network, Address: a.Address, Name: a.Name, ReserveUSD: num(a.Reserve), FDVUSD: num(a.FDV), MarketCapUSD: num(a.MarketCap),
			Volume24hUSD: num(a.Volume["h24"]), Change24hPct: num(a.PriceChange["h24"]),
			Base: tokens[d.Relationships.Base.Data.ID], Quote: tokens[d.Relationships.Quote.Data.ID], DEX: d.Relationships.DEX.Data.ID}
		if p.Base.Address == "" {
			p.Base.Address = strings.TrimPrefix(d.Relationships.Base.Data.ID, network+"_")
		}
		if p.Quote.Address == "" {
			p.Quote.Address = strings.TrimPrefix(d.Relationships.Quote.Data.ID, network+"_")
		}
		if t, ok := a.Txns["h24"]; ok {
			p.Buys24h, p.Sells24h = t.Buys, t.Sells
		}
		if t, err := time.Parse(time.RFC3339, a.CreatedAt); err == nil {
			p.CreatedAt = t
		}
		out = append(out, p)
	}
	return out, r, nil
}

// gtAccept sets the API version of the recorded fixtures.
var gtAccept = map[string]string{"Accept": "application/json;version=20230302"}

// GTTxns holds the transaction counts of a pool for one window.
// Buyers and Sellers count unique wallets.
type GTTxns struct {
	Buys    int64 `json:"buys"`
	Sells   int64 `json:"sells"`
	Buyers  int64 `json:"buyers"`
	Sellers int64 `json:"sellers"`
}

// GTPoolDetail is a pool with all fields that the desk signals and snapshot groups read.
// A null number in the reply is nil. New pools often have null numbers.
// Windows are m5, m15, m30, h1, h6, h24.
type GTPoolDetail struct {
	ID                   string
	Address              string
	Name                 string
	DEX                  string // relationships.dex: pump-fun, pumpswap, ...
	BaseMint             string // relationships.base_token without the network prefix
	QuoteMint            string
	CreatedAt            time.Time
	BaseTokenPriceUSD    *float64
	BaseTokenPriceNative *float64 // in the native coin of the network
	BaseTokenPriceQuote  *float64
	QuoteTokenPriceUSD   *float64
	FDVUSD               *float64
	MarketCapUSD         *float64
	ReserveUSD           *float64
	LockedLiquidityPct   *float64
	VolumeUSD            map[string]*float64
	PriceChangePct       map[string]*float64
	Txns                 map[string]GTTxns
}

type gtDetailBody struct {
	Data []gtDetailData `json:"data"`
}

type gtDetailData struct {
	ID         string `json:"id"`
	Attributes struct {
		Address              string             `json:"address"`
		Name                 string             `json:"name"`
		CreatedAt            string             `json:"pool_created_at"`
		BaseTokenPriceUSD    *string            `json:"base_token_price_usd"`
		BaseTokenPriceNative *string            `json:"base_token_price_native_currency"`
		BaseTokenPriceQuote  *string            `json:"base_token_price_quote_token"`
		QuoteTokenPriceUSD   *string            `json:"quote_token_price_usd"`
		FDV                  *string            `json:"fdv_usd"`
		MarketCap            *string            `json:"market_cap_usd"`
		Reserve              *string            `json:"reserve_in_usd"`
		LockedLiquidity      *string            `json:"locked_liquidity_percentage"`
		Volume               map[string]*string `json:"volume_usd"`
		PriceChange          map[string]*string `json:"price_change_percentage"`
		Txns                 map[string]GTTxns  `json:"transactions"`
	} `json:"attributes"`
	Relationships struct {
		Base  gtRel `json:"base_token"`
		Quote gtRel `json:"quote_token"`
		DEX   gtRel `json:"dex"`
	} `json:"relationships"`
}

// numPtr parses a decimal string. It returns nil for null or for text that does not parse.
func numPtr(p *string) *float64 {
	if p == nil {
		return nil
	}
	f, err := strconv.ParseFloat(*p, 64)
	if err != nil {
		return nil
	}
	return &f
}

func numMap(m map[string]*string) map[string]*float64 {
	out := make(map[string]*float64, len(m))
	for k, v := range m {
		out[k] = numPtr(v)
	}
	return out
}

func (d gtDetailData) pool(network string) GTPoolDetail {
	a := d.Attributes
	p := GTPoolDetail{ID: d.ID, Address: a.Address, Name: a.Name, DEX: d.Relationships.DEX.Data.ID,
		BaseMint:          strings.TrimPrefix(d.Relationships.Base.Data.ID, network+"_"),
		QuoteMint:         strings.TrimPrefix(d.Relationships.Quote.Data.ID, network+"_"),
		BaseTokenPriceUSD: numPtr(a.BaseTokenPriceUSD), BaseTokenPriceNative: numPtr(a.BaseTokenPriceNative),
		BaseTokenPriceQuote: numPtr(a.BaseTokenPriceQuote), QuoteTokenPriceUSD: numPtr(a.QuoteTokenPriceUSD),
		FDVUSD: numPtr(a.FDV), MarketCapUSD: numPtr(a.MarketCap), ReserveUSD: numPtr(a.Reserve),
		LockedLiquidityPct: numPtr(a.LockedLiquidity), VolumeUSD: numMap(a.Volume), PriceChangePct: numMap(a.PriceChange),
		Txns: a.Txns}
	if p.Txns == nil {
		p.Txns = map[string]GTTxns{}
	}
	if t, err := time.Parse(time.RFC3339, a.CreatedAt); err == nil {
		p.CreatedAt = t.UTC()
	}
	return p
}

func (g *GeckoTerminal) details(ctx context.Context, network, endpoint, path string) ([]GTPoolDetail, *Resp, error) {
	var body gtDetailBody
	u := g.root() + "/api/v2/networks/" + url.PathEscape(network) + path
	r, err := getJSONVia(Fresh(ctx), g.c, g.vx, endpoint, 0, u, gtAccept, &body)
	if err != nil {
		return nil, r, err
	}
	out := make([]GTPoolDetail, 0, len(body.Data))
	for _, d := range body.Data {
		out = append(out, d.pool(network))
	}
	return out, r, nil
}

// NewPools reads one page of the newest pools of a network. page starts at 1.
// A page has 20 pools, newest first.
func (g *GeckoTerminal) NewPools(ctx context.Context, network string, page int) ([]GTPoolDetail, *Resp, error) {
	if page < 1 {
		page = 1
	}
	return g.details(ctx, network, "new_pools", "/new_pools?page="+strconv.Itoa(page))
}

// TrendingPoolsPage reads one page of the trending pools of a network, with all fields. page starts at 1.
// TrendingPools keeps the app's shape.
func (g *GeckoTerminal) TrendingPoolsPage(ctx context.Context, network string, page int) ([]GTPoolDetail, *Resp, error) {
	if page < 1 {
		page = 1
	}
	return g.details(ctx, network, "trending_pools", "/trending_pools?page="+strconv.Itoa(page))
}

// TopPools reads one page of the pools of a network, with all fields. page starts at 1.
// sort is h24_volume_usd_desc or h24_tx_count_desc. A page has 20 pools.
func (g *GeckoTerminal) TopPools(ctx context.Context, network, sort string, page int) ([]GTPoolDetail, *Resp, error) {
	if page < 1 {
		page = 1
	}
	return g.details(ctx, network, "pools", "/pools?sort="+url.QueryEscape(sort)+"&page="+strconv.Itoa(page))
}

// DexTopPools reads one page of the pools of one dex on a network, sorted by sort. page starts at 1.
// A page has 20 pools, with all fields.
// The PumpSwap pools are the pump.fun coins that graduated.
func (g *GeckoTerminal) DexTopPools(ctx context.Context, network, dex, sort string, page int) ([]GTPoolDetail, *Resp, error) {
	if page < 1 {
		page = 1
	}
	return g.details(ctx, network, "dexes/pools", "/dexes/"+url.PathEscape(dex)+"/pools?sort="+url.QueryEscape(sort)+"&page="+strconv.Itoa(page))
}

// GeckoMultiMax is the maximum number of pools in one multi pool call.
const GeckoMultiMax = 30

// PoolsMulti reads up to 30 pools by address in one call.
// The reply does not have pools that the vendor does not know.
func (g *GeckoTerminal) PoolsMulti(ctx context.Context, network string, pools []string) ([]GTPoolDetail, *Resp, error) {
	if len(pools) == 0 {
		return nil, nil, nil
	}
	if len(pools) > GeckoMultiMax {
		return nil, nil, fmt.Errorf("geckoterminal: at most %d pools per call, got %d", GeckoMultiMax, len(pools))
	}
	esc := make([]string, len(pools))
	for i, p := range pools {
		esc[i] = url.PathEscape(p)
	}
	return g.details(ctx, network, "pools/multi", "/pools/multi/"+strings.Join(esc, ","))
}

// GTTrade is one pool trade. The reply has the last 300 trades in 24 hours, newest first.
// On a buy, SOL is the from token. On a sell, SOL is the to token.
// The client parses the amounts from decimal strings in token units. A null amount is nil.
type GTTrade struct {
	TxHash         string
	Kind           string // buy or sell
	Wallet         string // tx_from_address
	BlockNumber    int64
	BlockTimestamp time.Time
	FromToken      string
	FromAmount     *float64
	ToToken        string
	ToAmount       *float64
	VolumeUSD      *float64
	PriceFromUSD   *float64
	PriceToUSD     *float64
	Anomalous      bool
}

// PoolTrades reads the latest trades of a pool, up to 300.
func (g *GeckoTerminal) PoolTrades(ctx context.Context, network, pool string) ([]GTTrade, *Resp, error) {
	var body struct {
		Data []struct {
			Attributes struct {
				BlockNumber    int64   `json:"block_number"`
				BlockTimestamp string  `json:"block_timestamp"`
				TxHash         string  `json:"tx_hash"`
				TxFrom         string  `json:"tx_from_address"`
				Kind           string  `json:"kind"`
				FromToken      string  `json:"from_token_address"`
				FromAmount     *string `json:"from_token_amount"`
				ToToken        string  `json:"to_token_address"`
				ToAmount       *string `json:"to_token_amount"`
				VolumeUSD      *string `json:"volume_in_usd"`
				PriceFromUSD   *string `json:"price_from_in_usd"`
				PriceToUSD     *string `json:"price_to_in_usd"`
				Anomalous      bool    `json:"is_anomalous"`
			} `json:"attributes"`
		} `json:"data"`
	}
	u := g.root() + "/api/v2/networks/" + url.PathEscape(network) + "/pools/" + url.PathEscape(pool) + "/trades"
	r, err := getJSONVia(Fresh(ctx), g.c, g.vx, "pools/trades", 0, u, gtAccept, &body)
	if err != nil {
		return nil, r, err
	}
	out := make([]GTTrade, 0, len(body.Data))
	for _, d := range body.Data {
		a := d.Attributes
		t := GTTrade{TxHash: a.TxHash, Kind: a.Kind, Wallet: a.TxFrom, BlockNumber: a.BlockNumber, FromToken: a.FromToken,
			FromAmount: numPtr(a.FromAmount), ToToken: a.ToToken, ToAmount: numPtr(a.ToAmount), VolumeUSD: numPtr(a.VolumeUSD),
			PriceFromUSD: numPtr(a.PriceFromUSD), PriceToUSD: numPtr(a.PriceToUSD), Anomalous: a.Anomalous}
		if ts, err := time.Parse(time.RFC3339, a.BlockTimestamp); err == nil {
			t.BlockTimestamp = ts.UTC()
		}
		out = append(out, t)
	}
	return out, r, nil
}
