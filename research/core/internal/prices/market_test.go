package prices

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The market reader against one httptest server that plays CoinGecko,
// DexScreener, GeckoTerminal, DefiLlama and Yahoo with fictional assets.

var mkNow = time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)

type mkFake struct {
	mu    sync.Mutex
	calls map[string]int
	keys  []string // the CoinGecko key header seen on each CoinGecko call
	query []string // raw queries, to prove no key travels there
	delay time.Duration
}

func (f *mkFake) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func (f *mkFake) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		n += c
	}
	return n
}

// hourly makes n points an hour apart ending at mkNow, rising from start by step.
func hourly(n int, start, step float64) [][2]float64 {
	out := make([][2]float64, n)
	for i := 0; i < n; i++ {
		t := mkNow.Add(-time.Duration(n-1-i) * time.Hour)
		out[i] = [2]float64{float64(t.UnixMilli()), start + step*float64(i)}
	}
	return out
}

func (f *mkFake) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[r.URL.Path]++
	f.query = append(f.query, r.URL.RawQuery)
	if strings.HasPrefix(r.URL.Path, "/cg/") {
		f.keys = append(f.keys, r.Header.Get("x-cg-demo-api-key"))
	}
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	p := r.URL.Path
	enc := json.NewEncoder(w)
	switch {
	case p == "/cg/api/v3/coins/fictioncoin":
		_ = enc.Encode(map[string]any{
			"name": "Fiction Coin", "categories": []string{"Lending", "DeFi"}, "market_cap_rank": 412,
			"description": map[string]any{"en": "Fiction Coin is a <a href=\"https://fiction.example\">lending</a> market for imaginary loans. It settles on a test chain. It has a third sentence that is cut.\r\n\r\nA second paragraph."},
			"market_data": map[string]any{
				"current_price": map[string]float64{"usd": 1.25}, "market_cap": map[string]float64{"usd": 125e6},
				"fully_diluted_valuation": map[string]float64{"usd": 250e6}, "total_volume": map[string]float64{"usd": 4.2e6},
				"ath": map[string]float64{"usd": 3.1}, "price_change_percentage_24h": 2.5, "price_change_percentage_7d": -4.0,
				"price_change_percentage_30d": 12.0, "last_updated": mkNow.Format(time.RFC3339),
			},
		})
	case p == "/cg/api/v3/coins/fictioncoin/market_chart":
		_ = enc.Encode(map[string]any{"prices": hourly(90*24, 1, 0.0001)})
	case p == "/cg/api/v3/simple/price":
		_ = enc.Encode(map[string]any{"fictionproto-token": map[string]float64{"usd": 0.5, "usd_market_cap": 9e6, "usd_24h_vol": 1e5, "usd_24h_change": 1.5}})
	case p == "/dex/latest/dex/tokens/FakeMint1111111111111111111111111111111111":
		_ = enc.Encode(map[string]any{"pairs": []map[string]any{
			{"chainId": "solana", "dexId": "shallowswap", "url": "https://dexscreener.com/solana/shallow", "pairAddress": "FakePoolShallow11111111111111111111111111111",
				"priceUsd": "0.0009", "baseToken": map[string]string{"address": "FakeMint1111111111111111111111111111111111"},
				"liquidity": map[string]float64{"usd": 900}, "volume": map[string]float64{"h24": 10}, "priceChange": map[string]float64{"h24": -50}},
			{"chainId": "solana", "dexId": "deepswap", "url": "https://dexscreener.com/solana/deep", "pairAddress": "FakePoolDeep111111111111111111111111111111111",
				"priceUsd": "0.0012", "baseToken": map[string]string{"address": "FakeMint1111111111111111111111111111111111"},
				"liquidity": map[string]float64{"usd": 88000}, "volume": map[string]float64{"h24": 41000}, "priceChange": map[string]float64{"h24": 7.5},
				"fdv": 1.2e6, "marketCap": 1.1e6},
		}})
	case strings.HasPrefix(p, "/gt/api/v2/networks/solana/pools/FakePoolDeep111111111111111111111111111111111/ohlcv/"):
		frame := p[strings.LastIndex(p, "/")+1:]
		var rows [][]float64
		n, step := 720, time.Hour
		if frame == "day" {
			n, step = 90, 24*time.Hour
		}
		for i := 0; i < n; i++ { // newest first, as GeckoTerminal sends them
			t := mkNow.Add(-time.Duration(i) * step)
			rows = append(rows, []float64{float64(t.Unix()), 1, 1, 1, 0.0012 - float64(i)*0.000001, 100})
		}
		_ = enc.Encode(map[string]any{"data": map[string]any{"attributes": map[string]any{"ohlcv_list": rows}}})
	case p == "/llama/protocol/fictionproto":
		var tvl []map[string]any
		for i := 120; i >= 0; i-- {
			tvl = append(tvl, map[string]any{"date": mkNow.Add(-time.Duration(i) * 24 * time.Hour).Unix(), "totalLiquidityUSD": 1e6 + float64(120-i)*1e4})
		}
		_ = enc.Encode(map[string]any{"description": "Fiction Protocol lends pretend money.", "category": "Lending", "chains": []string{"Base"},
			"gecko_id": "fictionproto-token", "tvl": tvl})
	case p == "/llama/summary/fees/fictionproto":
		var chart [][2]float64
		for i := 60; i >= 0; i-- {
			chart = append(chart, [2]float64{float64(mkNow.Add(-time.Duration(i) * 24 * time.Hour).Unix()), 500})
		}
		_ = enc.Encode(map[string]any{"total24h": 500, "total30d": 15000, "totalDataChart": chart})
	case strings.HasPrefix(p, "/yahoo/v8/finance/chart/FICT"):
		day := r.URL.Query().Get("range") == "1d"
		var ts []int64
		var cl []float64
		n, step := 64, 24*time.Hour
		if day {
			n, step = 78, 5*time.Minute
		}
		for i := n - 1; i >= 0; i-- {
			ts = append(ts, mkNow.Add(-time.Duration(i)*step).Unix())
			cl = append(cl, 40+float64(n-i)*0.1)
		}
		_ = enc.Encode(map[string]any{"chart": map[string]any{"result": []map[string]any{{
			"meta":      map[string]any{"regularMarketPrice": 46.4, "chartPreviousClose": 45.0, "regularMarketVolume": 1000, "fiftyTwoWeekHigh": 60, "fiftyTwoWeekLow": 30, "regularMarketTime": mkNow.Unix(), "longName": "Fiction Robotics Inc", "fullExchangeName": "NasdaqGS"},
			"timestamp": ts, "indicators": map[string]any{"quote": []map[string]any{{"close": cl}}},
		}}}})
	default:
		http.NotFound(w, r)
	}
}

