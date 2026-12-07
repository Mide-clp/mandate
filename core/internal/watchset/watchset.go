// Package watchset is Mandate's watch set: a fixed, public
// list of 60 Solana coins, chosen by a written rule from CoinGecko's
// answers on one day (5 Dec 2026) and frozen before any note is written,
// so the record cannot be charged with picking winners. Three daily
// batches then start a note on 20 coins each (ranks 1 to 20 on the first
// day; 21 to 40; 41 to 60).
//
// Every coin names the stored CoinGecko answer it was chosen from
// (internal/cg), and every coin the rule left out is listed with why.
package watchset

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Size is how many coins the list holds; PerBatch how many a day's batch
// writes notes on.
const (
	Size     = 60
	PerBatch = 20
	Batches  = Size / PerBatch
)

// Rule is the rule that chose the coins Mandate writes notes on, in one
// sentence, as the How it works page prints it.
const Rule = "Mandate writes notes on the 60 largest coins by market value in CoinGecko's Solana Ecosystem category on 5 Dec 2026, " +
	"SOL included, that started on Solana and trade there, less stablecoins, wrapped, bridged and staked coins and tokenized stocks, funds and gold, " +
	"frozen that day before any note was written."

// The CoinGecko answers the list is chosen from.
const (
	Category      = "solana-ecosystem"
	EPMarkets     = "/coins/markets"
	EPCoinsList   = "/coins/list"
	EPTokensMulti = "/onchain/networks/{network}/tokens/multi/{addresses}"
	MarketsPath   = "/api/v3/coins/markets"
	CoinsListPath = "/api/v3/coins/list"
	MultiPath     = "/api/v3/onchain/networks/solana/tokens/multi/"
	// MintSource says how each coin's Solana token address, its home chain
	// and its Solana pools were found.
	MintSource = "Solana token address and home chain: CoinGecko's coin list with platforms (/coins/list?include_platform=true, one call), " +
		"platforms.solana, and the platform CoinGecko lists first. Money in Solana pools: total_reserve_in_usd from " +
		"/onchain/networks/solana/tokens/multi, 30 tokens a call."
)

// MinPoolUSD is the least money a coin must have in its Solana pools.
const MinPoolUSD = 50_000

// MinSize is the shortest list that may be frozen: one batch.
const MinSize = PerBatch

// DropCategory is a CoinGecko category whose coins are left out, and the
// reason each such coin is listed with.
type DropCategory struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// DropCategories are read from /coins/markets?category=<id> (one call
// each, the 250 largest), and checked in this order.
var DropCategories = []DropCategory{
	{ID: "stablecoins", Name: "Stablecoins", Reason: "a stablecoin (CoinGecko's Stablecoins category)"},
	{ID: "yield-bearing-stablecoins", Name: "Yield-Bearing Stablecoin", Reason: "a dollar token that pays interest (CoinGecko's Yield-Bearing Stablecoin category)"},
	{ID: "wrapped-tokens", Name: "Wrapped-Tokens", Reason: "a wrapped coin (CoinGecko's Wrapped-Tokens category)"},
	{ID: "bridged-tokens", Name: "Bridged-Tokens", Reason: "a bridged coin (CoinGecko's Bridged-Tokens category)"},
	{ID: "tokenized-btc", Name: "Tokenized BTC", Reason: "bitcoin in another form (CoinGecko's Tokenized BTC category)"},
	{ID: "liquid-staking-tokens", Name: "Liquid Staking Tokens", Reason: "a staked coin (CoinGecko's Liquid Staking Tokens category)"},
	{ID: "tokenized-products", Name: "Tokenized Assets", Reason: "a tokenized stock, fund, bond or metal (CoinGecko's Tokenized Assets category)"},
	{ID: "tokenized-stock", Name: "Tokenized Stocks", Reason: "a tokenized stock (CoinGecko's Tokenized Stocks category)"},
}

