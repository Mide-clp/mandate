package cmc

// The research context calls (migration 0055): the asset profile, the full
// latest quote, a year of daily history, the market regime, categories and
// price performance. Every one goes through the guarded get, so the credits
// it really cost are settled from status.credit_count and counted under its
// job (WithJob). Field names are the documentation's
// (coinmarketcap.com/api/documentation/pro-api-reference, read 20 Oct 2026);
// the fixtures in testdata are synthetic answers in that shape.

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
)

// jobKey carries the job a call is counted under in cmc_credit_jobs.
type jobKey struct{}

// WithJob names the job the calls made with ctx are counted under.
func WithJob(ctx context.Context, job string) context.Context {
	return context.WithValue(ctx, jobKey{}, job)
}

// JobOf is the job ctx names, or "" for none.
func JobOf(ctx context.Context) string {
	s, _ := ctx.Value(jobKey{}).(string)
	return s
}

// num is a JSON number that may be null, a string, or absent.
type num struct {
	v  float64
	ok bool
}

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	n.v, n.ok = f, true
	return nil
}

// Ptr is the number, or nil when it was null or absent.
func (n num) Ptr() *float64 {
	if !n.ok {
		return nil
	}
	v := n.v
	return &v
}

// positive is the number when above zero, else nil: CoinMarketCap reports 0
// for a supply or market cap it has not verified.
func (n num) positive() *float64 {
	if !n.ok || n.v <= 0 {
		return nil
	}
	v := n.v
	return &v
}

// --- the full latest quote ---

// QuoteDetail is everything /v3/cryptocurrency/quotes/latest says of one
// coin that the research context keeps. Volumes are the adjusted ones; the
// *_reported fields are never read. A supply or market cap CoinMarketCap
// has not verified (reported as 0) is nil, with the reason in SupplyNote.
type QuoteDetail struct {
	ID                        int        `json:"cmc_id"`
	Price                     *float64   `json:"price"`
	MarketCap                 *float64   `json:"market_cap"`
	CirculatingSupply         *float64   `json:"circulating_supply"`
	TotalSupply               *float64   `json:"total_supply"`
	MaxSupply                 *float64   `json:"max_supply"`
	SupplyNote                string     `json:"supply_note,omitempty"`
	UnlockedCirculatingSupply *float64   `json:"unlocked_circulating_supply"`
	UnlockedMarketCap         *float64   `json:"unlocked_market_cap"`
	FullyDilutedMarketCap     *float64   `json:"fully_diluted_market_cap"`
	MarketCapDominance        *float64   `json:"market_cap_dominance"`
	PercentChange1h           *float64   `json:"percent_change_1h"`
	PercentChange24h          *float64   `json:"percent_change_24h"`
	PercentChange7d           *float64   `json:"percent_change_7d"`
	PercentChange30d          *float64   `json:"percent_change_30d"`
	PercentChange60d          *float64   `json:"percent_change_60d"`
	PercentChange90d          *float64   `json:"percent_change_90d"`
	Volume24h                 *float64   `json:"volume_24h"`
	Volume7d                  *float64   `json:"volume_7d"`
	Volume30d                 *float64   `json:"volume_30d"`
	CexVolume24h              *float64   `json:"cex_volume_24h"`
	DexVolume24h              *float64   `json:"dex_volume_24h"`
	TVLRatio                  *float64   `json:"tvl_ratio"`
	NumMarketPairs            *int       `json:"num_market_pairs"`
	CMCRank                   *int       `json:"cmc_rank"`
	QuotedAt                  *time.Time `json:"quoted_at"`
}