func newMarket(t *testing.T) (*mkFake, *Market) {
	t.Helper()
	f := &mkFake{}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	s := &Sources{HTTP: srv.Client(), CoinGeckoBase: srv.URL + "/cg", CoinGeckoKey: "<TEST_KEY>", DexBase: srv.URL + "/dex", YahooBase: srv.URL + "/yahoo"}
	m := NewMarket(s)
	m.GeckoTermBase, m.LlamaBase = srv.URL+"/gt", srv.URL+"/llama"
	m.Spacing = nil
	m.Now = func() time.Time { return mkNow }
	return f, m
}

func TestMarketFamilyPerKind(t *testing.T) {
	cases := []struct {
		t    MarketTarget
		want string
	}{
		{MarketTarget{Kind: "coin", CoinGeckoID: "fictioncoin"}, "coin"},
		{MarketTarget{Kind: "coin"}, ""},
		{MarketTarget{Kind: "token", Chain: "solana", Address: "FakeMint"}, "token"},
		{MarketTarget{Kind: "memecoin", CoinGeckoID: "fictionmeme"}, "coin"},
		{MarketTarget{Kind: "token"}, ""},
		{MarketTarget{Kind: "protocol", Slug: "fictionproto", CoinGeckoID: "fictionproto-token"}, "protocol"},
		{MarketTarget{Kind: "protocol", CoinGeckoID: "fictionproto-token"}, "coin"},
		{MarketTarget{Kind: "stock", Ticker: "FICT"}, "stock"},
		{MarketTarget{Kind: "stock"}, ""},
		{MarketTarget{Kind: "fx", Ticker: "EUR"}, ""},
	}
	for _, c := range cases {
		if got := Family(c.t); got != c.want {
			t.Errorf("Family(%+v) = %q, want %q", c.t, got, c.want)
		}
	}
}

