package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Every body and address here is synthetic: made-up base58-looking strings
// (FakePool..., FakeMint..., FakeWallet...) and the public wrapped SOL mint.

const wsolMint = "So11111111111111111111111111111111111111112"

// fakeAddr is a made-up base58-alphabet address: prefix then i in digits 1-9.
func fakeAddr(prefix string, i int) string {
	var d []byte
	for n := i + 1; n > 0; n /= 9 {
		d = append([]byte{byte('1' + n%9)}, d...)
	}
	s := prefix + string(d)
	return s + strings.Repeat("x", 44-len(s))
}

type cgRecorded struct {
	Path  string
	Query url.Values
	Raw   string
	Pro   string
	Demo  string
}

// cgServer records every request and answers with body(path).
func cgServer(t *testing.T, body func(r *http.Request) string) (*CoinGecko, *[]cgRecorded) {
	t.Helper()
	var mu sync.Mutex
	var got []cgRecorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, cgRecorded{Path: r.URL.EscapedPath(), Query: r.URL.Query(), Raw: r.URL.RawQuery,
			Pro: r.Header.Get("x-cg-pro-api-key"), Demo: r.Header.Get("x-cg-demo-api-key")})
		mu.Unlock()
		b := `{"data":[]}`
		if body != nil {
			b = body(r)
		}
		w.Write([]byte(b))
	}))
	t.Cleanup(srv.Close)
	g := NewCoinGeckoPro(NewTestClients("").HTTP, fakeCGKey)
	g.base = srv.URL
	return g, &got
}