// quoteFields is one currency's block of a v3 quote.
type quoteFields struct {
	Symbol                string `json:"symbol"`
	Price                 num    `json:"price"`
	LastUpdated           string `json:"last_updated"`
	Volume24h             num    `json:"volume_24h"`
	Volume7d              num    `json:"volume_7d"`
	Volume30d             num    `json:"volume_30d"`
	CexVolume24h          num    `json:"cex_volume_24h"`
	DexVolume24h          num    `json:"dex_volume_24h"`
	PercentChange1h       num    `json:"percent_change_1h"`
	PercentChange24h      num    `json:"percent_change_24h"`
	PercentChange7d       num    `json:"percent_change_7d"`
	PercentChange30d      num    `json:"percent_change_30d"`
	PercentChange60d      num    `json:"percent_change_60d"`
	PercentChange90d      num    `json:"percent_change_90d"`
	MarketCap             num    `json:"market_cap"`
	MarketCapDominance    num    `json:"market_cap_dominance"`
	FullyDilutedMarketCap num    `json:"fully_diluted_market_cap"`
	// v3 history blocks carry the supplies inside the quote
	CirculatingSupply num    `json:"circulating_supply"`
	TotalSupply       num    `json:"total_supply"`
	Timestamp         string `json:"timestamp"`
}

// usdBlock reads quote.USD in either documented shape: an object keyed by
// currency or an array of blocks with their symbol.
func usdBlock(raw json.RawMessage) (quoteFields, bool) {
	var byCur map[string]quoteFields
	if err := json.Unmarshal(raw, &byCur); err == nil {
		for k, v := range byCur {
			if strings.EqualFold(k, "USD") {
				return v, true
			}
		}
		return quoteFields{}, false
	}
	var list []quoteFields
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, v := range list {
			if strings.EqualFold(v.Symbol, "USD") {
				return v, true
			}
		}
	}
	return quoteFields{}, false
}

// coinRow is one coin of a v3 latest quote.
type coinRow struct {
	ID                        int             `json:"id"`
	Slug                      string          `json:"slug"`
	Symbol                    string          `json:"symbol"`
	CirculatingSupply         num             `json:"circulating_supply"`
	TotalSupply               num             `json:"total_supply"`
	MaxSupply                 num             `json:"max_supply"`
	UnlockedCirculatingSupply num             `json:"unlocked_circulating_supply"`
	UnlockedMarketCap         num             `json:"unlocked_market_cap"`
	TVLRatio                  num             `json:"tvl_ratio"`
	NumMarketPairs            num             `json:"num_market_pairs"`
	CMCRank                   num             `json:"cmc_rank"`
	LastUpdated               string          `json:"last_updated"`
	Quote                     json.RawMessage `json:"quote"`
}

func intPtr(n num) *int {
	if !n.ok {
		return nil
	}
	v := int(n.v)
	return &v
}

func parseTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// UnverifiedSupply is the reason kept beside a supply CoinMarketCap reports
// as 0.
const UnverifiedSupply = "CoinMarketCap reports 0 for this supply: not verified by CoinMarketCap, kept as unknown"

