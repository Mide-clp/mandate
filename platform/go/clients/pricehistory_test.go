package clients

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChainBenchmark(t *testing.T) {
	cases := []struct {
		chain  string
		symbol string
		id     string
	}{
		{"ethereum", "ETH", "ethereum"},
		{"Ethereum", "ETH", "ethereum"},
		{"solana", "SOL", "solana"},
		{"base", "ETH", "ethereum"},
		{"bnb", "BNB", "binancecoin"},
		{"bsc", "BNB", "binancecoin"},
		{"arbitrum", "ETH", "ethereum"},
		{"arbitrum-one", "ETH", "ethereum"},
		{"", "BTC", "bitcoin"},
		{"sui", "BTC", "bitcoin"},
	}
	for _, c := range cases {
		got := ChainBenchmark(c.chain)
		if got.Symbol != c.symbol || got.CoinGeckoID != c.id {
			t.Errorf("ChainBenchmark(%q) = %+v, want %s/%s", c.chain, got, c.symbol, c.id)
		}
	}
	if b := BenchmarkBySymbol("sol", "ethereum"); b.CoinGeckoID != "solana" {
		t.Errorf("BenchmarkBySymbol(sol) = %+v", b)
	}
	if b := BenchmarkBySymbol("sector index", "solana"); b.CoinGeckoID != "solana" {
		t.Errorf("unknown symbol must fall back to the chain benchmark, got %+v", b)
	}
	if CoinGeckoPlatform("bnb") != "binance-smart-chain" || GeckoTerminalNetwork("bnb") != "bsc" {
		t.Errorf("bnb platform mapping wrong")
	}
	if CoinGeckoPlatform("unknownchain") != "" || GeckoTerminalNetwork("unknownchain") != "" {
		t.Errorf("unmapped chain must give empty ids")
	}
}

func TestBucketChart(t *testing.T) {
	day1 := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)
	ms := func(t time.Time) float64 { return float64(t.UnixMilli()) }
	in := cgMarketChart{
		Prices: [][2]float64{
			{ms(day1.Add(1 * time.Hour)), 10},
			{ms(day1.Add(5 * time.Hour)), 14},
			{ms(day1.Add(9 * time.Hour)), 8},
			{ms(day1.Add(23 * time.Hour)), 12},
			{ms(day2.Add(2 * time.Hour)), 13},
			{ms(day2.Add(3 * time.Hour)), 0}, // the client drops zero prices
		},
		TotalVolumes: [][2]float64{
			{ms(day1.Add(1 * time.Hour)), 100},
			{ms(day1.Add(23 * time.Hour)), 300},
			{ms(day2.Add(2 * time.Hour)), 50},
		},
	}
	bars := bucketChart(in)
	if len(bars) != 2 {
		t.Fatalf("want 2 bars, got %d", len(bars))
	}
	b := bars[0]
	if !b.Day.Equal(day1) || b.Open != 10 || b.Close != 12 || b.High != 14 || b.Low != 8 || b.VolumeUSD != 300 {
		t.Errorf("day1 bar wrong: %+v", b)
	}
	if bars[1].Open != 13 || bars[1].Close != 13 || bars[1].VolumeUSD != 50 {
		t.Errorf("day2 bar wrong: %+v", bars[1])
	}
	if b.LiquidityUSD != nil {
		t.Errorf("coingecko bars carry no liquidity")
	}
}