func TestMarketCoinReadsCoinGeckoWithTheKeyInTheHeader(t *testing.T) {
	f, m := newMarket(t)
	v := m.Read(context.Background(), MarketTarget{Kind: "coin", CoinGeckoID: "fictioncoin"})
	if v.Family != "coin" || v.Primary != "price" || v.Source != "CoinGecko" {
		t.Fatalf("family %q primary %q source %q", v.Family, v.Primary, v.Source)
	}
	if *v.PriceUSD != 1.25 || *v.MarketCapUSD != 125e6 || *v.FDVUSD != 250e6 || *v.Volume24hUSD != 4.2e6 || *v.Rank != 412 {
		t.Fatalf("figures: %+v", v)
	}
	if *v.Change["24h"] != 2.5 || *v.Change["7d"] != -4 || *v.Change["30d"] != 12 || v.Change["90d"] == nil {
		t.Fatalf("change: %v", v.Change)
	}
	if strings.Join(v.Ranges, ",") != "24h,7d,30d,90d" {
		t.Fatalf("ranges %v", v.Ranges)
	}
	for _, r := range v.Ranges {
		if n := len(v.Series[r]); n < 2 || n > MaxPoints {
			t.Fatalf("range %s has %d points", r, n)
		}
		if !v.Covered[r] {
			t.Fatalf("range %s not covered", r)
		}
	}
	if v.Description != "Fiction Coin is a lending market for imaginary loans. It settles on a test chain." {
		t.Fatalf("description %q", v.Description)
	}
	if v.Category != "Lending" || strings.Join(v.Categories, ",") != "Lending,DeFi" {
		t.Fatalf("categories %q %v", v.Category, v.Categories)
	}
	if f.count("/cg/api/v3/coins/fictioncoin") != 1 || f.count("/cg/api/v3/coins/fictioncoin/market_chart") != 1 || f.total() != 2 {
		t.Fatalf("calls %v", f.calls)
	}
	for _, k := range f.keys {
		if k != "<TEST_KEY>" {
			t.Fatalf("CoinGecko call without the key header: %q", k)
		}
	}
	for _, q := range f.query {
		if strings.Contains(q, "TEST_KEY") {
			t.Fatalf("the key travelled in a query string: %s", q)
		}
	}
}

func TestMarketTokenUsesTheDeepestPairAndGeckoTerminal(t *testing.T) {
	f, m := newMarket(t)
	v := m.Read(context.Background(), MarketTarget{Kind: "token", Chain: "solana", Address: "FakeMint1111111111111111111111111111111111"})
	if v.Family != "token" || v.Pair != "FakePoolDeep111111111111111111111111111111111" || v.Dex != "deepswap" {
		t.Fatalf("pair %q dex %q", v.Pair, v.Dex)
	}
	if *v.PriceUSD != 0.0012 || *v.LiquidityUSD != 88000 || *v.Volume24hUSD != 41000 || *v.Change["24h"] != 7.5 || *v.FDVUSD != 1.2e6 {
		t.Fatalf("figures from the shallow pair? %+v", v)
	}
	if strings.Join(v.Ranges, ",") != "24h,7d,30d,90d" {
		t.Fatalf("ranges %v", v.Ranges)
	}
	if f.count("/gt/api/v2/networks/solana/pools/FakePoolDeep111111111111111111111111111111111/ohlcv/hour") != 1 ||
		f.count("/gt/api/v2/networks/solana/pools/FakePoolDeep111111111111111111111111111111111/ohlcv/day") != 1 {
		t.Fatalf("calls %v", f.calls)
	}
	if f.count("/cg/api/v3/coins/fictioncoin") != 0 {
		t.Fatal("a token asked CoinGecko's coin page")
	}
	// the hourly stretch replaces the daily one where both exist: the 7d line is hourly
	s := v.Series["7d"]
	if gap := s[len(s)-1].T - s[len(s)-2].T; gap != time.Hour.Milliseconds() {
		t.Fatalf("7d line is not hourly at its end: gap %d ms", gap)
	}
}

