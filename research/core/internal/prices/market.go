package prices

// The asset page's market reader (GET /api/subjects/{id}/market): what one
// asset is worth now and how it has moved, read on demand from the free
// sources Mandate already uses, never stored. One family per kind:
//
//   - coin: CoinGecko /coins/{id} (price, market cap, FDV, volume, the
//     24h, 7d and 30d change, rank, description) and /coins/{id}/market_chart
//     for 90 days (hourly points), with the Demo key in the header and the
//     process-wide CoinGecko limiter.
//   - token: DexScreener's pairs for the address (price, the 24h change,
//     volume, liquidity, FDV, market cap; the deepest pair) and
//     GeckoTerminal's pool OHLCV for that pair (hourly for 30 days, daily for
//     90).
//   - protocol: DefiLlama /protocol/{slug} (the TVL history, description,
//     category, chains) and /summary/fees/{slug} (fees over 24 hours and 30
//     days, daily fees); CoinGecko's simple price when DefiLlama names the
//     protocol's coin. The primary chart is TVL, fees the second.
//   - stock: Yahoo's chart JSON (3 months daily, 1 day at 5 minutes). FMP's
//     free calls are left to the price loop's daily cap.
//
// Every answer is cached for TTL (failures for FailTTL), one fetch per key
// at a time, and bounded by Timeout: what arrived by then is served with
// Partial set. Nothing here writes anywhere.

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// MarketTarget names the asset to read: its kind and the ids each family
// needs. Empty ids mean the family cannot be asked.
type MarketTarget struct {
	Kind        string
	CoinGeckoID string
	Chain       string
	Address     string
	Pool        string
	Ticker      string
	Slug        string
}

// Point is one reading: unix milliseconds and the value.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Ranges are the chart ranges, shortest first.
var Ranges = []struct {
	Key string
	Dur time.Duration
}{{"24h", 24 * time.Hour}, {"7d", 7 * 24 * time.Hour}, {"30d", 30 * 24 * time.Hour}, {"90d", 90 * 24 * time.Hour}}

// MaxPoints bounds one range's series.
const MaxPoints = 240

// MarketView is what the asset page prints. Every figure is nil when no
// source gave it; Change is keyed by range and is the change of the
// primary metric (price, or TVL for a protocol).
type MarketView struct {
	Family    string     `json:"family"`  // coin, token, protocol, stock, or "" when nothing could be asked
	Primary   string     `json:"primary"` // price or tvl
	Source    string     `json:"source"`  // the services that answered, in words: "CoinGecko"
	SourceURL string     `json:"source_url,omitempty"`
	AsOf      *time.Time `json:"as_of"`

	PriceUSD     *float64            `json:"price_usd"`
	Change       map[string]*float64 `json:"change_pct"`
	MarketCapUSD *float64            `json:"market_cap_usd"`
	FDVUSD       *float64            `json:"fdv_usd"`
	Volume24hUSD *float64            `json:"volume_24h_usd"`
	LiquidityUSD *float64            `json:"liquidity_usd"`
	TVLUSD       *float64            `json:"tvl_usd"`
	Fees24hUSD   *float64            `json:"fees_24h_usd"`
	Fees30dUSD   *float64            `json:"fees_30d_usd"`
	Rank         *int                `json:"rank"`
	ATHUSD       *float64            `json:"ath_usd"`
	High52wUSD   *float64            `json:"high_52w_usd"`
	Low52wUSD    *float64            `json:"low_52w_usd"`
	Pair         string              `json:"pair,omitempty"` // the pool the token's figures come from
	Dex          string              `json:"dex,omitempty"`

	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	// Categories are the source's own categories, as it words them
	// (CoinGecko's for a coin, DefiLlama's one for a protocol); the asset's
	// labels are subjects.labels, not these.
	Categories []string `json:"categories,omitempty"`
	Chains     []string `json:"chains,omitempty"`

	// Series is the primary metric per range; Secondary is daily fees per
	// range for a protocol. Ranges lists the ranges that have a line, and
	// Covered says, per range, whether the data reaches back the whole way.
	Series         map[string][]Point `json:"series"`
	Secondary      map[string][]Point `json:"secondary,omitempty"`
	SecondaryLabel string             `json:"secondary_label,omitempty"`
	Ranges         []string           `json:"ranges"`
	Covered        map[string]bool    `json:"covered"`

	Partial bool     `json:"partial"`
	Notes   []string `json:"notes"`
	Cached  bool     `json:"cached"`
}

