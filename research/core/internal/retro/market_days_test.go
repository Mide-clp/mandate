package retro

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

func TestSampleSnapshotsIdempotentPerDay(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	store.subjects = []Subject{
		{ID: "tok", Kind: "token", Chain: "solana", Identifier: "mint", Status: "researched"},
		{ID: "coin", Kind: "coin", Identifier: "bitcoin", Status: "watchlist"},
		{ID: "cand", Kind: "token", Chain: "solana", Identifier: "mint2", Status: "candidate"}, // not active
		{ID: "proj", Kind: "project", Name: "x", Status: "researched"},                         // no market
		{ID: "bad", Kind: "token", Chain: "base", Identifier: "0x1", Status: "promoted"},       // quote fails
		{ID: "dropped", Kind: "coin", Identifier: "y", Status: "dropped"},
	}
	market := &fakeMarket{
		quotes: map[string]MarketSnapshot{
			"tok":  {PriceUSD: ptr(0.5), LiquidityUSD: ptr(1e5), FDVUSD: ptr(1e6), Volume24hUSD: ptr(2e4), Source: "dexscreener", PoolAddress: "pool"},
			"coin": {PriceUSD: ptr(100), FDVUSD: ptr(1e9), Volume24hUSD: ptr(1e7), Source: "coingecko"},
			"cand": {PriceUSD: ptr(1), Source: "dexscreener"},
		},
		quoteErr: map[string]error{"bad": errors.New("no pair")},
	}
	n, err := SampleSnapshotsWith(ctx, store, market, day0.Add(5*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("want 2 snapshots (token and coin), got %d", n)
	}
	if market.quoteN != 4 {
		t.Errorf("want one quote per active subject (tok, coin, proj, bad), got %d", market.quoteN)
	}
	tok := store.snapshots["tok"][day0]
	if tok.SubjectID != "tok" || *tok.PriceUSD != 0.5 || tok.PoolAddress != "pool" || !tok.Day.Equal(day0) {
		t.Errorf("token snapshot wrong: %+v", tok)
	}
	if _, ok := store.snapshots["cand"]; ok {
		t.Errorf("candidate subjects must not be sampled")
	}

	// Same day again: nothing fetched, nothing written.
	market.quoteN = 0
	n, err = SampleSnapshotsWith(ctx, store, market, day0.Add(20*time.Hour))
	if err != nil || n != 0 {
		t.Errorf("second run same day: n=%d err=%v", n, err)
	}
	// "bad" and "proj" have no row, so they are tried again, nothing else is.
	if market.quoteN != 2 {
		t.Errorf("only subjects without a row are quoted again, got %d quotes", market.quoteN)
	}

	// Next day writes again.
	n, err = SampleSnapshotsWith(ctx, store, market, day0.AddDate(0, 0, 1))
	if err != nil || n != 2 {
		t.Errorf("next day: n=%d err=%v", n, err)
	}
	if len(store.snapshots["coin"]) != 2 {
		t.Errorf("coin should have two days, has %d", len(store.snapshots["coin"]))
	}
}

func TestLiveMarketQuoteAndHistory(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/solana/mint"):
			_, _ = w.Write([]byte(`[{"chainId":"solana","pairAddress":"poolA","priceUsd":"0.25","liquidity":{"usd":1000},"volume":{"h24":500},"fdv":250000},
				{"chainId":"solana","pairAddress":"poolB","priceUsd":"0.26","liquidity":{"usd":9000},"volume":{"h24":700},"fdv":260000}]`))
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/solana/empty"):
			_, _ = w.Write([]byte(`[]`))
		case strings.HasPrefix(r.URL.Path, "/api/v3/coins/markets"):
			_, _ = w.Write([]byte(`[{"id":"bitcoin","current_price":50000,"market_cap":1e12,"fully_diluted_valuation":1.05e12,"total_volume":3e10}]`))
		case strings.Contains(r.URL.Path, "/contract/") && strings.Contains(r.URL.Path, "/market_chart/range"):
			http.Error(w, `{"error":"coin not found"}`, http.StatusNotFound)
		case strings.Contains(r.URL.Path, "/market_chart/range"):
			_, _ = w.Write([]byte(`{"prices":[[1754006400000,1.0],[1754092800000,1.5]],"total_volumes":[]}`))
		case strings.Contains(r.URL.Path, "/ohlcv/day"):
			if !strings.Contains(r.URL.Path, "/networks/solana/pools/poolB/") {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"data":{"attributes":{"ohlcv_list":[[1754092800,1,1,1,2.0,10],[1754006400,1,1,1,1.0,10]]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	svc := clients.NewTestClients(srv.URL)
	m := NewMarketWith(svc, clients.NewTestPriceHistory(svc.HTTP, srv.URL))
	ctx := context.Background()

	q, err := m.Quote(ctx, Subject{ID: "t", Kind: "memecoin", Chain: "solana", Identifier: "mint"})
	if err != nil {
		t.Fatal(err)
	}
	if q.Source != "dexscreener" || q.PoolAddress != "poolB" || *q.PriceUSD != 0.26 || *q.LiquidityUSD != 9000 || *q.Volume24hUSD != 700 || *q.FDVUSD != 260000 {
		t.Errorf("want the deepest pair: %+v", q)
	}
	if _, err := m.Quote(ctx, Subject{ID: "e", Kind: "token", Chain: "solana", Identifier: "empty"}); err == nil {
		t.Errorf("no pair must fail")
	}
	q, err = m.Quote(ctx, Subject{ID: "c", Kind: "coin", Identifier: "bitcoin"})
	if err != nil {
		t.Fatal(err)
	}
	if q.Source != "coingecko" || *q.PriceUSD != 50000 || *q.FDVUSD != 1.05e12 || q.LiquidityUSD != nil {
		t.Errorf("coin quote: %+v", q)
	}
	if _, err := m.Quote(ctx, Subject{ID: "p", Kind: "project", Name: "x"}); !errors.Is(err, ErrNoQuote) {
		t.Errorf("an unresolved project must be ErrNoQuote, got %v", err)
	}
	// A protocol is priced through what the mint resolver found
	q, err = m.Quote(ctx, Subject{ID: "pc", Kind: "protocol", Identifier: "some-slug", CoinGeckoID: "bitcoin"})
	if err != nil || q.Source != "coingecko" || *q.PriceUSD != 50000 {
		t.Errorf("protocol by coingecko id: %v %+v", err, q)
	}
	q, err = m.Quote(ctx, Subject{ID: "pm", Kind: "protocol", Identifier: "some-slug", Mint: "mint"})
	if err != nil || q.Source != "dexscreener" || q.PoolAddress != "poolB" {
		t.Errorf("protocol by resolved mint: %v %+v", err, q)
	}
	if bars, err := m.History(ctx, Subject{ID: "pc", Kind: "protocol", CoinGeckoID: "bitcoin"}, "", time.Unix(1754006400, 0).UTC(), time.Unix(1754092800, 0).UTC()); err != nil || len(bars) != 2 {
		t.Errorf("protocol history: %v %+v", err, bars)
	}

	from, to := time.Unix(1754006400, 0).UTC(), time.Unix(1754092800, 0).UTC()
	bars, err := m.History(ctx, Subject{ID: "c", Kind: "coin", Identifier: "bitcoin"}, "", from, to)
	if err != nil || len(bars) != 2 || bars[1].Close != 1.5 {
		t.Errorf("coin history: %v %+v", err, bars)
	}
	// Token: CoinGecko contract 404s, GeckoTerminal serves the remembered pool.
	bars, err = m.History(ctx, Subject{ID: "t", Kind: "token", Chain: "solana", Identifier: "mint"}, "poolB", from, to)
	if err != nil || len(bars) != 2 || bars[0].Close != 1.0 || bars[1].Close != 2.0 {
		t.Errorf("token history via geckoterminal: %v %+v", err, bars)
	}
	// Token with no pool and a 404 from CoinGecko: error, no bars.
	if bars, err := m.History(ctx, Subject{ID: "t2", Kind: "token", Chain: "solana", Identifier: "mint"}, "", from, to); err == nil || len(bars) != 0 {
		t.Errorf("want an error without a pool, got %v %+v", err, bars)
	}
	b, err := m.Benchmark(ctx, "ethereum", from, to)
	if err != nil || len(b) != 2 {
		t.Errorf("benchmark: %v %+v", err, b)
	}
}
