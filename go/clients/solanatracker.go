package clients

import (
	"context"
	"fmt"
	"net/url"
)

// SolanaTracker is the Data API at data.solanatracker.io (x-api-key header).
// Each call counts as one request in the monthly quota of the plan. Advanced allows 200,000.
// At the quota, the vendor answers 429 and sells no extra credits.
// Thus the client counts requests and refuses them past the cap (DefaultCaps).
// The desk reads /lighthouse for the mood row.
// It reads /stats for the unique buyers and sellers of tokens that the stream does not cover.
// Raw replies stay on the operator's machine.
type SolanaTracker struct {
	base string
	key  string
	vx   *vendorCaller
}

const SolanaTrackerBase = "https://data.solanatracker.io"

// SolanaTrackerKeyFromEnv reads SOLANATRACKER_API_KEY_FILE, then SOLANATRACKER_API_KEY.
func SolanaTrackerKeyFromEnv() string { return secret("SOLANATRACKER_API_KEY") }

// stTokensMultiPerToken is the request count of /tokens/multi for each token.
// It is not known if the vendor counts one request or one for each token.
// The client counts one for each token, which is the safe value.
// The desk does not use this route.
const stTokensMultiPerToken = 1

func (s *SolanaTracker) headers() map[string]string {
	if s.key == "" {
		return nil
	}
	return map[string]string{"x-api-key": s.key}
}

func (s *SolanaTracker) get(ctx context.Context, endpoint, path string, out any) (*Resp, error) {
	if s.vx == nil {
		return nil, fmt.Errorf("solanatracker: client not configured")
	}
	return getJSONVia(ctx, nil, s.vx, endpoint, 1, s.base+path, s.headers(), out)
}

// STChange is a total with its change from the previous window, in percent.
type STChange struct {
	Total     float64 `json:"total"`
	ChangePct float64 `json:"changePct"`
}

// STLighthouseWindow is one window (5m, 1h, 6h, 24h) of the stats of a market.
type STLighthouseWindow struct {
	Volume struct {
		Buys      float64 `json:"buys"`
		Sells     float64 `json:"sells"`
		Total     float64 `json:"total"`
		ChangePct float64 `json:"changePct"`
	} `json:"volume"`
	Transactions struct {
		Buys      int64   `json:"buys"`
		Sells     int64   `json:"sells"`
		Total     int64   `json:"total"`
		ChangePct float64 `json:"changePct"`
	} `json:"transactions"`
	Wallets       STChange `json:"wallets"`
	TokensCreated STChange `json:"tokensCreated"`
	Migrations    STChange `json:"migrations"`
}

// STMarket is one /lighthouse market (pumpfun, pumpfun-amm, meteora-curve,
// raydium-launchpad, ...) with its windows.
type STMarket struct {
	Market string                        `json:"market"`
	Label  string                        `json:"label"`
	URL    string                        `json:"url"`
	Stats  map[string]STLighthouseWindow `json:"stats"`
}

// Lighthouse reads the stats of the full market (one request).
func (s *SolanaTracker) Lighthouse(ctx context.Context) ([]STMarket, *Resp, error) {
	var out []STMarket
	r, err := s.get(ctx, "lighthouse", "/lighthouse", &out)
	return out, r, err
}

// MemeMarkets are the markets whose 1-hour volume the mood row adds.
var MemeMarkets = []string{"pumpfun", "pumpfun-amm", "meteora-curve", "raydium-launchpad"}

// MarketVolume1h adds stats.1h.volume.total for markets.
// The second value is the number of these markets in the reply.
func MarketVolume1h(ms []STMarket, markets []string) (float64, int) {
	want := map[string]bool{}
	for _, m := range markets {
		want[m] = true
	}
	sum, n := 0.0, 0
	for _, m := range ms {
		if !want[m.Market] {
			continue
		}
		if w, ok := m.Stats["1h"]; ok {
			sum += w.Volume.Total
			n++
		}
	}
	return sum, n
}

// STWindow is one window of /stats/{token}.
// Buyers and Sellers count the unique wallets on each side.
type STWindow struct {
	Buyers                int64   `json:"buyers"`
	Sellers               int64   `json:"sellers"`
	Buys                  int64   `json:"buys"`
	Sells                 int64   `json:"sells"`
	Transactions          int64   `json:"transactions"`
	Wallets               int64   `json:"wallets"`
	Price                 float64 `json:"price"`
	PriceChangePercentage float64 `json:"priceChangePercentage"`
	Volume                struct {
		Buys  float64 `json:"buys"`
		Sells float64 `json:"sells"`
		Total float64 `json:"total"`
	} `json:"volume"`
}

