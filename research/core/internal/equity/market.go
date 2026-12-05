package equity

// Market data for the stock themes and the stock safety check
//. The sources
// and their rules:
//
//   - Yahoo chart JSON (unofficial, against its terms for heavy automated
//     use): daily history only, for the ETFs the themes measure and the
//     stocks already in a theme or the pipeline. One call every 2 seconds
//     (the pseudo host "yahoo-history" in clients.sharedRates), each counted
//     in api_calls under YahooQuotaHost with a daily ceiling, each answer
//     cached 6 hours in memory; the theme scan keeps what it read in
//     theme_member_daily, so a series is read in full once and topped up
//     with a month afterwards. Nothing gates or scores on Yahoo alone where
//     SEC or FMP can confirm the number.
//   - SEC EDGAR (free, declared User-Agent, 4 a second per host): the fund
//     list (company_tickers_mf.json: every ETF's trust CIK and series id),
//     the shares outstanding frame (XBRL frames, one call for every filer,
//     cached a week) with the company concept as the fallback, the ETFs'
//     holdings from their latest N-PORT-P filing (holdings by name and
//     CUSIP, matched to tickers by name against the SEC ticker table), the
//     submissions record, and full text search for going concern language.
//   - FMP free key (the shared daily count, package quota): the profile
//     (price, market cap, average volume, ETF and fund flags; cached a week),
//     the earnings calendar (one call a day) and the biggest gainers and most
//     active lists (one call each a day).

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// YahooQuotaHost is the api_calls row the Yahoo history calls are counted
// under, and YahooDailyCeiling the most the core makes in a UTC day: the
// stock theme scan (about 35 ETFs and benchmarks, then the members of the
// themes that matter) and the stock safety check (one per stock find).
const (
	YahooQuotaHost    = "yahoo-history"
	YahooDailyCeiling = 200
)

// Cache lifetimes.
const (
	HistoryTTL  = 6 * time.Hour
	FundsTTL    = 7 * 24 * time.Hour
	SharesTTL   = 7 * 24 * time.Hour
	HoldingsTTL = 7 * 24 * time.Hour
	EarningsTTL = 12 * time.Hour
	MoversTTL   = 6 * time.Hour
)

type marketCache struct {
	hist     map[string]cached[History]
	funds    map[string]Fund
	fundsAt  time.Time
	frames   map[string]cached[map[string]Shares] // period -> cik -> shares
	concept  map[string]cached[*Shares]
	holdings map[string]cached[HoldingsSet]
	earnings map[string]cached[[]Earning]
	movers   map[string]cached[[]Mover]
}

