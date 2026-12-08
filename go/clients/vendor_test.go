package clients

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestShareOfSplitsByWeight(t *testing.T) {
	if s := ShareOf(VendorJupiter, AppMeme, nil); s != 0.7 {
		t.Fatalf("jupiter meme default share %v, want 0.7", s)
	}
	if s := ShareOf(VendorJupiter, AppResearch, nil); s < 0.2999 || s > 0.3001 {
		t.Fatalf("jupiter research share %v", s)
	}
	rows := map[string]map[string]float64{VendorGeckoTerminal: {AppMeme: 3, AppResearch: 1}}
	if s := ShareOf(VendorGeckoTerminal, AppMeme, rows); s != 0.75 {
		t.Fatalf("a vendor_shares row wins: %v", s)
	}
	if s := ShareOf(VendorSolanaTracker, AppResearch, nil); s != 0 {
		t.Fatalf("an app without weight has no share: %v", s)
	}
	if s := ShareOf("unknown", AppMeme, nil); s != 1 {
		t.Fatalf("an unsplit vendor: %v", s)
	}
}

func TestNewVendorsRatesFollowPlanAndShare(t *testing.T) {
	v, err := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme,
		Plans: map[string]string{VendorJupiter: "developer", VendorHelius: "developer", VendorSolanaTracker: "advanced"}})
	if err != nil {
		t.Fatal(err)
	}
	if r := v.Gate("jupiter").Rate; r < 6.999 || r > 7.001 {
		t.Fatalf("jupiter developer at 7 of 10: %v", r)
	}
	if r := v.Gate("helius.das").Rate; r != 8 {
		t.Fatalf("helius das developer at 8 of 10: %v", r)
	}
	if r := v.Gate("geckoterminal").Rate * 60; r < 5.999 || r > 6.001 {
		t.Fatalf("geckoterminal 6 of 10 a minute: %v", r)
	}
	if q := v.Quota(VendorSolanaTracker).Usage(); q.MonthlyCap != 200_000 {
		t.Fatalf("solana tracker advanced cap %v", q.MonthlyCap)
	}
	// Without plans, the client uses the free tiers of the keys.
	f, _ := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme})
	if r := f.Gate("jupiter").Rate; r != 0.7 {
		t.Fatalf("jupiter free: %v", r)
	}
	if q := f.Quota(VendorSolanaTracker).Usage(); q.MonthlyCap != 2_500 {
		t.Fatalf("solana tracker free cap %v", q.MonthlyCap)
	}
	if _, err := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, Plans: map[string]string{VendorJupiter: "gold"}}); err == nil {
		t.Fatal("an unknown plan must be refused")
	}
	if _, err := NewVendors(VendorKeys{}, VendorOptions{App: "other"}); err == nil {
		t.Fatal("an unknown app must be refused")
	}
}

func TestGateRefusesAnAppWithNoShare(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write([]byte(`{}`)) }))
	defer srv.Close()
	v, _ := NewVendors(VendorKeys{}, VendorOptions{App: AppResearch, NoWait: true, Bases: map[string]string{"solanatracker": srv.URL, "jupiter": srv.URL}})
	if _, _, err := v.SolanaTracker.Stats(context.Background(), "M"); !errors.Is(err, ErrNoShare) {
		t.Fatalf("want ErrNoShare, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("no call may reach the vendor")
	}
}

func TestQuotaCapsRollAndSeed(t *testing.T) {
	now := time.Date(2026, 11, 30, 23, 59, 0, 0, time.UTC)
	q := newQuota("x", func() time.Time { return now }, 25, 40)
	if err := q.reserve(20); err != nil {
		t.Fatal(err)
	}
	if err := q.reserve(10); !errors.Is(err, ErrQuota) {
		t.Fatalf("daily cap: %v", err)
	}
	q.release(20)
	if u := q.Usage(); u.DayCredits != 0 {
		t.Fatalf("release %+v", u)
	}
	q.reserve(20)
	now = now.Add(2 * time.Minute) // a new day and a new month
	if u := q.Usage(); u.DayCredits != 0 || u.MonthCredits != 0 || u.Day != "2026-12-01" || u.Month != "2026-12" {
		t.Fatalf("roll %+v", u)
	}
	q.Seed(3, 30, 15, 39)
	if err := q.reserve(2); !errors.Is(err, ErrQuota) {
		t.Fatalf("the seeded month total holds the cap: %v", err)
	}
	q.SetCaps(0, 0)
	if err := q.reserve(1000); err != nil {
		t.Fatalf("caps removed: %v", err)
	}
}