// Family is the source family a target is read from, or "" when none fits.
func Family(t MarketTarget) string {
	switch strings.ToLower(t.Kind) {
	case "coin":
		if t.CoinGeckoID != "" {
			return "coin"
		}
	case "token", "memecoin":
		if t.Address != "" {
			return "token"
		}
		if t.CoinGeckoID != "" {
			return "coin"
		}
	case "protocol", "project":
		if t.Slug != "" {
			return "protocol"
		}
		if t.CoinGeckoID != "" {
			return "coin"
		}
	case "stock":
		if t.Ticker != "" {
			return "stock"
		}
	}
	return ""
}

func (t MarketTarget) key() string {
	return strings.Join([]string{Family(t), t.CoinGeckoID, strings.ToLower(t.Chain), t.Address, t.Pool, strings.ToUpper(t.Ticker), strings.ToLower(t.Slug)}, "|")
}

// Market reads and caches. Bases are overridable so tests point them at
// httptest servers; the CoinGecko, DexScreener and Yahoo bases and keys
// come from Sources.
type Market struct {
	S             *Sources
	GeckoTermBase string
	LlamaBase     string
	TTL           time.Duration
	FailTTL       time.Duration
	Timeout       time.Duration
	// Spacing is the least time between two calls to one host from this
	// reader (CoinGecko also takes its turn from the process-wide limiter).
	Spacing map[string]time.Duration
	Now     func() time.Time

	mu       sync.Mutex
	cache    map[string]cached
	inflight map[string]*flight
	next     map[string]time.Time
}

type cached struct {
	view MarketView
	at   time.Time
	ok   bool
}

type flight struct {
	done chan struct{}
	view MarketView
	ok   bool
}

// NewMarket builds the live reader over the shared sources.
func NewMarket(s *Sources) *Market {
	return &Market{
		S:             s,
		GeckoTermBase: "https://api.geckoterminal.com",
		LlamaBase:     "https://api.llama.fi",
		TTL:           5 * time.Minute,
		FailTTL:       time.Minute,
		Timeout:       8 * time.Second,
		Spacing: map[string]time.Duration{
			"api.geckoterminal.com":    2 * time.Second, // 30 a minute documented
			"api.dexscreener.com":      300 * time.Millisecond,
			"api.llama.fi":             time.Second,
			"query1.finance.yahoo.com": time.Second,
		},
	}
}

func (m *Market) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Read returns the market view for t: from the cache while fresh, else one
// fetch shared by every caller asking for the same asset. ctx bounds only
// this caller's wait; the fetch itself is bounded by Timeout.
func (m *Market) Read(ctx context.Context, t MarketTarget) MarketView {
	fam := Family(t)
	if fam == "" {
		return emptyView("", "No market source fits this asset: it has no CoinGecko id, contract address, DefiLlama slug or ticker.")
	}
	k := t.key()
	m.mu.Lock()
	if m.cache == nil {
		m.cache, m.inflight = map[string]cached{}, map[string]*flight{}
	}
	if c, ok := m.cache[k]; ok {
		ttl := m.TTL
		if !c.ok {
			ttl = m.FailTTL
		}
		if m.now().Sub(c.at) < ttl {
			m.mu.Unlock()
			v := c.view
			v.Cached = true
			return v
		}
	}
	f, running := m.inflight[k]
	if !running {
		f = &flight{done: make(chan struct{})}
		m.inflight[k] = f
		go m.run(k, t, f)
	}
	m.mu.Unlock()
	select {
	case <-f.done:
		return f.view
	case <-ctx.Done():
		v := emptyView(fam, "The market sources had not answered when this request ended.")
		v.Partial = true
		return v
	}
}

func (m *Market) run(k string, t MarketTarget, f *flight) {
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var v MarketView
	switch Family(t) {
	case "coin":
		v = m.coin(ctx, t)
	case "token":
		v = m.token(ctx, t)
	case "protocol":
		v = m.protocol(ctx, t)
	case "stock":
		v = m.stock(ctx, t)
	}
	if ctx.Err() != nil {
		v.Partial = true
		v.Notes = append(v.Notes, fmt.Sprintf("The sources did not all answer within %d s; what arrived is shown.", int(timeout.Seconds())))
	}
	finish(&v)
	ok := v.PriceUSD != nil || v.TVLUSD != nil || len(v.Ranges) > 0
	m.mu.Lock()
	m.cache[k] = cached{view: v, at: m.now(), ok: ok && !v.Partial}
	delete(m.inflight, k)
	m.mu.Unlock()
	f.view, f.ok = v, ok
	close(f.done)
}