// DayBar is one trading day: the close (split adjusted by Yahoo) and the
// share volume.
type DayBar struct {
	Day    time.Time `json:"day"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
}

// Split is one split event; a reverse split has more old shares than new.
type Split struct {
	Day         time.Time `json:"day"`
	Numerator   float64   `json:"numerator"`
	Denominator float64   `json:"denominator"`
}

// Reverse reports a reverse split (for example 1 for 10).
func (s Split) Reverse() bool { return s.Numerator > 0 && s.Denominator > s.Numerator }

// History is one ticker's daily bars as Yahoo's chart JSON gives them.
type History struct {
	Ticker         string    `json:"ticker"`
	Exchange       string    `json:"exchange"`
	InstrumentType string    `json:"instrument_type"`
	Currency       string    `json:"currency"`
	Bars           []DayBar  `json:"bars"`
	Splits         []Split   `json:"splits"`
	URL            string    `json:"url"`
	FetchedAt      time.Time `json:"fetched_at"`
}

// Last is the newest bar.
func (h History) Last() (DayBar, bool) {
	if len(h.Bars) == 0 {
		return DayBar{}, false
	}
	return h.Bars[len(h.Bars)-1], true
}

// DollarVolume is the average close times volume over the last n bars.
func (h History) DollarVolume(n int) (float64, bool) {
	if n <= 0 || len(h.Bars) < n {
		return 0, false
	}
	sum := 0.0
	for _, b := range h.Bars[len(h.Bars)-n:] {
		sum += b.Close * b.Volume
	}
	return sum / float64(n), true
}

// ReverseSplitSince is the newest reverse split on or after since.
func (h History) ReverseSplitSince(since time.Time) (Split, bool) {
	var out Split
	ok := false
	for _, s := range h.Splits {
		if s.Reverse() && !s.Day.Before(since) && (!ok || s.Day.After(out.Day)) {
			out, ok = s, true
		}
	}
	return out, ok
}

// ErrNoAllowance is a call the day's count refused.
var ErrNoAllowance = fmt.Errorf("today's allowance for this source is used up")

func (c *Client) yahooRoot() string {
	if c.YahooBase != "" {
		return c.YahooBase
	}
	return "https://query1.finance.yahoo.com"
}

type yahooChart struct {
	Chart struct {
		Result []struct {
			Meta struct {
				ExchangeName   string `json:"exchangeName"`
				InstrumentType string `json:"instrumentType"`
				Currency       string `json:"currency"`
				GMTOffset      int64  `json:"gmtoffset"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close  []*float64 `json:"close"`
					Volume []*float64 `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
			Events struct {
				Splits map[string]struct {
					Date        int64   `json:"date"`
					Numerator   float64 `json:"numerator"`
					Denominator float64 `json:"denominator"`
				} `json:"splits"`
			} `json:"events"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// localDay is a timestamp's calendar day on the exchange's clock.
func localDay(ts, offset int64) time.Time {
	t := time.Unix(ts+offset, 0).UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ParseYahooChart reads a chart JSON body into a History.
func ParseYahooChart(ticker string, body []byte) (History, error) {
	var ch yahooChart
	if err := json.Unmarshal(body, &ch); err != nil {
		return History{}, err
	}
	if ch.Chart.Error != nil {
		return History{}, fmt.Errorf("yahoo: %s %s", ch.Chart.Error.Code, ch.Chart.Error.Description)
	}
	if len(ch.Chart.Result) == 0 {
		return History{}, fmt.Errorf("yahoo: no result for %s", ticker)
	}
	r := ch.Chart.Result[0]
	h := History{Ticker: strings.ToUpper(ticker), Exchange: r.Meta.ExchangeName, InstrumentType: r.Meta.InstrumentType, Currency: r.Meta.Currency}
	var q struct {
		Close  []*float64
		Volume []*float64
	}
	if len(r.Indicators.Quote) > 0 {
		q.Close, q.Volume = r.Indicators.Quote[0].Close, r.Indicators.Quote[0].Volume
	}
	byDay := map[time.Time]DayBar{}
	for i, ts := range r.Timestamp {
		if i >= len(q.Close) || q.Close[i] == nil || *q.Close[i] <= 0 {
			continue
		}
		v := 0.0
		if i < len(q.Volume) && q.Volume[i] != nil {
			v = *q.Volume[i]
		}
		d := localDay(ts, r.Meta.GMTOffset)
		byDay[d] = DayBar{Day: d, Close: *q.Close[i], Volume: v} // the last point of a day wins
	}
	for _, b := range byDay {
		h.Bars = append(h.Bars, b)
	}
	sort.Slice(h.Bars, func(i, j int) bool { return h.Bars[i].Day.Before(h.Bars[j].Day) })
	for _, s := range r.Events.Splits {
		h.Splits = append(h.Splits, Split{Day: localDay(s.Date, r.Meta.GMTOffset), Numerator: s.Numerator, Denominator: s.Denominator})
	}
	sort.Slice(h.Splits, func(i, j int) bool { return h.Splits[i].Day.Before(h.Splits[j].Day) })
	return h, nil
}

// YahooTicker is how Yahoo writes a share class (BRK-B for BRK.B).
func YahooTicker(t string) string {
	return strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(t)), ".", "-")
}

