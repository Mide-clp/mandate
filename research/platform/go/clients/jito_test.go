package clients

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestJitoTipFloor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/bundles/tip_floor" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`[{"time":"2026-11-08T00:00:00Z","landed_tips_25th_percentile":0.000001,"landed_tips_50th_percentile":0.000004,
		"landed_tips_75th_percentile":0.0001,"landed_tips_95th_percentile":0.001,"landed_tips_99th_percentile":0.01,
		"ema_landed_tips_50th_percentile":0.000005}]`))
	}))
	defer srv.Close()
	f, err := NewTestJito(srv.URL).TipFloor(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p := f.Percentiles()
	if p["p25"] != 0.000001 || p["p75"] != 0.0001 || p["p95"] != 0.001 || f.EMAP50 != 0.000005 {
		t.Fatalf("floor %+v", f)
	}
}

func TestJitoTipFloorErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("x") == "" && strings.Contains(r.Header.Get("User-Agent"), "mandate") {
			w.WriteHeader(429)
		}
	}))
	defer srv.Close()
	_, err := NewTestJito(srv.URL).TipFloor(context.Background())
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 429 {
		t.Fatalf("want a 429 status error, got %v", err)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) }))
	defer empty.Close()
	if _, err := NewTestJito(empty.URL).TipFloor(context.Background()); err == nil {
		t.Fatal("an empty reply must be an error")
	}
}

func TestHeliusPriorityFeeEstimate(t *testing.T) {
	var mu sync.Mutex
	var body string
	var usage []Usage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		body = string(b)
		mu.Unlock()
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"priorityFeeLevels":{"min":0,"low":10,"medium":1000,"high":35000,"veryHigh":1600000,"unsafeMax":9000000}}}`))
	}))
	defer srv.Close()
	meter := MeterFunc(func(_ context.Context, u Usage) { mu.Lock(); usage = append(usage, u); mu.Unlock() })
	v, err := NewVendors(VendorKeys{}, VendorOptions{App: AppMeme, NoWait: true, Meter: meter, Bases: map[string]string{"helius": srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	l, _, err := v.HeliusRPC.PriorityFeeEstimate(context.Background(), []string{"Curve1", "Vault1"})
	if err != nil || l.High != 35000 || l.VeryHigh != 1600000 || l.Low != 10 || l.Medium != 1000 {
		t.Fatalf("levels %+v %v", l, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(body, `"getPriorityFeeEstimate"`) || !strings.Contains(body, `"includeAllPriorityFeeLevels":true`) ||
		!strings.Contains(body, `"accountKeys":["Curve1","Vault1"]`) {
		t.Fatalf("request %s", body)
	}
	if len(usage) != 1 || usage[0].Credits != 1 || usage[0].Endpoint != "getPriorityFeeEstimate" {
		t.Fatalf("metering %+v", usage)
	}
	if _, _, err := v.HeliusRPC.PriorityFeeEstimate(context.Background(), nil); err == nil {
		t.Fatal("no accounts must be refused")
	}
}