// detail turns one coin row into a QuoteDetail.
func (r coinRow) detail() (QuoteDetail, bool) {
	q, ok := usdBlock(r.Quote)
	if !ok || !q.Price.ok || q.Price.v <= 0 {
		return QuoteDetail{}, false
	}
	d := QuoteDetail{ID: r.ID, Price: q.Price.Ptr(),
		CirculatingSupply: r.CirculatingSupply.positive(), TotalSupply: r.TotalSupply.positive(), MaxSupply: r.MaxSupply.positive(),
		UnlockedCirculatingSupply: r.UnlockedCirculatingSupply.positive(), UnlockedMarketCap: r.UnlockedMarketCap.positive(),
		MarketCap: q.MarketCap.positive(), FullyDilutedMarketCap: q.FullyDilutedMarketCap.positive(),
		MarketCapDominance: q.MarketCapDominance.Ptr(),
		PercentChange1h:    q.PercentChange1h.Ptr(), PercentChange24h: q.PercentChange24h.Ptr(), PercentChange7d: q.PercentChange7d.Ptr(),
		PercentChange30d: q.PercentChange30d.Ptr(), PercentChange60d: q.PercentChange60d.Ptr(), PercentChange90d: q.PercentChange90d.Ptr(),
		Volume24h: q.Volume24h.Ptr(), Volume7d: q.Volume7d.Ptr(), Volume30d: q.Volume30d.Ptr(),
		CexVolume24h: q.CexVolume24h.Ptr(), DexVolume24h: q.DexVolume24h.Ptr(),
		TVLRatio: r.TVLRatio.Ptr(), NumMarketPairs: intPtr(r.NumMarketPairs), CMCRank: intPtr(r.CMCRank),
		QuotedAt: parseTime(q.LastUpdated)}
	if d.QuotedAt == nil {
		d.QuotedAt = parseTime(r.LastUpdated)
	}
	var zero []string
	if r.CirculatingSupply.ok && r.CirculatingSupply.v <= 0 {
		zero = append(zero, "circulating")
	}
	if r.TotalSupply.ok && r.TotalSupply.v <= 0 {
		zero = append(zero, "total")
	}
	if q.MarketCap.ok && q.MarketCap.v <= 0 {
		zero = append(zero, "market cap")
	}
	if len(zero) > 0 {
		d.SupplyNote = strings.Join(zero, ", ") + ": " + UnverifiedSupply
	}
	return d, true
}

// coinRows reads data as an array of coins (v3) or an object keyed by id.
type coinRows []coinRow

func (d *coinRows) UnmarshalJSON(b []byte) error {
	var list []coinRow
	if err := json.Unmarshal(b, &list); err == nil {
		*d = list
		return nil
	}
	var byID map[string]coinRow
	if err := json.Unmarshal(b, &byID); err != nil {
		return err
	}
	keys := make([]string, 0, len(byID))
	for k := range byID {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		*d = append(*d, byID[k])
	}
	return nil
}

// QuotesDetail asks the full latest quote for ids, QuoteBatch a call (the
// same /v3/cryptocurrency/quotes/latest Quotes calls, 1 credit per call at
// this batch size), and fills Quotes' cache with the prices it read, so the
// price loop does not ask again within QuoteTTL.
func (c *Client) QuotesDetail(ctx context.Context, class Class, ids []int) (map[int]QuoteDetail, error) {
	out := map[int]QuoteDetail{}
	if !c.On() {
		return out, ErrOff
	}
	ask := uniqueIDs(ids)
	now := c.now()
	var first error
	for start := 0; start < len(ask); start += QuoteBatch {
		batch := ask[start:min(start+QuoteBatch, len(ask))]
		q := url.Values{"id": {joinIDs(batch)}, "convert": {"USD"}, "skip_invalid": {"true"}}
		var body struct {
			Data coinRows `json:"data"`
		}
		if err := c.get(ctx, class, (len(batch)+249)/250, "/v3/cryptocurrency/quotes/latest", q, &body); err != nil {
			if first == nil {
				first = err
			}
			if errors.Is(err, ErrOff) || isBudget(err) {
				break
			}
			continue
		}
		c.mu.Lock()
		if c.quotes == nil {
			c.quotes = map[int]cachedQuote{}
		}
		for _, r := range body.Data {
			d, ok := r.detail()
			if !ok {
				continue
			}
			out[r.ID] = d
			qt := Quote{ID: r.ID, Slug: r.Slug, Symbol: r.Symbol, Price: *d.Price}
			if d.QuotedAt != nil {
				qt.LastUpdated = *d.QuotedAt
			}
			c.quotes[r.ID] = cachedQuote{q: qt, at: now}
		}
		c.mu.Unlock()
	}
	return out, first
}

