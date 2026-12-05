package retro

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

var day0 = time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestSeriesAt(t *testing.T) {
	s := series(day0, 1, 2, 3)
	if v, ok := s.At(day0.AddDate(0, 0, 1), 0); !ok || v != 2 {
		t.Errorf("exact day: %v %v", v, ok)
	}
	if v, ok := s.At(day0.AddDate(0, 0, 4), 2); !ok || v != 3 {
		t.Errorf("earlier day within tolerance: %v %v", v, ok)
	}
	if _, ok := s.At(day0.AddDate(0, 0, 6), 2); ok {
		t.Errorf("beyond tolerance must miss")
	}
	// Later days are preferred over earlier ones at the same distance.
	s2 := Series{}
	s2.Set(day0.AddDate(0, 0, -1), 10)
	s2.Set(day0.AddDate(0, 0, 1), 20)
	if v, _ := s2.At(day0, 1); v != 20 {
		t.Errorf("want the later day first, got %v", v)
	}
	if got := s.Between(day0, day0.AddDate(0, 0, 1)); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("Between wrong: %v", got)
	}
}

func TestMaxDrawdown(t *testing.T) {
	cases := []struct {
		name   string
		closes []float64
		want   float64
	}{
		{"rising", []float64{1, 2, 3}, 0},
		{"single", []float64{5}, 0},
		{"halving", []float64{10, 5, 8}, -50},
		{"later peak then fall", []float64{10, 20, 15, 12}, -40},
		{"full round trip", []float64{10, 4, 10}, -60},
	}
	for _, c := range cases {
		if got := maxDrawdown(c.closes); !near(got, c.want) {
			t.Errorf("%s: want %v, got %v", c.name, c.want, got)
		}
	}
}

func TestDirectionCorrectAndBrier(t *testing.T) {
	cases := []struct {
		dir     string
		excess  float64
		want    bool
		judged  bool
		confid  float64
		wantBri float64
	}{
		{"undervalued", 20, true, true, 0.8, 0.04},
		{"undervalued", 15, false, true, 0.8, 0.64},
		{"undervalued", -30, false, true, 0.5, 0.25},
		{"overvalued", -16, true, true, 1.0, 0},
		{"overvalued", -5, false, true, 0.0, 0},
		{"neutral", 14.9, true, true, 0.7, 0.09},
		{"neutral", -15, true, true, 0.7, 0.09},
		{"neutral", 15.1, false, true, 0.7, 0.49},
		{"", 50, false, false, 0.7, 0},
		{"sideways", 50, false, false, 0.7, 0},
	}
	for _, c := range cases {
		got, ok := DirectionCorrect(c.dir, c.excess, DefaultBandPct)
		if ok != c.judged || got != c.want {
			t.Errorf("DirectionCorrect(%q, %v) = %v,%v want %v,%v", c.dir, c.excess, got, ok, c.want, c.judged)
		}
		if ok {
			if b := Brier(c.confid, got); !near(b, c.wantBri) {
				t.Errorf("Brier(%v, %v) = %v want %v", c.confid, got, b, c.wantBri)
			}
		}
	}
}