// History reads a ticker's daily bars and splits for a range Yahoo knows
// (1mo, 3mo, 1y, 2y). One call, counted and spaced, cached 6 hours.
func (c *Client) History(ctx context.Context, ticker, rng string) (History, error) {
	t := YahooTicker(ticker)
	key := t + "|" + rng
	c.mu.Lock()
	if h, ok := c.market.hist[key]; ok && c.now().Sub(h.at) < HistoryTTL {
		c.mu.Unlock()
		return h.val, nil
	}
	c.mu.Unlock()
	if c.YahooQuota != nil && !c.YahooQuota(ctx) {
		return History{}, fmt.Errorf("yahoo history: %w", ErrNoAllowance)
	}
	if c.Wait != nil {
		if err := c.Wait(ctx, YahooQuotaHost); err != nil {
			return History{}, err
		}
	}
	u := c.yahooRoot() + "/v8/finance/chart/" + url.PathEscape(t) + "?range=" + url.QueryEscape(rng) + "&interval=1d&events=splits"
	body, err := c.raw(ctx, u, map[string]string{"User-Agent": "Mozilla/5.0 (mandate-research)", "Accept": "application/json"})
	if err != nil {
		return History{}, err
	}
	h, err := ParseYahooChart(t, body)
	if err != nil {
		return History{}, err
	}
	h.URL, h.FetchedAt = u, c.now().UTC()
	c.mu.Lock()
	if c.market.hist == nil {
		c.market.hist = map[string]cached[History]{}
	}
	c.market.hist[key] = cached[History]{c.now(), h}
	c.mu.Unlock()
	return h, nil
}

// raw is a GET that returns the body; headers win over the defaults.
func (c *Client) raw(ctx context.Context, u string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 25 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", redact(u), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: http %d", redact(u), resp.StatusCode)
	}
	return body, nil
}

// secRaw is a sec.gov GET with the declared User-Agent, spaced per host.
func (c *Client) secRaw(ctx context.Context, u string) ([]byte, error) {
	if strings.TrimSpace(c.UA) == "" {
		return nil, ErrNoUserAgent
	}
	if c.Wait != nil {
		if pu, err := url.Parse(u); err == nil {
			if err := c.Wait(ctx, pu.Hostname()); err != nil {
				return nil, err
			}
		}
	}
	return c.raw(ctx, u, map[string]string{"User-Agent": c.UA, "Accept": "application/json, application/xml, text/xml, */*"})
}

// Fund is one ETF or mutual fund class in EDGAR's fund list.
type Fund struct {
	CIK      string `json:"cik"`
	SeriesID string `json:"series_id"`
	ClassID  string `json:"class_id"`
}

// Funds is EDGAR's fund ticker list (company_tickers_mf.json), read at most
// once a week: every ETF's trust CIK and series id. A ticker in it is a fund,
// never an operating company.
func (c *Client) Funds(ctx context.Context) (map[string]Fund, error) {
	c.mu.Lock()
	if c.market.funds != nil && c.now().Sub(c.market.fundsAt) < FundsTTL {
		f := c.market.funds
		c.mu.Unlock()
		return f, nil
	}
	c.mu.Unlock()
	var raw struct {
		Fields []string `json:"fields"`
		Data   [][]any  `json:"data"`
	}
	if err := c.get(ctx, c.SECWWW+"/files/company_tickers_mf.json", true, &raw); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, f := range raw.Fields {
		idx[f] = i
	}
	str := func(row []any, k string) string {
		i, ok := idx[k]
		if !ok || i >= len(row) || row[i] == nil {
			return ""
		}
		switch v := row[i].(type) {
		case float64:
			return strconv.FormatInt(int64(v), 10)
		case string:
			return v
		}
		return fmt.Sprint(row[i])
	}
	out := map[string]Fund{}
	for _, row := range raw.Data {
		t := strings.ToUpper(str(row, "symbol"))
		if t == "" {
			continue
		}
		if _, dup := out[t]; !dup {
			out[t] = Fund{CIK: str(row, "cik"), SeriesID: str(row, "seriesId"), ClassID: str(row, "classId")}
		}
	}
	c.mu.Lock()
	c.market.funds, c.market.fundsAt = out, c.now()
	c.mu.Unlock()
	return out, nil
}