func emptyView(family, note string) MarketView {
	v := MarketView{Family: family, Primary: "price", Change: map[string]*float64{}, Series: map[string][]Point{}, Covered: map[string]bool{}, Ranges: []string{}, Notes: []string{}}
	if family == "protocol" {
		v.Primary = "tvl"
	}
	if note != "" {
		v.Notes = append(v.Notes, note)
	}
	return v
}

// wait spaces calls per host and takes CoinGecko's turn from the shared
// limiter (through Sources.Wait).
func (m *Market) wait(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if m.S != nil && m.S.Wait != nil {
		if err := m.S.Wait(ctx, host); err != nil {
			return err
		}
	}
	gap := m.Spacing[host]
	if gap <= 0 {
		return nil
	}
	m.mu.Lock()
	if m.next == nil {
		m.next = map[string]time.Time{}
	}
	now := time.Now()
	at := m.next[host]
	if at.Before(now) {
		at = now
	}
	m.next[host] = at.Add(gap)
	m.mu.Unlock()
	if d := time.Until(at); d > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
	return nil
}

// get fetches JSON with the reader's spacing, a limit on the body and the
// key kept out of every error.
func (m *Market) get(ctx context.Context, u string, headers map[string]string, limit int64, out any) error {
	if err := m.wait(ctx, u); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (mandate-research)")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.DefaultClient
	if m.S != nil && m.S.HTTP != nil {
		client = m.S.HTTP
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", redact(u), stripURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("%s: http %d", redact(u), resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(out)
}

// stripURL drops the URL net/http puts in its errors (it may carry a key).
func stripURL(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}

func (m *Market) cgBase() string {
	if m.S != nil && m.S.CoinGeckoBase != "" {
		return m.S.CoinGeckoBase
	}
	return clients.CoinGeckoDemoRoot
}

func (m *Market) cgHeaders() map[string]string {
	if m.S == nil {
		return nil
	}
	return m.S.cgHeaders()
}

func f64(v float64) *float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func signed(p *float64) *float64 {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return nil
	}
	v := *p
	return &v
}

var (
	tagRe   = regexp.MustCompile(`<[^>]*>`)
	spaceRe = regexp.MustCompile(`\s+`)
	sentRe  = regexp.MustCompile(`[.!?](\s|$)`)
)

// Describe turns a source's description into at most two plain sentences
// (CoinGecko's carries HTML links and runs to paragraphs).
func Describe(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	if i := strings.Index(s, "\n\n"); i > 0 {
		s = s[:i]
	}
	s = html.UnescapeString(tagRe.ReplaceAllString(s, ""))
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	if s == "" {
		return ""
	}
	ends := sentRe.FindAllStringIndex(s, 3)
	if len(ends) >= 2 {
		s = s[:ends[1][0]+1]
	}
	if r := []rune(s); len(r) > 360 {
		s = strings.TrimSpace(string(r[:357])) + "..."
	}
	return s
}