func TestGatedCallRetriesMetersAndReleases(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch n.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
		case 2:
			w.WriteHeader(503)
		default:
			w.Write([]byte(`{"holders":[{"time":1,"holders":2}]}`))
		}
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"solanatracker": srv.URL})
	// Solana Tracker tries twice: 429 then 503 fails the call.
	_, _, err := v.SolanaTracker.HoldersChart(context.Background(), "M")
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 503 {
		t.Fatalf("want the last status, got %v", err)
	}
	if q := v.Quota(VendorSolanaTracker).Usage(); q.DayCredits != 0 || q.DayUnits != 2 {
		t.Fatalf("a failed call releases its credits and counts its requests: %+v", q)
	}
	pts, _, err := v.SolanaTracker.HoldersChart(context.Background(), "M")
	if err != nil || len(pts) != 1 || pts[0].Holders != 2 {
		t.Fatalf("third call %v %v", pts, err)
	}
	us := log.all()
	if len(us) != 3 || us[0].Status != "http_429" || us[1].Status != "http_503" || us[2].Status != "ok" ||
		us[2].Credits != 1 || us[0].Credits != 0 || us[2].Endpoint != "holders/chart" || us[2].Vendor != VendorSolanaTracker {
		t.Fatalf("usage rows %+v", us)
	}
}

func TestGatedCallDoesNotRetryA4xx(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(404)
		w.Write([]byte(`not found ?api-key=leaked`))
	}))
	defer srv.Close()
	v := testVendors(t, nil, map[string]string{"geckoterminal": srv.URL})
	_, _, err := v.Gecko.NewPools(context.Background(), "solana", 1)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 404 || n.Load() != 1 {
		t.Fatalf("404: %v after %d calls", err, n.Load())
	}
	if strings.Contains(err.Error(), "leaked") {
		t.Fatalf("a body is redacted: %v", err)
	}
}

func TestBackoffHonoursRetryAfterAndGrows(t *testing.T) {
	now := time.Now()
	if d := backoff(0, "3", now); d != 3*time.Second {
		t.Fatalf("retry after seconds: %v", d)
	}
	if d := backoff(0, now.Add(5*time.Second).UTC().Format(http.TimeFormat), now); d < 3*time.Second || d > 6*time.Second {
		t.Fatalf("retry after date: %v", d)
	}
	if d := backoff(0, "3600", now); d > time.Second {
		t.Fatalf("an hour's Retry-After is not waited inside a call: %v", d)
	}
	a, b := backoff(0, "", now), backoff(3, "", now)
	if a < 500*time.Millisecond || a > 600*time.Millisecond || b < 4*time.Second || b > 4800*time.Millisecond {
		t.Fatalf("exponential backoff %v %v", a, b)
	}
	if d := backoff(20, "", now); d > 36*time.Second {
		t.Fatalf("capped: %v", d)
	}
}

func TestGateLimiterSpacesCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) }))
	defer srv.Close()
	// Real waits: GeckoTerminal at a share of 6 of 10.
	// The test uses a fast limiter with the same burst, so it runs quickly.
	v, _ := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, Bases: map[string]string{"geckoterminal": srv.URL}})
	g := v.Gate("geckoterminal")
	if g.lim.burst != 1 || g.lim.interval < 9*time.Second || g.lim.interval > 11*time.Second {
		t.Fatalf("geckoterminal limiter %v burst %d", g.lim.interval, g.lim.burst)
	}
	g.lim = newLimiter(100*time.Millisecond, 1)
	start := time.Now()
	for i := 0; i < 3; i++ {
		v.Gecko.NewPools(context.Background(), "solana", 1)
	}
	if el := time.Since(start); el < 190*time.Millisecond {
		t.Fatalf("three calls at one per 100 ms took %v", el)
	}
}