func uniqueIDs(ids []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func joinIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

// --- the asset profile ---

// Tag is one of a coin's tags with its group (CATEGORY, PLATFORM, ...).
type Tag struct {
	Slug  string `json:"slug"`
	Name  string `json:"name,omitempty"`
	Group string `json:"group,omitempty"`
}

// Contract is the coin's address on one chain.
type Contract struct {
	Chain   string `json:"chain"`
	Address string `json:"address"`
}

// DescriptionMax is the most of the description that is kept.
const DescriptionMax = 600

// AssetInfo is what /v2/cryptocurrency/info says of one coin. The
// description, tags and self reported figures are the project's own claims,
// not verified by CoinMarketCap.
type AssetInfo struct {
	ID                            int                 `json:"cmc_id"`
	Slug                          string              `json:"slug"`
	Name                          string              `json:"name"`
	Symbol                        string              `json:"symbol"`
	Description                   string              `json:"description,omitempty"`
	Tags                          []Tag               `json:"tags"`
	Category                      string              `json:"category,omitempty"`
	URLs                          map[string][]string `json:"urls"`
	Contracts                     []Contract          `json:"contracts"`
	DateAdded                     *time.Time          `json:"date_added"`
	DateLaunched                  *time.Time          `json:"date_launched"`
	Notice                        string              `json:"notice,omitempty"`
	SelfReportedCirculatingSupply *float64            `json:"self_reported_circulating_supply"`
	SelfReportedMarketCap         *float64            `json:"self_reported_market_cap"`
	SelfReportedTags              []string            `json:"self_reported_tags"`
	InfiniteSupply                *bool               `json:"infinite_supply"`
}

type infoRow struct {
	ID            int                        `json:"id"`
	Name          string                     `json:"name"`
	Symbol        string                     `json:"symbol"`
	Slug          string                     `json:"slug"`
	Category      string                     `json:"category"`
	Description   *string                    `json:"description"`
	DateAdded     string                     `json:"date_added"`
	DateLaunched  *string                    `json:"date_launched"`
	Notice        *string                    `json:"notice"`
	Tags          []string                   `json:"tags"`
	TagNames      []string                   `json:"tag-names"`
	TagGroups     []string                   `json:"tag-groups"`
	URLs          map[string]json.RawMessage `json:"urls"`
	SRCirculating num                        `json:"self_reported_circulating_supply"`
	SRMarketCap   num                        `json:"self_reported_market_cap"`
	SRTags        []string                   `json:"self_reported_tags"`
	Infinite      *bool                      `json:"infinite_supply"`
	Platform      *struct {
		Slug         string `json:"slug"`
		Name         string `json:"name"`
		TokenAddress string `json:"token_address"`
	} `json:"platform"`
	ContractAddress []struct {
		ContractAddress string `json:"contract_address"`
		Platform        struct {
			Name string `json:"name"`
			Coin struct {
				Slug string `json:"slug"`
			} `json:"coin"`
		} `json:"platform"`
	} `json:"contract_address"`
}

// cut shortens s to n characters at a word, with no trailing space.
func cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	t := string(r[:n-1])
	if i := strings.LastIndex(t, " "); i > n/2 {
		t = t[:i]
	}
	return strings.TrimRight(t, " ,;:") + "…"
}