func TestCompute(t *testing.T) {
	base := Report{ID: "r1", CreatedAt: day0.Add(13 * time.Hour), Direction: "undervalued", Confidence: 0.8,
		Risks: []string{"a", "b"}, CostUSD: 1.25, BandPct: 15}
	bench := clients.Benchmark{Symbol: "SOL", CoinGeckoID: "solana"}
	cases := []struct {
		name    string
		report  Report
		in      Inputs
		wantErr error
		check   func(t *testing.T, o Outcome)
	}{
		{
			name:   "undervalued call right with liquidity and volume",
			report: base,
			in: Inputs{
				Prices:    series(day0, 1, 1.1, 1.3, 1.2, 1.5, 1.4, 1.6, 2.0),
				Benchmark: series(day0, 100, 100, 100, 100, 100, 100, 100, 110),
				Liquidity: series(day0, 1000, 0, 0, 0, 0, 0, 0, 1500),
				Volume:    series(day0, 200, 0, 0, 0, 0, 0, 0, 100),
				Sources:   SourceCounts{Alive: 2, Changed: 1, Gone: 1},
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if !near(*o.ReturnPct, 100) || !near(*o.BenchmarkReturnPct, 10) || !near(*o.ExcessReturnPct, 90) {
					t.Errorf("returns: %v %v %v", *o.ReturnPct, *o.BenchmarkReturnPct, *o.ExcessReturnPct)
				}
				if !near(*o.MaxDrawdownPct, -(1-1.2/1.3)*100) {
					t.Errorf("drawdown: %v", *o.MaxDrawdownPct)
				}
				if !near(*o.LiquidityChangePct, 50) || !near(*o.VolumeChangePct, -50) {
					t.Errorf("liq/vol: %v %v", *o.LiquidityChangePct, *o.VolumeChangePct)
				}
				if o.DirectionCorrect == nil || !*o.DirectionCorrect || !near(*o.Brier, 0.04) {
					t.Errorf("direction/brier: %v %v", o.DirectionCorrect, o.Brier)
				}
				if o.RisksTotal != 2 || o.RisksMaterialised != nil || o.CostUSD != 1.25 || o.Benchmark != "SOL" || o.PriceDays != 8 {
					t.Errorf("counts: %+v", o)
				}
				if o.Sources != (SourceCounts{2, 1, 1}) {
					t.Errorf("sources: %+v", o.Sources)
				}
				if *o.PriceStart != 1 || *o.PriceEnd != 2 {
					t.Errorf("start/end: %v %v", *o.PriceStart, *o.PriceEnd)
				}
			},
		},
		{
			name:   "undervalued call wrong when the benchmark did better",
			report: base,
			in: Inputs{
				Prices:    series(day0, 1, 1, 1, 1, 1, 1, 1, 1.1),
				Benchmark: series(day0, 100, 100, 100, 100, 100, 100, 100, 150),
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if o.DirectionCorrect == nil || *o.DirectionCorrect || !near(*o.Brier, 0.64) {
					t.Errorf("want wrong with brier 0.64, got %v %v", o.DirectionCorrect, o.Brier)
				}
				if o.LiquidityChangePct != nil || o.VolumeChangePct != nil {
					t.Errorf("no snapshots means no liquidity or volume change")
				}
			},
		},
		{
			name: "neutral call inside the band, default band when unset",
			report: func() Report {
				r := base
				r.Direction, r.BandPct, r.Confidence = "neutral", 0, 0.6
				return r
			}(),
			in: Inputs{
				Prices:    series(day0, 1, 1, 1, 1, 1, 1, 1, 1.01),
				Benchmark: series(day0, 100, 100, 100, 100, 100, 100, 100, 100),
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if o.DirectionCorrect == nil || !*o.DirectionCorrect || !near(*o.Brier, 0.16) {
					t.Errorf("a quiet neutral week must be right: %v %v", o.DirectionCorrect, o.Brier)
				}
				if o.NeutralBandPct == nil || !near(*o.NeutralBandPct, NeutralFloorPct) {
					t.Errorf("a quiet asset's neutral band is the 2%% floor, got %v", o.NeutralBandPct)
				}
			},
		},
		{
			name: "neutral call outside the volatility band is wrong even inside 15 percent",
			report: func() Report {
				r := base
				r.Direction, r.Confidence = "neutral", 0.6
				return r
			}(),
			in: Inputs{
				Prices:    series(day0, 1, 1, 1, 1, 1, 1, 1, 1.1),
				Benchmark: series(day0, 100, 100, 100, 100, 100, 100, 100, 100),
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if o.DirectionCorrect == nil || *o.DirectionCorrect {
					t.Errorf("10%% on an asset this quiet is a move, not neutral: %v band %v", o.DirectionCorrect, *o.NeutralBandPct)
				}
				if o.VolatilityPct == nil || *o.NeutralBandPct >= 10 {
					t.Errorf("band %v vol %v", o.NeutralBandPct, o.VolatilityPct)
				}
			},
		},
		{
			name: "no direction gives no verdict and no brier",
			report: func() Report {
				r := base
				r.Direction = ""
				return r
			}(),
			in: Inputs{
				Prices:    series(day0, 1, 1, 1, 1, 1, 1, 1, 2),
				Benchmark: series(day0, 1, 1, 1, 1, 1, 1, 1, 1),
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if o.DirectionCorrect != nil || o.Brier != nil || !near(*o.ExcessReturnPct, 100) {
					t.Errorf("want nil verdict with excess 100, got %+v", o)
				}
			},
		},
		{
			name:   "prices within two days of the end still grade",
			report: base,
			in: Inputs{
				Prices:    series(day0, 1, 1, 1, 1, 1, 2), // ends at day 5, horizon ends day 7
				Benchmark: series(day0, 1, 1, 1, 1, 1, 1, 1, 1),
				Bench:     bench,
			},
			check: func(t *testing.T, o Outcome) {
				if !near(*o.ReturnPct, 100) {
					t.Errorf("want tolerance to pick day 5, got %v", *o.ReturnPct)
				}
			},
		},
		{
			name:    "missing end price",
			report:  base,
			in:      Inputs{Prices: series(day0, 1, 1, 1), Benchmark: series(day0, 1, 1, 1, 1, 1, 1, 1, 1), Bench: bench},
			wantErr: ErrNoPrices,
		},
		{
			name:    "missing start price",
			report:  base,
			in:      Inputs{Prices: series(day0.AddDate(0, 0, 3), 1, 1, 1, 1, 1), Benchmark: series(day0, 1, 1, 1, 1, 1, 1, 1, 1), Bench: bench},
			wantErr: ErrNoPrices,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, err := Compute(c.report, 7, c.in, day0.AddDate(0, 0, 8))
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("want %v, got %v", c.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if o.HorizonDays != 7 || o.ReportID != "r1" {
				t.Errorf("identity wrong: %+v", o)
			}
			c.check(t, o)
		})
	}
	// A missing benchmark is an error distinct from ErrNoPrices so the
	// report is retried rather than written without excess return.
	_, err := Compute(base, 7, Inputs{Prices: series(day0, 1, 1, 1, 1, 1, 1, 1, 1), Benchmark: Series{}, Bench: bench}, day0)
	if err == nil || errors.Is(err, ErrNoPrices) {
		t.Errorf("want a benchmark error, got %v", err)
	}
}

