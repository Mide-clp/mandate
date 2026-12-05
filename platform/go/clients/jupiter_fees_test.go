package clients

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestJupiterOrderFees: the v2 reply's fee fields decode, and FeeInsideOut
// reads whether outAmount is the route's output less feeBps. The numbers
// are made up; the shape is the recorded reply's.
func TestJupiterOrderFees(t *testing.T) {
	reply := `{"requestId":"r1","inAmount":"10000000","outAmount":"998999","otherAmountThreshold":"900000",
	"inputMint":"` + SOLMint + `","outputMint":"MintP","slippageBps":1500,"priceImpactPct":"-0.0075","priceImpact":-0.75,
	"feeBps":10,"feeMint":"` + SOLMint + `","platformFee":{"feeBps":10,"feeMint":"` + SOLMint + `"},
	"mode":"ultra","router":"metis","swapType":"aggregator","prioritizationFeeLamports":12345,"signatureFeeLamports":5000,
	"rentFeeLamports":2039280,"totalTime":14,
	"routePlan":[{"percent":100,"bps":10000,"swapInfo":{"label":"Pump.fun","ammKey":"Curve1","inputMint":"` + SOLMint + `",
	"outputMint":"MintP","inAmount":"10000000","outAmount":"1000000"}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(reply))
	}))
	defer srv.Close()
	o, err := NewTestJupiter(srv.URL, "").Order(context.Background(), OrderRequest{InputMint: SOLMint, OutputMint: "MintP", Amount: 10_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if o.FeeBps != 10 || o.FeeMint != SOLMint || o.PlatformFee == nil || o.PlatformFee.FeeBps != 10 || o.Mode != "ultra" ||
		o.SwapType != "aggregator" || o.PrioritizationFeeLamports != 12345 || o.SignatureFeeLamports != 5000 ||
		o.RentFeeLamports != 2039280 || o.TotalTime != 14 || o.PriceImpactPP == nil || *o.PriceImpactPP != -0.75 {
		t.Fatalf("fee fields %+v", o)
	}
	if o.RouteOutAmount() != 1_000_000 || o.RoutePlan[0].SwapInfo.AmmKey != "Curve1" || o.RoutePlan[0].Percent != 100 {
		t.Fatalf("route %+v", o.RoutePlan)
	}
	if o.PriceImpact() != -0.0075 || o.RouteLabel() != "Pump.fun" {
		t.Fatalf("existing accessors changed: %v %q", o.PriceImpact(), o.RouteLabel())
	}
	// 1,000,000 less 10 bps is 999,000; 998,999 is 0.01 bps away.
	if in, known := o.FeeInsideOut(0.5); !in || !known {
		t.Fatalf("inside %v known %v", in, known)
	}
	o.OutAmount = "1000000"
	if in, known := o.FeeInsideOut(0.5); in || !known {
		t.Fatalf("outAmount equal to the route: inside %v known %v", in, known)
	}
	o.OutAmount = "950000"
	if _, known := o.FeeInsideOut(0.5); known {
		t.Fatal("an unrelated gap must read as unknown")
	}
	o.FeeBps = 0
	if _, known := o.FeeInsideOut(0.5); known {
		t.Fatal("no fee must read as unknown")
	}
}

// TestJupiterOrderLegacyShape: a reply without the fee fields still decodes
// (the default client's quotes).
func TestJupiterOrderLegacyShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"requestId":"r","inAmount":"5","outAmount":"7","routePlan":[{"swapInfo":{"label":"Raydium"}}]}`))
	}))
	defer srv.Close()
	o, err := NewTestJupiter(srv.URL, "").Order(context.Background(), OrderRequest{InputMint: SOLMint, OutputMint: "M", Amount: 5})
	if err != nil || o.FeeBps != 0 || o.PlatformFee != nil || o.PriceImpactPP != nil || o.RouteOutAmount() != 0 {
		t.Fatalf("%+v %v", o, err)
	}
	if _, known := o.FeeInsideOut(1); known {
		t.Fatal("no legs must read as unknown")
	}
}

// TestJupiterOrderSplitRoute: a split route's legs carry fractional
// percents; the reply must still decode (three fill quotes were dead
// lettered on 9 Nov 2026 with "cannot unmarshal number 10.31").
func TestJupiterOrderSplitRoute(t *testing.T) {
	reply := `{"requestId":"r2","inAmount":"10000000","outAmount":"2000000","inputMint":"` + SOLMint + `","outputMint":"MintP",
	"slippageBps":50,"priceImpactPct":"0","routePlan":[
	{"percent":10.31,"bps":1031,"swapInfo":{"label":"Pump.fun Amm","ammKey":"PoolA","inputMint":"` + SOLMint + `","outputMint":"MintP","inAmount":"1031000","outAmount":"206200"}},
	{"percent":89.69,"bps":8969,"swapInfo":{"label":"Meteora DLMM","ammKey":"PoolB","inputMint":"` + SOLMint + `","outputMint":"MintP","inAmount":"8969000","outAmount":"1793800"}}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(reply))
	}))
	defer srv.Close()
	o, err := NewTestJupiter(srv.URL, "").Order(context.Background(), OrderRequest{InputMint: SOLMint, OutputMint: "MintP", Amount: 10_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.RoutePlan) != 2 || o.RoutePlan[0].Percent != 10.31 || o.RoutePlan[1].Percent != 89.69 || o.RouteOutAmount() != 2_000_000 {
		t.Fatalf("route %+v", o.RoutePlan)
	}
}