// Shares is a company's shares outstanding as filed, with where it came from.
type Shares struct {
	Shares float64 `json:"shares"`
	AsOf   string  `json:"as_of"`
	Source string  `json:"source"`
	URL    string  `json:"url"`
}

// FramePeriods are the two newest quarter ends at least 50 days before now,
// as XBRL frames name instants (CY2026Q2I), newest first: filers have had
// time to report them.
func FramePeriods(now time.Time) []string {
	t := now.UTC().AddDate(0, 0, -50)
	q := (int(t.Month())-1)/3 + 1
	y := t.Year()
	// the quarter that has ended on or before t
	end := time.Date(y, time.Month(q*3)+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	if end.After(t) {
		q--
		if q == 0 {
			q, y = 4, y-1
		}
	}
	var out []string
	for i := 0; i < 2; i++ {
		out = append(out, fmt.Sprintf("CY%dQ%dI", y, q))
		q--
		if q == 0 {
			q, y = 4, y-1
		}
	}
	return out
}

func (c *Client) frame(ctx context.Context, period string) (map[string]Shares, error) {
	c.mu.Lock()
	if f, ok := c.market.frames[period]; ok && c.now().Sub(f.at) < SharesTTL {
		c.mu.Unlock()
		return f.val, nil
	}
	c.mu.Unlock()
	u := c.SECData + "/api/xbrl/frames/dei/EntityCommonStockSharesOutstanding/shares/" + period + ".json"
	var raw struct {
		Data []struct {
			CIK float64 `json:"cik"`
			End string  `json:"end"`
			Val float64 `json:"val"`
		} `json:"data"`
	}
	if err := c.get(ctx, u, true, &raw); err != nil {
		return nil, err
	}
	out := map[string]Shares{}
	for _, r := range raw.Data {
		if r.Val > 0 {
			out[strconv.FormatInt(int64(r.CIK), 10)] = Shares{Shares: r.Val, AsOf: r.End, Source: "sec_frames " + period, URL: u}
		}
	}
	c.mu.Lock()
	if c.market.frames == nil {
		c.market.frames = map[string]cached[map[string]Shares]{}
	}
	c.market.frames[period] = cached[map[string]Shares]{c.now(), out}
	c.mu.Unlock()
	return out, nil
}

// SharesOutstanding is a filer's shares outstanding from the cover page
// fact dei:EntityCommonStockSharesOutstanding: the quarterly frame first
// (one call for every filer, cached a week), then the company's own concept
// for filers the frame leaves out (annual filers, a cover date off the
// quarter). Companies that report shares per class only (two classes of
// common) have no undimensioned fact: an error, and the market cap then
// rests on the FMP profile.
func (c *Client) SharesOutstanding(ctx context.Context, cik string) (Shares, error) {
	k := TrimCIK(cik)
	if k == "" {
		return Shares{}, fmt.Errorf("%q is not a CIK", cik)
	}
	var lastErr error
	for _, p := range FramePeriods(c.now()) {
		f, err := c.frame(ctx, p)
		if err != nil {
			lastErr = err
			continue
		}
		if s, ok := f[k]; ok {
			return s, nil
		}
	}
	c.mu.Lock()
	if s, ok := c.market.concept[k]; ok && c.now().Sub(s.at) < SharesTTL {
		c.mu.Unlock()
		if s.val == nil {
			return Shares{}, fmt.Errorf("SEC has no undimensioned shares outstanding for CIK %s", k)
		}
		return *s.val, nil
	}
	c.mu.Unlock()
	u := c.SECData + "/api/xbrl/companyconcept/CIK" + PadCIK(k) + "/dei/EntityCommonStockSharesOutstanding.json"
	var raw struct {
		Units map[string][]struct {
			End  string  `json:"end"`
			Val  float64 `json:"val"`
			Form string  `json:"form"`
		} `json:"units"`
	}
	err := c.get(ctx, u, true, &raw)
	var out *Shares
	if err == nil {
		rows := raw.Units["shares"]
		sort.Slice(rows, func(i, j int) bool { return rows[i].End < rows[j].End })
		if n := len(rows); n > 0 && rows[n-1].Val > 0 {
			end, perr := time.Parse("2006-01-02", rows[n-1].End)
			if perr == nil && c.now().Sub(end) < 400*24*time.Hour {
				out = &Shares{Shares: rows[n-1].Val, AsOf: rows[n-1].End, Source: "sec_concept " + rows[n-1].Form, URL: u}
			}
		}
	} else if !strings.Contains(err.Error(), "http 404") {
		if lastErr == nil {
			lastErr = err
		}
		return Shares{}, lastErr
	}
	c.mu.Lock()
	if c.market.concept == nil {
		c.market.concept = map[string]cached[*Shares]{}
	}
	c.market.concept[k] = cached[*Shares]{c.now(), out}
	c.mu.Unlock()
	if out == nil {
		return Shares{}, fmt.Errorf("SEC has no current undimensioned shares outstanding for CIK %s", k)
	}
	return *out, nil
}

// Holding is one position of an ETF's N-PORT filing.
type Holding struct {
	Name     string  `json:"name"`
	CUSIP    string  `json:"cusip,omitempty"`
	Country  string  `json:"country,omitempty"`
	AssetCat string  `json:"asset_cat,omitempty"`
	Pct      float64 `json:"pct"`
	Ticker   string  `json:"ticker,omitempty"`
}

// HoldingsSet is an ETF's equity holdings, largest first, with the US
// listed ones matched to their tickers.
type HoldingsSet struct {
	ETF       string    `json:"etf"`
	SeriesID  string    `json:"series_id"`
	Filed     string    `json:"filed"`
	URL       string    `json:"url"`
	Holdings  []Holding `json:"holdings"`
	Unmatched int       `json:"unmatched"`
}

var filingHref = regexp.MustCompile(`<filing-href>([^<]+)</filing-href>`)
var filingDate = regexp.MustCompile(`<filing-date>([^<]+)</filing-date>`)

type nport struct {
	Invest []struct {
		Name     string `xml:"name"`
		CUSIP    string `xml:"cusip"`
		Pct      string `xml:"pctVal"`
		AssetCat string `xml:"assetCat"`
		Country  string `xml:"invCountry"`
	} `xml:"formData>invstOrSecs>invstOrSec"`
}

// ParseNPORT reads an N-PORT-P primary_doc.xml into its holdings, largest
// first (equity only when equityOnly).
func ParseNPORT(body []byte, equityOnly bool) ([]Holding, error) {
	var doc nport
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var out []Holding
	for _, x := range doc.Invest {
		if equityOnly && x.AssetCat != "EC" {
			continue
		}
		p, _ := strconv.ParseFloat(strings.TrimSpace(x.Pct), 64)
		out = append(out, Holding{Name: strings.TrimSpace(x.Name), CUSIP: strings.TrimSpace(x.CUSIP), Pct: p, AssetCat: x.AssetCat, Country: x.Country})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pct > out[j].Pct })
	return out, nil
}