// The pegged price band: a coin priced from $0.98 to $1.02 whose 24-hour
// high and low are within 1% of each other is left out as a stablecoin,
// listed or not.
const (
	PegLow      = 0.98
	PegHigh     = 1.02
	PegRangePct = 1.0
)

// wrappedName matches a name that says the coin is wrapped, bridged or
// staked.
var wrappedName = regexp.MustCompile(`(?i)\b(wrapped|bridged|staked)\b|\((wormhole|portal|allbridge|sollet)\)`)

// DropRule is the rule, step by step, as sentences.
var DropRule = []string{
	"Start from CoinGecko's Solana Ecosystem category, largest market value first, on 5 Dec 2026.",
	"Leave out stablecoins: CoinGecko's Stablecoins and Yield-Bearing Stablecoin categories, a symbol with USD in it, or a price from $0.98 to $1.02 with a 24-hour high and low within 1% of each other.",
	// copy-lint-ignore: the watch-set rule, frozen word for word on 5 Dec and published
	"Leave out wrapped, bridged and staked coins: CoinGecko's Wrapped-Tokens, Bridged-Tokens, Tokenized BTC and Liquid Staking Tokens categories, a symbol ending in BTC, or a name that says wrapped, bridged or staked (or Wormhole, Portal, Allbridge or Sollet in brackets).",
	"Leave out tokenized stocks, funds, bonds and metals: CoinGecko's Tokenized Assets and Tokenized Stocks categories.",
	"Keep only coins that started on Solana: CoinGecko's coin list gives a Solana token address and lists Solana first among the coin's chains. SOL itself is native to Solana and is kept, with wrapped SOL's address standing for it in Solana's pools; its call is made against BTC.",
	"Keep only coins that trade on Solana: at least $50,000 in their Solana pools.",
	"Take the rest in order until 60 are kept, reading CoinGecko's next 250 only if the first 250 run out.",
}

// Market is one coin of a /coins/markets answer.
type Market struct {
	Position      int // place in the answer, from 1
	ID            string
	Symbol        string
	Name          string
	PriceUSD      *float64
	MarketCapUSD  *float64
	MarketCapRank *int
	High24h       *float64
	Low24h        *float64
}

// Coin is one coin of the frozen list.
type Coin struct {
	Rank          int      `json:"rank"`
	CoinID        string   `json:"coin_id"`
	Symbol        string   `json:"symbol"`
	Name          string   `json:"name"`
	Mint          string   `json:"mint"`
	MarketCapUSD  float64  `json:"market_cap_usd"`
	MarketCapRank *int     `json:"market_cap_rank"`
	PriceUSD      *float64 `json:"price_usd"`
	PoolUSD       float64  `json:"solana_pools_usd"`
}

// Dropped is a coin the rule left out, and why.
type Dropped struct {
	Position     int      `json:"position"`
	CoinID       string   `json:"coin_id"`
	Symbol       string   `json:"symbol"`
	Name         string   `json:"name"`
	MarketCapUSD *float64 `json:"market_cap_usd"`
	Reason       string   `json:"reason"`
}

func number(raw json.RawMessage) *float64 {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return &f
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return &f
		}
	}
	return nil
}