// coin: CoinGecko's coin page and 90 days of market chart.
func (m *Market) coin(ctx context.Context, t MarketTarget) MarketView {
	v := emptyView("coin", "")
	v.Source = "CoinGecko"
	v.SourceURL = "https://www.coingecko.com/en/coins/" + url.PathEscape(t.CoinGeckoID)
	var c struct {
		Name          string   `json:"name"`
		Categories    []string `json:"categories"`
		MarketCapRank int      `json:"market_cap_rank"`
		Description   struct {
			En string `json:"en"`
		} `json:"description"`
		MarketData struct {
			CurrentPrice map[string]float64 `json:"current_price"`
			MarketCap    map[string]float64 `json:"market_cap"`
			FDV          map[string]float64 `json:"fully_diluted_valuation"`
			TotalVolume  map[string]float64 `json:"total_volume"`
			ATH          map[string]float64 `json:"ath"`
			Ch24         *float64           `json:"price_change_percentage_24h"`
			Ch7          *float64           `json:"price_change_percentage_7d"`
			Ch30         *float64           `json:"price_change_percentage_30d"`
			LastUpdated  string             `json:"last_updated"`
		} `json:"market_data"`
	}
	u := m.cgBase() + "/api/v3/coins/" + url.PathEscape(t.CoinGeckoID) +
		"?localization=false&tickers=false&community_data=false&developer_data=false&sparkline=false"
	if err := m.get(ctx, u, m.cgHeaders(), 4<<20, &c); err != nil {
		v.Notes = append(v.Notes, "CoinGecko's coin page did not answer: "+err.Error()+".")
	} else {
		md := c.MarketData
		v.PriceUSD = f64(md.CurrentPrice["usd"])
		v.MarketCapUSD = f64(md.MarketCap["usd"])
		v.FDVUSD = f64(md.FDV["usd"])
		v.Volume24hUSD = f64(md.TotalVolume["usd"])
		v.ATHUSD = f64(md.ATH["usd"])
		v.Change["24h"], v.Change["7d"], v.Change["30d"] = signed(md.Ch24), signed(md.Ch7), signed(md.Ch30)
		if c.MarketCapRank > 0 {
			r := c.MarketCapRank
			v.Rank = &r
		}
		v.Description = Describe(c.Description.En)
		if len(c.Categories) > 0 {
			v.Category = c.Categories[0]
			v.Categories = cleanCategories(c.Categories)
		}
		if ts, err := time.Parse(time.RFC3339, md.LastUpdated); err == nil {
			v.AsOf = &ts
		}
	}
	var ch struct {
		Prices [][2]float64 `json:"prices"`
	}
	u = m.cgBase() + "/api/v3/coins/" + url.PathEscape(t.CoinGeckoID) + "/market_chart?vs_currency=usd&days=90"
	if err := m.get(ctx, u, m.cgHeaders(), 8<<20, &ch); err != nil {
		v.Notes = append(v.Notes, "CoinGecko's price history did not answer: "+err.Error()+".")
	} else {
		pts := make([]Point, 0, len(ch.Prices))
		for _, p := range ch.Prices {
			if p[1] > 0 {
				pts = append(pts, Point{T: int64(p[0]), V: p[1]})
			}
		}
		Fill(&v, pts, false)
	}
	return v
}