// Stats reads the windows of a token in one request.
// The windows are 1m, 5m, 15m, 30m, 1h, 2h to 6h, 12h and 24h. The map key is the window.
func (s *SolanaTracker) Stats(ctx context.Context, token string) (map[string]STWindow, *Resp, error) {
	out := map[string]STWindow{}
	r, err := s.get(ctx, "stats", "/stats/"+url.PathEscape(token), &out)
	return out, r, err
}

// STHolderPoint is one point of a holders chart (unix seconds).
type STHolderPoint struct {
	Time    int64 `json:"time"`
	Holders int64 `json:"holders"`
}

// HoldersChart reads the holder count of a token over time, up to 1,000 points.
func (s *SolanaTracker) HoldersChart(ctx context.Context, token string) ([]STHolderPoint, *Resp, error) {
	var out struct {
		Holders []STHolderPoint `json:"holders"`
	}
	r, err := s.get(ctx, "holders/chart", "/holders/chart/"+url.PathEscape(token), &out)
	return out.Holders, r, err
}

// STPool is one pool of a /tokens/multi token.
type STPool struct {
	PoolID      string  `json:"poolId"`
	Market      string  `json:"market"`
	QuoteToken  string  `json:"quoteToken"`
	Decimals    int     `json:"decimals"`
	TokenSupply float64 `json:"tokenSupply"`
	LPBurn      float64 `json:"lpBurn"`
	CreatedAt   int64   `json:"createdAt"`
	LastUpdated int64   `json:"lastUpdated"`
	Deployer    *string `json:"deployer"`
	Liquidity   struct {
		Quote float64 `json:"quote"`
		USD   float64 `json:"usd"`
	} `json:"liquidity"`
	Price struct {
		Quote float64 `json:"quote"`
		USD   float64 `json:"usd"`
	} `json:"price"`
	MarketCap struct {
		Quote float64 `json:"quote"`
		USD   float64 `json:"usd"`
	} `json:"marketCap"`
	Security struct {
		FreezeAuthority *string `json:"freezeAuthority"`
		MintAuthority   *string `json:"mintAuthority"`
	} `json:"security"`
	Txns struct {
		Buys      int64   `json:"buys"`
		Sells     int64   `json:"sells"`
		Total     int64   `json:"total"`
		Volume    float64 `json:"volume"`
		Volume24h float64 `json:"volume24h"`
	} `json:"txns"`
}

// STHolderGroup is a group of wallets, for example snipers or insiders, with their share.
type STHolderGroup struct {
	Count           int64   `json:"count"`
	TotalBalance    float64 `json:"totalBalance"`
	TotalPercentage float64 `json:"totalPercentage"`
}

// STToken is one token of /tokens/multi.
type STToken struct {
	Token struct {
		Mint        string `json:"mint"`
		Name        string `json:"name"`
		Symbol      string `json:"symbol"`
		Decimals    int    `json:"decimals"`
		URI         string `json:"uri"`
		Description string `json:"description"`
	} `json:"token"`
	Pools   []STPool `json:"pools"`
	Holders int64    `json:"holders"`
	Buys    int64    `json:"buys"`
	Sells   int64    `json:"sells"`
	Txns    int64    `json:"txns"`
	Events  map[string]struct {
		PriceChangePercentage float64 `json:"priceChangePercentage"`
	} `json:"events"`
	Risk struct {
		Score           float64 `json:"score"`
		Rugged          bool    `json:"rugged"`
		Top10           float64 `json:"top10"`
		JupiterVerified bool    `json:"jupiterVerified"`
		Dev             struct {
			Amount     float64 `json:"amount"`
			Percentage float64 `json:"percentage"`
		} `json:"dev"`
		Snipers  STHolderGroup `json:"snipers"`
		Insiders STHolderGroup `json:"insiders"`
	} `json:"risk"`
}

// STMultiMax is the maximum number of tokens in one /tokens/multi call.
const STMultiMax = 20

// TokensMulti reads up to 20 tokens in one POST. The map key is the mint.
// It counts one request for each token (see stTokensMultiPerToken).
func (s *SolanaTracker) TokensMulti(ctx context.Context, tokens []string) (map[string]STToken, *Resp, error) {
	if len(tokens) == 0 {
		return map[string]STToken{}, nil, nil
	}
	if len(tokens) > STMultiMax {
		return nil, nil, fmt.Errorf("solanatracker: at most %d tokens per call, got %d", STMultiMax, len(tokens))
	}
	if s.vx == nil {
		return nil, nil, fmt.Errorf("solanatracker: client not configured")
	}
	var out struct {
		Tokens map[string]STToken `json:"tokens"`
	}
	r, err := postJSONVia(ctx, s.vx, "tokens/multi", float64(len(tokens)*stTokensMultiPerToken), s.base+"/tokens/multi", s.headers(),
		map[string]any{"tokens": tokens}, &out)
	if err != nil {
		return nil, r, err
	}
	if out.Tokens == nil {
		out.Tokens = map[string]STToken{}
	}
	return out.Tokens, r, nil
}
