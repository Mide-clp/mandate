// Package prices marks every held or watched subject: CoinGecko for coins
// (one batched call), CoinGecko by contract address for tokens (aggregated
// price, then the on-chain price) with DexScreener's deepest pair as the
// fallback and the liquidity reading, FMP during the
// US session and Yahoo's chart JSON outside it for stocks, Frankfurter for
// FX with Yahoo and open.er-api.com behind it: a 30 minute loop, a 5 minute
// manual cooldown, and every mark appended to price_history.
package prices

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Secret reads NAME_FILE (a Docker secret path) and falls back to NAME, the
// convention every key in Mandate follows. Missing keys are "".
func Secret(name string) string {
	if path := os.Getenv(name + "_FILE"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return strings.TrimSpace(os.Getenv(name))
}

// Sources holds the endpoints and keys. Every base is overridable so tests
// point them at httptest servers.
type Sources struct {
	HTTP          *http.Client
	CoinGeckoBase string
	CoinGeckoKey  string
	DexBase       string
	FMPBase       string
	FMPKey        string
	YahooBase     string
	FrankBase     string
	ERAPIBase     string
	// FMPDailyCap keeps the free tier (250 requests a day) from being spent
	// by the loop alone; 0 means no cap.
	FMPDailyCap int
	// Quota takes one call from the day's shared FMP allowance (the
	// api_calls row the worker's research tools and the identity resolver
	// also count in, package quota); false refuses the call. Nil (tests,
	// no database) leaves only FMPDailyCap.
	Quota func(ctx context.Context) bool
	// Wait takes a turn from the process-wide limiter of a host whose limit
	// belongs to a key (CoinGecko's Demo key, shared with the gate's client
	// and the price history reader); nil in tests.
	Wait func(ctx context.Context, host string) error
	// CMC is CoinMarketCap, the crypto fallback (QuoteWhy); nil or keyless
	// is off.
	CMC *cmc.Client

	mu        sync.Mutex
	cgOK      time.Time
	cgErr     string
	cgErrAt   time.Time
	fmpDay    string
	fmpUsed   int
	frankSet  map[string]bool
	frankWhen time.Time
}

// NewSources builds the live sources with keys from secret files.
func NewSources() *Sources {
	return &Sources{
		HTTP:          &http.Client{Timeout: 20 * time.Second},
		CoinGeckoBase: "https://api.coingecko.com",
		CoinGeckoKey:  Secret("COINGECKO_API_KEY"),
		DexBase:       "https://api.dexscreener.com",
		FMPBase:       "https://financialmodelingprep.com",
		FMPKey:        Secret("FMP_API_KEY"),
		YahooBase:     "https://query1.finance.yahoo.com",
		FrankBase:     "https://api.frankfurter.dev/v1",
		ERAPIBase:     "https://open.er-api.com",
		FMPDailyCap:   240,
		Wait:          clients.WaitHost,
	}
}

func (s *Sources) getJSON(ctx context.Context, u string, headers map[string]string, out any) error {
	if s.Wait != nil {
		if pu, err := url.Parse(u); err == nil {
			if err := s.Wait(ctx, pu.Hostname()); err != nil {
				return err
			}
		}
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
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("%s: http %d", redact(u), resp.StatusCode)
		// a 404 or 400 about one token is CoinGecko answering, not failing
		s.noteCoinGecko(u, resp.StatusCode == 404 || resp.StatusCode == 400, err)
		return err
	}
	s.noteCoinGecko(u, true, nil)
	return json.Unmarshal(body, out)
}

// noteCoinGecko keeps the last success and the last error of CoinGecko calls
// for Settings > Connections. The error is the key-free URL and a status.
func (s *Sources) noteCoinGecko(u string, ok bool, err error) {
	if !strings.Contains(u, "/api/v3/") || !strings.HasPrefix(u, s.CoinGeckoBase) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok {
		s.cgOK = time.Now().UTC()
		return
	}
	s.cgErr, s.cgErrAt = err.Error(), time.Now().UTC()
}

// CoinGeckoStatus is the last success and the last error (with its time) of
// this process's CoinGecko price calls; zero times when none happened.
func (s *Sources) CoinGeckoStatus() (ok time.Time, errText string, errAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cgOK, s.cgErr, s.cgErrAt
}

// redact drops query strings so an apikey never reaches a log line.
func redact(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}

// CoinGecko prices CoinGecko ids in batches of 100, the legacy
// _fetch_coingecko. Ids with no usd field are absent from the result.
func (s *Sources) CoinGecko(ctx context.Context, ids []string) (map[string]float64, error) {
	out := map[string]float64{}
	uniq := uniqSorted(ids)
	var headers map[string]string
	if s.CoinGeckoKey != "" {
		headers = map[string]string{"x-cg-demo-api-key": s.CoinGeckoKey}
	}
	var firstErr error
	for start := 0; start < len(uniq); start += 100 {
		end := min(start+100, len(uniq))
		var data map[string]map[string]float64
		u := s.CoinGeckoBase + "/api/v3/simple/price?vs_currencies=usd&ids=" + url.QueryEscape(strings.Join(uniq[start:end], ","))
		if err := s.getJSON(ctx, u, headers, &data); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for id, v := range data {
			if p, ok := v["usd"]; ok && p > 0 {
				out[id] = p
			}
		}
	}
	return out, firstErr
}

// TokenChain is where CoinGecko prices a token by contract address: its
// asset platform for /simple/token_price and its network for the on-chain
// simple price. The watched chains only (11 Oct 2026); ids read from
// /asset_platforms and /onchain/networks and verified live.
type TokenChain struct {
	Platform string
	Network  string
	EVM      bool
}

// TokenChains maps a subject's chain (as stored, lower case) to its ids.
var TokenChains = map[string]TokenChain{
	"solana":              {"solana", "solana", false},
	"ethereum":            {"ethereum", "eth", true},
	"eth":                 {"ethereum", "eth", true},
	"base":                {"base", "base", true},
	"bsc":                 {"binance-smart-chain", "bsc", true},
	"bnb":                 {"binance-smart-chain", "bsc", true},
	"binance-smart-chain": {"binance-smart-chain", "bsc", true},
	"robinhood":           {"robinhood", "robinhood", true},
	"robinhood-chain":     {"robinhood", "robinhood", true},
	"sui":                 {"sui", "sui-network", false},
}

// Batch sizes: /simple/token_price takes a comma list (the docs give no
// Demo cap; 50 is well inside what answered live), the on-chain simple
// price takes up to 30 addresses on the Demo plan (100 on paid plans).
const (
	TokenPriceBatch = 50
	OnchainBatch    = 30
	// MaxTokenAge rejects a CoinGecko token price whose last update is
	// older than this: a token CoinGecko stopped tracking keeps its last
	// price for days (one portfolio token was 53 hours old, 11 Oct 2026),
	// and the next source is then the truer mark.
	MaxTokenAge = 6 * time.Hour
)

func (s *Sources) cgHeaders() map[string]string {
	if s.CoinGeckoKey == "" {
		return nil
	}
	return map[string]string{"x-cg-demo-api-key": s.CoinGeckoKey}
}

// lookup finds an address in a CoinGecko answer: EVM keys come back lower
// case, Solana and Sui keys exactly as asked.
func lookup[V any](m map[string]V, addr string, evm bool) (V, bool) {
	if v, ok := m[addr]; ok {
		return v, true
	}
	if evm {
		v, ok := m[strings.ToLower(addr)]
		return v, ok
	}
	var zero V
	return zero, false
}

// CoinGeckoTokens prices contract addresses on one asset platform with
// /simple/token_price, batched. A price older than MaxTokenAge is left out
// and named in stale, so the caller tries the next source.
func (s *Sources) CoinGeckoTokens(ctx context.Context, tc TokenChain, addrs []string, now time.Time) (out map[string]float64, stale []string, err error) {
	out = map[string]float64{}
	uniq := uniqSorted(addrs)
	for start := 0; start < len(uniq); start += TokenPriceBatch {
		batch := uniq[start:min(start+TokenPriceBatch, len(uniq))]
		var data map[string]struct {
			USD         float64 `json:"usd"`
			LastUpdated int64   `json:"last_updated_at"`
		}
		u := s.CoinGeckoBase + "/api/v3/simple/token_price/" + url.PathEscape(tc.Platform) +
			"?vs_currencies=usd&include_last_updated_at=true&contract_addresses=" + url.QueryEscape(strings.Join(batch, ","))
		if e := s.getJSON(ctx, u, s.cgHeaders(), &data); e != nil {
			if err == nil {
				err = e
			}
			continue
		}
		for _, a := range batch {
			v, ok := lookup(data, a, tc.EVM)
			if !ok || v.USD <= 0 {
				continue
			}
			if v.LastUpdated > 0 && now.Sub(time.Unix(v.LastUpdated, 0)) > MaxTokenAge {
				stale = append(stale, a)
				continue
			}
			out[a] = v.USD
		}
	}
	return out, stale, err
}

// CoinGeckoOnchain prices contract addresses on one network with the on-chain
// simple price (Demo plan, 30 addresses a call): GeckoTerminal's DEX pool
// price for tokens CoinGecko does not list. Inactive pools are left out
// (include_inactive_source defaults to false).
func (s *Sources) CoinGeckoOnchain(ctx context.Context, tc TokenChain, addrs []string) (map[string]float64, error) {
	out := map[string]float64{}
	uniq := uniqSorted(addrs)
	var firstErr error
	for start := 0; start < len(uniq); start += OnchainBatch {
		batch := uniq[start:min(start+OnchainBatch, len(uniq))]
		esc := make([]string, len(batch))
		for i, a := range batch {
			esc[i] = url.PathEscape(a)
		}
		var data struct {
			Data struct {
				Attributes struct {
					TokenPrices map[string]*string `json:"token_prices"`
				} `json:"attributes"`
			} `json:"data"`
		}
		u := s.CoinGeckoBase + "/api/v3/onchain/simple/networks/" + url.PathEscape(tc.Network) + "/token_price/" + strings.Join(esc, ",")
		if err := s.getJSON(ctx, u, s.cgHeaders(), &data); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, a := range batch {
			ps, ok := lookup(data.Data.Attributes.TokenPrices, a, tc.EVM)
			if !ok || ps == nil {
				continue
			}
			if p, _ := strconv.ParseFloat(*ps, 64); p > 0 {
				out[a] = p
			}
		}
	}
	return out, firstErr
}

// DexQuote is the deepest pair's mark for one token.
type DexQuote struct {
	Symbol    string
	Price     float64
	Liquidity float64
	PairURL   string
}

// DexDeepest prices a token: every pair for the token, sorted by
// liquidity, the deepest one's priceUsd.
func (s *Sources) DexDeepest(ctx context.Context, address string) (*DexQuote, error) {
	var data struct {
		Pairs []struct {
			URL       string `json:"url"`
			PriceUsd  string `json:"priceUsd"`
			BaseToken struct {
				Address string `json:"address"`
				Symbol  string `json:"symbol"`
			} `json:"baseToken"`
			Liquidity struct {
				Usd float64 `json:"usd"`
			} `json:"liquidity"`
		} `json:"pairs"`
	}
	if err := s.getJSON(ctx, s.DexBase+"/latest/dex/tokens/"+url.PathEscape(address), nil, &data); err != nil {
		return nil, err
	}
	if len(data.Pairs) == 0 {
		return nil, fmt.Errorf("dexscreener: no pairs for %s", address)
	}
	sort.SliceStable(data.Pairs, func(i, j int) bool { return data.Pairs[i].Liquidity.Usd > data.Pairs[j].Liquidity.Usd })
	top := data.Pairs[0]
	p, _ := strconv.ParseFloat(top.PriceUsd, 64)
	if p <= 0 {
		return nil, fmt.Errorf("dexscreener: no price on the deepest pair for %s", address)
	}
	return &DexQuote{Symbol: top.BaseToken.Symbol, Price: p, Liquidity: top.Liquidity.Usd, PairURL: top.URL}, nil
}

// USMarketOpen is the US session: weekdays 13:30 to 20:00 UTC,
// holidays deliberately ignored (one wasted quote beats a calendar).
func USMarketOpen(now time.Time) bool {
	now = now.UTC()
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false
	}
	m := now.Hour()*60 + now.Minute()
	return m >= 13*60+30 && m <= 20*60
}