// ETFHoldings reads an ETF's largest equity holdings from its newest
// N-PORT-P filing on EDGAR (the series' filing list, then the filing's
// primary_doc.xml; two sec.gov calls, cached a week) and matches each to a
// ticker listed on Nasdaq, NYSE or Cboe by its company name. N-PORT names
// holdings by name and CUSIP, not ticker, and EDGAR has no CUSIP map, so a
// name that matches no listed company or several (a foreign listing, an
// odd spelling) is left without a ticker and counted in Unmatched.
func (c *Client) ETFHoldings(ctx context.Context, etf string, top int) (HoldingsSet, error) {
	t := strings.ToUpper(strings.TrimSpace(etf))
	c.mu.Lock()
	if h, ok := c.market.holdings[t]; ok && c.now().Sub(h.at) < HoldingsTTL {
		c.mu.Unlock()
		return h.val, nil
	}
	c.mu.Unlock()
	funds, err := c.Funds(ctx)
	if err != nil {
		return HoldingsSet{}, err
	}
	f, ok := funds[t]
	if !ok || f.SeriesID == "" {
		return HoldingsSet{}, fmt.Errorf("%s is not in EDGAR's fund list", t)
	}
	list := c.SECWWW + "/cgi-bin/browse-edgar?action=getcompany&CIK=" + url.QueryEscape(f.SeriesID) + "&type=NPORT-P&dateb=&owner=include&count=5&output=atom"
	atom, err := c.secRaw(ctx, list)
	if err != nil {
		return HoldingsSet{}, err
	}
	m := filingHref.FindSubmatch(atom)
	if m == nil {
		return HoldingsSet{}, fmt.Errorf("no N-PORT-P filing listed for %s (%s)", t, f.SeriesID)
	}
	idx := strings.TrimSpace(string(m[1]))
	filed := ""
	if d := filingDate.FindSubmatch(atom); d != nil {
		filed = string(d[1])
	}
	doc := idx[:strings.LastIndex(idx, "/")+1] + "primary_doc.xml"
	if c.SECWWW != "https://www.sec.gov" && strings.HasPrefix(doc, "https://www.sec.gov") {
		doc = c.SECWWW + strings.TrimPrefix(doc, "https://www.sec.gov") // tests
	}
	body, err := c.secRaw(ctx, doc)
	if err != nil {
		return HoldingsSet{}, err
	}
	hs, err := ParseNPORT(body, true)
	if err != nil {
		return HoldingsSet{}, fmt.Errorf("%s N-PORT: %w", t, err)
	}
	set := HoldingsSet{ETF: t, SeriesID: f.SeriesID, Filed: filed, URL: doc}
	for _, h := range hs {
		if top > 0 && len(set.Holdings) >= top {
			break
		}
		h.Ticker, _ = c.TickerByName(ctx, h.Name)
		if h.Ticker == "" {
			set.Unmatched++
		}
		set.Holdings = append(set.Holdings, h)
	}
	c.mu.Lock()
	if c.market.holdings == nil {
		c.market.holdings = map[string]cached[HoldingsSet]{}
	}
	c.market.holdings[t] = cached[HoldingsSet]{c.now(), set}
	c.mu.Unlock()
	return set, nil
}

