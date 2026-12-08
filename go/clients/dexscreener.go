package clients

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// DexScreener needs no key.
// A client from NewClients uses the research Client, with the memo and snapshots.
// A client from NewVendors uses the gated transport.
// Profiles and boosts use the 60 a minute bucket.
// Tokens, pairs and search use the 300 a minute bucket.
type DexScreener struct {
	c    *Client
	base string
	slow *vendorCaller
	fast *vendorCaller
}

func (d *DexScreener) root() string {
	if d.base != "" {
		return d.base
	}
	return "https://api.dexscreener.com"
}

type DSProfile struct {
	URL          string  `json:"url"`
	ChainID      string  `json:"chainId"`
	TokenAddress string  `json:"tokenAddress"`
	Description  string  `json:"description"`
	Amount       float64 `json:"amount"`
	TotalAmount  float64 `json:"totalAmount"` // boosts only
	CTO          bool    `json:"cto"`         // profiles: a community takeover
	Links        []struct {
		Type  string `json:"type"`
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"links"`
}

type DSPair struct {
	ChainID     string `json:"chainId"`
	DexID       string `json:"dexId"`
	URL         string `json:"url"`
	PairAddress string `json:"pairAddress"`
	BaseToken   struct {
		Address string `json:"address"`
		Name    string `json:"name"`
		Symbol  string `json:"symbol"`
	} `json:"baseToken"`
	QuoteToken struct {
		Address string `json:"address"`
		Symbol  string `json:"symbol"`
	} `json:"quoteToken"`
	PriceUsd  string `json:"priceUsd"`
	Liquidity struct {
		Usd float64 `json:"usd"`
	} `json:"liquidity"`
	Volume struct {
		H24 float64 `json:"h24"`
	} `json:"volume"`
	FDV           float64 `json:"fdv"`
	MarketCap     float64 `json:"marketCap"`
	PairCreatedAt int64   `json:"pairCreatedAt"`
	Info          *struct {
		Websites []struct {
			URL string `json:"url"`
		} `json:"websites"`
		Socials []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"socials"`
	} `json:"info"`
}

func (d *DexScreener) ProfilesLatest(ctx context.Context) ([]DSProfile, *Resp, error) {
	var out []DSProfile
	r, err := getJSONVia(ctx, d.c, d.slow, "token-profiles/latest", 0, d.root()+"/token-profiles/latest/v1", nil, &out)
	return out, r, err
}

func (d *DexScreener) BoostsTop(ctx context.Context) ([]DSProfile, *Resp, error) {
	var out []DSProfile
	r, err := getJSONVia(ctx, d.c, d.slow, "token-boosts/top", 0, d.root()+"/token-boosts/top/v1", nil, &out)
	return out, r, err
}

// TokenPairs returns the pairs for one token on a chain, best liquidity first.
func (d *DexScreener) TokenPairs(ctx context.Context, chain, address string) ([]DSPair, *Resp, error) {
	var out []DSPair
	u := fmt.Sprintf("%s/tokens/v1/%s/%s", d.root(), strings.ToLower(chain), address)
	r, err := getJSONVia(ctx, d.c, d.fast, "tokens/v1", 0, u, nil, &out)
	if err != nil {
		return nil, r, err
	}
	best := 0
	for i := range out {
		if out[i].Liquidity.Usd > out[best].Liquidity.Usd {
			best = i
		}
	}
	if len(out) > 1 {
		out[0], out[best] = out[best], out[0]
	}
	return out, r, nil
}

// Search returns the pairs that the DexScreener search finds for a query, on all chains.
// The query is a symbol, a name or an address.
func (d *DexScreener) Search(ctx context.Context, query string) ([]DSPair, *Resp, error) {
	var out struct {
		Pairs []DSPair `json:"pairs"`
	}
	u := d.root() + "/latest/dex/search?q=" + url.QueryEscape(query)
	r, err := getJSONVia(ctx, d.c, d.fast, "latest/dex/search", 0, u, nil, &out)
	return out.Pairs, r, err
}

// TokensPairs returns the pairs of up to 30 tokens on one chain in one call.
// The map key is the token address as given.
// The map does not have tokens with no pair.
func (d *DexScreener) TokensPairs(ctx context.Context, chain string, addresses []string) (map[string][]DSPair, *Resp, error) {
	if len(addresses) > 30 {
		return nil, nil, fmt.Errorf("dexscreener: at most 30 tokens per call, got %d", len(addresses))
	}
	var out []DSPair
	u := fmt.Sprintf("%s/tokens/v1/%s/%s", d.root(), strings.ToLower(chain), strings.Join(addresses, ","))
	r, err := getJSONVia(ctx, d.c, d.fast, "tokens/v1", 0, u, nil, &out)
	if err != nil {
		return nil, r, err
	}
	asked := map[string]string{}
	for _, a := range addresses {
		asked[strings.ToLower(a)] = a
	}
	res := map[string][]DSPair{}
	for _, p := range out {
		if a, ok := asked[strings.ToLower(p.BaseToken.Address)]; ok {
			res[a] = append(res[a], p)
		} else if a, ok := asked[strings.ToLower(p.QuoteToken.Address)]; ok {
			res[a] = append(res[a], p)
		}
	}
	return res, r, nil
}