func (s *Sources) fmpBudget(ctx context.Context, now time.Time) bool {
	s.mu.Lock()
	day := now.UTC().Format("2006-01-02")
	if s.fmpDay != day {
		s.fmpDay, s.fmpUsed = day, 0
	}
	if s.FMPDailyCap > 0 && s.fmpUsed >= s.FMPDailyCap {
		s.mu.Unlock()
		return false
	}
	s.fmpUsed++
	s.mu.Unlock()
	if s.Quota != nil && !s.Quota(ctx) {
		return false
	}
	return true
}

// FMP quotes one symbol per call (batch quoting is premium on the free plan).
// Without a key it returns nothing and no error: the key is optional.
func (s *Sources) FMP(ctx context.Context, tickers []string, now time.Time) map[string]float64 {
	out := map[string]float64{}
	if s.FMPKey == "" {
		return out
	}
	for _, t := range tickers {
		if !s.fmpBudget(ctx, now) {
			break
		}
		var data []struct {
			Price float64 `json:"price"`
		}
		u := s.FMPBase + "/stable/quote?symbol=" + url.QueryEscape(t) + "&apikey=" + url.QueryEscape(s.FMPKey)
		if err := s.getJSON(ctx, u, nil, &data); err != nil {
			continue
		}
		if len(data) > 0 && data[0].Price > 0 {
			out[t] = data[0].Price
		}
	}
	return out
}