func TestNeutralBand(t *testing.T) {
	if b := NeutralBand(0, false, 15); b != 7.5 {
		t.Errorf("unknown volatility: half the report's band, got %v", b)
	}
	if b := NeutralBand(60, true, 15); b != 15 {
		t.Errorf("never wider than the report's band, got %v", b)
	}
	if b := NeutralBand(1, true, 15); b != NeutralFloorPct {
		t.Errorf("never under the floor, got %v", b)
	}
	if b := NeutralBand(20, true, 15); b != 10 {
		t.Errorf("half a standard deviation, got %v", b)
	}
}

func TestHorizonVolatility(t *testing.T) {
	// alternating +10% and -10% days against a flat benchmark
	p := Series{}
	b := Series{}
	v := 1.0
	for i := -30; i <= 7; i++ {
		if i%2 == 0 {
			v *= 1.1
		} else {
			v /= 1.1
		}
		p.Set(day0.AddDate(0, 0, i), v)
		b.Set(day0.AddDate(0, 0, i), 100)
	}
	vol, ok := HorizonVolatility(p, b, day0, day0.AddDate(0, 0, 7), 7)
	want := math.Log(1.1) * math.Sqrt(7) * 100
	if !ok || math.Abs(vol-want) > 0.5 {
		t.Errorf("vol %v want about %v", vol, want)
	}
	if _, ok := HorizonVolatility(series(day0, 1, 1.1), Series{}, day0, day0.AddDate(0, 0, 1), 1); ok {
		t.Error("two prices are too few to measure")
	}
}

func TestDirectionProb(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	sc := []Scenario{{"bear", 0.25, f(-40)}, {"base", 0.45, f(5)}, {"bull", 0.30, f(75)}}
	cases := []struct {
		dir  string
		want float64
		ok   bool
	}{{"undervalued", 0.30, true}, {"overvalued", 0.25, true}, {"neutral", 0.45, true}, {"", 0, false}}
	for _, c := range cases {
		got, ok := DirectionProb(c.dir, sc, 15)
		if ok != c.ok || !near(got, c.want) {
			t.Errorf("%s: %v %v want %v", c.dir, got, ok, c.want)
		}
	}
	// a case with no implied change counts by its name; weights normalise
	got, ok := DirectionProb("undervalued", []Scenario{{"bull", 0.2, nil}, {"base", 0.6, nil}}, 15)
	if !ok || !near(got, 0.25) {
		t.Errorf("by name: %v", got)
	}
	if _, ok := DirectionProb("undervalued", nil, 15); ok {
		t.Error("no scenarios, no probability")
	}
}