func (r infoRow) info() AssetInfo {
	a := AssetInfo{ID: r.ID, Slug: r.Slug, Name: r.Name, Symbol: r.Symbol, Category: r.Category, URLs: map[string][]string{},
		DateAdded: parseTime(r.DateAdded), SelfReportedCirculatingSupply: r.SRCirculating.positive(),
		SelfReportedMarketCap: r.SRMarketCap.positive(), SelfReportedTags: r.SRTags, InfiniteSupply: r.Infinite,
		Tags: []Tag{}, Contracts: []Contract{}}
	if a.SelfReportedTags == nil {
		a.SelfReportedTags = []string{}
	}
	if r.Description != nil {
		a.Description = cut(*r.Description, DescriptionMax)
	}
	if r.DateLaunched != nil {
		a.DateLaunched = parseTime(*r.DateLaunched)
	}
	if r.Notice != nil {
		a.Notice = cut(*r.Notice, DescriptionMax)
	}
	for i, slug := range r.Tags {
		t := Tag{Slug: slug}
		if i < len(r.TagNames) {
			t.Name = r.TagNames[i]
		}
		if i < len(r.TagGroups) {
			t.Group = r.TagGroups[i]
		}
		a.Tags = append(a.Tags, t)
	}
	for k, raw := range r.URLs {
		var list []string
		if json.Unmarshal(raw, &list) != nil {
			var one string
			if json.Unmarshal(raw, &one) == nil && one != "" {
				list = []string{one}
			}
		}
		var keep []string
		for _, u := range list {
			if u = strings.TrimSpace(u); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				keep = append(keep, u)
			}
		}
		if len(keep) > 0 {
			a.URLs[k] = keep
		}
	}
	seen := map[string]bool{}
	add := func(chain, addr string) {
		chain, addr = strings.TrimSpace(chain), strings.TrimSpace(addr)
		if chain == "" || addr == "" || seen[chain+"|"+addr] {
			return
		}
		seen[chain+"|"+addr] = true
		a.Contracts = append(a.Contracts, Contract{Chain: chain, Address: addr})
	}
	for _, ca := range r.ContractAddress {
		chain := ca.Platform.Coin.Slug
		if chain == "" {
			chain = Slugify(ca.Platform.Name)
		}
		add(chain, ca.ContractAddress)
	}
	if r.Platform != nil {
		add(r.Platform.Slug, r.Platform.TokenAddress)
	}
	return a
}

// infoData reads data keyed by id (the documented shape) or as an array.
type infoData []infoRow

func (d *infoData) UnmarshalJSON(b []byte) error {
	var byID map[string]infoRow
	if err := json.Unmarshal(b, &byID); err == nil {
		keys := make([]string, 0, len(byID))
		for k := range byID {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			*d = append(*d, byID[k])
		}
		return nil
	}
	var list []infoRow
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*d = list
	return nil
}

// Info reads the profiles of ids, QuoteBatch a call (1 credit per 250 coins
// returned, so 1 a call).
func (c *Client) Info(ctx context.Context, class Class, ids []int) (map[int]AssetInfo, error) {
	out := map[int]AssetInfo{}
	if !c.On() {
		return out, ErrOff
	}
	ask := uniqueIDs(ids)
	var first error
	for start := 0; start < len(ask); start += QuoteBatch {
		batch := ask[start:min(start+QuoteBatch, len(ask))]
		q := url.Values{"id": {joinIDs(batch)}, "skip_invalid": {"true"},
			"aux": {"urls,description,tags,platform,date_added,notice"}}
		var body struct {
			Data infoData `json:"data"`
		}
		if err := c.get(ctx, class, (len(batch)+249)/250, "/v2/cryptocurrency/info", q, &body); err != nil {
			if first == nil {
				first = err
			}
			if errors.Is(err, ErrOff) || isBudget(err) {
				break
			}
			continue
		}
		for _, r := range body.Data {
			if r.ID > 0 {
				out[r.ID] = r.info()
			}
		}
	}
	return out, first
}

// --- a year of daily history ---

// HistPoint is one day of /v3/cryptocurrency/quotes/historical.
type HistPoint struct {
	Day               time.Time
	Price             *float64
	MarketCap         *float64
	Volume24h         *float64
	CirculatingSupply *float64
	TotalSupply       *float64
	PercentChange1h   *float64
	PercentChange24h  *float64
	PercentChange7d   *float64
	PercentChange30d  *float64
	SupplyNote        string
	At                time.Time
}

// HistCredits is what a history of n daily points costs: 1 credit per 100
// points returned, rounded up.
func HistCredits(points int) int {
	if points <= 0 {
		return 1
	}
	return (points + 99) / 100
}

