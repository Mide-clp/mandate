// Package equity is a stock's identity and filings. A ticker resolves to its SEC CIK, legal name, exchange and SIC
// industry from EDGAR (company_tickers_exchange.json, then the company's
// submissions record), and to its sector and industry from one FMP profile
// call. The identity is written to the subject (chain = the listing's ISO
// MIC, meta = cik, exchange, sic, sector, industry; migration 0036).
//
// Sources and their rules:
//
//   - SEC EDGAR: free, no key, a declared User-Agent with a contact (the
//     secret sec_user_agent, read from SEC_USER_AGENT_FILE) and at most 10
//     requests a second per client across sec.gov; the core keeps to 4 a
//     second per host (clients.sharedRates). The ticker table is read at most
//     once a day, a company's submissions at most once an hour.
//   - FMP: the free key (secret fmp_api_key), 250 calls a day for the whole
//     key, shared with the price loop and the worker through package quota;
//     the resolver takes calls only under quota.FMPCeiling and caches each
//     profile for a week. Without the key, sector and industry are left
//     empty and the SEC SIC description stands in.
//
// Yahoo is not used here: identity must not rest on an unofficial source.
package equity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/prices"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Identity is what the resolver knows about a listed company.
type Identity struct {
	Ticker         string `json:"ticker"`
	CIK            string `json:"cik"`
	Name           string `json:"name"`
	Exchange       string `json:"exchange"`
	MIC            string `json:"mic"`
	SIC            string `json:"sic,omitempty"`
	SICDescription string `json:"sic_description,omitempty"`
	Sector         string `json:"sector,omitempty"`
	Industry       string `json:"industry,omitempty"`
	FiscalYearEnd  string `json:"fiscal_year_end,omitempty"`
	// Sources names where each part came from: sec_tickers, sec_submissions, fmp_profile.
	Sources []string `json:"sources"`
}