// token: DexScreener's deepest pair, then GeckoTerminal's OHLCV for it.
func (m *Market) token(ctx context.Context, t MarketTarget) MarketView {
	v := emptyView("token", "")
	v.Source = "DexScreener"
	dexBase := "https://api.dexscreener.com"
	if m.S != nil && m.S.DexBase != "" {
		dexBase = m.S.DexBase
	}
	var d struct {
		Pairs []struct {
			ChainID     string `json:"chainId"`
			DexID       string `json:"dexId"`
			URL         string `json:"url"`
			PairAddress string `json:"pairAddress"`
			PriceUsd    string `json:"priceUsd"`
			BaseToken   struct {
				Address string `json:"address"`
			} `json:"baseToken"`
			PriceChange map[string]float64 `json:"priceChange"`
			Volume      map[string]float64 `json:"volume"`
			Liquidity   struct {
				Usd float64 `json:"usd"`
			} `json:"liquidity"`
			FDV       float64 `json:"fdv"`
			MarketCap float64 `json:"marketCap"`
		} `json:"pairs"`
	}
	pool := t.Pool
	if err := m.get(ctx, dexBase+"/latest/dex/tokens/"+url.PathEscape(t.Address), nil, 4<<20, &d); err != nil {
		v.Notes = append(v.Notes, "DexScreener did not answer: "+err.Error()+".")
	} else {
		pairs := d.Pairs[:0]
		for _, p := range d.Pairs {
			if strings.EqualFold(p.BaseToken.Address, t.Address) {
				pairs = append(pairs, p)
			}
		}
		if len(pairs) == 0 {
			pairs = d.Pairs
		}
		sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].Liquidity.Usd > pairs[j].Liquidity.Usd })
		if len(pairs) == 0 {
			v.Notes = append(v.Notes, "DexScreener lists no trading pair for this address.")
		} else {
			p := pairs[0]
			v.PriceUSD = f64(ParseFloat(p.PriceUsd))
			if ch, ok := p.PriceChange["h24"]; ok {
				c := ch
				v.Change["24h"] = &c
			}
			v.Volume24hUSD = f64(p.Volume["h24"])
			v.LiquidityUSD = f64(p.Liquidity.Usd)
			v.FDVUSD = f64(p.FDV)
			v.MarketCapUSD = f64(p.MarketCap)
			v.SourceURL, v.Dex = p.URL, p.DexID
			if pool == "" {
				pool = p.PairAddress
			}
			now := m.now().UTC()
			v.AsOf = &now
		}
	}
	v.Pair = pool
	net := ""
	if tc, ok := TokenChains[strings.ToLower(t.Chain)]; ok {
		net = tc.Network
	}
	if pool == "" || net == "" {
		if pool != "" {
			v.Notes = append(v.Notes, "GeckoTerminal has no network for the chain "+t.Chain+", so there is no price history.")
		}
		return v
	}
	v.Source = "DexScreener and GeckoTerminal"
	read := func(frame string, limit int) ([]Point, error) {
		var o struct {
			Data struct {
				Attributes struct {
					List [][]float64 `json:"ohlcv_list"`
				} `json:"attributes"`
			} `json:"data"`
		}
		u := fmt.Sprintf("%s/api/v2/networks/%s/pools/%s/ohlcv/%s?aggregate=1&limit=%d&currency=usd",
			m.GeckoTermBase, url.PathEscape(net), url.PathEscape(pool), frame, limit)
		if err := m.get(ctx, u, nil, 4<<20, &o); err != nil {
			return nil, err
		}
		pts := make([]Point, 0, len(o.Data.Attributes.List))
		for _, r := range o.Data.Attributes.List {
			if len(r) >= 5 && r[4] > 0 {
				pts = append(pts, Point{T: int64(r[0]) * 1000, V: r[4]})
			}
		}
		sort.Slice(pts, func(i, j int) bool { return pts[i].T < pts[j].T })
		return pts, nil
	}
	hourly, err := read("hour", 720)
	if err != nil {
		v.Notes = append(v.Notes, "GeckoTerminal's hourly candles did not answer: "+err.Error()+".")
	}
	daily, err := read("day", 90)
	if err != nil {
		v.Notes = append(v.Notes, "GeckoTerminal's daily candles did not answer: "+err.Error()+".")
	}
	Fill(&v, joinFrames(daily, hourly), false)
	// A token the pools give no size for (wrapped SOL is one): its market
	// cap and FDV from CoinGecko, when its coin there is known.
	if t.CoinGeckoID != "" && (v.MarketCapUSD == nil || v.FDVUSD == nil) {
		var rows []struct {
			MarketCap float64 `json:"market_cap"`
			FDV       float64 `json:"fully_diluted_valuation"`
		}
		u := m.cgBase() + "/api/v3/coins/markets?vs_currency=usd&ids=" + url.QueryEscape(t.CoinGeckoID)
		if err := m.get(ctx, u, m.cgHeaders(), 1<<20, &rows); err == nil && len(rows) == 1 {
			if v.MarketCapUSD == nil {
				v.MarketCapUSD = f64(rows[0].MarketCap)
			}
			if v.FDVUSD == nil {
				v.FDVUSD = f64(rows[0].FDV)
			}
			if v.Source != "" && !strings.Contains(v.Source, "CoinGecko") {
				v.Source = strings.Replace(v.Source, " and ", ", ", 1) + " and CoinGecko"
			}
		}
	}
	return v
}

// joinFrames keeps coarse points older than the first fine point, then the
// fine points: one line at the best resolution each stretch has.
func joinFrames(coarse, fine []Point) []Point {
	if len(fine) == 0 {
		return coarse
	}
	out := make([]Point, 0, len(coarse)+len(fine))
	for _, p := range coarse {
		if p.T < fine[0].T {
			out = append(out, p)
		}
	}
	return append(out, fine...)
}