// QuotesHistorical reads one coin's daily quotes from start to end (the
// Basic plan keeps one year of daily history). One point a UTC day: the
// first quote of each day, as interval=daily returns.
func (c *Client) QuotesHistorical(ctx context.Context, class Class, id int, start, end time.Time) ([]HistPoint, error) {
	if !c.On() {
		return nil, ErrOff
	}
	if id <= 0 || !end.After(start) {
		return nil, fmt.Errorf("coinmarketcap: no history range for id %d", id)
	}
	days := int(end.Sub(start).Hours()/24) + 1
	q := url.Values{"id": {strconv.Itoa(id)}, "time_start": {start.UTC().Format("2006-01-02")}, "time_end": {end.UTC().Format("2006-01-02")},
		"interval": {"daily"}, "count": {strconv.Itoa(days)}, "convert": {"USD"}}
	var body struct {
		Data map[string]struct {
			ID     int `json:"id"`
			Quotes []struct {
				Timestamp string          `json:"timestamp"`
				Quote     json.RawMessage `json:"quote"`
			} `json:"quotes"`
		} `json:"data"`
	}
	if err := c.get(ctx, class, HistCredits(days), "/v3/cryptocurrency/quotes/historical", q, &body); err != nil {
		return nil, err
	}
	byDay := map[string]HistPoint{}
	for _, coin := range body.Data {
		for _, row := range coin.Quotes {
			b, ok := usdBlock(row.Quote)
			if !ok || !b.Price.ok || b.Price.v <= 0 {
				continue
			}
			at := parseTime(row.Timestamp)
			if at == nil {
				at = parseTime(b.Timestamp)
			}
			if at == nil {
				continue
			}
			day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
			k := day.Format("2006-01-02")
			if _, dup := byDay[k]; dup {
				continue
			}
			p := HistPoint{Day: day, At: *at, Price: b.Price.Ptr(), MarketCap: b.MarketCap.positive(), Volume24h: b.Volume24h.Ptr(),
				CirculatingSupply: b.CirculatingSupply.positive(), TotalSupply: b.TotalSupply.positive(),
				PercentChange1h: b.PercentChange1h.Ptr(), PercentChange24h: b.PercentChange24h.Ptr(),
				PercentChange7d: b.PercentChange7d.Ptr(), PercentChange30d: b.PercentChange30d.Ptr()}
			if (b.CirculatingSupply.ok && b.CirculatingSupply.v <= 0) || (b.MarketCap.ok && b.MarketCap.v <= 0) {
				p.SupplyNote = UnverifiedSupply
			}
			byDay[k] = p
		}
	}
	out := make([]HistPoint, 0, len(byDay))
	for _, p := range byDay {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day.Before(out[j].Day) })
	return out, nil
}

// --- the market regime ---

// Global is /v1/global-metrics/quotes/latest's market wide figures.
type Global struct {
	BTCDominance         *float64   `json:"btc_dominance"`
	ETHDominance         *float64   `json:"eth_dominance"`
	TotalMarketCap       *float64   `json:"total_market_cap"`
	StablecoinMarketCap  *float64   `json:"stablecoin_market_cap"`
	DefiMarketCap        *float64   `json:"defi_market_cap"`
	DerivativesVolume24h *float64   `json:"derivatives_volume_24h"`
	At                   *time.Time `json:"last_updated"`
}

