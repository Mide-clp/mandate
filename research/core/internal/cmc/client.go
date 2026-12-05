// Package cmc is CoinMarketCap: a price and identity fallback for crypto
// assets the usual sources (CoinGecko, DexScreener) miss, and the slug the
// identity block links to. Off unless the keys folder holds
// coinmarketcap_api_key; with no key every call returns ErrOff and makes no
// request.
//
// What the free Basic plan allows (coinmarketcap.com/api/pricing and the
// documentation at coinmarketcap.com/api/documentation, read 20 Oct 2026):
// 15,000 call credits a month, 50 requests a minute, one key, data that
// updates every 60 seconds, one convert currency a call. The day resets at
// UTC midnight and the month at the calendar month. Among the endpoints it
// includes: /v1/cryptocurrency/map (always 1 credit), /v2/cryptocurrency/info
// and /v3/cryptocurrency/quotes/latest (1 credit per 250 coins returned),
// /v1/key/info (usage stats endpoints count no credits), and of the DEX API
// the single token price, token detail, search, pools and pair quotes.
// The DEX batch token price is not on Basic (Builder and above), nor are
// OHLCV, market pairs or trending. Only HTTP 200 answers count credits.
//
// The key travels only in the X-CMC_PRO_API_KEY header (the documented
// preferred method), never in a URL, so no URL this package builds, logs or
// returns can carry it.
package cmc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is the Pro API host: the process-wide limiter's key, the api_calls
// host the credits are counted under, and the only host this package calls.
const Host = "pro-api.coinmarketcap.com"

// Plan figures for the free Basic plan, and how Mandate spends them.
const (
	// MonthlyCredits is the Basic plan's month; /v1/key/info's
	// credit_limit_monthly replaces it once read.
	MonthlyCredits = 15000
	// QuoteBatch is the ids one quotes call asks for. The docs bill 1 credit
	// per 250 coins returned; 100 a call keeps every call at 1 credit.
	QuoteBatch = 100
	// QuoteTTL is how long a quote is reused before it is asked again: the
	// plan's data moves every 60 seconds, and a watchlist opened twice in
	// one price cycle should not spend twice.
	QuoteTTL = 10 * time.Minute
	// DexEvery is the least time between two DEX price calls for one token:
	// the DEX API has no batch call on Basic, so each token costs a call.
	DexEvery = 2 * time.Hour
	// MapPage is the rows asked for per map page (each page 1 credit).
	MapPage  = 5000
	mapPages = 6
)

// Class says whether a call may use the day's reserve.
type Class int

const (
	// Essential is the scheduled price check: it may spend up to the
	// day's ceiling.
	Essential Class = iota
	// Optional is everything else (the id map, DEX prices, a watchlist
	// opened between checks): it stops at the reserve.
	Optional
)

// ErrOff means no key is configured: nothing was asked.
var ErrOff = errors.New("coinmarketcap: no key configured")

// BudgetError means the credit guard refused the call before it was made.
type BudgetError struct{ Why string }

func (e *BudgetError) Error() string { return "coinmarketcap: " + e.Why }

// APIError is a refused or failed call: the HTTP status and CoinMarketCap's
// own error code and message (1008 minute limit, 1009 day, 1010 month, 1006
// not on the plan). Never the key: it is not in the URL.
type APIError struct {
	Path    string
	Status  int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("coinmarketcap %s: http %d", e.Path, e.Status)
	if e.Code != 0 {
		s += fmt.Sprintf(" (error %d", e.Code)
		if m := strings.TrimSpace(e.Message); m != "" {
			if len(m) > 80 {
				m = m[:80]
			}
			s += ": " + m
		}
		s += ")"
	}
	return s
}

// RateLimited says the call was refused for its minute, day or month.
func (e *APIError) RateLimited() bool { return e.Status == http.StatusTooManyRequests }

// Guard decides whether a call may spend credits, and records what it spent.
type Guard interface {
	// Take reserves credits for one call of a class; ok false (with why)
	// refuses it.
	Take(ctx context.Context, class Class, credits int) (ok bool, why string, err error)
	// Settle corrects a reservation to what the call cost (0 for an error).
	Settle(ctx context.Context, reserved, actual int)
}

// Client calls the Pro API. Every field but Key and Guard has a default;
// tests point Base at an httptest server.
type Client struct {
	Base  string
	Key   string
	HTTP  *http.Client
	Guard Guard
	// Wait takes a turn from the process-wide limiter (clients.WaitHost);
	// nil in tests.
	Wait func(ctx context.Context, host string) error
	// Note records a call's outcome for Settings > Connections; nil in tests.
	Note func(ok bool, errText string)
	// Now is the clock (tests); nil is time.Now.
	Now func() time.Time
	// Spent records what an answered call cost under its job (WithJob;
	// the path when none is named) for Settings; nil in tests.
	Spent func(ctx context.Context, job string, credits int)

	mu      sync.Mutex
	quotes  map[int]cachedQuote
	dexLast map[string]time.Time
}