func TestComputeSeparatesTheDirectionBrierFromConfidence(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	r := Report{ID: "r1", CreatedAt: day0, Direction: "undervalued", Confidence: 0.25, BandPct: 15,
		Scenarios: []Scenario{{"bear", 0.2, f(-30)}, {"base", 0.4, f(0)}, {"bull", 0.4, f(60)}}}
	o, err := Compute(r, 7, Inputs{Prices: series(day0, 1, 1, 1, 1, 1, 1, 1, 2), Benchmark: series(day0, 1, 1, 1, 1, 1, 1, 1, 1),
		Bench: clients.Benchmark{Symbol: "BTC", CoinGeckoID: "bitcoin"}}, day0.AddDate(0, 0, 8))
	if err != nil {
		t.Fatal(err)
	}
	if !*o.DirectionCorrect || !near(*o.Brier, 0.5625) || !near(*o.DirectionProb, 0.4) || !near(*o.BrierDirection, 0.36) {
		t.Errorf("confidence brier %v, direction prob %v, direction brier %v", *o.Brier, *o.DirectionProb, *o.BrierDirection)
	}
	if o.NeutralBandPct != nil {
		t.Error("a directional call has no neutral band")
	}
}

// A stock has no price route: its closes and SPY come from stored prices.
func TestGradeAStockFromStoredPrices(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	subj := Subject{ID: "st1", Kind: "stock", Chain: "XNAS", Identifier: "FICT", Status: "position"}
	store.reports = []Report{{ID: "r9", SubjectID: "st1", CreatedAt: day0, Direction: "undervalued", Confidence: 0.5, Benchmark: "SPY",
		BandPct: 15, Subject: subj}}
	store.stored = map[string]Series{"st1": series(day0, 10, 10, 10, 10, 10, 10, 10, 13)}
	store.storedBench = map[string]Series{"SPY": series(day0, 500, 500, 500, 500, 500, 500, 500, 505)}
	market := &fakeMarket{history: map[string][]clients.DailyBar{}, bench: map[string][]clients.DailyBar{}}
	n, err := GradeWith(ctx, store, market, day0.AddDate(0, 0, 8))
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	o := store.outcomes["r9"][7]
	if o.Benchmark != "SPY" || !near(*o.ExcessReturnPct, 29) || !*o.DirectionCorrect {
		t.Errorf("stock outcome %+v excess %v", o, *o.ExcessReturnPct)
	}
	if market.benchmark != 0 {
		t.Errorf("a stock's index is never asked of CoinGecko, asked %d times", market.benchmark)
	}
}

// A benchmark service failure is covered by stored closes when they span
// the horizon.
func TestStoredBenchmarkCoversAServiceFailure(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	subj := Subject{ID: "c1", Kind: "coin", Identifier: "fict-coin", Status: "watchlist"}
	store.reports = []Report{{ID: "r8", SubjectID: "c1", CreatedAt: day0, Direction: "neutral", Confidence: 0.3, Benchmark: "BTC",
		BandPct: 15, Subject: subj}}
	store.stored = map[string]Series{"c1": series(day0, 2, 2, 2, 2, 2, 2, 2, 2)}
	store.storedBench = map[string]Series{"BTC": series(day0, 100, 100, 100, 100, 100, 100, 100, 100)}
	market := &fakeMarket{history: map[string][]clients.DailyBar{}, bench: map[string][]clients.DailyBar{}, benchErr: errors.New("coingecko down")}
	if n, err := GradeWith(ctx, store, market, day0.AddDate(0, 0, 8)); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if o := store.outcomes["r8"][7]; !*o.DirectionCorrect || o.Benchmark != "BTC" {
		t.Errorf("outcome %+v", o)
	}
}

