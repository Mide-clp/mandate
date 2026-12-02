package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestJupiterSendsKeyAndParsesEndpoints(t *testing.T) {
	var gotKey atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.Header.Get("x-api-key"))
		switch r.URL.Path {
		case "/tokens/v2/search":
			if r.URL.Query().Get("query") != "MintA" {
				t.Errorf("query %q", r.URL.Query().Get("query"))
			}
			w.Write([]byte(`[{"id":"Other","name":"x"},{"id":"MintA","name":"A","symbol":"A","decimals":6,"holderCount":1234,"liquidity":52000.5,"organicScore":71.2,"usdPrice":0.01,"audit":{"mintAuthorityDisabled":true,"freezeAuthorityDisabled":true,"topHoldersPercentage":11.5,"isSus":false}}]`))
		case "/swap/v2/order":
			q := r.URL.Query()
			if q.Get("inputMint") != SOLMint || q.Get("outputMint") != "MintA" || q.Get("amount") != "50000000" || q.Get("slippageBps") != "100" {
				t.Errorf("order query %v", q)
			}
			if q.Get("taker") == "" {
				w.Write([]byte(`{"requestId":"req1","inAmount":"50000000","outAmount":"999","otherAmountThreshold":"989","slippageBps":100,"priceImpactPct":"0.42","routePlan":[{"swapInfo":{"label":"Raydium"}}]}`))
				return
			}
			w.Write([]byte(`{"requestId":"req2","transaction":"AQID","inAmount":"50000000","outAmount":"999","otherAmountThreshold":"989","slippageBps":100,"priceImpactPct":"0.42"}`))
		case "/swap/v2/execute":
			if r.Method != http.MethodPost {
				t.Errorf("execute method %s", r.Method)
			}
			w.Write([]byte(`{"status":"Success","signature":"sig1","slot":"123","inputAmountResult":"50000000","outputAmountResult":"990"}`))
		case "/price/v3":
			if r.URL.Query().Get("ids") != "MintA,"+SOLMint {
				t.Errorf("ids %q", r.URL.Query().Get("ids"))
			}
			w.Write([]byte(`{"MintA":{"usdPrice":0.01,"blockId":1,"decimals":6},"` + SOLMint + `":{"usdPrice":200,"blockId":1,"decimals":9}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	j := NewTestJupiter(srv.URL, "key-123")
	ctx := context.Background()

	tok, err := j.Token(ctx, "MintA")
	if err != nil || tok == nil {
		t.Fatalf("token: %v %v", tok, err)
	}
	if gotKey.Load() != "key-123" {
		t.Fatalf("api key header not sent: %v", gotKey.Load())
	}
	if tok.HolderCount != 1234 || tok.Liquidity != 52000.5 || !tok.Audit.MintAuthorityDisabled || tok.Audit.TopHoldersPercentage != 11.5 || tok.OrganicScore != 71.2 {
		t.Fatalf("token fields %+v", tok)
	}

	o, err := j.Order(ctx, OrderRequest{InputMint: SOLMint, OutputMint: "MintA", Amount: 50_000_000, SlippageBps: 100})
	if err != nil {
		t.Fatal(err)
	}
	if o.OutAmountU64() != 999 || o.PriceImpact() != 0.42 || o.RouteLabel() != "Raydium" || o.Transaction != "" || o.ThresholdU64() != 989 {
		t.Fatalf("order %+v", o)
	}
	o2, err := j.Order(ctx, OrderRequest{InputMint: SOLMint, OutputMint: "MintA", Amount: 50_000_000, SlippageBps: 100, Taker: "Wallet1"})
	if err != nil || o2.Transaction != "AQID" || o2.RequestID != "req2" {
		t.Fatalf("taker order %+v %v", o2, err)
	}

	ex, err := j.Execute(ctx, "signed", "req2")
	if err != nil || ex.Status != "Success" || ex.Signature != "sig1" || ex.OutputAmountResult != "990" {
		t.Fatalf("execute %+v %v", ex, err)
	}

	p, err := j.Prices(ctx, []string{"MintA", SOLMint})
	if err != nil || p["MintA"].USDPrice != 0.01 || p[SOLMint].USDPrice != 200 {
		t.Fatalf("prices %+v %v", p, err)
	}
}

func TestJupiterNoRouteAndMiss(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/swap/v2/order":
			if r.URL.Query().Get("outputMint") == "Dead" {
				w.WriteHeader(400)
				w.Write([]byte(`{"error":"Could not find any route"}`))
				return
			}
			w.Write([]byte(`{"requestId":"r","inAmount":"1","outAmount":"0","errorMessage":"no route"}`))
		case "/tokens/v2/search":
			w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	j := NewTestJupiter(srv.URL, "")
	if _, err := j.Order(context.Background(), OrderRequest{InputMint: SOLMint, OutputMint: "Dead", Amount: 1}); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("want ErrNoRoute, got %v", err)
	}
	if _, err := j.Order(context.Background(), OrderRequest{InputMint: SOLMint, OutputMint: "Empty", Amount: 1}); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("want ErrNoRoute for an empty quote, got %v", err)
	}
	tok, err := j.Token(context.Background(), "Missing")
	if err != nil || tok != nil {
		t.Fatalf("miss should be nil, nil: %v %v", tok, err)
	}
}

func TestJupiterRetriesOn429(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		w.Write([]byte(`{"MintA":{"usdPrice":1}}`))
	}))
	defer srv.Close()
	j := NewTestJupiter(srv.URL, "")
	p, err := j.Prices(context.Background(), []string{"MintA"})
	if err != nil || p["MintA"].USDPrice != 1 || atomic.LoadInt32(&n) != 2 {
		t.Fatalf("retry: %v %v calls=%d", p, err, n)
	}
}

func TestJupiterOneRequestPerSecond(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	j := NewTestJupiter(srv.URL, "").WithInterval(300 * time.Millisecond)
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := j.Prices(context.Background(), []string{"MintA"}); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 550*time.Millisecond {
		t.Fatalf("three calls at one per 300ms took %v; the limiter has a burst", el)
	}
	if atomic.LoadInt32(&n) != 3 {
		t.Fatalf("calls %d", n)
	}
	// The production client is one a second with no burst.
	if p := NewJupiter("k"); p.limiter.interval != time.Second || p.limiter.burst != 1 {
		t.Fatalf("production limiter %v burst %d", p.limiter.interval, p.limiter.burst)
	}
}
