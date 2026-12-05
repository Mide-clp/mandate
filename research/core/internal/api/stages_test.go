package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStagesRoutesAreReadOnly(t *testing.T) {
	mux := http.NewServeMux()
	(&Server{}).stagesRoutes(mux)
	for _, p := range []string{"/api/stages", "/api/stages/screen"} {
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, p, nil)); pattern == "" {
			t.Fatalf("GET %s is not routed", p)
		}
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodPost, p, nil)); pattern != "" {
			t.Fatalf("POST %s is routed to %s; the stage endpoints are read only", p, pattern)
		}
	}
}

func TestCheckWords(t *testing.T) {
	for in, want := range map[string]string{
		"holder_count: fewer than 100 holders (40 seen)":                                                                      "Too few holders: fewer than 100 holders (40 seen)",
		"liquidity_usd: could not be checked (no pair)":                                                                       "Too little liquidity: could not be checked (no pair)",
		"soft checks: 2 of 5 passed":                                                                                          "Passed only 2 of 5 softer checks",
		"could not be checked after 5 tries: liquidity_usd: dexscreener 503":                                                  "Could not be checked after 5 tries: too little liquidity",
		"liquidity_usd: best pair liquidity is 3120 USD, below 50000":                                                         "Too little liquidity: best pair has $3.1k in liquidity, below $50k",
		"tvl_floor: TVL is 92000 USD with a 7-day change of -3.0% (below the floor or falling too fast)":                      "TVL too low: $92k locked, -3.0% in 7 days (below the floor or falling too fast)",
		"mcap_band: market cap 1250000 USD, volume to cap 0.012 (outside the band where mispricing is findable and tradable)": "Market cap out of range: market cap $1.3M, daily volume 0.012 of it (outside the band where mispricing is findable and tradable)",
		"fees_exist: 30-day fees are 0 USD":                                                                                   "Earns no fees: $0 in fees over 30 days",
		"new_check: costs 2500000000 USD":                                                                                     "New check: costs $2.5B",
		"new_check: something odd":                                                                                            "New check: something odd",
		"plain words":                                                                                                         "Plain words",
	} {
		if got := CheckWords(in); got != want {
			t.Errorf("CheckWords(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompactUSD(t *testing.T) {
	for in, want := range map[float64]string{940: "$940", 3120: "$3.1k", 50000: "$50k", 1_250_000: "$1.3M", 2e9: "$2B", -92000: "-$92k", 0: "$0"} {
		if got := CompactUSD(in); got != want {
			t.Errorf("CompactUSD(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestRailLine(t *testing.T) {
	two, one, three := 2, 1, 3
	r := railStage{Key: "screen", Words: stageWords["screen"], Today: stageTally{In: 3, Passed: &two, Dropped: &one}, Waiting: &three, Running: 1}
	if got, want := railLine(r, [2]int{3, 4}), "3 checked today, 2 passed, 1 dropped; 1 running now; 3 waiting for a check."; got != want {
		t.Fatalf("screen line %q, want %q", got, want)
	}
	f := railStage{Key: "find", Words: stageWords["find"]}
	if got, want := railLine(f, [2]int{3, 4}), "None found today; 3 of 4 sources on."; got != want {
		t.Fatalf("find line %q, want %q", got, want)
	}
}

func TestWindows(t *testing.T) {
	day, week := windows(time.Date(2026, 10, 12, 14, 30, 0, 0, time.UTC))
	if !day.Equal(time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)) || !week.Equal(time.Date(2026, 10, 5, 14, 30, 0, 0, time.UTC)) {
		t.Fatalf("windows: %v %v", day, week)
	}
}
