package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All bodies here are synthetic; no vendor reply is copied into the repo.

const fakeCGKey = "test-key-not-real"

func TestUserAgentPackageDefaultAndClientOverride(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("User-Agent"))
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	old := UserAgent
	t.Cleanup(func() { UserAgent = old })
	if UserAgent != "longtail-platform" {
		t.Fatalf("default UserAgent = %q", UserAgent)
	}
	c := NewTestClients(srv.URL).HTTP
	ctx := Fresh(context.Background())
	if _, err := c.GetJSON(ctx, srv.URL+"/a", nil, nil); err != nil {
		t.Fatal(err)
	}
	UserAgent = "exampleapp/0.1"
	if _, err := c.GetJSON(ctx, srv.URL+"/b", nil, nil); err != nil {
		t.Fatal(err)
	}
	c.UserAgent = "override/9"
	if _, err := c.GetJSON(ctx, srv.URL+"/c", nil, nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"longtail-platform", "exampleapp/0.1", "override/9"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("User-Agent sent = %v, want %v", got, want)
	}
}

func TestCoinGeckoProAndDemoHeadersAndHosts(t *testing.T) {
	h := NewTestClients("").HTTP
	if g := NewCoinGeckoPro(h, fakeCGKey); g.root() != "https://pro-api.coingecko.com" || g.Replaying() {
		t.Fatalf("pro root = %q", g.root())
	}
	if g := NewCoinGeckoDemo(h, fakeCGKey); g.root() != "https://api.coingecko.com" {
		t.Fatalf("demo root = %q", g.root())
	}
	if hd := NewCoinGeckoPro(h, fakeCGKey).headers(); hd["x-cg-pro-api-key"] != fakeCGKey || hd["x-cg-demo-api-key"] != "" {
		t.Fatalf("pro headers = %v", hd)
	}
	if hd := NewCoinGeckoDemo(h, fakeCGKey).headers(); hd["x-cg-demo-api-key"] != fakeCGKey || hd["x-cg-pro-api-key"] != "" {
		t.Fatalf("demo headers = %v", hd)
	}
	if NewCoinGeckoPro(h, "").headers() != nil {
		t.Fatal("no key must send no key header")
	}
	if l, ok := sharedLimiter("pro-api.coingecko.com"); !ok || l.interval != 400*time.Millisecond {
		t.Fatal("pro-api.coingecko.com must share one 400 ms limiter per process")
	}
}

func TestCoinGeckoKeyLive(t *testing.T) {
	var path, proKey, demoKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, proKey, demoKey = r.URL.Path, r.Header.Get("x-cg-pro-api-key"), r.Header.Get("x-cg-demo-api-key")
		w.Write([]byte(`{"plan":"Example Plan","rate_limit_request_per_minute":123,"monthly_call_credit":45000,"current_total_monthly_calls":678,"current_remaining_monthly_calls":44322}`))
	}))
	defer srv.Close()
	g := NewCoinGeckoPro(NewTestClients("").HTTP, fakeCGKey)
	g.base = srv.URL
	k, err := g.Key(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/key" || proKey != fakeCGKey || demoKey != "" {
		t.Fatalf("request: path %q pro %q demo %q", path, proKey, demoKey)
	}
	want := KeyUsage{Plan: "Example Plan", RateLimitRequestPerMinute: 123, MonthlyCallCredit: 45000, CurrentTotalMonthlyCalls: 678, CurrentRemainingMonthlyCalls: 44322}
	if k != want {
		t.Fatalf("Key = %+v", k)
	}
}