type cachedQuote struct {
	q  Quote
	at time.Time
}

// On says a key is configured.
func (c *Client) On() bool { return c != nil && strings.TrimSpace(c.Key) != "" }

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Client) root() string {
	if c.Base != "" {
		return strings.TrimRight(c.Base, "/")
	}
	return "https://" + Host
}

// status is the envelope every answer carries.
type status struct {
	ErrorCode    json.RawMessage `json:"error_code"`
	ErrorMessage *string         `json:"error_message"`
	CreditCount  *int            `json:"credit_count"`
	Notice       *string         `json:"notice"`
}

// code reads error_code, which some endpoints send as a string ("0").
func (s status) code() int {
	raw := strings.Trim(strings.TrimSpace(string(s.ErrorCode)), `"`)
	n, _ := strconv.Atoi(raw)
	return n
}

// get makes one call: the guard first (credits is the call's expected cost;
// 0 skips the guard, for /v1/key/info), the limiter, the key in its header,
// and the credits it really cost settled from status.credit_count.
func (c *Client) get(ctx context.Context, class Class, credits int, path string, q url.Values, out any) error {
	if !c.On() {
		return ErrOff
	}
	if credits > 0 {
		if c.Guard == nil {
			return &BudgetError{Why: "no credit guard: calls are refused"}
		}
		ok, why, err := c.Guard.Take(ctx, class, credits)
		if err != nil {
			return fmt.Errorf("coinmarketcap: credit guard: %w", err)
		}
		if !ok {
			return &BudgetError{Why: why}
		}
	}
	spent := 0
	defer func() {
		if credits > 0 {
			c.Guard.Settle(ctx, credits, spent)
		}
	}()
	if c.Wait != nil {
		if err := c.Wait(ctx, Host); err != nil {
			return err
		}
	}
	u := c.root() + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("coinmarketcap %s: %w", path, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-CMC_PRO_API_KEY", c.Key)
	req.Header.Set("User-Agent", "mandate/0.1")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		// the error names the URL, which holds no key; keep it short anyway
		e := fmt.Errorf("coinmarketcap %s: request failed", path)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			e = fmt.Errorf("coinmarketcap %s: %w", path, ctx.Err())
		}
		c.note(false, e.Error())
		return e
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		e := fmt.Errorf("coinmarketcap %s: reading the answer failed", path)
		c.note(false, e.Error())
		return e
	}
	var env struct {
		Status status `json:"status"`
	}
	_ = json.Unmarshal(body, &env)
	if resp.StatusCode != http.StatusOK {
		msg := ""
		if env.Status.ErrorMessage != nil {
			msg = *env.Status.ErrorMessage
		}
		e := &APIError{Path: path, Status: resp.StatusCode, Code: env.Status.code(), Message: msg}
		c.note(false, e.Error())
		return e
	}
	spent = credits
	if env.Status.CreditCount != nil {
		spent = *env.Status.CreditCount
	}
	if c.Spent != nil && credits > 0 {
		c.Spent(ctx, jobName(ctx, path), spent)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			e := fmt.Errorf("coinmarketcap %s: the answer did not decode", path)
			c.note(false, e.Error())
			return e
		}
	}
	c.note(true, "")
	return nil
}

func (c *Client) note(ok bool, errText string) {
	if c.Note != nil {
		c.Note(ok, errText)
	}
}

// Quote is one coin's USD price.
type Quote struct {
	ID          int
	Slug        string
	Symbol      string
	Price       float64
	LastUpdated time.Time
}

// usdQuote reads quote.USD in either shape the docs show: an object keyed by
// currency (the worked example) or an array of quotes with their symbol (the
// v3 schema).
type usdQuote struct {
	Price       float64
	LastUpdated string
	ok          bool
}

func (u *usdQuote) UnmarshalJSON(b []byte) error {
	type one struct {
		Symbol      string   `json:"symbol"`
		Price       *float64 `json:"price"`
		LastUpdated string   `json:"last_updated"`
	}
	var byCur map[string]one
	if err := json.Unmarshal(b, &byCur); err == nil {
		for k, v := range byCur {
			if strings.EqualFold(k, "USD") && v.Price != nil {
				u.Price, u.LastUpdated, u.ok = *v.Price, v.LastUpdated, true
			}
		}
		return nil
	}
	var list []one
	if err := json.Unmarshal(b, &list); err == nil {
		for _, v := range list {
			if strings.EqualFold(v.Symbol, "USD") && v.Price != nil {
				u.Price, u.LastUpdated, u.ok = *v.Price, v.LastUpdated, true
			}
		}
		return nil
	}
	return nil
}

