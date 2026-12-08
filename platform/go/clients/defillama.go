package clients

import (
	"context"
	"net/url"
)

type DefiLlama struct {
	c    *Client
	base string
}

func (l *DefiLlama) root() string {
	if l.base != "" {
		return l.base
	}
	return "https://api.llama.fi"
}

type LlamaProtocol struct {
	Name     string   `json:"name"`
	Slug     string   `json:"slug"`
	URL      string   `json:"url"`
	Twitter  string   `json:"twitter"`
	Chains   []string `json:"chains"`
	TVL      float64  `json:"tvl"`
	ListedAt int64    `json:"listedAt"`
	Category string   `json:"category"`
	Change1d *float64 `json:"change_1d"`
	Change7d *float64 `json:"change_7d"`
	Github   []string `json:"github"`
	Symbol   string   `json:"symbol"`
	GeckoID  string   `json:"gecko_id"`
	// Address is the token: "solana:<mint>", "<chain>:<address>" or a plain EVM address.
	// It is null for protocols with no token.
	Address *string  `json:"address"`
	Mcap    *float64 `json:"mcap"`
}

type LlamaFees struct {
	Total24h *float64 `json:"total24h"`
	Total7d  *float64 `json:"total7d"`
	Total30d *float64 `json:"total30d"`
}

func (l *DefiLlama) Protocols(ctx context.Context) ([]LlamaProtocol, *Resp, error) {
	var out []LlamaProtocol
	r, err := l.c.GetJSON(ctx, l.root()+"/protocols", nil, &out)
	return out, r, err
}

func (l *DefiLlama) Fees(ctx context.Context, slug string) (*LlamaFees, *Resp, error) {
	var out LlamaFees
	r, err := l.c.GetJSON(ctx, l.root()+"/summary/fees/"+url.PathEscape(slug)+"?dataType=dailyFees", nil, &out)
	return &out, r, err
}

// TVLBySlug gets the protocol list one time for each run and finds the slug in it.
func (l *DefiLlama) TVLBySlug(ctx context.Context, slug string) (*LlamaProtocol, *Resp, error) {
	all, r, err := l.Protocols(ctx)
	if err != nil {
		return nil, r, err
	}
	for i := range all {
		if all[i].Slug == slug {
			return &all[i], r, nil
		}
	}
	return nil, r, nil
}

// LlamaFeeProtocol holds the fees of one protocol from the fees overview.
// The periods are the last 7 days, the 7 days before, the last 30 days and the 30 days before.
type LlamaFeeProtocol struct {
	Name         string   `json:"name"`
	DisplayName  string   `json:"displayName"`
	Slug         string   `json:"slug"`
	Category     string   `json:"category"`
	ProtocolType string   `json:"protocolType"`
	Chains       []string `json:"chains"`
	Total24h     *float64 `json:"total24h"`
	Total7d      *float64 `json:"total7d"`
	Prior7d      *float64 `json:"total14dto7d"`
	Total30d     *float64 `json:"total30d"`
	Prior30d     *float64 `json:"total60dto30d"`
	Parent       string   `json:"parentProtocol"`
}

// FeesOverview returns the fees of all protocols in one call (approximately 5 MB).
func (l *DefiLlama) FeesOverview(ctx context.Context) ([]LlamaFeeProtocol, *Resp, error) {
	var out struct {
		Protocols []LlamaFeeProtocol `json:"protocols"`
	}
	r, err := l.c.GetJSON(ctx, l.root()+"/overview/fees?excludeTotalDataChart=true&excludeTotalDataChartBreakdown=true", nil, &out)
	return out.Protocols, r, err
}