// GlobalLatest reads the market wide figures (1 credit).
func (c *Client) GlobalLatest(ctx context.Context, class Class) (*Global, error) {
	var body struct {
		Data struct {
			BTCDominance         num             `json:"btc_dominance"`
			ETHDominance         num             `json:"eth_dominance"`
			StablecoinMarketCap  num             `json:"stablecoin_market_cap"`
			DefiMarketCap        num             `json:"defi_market_cap"`
			DerivativesVolume24h num             `json:"derivatives_volume_24h"`
			LastUpdated          string          `json:"last_updated"`
			Quote                json.RawMessage `json:"quote"`
		} `json:"data"`
	}
	if err := c.get(ctx, class, 1, "/v1/global-metrics/quotes/latest", url.Values{"convert": {"USD"}}, &body); err != nil {
		return nil, err
	}
	d := body.Data
	g := &Global{BTCDominance: d.BTCDominance.Ptr(), ETHDominance: d.ETHDominance.Ptr(), StablecoinMarketCap: d.StablecoinMarketCap.positive(),
		DefiMarketCap: d.DefiMarketCap.positive(), DerivativesVolume24h: d.DerivativesVolume24h.positive(), At: parseTime(d.LastUpdated)}
	if len(d.Quote) > 0 {
		var byCur map[string]struct {
			TotalMarketCap       num `json:"total_market_cap"`
			StablecoinMarketCap  num `json:"stablecoin_market_cap"`
			DefiMarketCap        num `json:"defi_market_cap"`
			DerivativesVolume24h num `json:"derivatives_volume_24h"`
		}
		if json.Unmarshal(d.Quote, &byCur) == nil {
			if u, ok := byCur["USD"]; ok {
				g.TotalMarketCap = u.TotalMarketCap.positive()
				if v := u.StablecoinMarketCap.positive(); v != nil {
					g.StablecoinMarketCap = v
				}
				if v := u.DefiMarketCap.positive(); v != nil {
					g.DefiMarketCap = v
				}
				if v := u.DerivativesVolume24h.positive(); v != nil {
					g.DerivativesVolume24h = v
				}
			}
		}
	}
	if g.BTCDominance == nil && g.TotalMarketCap == nil {
		return nil, errors.New("coinmarketcap: the global metrics answer held no figures")
	}
	return g, nil
}

// FearGreed is CoinMarketCap's own fear and greed index (a different index
// from alternative.me's).
type FearGreed struct {
	Value int        `json:"value"`
	Label string     `json:"label"`
	At    *time.Time `json:"at"`
}

// FearGreedLatest reads CoinMarketCap's fear and greed index (1 credit).
func (c *Client) FearGreedLatest(ctx context.Context, class Class) (*FearGreed, error) {
	var body struct {
		Data struct {
			Value          num    `json:"value"`
			Classification string `json:"value_classification"`
			UpdateTime     string `json:"update_time"`
		} `json:"data"`
	}
	if err := c.get(ctx, class, 1, "/v3/fear-and-greed/latest", nil, &body); err != nil {
		return nil, err
	}
	v := body.Data.Value
	if !v.ok || v.v < 0 || v.v > 100 {
		return nil, errors.New("coinmarketcap: the fear and greed answer held no value from 0 to 100")
	}
	return &FearGreed{Value: int(math.Round(v.v)), Label: strings.TrimSpace(body.Data.Classification), At: parseTime(body.Data.UpdateTime)}, nil
}

// --- categories ---

// Category is one row of /v1/cryptocurrency/categories.
type Category struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Title           string   `json:"title,omitempty"`
	NumTokens       *int     `json:"num_tokens"`
	MarketCap       *float64 `json:"market_cap"`
	MarketCapChange *float64 `json:"market_cap_change"`
	Volume          *float64 `json:"volume"`
	VolumeChange    *float64 `json:"volume_change"`
	AvgPriceChange  *float64 `json:"avg_price_change"`
}

// CategoryLimit is the categories one snapshot asks for.
const CategoryLimit = 1000

// CategoriesCredits is what a categories call is reserved at: 1 a request
// and 1 per 200 coins returned (the documented rule); the answer settles it.
const CategoriesCredits = 2