// protocol: DefiLlama's TVL history and fees, CoinGecko for its coin.
func (m *Market) protocol(ctx context.Context, t MarketTarget) MarketView {
	v := emptyView("protocol", "")
	v.Source = "DefiLlama"
	slug := strings.ToLower(t.Slug)
	v.SourceURL = "https://defillama.com/protocol/" + url.PathEscape(slug)
	var p struct {
		Description string   `json:"description"`
		Category    string   `json:"category"`
		Chains      []string `json:"chains"`
		GeckoID     *string  `json:"gecko_id"`
		Mcap        *float64 `json:"mcap"`
		TVL         []struct {
			Date int64   `json:"date"`
			USD  float64 `json:"totalLiquidityUSD"`
		} `json:"tvl"`
	}
	if err := m.get(ctx, m.LlamaBase+"/protocol/"+url.PathEscape(slug), nil, 48<<20, &p); err != nil {
		v.Notes = append(v.Notes, "DefiLlama's protocol page did not answer: "+err.Error()+".")
	} else {
		v.Description, v.Category, v.Chains = Describe(p.Description), p.Category, p.Chains
		v.Categories = cleanCategories([]string{p.Category})
		if p.Mcap != nil {
			v.MarketCapUSD = f64(*p.Mcap)
		}
		pts := make([]Point, 0, len(p.TVL))
		for _, r := range p.TVL {
			pts = append(pts, Point{T: r.Date * 1000, V: r.USD})
		}
		sort.Slice(pts, func(i, j int) bool { return pts[i].T < pts[j].T })
		if n := len(pts); n > 0 {
			v.TVLUSD = f64(pts[n-1].V)
			at := time.UnixMilli(pts[n-1].T).UTC()
			v.AsOf = &at
		}
		Fill(&v, pts, true)
		if p.GeckoID != nil && *p.GeckoID != "" && t.CoinGeckoID == "" {
			t.CoinGeckoID = *p.GeckoID
		}
	}
	var f struct {
		Total24h *float64     `json:"total24h"`
		Total30d *float64     `json:"total30d"`
		Chart    [][2]float64 `json:"totalDataChart"`
	}
	if err := m.get(ctx, m.LlamaBase+"/summary/fees/"+url.PathEscape(slug)+"?dataType=dailyFees", nil, 16<<20, &f); err != nil {
		v.Notes = append(v.Notes, "DefiLlama has no fees for this protocol ("+err.Error()+").")
	} else {
		if f.Total24h != nil {
			v.Fees24hUSD = f.Total24h
		}
		if f.Total30d != nil {
			v.Fees30dUSD = f.Total30d
		}
		pts := make([]Point, 0, len(f.Chart))
		for _, r := range f.Chart {
			pts = append(pts, Point{T: int64(r[0]) * 1000, V: r[1]})
		}
		sort.Slice(pts, func(i, j int) bool { return pts[i].T < pts[j].T })
		if len(pts) > 1 {
			v.Secondary, v.SecondaryLabel = map[string][]Point{}, "Fees a day"
			for _, r := range Ranges[1:] {
				if s := window(pts, r.Dur, 3); len(s) > 0 {
					v.Secondary[r.Key] = downsample(s, MaxPoints)
				}
			}
		}
	}
	if t.CoinGeckoID != "" {
		var sp map[string]map[string]float64
		u := m.cgBase() + "/api/v3/simple/price?vs_currencies=usd&include_market_cap=true&include_24hr_vol=true&include_24hr_change=true&ids=" + url.QueryEscape(t.CoinGeckoID)
		if err := m.get(ctx, u, m.cgHeaders(), 1<<20, &sp); err == nil {
			if r, ok := sp[t.CoinGeckoID]; ok {
				v.PriceUSD = f64(r["usd"])
				if mc := f64(r["usd_market_cap"]); mc != nil {
					v.MarketCapUSD = mc
				}
				v.Volume24hUSD = f64(r["usd_24h_vol"])
				v.Source = "DefiLlama and CoinGecko"
			}
		}
	}
	return v
}

