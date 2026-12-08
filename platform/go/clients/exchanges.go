package clients

import (
	"context"
	"sort"
	"strings"
)

// Exchanges reads the spot markets of three large exchanges, with one public call each and no key.
// The result maps each listed base asset to its quote assets.
type Exchanges struct {
	c    *Client
	base string
}

func (e *Exchanges) root(live string) string {
	if e.base != "" {
		return e.base
	}
	return live
}

// Listing is the spot market of one exchange.
// It maps each tradable base asset to its quote assets, in upper case and sorted.
type Listing map[string][]string

func (l Listing) add(base, quote string) {
	base, quote = strings.ToUpper(strings.TrimSpace(base)), strings.ToUpper(strings.TrimSpace(quote))
	if base == "" || quote == "" {
		return
	}
	for _, q := range l[base] {
		if q == quote {
			return
		}
	}
	l[base] = append(l[base], quote)
	sort.Strings(l[base])
}

// Binance lists all spot symbols that are trading.
func (e *Exchanges) Binance(ctx context.Context) (Listing, *Resp, error) {
	var out struct {
		Symbols []struct {
			Status     string `json:"status"`
			BaseAsset  string `json:"baseAsset"`
			QuoteAsset string `json:"quoteAsset"`
		} `json:"symbols"`
	}
	r, err := e.c.GetJSON(ctx, e.root("https://api.binance.com")+"/api/v3/exchangeInfo?permissions=SPOT&symbolStatus=TRADING", nil, &out)
	if err != nil {
		return nil, r, err
	}
	l := Listing{}
	for _, s := range out.Symbols {
		if s.Status == "TRADING" {
			l.add(s.BaseAsset, s.QuoteAsset)
		}
	}
	return l, r, nil
}

// Coinbase lists all products that are online and not disabled.
func (e *Exchanges) Coinbase(ctx context.Context) (Listing, *Resp, error) {
	var out []struct {
		Base     string `json:"base_currency"`
		Quote    string `json:"quote_currency"`
		Status   string `json:"status"`
		Disabled bool   `json:"trading_disabled"`
	}
	r, err := e.c.GetJSON(ctx, e.root("https://api.exchange.coinbase.com")+"/products", nil, &out)
	if err != nil {
		return nil, r, err
	}
	l := Listing{}
	for _, p := range out {
		if p.Status == "online" && !p.Disabled {
			l.add(p.Base, p.Quote)
		}
	}
	return l, r, nil
}

// OKX lists all live spot instruments.
func (e *Exchanges) OKX(ctx context.Context) (Listing, *Resp, error) {
	var out struct {
		Code string `json:"code"`
		Data []struct {
			Base  string `json:"baseCcy"`
			Quote string `json:"quoteCcy"`
			State string `json:"state"`
		} `json:"data"`
	}
	r, err := e.c.GetJSON(ctx, e.root("https://www.okx.com")+"/api/v5/public/instruments?instType=SPOT", nil, &out)
	if err != nil {
		return nil, r, err
	}
	l := Listing{}
	for _, d := range out.Data {
		if d.State == "live" {
			l.add(d.Base, d.Quote)
		}
	}
	return l, r, nil
}