// Categories reads every category with its market figures.
func (c *Client) Categories(ctx context.Context, class Class, limit int) ([]Category, error) {
	if limit <= 0 {
		limit = CategoryLimit
	}
	var body struct {
		Data []struct {
			ID              json.RawMessage `json:"id"`
			Name            string          `json:"name"`
			Title           string          `json:"title"`
			NumTokens       num             `json:"num_tokens"`
			MarketCap       num             `json:"market_cap"`
			MarketCapChange num             `json:"market_cap_change"`
			Volume          num             `json:"volume"`
			VolumeChange    num             `json:"volume_change"`
			AvgPriceChange  num             `json:"avg_price_change"`
		} `json:"data"`
	}
	if err := c.get(ctx, class, CategoriesCredits, "/v1/cryptocurrency/categories", url.Values{"start": {"1"}, "limit": {strconv.Itoa(limit)}}, &body); err != nil {
		return nil, err
	}
	var out []Category
	for _, r := range body.Data {
		id := strings.Trim(strings.TrimSpace(string(r.ID)), `"`)
		if id == "" || id == "null" || strings.TrimSpace(r.Name) == "" {
			continue
		}
		out = append(out, Category{ID: id, Name: strings.TrimSpace(r.Name), Title: strings.TrimSpace(r.Title), NumTokens: intPtr(r.NumTokens),
			MarketCap: r.MarketCap.positive(), MarketCapChange: r.MarketCapChange.Ptr(), Volume: r.Volume.positive(),
			VolumeChange: r.VolumeChange.Ptr(), AvgPriceChange: r.AvgPriceChange.Ptr()})
	}
	return out, nil
}

// --- price performance ---

// Performance is one period of /v2/cryptocurrency/price-performance-stats.
type Performance struct {
	Period        string   `json:"period"`
	Open          *float64 `json:"open"`
	High          *float64 `json:"high"`
	Low           *float64 `json:"low"`
	Close         *float64 `json:"close"`
	PercentChange *float64 `json:"percent_change"`
}

// PricePerformance reads the all time and yearly highs and lows of one coin
// (1 credit per 250 coins). Off the Basic plan it is refused (and costs
// nothing); the probe records which.
func (c *Client) PricePerformance(ctx context.Context, class Class, id int, periods string) ([]Performance, error) {
	if periods == "" {
		periods = "all_time,365d,90d,30d"
	}
	var body struct {
		Data map[string]struct {
			Periods map[string]struct {
				Quote map[string]struct {
					Open          num `json:"open"`
					High          num `json:"high"`
					Low           num `json:"low"`
					Close         num `json:"close"`
					PercentChange num `json:"percent_change"`
				} `json:"quote"`
			} `json:"periods"`
		} `json:"data"`
	}
	q := url.Values{"id": {strconv.Itoa(id)}, "time_period": {periods}, "convert": {"USD"}}
	if err := c.get(ctx, class, 1, "/v2/cryptocurrency/price-performance-stats/latest", q, &body); err != nil {
		return nil, err
	}
	var out []Performance
	for _, coin := range body.Data {
		for name, p := range coin.Periods {
			u, ok := p.Quote["USD"]
			if !ok {
				continue
			}
			out = append(out, Performance{Period: name, Open: u.Open.Ptr(), High: u.High.Ptr(), Low: u.Low.Ptr(), Close: u.Close.Ptr(),
				PercentChange: u.PercentChange.Ptr()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period < out[j].Period })
	return out, nil
}

// Jobs the credits are counted under (cmc_credit_jobs.job).
const (
	JobPrices     = "price fallback"
	JobIDMap      = "id map"
	JobDex        = "DEX prices"
	JobDaily      = "daily quotes"
	JobRegime     = "market regime"
	JobCategories = "categories"
	JobInfo       = "asset profiles"
	JobBackfill   = "history backfill"
	JobProbe      = "plan probe"
)

// jobName is the job ctx names, or the one the path belongs to.
func jobName(ctx context.Context, path string) string {
	if j := JobOf(ctx); j != "" {
		return j
	}
	switch {
	case strings.Contains(path, "/cryptocurrency/map"):
		return JobIDMap
	case strings.Contains(path, "/dex/"):
		return JobDex
	case strings.Contains(path, "/quotes/latest"):
		return JobPrices
	}
	return path
}
