package clients

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if g := NewCoinGeckoPro(h, fakeCGKey); g.root() != "https://pro-api.coingecko.com" {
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

func TestCGDec(t *testing.T) {
	var d struct{ A, B, C CGDec }
	if err := json.Unmarshal([]byte(`{"A":"0.000012345678901234567890","B":12.5,"C":null}`), &d); err != nil || d.A != "0.000012345678901234567890" || d.B != "12.5" || d.C != "" {
		t.Fatalf("CGDec = %+v %v", d, err)
	}
}