// suffixWords are the words company names differ by between filings.
var suffixWords = map[string]bool{"INC": true, "INCORPORATED": true, "CORP": true, "CORPORATION": true, "CO": true, "COMPANY": true,
	"LTD": true, "LIMITED": true, "PLC": true, "SA": true, "NV": true, "AG": true, "SE": true, "HOLDINGS": true, "HOLDING": true,
	"GROUP": true, "THE": true, "CLASS": true, "CL": true, "A": true, "B": true, "C": true, "ADR": true, "SPONSORED": true, "NEW": true,
	"LP": true, "LLC": true, "TRUST": true, "DEL": true, "ORD": true, "SHS": true, "DE": true, "MD": true, "NY": true, "NJ": true}

var nonAlnum = regexp.MustCompile(`[^A-Z0-9 ]+`)
var stateSuffix = regexp.MustCompile(`/[A-Z]{2,}/?`)

// NormName is a company name reduced for matching: upper case, no
// punctuation, no state suffix (/DE/), no legal form words.
func NormName(s string) string {
	s = strings.ToUpper(strings.ReplaceAll(s, "&amp;", "&"))
	s = stateSuffix.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&", " AND ")
	s = nonAlnum.ReplaceAllString(s, " ")
	var keep []string
	for _, w := range strings.Fields(s) {
		if !suffixWords[w] {
			keep = append(keep, w)
		}
	}
	return strings.Join(keep, " ")
}

func majorExchange(ex string) bool {
	switch strings.ToUpper(strings.TrimSpace(ex)) {
	case "NASDAQ", "NYSE", "CBOE", "NYSE AMERICAN", "AMEX":
		return true
	}
	return false
}

// TickerByName finds the one company listed on a major US exchange whose
// name matches; "" when none or several do.
func (c *Client) TickerByName(ctx context.Context, name string) (string, error) {
	if _, err := c.tickerTable(ctx); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ts := c.byName[NormName(name)]
	if len(ts) != 1 {
		return "", nil
	}
	return ts[0], nil
}