func TestCoinGeckoGetPrefixHeaderAndNoKeyInURL(t *testing.T) {
	g, got := cgServer(t, func(*http.Request) string { return `{"ok":true}` })
	ctx := Fresh(context.Background())
	for in, want := range map[string]string{
		"/api/v3/onchain/categories?page=2": "/api/v3/onchain/categories",
		"/onchain/networks/solana/dexes":    "/api/v3/onchain/networks/solana/dexes",
		"simple/price?ids=example-coin":     "/api/v3/simple/price",
		"/api/v3":                           "/api/v3",
	} {
		*got = nil
		var out struct{ OK bool }
		r, err := g.Get(ctx, in, &out)
		if err != nil || !out.OK {
			t.Fatalf("Get(%q) = %+v, %v", in, out, err)
		}
		rec := (*got)[0]
		if rec.Path != want || rec.Pro != fakeCGKey || rec.Demo != "" {
			t.Fatalf("Get(%q) sent %+v, want path %q", in, rec, want)
		}
		if strings.Contains(r.URL, fakeCGKey) || strings.Contains(rec.Raw, fakeCGKey) {
			t.Fatalf("key in URL: %s ? %s", r.URL, rec.Raw)
		}
	}
	if (*got)[0].Path == "" {
		t.Fatal("no request")
	}
	*got = nil
	for _, bad := range []string{
		"https://elsewhere.example.test/api/v3/ping",
		"//elsewhere.example.test/api/v3/ping",
		"/simple/price?ids=a&x_cg_pro_api_key=" + fakeCGKey,
		"/simple/price?x_cg_demo_api_key=" + fakeCGKey,
		"/simple/price?api_key=" + fakeCGKey,
		"",
	} {
		_, err := g.Get(ctx, bad, nil)
		if err == nil {
			t.Errorf("Get(%q) must fail", bad)
		} else if strings.Contains(err.Error(), fakeCGKey) {
			t.Errorf("error carries the key: %v", err)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("refused Gets reached the server: %+v", *got)
	}
	if SafeURL("https://pro-api.coingecko.com/api/v3/ping?x_cg_pro_api_key="+fakeCGKey+"&a=1") != "https://pro-api.coingecko.com/api/v3/ping?a=1" {
		t.Fatal("SafeURL must drop CoinGecko's query key")
	}
}

func TestCoinGeckoOnchainAndMarketPaths(t *testing.T) {
	g, got := cgServer(t, func(r *http.Request) string {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v3/simple/"):
			return `{}`
		case strings.Contains(r.URL.Path, "/ohlcv/"), strings.HasSuffix(r.URL.Path, "/info"),
			strings.HasSuffix(r.URL.Path, "/top_holders"), strings.Contains(r.URL.Path, "/token_price/"),
			strings.HasSuffix(r.URL.Path, "/balances"),
			strings.HasPrefix(r.URL.Path, "/api/v3/onchain/networks/solana/pools/") && strings.Count(r.URL.Path, "/") == 7:
			return `{"data":{"id":"x","type":"x","attributes":{}}}`
		case strings.HasSuffix(r.URL.Path, "/market_chart"):
			return `{"prices":[]}`
		case strings.HasSuffix(r.URL.Path, "/top_gainers_losers"):
			return `{"top_gainers":[],"top_losers":[]}`
		case strings.HasSuffix(r.URL.Path, "/insights"):
			return `[]`
		}
		return `{"data":[]}`
	})
	ctx := context.Background()
	pool, mint, wallet := fakeAddr("FakePool", 1), fakeAddr("FakeMint", 2), fakeAddr("FakeWallet", 3)
	type tc struct {
		name  string
		call  func() error
		path  string
		query string // url.Values.Encode form
	}
	e2 := func(_ any, _ *Resp, err error) error { return err }
	e2s := func(_ any, _ []*Resp, err error) error { return err }
	cases := []tc{
		{"pool", func() error {
			return e2(g.OnchainPool(ctx, "", pool, url.Values{"include": {"base_token,quote_token,dex"}}))
		}, "/api/v3/onchain/networks/solana/pools/" + pool, "include=base_token%2Cquote_token%2Cdex"},
		{"pools multi", func() error { return e2s(g.OnchainPoolsMulti(ctx, "eth", []string{pool, mint}, nil)) },
			"/api/v3/onchain/networks/eth/pools/multi/" + pool + "," + mint, ""},
		{"trades", func() error {
			return e2(g.OnchainPoolTrades(ctx, "", pool, CGTradesOpts{TradeVolumeUSDGreaterThan: 12.5, Token: "quote", TradingPeriod: "7d", IncludeAnomalous: true, Cursor: "c1", PerPage: 300}))
		}, "/api/v3/onchain/networks/solana/pools/" + pool + "/trades",
			"cursor=c1&include_anomalous=true&per_page=300&token=quote&trade_volume_in_usd_greater_than=12.5&trading_period=7d"},
		{"trades range", func() error {
			return e2(g.OnchainPoolTradesRange(ctx, "", pool, "2026-01-02T03:04", "2026-01-03", CGTradesOpts{TradingPeriod: "1d"}))
		}, "/api/v3/onchain/networks/solana/pools/" + pool + "/trades/range", "from=2026-01-02T03%3A04&to=2026-01-03"},
		{"ohlcv", func() error {
			return e2(g.OnchainPoolOHLCV(ctx, "", pool, "minute", CGOHLCVOpts{Aggregate: 15, BeforeTimestamp: 1700000000, Limit: 1000, Currency: "token", Token: "base", IncludeEmpty: true}))
		}, "/api/v3/onchain/networks/solana/pools/" + pool + "/ohlcv/minute",
			"aggregate=15&before_timestamp=1700000000&currency=token&include_empty_intervals=true&limit=1000&token=base"},
		{"liquidity events", func() error {
			return e2(g.OnchainPoolLiquidityEvents(ctx, "", pool, CGLiquidityOpts{Kind: "remove", VolumeUSDGreaterThan: 1000, PerPage: 50}))
		}, "/api/v3/onchain/networks/solana/pools/" + pool + "/liquidity_events", "kind=remove&per_page=50&volume_in_usd_greater_than=1000"},
		{"token info", func() error { return e2(g.OnchainTokenInfo(ctx, "", mint)) },
			"/api/v3/onchain/networks/solana/tokens/" + mint + "/info", ""},
		{"token pools", func() error {
			return e2(g.OnchainTokenPools(ctx, "", mint, url.Values{"page": {"2"}, "sort": {"h24_volume_usd_desc"}}))
		}, "/api/v3/onchain/networks/solana/tokens/" + mint + "/pools", "page=2&sort=h24_volume_usd_desc"},
		{"top holders", func() error { return e2(g.OnchainTopHolders(ctx, "", mint, "max", true)) },
			"/api/v3/onchain/networks/solana/tokens/" + mint + "/top_holders", "holders=max&include_pnl_details=true"},
		{"megafilter", func() error {
			return e2(g.OnchainMegafilter(ctx, CGMegafilter{Networks: []string{"solana"}, Dexes: []string{"raydium", "pumpswap"}, Sort: "h24_volume_usd_desc", Page: 3,
				Checks: []string{"good_gt_score", "on_coingecko"}, Min: map[string]float64{"reserve_in_usd": 50000}, Max: map[string]float64{"pool_created_hour": 48},
				TxCountDuration: "1h", Extra: url.Values{"include": {"base_token"}}}))
		}, "/api/v3/onchain/pools/megafilter",
			"checks=good_gt_score%2Con_coingecko&dexes=raydium%2Cpumpswap&include=base_token&networks=solana&page=3&pool_created_hour_max=48&reserve_in_usd_min=50000&sort=h24_volume_usd_desc&tx_count_duration=1h"},
		{"new pools", func() error { return e2(g.OnchainNewPools(ctx, "", url.Values{"page": {"1"}})) },
			"/api/v3/onchain/networks/solana/new_pools", "page=1"},
		{"onchain price", func() error {
			return e2s(g.OnchainTokenPrice(ctx, "", []string{wsolMint, mint}, url.Values{"include_market_cap": {"true"}}))
		}, "/api/v3/onchain/simple/networks/solana/token_price/" + wsolMint + "," + mint, "include_market_cap=true"},
		{"tokens multi", func() error {
			return e2s(g.OnchainTokensMulti(ctx, "", []string{wsolMint, mint}, url.Values{"include": {"top_pools"}}))
		}, "/api/v3/onchain/networks/solana/tokens/multi/" + wsolMint + "," + mint, "include=top_pools"},
		{"dexes", func() error { return e2(g.OnchainDexes(ctx, "", 2)) }, "/api/v3/onchain/networks/solana/dexes", "page=2"},
		{"categories", func() error { return e2(g.OnchainCategories(ctx, 0, "h24_tx_count_desc")) }, "/api/v3/onchain/categories", "sort=h24_tx_count_desc"},
		{"wallet trades", func() error {
			return e2(g.OnchainWalletTrades(ctx, "", wallet, CGWalletTradesOpts{From: "2026-01-01", To: "2026-01-15", PerPage: 100}))
		}, "/api/v3/onchain/networks/solana/wallets/" + wallet + "/trades", "from=2026-01-01&per_page=100&to=2026-01-15"},
		{"wallet balances", func() error {
			return e2(g.OnchainWalletBalances(ctx, wallet, []string{"solana", "base"}, url.Values{"token_type": {"non_native"}}))
		}, "/api/v3/onchain/wallets/" + wallet + "/balances", "networks=solana%2Cbase&token_type=non_native"},
		{"simple price", func() error {
			return e2(g.SimplePrice(ctx, []string{"example-coin", "other-coin"}, nil, url.Values{"include_24hr_change": {"true"}}))
		}, "/api/v3/simple/price", "ids=example-coin%2Cother-coin&include_24hr_change=true&vs_currencies=usd"},
		{"simple token price", func() error {
			return e2(g.SimpleTokenPrice(ctx, "solana", []string{wsolMint}, []string{"usd", "eur"}, nil))
		}, "/api/v3/simple/token_price/solana", "contract_addresses=" + wsolMint + "&vs_currencies=usd%2Ceur"},
		{"market chart", func() error { return e2(g.MarketChart(ctx, "example-coin", 30)) },
			"/api/v3/coins/example-coin/market_chart", "days=30&interval=daily&vs_currency=usd"},
		{"market chart with", func() error {
			return e2(g.MarketChartWith(ctx, "example-coin", CGMarketChartOpts{VsCurrency: "eur", Days: "max", Precision: "full"}))
		}, "/api/v3/coins/example-coin/market_chart", "days=max&precision=full&vs_currency=eur"},
		{"top gainers", func() error { return e2(g.TopGainersLosers(ctx, "", "7d", url.Values{"top_coins": {"300"}})) },
			"/api/v3/coins/top_gainers_losers", "duration=7d&top_coins=300&vs_currency=usd"},
		{"insights", func() error {
			return e2(g.Insights(ctx, CGInsightsOpts{CoinID: "example-coin", PerPage: 20, From: "2026-01-01", To: "2026-01-31"}))
		}, "/api/v3/insights", "coin_id=example-coin&from=2026-01-01&per_page=20&to=2026-01-31"},
	}
	for _, c := range cases {
		*got = nil
		if err := c.call(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(*got) != 1 {
			t.Fatalf("%s: %d requests", c.name, len(*got))
		}
		rec := (*got)[0]
		if rec.Path != c.path {
			t.Errorf("%s: path %q, want %q", c.name, rec.Path, c.path)
		}
		if q := rec.Query.Encode(); q != c.query {
			t.Errorf("%s: query %q, want %q", c.name, q, c.query)
		}
		if rec.Pro != fakeCGKey || strings.Contains(rec.Raw, fakeCGKey) {
			t.Errorf("%s: pro header %q, raw query %q", c.name, rec.Pro, rec.Raw)
		}
	}
	if _, _, err := g.OnchainWalletTrades(ctx, "", wallet, CGWalletTradesOpts{From: "2026-01-01"}); err == nil {
		t.Error("wallet trades with only from must fail before calling")
	}
}

func TestCoinGeckoOnchainBatching(t *testing.T) {
	g, got := cgServer(t, func(r *http.Request) string {
		p := r.URL.EscapedPath()
		addrs := strings.Split(p[strings.LastIndexByte(p, '/')+1:], ",")
		if strings.Contains(p, "/token_price/") {
			prices := map[string]string{}
			for _, a := range addrs {
				prices[a] = "1.5"
			}
			b, _ := json.Marshal(map[string]any{"data": map[string]any{"id": "req", "type": "simple_token_price", "attributes": map[string]any{"token_prices": prices}}})
			return string(b)
		}
		var data []map[string]any
		for _, a := range addrs {
			data = append(data, map[string]any{"id": "solana_" + a, "type": "pool", "attributes": map[string]any{"address": a, "reserve_in_usd": "1000.25"},
				"relationships": map[string]any{"quote_token": map[string]any{"data": map[string]any{"id": "solana_" + wsolMint, "type": "token"}}}})
		}
		inc := []map[string]any{{"id": "solana_" + wsolMint, "type": "token", "attributes": map[string]any{"address": wsolMint, "symbol": "SOL", "decimals": 9}}}
		b, _ := json.Marshal(map[string]any{"data": data, "included": inc})
		return string(b)
	})
	ctx := context.Background()
	addrs := make([]string, 120)
	for i := range addrs {
		addrs[i] = fakeAddr("FakePool", i)
	}
	pools, resps, err := g.OnchainPoolsMulti(ctx, "", addrs, url.Values{"include": {"quote_token"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(*got) != 3 || len(resps) != 3 {
		t.Fatalf("calls = %d, resps = %d, want 3", len(*got), len(resps))
	}
	for i, want := range []int{50, 50, 20} {
		p := (*got)[i].Path
		n := len(strings.Split(p[strings.LastIndex(p, "/")+1:], ","))
		if n != want || (*got)[i].Query.Get("include") != "quote_token" {
			t.Errorf("call %d: %d addresses (%s), want %d", i, n, (*got)[i].Raw, want)
		}
	}
	if len(pools.Data) != 120 || pools.Data[0].Attributes.Address != addrs[0] || pools.Data[119].Attributes.Address != addrs[119] {
		t.Fatalf("merged %d pools", len(pools.Data))
	}
	if len(pools.Included) != 1 {
		t.Fatalf("included not deduplicated: %d", len(pools.Included))
	}
	ref := pools.Data[7].Rel("quote_token")
	inc, ok := pools.Find(ref.Type, ref.ID)
	var tok CGIncludedToken
	if !ok || DecodeIncluded(inc, &tok) != nil || tok.Symbol != "SOL" || tok.Decimals != 9 {
		t.Fatalf("included quote token = %+v %v", tok, ok)
	}
	if f, ok := pools.Data[0].Attributes.ReserveUSD.Float(); !ok || f != 1000.25 {
		t.Fatalf("reserve = %v %v", f, ok)
	}

	*got = nil
	if out, _, err := g.OnchainPoolsMulti(ctx, "", addrs[:50], nil); err != nil || len(*got) != 1 || len(out.Data) != 50 {
		t.Fatalf("exactly 50 must be one call: %d calls, %v", len(*got), err)
	}
	*got = nil
	if out, _, err := g.OnchainPoolsMulti(ctx, "", nil, nil); err != nil || len(*got) != 0 || len(out.Data) != 0 {
		t.Fatalf("no addresses must make no call: %d", len(*got))
	}

	*got = nil
	tokens := make([]string, 150)
	for i := range tokens {
		tokens[i] = fakeAddr("FakeMint", i)
	}
	prices, resps, err := g.OnchainTokenPrice(ctx, "", tokens, nil)
	if err != nil || len(*got) != 2 || len(resps) != 2 || len(prices.Data.Attributes.TokenPrices) != 150 {
		t.Fatalf("token price batches: %d calls, %d prices, %v", len(*got), len(prices.Data.Attributes.TokenPrices), err)
	}

	*got = nil
	if _, _, err := g.OnchainTokensMulti(ctx, "", tokens[:51], nil); err != nil || len(*got) != 2 {
		t.Fatalf("tokens multi of 51 must be two calls: %d, %v", len(*got), err)
	}
}

func TestCoinGeckoTypedDecode(t *testing.T) {
	bodies := map[string]string{
		"ohlcv": `{"data":{"id":"req","type":"ohlcv_request_response","attributes":{"ohlcv_list":[[1700003600,2,3,1,2.5,100],[1700000000,1,2,0.5,2,50]]}},
			"meta":{"base":{"address":"` + fakeAddr("FakeMint", 1) + `","name":"Example Token","symbol":"EXT","coingecko_coin_id":null},"quote":{"address":"` + wsolMint + `","symbol":"SOL"}}}`,
		"holders": `{"data":{"id":"solana_x","type":"top_holder","attributes":{"last_updated_at":"2026-01-01T00:00:00Z","holders":[
			{"rank":1,"address":"` + fakeAddr("FakeWallet", 1) + `","label":null,"amount":"1000.5","percentage":"10.25","value":"42","average_buy_price_usd":null,"total_buy_count":null}]}}}`,
		"trades": `{"data":[{"id":"t1","type":"trade","attributes":{"block_number":12,"tx_hash":"FakeTx111","tx_from_address":"` + fakeAddr("FakeWallet", 2) + `",
			"from_token_amount":"1.5","to_token_amount":"3000","price_from_in_usd":"100","price_to_in_usd":"0.05","volume_in_usd":"150","kind":"buy","is_anomalous":false,
			"block_timestamp":"2026-01-01T00:00:00Z"}}],"meta":{"next_cursor":"next-1"}}`,
		"movers": `{"top_gainers":[{"id":"example-coin","symbol":"exc","name":"Example Coin","image":"https://example.test/i.png","market_cap_rank":12,"usd":1.25,"usd_24h_vol":1000,"usd_7d_change":null}],"top_losers":[]}`,
		"simple": `{"example-coin":{"usd":2.5,"usd_24h_change":null}}`,
	}
	g, _ := cgServer(t, func(r *http.Request) string {
		switch {
		case strings.Contains(r.URL.Path, "/ohlcv/"):
			return bodies["ohlcv"]
		case strings.HasSuffix(r.URL.Path, "/top_holders"):
			return bodies["holders"]
		case strings.HasSuffix(r.URL.Path, "/trades"):
			return bodies["trades"]
		case strings.HasSuffix(r.URL.Path, "/top_gainers_losers"):
			return bodies["movers"]
		}
		return bodies["simple"]
	})
	ctx := context.Background()
	o, _, err := g.OnchainPoolOHLCV(ctx, "", "FakePool1", "hour", CGOHLCVOpts{})
	if err != nil {
		t.Fatal(err)
	}
	cs := o.Candles()
	if len(cs) != 2 || cs[0].Time.Unix() != 1700003600 || cs[0].Close != 2.5 || cs[1].Volume != 50 || o.Meta.Base.Symbol != "EXT" || o.Meta.Quote.Address != wsolMint {
		t.Fatalf("ohlcv = %+v %+v", cs, o.Meta)
	}
	h, _, err := g.OnchainTopHolders(ctx, "", "FakeMint1", "", false)
	if err != nil || len(h.Data.Attributes.Holders) != 1 || h.Data.Attributes.Holders[0].Percentage != "10.25" || h.Data.Attributes.Holders[0].AverageBuyPriceUSD != "" {
		t.Fatalf("holders = %+v %v", h, err)
	}
	tr, _, err := g.OnchainPoolTrades(ctx, "", "FakePool1", CGTradesOpts{})
	if err != nil || len(tr.Data) != 1 || tr.Data[0].Attributes.Kind != "buy" || tr.Meta.NextCursor == nil || *tr.Meta.NextCursor != "next-1" {
		t.Fatalf("trades = %+v %v", tr, err)
	}
	if v, ok := tr.Data[0].Attributes.VolumeInUSD.Float(); !ok || v != 150 {
		t.Fatalf("volume = %v", v)
	}
	m, _, err := g.TopGainersLosers(ctx, "", "", nil)
	if err != nil || len(m.TopGainers) != 1 {
		t.Fatalf("movers = %+v %v", m, err)
	}
	mv := m.TopGainers[0]
	if mv.ID != "example-coin" || *mv.MarketCapRank != 12 || *mv.Figures["usd"] != 1.25 || mv.Figures["usd_7d_change"] != nil {
		t.Fatalf("mover = %+v", mv)
	}
	if _, ok := mv.Figures["usd_7d_change"]; !ok {
		t.Fatal("null figure must be kept as nil")
	}
	sp, _, err := g.SimplePrice(ctx, []string{"example-coin"}, nil, nil)
	if p, ok := sp.Price("example-coin", "usd"); err != nil || !ok || p != 2.5 {
		t.Fatalf("simple price = %v %v", sp, err)
	}
	if _, ok := sp.Price("example-coin", "usd_24h_change"); ok {
		t.Fatal("null change must read as absent")
	}

	var d struct{ A, B, C CGDec }
	if err := json.Unmarshal([]byte(`{"A":"0.000012345678901234567890","B":12.5,"C":null}`), &d); err != nil || d.A != "0.000012345678901234567890" || d.B != "12.5" || d.C != "" {
		t.Fatalf("CGDec = %+v %v", d, err)
	}
}

func TestCoinGeckoOnchainReplay(t *testing.T) {
	dir := t.TempDir()
	pool := fakeAddr("FakePool", 4)
	// Fixture names come from ReplayName of the request each method sends.
	name := func(rawURL string) string {
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ReplayName(req)
	}
	write := func(n, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, n), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := CoinGeckoProRoot + "/api/v3"
	write(name(root+"/onchain/networks/solana/pools/"+pool+"?include=dex"),
		`{"data":{"id":"solana_`+pool+`","type":"pool","attributes":{"address":"`+pool+`","name":"EXT / SOL","reserve_in_usd":"5000","transactions":{"h24":{"buys":3,"sells":4,"buyers":2,"sellers":1}}},
		"relationships":{"dex":{"data":{"id":"example-dex","type":"dex"}}}}}`)
	write(name(root+"/onchain/networks/solana/pools/"+pool+"/ohlcv/day?limit=2"),
		`{"data":{"id":"r","type":"ohlcv_request_response","attributes":{"ohlcv_list":[[1700006400,1,1,1,1,9]]}},"meta":{}}`)
	write(name(root+"/simple/price?vs_currencies=usd&ids=example-coin"), `{"example-coin":{"usd":3}}`)
	write(name(root+"/onchain/categories?page=1"), `{"data":[{"id":"example-category","type":"category","attributes":{"name":"Example","h24_tx_count":5}}]}`)

	g := NewCoinGeckoProReplay(New(""), "", dir)
	ctx := context.Background()
	p, r, err := g.OnchainPool(ctx, "", pool, url.Values{"include": {"dex"}})
	if err != nil || !r.Replay || p.Data.Attributes.Name != "EXT / SOL" || p.Data.Rel("dex").ID != "example-dex" || p.Data.Attributes.Transactions["h24"].Sellers != 1 {
		t.Fatalf("replayed pool = %+v, %v", p, err)
	}
	o, _, err := g.OnchainPoolOHLCV(ctx, "", pool, "day", CGOHLCVOpts{Limit: 2})
	if err != nil || len(o.Candles()) != 1 || o.Candles()[0].Volume != 9 {
		t.Fatalf("replayed ohlcv = %+v, %v", o, err)
	}
	sp, _, err := g.SimplePrice(ctx, []string{"example-coin"}, nil, nil)
	if err != nil || *sp["example-coin"]["usd"] != 3 {
		t.Fatalf("replayed simple price = %v, %v", sp, err)
	}
	var cats CGOnchainCategories
	if r, err := g.Get(ctx, "/onchain/categories?page=1", &cats); err != nil || !r.Replay || cats.Data[0].Attributes.H24TxCount != 5 {
		t.Fatalf("replayed Get = %+v, %v", cats, err)
	}
	if _, _, err := g.OnchainDexes(ctx, "", 0); !errors.Is(err, ErrNoFixture) ||
		!strings.Contains(err.Error(), "pro-api.coingecko.com_api_v3_onchain_networks_solana_dexes.json") {
		t.Fatalf("missing fixture error = %v", err)
	}
}

func TestReplayNameBody(t *testing.T) {
	post := func(body string) (*http.Request, []byte) {
		r, _ := http.NewRequest(http.MethodPost, "https://rpc.example.test/?api-key="+fakeCGKey, strings.NewReader(body))
		return r, []byte(body)
	}
	a := `{"jsonrpc":"2.0","id":1,"method":"getBalance","params":["` + fakeAddr("FakeWallet", 1) + `"]}`
	aReordered := "{ \"method\": \"getBalance\",\n \"params\": [\"" + fakeAddr("FakeWallet", 1) + "\"], \"id\": 1, \"jsonrpc\": \"2.0\" }"
	b := `{"jsonrpc":"2.0","id":1,"method":"getBalance","params":["` + fakeAddr("FakeWallet", 2) + `"]}`
	c := `{"jsonrpc":"2.0","id":1,"method":"getSlot","params":[]}`
	na, nr, nb, nc := ReplayNameBody(post(a)), ReplayNameBody(post(aReordered)), ReplayNameBody(post(b)), ReplayNameBody(post(c))
	if !strings.HasPrefix(na, "POST_rpc.example.test_body-") || !strings.HasSuffix(na, ".json") || len(na) != len("POST_rpc.example.test_body-")+12+len(".json") {
		t.Fatalf("name = %q", na)
	}
	if strings.Contains(na, fakeCGKey) {
		t.Fatal("key in name")
	}
	if na != nr {
		t.Errorf("key order and whitespace must not change the name: %q vs %q", na, nr)
	}
	if na == nb || na == nc || nb == nc {
		t.Errorf("different params or methods must differ: %q %q %q", na, nb, nc)
	}
	if na != ReplayNameBody(post(a)) {
		t.Error("not deterministic")
	}
	// Big numbers keep their digits, so they still tell bodies apart.
	if ReplayNameBody(post(`{"n":12345678901234567890}`)) == ReplayNameBody(post(`{"n":12345678901234567891}`)) {
		t.Error("large numbers collapsed")
	}
	// Non-JSON bodies hash their raw bytes.
	if ReplayNameBody(post("a=1")) == ReplayNameBody(post("a=2")) {
		t.Error("raw bodies must differ")
	}
	r, _ := post("")
	if ReplayNameBody(r, nil) != "POST_rpc.example.test.json" {
		t.Errorf("empty body must keep ReplayName: %q", ReplayNameBody(r, nil))
	}
	get, _ := http.NewRequest(http.MethodGet, "https://rpc.example.test/x", nil)
	if ReplayNameBody(get, []byte(a)) != ReplayName(get) {
		t.Error("GET must keep ReplayName")
	}
}

func TestReplayTransportHashBody(t *testing.T) {
	dir := t.TempDir()
	rpc := "https://rpc.example.test/"
	bodyFor := func(method string) []byte {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": []any{}})
		return b
	}
	for _, m := range []string{"getSlot", "getHealth"} {
		req, _ := http.NewRequest(http.MethodPost, rpc, nil)
		n := ReplayNameBody(req, bodyFor(m))
		if err := os.WriteFile(filepath.Join(dir, n), []byte(fmt.Sprintf(`{"result":%q}`, m)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := NewReplayClientWith(nil, &ReplayTransport{Dir: dir, HashBody: true})
	ctx := context.Background()
	for _, m := range []string{"getSlot", "getHealth"} {
		var out struct{ Result string }
		r, err := c.PostJSON(ctx, rpc, nil, map[string]any{"params": []any{}, "method": m, "id": 1, "jsonrpc": "2.0"}, &out)
		if err != nil || out.Result != m || !r.Replay {
			t.Fatalf("%s: %+v %v", m, out, err)
		}
	}
	if _, err := c.PostJSON(ctx, rpc, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "getVersion"}, nil); !errors.Is(err, ErrNoFixture) || !strings.Contains(err.Error(), "_body-") {
		t.Fatalf("miss = %v", err)
	}
	// With HashBody off every POST to the URL is one name, as before.
	off := NewReplayClient(nil, dir)
	if _, err := off.PostJSON(ctx, rpc, nil, map[string]any{"method": "getSlot"}, nil); !errors.Is(err, ErrNoFixture) || !strings.Contains(err.Error(), "POST_rpc.example.test.json") {
		t.Fatalf("HashBody off = %v", err)
	}
}

func TestReplayNameKeepsTokenSide(t *testing.T) {
	name := func(q string) string {
		req, _ := http.NewRequest("GET", "https://pro-api.coingecko.com/api/v3/onchain/networks/solana/pools/FakePool/ohlcv/day?"+q, nil)
		return ReplayName(req)
	}
	if name("token=base") == name("token=quote") {
		t.Fatal("token=base and token=quote share a fixture name")
	}
	if n := name("token=s3cretvalue"); strings.Contains(n, "s3cret") {
		t.Fatalf("a token value leaked into %s", n)
	}
}