type fakeExec struct {
	mu   sync.Mutex
	sql  []string
	args [][]any
	fail bool
}

func (f *fakeExec) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return pgconn.CommandTag{}, errors.New("db down")
	}
	f.sql = append(f.sql, sql)
	f.args = append(f.args, args)
	return pgconn.CommandTag{}, nil
}

func TestPGMeterWritesThroughTheUsageFunction(t *testing.T) {
	db := &fakeExec{}
	m := NewPGMeter(db, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	m.Record(ctx, Usage{Vendor: VendorJupiter, Endpoint: "tokens/v2/search", Status: "ok", Units: 1, Credits: 10, Latency: 1500 * time.Microsecond})
	m.Record(ctx, Usage{Vendor: VendorGeckoTerminal, Endpoint: "new_pools", Status: "http_429", Units: 1})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if w, _, _ := m.Stats(); w == 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	db.mu.Lock()
	defer db.mu.Unlock()
	if len(db.sql) != 2 || db.sql[0] != "select platform.record_vendor_usage($1, $2, $3, $4, $5, $6)" {
		t.Fatalf("sql %v", db.sql)
	}
	a := db.args[0]
	if a[0] != VendorJupiter || a[1] != "tokens/v2/search" || a[2] != "ok" || a[3] != 1 || a[4] != 10.0 || a[5] != 1 {
		t.Fatalf("args %v", a)
	}
	if b := db.args[1]; b[4] != nil || b[5] != nil {
		t.Fatalf("no credits and no latency are null: %v", b)
	}
	// A full queue drops the row and does not block.
	full := NewPGMeter(db, 1)
	full.Record(ctx, Usage{})
	full.Record(ctx, Usage{})
	if _, _, dropped := full.Stats(); dropped != 1 {
		t.Fatalf("dropped %d", dropped)
	}
}

func TestHeliusKeyNeverLeavesTheClient(t *testing.T) {
	var gotKey atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.URL.Query().Get("api-key"))
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "getAsset") {
			w.WriteHeader(500)
			return
		}
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"bad param ?api-key=hel-key-123"}}`))
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"helius": srv.URL})
	_, r, err := v.HeliusRPC.MultipleAccounts(context.Background(), []string{"A"})
	if gotKey.Load() != "hel-key-123" {
		t.Fatalf("the key must reach the vendor: %v", gotKey.Load())
	}
	var re *RPCError
	if !errors.As(err, &re) || re.Code != -32602 || strings.Contains(err.Error(), "hel-key-123") {
		t.Fatalf("rpc error %v", err)
	}
	if r == nil || strings.Contains(r.URL, "hel-key-123") {
		t.Fatalf("Resp.URL must be key free: %+v", r)
	}
	_, _, err = v.HeliusDAS.Asset(context.Background(), "X")
	if err == nil || strings.Contains(err.Error(), "hel-key-123") {
		t.Fatalf("status error %v", err)
	}
	us := log.all()
	if len(us) < 2 || us[0].Status != "rpc_error" || us[0].Credits != 1 || us[0].Endpoint != "getMultipleAccounts" {
		t.Fatalf("an rpc error in a 200 is metered as rpc_error: %+v", us)
	}
	for _, u := range us {
		if strings.Contains(u.Endpoint, "key") {
			t.Fatalf("endpoint carries the url: %+v", u)
		}
	}
	// A transport error names only the host.
	dead, _ := NewVendors(VendorKeys{Helius: "hel-key-123"}, VendorOptions{App: AppMeme, NoWait: true, Bases: map[string]string{"helius": "http://127.0.0.1:1"}})
	_, _, err = dead.HeliusRPC.MultipleAccounts(context.Background(), []string{"A"})
	if err == nil || strings.Contains(err.Error(), "hel-key-123") {
		t.Fatalf("transport error %v", err)
	}
}

func TestJupiterGatedCountsCredits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "jup-key" {
			t.Errorf("key header %q", r.Header.Get("x-api-key"))
		}
		switch r.URL.Path {
		case "/tokens/v2/search":
			if r.URL.Query().Get("query") != "MintA,MintB,MintC" {
				t.Errorf("query %q", r.URL.Query().Get("query"))
			}
			w.Write([]byte(`[{"id":"MintA","usdPrice":0.5,"updatedAt":"2026-11-07T20:15:40.978101528Z","priceBlockId":466642155,
			"stats5m":{"buyVolume":100,"sellVolume":50.5,"numTraders":7},"stats1h":{"buyVolume":10},
			"audit":{"devBalancePercentage":12.5,"mintAuthorityDisabled":true},"launchpad":"pump.fun"},
			{"id":"NotAsked","usdPrice":1},
			{"id":"MintB","graduatedPool":"PoolB","graduatedAt":"2026-11-08T01:58:06Z","launchpad":"pump.fun"}]`))
		case "/price/v3":
			w.Write([]byte(`{"So11111111111111111111111111111111111111112":{"usdPrice":160.5,"blockId":1,"decimals":9,"liquidity":5e8,"priceChange24h":-1.5,"createdAt":"2024-06-05T08:55:25.527Z"}}`))
		}
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"jupiter": srv.URL})
	toks, r, err := v.Jupiter.SearchTokens(context.Background(), []string{"MintA", "MintB", "MintC"})
	if err != nil || r == nil || len(toks) != 2 || toks["NotAsked"] != nil {
		t.Fatalf("search %v %v", toks, err)
	}
	a := toks["MintA"]
	if a.ObservedAt().Nanosecond() != 978101528 || *a.PriceBlockID != 466642155 || *a.Stats5m.VolumeUSD() != 150.5 {
		t.Fatalf("token A %+v", a)
	}
	if a.Stats1h.VolumeUSD() != nil || a.Stats6h != nil || a.MCap != nil || a.HolderCount != nil {
		t.Fatal("absent fields stay nil, never zero")
	}
	if *a.Audit.DevShare() != 0.125 || a.Audit.FreezeAuthorityDisabled != nil || len(a.Raw) == 0 {
		t.Fatalf("audit %+v", a.Audit)
	}
	if b := toks["MintB"]; b.GraduatedPool != "PoolB" || b.Launchpad != "pump.fun" {
		t.Fatalf("token B %+v", b)
	}
	p, err := v.Jupiter.Prices(context.Background(), []string{SOLMint})
	if err != nil || p[SOLMint].PriceChange24h != -1.5 || p[SOLMint].Liquidity != 5e8 {
		t.Fatalf("price %+v %v", p, err)
	}
	us := log.all()
	if len(us) != 2 || us[0].Credits != 10 || us[0].Endpoint != "tokens/v2/search" || us[1].Credits != 1 || us[1].Endpoint != "price/v3" {
		t.Fatalf("usage %+v", us)
	}
	if q := v.Quota(VendorJupiter).Usage(); q.DayCredits != 11 || q.DayUnits != 2 {
		t.Fatalf("quota %+v", q)
	}
	if _, _, err := v.Jupiter.SearchTokens(context.Background(), make([]string, 101)); err == nil {
		t.Fatal("101 mints must be refused")
	}
	v.Quota(VendorJupiter).SetCaps(15, 0)
	if _, _, err := v.Jupiter.SearchTokens(context.Background(), []string{"MintA"}); !errors.Is(err, ErrQuota) {
		t.Fatalf("over the daily cap: %v", err)
	}
}

func TestJupiterGatedRetriesOnceThenFails(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(429)
	}))
	defer srv.Close()
	v := testVendors(t, nil, map[string]string{"jupiter": srv.URL})
	if _, err := v.Jupiter.Prices(context.Background(), []string{"M"}); err == nil {
		t.Fatal("want an error")
	}
	if n.Load() != 2 {
		t.Fatalf("Jupiter retries once within the slot: %d calls", n.Load())
	}
	if q := v.Quota(VendorJupiter).Usage(); q.DayCredits != 0 {
		t.Fatalf("unspent credits are released: %+v", q)
	}
}

func TestDexScreenerMarketBatchAndBoosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tokens/v1/solana/MintA,MintB":
			w.Write([]byte(`[
			{"chainId":"solana","pairAddress":"P1","baseToken":{"address":"MintA"},"quoteToken":{"address":"So11111111111111111111111111111111111111112"},
			 "priceUsd":"0.01","priceNative":"0.0001","liquidity":{"usd":5000,"base":1,"quote":12.5},"volume":{"m5":1,"h1":2,"h6":3,"h24":4},
			 "txns":{"m5":{"buys":1,"sells":2}},"marketCap":9000,"info":{"websites":[]},"boosts":{"active":3}},
			{"chainId":"solana","pairAddress":"P2","baseToken":{"address":"MintA"},"quoteToken":{"address":"So11111111111111111111111111111111111111112"},
			 "priceUsd":"0.01","liquidity":{"usd":9000,"quote":30}},
			{"chainId":"solana","pairAddress":"P3","baseToken":{"address":"MintA"},"quoteToken":{"address":"USDCmint"},"liquidity":{"usd":99000}},
			{"chainId":"solana","pairAddress":"P4","baseToken":{"address":"MintB"},"quoteToken":{"address":"So11111111111111111111111111111111111111112"}}]`))
		case "/token-boosts/latest/v1":
			w.Write([]byte(`[{"chainId":"solana","tokenAddress":"T1","amount":10,"totalAmount":40},{"chainId":"base","tokenAddress":"T2"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"dexscreener": srv.URL})
	got, _, err := v.DexScreener.TokensMarket(context.Background(), "solana", []string{"MintA", "MintB"})
	if err != nil || len(got["MintA"]) != 3 || len(got["MintB"]) != 1 {
		t.Fatalf("market %v %v", got, err)
	}
	best := BestSOLPair(got["MintA"])
	if best == nil || best.PairAddress != "P2" {
		t.Fatalf("best SOL pair %+v", best)
	}
	p1 := got["MintA"][0]
	if !p1.HasProfile() || p1.BoostsActive() != 3 || *p1.Liquidity.Quote != 12.5 || *p1.Volume["h1"] != 2 || p1.Txns["m5"].Sells != 2 {
		t.Fatalf("pair fields %+v", p1)
	}
	if b := got["MintB"][0]; b.Liquidity != nil || b.MarketCap != nil || b.BoostsActive() != 0 || b.HasProfile() {
		t.Fatal("absent fields stay nil")
	}
	boosts, _, err := v.DexScreener.BoostsLatest(context.Background())
	if err != nil || len(boosts) != 2 || boosts[0].TotalAmount != 40 {
		t.Fatalf("boosts %v %v", boosts, err)
	}
	if _, _, err := v.DexScreener.TokensMarket(context.Background(), "solana", make([]string, 31)); err == nil {
		t.Fatal("31 tokens must be refused")
	}
	us := log.all()
	if len(us) != 2 || us[0].Endpoint != "tokens/v1" || us[1].Endpoint != "token-boosts/latest" || us[0].Vendor != VendorDexScreener {
		t.Fatalf("usage %+v", us)
	}
	if v.Gate("dexscreener.slow").Rate != 0.5 || v.Gate("dexscreener.fast").Rate != 2.5 {
		t.Fatalf("dexscreener buckets at half each: %v %v", v.Gate("dexscreener.slow").Rate, v.Gate("dexscreener.fast").Rate)
	}
}