func TestMarketProtocolChartsTVLWithFeesSecond(t *testing.T) {
	f, m := newMarket(t)
	v := m.Read(context.Background(), MarketTarget{Kind: "protocol", Slug: "FictionProto"})
	if v.Family != "protocol" || v.Primary != "tvl" {
		t.Fatalf("family %q primary %q", v.Family, v.Primary)
	}
	if *v.TVLUSD != 1e6+120*1e4 || *v.Fees24hUSD != 500 || *v.Fees30dUSD != 15000 {
		t.Fatalf("figures %+v", v)
	}
	if strings.Join(v.Ranges, ",") != "7d,30d,90d" {
		t.Fatalf("a daily TVL line offers no 24h range: %v", v.Ranges)
	}
	if v.SecondaryLabel != "Fees a day" || len(v.Secondary["30d"]) < 3 {
		t.Fatalf("fees line %q %d", v.SecondaryLabel, len(v.Secondary["30d"]))
	}
	if v.Description != "Fiction Protocol lends pretend money." || v.Category != "Lending" || strings.Join(v.Categories, ",") != "Lending" {
		t.Fatalf("about %q %q %v", v.Description, v.Category, v.Categories)
	}
	// DefiLlama named the coin, so its price came from CoinGecko's simple price
	if f.count("/cg/api/v3/simple/price") != 1 || v.PriceUSD == nil || *v.PriceUSD != 0.5 || v.Source != "DefiLlama and CoinGecko" {
		t.Fatalf("protocol coin price: %v %v", v.PriceUSD, v.Source)
	}
	if f.count("/llama/protocol/fictionproto") != 1 {
		t.Fatalf("slug not lower-cased: %v", f.calls)
	}
}

func TestMarketStockReadsYahooOnly(t *testing.T) {
	f, m := newMarket(t)
	v := m.Read(context.Background(), MarketTarget{Kind: "stock", Ticker: "fict"})
	if v.Family != "stock" || *v.PriceUSD != 46.4 || *v.High52wUSD != 60 || *v.Low52wUSD != 30 {
		t.Fatalf("figures %+v", v)
	}
	if ch := *v.Change["24h"]; ch < 3.11 || ch > 3.12 {
		t.Fatalf("24h change %v", ch)
	}
	if v.Description != "Fiction Robotics Inc, listed on NasdaqGS." {
		t.Fatalf("description %q", v.Description)
	}
	if strings.Join(v.Ranges, ",") != "24h,7d,30d,90d" && strings.Join(v.Ranges, ",") != "24h,7d,30d" {
		t.Fatalf("ranges %v", v.Ranges)
	}
	if f.count("/yahoo/v8/finance/chart/FICT") != 2 || f.total() != 2 {
		t.Fatalf("calls %v", f.calls)
	}
}

func TestMarketCachesForTheTTLAndRefetchesAfter(t *testing.T) {
	f, m := newMarket(t)
	now := mkNow
	m.Now = func() time.Time { return now }
	tg := MarketTarget{Kind: "coin", CoinGeckoID: "fictioncoin"}
	if v := m.Read(context.Background(), tg); v.Cached {
		t.Fatal("first read reported cached")
	}
	now = now.Add(4 * time.Minute)
	v := m.Read(context.Background(), tg)
	if !v.Cached || f.total() != 2 {
		t.Fatalf("second read within 5 min fetched again: cached %v, calls %d", v.Cached, f.total())
	}
	now = now.Add(2 * time.Minute)
	if v := m.Read(context.Background(), tg); v.Cached || f.total() != 4 {
		t.Fatalf("read after the TTL served the cache: cached %v, calls %d", v.Cached, f.total())
	}
}

func TestMarketTimeoutServesWhatArrivedAndRetriesSoon(t *testing.T) {
	f, m := newMarket(t)
	f.delay = 2 * time.Second
	m.Timeout = 150 * time.Millisecond
	now := mkNow
	m.Now = func() time.Time { return now }
	tg := MarketTarget{Kind: "coin", CoinGeckoID: "fictioncoin"}
	start := time.Now()
	v := m.Read(context.Background(), tg)
	if el := time.Since(start); el > time.Second {
		t.Fatalf("the read waited %v past a 150 ms timeout", el)
	}
	if !v.Partial || v.PriceUSD != nil || len(v.Ranges) != 0 {
		t.Fatalf("timed out read: %+v", v)
	}
	if !strings.Contains(strings.Join(v.Notes, " "), "did not all answer") {
		t.Fatalf("notes %v", v.Notes)
	}
	// A failure is cached for FailTTL (one minute), then asked again.
	calls := f.total()
	if v := m.Read(context.Background(), tg); !v.Cached || f.total() != calls {
		t.Fatalf("failure not cached: %v %d", v.Cached, f.total())
	}
	now = now.Add(61 * time.Second)
	f.mu.Lock()
	f.delay = 0
	f.mu.Unlock()
	if v := m.Read(context.Background(), tg); v.Cached || v.PriceUSD == nil {
		t.Fatalf("failure cached past FailTTL: %+v", v)
	}
}