// Yahoo reads regularMarketPrice from the public chart JSON, one symbol per
// call. It replaces yfinance for quotes: the same endpoint yfinance scrapes,
// without the dependency. Unofficial, so it is the out of session source and
// the fallback, never the only one during the session when FMP has a key.
func (s *Sources) Yahoo(ctx context.Context, symbols []string) map[string]float64 {
	out := map[string]float64{}
	for _, sym := range symbols {
		var data struct {
			Chart struct {
				Result []struct {
					Meta struct {
						RegularMarketPrice float64 `json:"regularMarketPrice"`
						PreviousClose      float64 `json:"chartPreviousClose"`
					} `json:"meta"`
				} `json:"result"`
			} `json:"chart"`
		}
		u := s.YahooBase + "/v8/finance/chart/" + url.PathEscape(sym) + "?range=1d&interval=1d"
		if err := s.getJSON(ctx, u, nil, &data); err != nil || len(data.Chart.Result) == 0 {
			continue
		}
		m := data.Chart.Result[0].Meta
		if m.RegularMarketPrice > 0 {
			out[sym] = m.RegularMarketPrice
		} else if m.PreviousClose > 0 {
			out[sym] = m.PreviousClose
		}
	}
	return out
}

// Stocks quotes stocks. FMP is never called outside the US session. In session FMP goes first
// (Yahoo lags it) and Yahoo backfills misses; out of session Yahoo's settled
// close is correct and free. The map's second value names the source.
func (s *Sources) Stocks(ctx context.Context, tickers []string, now time.Time) (map[string]float64, map[string]string) {
	out, src := map[string]float64{}, map[string]string{}
	if len(tickers) == 0 {
		return out, src
	}
	var missing []string
	if USMarketOpen(now) {
		for t, p := range s.FMP(ctx, tickers, now) {
			out[t], src[t] = p, "fmp"
		}
		for _, t := range tickers {
			if _, ok := out[t]; !ok {
				missing = append(missing, t)
			}
		}
	} else {
		missing = tickers
	}
	for t, p := range s.Yahoo(ctx, missing) {
		out[t], src[t] = p, "yahoo"
	}
	return out, src
}

