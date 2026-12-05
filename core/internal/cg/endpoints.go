package cg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Draft is a number (or word) read from an answer, before the fact store
// gives it an id. Every Draft names the answer and the JSON path it sits at.
type Draft struct {
	Name         string
	Label        string
	Subject      string
	SubjectLabel string
	Value        *float64
	Text         *string
	Unit         string
	AsOf         time.Time
	ResponseHash string
	JSONPath     string
}

func num(v float64) *float64 { return &v }
func str(s string) *string   { return &s }

// parseNum reads CoinGecko's numbers, which arrive as JSON numbers or strings.
func parseNum(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s != "" {
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	}
	return 0, false
}

func draft(a Answer, name, label, subject, subjectLabel, unit, path string, v float64, asOf time.Time) Draft {
	if asOf.IsZero() {
		asOf = a.FetchedAt
	}
	return Draft{Name: name, Label: label, Subject: subject, SubjectLabel: subjectLabel, Value: num(v), Unit: unit,
		AsOf: asOf.UTC(), ResponseHash: a.Hash, JSONPath: path}
}

// Endpoint templates, as documented by CoinGecko and listed in the Guide.
const (
	EPOnchainTokenPrice = "/onchain/simple/networks/solana/token_price/{addresses}"
	EPSimpleTokenPrice  = "/simple/token_price/solana"
	EPSimplePrice       = "/simple/price"
	EPTokensMulti       = "/onchain/networks/solana/tokens/multi/{addresses}"
	EPTokenInfo         = "/onchain/networks/solana/tokens/{address}/info"
	EPTokenPools        = "/onchain/networks/solana/tokens/{token_address}/pools"
	EPPool              = "/onchain/networks/solana/pools/{address}"
	EPPoolTrades        = "/onchain/networks/solana/pools/{pool_address}/trades"
	EPTopHolders        = "/onchain/networks/solana/tokens/{address}/top_holders"
	EPTokenOHLCV        = "/onchain/networks/solana/tokens/{token_address}/ohlcv/{timeframe}"
	EPMarketChart       = "/coins/{id}/market_chart"
	EPInsights          = "/coins/{id}/insights"
	EPGainersLosers     = "/coins/top_gainers_losers"
	EPCategories        = "/coins/categories"
)

func joinSorted(addrs []string) string {
	s := append([]string(nil), addrs...)
	sort.Strings(s)
	return strings.Join(s, ",")
}

