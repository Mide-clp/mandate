package tokenmeasures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
)

// Source is one stored answer a reading rests on, and where in it.
type Source struct {
	Hash     string `json:"hash"`
	Endpoint string `json:"endpoint"`
	Path     string `json:"path"`
}

// Reading is one measure read for one token. Value is set for numbers,
// Text for words; Reason, when set, says why it could not be read.
type Reading struct {
	Measure string    `json:"measure"`
	Value   *float64  `json:"value,omitempty"`
	Text    string    `json:"text,omitempty"`
	Unit    string    `json:"unit"`
	AsOf    time.Time `json:"as_of"`
	Sources []Source  `json:"sources"`
	Worked  string    `json:"worked,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

// OK reports whether the reading has a value.
func (r Reading) OK() bool { return r.Reason == "" && (r.Value != nil || r.Text != "") }

// Reader reads measures through a cg client (stored answers).
type Reader struct {
	CG  *cg.Client
	Now func() time.Time
}

func (r *Reader) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func unitOf(id string) string {
	m, _ := Find(id)
	return m.Unit
}

func num(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return f, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func val(id string, v float64, a cg.Answer, path string) Reading {
	return Reading{Measure: id, Value: &v, Unit: unitOf(id), AsOf: a.FetchedAt,
		Sources: []Source{{Hash: a.Hash, Endpoint: a.Endpoint, Path: path}}}
}

func missing(id, reason string) Reading {
	return Reading{Measure: id, Unit: unitOf(id), Reason: reason}
}

// notFound is a measure missing today, said as what is missing ("The share
// held by the token's creator could not be found today"), never as who
// failed to give it.
func notFound(id string) Reading {
	what := "this number"
	if m, ok := Find(id); ok && m.Label != "" {
		what = "the " + m.Label
	}
	return missing(id, strings.ToUpper(what[:1])+what[1:]+" could not be found today")
}

// authorityWord turns CoinGecko's authority field into none, live or unknown.
func authorityWord(raw json.RawMessage) string {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return "unknown"
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "no", "none", "null", "renounced", "disabled":
		return "none"
	case "", "unknown":
		return "unknown"
	}
	return "live"
}

// Info reads holders, top-10 share, creator share and the two authorities
// from one token info answer (1 call). The coin id is CoinGecko's, or "".
func (r *Reader) Info(ctx context.Context, network, address string) ([]Reading, string, error) {
	a, err := r.CG.Get(ctx, EPTokenInfo, "/api/v3/onchain/networks/"+network+"/tokens/"+address+"/info", nil)
	if err != nil {
		return nil, "", err
	}
	return ParseInfo(a)
}

// ParseInfo reads a token info answer.
func ParseInfo(a cg.Answer) ([]Reading, string, error) {
	var body struct {
		Data *struct {
			Attributes struct {
				CoinID          *string         `json:"coingecko_coin_id"`
				MintAuthority   json.RawMessage `json:"mint_authority"`
				FreezeAuthority json.RawMessage `json:"freeze_authority"`
				DevShare        json.RawMessage `json:"developer_holding_percentage"`
				Holders         *struct {
					Count        json.RawMessage            `json:"count"`
					Distribution map[string]json.RawMessage `json:"distribution_percentage"`
				} `json:"holders"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, "", fmt.Errorf("CoinGecko token info: unreadable answer")
	}
	if body.Data == nil {
		return nil, "", cg.ErrNoData
	}
	at := body.Data.Attributes
	coin := ""
	if at.CoinID != nil {
		coin = *at.CoinID
	}
	var out []Reading
	if h := at.Holders; h != nil {
		if v, ok := num(h.Count); ok {
			out = append(out, val(Holders, v, a, "data.attributes.holders.count"))
		} else {
			out = append(out, notFound(Holders))
		}
		if v, ok := num(h.Distribution["top_10"]); ok {
			out = append(out, val(Top10Share, v/100, a, "data.attributes.holders.distribution_percentage.top_10"))
		} else {
			out = append(out, notFound(Top10Share))
		}
	} else {
		out = append(out, notFound(Holders), notFound(Top10Share))
	}
	if v, ok := num(at.DevShare); ok {
		out = append(out, val(CreatorShare, v/100, a, "data.attributes.developer_holding_percentage"))
	} else {
		out = append(out, notFound(CreatorShare))
	}
	for _, w := range []struct {
		id   string
		raw  json.RawMessage
		path string
	}{{MintAuthority, at.MintAuthority, "data.attributes.mint_authority"}, {FreezeAuthority, at.FreezeAuthority, "data.attributes.freeze_authority"}} {
		out = append(out, Reading{Measure: w.id, Text: authorityWord(w.raw), Unit: UnitWord, AsOf: a.FetchedAt,
			Sources: []Source{{Hash: a.Hash, Endpoint: a.Endpoint, Path: w.path}}})
	}
	return out, coin, nil
}