func TestGradeWithSnapshotsFirstThenHistory(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	subj := Subject{ID: "s1", Kind: "token", Chain: "solana", Identifier: "mint1", Status: "researched"}
	store.subjects = []Subject{subj}
	// Report created on day0; 7 day horizon passes at day 7; now is day 40 so
	// the 30 day horizon is also due but the 90 day one is not.
	store.reports = []Report{{ID: "r1", SubjectID: "s1", CreatedAt: day0.Add(time.Hour), Direction: "undervalued",
		Confidence: 0.9, Horizon: 30, Risks: []string{"x"}, Score: ptr(70), CostUSD: 2, Subject: subj, BandPct: 15}}
	store.evidence["r1"] = []int64{1, 2}
	store.checks = []SourceCheck{
		{EvidenceID: 1, CheckedAt: day0.AddDate(0, 0, 3), Status: "alive"},
		{EvidenceID: 1, CheckedAt: day0.AddDate(0, 0, 9), Status: "gone"},
		{EvidenceID: 2, CheckedAt: day0.AddDate(0, 0, 9), Status: "changed"},
	}
	// Snapshots cover days 0..7 only, with the pool address remembered.
	for i := 0; i <= 7; i++ {
		_ = store.InsertSnapshot(ctx, MarketSnapshot{SubjectID: "s1", Day: day0.AddDate(0, 0, i), PriceUSD: ptr(1 + float64(i)*0.1),
			LiquidityUSD: ptr(1000), Volume24hUSD: ptr(50), Source: "dexscreener", PoolAddress: "pool1"})
	}
	market := &fakeMarket{
		// History says the price doubled by day 30 relative to the snapshot
		// start; it also claims a different day 0 price, which the snapshot
		// must win over.
		history: map[string][]clients.DailyBar{"s1": append(bars(day0, 5), bars(day0.AddDate(0, 0, 30), 2)...)},
		bench:   map[string][]clients.DailyBar{"solana": bars(day0, 100, 100, 100, 100, 100, 100, 100, 100)},
	}
	// Benchmark flat for 31 days.
	flat := make([]float64, 31)
	for i := range flat {
		flat[i] = 100
	}
	market.bench["solana"] = bars(day0, flat...)

	now := day0.AddDate(0, 0, 40)
	n, err := GradeWith(ctx, store, market, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("want 7 and 30 day outcomes, got %d", n)
	}
	o7 := store.outcomes["r1"][7]
	if !near(*o7.ReturnPct, 70) || !near(*o7.ExcessReturnPct, 70) || o7.PriceDays != 8 {
		t.Errorf("7d from snapshots: %+v", o7)
	}
	if o7.Sources != (SourceCounts{Alive: 0, Changed: 1, Gone: 1}) {
		t.Errorf("latest check per evidence: %+v", o7.Sources)
	}
	if o7.DirectionCorrect == nil || !*o7.DirectionCorrect || !near(*o7.Brier, 0.01) {
		t.Errorf("7d verdict: %v %v", o7.DirectionCorrect, o7.Brier)
	}
	if o7.RisksMaterialised != nil || o7.RisksTotal != 1 || o7.CostUSD != 2 {
		t.Errorf("7d counts: %+v", o7)
	}
	if market.historyN != 1 {
		t.Errorf("7d was fully covered by snapshots, 30d needed history once; history calls = %d", market.historyN)
	}
	o30 := store.outcomes["r1"][30]
	if !near(*o30.ReturnPct, 100) {
		t.Errorf("30d must use the snapshot start (1.0) and history end (2.0): %v", *o30.ReturnPct)
	}
	if o30.LiquidityChangePct != nil {
		t.Errorf("no liquidity snapshot at day 30, change must be nil")
	}
	if _, has90 := store.outcomes["r1"][90]; has90 {
		t.Errorf("90d is not due yet")
	}

	// A second run is idempotent: nothing due, nothing written.
	n, err = GradeWith(ctx, store, market, now)
	if err != nil || n != 0 {
		t.Errorf("second run wrote %d (%v)", n, err)
	}

	// At day 95 the 90 day horizon is due but history has no day 90 price:
	// skipped, not written, retried next time.
	market.history["s1"] = bars(day0, 5)
	n, err = GradeWith(ctx, store, market, day0.AddDate(0, 0, 95))
	if err != nil || n != 0 {
		t.Errorf("no end price must skip: n=%d err=%v", n, err)
	}
	// Benchmark failure also skips without writing.
	market.history["s1"] = append(bars(day0, 1), bars(day0.AddDate(0, 0, 90), 3)...)
	market.benchErr = errors.New("coingecko down")
	if n, _ := GradeWith(ctx, store, market, day0.AddDate(0, 0, 95)); n != 0 {
		t.Errorf("benchmark failure must not write, wrote %d", n)
	}
	market.benchErr = nil
	market.bench["solana"] = append(bars(day0, 100), bars(day0.AddDate(0, 0, 90), 200)...)
	if n, err := GradeWith(ctx, store, market, day0.AddDate(0, 0, 95)); err != nil || n != 1 {
		t.Fatalf("90d: n=%d err=%v", n, err)
	}
	o90 := store.outcomes["r1"][90]
	if !near(*o90.ReturnPct, 200) || !near(*o90.BenchmarkReturnPct, 100) || !near(*o90.ExcessReturnPct, 100) {
		t.Errorf("90d: %+v", o90)
	}
}