func TestGeckoTerminalPagesMultiAndTrades(t *testing.T) {
	var paths []string
	var mu sync.Mutex
	pool := func(addr, dex, base string, mcap string) string {
		return `{"id":"solana_` + addr + `","type":"pool","attributes":{"address":"` + addr + `","name":"X / SOL","pool_created_at":"2026-11-07T20:00:00Z",
		"base_token_price_usd":"0.001","base_token_price_native_currency":"0.0000062","market_cap_usd":` + mcap + `,"fdv_usd":"5000","reserve_in_usd":null,
		"volume_usd":{"m5":"10.5","h1":"20","h24":null},"price_change_percentage":{"m5":"-1.5"},
		"transactions":{"m5":{"buys":3,"sells":2,"buyers":3,"sellers":1},"h24":{"buys":9,"sells":8,"buyers":7,"sellers":6}}},
		"relationships":{"base_token":{"data":{"id":"solana_` + base + `","type":"token"}},"quote_token":{"data":{"id":"solana_So11111111111111111111111111111111111111112"}},"dex":{"data":{"id":"` + dex + `"}}}}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.RequestURI())
		mu.Unlock()
		if r.Header.Get("Accept") != "application/json;version=20230302" {
			t.Errorf("accept %q", r.Header.Get("Accept"))
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/new_pools"), strings.HasSuffix(r.URL.Path, "/trending_pools"), strings.Contains(r.URL.Path, "/pools/multi/"):
			w.Write([]byte(`{"data":[` + pool("PoolA", "pump-fun", "MintA", "null") + `,` + pool("PoolB", "pumpswap", "MintB", `"9000"`) + `]}`))
		case strings.HasSuffix(r.URL.Path, "/trades"):
			w.Write([]byte(`{"data":[{"id":"t1","type":"trade","attributes":{"block_number":466642155,"block_timestamp":"2026-11-07T20:15:00Z",
			"tx_hash":"H1","tx_from_address":"W1","kind":"sell","from_token_address":"MintA","from_token_amount":"1000.5",
			"to_token_address":"So11111111111111111111111111111111111111112","to_token_amount":"0.25","volume_in_usd":"40","is_anomalous":false}}]}`))
		}
	}))
	defer srv.Close()
	v := testVendors(t, nil, map[string]string{"geckoterminal": srv.URL})
	ctx := context.Background()
	pools, _, err := v.Gecko.NewPools(ctx, "solana", 2)
	if err != nil || len(pools) != 2 {
		t.Fatalf("new pools %v %v", pools, err)
	}
	a := pools[0]
	if a.DEX != "pump-fun" || a.BaseMint != "MintA" || a.QuoteMint != SOLMint || a.MarketCapUSD != nil || a.ReserveUSD != nil ||
		*a.FDVUSD != 5000 || *a.VolumeUSD["m5"] != 10.5 || a.VolumeUSD["h24"] != nil || a.Txns["m5"].Sellers != 1 || a.CreatedAt.IsZero() ||
		*a.BaseTokenPriceNative != 0.0000062 {
		t.Fatalf("pool A %+v", a)
	}
	if *pools[1].MarketCapUSD != 9000 {
		t.Fatalf("pool B %+v", pools[1])
	}
	if _, _, err := v.Gecko.PoolsMulti(ctx, "solana", []string{"PoolA", "PoolB"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.Gecko.TrendingPoolsPage(ctx, "solana", 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.Gecko.PoolsMulti(ctx, "solana", make([]string, 31)); err == nil {
		t.Fatal("31 pools must be refused")
	}
	trades, _, err := v.Gecko.PoolTrades(ctx, "solana", "PoolA")
	if err != nil || len(trades) != 1 || trades[0].Kind != "sell" || trades[0].Wallet != "W1" || *trades[0].ToAmount != 0.25 ||
		trades[0].BlockTimestamp.IsZero() {
		t.Fatalf("trades %+v %v", trades, err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"/api/v2/networks/solana/new_pools?page=2", "/api/v2/networks/solana/pools/multi/PoolA,PoolB",
		"/api/v2/networks/solana/trending_pools?page=1", "/api/v2/networks/solana/pools/PoolA/trades"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("paths %v", paths)
	}
}

func TestSolanaTrackerEndpoints(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "st-key" {
			t.Errorf("key header %q", r.Header.Get("x-api-key"))
		}
		switch r.URL.Path {
		case "/lighthouse":
			w.Write([]byte(`[{"market":"pumpfun","stats":{"1h":{"volume":{"total":100.5},"tokensCreated":{"total":3487},"migrations":{"total":37}}}},
			{"market":"pumpfun-amm","stats":{"1h":{"volume":{"total":200}}}},{"market":"other","stats":{"1h":{"volume":{"total":999}}}}]`))
		case "/stats/MintA":
			w.Write([]byte(`{"5m":{"buyers":12,"sellers":4,"volume":{"total":50}},"24h":{"buyers":100,"sellers":80}}`))
		case "/tokens/multi":
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			w.Write([]byte(`{"tokens":{"MintA":{"holders":7,"token":{"mint":"MintA","decimals":6},"risk":{"top10":31.5,"dev":{"percentage":2}},
			"pools":[{"poolId":"P","market":"pumpfun","liquidity":{"quote":30,"usd":5000},"security":{"mintAuthority":null}}]}}}`))
		}
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"solanatracker": srv.URL})
	ctx := context.Background()
	ms, _, err := v.SolanaTracker.Lighthouse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	vol, n := MarketVolume1h(ms, MemeMarkets)
	if vol != 300.5 || n != 2 || ms[0].Stats["1h"].TokensCreated.Total != 3487 || ms[0].Stats["1h"].Migrations.Total != 37 {
		t.Fatalf("lighthouse %v %d %+v", vol, n, ms[0])
	}
	st, _, err := v.SolanaTracker.Stats(ctx, "MintA")
	if err != nil || st["5m"].Buyers != 12 || st["24h"].Sellers != 80 {
		t.Fatalf("stats %+v %v", st, err)
	}
	toks, _, err := v.SolanaTracker.TokensMulti(ctx, []string{"MintA", "MintB"})
	if err != nil || toks["MintA"].Holders != 7 || toks["MintA"].Risk.Top10 != 31.5 || toks["MintA"].Pools[0].Liquidity.Quote != 30 {
		t.Fatalf("multi %+v %v", toks, err)
	}
	var sent struct {
		Tokens []string `json:"tokens"`
	}
	json.Unmarshal([]byte(bodies[0]), &sent)
	if len(sent.Tokens) != 2 {
		t.Fatalf("body %s", bodies[0])
	}
	if q := v.Quota(VendorSolanaTracker).Usage(); q.MonthCredits != 4 {
		t.Fatalf("lighthouse 1 + stats 1 + multi 2 (one per token): %+v", q)
	}
	// At the monthly cap, the client stops before the vendor sends 429.
	v.Quota(VendorSolanaTracker).Seed(0, 2499, 0, 2499)
	v.Quota(VendorSolanaTracker).SetCaps(0, 2500)
	if _, _, err := v.SolanaTracker.Lighthouse(ctx); err != nil {
		t.Fatalf("the last request of the month: %v", err)
	}
	if _, _, err := v.SolanaTracker.Lighthouse(ctx); !errors.Is(err, ErrQuota) {
		t.Fatalf("past the cap: %v", err)
	}
	if len(log.all()) != 4 {
		t.Fatalf("a refused call is not metered: %d rows", len(log.all()))
	}
}

func TestHeliusAccountsAndHistory(t *testing.T) {
	var reqs []map[string]any
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		switch req["method"] {
		case "getMultipleAccounts":
			params := req["params"].([]any)
			if params[1].(map[string]any)["encoding"] == "jsonParsed" {
				w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"context":{"slot":77},"value":[
				{"owner":"TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb","data":{"parsed":{"type":"mint","info":{"supply":"1000000000000000","decimals":6,"mintAuthority":null,"freezeAuthority":null}}}},
				null]}}`))
				return
			}
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"context":{"slot":66},"value":[
			{"owner":"6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P","lamports":5,"data":["F7f4N2DYrGAB","base64"],"executable":false,"space":9},null]}}`))
		case "getTransactionsForAddress":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"data":[{"slot":1},{"slot":2}],"paginationToken":"next"}}`))
		}
	}))
	defer srv.Close()
	v := testVendors(t, nil, map[string]string{"helius": srv.URL})
	ctx := context.Background()
	read, _, err := v.HeliusRPC.MultipleAccounts(ctx, []string{"Curve", "Gone"})
	if err != nil || read.Slot != 66 || read.Accounts[1] != nil || read.Accounts[0].Owner != "6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P" ||
		len(read.Accounts[0].Data) != 9 || read.Accounts[0].Data[0] != 0x17 {
		t.Fatalf("accounts %+v %v", read, err)
	}
	slot, mints, _, err := v.HeliusRPC.Mints(ctx, []string{"MintA", "Gone"})
	if err != nil || slot != 77 || mints["MintA"].Supply != 1_000_000_000_000_000 || mints["MintA"].Decimals != 6 || mints["Gone"] != nil ||
		mints["MintA"].Program != "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb" {
		t.Fatalf("mints %+v %v", mints, err)
	}
	page, _, err := v.HeliusRPC.TransactionsForAddress(ctx, "Curve", HistoryOptions{Full: true, Ascending: true, FromSlot: 10, ToSlot: 20, Status: "succeeded"})
	if err != nil || len(page.Data) != 2 || page.PaginationToken != "next" {
		t.Fatalf("history %+v %v", page, err)
	}
	if _, _, err := v.HeliusRPC.MultipleAccounts(ctx, make([]string, 101)); err == nil {
		t.Fatal("101 accounts must be refused")
	}
	mu.Lock()
	defer mu.Unlock()
	opts, _ := json.Marshal(reqs[2]["params"].([]any)[1])
	if string(opts) != `{"encoding":"base64","filters":{"slot":{"gte":10,"lte":20},"status":"succeeded"},"limit":100,"maxSupportedTransactionVersion":1,"sortOrder":"asc","transactionDetails":"full"}` {
		t.Fatalf("history options %s", opts)
	}
	if v.Gate("helius.rpc").Rate != 8 || v.Gate("helius.das").Rate != 1.6 {
		t.Fatalf("helius free plan at 8 of 10: %v %v", v.Gate("helius.rpc").Rate, v.Gate("helius.das").Rate)
	}
}