// Listing is a ticker's row in EDGAR's ticker table.
func (c *Client) Listing(ctx context.Context, ticker string) (cik, name, exchange string, ok bool, err error) {
	table, err := c.tickerTable(ctx)
	if err != nil {
		return "", "", "", false, err
	}
	t := strings.ToUpper(strings.TrimSpace(ticker))
	r, ok := table[t]
	if !ok {
		r, ok = table[strings.ReplaceAll(t, ".", "-")]
	}
	return TrimCIK(r.CIK), r.Name, r.Exchange, ok, nil
}

// Profile is FMP's company profile as the safety check and the theme scan
// read it, with when it was fetched (it is cached a week).
type Profile struct {
	Symbol            string    `json:"symbol"`
	Name              string    `json:"name"`
	Exchange          string    `json:"exchange"`
	Sector            string    `json:"sector"`
	Industry          string    `json:"industry"`
	Price             float64   `json:"price"`
	MarketCap         float64   `json:"market_cap"`
	AverageVolume     float64   `json:"average_volume"`
	IsETF             bool      `json:"is_etf"`
	IsFund            bool      `json:"is_fund"`
	IsADR             bool      `json:"is_adr"`
	IsActivelyTrading *bool     `json:"is_actively_trading"`
	FetchedAt         time.Time `json:"fetched_at"`
	URL               string    `json:"url"`
}

// ErrNoFMP is an FMP read that was not made: no key, or no call left today.
var ErrNoFMP = fmt.Errorf("FMP not read: no key, or no FMP call left today")

// FMPProfile is one profile (one counted FMP call at most a week).
func (c *Client) FMPProfile(ctx context.Context, ticker string) (*Profile, error) {
	p, err := c.profileOf(ctx, ticker)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNoFMP
	}
	at := c.now()
	c.mu.Lock()
	if x, ok := c.profiles[strings.ToUpper(ticker)]; ok {
		at = x.at
	}
	c.mu.Unlock()
	return &Profile{Symbol: p.Symbol, Name: p.CompanyName, Exchange: p.Exchange, Sector: p.Sector, Industry: p.Industry,
		Price: p.Price, MarketCap: p.MarketCap, AverageVolume: p.AverageVolume, IsETF: p.IsETF, IsFund: p.IsFund, IsADR: p.IsADR,
		IsActivelyTrading: p.IsActivelyTrading, FetchedAt: at.UTC(), URL: "https://financialmodelingprep.com/stable/profile?symbol=" + url.QueryEscape(strings.ToUpper(ticker))}, nil
}

// Earning is one row of FMP's earnings calendar.
type Earning struct {
	Symbol       string   `json:"symbol"`
	Date         string   `json:"date"`
	EPSActual    *float64 `json:"epsActual"`
	EPSEstimated *float64 `json:"epsEstimated"`
}

// Surprise is the EPS beat in percent of the estimate's size; false when
// either number is missing or the estimate is zero.
func (e Earning) Surprise() (float64, bool) {
	if e.EPSActual == nil || e.EPSEstimated == nil || *e.EPSEstimated == 0 {
		return 0, false
	}
	est := *e.EPSEstimated
	if est < 0 {
		est = -est
	}
	return (*e.EPSActual - *e.EPSEstimated) / est * 100, true
}