// stock: Yahoo's chart JSON, three months daily and one day at five minutes.
func (m *Market) stock(ctx context.Context, t MarketTarget) MarketView {
	v := emptyView("stock", "")
	v.Source = "Yahoo Finance"
	sym := strings.ToUpper(t.Ticker)
	v.SourceURL = "https://finance.yahoo.com/quote/" + url.PathEscape(sym)
	base := "https://query1.finance.yahoo.com"
	if m.S != nil && m.S.YahooBase != "" {
		base = m.S.YahooBase
	}
	type chart struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Price    float64 `json:"regularMarketPrice"`
					Prev     float64 `json:"chartPreviousClose"`
					Volume   float64 `json:"regularMarketVolume"`
					High52   float64 `json:"fiftyTwoWeekHigh"`
					Low52    float64 `json:"fiftyTwoWeekLow"`
					Time     int64   `json:"regularMarketTime"`
					LongName string  `json:"longName"`
					Exchange string  `json:"fullExchangeName"`
					Currency string  `json:"currency"`
				} `json:"meta"`
				Timestamp  []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Close []*float64 `json:"close"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	points := func(c chart) []Point {
		if len(c.Chart.Result) == 0 || len(c.Chart.Result[0].Indicators.Quote) == 0 {
			return nil
		}
		r := c.Chart.Result[0]
		cl := r.Indicators.Quote[0].Close
		var pts []Point
		for i, ts := range r.Timestamp {
			if i < len(cl) && cl[i] != nil && *cl[i] > 0 {
				pts = append(pts, Point{T: ts * 1000, V: *cl[i]})
			}
		}
		return pts
	}
	var day, long chart
	if err := m.get(ctx, base+"/v8/finance/chart/"+url.PathEscape(sym)+"?range=3mo&interval=1d", nil, 4<<20, &long); err != nil {
		v.Notes = append(v.Notes, "Yahoo's daily chart did not answer: "+err.Error()+".")
	}
	if err := m.get(ctx, base+"/v8/finance/chart/"+url.PathEscape(sym)+"?range=1d&interval=5m", nil, 4<<20, &day); err != nil {
		v.Notes = append(v.Notes, "Yahoo's intraday chart did not answer: "+err.Error()+".")
	}
	for _, c := range []chart{day, long} {
		if len(c.Chart.Result) == 0 {
			continue
		}
		meta := c.Chart.Result[0].Meta
		if v.PriceUSD == nil {
			v.PriceUSD = f64(meta.Price)
			if meta.Time > 0 {
				at := time.Unix(meta.Time, 0).UTC()
				v.AsOf = &at
			}
		}
		if v.Volume24hUSD == nil && meta.Volume > 0 && meta.Price > 0 {
			v.Volume24hUSD = f64(meta.Volume * meta.Price)
		}
		if v.High52wUSD == nil {
			v.High52wUSD, v.Low52wUSD = f64(meta.High52), f64(meta.Low52)
		}
		if v.Description == "" && meta.LongName != "" {
			v.Description = meta.LongName
			if meta.Exchange != "" {
				v.Description += ", listed on " + meta.Exchange
			}
			v.Description += "."
		}
	}
	// 24h from the intraday line; the longer ranges from the daily one.
	intraday, daily := points(day), points(long)
	if len(daily) > 0 && len(intraday) > 0 {
		Fill(&v, joinFrames(daily, intraday), false)
	} else {
		Fill(&v, append(daily, intraday...), false)
	}
	if len(day.Chart.Result) > 0 {
		meta := day.Chart.Result[0].Meta
		if meta.Price > 0 && meta.Prev > 0 {
			ch := (meta.Price/meta.Prev - 1) * 100
			v.Change["24h"] = &ch
		}
	}
	v.Notes = append(v.Notes, "Market cap is not read for stocks here: FMP's free calls are kept for the price loop.")
	return v
}

// ParseFloat reads a decimal string, 0 on failure.
func ParseFloat(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return f
}

// window keeps the points within d of the last one; nil under min points.
func window(pts []Point, d time.Duration, min int) []Point {
	if len(pts) == 0 {
		return nil
	}
	cut := pts[len(pts)-1].T - d.Milliseconds()
	i := sort.Search(len(pts), func(i int) bool { return pts[i].T >= cut })
	if len(pts)-i < min {
		return nil
	}
	return pts[i:]
}

// downsample keeps at most n points, evenly by index, always the last.
func downsample(pts []Point, n int) []Point {
	if len(pts) <= n || n < 2 {
		return pts
	}
	out := make([]Point, 0, n)
	step := float64(len(pts)-1) / float64(n-1)
	for i := 0; i < n; i++ {
		out = append(out, pts[int(math.Round(float64(i)*step))])
	}
	return out
}

// Fill sets the series per range from one sorted line of the primary
// metric, and the change per range wherever the source gave none. A daily
// line (a protocol's TVL) needs three points in a range; any other two.
func Fill(v *MarketView, pts []Point, daily bool) {
	if len(pts) == 0 {
		return
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].T < pts[j].T })
	min := 2
	if daily {
		min = 3
	}
	first := pts[0].T
	for _, r := range Ranges {
		s := window(pts, r.Dur, min)
		if s == nil {
			continue
		}
		v.Series[r.Key] = downsample(s, MaxPoints)
		// Covered: the data reaches back at least 90 percent of the range.
		v.Covered[r.Key] = pts[len(pts)-1].T-first >= int64(float64(r.Dur.Milliseconds())*0.9)
		if v.Change[r.Key] == nil && v.Covered[r.Key] && s[0].V > 0 {
			ch := (s[len(s)-1].V/s[0].V - 1) * 100
			v.Change[r.Key] = &ch
		}
	}
	if v.Primary == "price" && v.PriceUSD == nil {
		v.PriceUSD = f64(pts[len(pts)-1].V)
	}
}

// finish orders the range list and drops a range whose line is no longer
// than the next shorter one's (a young asset's 30d and 90d are the same
// line; one of them is enough).
func finish(v *MarketView) {
	v.Ranges = v.Ranges[:0]
	prev := -1
	for _, r := range Ranges {
		s, ok := v.Series[r.Key]
		if !ok {
			continue
		}
		if prev >= 0 && !v.Covered[r.Key] && len(s) > 0 && len(v.Series[Ranges[prev].Key]) > 0 && s[0].T == v.Series[Ranges[prev].Key][0].T {
			delete(v.Series, r.Key)
			delete(v.Covered, r.Key)
			continue
		}
		v.Ranges = append(v.Ranges, r.Key)
		for i := range Ranges {
			if Ranges[i].Key == r.Key {
				prev = i
			}
		}
	}
	if v.Notes == nil {
		v.Notes = []string{}
	}
}

// History draws the price line from a daily history the core keeps
// (CoinMarketCap's cmc_quote_daily: the nightly quotes and the one year
// backfill) when no source gave one, named in Notes and Source.
func History(v *MarketView, days []Point, source string) {
	if len(v.Series) > 0 || len(days) < 2 || v.Primary != "price" {
		return
	}
	before := v.PriceUSD
	Fill(v, append([]Point(nil), days...), true)
	finish(v)
	// a day's close is not a live price: Mandate's marks or the last
	// day fill it later (Stored, then the caller)
	v.PriceUSD = before
	if len(v.Ranges) > 0 {
		v.Notes = append(v.Notes, "The line is CoinMarketCap's daily history, kept by Mandate, as the usual chart did not answer.")
		if v.Source == "" {
			v.Source = source
		}
	}
}

// Stored folds Mandate's own marks (price_history, oldest first) and
// the find's signals into a view that the sources left short: the price
// line when no source gave one, and the price, market cap, volume,
// liquidity and TVL figures when no source gave them, each named in Notes.
func Stored(v *MarketView, marks []Point, signals map[string]float64, signalsAt *time.Time) {
	if len(v.Series) == 0 && len(marks) > 1 && v.Primary == "price" {
		before := v.PriceUSD
		Fill(v, append([]Point(nil), marks...), false)
		finish(v)
		if len(v.Ranges) > 0 {
			v.Notes = append(v.Notes, "The line is Mandate's own price marks.")
			if v.Source == "" {
				v.Source = "Mandate's price marks"
			}
		}
		if before == nil && v.PriceUSD != nil {
			at := time.UnixMilli(marks[len(marks)-1].T).UTC()
			v.AsOf = &at
		}
	}
	if v.PriceUSD == nil && len(marks) > 0 {
		last := marks[len(marks)-1]
		v.PriceUSD = f64(last.V)
		at := time.UnixMilli(last.T).UTC()
		v.AsOf = &at
		v.Notes = append(v.Notes, "The price is Mandate's last mark.")
	}
	day := ""
	if signalsAt != nil {
		day = " on " + signalsAt.UTC().Format("2 Jan")
	}
	used := false
	set := func(dst **float64, key string) {
		if *dst == nil {
			if x, ok := signals[key]; ok && x > 0 {
				*dst = f64(x)
				used = true
			}
		}
	}
	if v.PriceUSD == nil {
		set(&v.PriceUSD, "price_usd")
		if v.PriceUSD != nil && signalsAt != nil {
			at := signalsAt.UTC()
			v.AsOf = &at
		}
	}
	set(&v.MarketCapUSD, "market_cap_usd")
	set(&v.Volume24hUSD, "volume_24h_usd")
	set(&v.LiquidityUSD, "liquidity_usd")
	set(&v.TVLUSD, "tvl_usd")
	if v.Rank == nil {
		if x, ok := signals["market_cap_rank"]; ok && x > 0 {
			r := int(x)
			v.Rank = &r
			used = true
		}
	}
	if v.Change["7d"] == nil && v.Primary == "tvl" {
		if x, ok := signals["tvl_change_7d_pct"]; ok {
			c := x
			v.Change["7d"] = &c
			used = true
		}
	}
	if used {
		v.Notes = append(v.Notes, "Figures no source gave now are from the find's listing"+day+".")
	}
	finish(v)
}

// cleanCategories trims a source's categories, dropping blanks and repeats.
func cleanCategories(xs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range xs {
		x = strings.TrimSpace(x)
		if x == "" || seen[strings.ToLower(x)] {
			continue
		}
		seen[strings.ToLower(x)] = true
		out = append(out, x)
	}
	return out
}