// Token is what the pools say about one token now.
type Token struct {
	Address, Symbol, Name, CoinID string
	PoolMoney                     Reading
	FDVToMarketCap                Reading
	// TopPools are the token's largest pools' addresses, largest first.
	TopPools []string
	// TopPoolVolume24h is the largest pool's last-24-hour trading, when
	// the answer included it.
	TopPoolVolume24h *Reading
}

type tokenAttrs struct {
	Address   string                     `json:"address"`
	Name      string                     `json:"name"`
	Symbol    string                     `json:"symbol"`
	CoinID    *string                    `json:"coingecko_coin_id"`
	Reserve   json.RawMessage            `json:"total_reserve_in_usd"`
	FDV       json.RawMessage            `json:"fdv_usd"`
	MarketCap json.RawMessage            `json:"market_cap_usd"`
	Volume    map[string]json.RawMessage `json:"volume_usd"`
}

type tokenItem struct {
	Attributes    tokenAttrs `json:"attributes"`
	Relationships struct {
		TopPools struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"top_pools"`
	} `json:"relationships"`
}

type poolItem struct {
	ID         string `json:"id"`
	Attributes struct {
		Address string                     `json:"address"`
		Name    string                     `json:"name"`
		Reserve json.RawMessage            `json:"reserve_in_usd"`
		Volume  map[string]json.RawMessage `json:"volume_usd"`
	} `json:"attributes"`
}

func poolAddr(id string) string {
	if i := strings.IndexByte(id, '_'); i >= 0 {
		return id[i+1:]
	}
	return id
}

func tokenFrom(a cg.Answer, it tokenItem, base string, included []poolItem) Token {
	at := it.Attributes
	t := Token{Address: at.Address, Symbol: at.Symbol, Name: at.Name}
	if at.CoinID != nil {
		t.CoinID = *at.CoinID
	}
	if v, ok := num(at.Reserve); ok {
		t.PoolMoney = val(PoolMoney, v, a, base+".attributes.total_reserve_in_usd")
	} else {
		t.PoolMoney = notFound(PoolMoney)
	}
	fdv, ok1 := num(at.FDV)
	mc, ok2 := num(at.MarketCap)
	if ok1 && ok2 && mc > 0 {
		t.FDVToMarketCap = val(FDVToMarketCap, fdv/mc, a, base+".attributes.fdv_usd")
		t.FDVToMarketCap.Sources = append(t.FDVToMarketCap.Sources, Source{Hash: a.Hash, Endpoint: a.Endpoint, Path: base + ".attributes.market_cap_usd"})
		t.FDVToMarketCap.Worked = fmt.Sprintf("%.0f / %.0f", fdv, mc)
	} else {
		t.FDVToMarketCap = missing(FDVToMarketCap, "The pools give no market value for this token")
	}
	for _, p := range it.Relationships.TopPools.Data {
		t.TopPools = append(t.TopPools, poolAddr(p.ID))
	}
	if len(t.TopPools) > 0 {
		for i, p := range included {
			if poolAddr(p.ID) == t.TopPools[0] {
				if v, ok := num(p.Attributes.Volume["h24"]); ok {
					rd := val(VolumeVs30d, v, a, fmt.Sprintf("included[%d].attributes.volume_usd.h24", i))
					t.TopPoolVolume24h = &rd
				}
			}
		}
	}
	return t
}

// Token reads one token's pool money, value ratio and largest pools (1 call).
func (r *Reader) Token(ctx context.Context, network, address string) (Token, error) {
	a, err := r.CG.Get(ctx, EPToken, "/api/v3/onchain/networks/"+network+"/tokens/"+address, url.Values{"include": {"top_pools"}})
	if err != nil {
		return Token{}, err
	}
	return ParseToken(a)
}

// ParseToken reads a single-token answer.
func ParseToken(a cg.Answer) (Token, error) {
	var body struct {
		Data     *tokenItem `json:"data"`
		Included []poolItem `json:"included"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return Token{}, fmt.Errorf("CoinGecko token: unreadable answer")
	}
	if body.Data == nil {
		return Token{}, cg.ErrNoData
	}
	return tokenFrom(a, *body.Data, "data", body.Included), nil
}