func TestHeliusDASHolderSetPagesByCursor(t *testing.T) {
	var cursors []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "getAsset" {
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"id":"MintA","interface":"FungibleToken","mutable":false,"content":{"json_uri":"https://example.com/a.json",
			"metadata":{"name":"Alpha","symbol":"ALP"}},"authorities":[{"address":"Auth"}],"token_info":{"decimals":6,"supply":18446744073709551615,"token_program":"TokenProg"}}}`))
			return
		}
		c, _ := req.Params["cursor"].(string)
		cursors = append(cursors, c)
		if req.Params["limit"].(float64) != 1000 {
			t.Errorf("limit %v", req.Params["limit"])
		}
		// Two full pages, then a short page. The total of a page is its own count.
		accts := func(n int, owner string, amount uint64) string {
			s := make([]string, n)
			for i := range s {
				s[i] = `{"address":"acc","owner":"` + owner + itoa(int64(i%3)) + `","amount":` + itoa(int64(amount)) + `}`
			}
			return strings.Join(s, ",")
		}
		switch c {
		case "":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"total":1000,"limit":1000,"cursor":"c1","last_indexed_slot":5,"token_accounts":[` + accts(1000, "o", 2) + `]}}`))
		case "c1":
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"total":1000,"limit":1000,"cursor":"c2","last_indexed_slot":6,"token_accounts":[` + accts(1000, "p", 0) + `]}}`))
		default:
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"total":2,"limit":1000,"cursor":"c3","token_accounts":[` + accts(2, "o", 5) + `]}}`))
		}
	}))
	defer srv.Close()
	log := &usageLog{}
	v := testVendors(t, log, map[string]string{"helius": srv.URL})
	set, err := v.HeliusDAS.HolderSet(context.Background(), "MintA", 0)
	if err != nil || !set.Complete || set.Pages != 3 || set.Accounts != 2002 || len(set.Owners) != 3 || set.LastIndexedSlot != 6 {
		t.Fatalf("set %+v %v", set, err)
	}
	// o0 holds 334 accounts of 2 on page 1 and one account of 5 on page 3.
	// The result leaves out the zero balances of page 2.
	if set.Owners["o0"] != 334*2+5 || set.Owners["p0"] != 0 {
		t.Fatalf("owners %v", set.Owners)
	}
	if strings.Join(cursors, ",") != ",c1,c2" {
		t.Fatalf("cursors %v", cursors)
	}
	cursors = nil
	part, _ := v.HeliusDAS.HolderSet(context.Background(), "MintA", 1)
	if part.Complete || part.Pages != 1 {
		t.Fatalf("a page limit leaves the set incomplete: %+v", part)
	}
	a, _, err := v.HeliusDAS.Asset(context.Background(), "MintA")
	if err != nil || a.Name != "Alpha" || a.JSONURI != "https://example.com/a.json" || a.Supply != 18446744073709551615 || a.TokenProgram != "TokenProg" ||
		len(a.Authorities) != 1 {
		t.Fatalf("asset %+v %v", a, err)
	}
	for _, u := range log.all() {
		if u.Credits != 10 || u.Vendor != VendorHelius {
			t.Fatalf("DAS calls are 10 credits: %+v", u)
		}
	}
}