// BoostsLatest reads the 30 latest boosts on all chains (/token-boosts/latest/v1).
// The caller keeps only chainId solana. The reply has no time.
func (d *DexScreener) BoostsLatest(ctx context.Context) ([]DSProfile, *Resp, error) {
	var out []DSProfile
	r, err := getJSONVia(Fresh(ctx), d.c, d.slow, "token-boosts/latest", 0, d.root()+"/token-boosts/latest/v1", nil, &out)
	return out, r, err
}

// DSMarketPair is a tokens/v1 pair with all fields that the desk market and attention groups read.
// A number is nil when the reply does not have it, for example the liquidity of a curve pair.
// Volumes and counts are for the pair.
type DSMarketPair struct {
	ChainID     string   `json:"chainId"`
	DexID       string   `json:"dexId"`
	URL         string   `json:"url"`
	PairAddress string   `json:"pairAddress"`
	Labels      []string `json:"labels"`
	BaseToken   struct {
		Address string `json:"address"`
		Name    string `json:"name"`
		Symbol  string `json:"symbol"`
	} `json:"baseToken"`
	QuoteToken struct {
		Address string `json:"address"`
		Name    string `json:"name"`
		Symbol  string `json:"symbol"`
	} `json:"quoteToken"`
	PriceUsd    string `json:"priceUsd"`    // a decimal string
	PriceNative string `json:"priceNative"` // in the quote token
	Liquidity   *struct {
		USD   *float64 `json:"usd"`
		Base  *float64 `json:"base"`
		Quote *float64 `json:"quote"`
	} `json:"liquidity"`
	Volume      map[string]*float64 `json:"volume"`      // m5, h1, h6, h24
	PriceChange map[string]*float64 `json:"priceChange"` // percent
	Txns        map[string]struct {
		Buys  int64 `json:"buys"`
		Sells int64 `json:"sells"`
	} `json:"txns"`
	FDV           *float64 `json:"fdv"`
	MarketCap     *float64 `json:"marketCap"`
	PairCreatedAt int64    `json:"pairCreatedAt"` // unix ms
	Info          *struct {
		ImageURL string `json:"imageUrl"`
		Websites []struct {
			Label string `json:"label"`
			URL   string `json:"url"`
		} `json:"websites"`
		Socials []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"socials"`
	} `json:"info"`
	Boosts *struct {
		Active int `json:"active"`
	} `json:"boosts"`
}

// HasProfile is dex_profile: the pair has an info block.
func (p *DSMarketPair) HasProfile() bool { return p.Info != nil }

// BoostsActive is dex_boosts_active.
// A missing value means 0, because the reply lists boosts only when they exist.
func (p *DSMarketPair) BoostsActive() int {
	if p.Boosts == nil {
		return 0
	}
	return p.Boosts.Active
}

// QuotedInSOL reports if the quote token is wrapped SOL.
// Only then are priceNative and liquidity.quote values in SOL.
func (p *DSMarketPair) QuotedInSOL() bool { return p.QuoteToken.Address == SOLMint }

// DexScreenerBatchMax is the maximum number of addresses in one tokens/v1 call.
const DexScreenerBatchMax = 30

// TokensMarket reads up to 30 tokens on one chain in one tokens/v1 call.
// It groups the pairs by the requested address of their base token.
// The result does not have tokens with no pair.
func (d *DexScreener) TokensMarket(ctx context.Context, chain string, addresses []string) (map[string][]DSMarketPair, *Resp, error) {
	if len(addresses) == 0 {
		return map[string][]DSMarketPair{}, nil, nil
	}
	if len(addresses) > DexScreenerBatchMax {
		return nil, nil, fmt.Errorf("dexscreener: at most %d tokens per call, got %d", DexScreenerBatchMax, len(addresses))
	}
	var out []DSMarketPair
	u := fmt.Sprintf("%s/tokens/v1/%s/%s", d.root(), strings.ToLower(chain), strings.Join(addresses, ","))
	r, err := getJSONVia(Fresh(ctx), d.c, d.fast, "tokens/v1", 0, u, nil, &out)
	if err != nil {
		return nil, r, err
	}
	asked := make(map[string]string, len(addresses))
	for _, a := range addresses {
		asked[a] = a
	}
	res := map[string][]DSMarketPair{}
	for _, p := range out {
		if a, ok := asked[p.BaseToken.Address]; ok {
			res[a] = append(res[a], p)
		}
	}
	return res, r, nil
}

// BestSOLPair returns the pair with the highest liquidity.usd of the pairs quoted in wrapped SOL.
// It returns nil when there is no such pair.
func BestSOLPair(pairs []DSMarketPair) *DSMarketPair {
	var best *DSMarketPair
	bestUSD := -1.0
	for i := range pairs {
		p := &pairs[i]
		if !p.QuotedInSOL() {
			continue
		}
		usd := 0.0
		if p.Liquidity != nil && p.Liquidity.USD != nil {
			usd = *p.Liquidity.USD
		}
		if usd > bestUSD {
			best, bestUSD = p, usd
		}
	}
	return best
}