// MaxMulti is the most addresses one multi call takes.
const MaxMulti = 30

// TokensMulti reads up to MaxMulti tokens in one call, keyed by address.
func (r *Reader) TokensMulti(ctx context.Context, network string, addresses []string) (map[string]Token, error) {
	if len(addresses) > MaxMulti {
		return nil, fmt.Errorf("at most %d addresses a call", MaxMulti)
	}
	s := append([]string(nil), addresses...)
	sort.Strings(s)
	a, err := r.CG.Get(ctx, EPTokensMulti, "/api/v3/onchain/networks/"+network+"/tokens/multi/"+strings.Join(s, ","), url.Values{"include": {"top_pools"}})
	if err != nil {
		return nil, err
	}
	return ParseTokensMulti(a)
}

// ParseTokensMulti reads a tokens/multi answer.
func ParseTokensMulti(a cg.Answer) (map[string]Token, error) {
	var body struct {
		Data     []tokenItem `json:"data"`
		Included []poolItem  `json:"included"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko tokens/multi: unreadable answer")
	}
	out := map[string]Token{}
	for i, it := range body.Data {
		t := tokenFrom(a, it, fmt.Sprintf("data[%d]", i), body.Included)
		out[t.Address] = t
	}
	return out, nil
}

// PoolReading is one pool's money now.
type PoolReading struct {
	Pool, Name string
	Money      Reading
	Volume24h  *Reading
}

// PoolsMulti reads up to MaxMulti pools' money in one call.
func (r *Reader) PoolsMulti(ctx context.Context, network string, pools []string) ([]PoolReading, error) {
	if len(pools) > MaxMulti {
		return nil, fmt.Errorf("at most %d addresses a call", MaxMulti)
	}
	s := append([]string(nil), pools...)
	sort.Strings(s)
	a, err := r.CG.Get(ctx, EPPoolsMulti, "/api/v3/onchain/networks/"+network+"/pools/multi/"+strings.Join(s, ","), nil)
	if err != nil {
		return nil, err
	}
	return ParsePoolsMulti(a)
}

// ParsePoolsMulti reads a pools/multi answer.
func ParsePoolsMulti(a cg.Answer) ([]PoolReading, error) {
	var body struct {
		Data []poolItem `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko pools/multi: unreadable answer")
	}
	var out []PoolReading
	for i, p := range body.Data {
		v, ok := num(p.Attributes.Reserve)
		if !ok {
			continue
		}
		pr := PoolReading{Pool: p.Attributes.Address, Name: p.Attributes.Name,
			Money: val(PoolMoney, v, a, fmt.Sprintf("data[%d].attributes.reserve_in_usd", i))}
		if pr.Pool == "" {
			pr.Pool = poolAddr(p.ID)
		}
		if vol, ok := num(p.Attributes.Volume["h24"]); ok {
			rd := val(VolumeVs30d, vol, a, fmt.Sprintf("data[%d].attributes.volume_usd.h24", i))
			pr.Volume24h = &rd
		}
		out = append(out, pr)
	}
	return out, nil
}

// HoldersChange reads the change in holders over days (7 or 30) from the
// holders chart (1 call).
func (r *Reader) HoldersChange(ctx context.Context, network, address string, days int) (Reading, error) {
	a, err := r.CG.Get(ctx, EPHoldersChart, "/api/v3/onchain/networks/"+network+"/tokens/"+address+"/holders_chart",
		url.Values{"days": {strconv.Itoa(days)}})
	if err != nil {
		return Reading{}, err
	}
	return ParseHoldersChange(a, days)
}