func TestPriceHistoryEndpoints(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path + "?" + r.URL.RawQuery
		gotKey = r.Header.Get("x-cg-demo-api-key")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/market_chart/range"):
			_, _ = w.Write([]byte(`{"prices":[[1756684800000,1.5],[1756771200000,2.0]],"market_caps":[],"total_volumes":[[1756684800000,9],[1756771200000,11]]}`))
		case strings.Contains(r.URL.Path, "/ohlcv/day"):
			_, _ = w.Write([]byte(`{"data":{"id":"x","type":"ohlcv_request_response","attributes":{"ohlcv_list":[[1756771200,2.0,2.5,1.8,2.2,500],[1756684800,1.0,1.6,0.9,1.5,400]]}}}`))
		case strings.Contains(r.URL.Path, "/coins/markets"):
			_, _ = w.Write([]byte(`[{"id":"bitcoin","current_price":100,"market_cap":2000,"fully_diluted_valuation":2100,"total_volume":30}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc := NewTestClients(srv.URL)
	ph := NewTestPriceHistory(svc.HTTP, srv.URL)
	ph.key = "test-key"
	ctx := context.Background()
	from := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(48 * time.Hour)

	bars, _, err := ph.CoinRange(ctx, "bitcoin", from, to)
	if err != nil {
		t.Fatal(err)
	}
	wantCoin := fmt.Sprintf("/api/v3/coins/bitcoin/market_chart/range?vs_currency=usd&from=%d&to=%d", from.Unix(), to.Unix())
	if !strings.HasPrefix(gotPath, wantCoin) {
		t.Errorf("coin range path: %s", gotPath)
	}
	if gotKey != "test-key" {
		t.Errorf("api key header missing, got %q", gotKey)
	}
	if len(bars) != 2 || bars[0].Close != 1.5 || bars[1].Close != 2.0 || bars[1].VolumeUSD != 11 {
		t.Errorf("coin range bars: %+v", bars)
	}

	bars, _, err = ph.ContractRange(ctx, CoinGeckoPlatform("solana"), "So11111111111111111111111111111111111111112", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(gotPath, "/api/v3/coins/solana/contract/So11111111111111111111111111111111111111112/market_chart/range?") {
		t.Errorf("contract range path: %s", gotPath)
	}
	if len(bars) != 2 {
		t.Errorf("contract bars: %+v", bars)
	}
	if _, _, err := ph.ContractRange(ctx, "", "0xabc", from, to); err == nil {
		t.Errorf("empty platform must fail without a request")
	}

	bars, _, err = ph.PoolOHLCV(ctx, GeckoTerminalNetwork("bnb"), "0xpool", to, 2)
	if err != nil {
		t.Fatal(err)
	}
	wantPool := fmt.Sprintf("/api/v2/networks/bsc/pools/0xpool/ohlcv/day?aggregate=1&limit=2&currency=usd&before_timestamp=%d", to.Unix())
	if !strings.HasPrefix(gotPath, wantPool) {
		t.Errorf("ohlcv path: %s", gotPath)
	}
	if len(bars) != 2 || !bars[0].Day.Before(bars[1].Day) {
		t.Fatalf("ohlcv must be oldest first: %+v", bars)
	}
	if bars[0].Open != 1.0 || bars[0].High != 1.6 || bars[0].Low != 0.9 || bars[0].Close != 1.5 || bars[0].VolumeUSD != 400 {
		t.Errorf("ohlcv bar wrong: %+v", bars[0])
	}

	m, _, err := ph.CoinMarketNow(ctx, "bitcoin")
	if err != nil {
		t.Fatal(err)
	}
	if m.Price != 100 || m.FDV != 2100 || m.TotalVolume != 30 {
		t.Errorf("market now wrong: %+v", m)
	}
	if ParsePrice("0.00042") != 0.00042 || ParsePrice("") != 0 {
		t.Errorf("ParsePrice wrong")
	}
}

func TestRobinhoodChainMaps(t *testing.T) {
	// Robinhood Chain has the same id in all sources: "robinhood".
	// This is the DexScreener chainId, the CoinGecko asset platform and the GeckoTerminal network.
	// It pays gas in ETH, so ETH is its benchmark.
	for _, in := range []string{"robinhood", "Robinhood Chain", "robinhood-chain"} {
		if got := normaliseChain(in); got != "robinhood" {
			t.Errorf("normaliseChain(%q) = %q", in, got)
		}
	}
	if b := ChainBenchmark("robinhood"); b.Symbol != "ETH" {
		t.Errorf("benchmark %v", b)
	}
	if CoinGeckoPlatform("robinhood") != "robinhood" || GeckoTerminalNetwork("robinhood") != "robinhood" {
		t.Error("robinhood platform or network not mapped")
	}
}