// ParseMarkets reads a /coins/markets answer, in its order.
func ParseMarkets(body []byte) ([]Market, error) {
	var rows []struct {
		ID            string          `json:"id"`
		Symbol        string          `json:"symbol"`
		Name          string          `json:"name"`
		Price         json.RawMessage `json:"current_price"`
		MarketCap     json.RawMessage `json:"market_cap"`
		MarketCapRank *int            `json:"market_cap_rank"`
		High          json.RawMessage `json:"high_24h"`
		Low           json.RawMessage `json:"low_24h"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("CoinGecko's markets answer could not be read: %w", err)
	}
	out := make([]Market, 0, len(rows))
	for i, r := range rows {
		if r.ID == "" {
			continue
		}
		out = append(out, Market{Position: i + 1, ID: r.ID, Symbol: r.Symbol, Name: r.Name, PriceUSD: number(r.Price),
			MarketCapUSD: number(r.MarketCap), MarketCapRank: r.MarketCapRank, High24h: number(r.High), Low24h: number(r.Low)})
	}
	return out, nil
}

// IDs are the coin ids of a /coins/markets answer (a drop category).
func IDs(body []byte) (map[string]bool, error) {
	ms, err := ParseMarkets(body)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ms))
	for _, m := range ms {
		out[m.ID] = true
	}
	return out, nil
}

// base58 is a Solana address's shape.
var base58 = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)

// Home is a coin's Solana token address and the chain CoinGecko lists first
// among its platforms.
type Home struct {
	Mint  string
	First string
}

// ParseHomes reads /coins/list?include_platform=true: for each coin with a
// Solana token address, that address and the first platform listed. The
// answer is read in order, since the first platform is its home chain.
func ParseHomes(body []byte) (map[string]Home, error) {
	var rows []struct {
		ID        string          `json:"id"`
		Platforms json.RawMessage `json:"platforms"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("CoinGecko's coin list could not be read: %w", err)
	}
	out := map[string]Home{}
	for _, r := range rows {
		keys, vals, err := orderedStrings(r.Platforms)
		if err != nil {
			continue
		}
		h := Home{}
		for i, k := range keys {
			v := strings.TrimSpace(vals[i])
			if v == "" {
				continue // a platform with no address is not a chain the coin lives on
			}
			if h.First == "" {
				h.First = k
			}
			if k == "solana" && base58.MatchString(v) {
				h.Mint = v
			}
		}
		if h.Mint != "" {
			out[r.ID] = h
		}
	}
	// SOL is native to Solana and has no token address of its own: wrapped
	// SOL's address stands for it in Solana's pools.
	out[SOLCoin] = Home{Mint: WSOL, First: "solana"}
	return out, nil
}

// SOLCoin is SOL's CoinGecko id.
const SOLCoin = "solana"

// orderedStrings reads a JSON object of strings in its order.
func orderedStrings(raw json.RawMessage) (keys, vals []string, err error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, fmt.Errorf("not an object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		s, _ := v.(string)
		keys, vals = append(keys, fmt.Sprint(kt)), append(vals, s)
	}
	return keys, vals, nil
}