// OnchainTokenPrice is price A: the price from the token's pools.
func (c *Client) OnchainTokenPrice(ctx context.Context, mints []string, labels map[string]string) (map[string]Draft, error) {
	a, err := c.Get(ctx, EPOnchainTokenPrice, "/api/v3/onchain/simple/networks/solana/token_price/"+joinSorted(mints), nil)
	if err != nil {
		return nil, err
	}
	var body struct {
		Data struct {
			Attributes struct {
				TokenPrices map[string]json.RawMessage `json:"token_prices"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPOnchainTokenPrice)
	}
	out := map[string]Draft{}
	for _, m := range mints {
		raw, ok := body.Data.Attributes.TokenPrices[m]
		if !ok {
			raw, ok = body.Data.Attributes.TokenPrices[strings.ToLower(m)]
		}
		if v, ok2 := parseNum(raw); ok && ok2 {
			out[m] = draft(a, "price_usd_onchain", labels[m]+" pool price", m, labels[m], "usd",
				"data.attributes.token_prices."+m, v, time.Time{})
		}
	}
	return out, nil
}

// SimpleTokenPrice is price B: CoinGecko's market price by contract address.
func (c *Client) SimpleTokenPrice(ctx context.Context, mints []string, labels map[string]string) (map[string]Draft, error) {
	q := url.Values{"contract_addresses": {joinSorted(mints)}, "vs_currencies": {"usd"}, "include_last_updated_at": {"true"}}
	a, err := c.Get(ctx, EPSimpleTokenPrice, "/api/v3/simple/token_price/solana", q)
	if err != nil {
		return nil, err
	}
	var body map[string]map[string]json.RawMessage
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPSimpleTokenPrice)
	}
	out := map[string]Draft{}
	for _, m := range mints {
		row, ok := body[m]
		if !ok {
			row, ok = body[strings.ToLower(m)]
		}
		if !ok {
			continue
		}
		v, ok := parseNum(row["usd"])
		if !ok {
			continue
		}
		var asOf time.Time
		if ts, ok := parseNum(row["last_updated_at"]); ok && ts > 0 {
			asOf = time.Unix(int64(ts), 0)
		}
		out[m] = draft(a, "price_usd_market", labels[m]+" market price", m, labels[m], "usd", m+".usd", v, asOf)
	}
	return out, nil
}

// SimplePrice is the market price by coin id (used for SOL, whose vault
// balance is native and has no contract address).
func (c *Client) SimplePrice(ctx context.Context, ids []string, subject map[string]string, labels map[string]string) (map[string]Draft, error) {
	q := url.Values{"ids": {joinSorted(ids)}, "vs_currencies": {"usd"}, "include_last_updated_at": {"true"}}
	a, err := c.Get(ctx, EPSimplePrice, "/api/v3/simple/price", q)
	if err != nil {
		return nil, err
	}
	var body map[string]map[string]json.RawMessage
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPSimplePrice)
	}
	out := map[string]Draft{}
	for _, id := range ids {
		row, ok := body[id]
		if !ok {
			continue
		}
		v, ok := parseNum(row["usd"])
		if !ok {
			continue
		}
		var asOf time.Time
		if ts, ok := parseNum(row["last_updated_at"]); ok && ts > 0 {
			asOf = time.Unix(int64(ts), 0)
		}
		subj := subject[id]
		if subj == "" {
			subj = id
		}
		out[id] = draft(a, "price_usd_market", labels[id]+" market price", subj, labels[id], "usd", id+".usd", v, asOf)
	}
	return out, nil
}

// TokenMeta is what tokens/multi says about one token.
type TokenMeta struct {
	Address, Name, Symbol, CoinID string
	Decimals                      int
	PriceUSD                      *Draft
	// ReserveUSD is the money in all its pools; Trades24h the trades in
	// the last 24 hours across its top pools. Nil when not given.
	ReserveUSD *float64
	Trades24h  *int
}

// TokensMulti reads names, symbols, decimals and CoinGecko coin ids.
func (c *Client) TokensMulti(ctx context.Context, mints []string) (map[string]TokenMeta, error) {
	a, err := c.Get(ctx, EPTokensMulti, "/api/v3/onchain/networks/solana/tokens/multi/"+joinSorted(mints), url.Values{"include": {"top_pools"}})
	if err != nil {
		return nil, err
	}
	var body struct {
		Data []struct {
			Attributes struct {
				Address    string          `json:"address"`
				Name       string          `json:"name"`
				Symbol     string          `json:"symbol"`
				Decimals   int             `json:"decimals"`
				PriceUSD   json.RawMessage `json:"price_usd"`
				CoinID     *string         `json:"coingecko_coin_id"`
				ReserveUSD json.RawMessage `json:"total_reserve_in_usd"`
			} `json:"attributes"`
			Relationships struct {
				TopPools struct {
					Data []struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"top_pools"`
			} `json:"relationships"`
		} `json:"data"`
		Included []struct {
			ID         string `json:"id"`
			Attributes struct {
				Transactions struct {
					H24 struct {
						Buys  int `json:"buys"`
						Sells int `json:"sells"`
					} `json:"h24"`
				} `json:"transactions"`
			} `json:"attributes"`
		} `json:"included"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPTokensMulti)
	}
	trades := map[string]int{}
	for _, p := range body.Included {
		trades[p.ID] = p.Attributes.Transactions.H24.Buys + p.Attributes.Transactions.H24.Sells
	}
	out := map[string]TokenMeta{}
	for i, d := range body.Data {
		t := TokenMeta{Address: d.Attributes.Address, Name: d.Attributes.Name, Symbol: d.Attributes.Symbol, Decimals: d.Attributes.Decimals}
		if d.Attributes.CoinID != nil {
			t.CoinID = *d.Attributes.CoinID
		}
		if v, ok := parseNum(d.Attributes.PriceUSD); ok {
			dr := draft(a, "price_usd_onchain", t.Symbol+" pool price", t.Address, t.Symbol, "usd", fmt.Sprintf("data[%d].attributes.price_usd", i), v, time.Time{})
			t.PriceUSD = &dr
		}
		if v, ok := parseNum(d.Attributes.ReserveUSD); ok {
			t.ReserveUSD = &v
		}
		if len(d.Relationships.TopPools.Data) > 0 {
			n := 0
			for _, p := range d.Relationships.TopPools.Data {
				if tx, ok := trades[p.ID]; ok {
					n += tx
				}
			}
			t.Trades24h = &n
		}
		out[t.Address] = t
	}
	return out, nil
}

// TokenInfo is the safety-relevant part of token info.
type TokenInfo struct {
	Found                          bool
	MintAuthority, FreezeAuthority string // "none", "live" or "unknown"
	Top10Share                     *Draft
	HolderCount                    *Draft
	Drafts                         []Draft
}

func authority(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "unknown"
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "unknown"
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "no", "none", "null", "renounced", "disabled":
		return "none"
	case "unknown":
		return "unknown"
	default:
		return "live"
	}
}

// TokenInfo reads mint and freeze authority and the holder spread.
func (c *Client) TokenInfo(ctx context.Context, mint, label string) (TokenInfo, error) {
	a, err := c.Get(ctx, EPTokenInfo, "/api/v3/onchain/networks/solana/tokens/"+mint+"/info", nil)
	if err != nil {
		return TokenInfo{}, err
	}
	var body struct {
		Data *struct {
			Attributes struct {
				MintAuthority   json.RawMessage `json:"mint_authority"`
				FreezeAuthority json.RawMessage `json:"freeze_authority"`
				Holders         *struct {
					Count        json.RawMessage            `json:"count"`
					Distribution map[string]json.RawMessage `json:"distribution_percentage"`
				} `json:"holders"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return TokenInfo{}, fmt.Errorf("CoinGecko %s: unreadable answer", EPTokenInfo)
	}
	if body.Data == nil {
		return TokenInfo{Found: false, MintAuthority: "unknown", FreezeAuthority: "unknown"}, nil
	}
	t := TokenInfo{Found: true, MintAuthority: authority(body.Data.Attributes.MintAuthority), FreezeAuthority: authority(body.Data.Attributes.FreezeAuthority)}
	for _, kv := range []struct{ name, val, path string }{
		{"mint_authority", t.MintAuthority, "data.attributes.mint_authority"},
		{"freeze_authority", t.FreezeAuthority, "data.attributes.freeze_authority"},
	} {
		t.Drafts = append(t.Drafts, Draft{Name: kv.name, Label: label + " " + strings.ReplaceAll(kv.name, "_", " "), Subject: mint, SubjectLabel: label,
			Text: str(kv.val), AsOf: a.FetchedAt, ResponseHash: a.Hash, JSONPath: kv.path})
	}
	if h := body.Data.Attributes.Holders; h != nil {
		if v, ok := parseNum(h.Distribution["top_10"]); ok {
			d := draft(a, "top10_share", label+" share held by the 10 largest holders", mint, label, "share",
				"data.attributes.holders.distribution_percentage.top_10", v/100, time.Time{})
			t.Top10Share = &d
			t.Drafts = append(t.Drafts, d)
		}
		if v, ok := parseNum(h.Count); ok {
			d := draft(a, "holder_count", label+" holders", mint, label, "", "data.attributes.holders.count", v, time.Time{})
			t.HolderCount = &d
			t.Drafts = append(t.Drafts, d)
		}
	}
	return t, nil
}