// quotesData reads data as an array of coins (v3) or an object keyed by id
// (the v2 shape), whichever comes back.
type quotesData []struct {
	ID     int      `json:"id"`
	Slug   string   `json:"slug"`
	Symbol string   `json:"symbol"`
	Quote  usdQuote `json:"quote"`
}

func (d *quotesData) UnmarshalJSON(b []byte) error {
	type row = struct {
		ID     int      `json:"id"`
		Slug   string   `json:"slug"`
		Symbol string   `json:"symbol"`
		Quote  usdQuote `json:"quote"`
	}
	var list []row
	if err := json.Unmarshal(b, &list); err == nil {
		*d = list
		return nil
	}
	var byID map[string]row
	if err := json.Unmarshal(b, &byID); err != nil {
		return err
	}
	for _, r := range byID {
		*d = append(*d, r)
	}
	return nil
}

// Quotes prices CoinMarketCap ids in USD, QuoteBatch ids a call (1 credit
// each), reusing a quote younger than QuoteTTL. Ids it does not know are
// skipped (skip_invalid), not an error. A refused or failed batch leaves
// its ids out and returns the first error beside what was priced.
func (c *Client) Quotes(ctx context.Context, class Class, ids []int) (map[int]Quote, error) {
	out := map[int]Quote{}
	if !c.On() {
		return out, ErrOff
	}
	now := c.now()
	var ask []int
	seen := map[int]bool{}
	c.mu.Lock()
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if cq, ok := c.quotes[id]; ok && now.Sub(cq.at) < QuoteTTL {
			out[id] = cq.q
			continue
		}
		ask = append(ask, id)
	}
	c.mu.Unlock()
	sort.Ints(ask)
	var first error
	for start := 0; start < len(ask); start += QuoteBatch {
		batch := ask[start:min(start+QuoteBatch, len(ask))]
		parts := make([]string, len(batch))
		for i, id := range batch {
			parts[i] = strconv.Itoa(id)
		}
		q := url.Values{"id": {strings.Join(parts, ",")}, "convert": {"USD"}, "skip_invalid": {"true"}}
		var body struct {
			Data quotesData `json:"data"`
		}
		credits := (len(batch) + 249) / 250
		if err := c.get(ctx, class, credits, "/v3/cryptocurrency/quotes/latest", q, &body); err != nil {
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
			if !r.Quote.ok || r.Quote.Price <= 0 {
				continue
			}
			qt := Quote{ID: r.ID, Slug: r.Slug, Symbol: r.Symbol, Price: r.Quote.Price}
			if t, err := time.Parse(time.RFC3339, r.Quote.LastUpdated); err == nil {
				qt.LastUpdated = t
			}
			out[r.ID] = qt
			c.quotes[r.ID] = cachedQuote{q: qt, at: now}
		}
		c.mu.Unlock()
	}
	return out, first
}

func isBudget(err error) bool {
	var b *BudgetError
	return errors.As(err, &b)
}

// MapEntry is one row of the id map.
type MapEntry struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Slug     string `json:"slug"`
	Rank     *int   `json:"rank"`
	Platform *struct {
		Slug         string `json:"slug"`
		Name         string `json:"name"`
		TokenAddress string `json:"token_address"`
	} `json:"platform"`
}

// PlatformSlug is the parent platform's slug, "" for a coin with its own chain.
func (m MapEntry) PlatformSlug() string {
	if m.Platform == nil {
		return ""
	}
	return strings.TrimSpace(m.Platform.Slug)
}

// TokenAddress is the address on the parent platform, "" for a coin.
func (m MapEntry) TokenAddress() string {
	if m.Platform == nil {
		return ""
	}
	return strings.TrimSpace(m.Platform.TokenAddress)
}

// Map reads every active coin with its platform, MapPage rows a call (1
// credit each, whatever the size: the docs exempt /map from the per 100
// rows charge). A page that fails ends the read with what was read.
func (c *Client) Map(ctx context.Context, class Class) ([]MapEntry, error) {
	var all []MapEntry
	for page := 0; page < mapPages; page++ {
		q := url.Values{"listing_status": {"active"}, "start": {strconv.Itoa(1 + page*MapPage)}, "limit": {strconv.Itoa(MapPage)},
			"sort": {"id"}, "aux": {"platform"}}
		var body struct {
			Data []MapEntry `json:"data"`
		}
		if err := c.get(ctx, class, 1, "/v1/cryptocurrency/map", q, &body); err != nil {
			return all, err
		}
		all = append(all, body.Data...)
		if len(body.Data) < MapPage {
			break
		}
	}
	return all, nil
}

// KeyInfo is the key's plan and usage as /v1/key/info reports them.
type KeyInfo struct {
	MonthLimit  int
	MinuteLimit int
	DayUsed     int
	MonthUsed   int
	DayLeft     *int
	MonthLeft   *int
}