func (c *Client) fmpList(ctx context.Context, path string, out any) error {
	if c.FMPKey == "" {
		return ErrNoFMP
	}
	if c.Quota != nil && !c.Quota(ctx) {
		return ErrNoFMP
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return c.get(ctx, c.FMPBase+path+sep+"apikey="+url.QueryEscape(c.FMPKey), false, out)
}

// EarningsCalendar is FMP's earnings calendar between two days (one
// counted call, cached 12 hours).
func (c *Client) EarningsCalendar(ctx context.Context, from, to time.Time) ([]Earning, error) {
	key := from.Format("2006-01-02") + "|" + to.Format("2006-01-02")
	c.mu.Lock()
	if e, ok := c.market.earnings[key]; ok && c.now().Sub(e.at) < EarningsTTL {
		c.mu.Unlock()
		return e.val, nil
	}
	c.mu.Unlock()
	var rows []Earning
	if err := c.fmpList(ctx, "/stable/earnings-calendar?from="+from.Format("2006-01-02")+"&to="+to.Format("2006-01-02"), &rows); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.market.earnings == nil {
		c.market.earnings = map[string]cached[[]Earning]{}
	}
	c.market.earnings[key] = cached[[]Earning]{c.now(), rows}
	c.mu.Unlock()
	return rows, nil
}

// Mover is one row of FMP's biggest gainers or most active lists.
type Mover struct {
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changesPercentage"`
	Exchange  string  `json:"exchange"`
}

// Movers is one of FMP's free lists, biggest-gainers or most-actives (one
// counted call, cached 6 hours).
func (c *Client) Movers(ctx context.Context, list string) ([]Mover, error) {
	if list != "biggest-gainers" && list != "most-actives" {
		return nil, fmt.Errorf("unknown FMP list %q", list)
	}
	c.mu.Lock()
	if m, ok := c.market.movers[list]; ok && c.now().Sub(m.at) < MoversTTL {
		c.mu.Unlock()
		return m.val, nil
	}
	c.mu.Unlock()
	var rows []Mover
	if err := c.fmpList(ctx, "/stable/"+list, &rows); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.market.movers == nil {
		c.market.movers = map[string]cached[[]Mover]{}
	}
	c.market.movers[list] = cached[[]Mover]{c.now(), rows}
	c.mu.Unlock()
	return rows, nil
}

// FullText counts filings of a company that carry a phrase, from EDGAR full
// text search (efts.sec.gov, sec.gov hosted and unofficial; the same
// User-Agent and pace rules).
func (c *Client) FullText(ctx context.Context, cik, phrase string, forms []string, since, until time.Time) (hits int, forms2 []string, u string, err error) {
	root := c.SECEFTS
	if root == "" {
		root = "https://efts.sec.gov"
	}
	q := url.Values{}
	q.Set("q", `"`+phrase+`"`)
	q.Set("forms", strings.Join(forms, ","))
	q.Set("ciks", PadCIK(cik))
	q.Set("dateRange", "custom")
	q.Set("startdt", since.Format("2006-01-02"))
	q.Set("enddt", until.Format("2006-01-02"))
	u = root + "/LATEST/search-index?" + q.Encode()
	var raw struct {
		Hits struct {
			Total struct {
				Value int `json:"value"`
			} `json:"total"`
			Hits []struct {
				Source struct {
					Form     string `json:"form"`
					FileDate string `json:"file_date"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err = c.get(ctx, u, true, &raw); err != nil {
		return 0, nil, u, err
	}
	for _, h := range raw.Hits.Hits {
		forms2 = append(forms2, h.Source.Form+" "+h.Source.FileDate)
	}
	return raw.Hits.Total.Value, forms2, u, nil
}

// Company is the submissions record's facts the safety check reads.
type Company struct {
	CIK            string   `json:"cik"`
	Name           string   `json:"name"`
	SIC            string   `json:"sic"`
	SICDescription string   `json:"sic_description"`
	EntityType     string   `json:"entity_type"`
	Exchanges      []string `json:"exchanges"`
	Filings        []Filing `json:"filings"`
	URL            string   `json:"url"`
}

// CompanyRecord is a filer's submissions record (cached an hour).
func (c *Client) CompanyRecord(ctx context.Context, cik string) (Company, error) {
	s, err := c.submissions(ctx, cik)
	if err != nil {
		return Company{}, err
	}
	fs, _ := c.Filings(ctx, cik, nil, 0)
	return Company{CIK: TrimCIK(cik), Name: s.Name, SIC: s.SIC, SICDescription: s.SICDescription, EntityType: s.EntityType,
		Exchanges: s.Exchanges, Filings: fs, URL: c.SECData + "/submissions/CIK" + PadCIK(cik) + ".json"}, nil
}