// ParsePools reads a tokens/multi answer: each address's money in its
// Solana pools (total_reserve_in_usd). An address CoinGecko leaves out has
// no pools it knows of.
func ParsePools(body []byte, asked []string) (map[string]float64, error) {
	var b struct {
		Data []struct {
			Attributes struct {
				Address string          `json:"address"`
				Reserve json.RawMessage `json:"total_reserve_in_usd"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, fmt.Errorf("CoinGecko's onchain tokens answer could not be read: %w", err)
	}
	out := map[string]float64{}
	for _, a := range asked {
		out[a] = 0
	}
	for _, d := range b.Data {
		if v := number(d.Attributes.Reserve); v != nil {
			out[d.Attributes.Address] = *v
		}
	}
	return out, nil
}

// pegged says whether a coin sits in the pegged price band.
func pegged(m Market) bool {
	if m.PriceUSD == nil || *m.PriceUSD < PegLow || *m.PriceUSD > PegHigh {
		return false
	}
	if m.High24h == nil || m.Low24h == nil || *m.Low24h <= 0 {
		return false
	}
	return (*m.High24h / *m.Low24h - 1)*100 <= PegRangePct
}

// Select applies the rule: markets is the solana-ecosystem answer, homes
// the Solana addresses and home chains by coin id, cats each drop
// category's coin ids and pools the money in each mint's Solana pools. It
// keeps the first Size coins by market value and lists every coin above the
// last one kept that it left out. When a coin that passes every other step
// has no pool number yet, it stops and returns, in need, that mint and the
// next candidates' (up to 30), for the caller to read and call again.
func Select(markets []Market, homes map[string]Home, cats map[string]map[string]bool, pools map[string]float64) (kept []Coin, dropped []Dropped, need []string) {
	ms := append([]Market(nil), markets...)
	sort.SliceStable(ms, func(i, j int) bool { return capOf(ms[i]) > capOf(ms[j]) })
	seenMint := map[string]string{}
	for i, m := range ms {
		if len(kept) == Size {
			break
		}
		drop := func(reason string) {
			dropped = append(dropped, Dropped{Position: m.Position, CoinID: m.ID, Symbol: strings.ToUpper(m.Symbol), Name: m.Name,
				MarketCapUSD: m.MarketCapUSD, Reason: reason})
		}
		reason := Reason(m, homes, cats)
		if reason != "" {
			drop(reason)
			continue
		}
		mint := homes[m.ID].Mint
		if other, dup := seenMint[mint]; dup {
			drop("the same Solana token address as " + other + ", higher in the list")
			continue
		}
		money, ok := pools[mint]
		if !ok {
			need = append(need, mint)
			for _, n := range ms[i+1:] {
				if len(need) == 30 {
					break
				}
				if Reason(n, homes, cats) == "" {
					if _, have := pools[homes[n.ID].Mint]; !have {
						need = append(need, homes[n.ID].Mint)
					}
				}
			}
			return kept, dropped, need
		}
		if money < MinPoolUSD {
			drop(fmt.Sprintf("too little trading on Solana: $%s in its Solana pools, under $50,000", commas(money)))
			continue
		}
		seenMint[mint] = m.ID
		kept = append(kept, Coin{Rank: len(kept) + 1, CoinID: m.ID, Symbol: strings.ToUpper(m.Symbol), Name: m.Name, Mint: mint,
			MarketCapUSD: *m.MarketCapUSD, MarketCapRank: m.MarketCapRank, PriceUSD: m.PriceUSD, PoolUSD: money})
	}
	return kept, dropped, nil
}

// Reason is why the rule leaves a coin out before its pools are read, or
// "" when it may be kept.
func Reason(m Market, homes map[string]Home, cats map[string]map[string]bool) string {
	if m.MarketCapUSD == nil || *m.MarketCapUSD <= 0 {
		return "CoinGecko gives it no market value"
	}
	for _, c := range DropCategories {
		if cats[c.ID][m.ID] {
			return c.Reason
		}
	}
	sym := strings.ToUpper(m.Symbol)
	switch {
	case pegged(m):
		return fmt.Sprintf("a stablecoin by its price: $%.4f, with a 24-hour high and low within 1%% of each other", *m.PriceUSD)
	case strings.Contains(sym, "USD"):
		return "a dollar token: its symbol has USD in it"
	case strings.HasSuffix(sym, "BTC"):
		return "bitcoin in another form: its symbol ends in BTC"
	case wrappedName.MatchString(m.Name):
		return "its name says it is wrapped, bridged or staked"
	}
	h, ok := homes[m.ID]
	if !ok {
		return "no Solana token address in CoinGecko's coin list"
	}
	if h.First != "solana" {
		return "it started on another chain (CoinGecko lists " + h.First + " first), so its Solana token is a bridged copy"
	}
	return ""
}

// commas writes whole dollars with thousands commas.
func commas(v float64) string {
	s := strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	n := len(s)
	if n <= 3 {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func capOf(m Market) float64 {
	if m.MarketCapUSD == nil {
		return -1
	}
	return *m.MarketCapUSD
}

// RanksOf are the ranks a day's batch covers: day 1 is 1 to 20, day 3 is
// 41 to 60, and the round starts again on day 4, so every coin has a new
// note every Batches days, PerBatch coins a day.
func RanksOf(day int) (from, to int) {
	d := (day-1)%Batches + 1
	return (d-1)*PerBatch + 1, d * PerBatch
}