// KeyUsage reads /v1/key/info. It counts no credits (the docs exclude usage
// stats endpoints), so it skips the guard; it still takes a limiter turn.
func (c *Client) KeyUsage(ctx context.Context) (*KeyInfo, error) {
	var body struct {
		Data struct {
			Plan struct {
				CreditLimitMonthly float64 `json:"credit_limit_monthly"`
				RateLimitMinute    float64 `json:"rate_limit_minute"`
			} `json:"plan"`
			Usage struct {
				CurrentDay struct {
					CreditsUsed float64  `json:"credits_used"`
					CreditsLeft *float64 `json:"credits_left"`
				} `json:"current_day"`
				CurrentMonth struct {
					CreditsUsed float64  `json:"credits_used"`
					CreditsLeft *float64 `json:"credits_left"`
				} `json:"current_month"`
			} `json:"usage"`
		} `json:"data"`
	}
	if err := c.get(ctx, Optional, 0, "/v1/key/info", nil, &body); err != nil {
		return nil, err
	}
	d := body.Data
	k := &KeyInfo{MonthLimit: int(d.Plan.CreditLimitMonthly), MinuteLimit: int(d.Plan.RateLimitMinute),
		DayUsed: int(d.Usage.CurrentDay.CreditsUsed), MonthUsed: int(d.Usage.CurrentMonth.CreditsUsed)}
	if v := d.Usage.CurrentDay.CreditsLeft; v != nil {
		n := int(*v)
		k.DayLeft = &n
	}
	if v := d.Usage.CurrentMonth.CreditsLeft; v != nil {
		n := int(*v)
		k.MonthLeft = &n
	}
	return k, nil
}

// DexPlatforms maps a subject's chain (as stored, lower case) to the DEX
// API's platform name. Only the chains the docs name in their examples
// (ethereum, solana, bsc) and Base; any other chain is not asked.
var DexPlatforms = map[string]string{
	"solana": "solana", "sol": "solana",
	"ethereum": "ethereum", "eth": "ethereum",
	"bsc": "bsc", "bnb": "bsc", "binance-smart-chain": "bsc",
	"base": "base",
}

// DexQuote is a token's DEX price and liquidity.
type DexQuote struct {
	Price     float64
	Liquidity float64
}

// ErrTooSoon means the token's DEX price was asked less than DexEvery ago.
var ErrTooSoon = errors.New("coinmarketcap: DEX price asked recently; the next check tries again")

// DexPrice reads one token's DEX price (/v1/dex/token/price, platform and
// address, as the endpoint reference names them). Optional class, 1 credit,
// at most once per DexEvery per token. Not verified live: there is no key
// yet (20 Oct 2026).
func (c *Client) DexPrice(ctx context.Context, chain, address string) (*DexQuote, error) {
	if !c.On() {
		return nil, ErrOff
	}
	plat, ok := DexPlatforms[strings.ToLower(strings.TrimSpace(chain))]
	addr := strings.TrimSpace(address)
	if !ok || addr == "" {
		return nil, fmt.Errorf("coinmarketcap: no DEX platform for the chain %q", chain)
	}
	key := plat + ":" + addr
	now := c.now()
	c.mu.Lock()
	if last, seen := c.dexLast[key]; seen && now.Sub(last) < DexEvery {
		c.mu.Unlock()
		return nil, ErrTooSoon
	}
	if c.dexLast == nil {
		c.dexLast = map[string]time.Time{}
	}
	c.dexLast[key] = now
	c.mu.Unlock()
	var body struct {
		Data *struct {
			P *float64 `json:"p"`
			L *float64 `json:"l"`
		} `json:"data"`
	}
	if err := c.get(ctx, Optional, 1, "/v1/dex/token/price", url.Values{"platform": {plat}, "address": {addr}}, &body); err != nil {
		return nil, err
	}
	if body.Data == nil || body.Data.P == nil || *body.Data.P <= 0 {
		return nil, fmt.Errorf("coinmarketcap: no DEX price for the address on %s", plat)
	}
	q := &DexQuote{Price: *body.Data.P}
	if body.Data.L != nil {
		q.Liquidity = *body.Data.L
	}
	return q, nil
}

// CurrencyURL is the coin's page, or "" when the slug is not a plain slug.
func CurrencyURL(slug string) string {
	s := strings.TrimSpace(slug)
	if !ValidSlug(s) {
		return ""
	}
	return "https://coinmarketcap.com/currencies/" + s + "/"
}

// ValidSlug says whether s is a CoinMarketCap slug: lower case letters,
// digits and hyphens, starting with a letter or digit (the database checks
// the same).
func ValidSlug(s string) bool {
	if s == "" || len(s) > 120 || s[0] == '-' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