// ParseHoldersChange works the change out of a holders chart answer. The
// first point must lie within two days of the window's start.
func ParseHoldersChange(a cg.Answer, days int) (Reading, error) {
	id := HoldersChange7
	if days == 30 {
		id = HoldersChange30
	}
	var body struct {
		Data struct {
			Attributes struct {
				List [][2]json.RawMessage `json:"token_holders_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return Reading{}, fmt.Errorf("CoinGecko holders chart: unreadable answer")
	}
	l := body.Data.Attributes.List
	type pt struct {
		at time.Time
		n  float64
		i  int
	}
	var pts []pt
	for i, p := range l {
		var s string
		if json.Unmarshal(p[0], &s) != nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, s)
		n, ok := num(p[1])
		if err != nil || !ok {
			continue
		}
		pts = append(pts, pt{t, n, i})
	}
	if len(pts) < 2 {
		return missing(id, "CoinGecko's holders chart has too few points for this token"), nil
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].at.Before(pts[j].at) })
	first, last := pts[0], pts[len(pts)-1]
	span := last.at.Sub(first.at).Hours() / 24
	if span < float64(days)-2 || first.n <= 0 {
		return missing(id, fmt.Sprintf("CoinGecko's holders chart covers only %.0f days for this token", span)), nil
	}
	v := (last.n/first.n - 1) * 100
	rd := val(id, v, a, fmt.Sprintf("data.attributes.token_holders_list[%d][1]", last.i))
	rd.Sources = append(rd.Sources, Source{Hash: a.Hash, Endpoint: a.Endpoint, Path: fmt.Sprintf("data.attributes.token_holders_list[%d][1]", first.i)})
	rd.Worked = fmt.Sprintf("%.0f holders on %s against %.0f on %s", last.n, last.at.Format("2 Jan"), first.n, first.at.Format("2 Jan"))
	return rd, nil
}

// Candle is one day of a pool's trading, by the UTC day it opened.
type Candle struct {
	Day           time.Time
	Close, Volume float64
	Index         int
}

// TokenDays reads daily candles of the token in its largest pool, in US
// dollars (1 call): limit days back, newest first, the first being today's
// unfinished day. (The platform client refuses a token= parameter, so the
// token's own OHLCV endpoint is used rather than the pool's.)
func (r *Reader) TokenDays(ctx context.Context, network, address string, limit int) ([]Candle, cg.Answer, error) {
	a, err := r.CG.Get(ctx, EPTokenOHLCV, "/api/v3/onchain/networks/"+network+"/tokens/"+address+"/ohlcv/day",
		url.Values{"aggregate": {"1"}, "limit": {strconv.Itoa(limit)}})
	if err != nil {
		return nil, a, err
	}
	c, err := ParseCandles(a)
	return c, a, err
}

// ParseCandles reads an OHLCV answer, newest first.
func ParseCandles(a cg.Answer) ([]Candle, error) {
	var body struct {
		Data struct {
			Attributes struct {
				List [][]float64 `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, fmt.Errorf("CoinGecko pool candles: unreadable answer")
	}
	var out []Candle
	for i, c := range body.Data.Attributes.List {
		if len(c) < 6 {
			continue
		}
		out = append(out, Candle{Day: time.Unix(int64(c[0]), 0).UTC(), Close: c[4], Volume: c[5], Index: i})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day.After(out[j].Day) })
	return out, nil
}

// VolumeAgainstAverage is the 24-hour trading over the average of the 30
// full days before today. vol24 is the largest pool's 24-hour figure.
func VolumeAgainstAverage(vol24 Reading, candles []Candle, ca cg.Answer, today time.Time) Reading {
	today = today.UTC().Truncate(24 * time.Hour)
	var sum float64
	n := 0
	for _, c := range candles {
		if c.Day.Before(today) && !c.Day.Before(today.AddDate(0, 0, -30)) {
			sum += c.Volume
			n++
		}
	}
	if vol24.Value == nil {
		return notFound(VolumeVs30d)
	}
	if n < 20 || sum <= 0 {
		return missing(VolumeVs30d, fmt.Sprintf("The largest pool has only %d days of trading in the last 30", n))
	}
	avg := sum / float64(n)
	v := *vol24.Value / avg
	rd := Reading{Measure: VolumeVs30d, Value: &v, Unit: UnitRatio, AsOf: vol24.AsOf,
		Sources: append(append([]Source(nil), vol24.Sources...), Source{Hash: ca.Hash, Endpoint: ca.Endpoint, Path: "data.attributes.ohlcv_list[*][5]"}),
		Worked:  fmt.Sprintf("$%.0f in 24 hours against a $%.0f daily average over %d days", *vol24.Value, avg, n)}
	return rd
}

// Series is a price at each UTC midnight, plus now.
type Series struct {
	At     map[time.Time]float64
	Now    float64
	Answer cg.Answer
	Path   string
}

// SeriesFromCandles turns daily candles into prices at midnight: the close
// of the day that opened before it. Now is today's latest close.
func SeriesFromCandles(c []Candle, a cg.Answer) (Series, bool) {
	s := Series{At: map[time.Time]float64{}, Answer: a, Path: "data.attributes.ohlcv_list[*][4]"}
	if len(c) == 0 {
		return s, false
	}
	s.Now = c[0].Close
	for _, x := range c {
		s.At[x.Day.AddDate(0, 0, 1)] = x.Close
	}
	return s, true
}

// MarketChart reads a listed coin's daily prices over days (1 call).
func (r *Reader) MarketChart(ctx context.Context, coinID string, days int) (Series, error) {
	a, err := r.CG.Get(ctx, EPMarketChart, "/api/v3/coins/"+coinID+"/market_chart",
		url.Values{"vs_currency": {"usd"}, "days": {strconv.Itoa(days)}, "interval": {"daily"}})
	if err != nil {
		return Series{}, err
	}
	return ParseMarketChart(a)
}

// ParseMarketChart reads daily points at midnight and the last point as now.
func ParseMarketChart(a cg.Answer) (Series, error) {
	var body struct {
		Prices [][2]float64 `json:"prices"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return Series{}, fmt.Errorf("CoinGecko market chart: unreadable answer")
	}
	s := Series{At: map[time.Time]float64{}, Answer: a, Path: "prices[*][1]"}
	if len(body.Prices) == 0 {
		return s, cg.ErrNoData
	}
	for _, p := range body.Prices {
		t := time.UnixMilli(int64(p[0])).UTC()
		if mid := t.Truncate(24 * time.Hour); t.Sub(mid) < time.Hour {
			s.At[mid] = p[1]
		}
	}
	s.Now = body.Prices[len(body.Prices)-1][1]
	return s, nil
}

// Against is (a now / a then) / (b now / b then) - 1 in percent, then
// being UTC midnight days before today.
func Against(id string, a, b Series, days int, today time.Time, bName string) Reading {
	then := today.UTC().Truncate(24*time.Hour).AddDate(0, 0, -days)
	a0, ok1 := a.At[then]
	b0, ok2 := b.At[then]
	if !ok1 || !ok2 || a0 <= 0 || b0 <= 0 || a.Now <= 0 || b.Now <= 0 {
		return missing(id, fmt.Sprintf("No price for %s, %d days ago", then.Format("2 January"), days))
	}
	v := ((a.Now/a0)/(b.Now/b0) - 1) * 100
	return Reading{Measure: id, Value: &v, Unit: UnitPercent, AsOf: a.Answer.FetchedAt,
		Sources: []Source{{Hash: a.Answer.Hash, Endpoint: a.Answer.Endpoint, Path: a.Path}, {Hash: b.Answer.Hash, Endpoint: b.Answer.Endpoint, Path: b.Path}},
		Worked:  fmt.Sprintf("the token %+.1f%%, %s %+.1f%% since %s", (a.Now/a0-1)*100, bName, (b.Now/b0-1)*100, then.Format("2 January"))}
}

// CoinFDVRatio reads fully diluted value over market value from a listed
// coin's page (1 call), for tokens whose pools give no market value.
func (r *Reader) CoinFDVRatio(ctx context.Context, coinID string) (Reading, error) {
	a, err := r.CG.Get(ctx, EPCoin, "/api/v3/coins/"+coinID, url.Values{"localization": {"false"}, "tickers": {"false"},
		"community_data": {"false"}, "developer_data": {"false"}, "sparkline": {"false"}})
	if err != nil {
		return Reading{}, err
	}
	var body struct {
		MarketData struct {
			MarketCap map[string]json.RawMessage `json:"market_cap"`
			FDV       map[string]json.RawMessage `json:"fully_diluted_valuation"`
		} `json:"market_data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return Reading{}, fmt.Errorf("CoinGecko coin: unreadable answer")
	}
	fdv, ok1 := num(body.MarketData.FDV["usd"])
	mc, ok2 := num(body.MarketData.MarketCap["usd"])
	if !ok1 || !ok2 || mc <= 0 {
		return notFound(FDVToMarketCap), nil
	}
	rd := val(FDVToMarketCap, fdv/mc, a, "market_data.fully_diluted_valuation.usd")
	rd.Sources = append(rd.Sources, Source{Hash: a.Hash, Endpoint: a.Endpoint, Path: "market_data.market_cap.usd"})
	rd.Worked = fmt.Sprintf("%.0f / %.0f", fdv, mc)
	return rd, nil
}

// SOLCoin and BTCCoin are the benchmarks' CoinGecko ids.
const (
	SOLCoin = "solana"
	BTCCoin = "bitcoin"
)

// All reads every measure for one token, in Registry order. A measure that
// cannot be read says why. It costs at most about 9 calls; benchmarks are
// read once and can be passed in (nil reads them).
func (r *Reader) All(ctx context.Context, network, address string, sol, btc *Series) []Reading {
	got := map[string]Reading{}
	put := func(rd Reading) { got[rd.Measure] = rd }
	fail := func(ids []string, err error) {
		for _, id := range ids {
			if _, ok := got[id]; !ok {
				if errors.Is(err, cg.ErrNoData) {
					put(missing(id, "There is no data on this token yet"))
				} else {
					put(notFound(id))
				}
			}
		}
	}
	today := r.now()

	info, coin, err := r.Info(ctx, network, address)
	if err != nil {
		fail([]string{Holders, Top10Share, CreatorShare, MintAuthority, FreezeAuthority}, err)
	}
	for _, rd := range info {
		put(rd)
	}
	for _, d := range []int{7, 30} {
		rd, err := r.HoldersChange(ctx, network, address, d)
		if err != nil {
			fail([]string{map[int]string{7: HoldersChange7, 30: HoldersChange30}[d]}, err)
			continue
		}
		put(rd)
	}
	tok, err := r.Token(ctx, network, address)
	if err != nil {
		fail([]string{PoolMoney, FDVToMarketCap, VolumeVs30d, PriceVsSOL7, PriceVsSOL30}, err)
	} else {
		if coin == "" {
			coin = tok.CoinID
		}
		put(tok.PoolMoney)
		put(tok.FDVToMarketCap)
		if !tok.FDVToMarketCap.OK() && coin != "" {
			if rd, err := r.CoinFDVRatio(ctx, coin); err == nil {
				put(rd)
			}
		}
		if len(tok.TopPools) == 0 {
			fail([]string{VolumeVs30d, PriceVsSOL7, PriceVsSOL30}, cg.ErrNoData)
		} else if candles, ca, err := r.TokenDays(ctx, network, address, 32); err != nil {
			fail([]string{VolumeVs30d, PriceVsSOL7, PriceVsSOL30}, err)
		} else {
			if tok.TopPoolVolume24h != nil {
				put(VolumeAgainstAverage(*tok.TopPoolVolume24h, candles, ca, today))
			} else {
				put(notFound(VolumeVs30d))
			}
			if sol == nil {
				if s, err := r.MarketChart(ctx, SOLCoin, 31); err == nil {
					sol = &s
				}
			}
			ts, ok := SeriesFromCandles(candles, ca)
			switch {
			case sol == nil:
				fail([]string{PriceVsSOL7, PriceVsSOL30}, errors.New("no SOL prices"))
			case !ok:
				fail([]string{PriceVsSOL7, PriceVsSOL30}, cg.ErrNoData)
			default:
				put(Against(PriceVsSOL7, ts, *sol, 7, today, "SOL"))
				put(Against(PriceVsSOL30, ts, *sol, 30, today, "SOL"))
			}
		}
	}
	if coin == "" {
		put(missing(ChangeVsBTC30, "CoinGecko does not list this token as a coin"))
	} else if cs, err := r.MarketChart(ctx, coin, 31); err != nil {
		fail([]string{ChangeVsBTC30}, err)
	} else {
		if btc == nil {
			if b, err := r.MarketChart(ctx, BTCCoin, 31); err == nil {
				btc = &b
			}
		}
		if btc == nil {
			put(missing(ChangeVsBTC30, "The price of BTC could not be found today"))
		} else {
			put(Against(ChangeVsBTC30, cs, *btc, 30, today, "BTC"))
		}
	}
	out := make([]Reading, 0, len(Registry))
	for _, m := range Registry {
		if rd, ok := got[m.ID]; ok {
			out = append(out, rd)
		} else {
			out = append(out, missing(m.ID, "Not read"))
		}
	}
	return out
}