func TestMarketCallerContextEndsWithoutKillingTheFetch(t *testing.T) {
	f, m := newMarket(t)
	f.delay = 300 * time.Millisecond
	tg := MarketTarget{Kind: "coin", CoinGeckoID: "fictioncoin"}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if v := m.Read(ctx, tg); !v.Partial {
		t.Fatal("an ended request did not say the read was partial")
	}
	// the shared fetch finishes and fills the cache for the next caller
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if v := m.Read(context.Background(), tg); v.PriceUSD != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the fetch never completed after its first caller left")
}

func TestMarketOneFetchForManyCallers(t *testing.T) {
	f, m := newMarket(t)
	f.delay = 100 * time.Millisecond
	tg := MarketTarget{Kind: "stock", Ticker: "FICT"}
	var wg sync.WaitGroup
	var priced atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v := m.Read(context.Background(), tg); v.PriceUSD != nil {
				priced.Add(1)
			}
		}()
	}
	wg.Wait()
	if priced.Load() != 8 || f.total() != 2 {
		t.Fatalf("8 callers: %d priced, %d upstream calls (want 2)", priced.Load(), f.total())
	}
}

func TestMarketNoSourceSaysWhy(t *testing.T) {
	f, m := newMarket(t)
	v := m.Read(context.Background(), MarketTarget{Kind: "coin"})
	if v.Family != "" || len(v.Notes) != 1 || f.total() != 0 {
		t.Fatalf("%+v, calls %d", v, f.total())
	}
}

func TestStoredFillsWhatTheSourcesLeftShort(t *testing.T) {
	v := emptyView("coin", "")
	var marks []Point
	for i := 0; i < 48*2; i++ { // every 30 min for two days
		marks = append(marks, Point{T: mkNow.Add(-time.Duration(95-i) * 30 * time.Minute).UnixMilli(), V: 2 + float64(i)/100})
	}
	at := mkNow.Add(-48 * time.Hour)
	Stored(&v, marks, map[string]float64{"market_cap_usd": 5e6, "market_cap_rank": 900, "volume_24h_usd": 7e4}, &at)
	if v.PriceUSD == nil || *v.PriceUSD != marks[len(marks)-1].V {
		t.Fatalf("price %v", v.PriceUSD)
	}
	if strings.Join(v.Ranges, ",") != "24h,7d" || v.Covered["7d"] {
		t.Fatalf("two days of marks: ranges %v covered %v", v.Ranges, v.Covered)
	}
	if *v.MarketCapUSD != 5e6 || *v.Rank != 900 || *v.Volume24hUSD != 7e4 {
		t.Fatalf("signals %+v", v)
	}
	notes := strings.Join(v.Notes, " ")
	if !strings.Contains(notes, "own price marks") || !strings.Contains(notes, "listing on 10 Oct") {
		t.Fatalf("notes %q", notes)
	}
	// a source's figures are never overwritten by the find's
	w := emptyView("coin", "")
	p := 9.0
	w.MarketCapUSD = &p
	Stored(&w, nil, map[string]float64{"market_cap_usd": 1}, nil)
	if *w.MarketCapUSD != 9 {
		t.Fatal("a stored signal replaced a live figure")
	}
}

func TestDescribeKeepsTwoPlainSentences(t *testing.T) {
	for in, want := range map[string]string{
		"":                                 "",
		"One &amp; only.":                  "One & only.",
		"<p>A.</p> <b>B!</b> C? D.":        "A. B!",
		"No full stop at all":              "No full stop at all",
		"First.\n\nSecond paragraph here.": "First.",
	} {
		if got := Describe(in); got != want {
			t.Errorf("Describe(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("word ", 120)
	if got := Describe(long); len([]rune(got)) > 360 || !strings.HasSuffix(got, "...") {
		t.Errorf("long description %d runes", len([]rune(got)))
	}
}

func TestCleanCategoriesDropsBlanksAndRepeats(t *testing.T) {
	if got := strings.Join(cleanCategories([]string{" Lending ", "", "lending", "Real World Assets (RWA)"}), "|"); got != "Lending|Real World Assets (RWA)" {
		t.Fatalf("got %q", got)
	}
	if cleanCategories([]string{""}) != nil {
		t.Fatal("blank only should be nil")
	}
}