func TestReplayName(t *testing.T) {
	get := func(u string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	cases := map[string]string{
		"https://pro-api.coingecko.com/api/v3/coins/markets?vs_currency=usd&ids=a,b":         "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json",
		"https://pro-api.coingecko.com/api/v3/coins/markets?ids=a%2Cb&vs_currency=usd":       "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json",
		"https://pro-api.coingecko.com/api/v3/key":                                           "pro-api.coingecko.com_api_v3_key.json",
		"https://Example.TEST:8443/x/y?api-key=" + fakeCGKey + "&b=2&a=1&token=" + fakeCGKey: "example.test_8443_x_y_a_1_b_2.json",
		"https://example.test/": "example.test.json",
	}
	for u, want := range cases {
		if got := ReplayName(get(u)); got != want {
			t.Errorf("ReplayName(%s) = %q, want %q", u, got, want)
		}
	}
	post, _ := http.NewRequest(http.MethodPost, "https://example.test/rpc", strings.NewReader("{}"))
	if got := ReplayName(post); got != "POST_example.test_rpc.json" {
		t.Errorf("POST name = %q", got)
	}
	long := ReplayName(get("https://example.test/" + strings.Repeat("seg/", 100)))
	if len(long) != replayMaxName+len(".json") || !strings.HasSuffix(long, ".json") {
		t.Errorf("long name %d bytes: %q", len(long), long)
	}
	if long == ReplayName(get("https://example.test/"+strings.Repeat("seg/", 101))) {
		t.Error("long names must differ by their hash")
	}
}

func TestReplayTransportHeadersAndMiss(t *testing.T) {
	dir := t.TempDir()
	req, _ := http.NewRequest(http.MethodGet, "https://example.test/thing?q=1", nil)
	name := ReplayName(req)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rt := &ReplayTransport{Dir: dir}
	resp, err := rt.RoundTrip(req)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get(ReplayHeader) != "1" || resp.Header.Get(ReplayNameHeader) != name {
		t.Fatalf("hit: %v %+v", err, resp)
	}
	miss, _ := http.NewRequest(http.MethodGet, "https://example.test/other", nil)
	resp, err = rt.RoundTrip(miss)
	if err != nil || resp.StatusCode != 404 || resp.Header.Get(ReplayHeader) != "1" {
		t.Fatalf("miss: %v %+v", err, resp)
	}
}

func TestCoinGeckoProReplay(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pro-api.coingecko.com_api_v3_search_trending.json",
		`{"coins":[{"item":{"id":"example-coin","name":"Example Coin","symbol":"EXC","market_cap_rank":7}}]}`)

	// A key wins over the fixtures: the client goes to the network.
	if NewCoinGeckoProReplay(New(""), fakeCGKey, dir).Replaying() {
		t.Fatal("a key must not replay")
	}
	if NewCoinGeckoProReplay(New(""), "", "").Replaying() {
		t.Fatal("no fixtures dir must not replay")
	}

	base := New("")
	base.UserAgent = "replay-test/1"
	g := NewCoinGeckoProReplay(base, "", dir)
	if !g.Replaying() {
		t.Fatal("empty key with a fixtures dir must replay")
	}
	ctx := context.Background()
	start := time.Now()
	tr, r, err := g.Trending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Coins) != 1 || tr.Coins[0].Item.ID != "example-coin" || tr.Coins[0].Item.MarketCapRank != 7 {
		t.Fatalf("trending = %+v", tr)
	}
	if !r.Replay || r.Path != "" || r.URL != "https://pro-api.coingecko.com/api/v3/search/trending" {
		t.Fatalf("resp = %+v", r)
	}
	// Replayed calls skip the pro host's shared limiter.
	for i := 0; i < 5; i++ {
		if _, _, err := g.Trending(Fresh(ctx)); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) > time.Second {
		t.Fatal("replay waited on the rate limiter")
	}

	if _, _, err := g.Global(ctx); !errors.Is(err, ErrNoFixture) || !strings.Contains(err.Error(), "pro-api.coingecko.com_api_v3_global.json") {
		t.Fatalf("missing fixture error = %v", err)
	}

	// Key: no fixture at all, then the request-named fixture, then key.json first.
	if _, err := g.Key(ctx); !errors.Is(err, ErrNoFixture) {
		t.Fatalf("Key without fixture: %v", err)
	}
	write("pro-api.coingecko.com_api_v3_key.json", `{"plan":"Named","monthly_call_credit":10}`)
	if k, err := g.Key(ctx); err != nil || k.Plan != "Named" || k.MonthlyCallCredit != 10 {
		t.Fatalf("Key from named fixture = %+v, %v", k, err)
	}
	write(KeyFixture, `{"plan":"Synthetic","rate_limit_request_per_minute":1,"monthly_call_credit":2,"current_total_monthly_calls":3,"current_remaining_monthly_calls":4}`)
	k, err := g.Key(ctx)
	want := KeyUsage{Plan: "Synthetic", RateLimitRequestPerMinute: 1, MonthlyCallCredit: 2, CurrentTotalMonthlyCalls: 3, CurrentRemainingMonthlyCalls: 4}
	if err != nil || k != want {
		t.Fatalf("Key from key.json = %+v, %v", k, err)
	}
}