// Filing is one row of a company's EDGAR filing list.
type Filing struct {
	Form        string `json:"form"`
	Filed       string `json:"filed"`
	ReportDate  string `json:"report_date,omitempty"`
	Accession   string `json:"accession"`
	Items       string `json:"items,omitempty"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
	IndexURL    string `json:"index_url"`
}

var (
	// ErrUnknownTicker is a ticker EDGAR does not list (not a US filer, a
	// fund, a typo).
	ErrUnknownTicker = errors.New("SEC EDGAR lists no company with this ticker")
	// ErrNoUserAgent is a call to sec.gov without the declared User-Agent.
	ErrNoUserAgent = errors.New("SEC_USER_AGENT is not set (secret sec_user_agent); SEC EDGAR refuses anonymous clients")
)

// Client resolves identities and reads filings. Every base is overridable
// so tests point it at httptest servers.
type Client struct {
	HTTP    *http.Client
	SECWWW  string // https://www.sec.gov
	SECData string // https://data.sec.gov
	FMPBase string // https://financialmodelingprep.com
	UA      string
	FMPKey  string
	// Quota takes one call from the shared FMP day (package quota); nil
	// means no count (tests).
	Quota func(ctx context.Context) bool
	// Wait spaces calls per host (clients.WaitHost); nil in tests.
	Wait func(ctx context.Context, host string) error
	Now  func() time.Time

	// YahooBase, SECEFTS: the stock theme scan's and safety check's other
	// hosts (market.go); YahooQuota counts each history call (nil: none).
	YahooBase  string
	SECEFTS    string
	YahooQuota func(ctx context.Context) bool

	mu        sync.Mutex
	tickers   map[string]tickerRow
	byName    map[string][]string // normalised company name -> primary tickers, one per CIK
	tickersAt time.Time
	market    marketCache
	subs      map[string]cached[submissions]
	profiles  map[string]cached[*profile]
}

type cached[T any] struct {
	at  time.Time
	val T
}

type tickerRow struct {
	CIK      string
	Name     string
	Exchange string
}

// TTLs: the ticker table changes a few rows a day; a company's submissions
// when it files; a profile's sector almost never.
const (
	TickersTTL = 24 * time.Hour
	SubsTTL    = time.Hour
	ProfileTTL = 7 * 24 * time.Hour
)

// New is the live client, keys from their secret files.
func New() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 25 * time.Second},
		SECWWW:    "https://www.sec.gov",
		SECData:   "https://data.sec.gov",
		FMPBase:   "https://financialmodelingprep.com",
		YahooBase: "https://query1.finance.yahoo.com",
		SECEFTS:   "https://efts.sec.gov",
		UA:        prices.Secret("SEC_USER_AGENT"),
		FMPKey:    prices.Secret("FMP_API_KEY"),
		Wait:      clients.WaitHost,
	}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) get(ctx context.Context, u string, sec bool, out any) error {
	if sec && strings.TrimSpace(c.UA) == "" {
		return ErrNoUserAgent
	}
	if c.Wait != nil {
		if pu, err := url.Parse(u); err == nil {
			if err := c.Wait(ctx, pu.Hostname()); err != nil {
				return err
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if sec {
		req.Header.Set("User-Agent", c.UA)
	} else {
		req.Header.Set("User-Agent", "mandate-research")
	}
	req.Header.Set("Accept", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 25 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", redact(u), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: http %d", redact(u), resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

// redact drops the apikey parameter from a URL for errors and logs.
func redact(u string) string {
	pu, err := url.Parse(u)
	if err != nil {
		return "a data API"
	}
	q := pu.Query()
	if q.Has("apikey") {
		q.Set("apikey", "REDACTED")
		pu.RawQuery = q.Encode()
	}
	return pu.String()
}

// tickerTable reads company_tickers_exchange.json once a day.
func (c *Client) tickerTable(ctx context.Context) (map[string]tickerRow, error) {
	c.mu.Lock()
	if c.tickers != nil && c.now().Sub(c.tickersAt) < TickersTTL {
		t := c.tickers
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()
	var raw struct {
		Fields []string `json:"fields"`
		Data   [][]any  `json:"data"`
	}
	if err := c.get(ctx, c.SECWWW+"/files/company_tickers_exchange.json", true, &raw); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, f := range raw.Fields {
		idx[f] = i
	}
	pick := func(row []any, k string) string {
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
	t := map[string]tickerRow{}
	names := map[string][]string{}
	seenCIK := map[string]bool{}
	for _, row := range raw.Data {
		tk := strings.ToUpper(pick(row, "ticker"))
		if tk == "" {
			continue
		}
		if _, dup := t[tk]; dup {
			continue // the first row is the primary listing
		}
		r := tickerRow{CIK: pick(row, "cik"), Name: pick(row, "name"), Exchange: pick(row, "exchange")}
		t[tk] = r
		// the name index keeps each company's first (primary) ticker on a major exchange
		if !seenCIK[r.CIK] && majorExchange(r.Exchange) {
			seenCIK[r.CIK] = true
			if n := NormName(r.Name); n != "" {
				names[n] = append(names[n], tk)
			}
		}
	}
	c.mu.Lock()
	c.tickers, c.byName, c.tickersAt = t, names, c.now()
	c.mu.Unlock()
	return t, nil
}

type submissions struct {
	CIK            string   `json:"cik"`
	Name           string   `json:"name"`
	SIC            string   `json:"sic"`
	SICDescription string   `json:"sicDescription"`
	Tickers        []string `json:"tickers"`
	Exchanges      []string `json:"exchanges"`
	FiscalYearEnd  string   `json:"fiscalYearEnd"`
	EntityType     string   `json:"entityType"`
	Filings        struct {
		Recent struct {
			Accession   []string `json:"accessionNumber"`
			FilingDate  []string `json:"filingDate"`
			ReportDate  []string `json:"reportDate"`
			Form        []string `json:"form"`
			Items       []string `json:"items"`
			PrimaryDoc  []string `json:"primaryDocument"`
			Description []string `json:"primaryDocDescription"`
		} `json:"recent"`
	} `json:"filings"`
}

// PadCIK is the ten digit form data.sec.gov paths take.
func PadCIK(cik string) string {
	n, err := strconv.ParseInt(strings.TrimLeft(strings.TrimSpace(cik), "0"), 10, 64)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%010d", n)
}

// TrimCIK is the CIK without leading zeros, as EDGAR's pages show it.
func TrimCIK(cik string) string {
	t := strings.TrimLeft(strings.TrimSpace(cik), "0")
	if t == "" {
		return ""
	}
	if _, err := strconv.ParseInt(t, 10, 64); err != nil {
		return ""
	}
	return t
}

func (c *Client) submissions(ctx context.Context, cik string) (submissions, error) {
	p := PadCIK(cik)
	if p == "" {
		return submissions{}, fmt.Errorf("%q is not a CIK", cik)
	}
	c.mu.Lock()
	if s, ok := c.subs[p]; ok && c.now().Sub(s.at) < SubsTTL {
		c.mu.Unlock()
		return s.val, nil
	}
	c.mu.Unlock()
	var s submissions
	if err := c.get(ctx, c.SECData+"/submissions/CIK"+p+".json", true, &s); err != nil {
		return s, err
	}
	c.mu.Lock()
	if c.subs == nil {
		c.subs = map[string]cached[submissions]{}
	}
	c.subs[p] = cached[submissions]{c.now(), s}
	c.mu.Unlock()
	return s, nil
}

type profile struct {
	Symbol           string `json:"symbol"`
	CompanyName      string `json:"companyName"`
	CIK              string `json:"cik"`
	Exchange         string `json:"exchange"`
	ExchangeFullName string `json:"exchangeFullName"`
	Sector           string `json:"sector"`
	Industry         string `json:"industry"`
	IsETF            bool   `json:"isEtf"`
	IsFund           bool   `json:"isFund"`
	// read by the stock safety check and the theme scan (market.go)
	Price             float64 `json:"price"`
	MarketCap         float64 `json:"marketCap"`
	AverageVolume     float64 `json:"averageVolume"`
	IsActivelyTrading *bool   `json:"isActivelyTrading"`
	IsADR             bool    `json:"isAdr"`
}

// profileOf is one FMP profile call, cached a week, counted against the
// shared day. nil with no error when there is no key or no call left.
func (c *Client) profileOf(ctx context.Context, ticker string) (*profile, error) {
	if c.FMPKey == "" {
		return nil, nil
	}
	t := strings.ToUpper(ticker)
	c.mu.Lock()
	if p, ok := c.profiles[t]; ok && c.now().Sub(p.at) < ProfileTTL {
		c.mu.Unlock()
		return p.val, nil
	}
	c.mu.Unlock()
	if c.Quota != nil && !c.Quota(ctx) {
		return nil, nil
	}
	var rows []profile
	u := c.FMPBase + "/stable/profile?symbol=" + url.QueryEscape(t) + "&apikey=" + url.QueryEscape(c.FMPKey)
	if err := c.get(ctx, u, false, &rows); err != nil {
		return nil, err
	}
	var p *profile
	if len(rows) > 0 {
		p = &rows[0]
	}
	c.mu.Lock()
	if c.profiles == nil {
		c.profiles = map[string]cached[*profile]{}
	}
	c.profiles[t] = cached[*profile]{c.now(), p}
	c.mu.Unlock()
	return p, nil
}

// MIC maps the exchange names EDGAR and FMP use to the ISO 10383 MIC the
// subject's chain column holds. FMP's AMEX is NYSE American, which EDGAR
// files under NYSE.
func MIC(secExchange, fmpExchange string) string {
	switch strings.ToUpper(strings.TrimSpace(fmpExchange)) {
	case "AMEX", "NYSE AMERICAN", "NYSEAMERICAN":
		return "XASE"
	case "NYSE ARCA", "ARCA":
		return "ARCX"
	}
	switch strings.ToUpper(strings.TrimSpace(secExchange)) {
	case "NASDAQ":
		return "XNAS"
	case "NYSE":
		return "XNYS"
	case "NYSE AMERICAN", "AMEX":
		return "XASE"
	case "CBOE":
		return "BATS"
	case "OTC":
		return "OTCM"
	case "TXSE":
		return "TXSE"
	}
	switch strings.ToUpper(strings.TrimSpace(fmpExchange)) {
	case "NASDAQ":
		return "XNAS"
	case "NYSE":
		return "XNYS"
	case "CBOE":
		return "BATS"
	case "OTC", "PNK":
		return "OTCM"
	}
	return ""
}

// ExchangeName is how the operator says a MIC.
func ExchangeName(mic string) string {
	switch strings.ToUpper(mic) {
	case "XNAS":
		return "Nasdaq"
	case "XNYS":
		return "NYSE"
	case "XASE":
		return "NYSE American"
	case "ARCX":
		return "NYSE Arca"
	case "BATS":
		return "Cboe BZX"
	case "OTCM":
		return "OTC Markets"
	case "TXSE":
		return "Texas Stock Exchange"
	}
	return ""
}

// Resolve finds a ticker's identity: EDGAR first (the CIK, legal name,
// exchange, SIC), then FMP's profile for sector and industry. An FMP failure
// leaves sector and industry empty and is not an error; an EDGAR failure is.
func (c *Client) Resolve(ctx context.Context, ticker string) (Identity, error) {
	t := strings.ToUpper(strings.TrimSpace(ticker))
	id := Identity{Ticker: t, Sources: []string{}}
	if t == "" {
		return id, ErrUnknownTicker
	}
	table, err := c.tickerTable(ctx)
	if err != nil {
		return id, err
	}
	row, ok := table[t]
	if !ok {
		// EDGAR writes share classes with a hyphen (BRK-B); people type a dot.
		row, ok = table[strings.ReplaceAll(t, ".", "-")]
	}
	if !ok {
		return id, fmt.Errorf("%w: %s", ErrUnknownTicker, t)
	}
	id.CIK, id.Name, id.Exchange = TrimCIK(row.CIK), row.Name, row.Exchange
	id.Sources = append(id.Sources, "sec_tickers")
	if s, err := c.submissions(ctx, id.CIK); err == nil {
		id.Sources = append(id.Sources, "sec_submissions")
		if s.Name != "" {
			id.Name = s.Name
		}
		id.SIC, id.SICDescription, id.FiscalYearEnd = s.SIC, s.SICDescription, s.FiscalYearEnd
		if id.Exchange == "" && len(s.Exchanges) > 0 {
			id.Exchange = s.Exchanges[0]
		}
	}
	fmpEx := ""
	if p, err := c.profileOf(ctx, t); err == nil && p != nil {
		id.Sources = append(id.Sources, "fmp_profile")
		id.Sector, id.Industry, fmpEx = p.Sector, p.Industry, p.Exchange
	}
	id.MIC = MIC(id.Exchange, fmpEx)
	if n := ExchangeName(id.MIC); n != "" {
		id.Exchange = n
	}
	return id, nil
}

// Filings lists a company's newest filings from its submissions record,
// newest first; forms narrows to those forms (empty: every form).
func (c *Client) Filings(ctx context.Context, cik string, forms []string, n int) ([]Filing, error) {
	s, err := c.submissions(ctx, cik)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, f := range forms {
		want[strings.ToUpper(f)] = true
	}
	r := s.Filings.Recent
	at := func(xs []string, i int) string {
		if i < len(xs) {
			return xs[i]
		}
		return ""
	}
	trim := TrimCIK(cik)
	out := []Filing{}
	for i, form := range r.Form {
		if len(want) > 0 && !want[strings.ToUpper(form)] {
			continue
		}
		acc := at(r.Accession, i)
		flat := strings.ReplaceAll(acc, "-", "")
		f := Filing{Form: form, Filed: at(r.FilingDate, i), ReportDate: at(r.ReportDate, i), Accession: acc, Items: at(r.Items, i),
			Description: at(r.Description, i)}
		base := c.SECWWW + "/Archives/edgar/data/" + trim + "/" + flat + "/"
		f.IndexURL = base + acc + "-index.htm"
		if doc := at(r.PrimaryDoc, i); doc != "" {
			f.URL = base + doc
		} else {
			f.URL = f.IndexURL
		}
		out = append(out, f)
		if n > 0 && len(out) >= n {
			break
		}
	}
	return out, nil
}