// KnownFX are currency codes treated as FX before any subject says so.
var KnownFX = map[string]bool{"NGN": true, "EUR": true, "GBP": true, "JPY": true, "CAD": true, "AUD": true,
	"CHF": true, "CNY": true, "ZAR": true, "KES": true, "GHS": true, "INR": true, "AED": true, "SEK": true,
	"NOK": true, "DKK": true, "BRL": true, "MXN": true}

func (s *Sources) frankfurterSet(ctx context.Context) map[string]bool {
	s.mu.Lock()
	if s.frankSet != nil && time.Since(s.frankWhen) < 24*time.Hour {
		set := s.frankSet
		s.mu.Unlock()
		return set
	}
	s.mu.Unlock()
	var data map[string]string
	set := map[string]bool{}
	if err := s.getJSON(ctx, s.FrankBase+"/currencies", nil, &data); err == nil {
		for k := range data {
			set[k] = true
		}
	}
	s.mu.Lock()
	s.frankSet, s.frankWhen = set, time.Now()
	s.mu.Unlock()
	return set
}

// FX returns the USD value of one unit of each code (USD is 1) and the
// source of each: Frankfurter in one batch for what it covers, then Yahoo's
// USD{CCY}=X chart, then open.er-api.com. Fail soft: a code nobody quotes is
// absent and the last stored rate stays the mark.
func (s *Sources) FX(ctx context.Context, codes []string) (map[string]float64, map[string]string) {
	out, src := map[string]float64{}, map[string]string{}
	var wanted []string
	for _, c := range uniqSorted(codes) {
		c = strings.ToUpper(c)
		if c == "USD" {
			out[c], src[c] = 1, "fixed"
			continue
		}
		wanted = append(wanted, c)
	}
	if len(wanted) == 0 {
		return out, src
	}
	supported := s.frankfurterSet(ctx)
	var ff []string
	for _, c := range wanted {
		if supported[c] {
			ff = append(ff, c)
		}
	}
	if len(ff) > 0 {
		var data struct {
			Rates map[string]float64 `json:"rates"`
		}
		u := s.FrankBase + "/latest?base=USD&symbols=" + url.QueryEscape(strings.Join(ff, ","))
		if err := s.getJSON(ctx, u, nil, &data); err == nil {
			for c, perUSD := range data.Rates {
				if perUSD > 0 {
					out[c], src[c] = 1/perUSD, "frankfurter"
				}
			}
		}
	}
	var missing []string
	for _, c := range wanted {
		if _, ok := out[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		syms := make([]string, len(missing))
		for i, c := range missing {
			syms[i] = "USD" + c + "=X"
		}
		got := s.Yahoo(ctx, syms)
		var still []string
		for _, c := range missing {
			if perUSD, ok := got["USD"+c+"=X"]; ok && perUSD > 0 {
				out[c], src[c] = 1/perUSD, "yahoo"
			} else {
				still = append(still, c)
			}
		}
		missing = still
	}
	if len(missing) > 0 {
		var data struct {
			Result string             `json:"result"`
			Rates  map[string]float64 `json:"rates"`
		}
		if err := s.getJSON(ctx, s.ERAPIBase+"/v6/latest/USD", nil, &data); err == nil && data.Result == "success" {
			for _, c := range missing {
				if perUSD := data.Rates[c]; perUSD > 0 {
					out[c], src[c] = 1/perUSD, "er-api"
				}
			}
		}
	}
	return out, src
}

func uniqSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// KnownCoins is the coin resolver's correction list: symbols that a
// market cap sort alone resolves wrongly or that collide with something bigger.
var KnownCoins = map[string]string{
	"ARB": "arbitrum", "SOL": "solana", "SUI": "sui", "ZEC": "zcash", "OP": "optimism",
	"TIA": "celestia", "SEI": "sei-network", "APT": "aptos", "INJ": "injective-protocol",
	"TON": "the-open-network", "POL": "polygon-ecosystem-token", "RENDER": "render-token",
}

// CoinCandidate is one CoinGecko search hit.
type CoinCandidate struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Rank   int    `json:"market_cap_rank"`
}