// Pool is one pool's depth and daily volume.
type Pool struct {
	Address, Name string
	Reserve       Draft // reserve_in_usd
	Volume24h     Draft // volume_usd.h24
	BasePrice     *Draft
}

func (c *Client) parsePools(a Answer, label, subject string) ([]Pool, error) {
	var body struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", a.Endpoint)
	}
	type attrs struct {
		Address   string                     `json:"address"`
		Name      string                     `json:"name"`
		Reserve   json.RawMessage            `json:"reserve_in_usd"`
		Volume    map[string]json.RawMessage `json:"volume_usd"`
		BasePrice json.RawMessage            `json:"base_token_price_usd"`
	}
	type item struct {
		Attributes attrs `json:"attributes"`
	}
	var items []item
	prefix := "data"
	if len(body.Data) > 0 && body.Data[0] == '[' {
		if err := json.Unmarshal(body.Data, &items); err != nil {
			return nil, err
		}
	} else {
		var one item
		if err := json.Unmarshal(body.Data, &one); err != nil {
			return nil, err
		}
		items = []item{one}
	}
	var out []Pool
	for i, it := range items {
		p := it.Attributes
		base := prefix
		if len(items) > 1 || (len(body.Data) > 0 && body.Data[0] == '[') {
			base = fmt.Sprintf("data[%d]", i)
		}
		r, ok1 := parseNum(p.Reserve)
		v, ok2 := parseNum(p.Volume["h24"])
		if !ok1 || !ok2 {
			continue
		}
		pl := Pool{Address: p.Address, Name: p.Name,
			Reserve:   draft(a, "pool_reserve_usd", p.Name+" pool depth", p.Address, p.Name, "usd", base+".attributes.reserve_in_usd", r, time.Time{}),
			Volume24h: draft(a, "pool_volume_24h_usd", p.Name+" 24-hour volume", p.Address, p.Name, "usd", base+".attributes.volume_usd.h24", v, time.Time{}),
		}
		if bp, ok := parseNum(p.BasePrice); ok {
			d := draft(a, "price_usd_onchain", label+" price in "+p.Name, subject, label, "usd", base+".attributes.base_token_price_usd", bp, time.Time{})
			pl.BasePrice = &d
		}
		out = append(out, pl)
	}
	return out, nil
}

// TokenPools lists a token's pools with depth and daily volume.
func (c *Client) TokenPools(ctx context.Context, mint, label string) ([]Pool, error) {
	a, err := c.Get(ctx, EPTokenPools, "/api/v3/onchain/networks/solana/tokens/"+mint+"/pools", nil)
	if err != nil {
		return nil, err
	}
	return c.parsePools(a, label, mint)
}

// Pool reads one pool.
func (c *Client) Pool(ctx context.Context, pool string) (*Pool, error) {
	a, err := c.Get(ctx, EPPool, "/api/v3/onchain/networks/solana/pools/"+pool, nil)
	if err != nil {
		return nil, err
	}
	ps, err := c.parsePools(a, "", pool)
	if err != nil || len(ps) == 0 {
		return nil, ErrNoData
	}
	return &ps[0], nil
}

// Trade is one recent trade.
type Trade struct {
	At   time.Time
	Kind string // buy or sell
	USD  Draft
}

// PoolTrades reads a pool's recent trades.
func (c *Client) PoolTrades(ctx context.Context, pool, label string) ([]Trade, error) {
	a, err := c.Get(ctx, EPPoolTrades, "/api/v3/onchain/networks/solana/pools/"+pool+"/trades", nil)
	if err != nil {
		return nil, err
	}
	var body struct {
		Data []struct {
			Attributes struct {
				BlockTimestamp time.Time       `json:"block_timestamp"`
				Kind           string          `json:"kind"`
				VolumeUSD      json.RawMessage `json:"volume_in_usd"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPPoolTrades)
	}
	var out []Trade
	for i, d := range body.Data {
		v, ok := parseNum(d.Attributes.VolumeUSD)
		if !ok {
			continue
		}
		out = append(out, Trade{At: d.Attributes.BlockTimestamp, Kind: d.Attributes.Kind,
			USD: draft(a, "trade_usd", label+" trade size", pool, label, "usd", fmt.Sprintf("data[%d].attributes.volume_in_usd", i), v, d.Attributes.BlockTimestamp)})
	}
	return out, nil
}

// Holder is one of the largest holders. Addresses are not kept as facts.
type Holder struct {
	Rank  int
	Share Draft
}

// TopHolders reads the largest holders' shares (Analyst plan).
func (c *Client) TopHolders(ctx context.Context, mint, label string) ([]Holder, error) {
	a, err := c.Get(ctx, EPTopHolders, "/api/v3/onchain/networks/solana/tokens/"+mint+"/top_holders", nil)
	if err != nil {
		return nil, err
	}
	var body struct {
		Data struct {
			Attributes struct {
				Holders []struct {
					Rank       int             `json:"rank"`
					Percentage json.RawMessage `json:"percentage"`
				} `json:"holders"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPTopHolders)
	}
	var out []Holder
	for i, h := range body.Data.Attributes.Holders {
		v, ok := parseNum(h.Percentage)
		if !ok {
			continue
		}
		rank := h.Rank
		if rank == 0 {
			rank = i + 1
		}
		out = append(out, Holder{Rank: rank, Share: draft(a, "holder_share", fmt.Sprintf("%s holder %d share", label, rank), mint, label, "share",
			fmt.Sprintf("data.attributes.holders[%d].percentage", i), v/100, time.Time{})})
	}
	return out, nil
}

// Point is one day's price.
type Point struct {
	At    time.Time
	Price Draft
}

// MarketChart reads daily prices for a coin id over days.
func (c *Client) MarketChart(ctx context.Context, coinID, subject, label string, days int) ([]Point, error) {
	q := url.Values{"vs_currency": {"usd"}, "days": {strconv.Itoa(days)}, "interval": {"daily"}}
	a, err := c.Get(ctx, EPMarketChart, "/api/v3/coins/"+coinID+"/market_chart", q)
	if err != nil {
		return nil, err
	}
	var body struct {
		Prices [][2]float64 `json:"prices"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPMarketChart)
	}
	var out []Point
	for i, p := range body.Prices {
		at := time.UnixMilli(int64(p[0])).UTC()
		out = append(out, Point{At: at, Price: draft(a, "price_usd_close", label+" price on "+at.Format("2 January"), subject, label, "usd",
			fmt.Sprintf("prices[%d][1]", i), p[1], at)})
	}
	return out, nil
}

// TokenOHLCV reads daily closes for a token with no coin id (Analyst plan).
func (c *Client) TokenOHLCV(ctx context.Context, mint, label string, days int) ([]Point, error) {
	q := url.Values{"aggregate": {"1"}, "limit": {strconv.Itoa(days)}}
	a, err := c.Get(ctx, EPTokenOHLCV, "/api/v3/onchain/networks/solana/tokens/"+mint+"/ohlcv/day", q)
	if err != nil {
		return nil, err
	}
	var body struct {
		Data struct {
			Attributes struct {
				List [][]float64 `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPTokenOHLCV)
	}
	var out []Point
	for i, row := range body.Data.Attributes.List {
		if len(row) < 5 {
			continue
		}
		at := time.Unix(int64(row[0]), 0).UTC()
		out = append(out, Point{At: at, Price: draft(a, "price_usd_close", label+" price on "+at.Format("2 January"), mint, label, "usd",
			fmt.Sprintf("data.attributes.ohlcv_list[%d][4]", i), row[4], at)})
	}
	// CoinGecko lists newest first; return oldest first.
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

// Insight is one dated note on a coin (Analyst plan).
type Insight struct {
	At   time.Time
	Text Draft
}

// Insights reads CoinGecko's dated notes on a coin. [VERIFY the path against
// the Analyst plan documentation when the key arrives.]
func (c *Client) Insights(ctx context.Context, coinID, label string) ([]Insight, error) {
	a, err := c.Get(ctx, EPInsights, "/api/v3/coins/"+coinID+"/insights", nil)
	if err != nil {
		return nil, err
	}
	var body []struct {
		Date    string `json:"date"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		var wrapped struct {
			Data []struct {
				Date, Title, Summary string
			} `json:"data"`
		}
		if json.Unmarshal(a.Body, &wrapped) != nil {
			return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPInsights)
		}
		for _, w := range wrapped.Data {
			body = append(body, struct {
				Date    string `json:"date"`
				Title   string `json:"title"`
				Summary string `json:"summary"`
			}{w.Date, w.Title, w.Summary})
		}
	}
	var out []Insight
	for i, b := range body {
		at, _ := time.Parse(time.RFC3339, b.Date)
		if at.IsZero() {
			at, _ = time.Parse("2006-01-02", b.Date)
		}
		txt := strings.TrimSpace(b.Title + ". " + b.Summary)
		out = append(out, Insight{At: at, Text: Draft{Name: "insight", Label: label + " note", Subject: coinID, SubjectLabel: label,
			Text: str(txt), AsOf: at, ResponseHash: a.Hash, JSONPath: fmt.Sprintf("[%d]", i)}})
	}
	return out, nil
}

// Mover is one coin among the day's largest movers.
type Mover struct {
	ID, Symbol string
	Change     Draft
}

// GainersLosers reads the day's largest movers (Analyst plan).
func (c *Client) GainersLosers(ctx context.Context) (gainers, losers []Mover, err error) {
	q := url.Values{"vs_currency": {"usd"}, "duration": {"24h"}}
	a, err := c.Get(ctx, EPGainersLosers, "/api/v3/coins/top_gainers_losers", q)
	if err != nil {
		return nil, nil, err
	}
	var body struct {
		Gainers []map[string]json.RawMessage `json:"top_gainers"`
		Losers  []map[string]json.RawMessage `json:"top_losers"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPGainersLosers)
	}
	conv := func(rows []map[string]json.RawMessage, key string) []Mover {
		var out []Mover
		for i, r := range rows {
			var id, sym string
			_ = json.Unmarshal(r["id"], &id)
			_ = json.Unmarshal(r["symbol"], &sym)
			v, ok := parseNum(r["usd_24h_change"])
			if !ok {
				continue
			}
			out = append(out, Mover{ID: id, Symbol: sym, Change: draft(a, "change_24h_pct", strings.ToUpper(sym)+" change over 24 hours", id, strings.ToUpper(sym), "pct",
				fmt.Sprintf("%s[%d].usd_24h_change", key, i), v, time.Time{})})
		}
		return out
	}
	return conv(body.Gainers, "top_gainers"), conv(body.Losers, "top_losers"), nil
}

// Category is one market sector's 24-hour change.
type Category struct {
	ID, Name string
	Change   Draft
}

// Categories reads the market's sectors and their 24-hour change.
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	a, err := c.Get(ctx, EPCategories, "/api/v3/coins/categories", nil)
	if err != nil {
		return nil, err
	}
	var body []struct {
		ID     string          `json:"id"`
		Name   string          `json:"name"`
		Change json.RawMessage `json:"market_cap_change_24h"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko %s: unreadable answer", EPCategories)
	}
	var out []Category
	for i, b := range body {
		v, ok := parseNum(b.Change)
		if !ok {
			continue
		}
		out = append(out, Category{ID: b.ID, Name: b.Name, Change: draft(a, "sector_change_24h_pct", b.Name+" change over 24 hours", b.ID, b.Name, "pct",
			fmt.Sprintf("[%d].market_cap_change_24h", i), v, time.Time{})})
	}
	return out, nil
}