// PickCoin is the pure half of coin_resolver.resolve: an exact symbol match
// first, then the best market cap rank (unranked sorts last).
func PickCoin(symbol string, coins []CoinCandidate) (CoinCandidate, bool) {
	want := strings.ToUpper(strings.TrimSpace(symbol))
	var exact []CoinCandidate
	for _, c := range coins {
		if strings.ToUpper(c.Symbol) == want {
			exact = append(exact, c)
		}
	}
	pool := exact
	if len(pool) == 0 {
		pool = coins
	}
	if len(pool) == 0 {
		return CoinCandidate{}, false
	}
	rank := func(c CoinCandidate) int {
		if c.Rank <= 0 {
			return 1 << 30
		}
		return c.Rank
	}
	sort.SliceStable(pool, func(i, j int) bool { return rank(pool[i]) < rank(pool[j]) })
	return pool[0], true
}

// ResolveCoin turns a symbol (or an id) into a CoinGecko id and canonical
// symbol.
func (s *Sources) ResolveCoin(ctx context.Context, symbol string) (id, sym string, ok bool) {
	want := strings.ToUpper(strings.TrimSpace(symbol))
	if want == "" {
		return "", "", false
	}
	if id, ok := KnownCoins[want]; ok {
		return id, want, true
	}
	var data struct {
		Coins []CoinCandidate `json:"coins"`
	}
	var headers map[string]string
	if s.CoinGeckoKey != "" {
		headers = map[string]string{"x-cg-demo-api-key": s.CoinGeckoKey}
	}
	if err := s.getJSON(ctx, s.CoinGeckoBase+"/api/v3/search?query="+url.QueryEscape(want), headers, &data); err != nil {
		return "", "", false
	}
	for _, c := range data.Coins {
		if strings.EqualFold(c.ID, strings.TrimSpace(symbol)) {
			return c.ID, strings.ToUpper(c.Symbol), true
		}
	}
	best, found := PickCoin(want, data.Coins)
	if !found {
		return "", "", false
	}
	return best.ID, strings.ToUpper(best.Symbol), true
}
