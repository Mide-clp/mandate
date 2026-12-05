package portfolio

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"
)

// The test data is a real portfolio's position log with its expected
// replays, the reconstructed history, the merged value history of
// portfolio 4, its analytics and its holdings. Tickers stand in for subject
// ids and integer ids for portfolio uuids.

type fxLog struct {
	ID          int64    `json:"id"`
	PortfolioID int      `json:"portfolio_id"`
	Ticker      string   `json:"ticker"`
	QtyTotal    float64  `json:"qty_total"`
	QtyDelta    float64  `json:"qty_delta"`
	PriceUsed   *float64 `json:"price_used"`
	ValueDelta  *float64 `json:"value_delta"`
	Source      string   `json:"source"`
	Note        string   `json:"note"`
	Timestamp   string   `json:"timestamp"`
}

type fxPoint struct {
	Date       string  `json:"date"`
	Invested   float64 `json:"invested"`
	Value      float64 `json:"value"`
	PnL        float64 `json:"pnl"`
	PnLPercent float64 `json:"pnlPercent"`
}

type ledgerFixture struct {
	PositionLog []fxLog           `json:"position_log"`
	AssetTypes  map[string]string `json:"asset_types"`
	Replay      []struct {
		PortfolioID int     `json:"portfolio_id"`
		Ticker      string  `json:"ticker"`
		Qty         float64 `json:"qty"`
		Invested    float64 `json:"invested"`
		Realized    float64 `json:"realized"`
		LastChange  string  `json:"last_change"`
	} `json:"replay_expected"`
	DailyPrices []struct {
		Ticker    string  `json:"ticker"`
		Price     float64 `json:"price"`
		Timestamp string  `json:"timestamp"`
	} `json:"daily_prices"`
	Reconstruct      map[string][]fxPoint `json:"reconstruct_expected"`
	FirstSnapshot    map[string]string    `json:"first_snapshot_ts"`
	ReconstructUntil map[string][]fxPoint `json:"reconstruct_until_expected"`
	ReconstructCrypt []fxPoint            `json:"reconstruct_crypto_4"`
	PriceDays        []string             `json:"price_days"`
	ValueHistory4    []fxPoint            `json:"value_history_4"`
	Risk4            Risk                 `json:"analytics_4_risk"`
	Totals4          Totals               `json:"analytics_4_totals"`
	Correlation4     []Correlation        `json:"correlation_4"`
	Realized4        map[string]struct {
		Realized   float64 `json:"realized"`
		Closed     bool    `json:"closed"`
		AssetType  string  `json:"asset_type"`
		LastChange string  `json:"last_change"`
	} `json:"realized_by_ticker_4"`
}

type holdingsFixture map[string]struct {
	Holdings []struct {
		Ticker       string  `json:"ticker"`
		AssetType    string  `json:"asset_type"`
		Qty          float64 `json:"qty"`
		AvgPrice     float64 `json:"avg_price"`
		Invested     float64 `json:"invested"`
		RealizedPnL  float64 `json:"realized_pnl"`
		CurrentPrice float64 `json:"current_price"`
		Value        float64 `json:"value"`
		PnL          float64 `json:"pnl"`
		PnLPercent   float64 `json:"pnl_percent"`
		LastChange   string  `json:"last_change"`
		Efficiency   float64 `json:"efficiency"`
	} `json:"holdings"`
}

func load[T any](t *testing.T, path string) T {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func ts(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func kindOf(assetType string) string {
	switch assetType {
	case "stock", "fx", "cash":
		return assetType
	}
	return "coin"
}

// near is a 1e-6 tolerance, relative for large values.
func near(a, b float64) bool {
	d := math.Abs(a - b)
	return d <= 1e-6 || d <= 1e-9*math.Max(math.Abs(a), math.Abs(b))
}

func fixtureRows(t *testing.T, f ledgerFixture) []LogRow {
	rows := make([]LogRow, 0, len(f.PositionLog))
	for _, r := range f.PositionLog {
		rows = append(rows, LogRow{ID: r.ID, PortfolioID: strconv.Itoa(r.PortfolioID), SubjectID: r.Ticker, QtyTotal: r.QtyTotal,
			QtyDelta: r.QtyDelta, PriceUsed: r.PriceUsed, ValueDelta: r.ValueDelta, Source: r.Source, Note: r.Note, TS: ts(t, r.Timestamp)})
	}
	return rows
}

func fixtureInfo(f ledgerFixture) map[string]SubjectInfo {
	info := map[string]SubjectInfo{}
	for tk, at := range f.AssetTypes {
		info[tk] = SubjectInfo{ID: tk, Kind: kindOf(at), Symbol: tk, Status: "position", Meta: json.RawMessage(`{}`)}
	}
	return info
}

func fixturePrices(t *testing.T, f ledgerFixture) []PricePoint {
	var out []PricePoint
	for _, p := range f.DailyPrices {
		tt := ts(t, p.Timestamp)
		out = append(out, PricePoint{SubjectID: p.Ticker, Day: dayOf(tt), Price: p.Price, TS: tt})
	}
	// The legacy date set is every day price_history has a row for any
	// ticker, held or not; a mark on an unheld subject adds the day only.
	for _, d := range f.PriceDays {
		tt := ts(t, d+"T12:00:00Z")
		out = append(out, PricePoint{SubjectID: "_unheld", Day: d, Price: 1, TS: tt})
	}
	return out
}

func onlyPortfolio(groups map[Key][]LogRow, pid string) map[Key][]LogRow {
	out := map[Key][]LogRow{}
	for k, v := range groups {
		if k.PortfolioID == pid {
			out[k] = v
		}
	}
	return out
}

func TestReplayCostsAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	groups := Group(fixtureRows(t, f))
	if len(f.Replay) != len(groups) {
		t.Fatalf("fixture has %d positions, replay grouped %d", len(f.Replay), len(groups))
	}
	for _, want := range f.Replay {
		k := Key{strconv.Itoa(want.PortfolioID), want.Ticker}
		t.Run(fmt.Sprintf("p%d_%s", want.PortfolioID, want.Ticker), func(t *testing.T) {
			rows, ok := groups[k]
			if !ok {
				t.Fatal("missing position")
			}
			got := ReplayCosts(rows)
			if !near(got.Qty, want.Qty) || !near(got.Invested, want.Invested) || !near(got.Realized, want.Realized) {
				t.Fatalf("got %+v, want qty %v invested %v realized %v", got, want.Qty, want.Invested, want.Realized)
			}
			if !rows[len(rows)-1].TS.Equal(ts(t, want.LastChange)) {
				t.Fatalf("last change %s, want %s", rows[len(rows)-1].TS, want.LastChange)
			}
		})
	}
}

func TestReplayCostsTable(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	cases := []struct {
		name string
		rows []LogRow
		want Account
	}{
		{"empty", nil, Account{}},
		{"one buy", []LogRow{{QtyTotal: 10, QtyDelta: 10, PriceUsed: p(2), ValueDelta: p(20)}}, Account{10, 20, 0}},
		{"buy without value_delta uses qty times price", []LogRow{{QtyTotal: 10, QtyDelta: 10, PriceUsed: p(2)}}, Account{10, 20, 0}},
		{"add then trim at a profit", []LogRow{
			{QtyTotal: 10, QtyDelta: 10, PriceUsed: p(2), ValueDelta: p(20)},
			{QtyTotal: 20, QtyDelta: 10, PriceUsed: p(4), ValueDelta: p(40)},
			{QtyTotal: 15, QtyDelta: -5, PriceUsed: p(5), ValueDelta: p(-25)},
		}, Account{15, 45, 10}},
		{"full exit books everything", []LogRow{
			{QtyTotal: 4, QtyDelta: 4, PriceUsed: p(10), ValueDelta: p(40)},
			{QtyTotal: 0, QtyDelta: -4, PriceUsed: p(8), ValueDelta: p(-32)},
		}, Account{0, 0, -8}},
		{"sell from nothing has zero average and invested floors at zero", []LogRow{
			{QtyTotal: 0, QtyDelta: -3, PriceUsed: p(5)},
		}, Account{0, 0, 15}},
		{"null price on a trim", []LogRow{
			{QtyTotal: 2, QtyDelta: 2, PriceUsed: p(1), ValueDelta: p(2)},
			{QtyTotal: 1, QtyDelta: -1},
		}, Account{1, 1, -1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ReplayCosts(c.rows)
			if !near(got.Qty, c.want.Qty) || !near(got.Invested, c.want.Invested) || !near(got.Realized, c.want.Realized) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestHoldingsAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	hf := load[holdingsFixture](t, "testdata/legacy_holdings_fixture.json")
	groups := Group(fixtureRows(t, f))
	info := fixtureInfo(f)
	for pid, want := range hf {
		t.Run("portfolio_"+pid, func(t *testing.T) {
			marks := map[string]Mark{}
			lows := map[string]float64{}
			for _, h := range want.Holdings {
				marks[h.Ticker] = Mark{Price: h.CurrentPrice}
				// The cycle low is the minimum of the full stored series, which
				// the fixture does not carry; invert the efficiency to recover
				// it where efficiency was not clamped to zero.
				if h.Efficiency > 0 {
					lows[h.Ticker] = h.AvgPrice / (2 - h.Efficiency/100)
				}
			}
			got := BuildHoldings(onlyPortfolio(groups, pid), info, marks, lows, nil)
			if len(got) != len(want.Holdings) {
				t.Fatalf("got %d holdings, want %d", len(got), len(want.Holdings))
			}
			for i, w := range want.Holdings {
				g := got[i]
				if g.Ticker != w.Ticker || g.AssetType != w.AssetType {
					t.Fatalf("row %d: got %s/%s, want %s/%s (order is by value)", i, g.Ticker, g.AssetType, w.Ticker, w.AssetType)
				}
				for _, c := range []struct {
					name      string
					got, want float64
				}{{"qty", g.Qty, w.Qty}, {"avg_price", g.AvgPrice, w.AvgPrice}, {"invested", g.Invested, w.Invested},
					{"realized", g.RealizedPnL, w.RealizedPnL}, {"value", g.Value, w.Value}, {"pnl", g.PnL, w.PnL},
					{"pnl_percent", g.PnLPercent, w.PnLPercent}} {
					if !near(c.got, c.want) {
						t.Errorf("%s %s: got %v, want %v", w.Ticker, c.name, c.got, c.want)
					}
				}
				if w.Efficiency > 0 && !near(g.Efficiency, w.Efficiency) {
					t.Errorf("%s efficiency: got %v, want %v", w.Ticker, g.Efficiency, w.Efficiency)
				}
				if !g.LastChange.Equal(ts(t, w.LastChange)) {
					t.Errorf("%s last_change: got %s, want %s", w.Ticker, g.LastChange, w.LastChange)
				}
			}
		})
	}
}

func TestEfficiencyClampsAtZero(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	groups := map[Key][]LogRow{{"p", "X"}: {{QtyTotal: 1, QtyDelta: 1, PriceUsed: p(10), ValueDelta: p(10)}}}
	info := map[string]SubjectInfo{"X": {ID: "X", Kind: "coin", Symbol: "X"}}
	got := BuildHoldings(groups, info, map[string]Mark{"X": {Price: 5}}, map[string]float64{"X": 2}, nil)
	if got[0].Efficiency != 0 {
		t.Fatalf("avg 10 against a low of 2 is far past 100%% above: %v", got[0].Efficiency)
	}
	got = BuildHoldings(groups, info, map[string]Mark{"X": {Price: 5}}, nil, nil)
	// No stored series: the cycle low is 80% of the current price.
	if want := 100 - (10-4.0)/4.0*100; !near(got[0].Efficiency, math.Max(0, want)) {
		t.Fatalf("efficiency without a series: %v", got[0].Efficiency)
	}
}

func TestParseNum(t *testing.T) {
	for in, want := range map[string]float64{"$25.00": 25, "8x from entry": 8, "": 0, "n/a": 0, "1,250.5": 1250.5} {
		if got := ParseNum(in); got != want {
			t.Errorf("ParseNum(%q) = %v, want %v", in, got, want)
		}
	}
}

func comparePoints(t *testing.T, got []Point, want []fxPoint) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d points, want %d", len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Date != w.Date && !(len(w.Date) > 10 && mustParse(w.Date).Equal(mustParse(g.Date))) {
			t.Fatalf("point %d: date %s, want %s", i, g.Date, w.Date)
		}
		if !near(g.Invested, w.Invested) || !near(g.Value, w.Value) {
			t.Fatalf("point %d (%s): got invested %v value %v, want %v %v", i, w.Date, g.Invested, g.Value, w.Invested, w.Value)
		}
		if w.PnL != 0 && !near(g.PnL, w.PnL) {
			t.Fatalf("point %d pnl %v want %v", i, g.PnL, w.PnL)
		}
		if w.PnLPercent != 0 && !near(g.PnLPercent, w.PnLPercent) {
			t.Fatalf("point %d pnlPercent %v want %v", i, g.PnLPercent, w.PnLPercent)
		}
	}
}

func mustParse(s string) time.Time {
	v, _ := time.Parse(time.RFC3339, s)
	return v
}

func TestReconstructDailyAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	groups := Group(fixtureRows(t, f))
	info := fixtureInfo(f)
	px := fixturePrices(t, f)
	for pid, want := range f.Reconstruct {
		t.Run("full_"+pid, func(t *testing.T) {
			comparePoints(t, ReconstructDaily(onlyPortfolio(groups, pid), info, px, "", ""), want)
		})
	}
	for pid, want := range f.ReconstructUntil {
		t.Run("until_first_snapshot_"+pid, func(t *testing.T) {
			comparePoints(t, ReconstructDaily(onlyPortfolio(groups, pid), info, px, f.FirstSnapshot[pid], "ALL"), want)
		})
	}
	t.Run("crypto_only_4", func(t *testing.T) {
		comparePoints(t, ReconstructDaily(onlyPortfolio(groups, "4"), info, px, "", "crypto"), f.ReconstructCrypt)
	})
	t.Run("no_events", func(t *testing.T) {
		if got := ReconstructDaily(nil, info, px, "", ""); len(got) != 0 {
			t.Fatalf("empty log must give an empty series, got %d", len(got))
		}
	})
}

func TestMergeHistoryAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	groups := onlyPortfolio(Group(fixtureRows(t, f)), "4")
	info := fixtureInfo(f)
	rec := ReconstructDaily(groups, info, fixturePrices(t, f), f.FirstSnapshot["4"], "")
	var snaps []SnapshotRow
	if len(rec) != len(f.ReconstructUntil["4"]) {
		t.Fatalf("reconstruction before the first snapshot: %d points, want %d", len(rec), len(f.ReconstructUntil["4"]))
	}
	for _, p := range f.ValueHistory4[len(rec):] {
		snaps = append(snaps, SnapshotRow{Value: p.Value, Invested: p.Invested, TS: ts(t, p.Date)})
	}
	comparePoints(t, MergeHistory(rec, snaps, "ALL"), f.ValueHistory4)
	if got := MergeHistory(rec, snaps, "crypto"); len(got) != len(rec) {
		t.Fatal("a class filter returns the reconstruction alone; snapshots are whole portfolio")
	}
}

func TestAnalyticsAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	hf := load[holdingsFixture](t, "testdata/legacy_holdings_fixture.json")
	var hs []Holding
	for _, h := range hf["4"].Holdings {
		hs = append(hs, Holding{SubjectID: h.Ticker, Ticker: h.Ticker, AssetType: h.AssetType, Qty: h.Qty, AvgPrice: h.AvgPrice,
			Invested: h.Invested, RealizedPnL: h.RealizedPnL, CurrentPrice: h.CurrentPrice, Value: h.Value, PnL: h.PnL,
			PnLPercent: h.PnLPercent, Efficiency: h.Efficiency, PotentialValue: h.Value})
	}
	var realized []RealizedRow
	for tk, r := range f.Realized4 {
		realized = append(realized, RealizedRow{SubjectID: tk, Ticker: tk, Realized: r.Realized, Closed: r.Closed, AssetType: r.AssetType})
	}
	history := make([]Point, len(f.ValueHistory4))
	for i, p := range f.ValueHistory4 {
		history[i] = point(p.Date, p.Invested, p.Value)
	}
	series := map[string]map[string]float64{}
	for _, p := range f.DailyPrices {
		if series[p.Ticker] == nil {
			series[p.Ticker] = map[string]float64{}
		}
		series[p.Ticker][p.Timestamp[:10]] = p.Price
	}
	got := BuildAnalytics(hs, realized, history, series, "ALL")
	w := f.Totals4
	for _, c := range []struct {
		name      string
		got, want float64
	}{{"value", got.Totals.Value, w.Value}, {"invested", got.Totals.Invested, w.Invested},
		{"unrealized", got.Totals.UnrealizedPnL, w.UnrealizedPnL}, {"realized", got.Totals.RealizedPnL, w.RealizedPnL},
		{"pnl_percent", got.Totals.PnLPercent, w.PnLPercent},
		{"concentration", got.Risk.Concentration, f.Risk4.Concentration}, {"sharpe", got.Risk.Sharpe, f.Risk4.Sharpe},
		{"volatility", got.Risk.Volatility, f.Risk4.Volatility}, {"avg_efficiency", got.Risk.AvgEfficiency, f.Risk4.AvgEfficiency}} {
		if !near(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
	if got.Risk.DiversificationScore != f.Risk4.DiversificationScore {
		t.Errorf("diversification: got %d, want %d", got.Risk.DiversificationScore, f.Risk4.DiversificationScore)
	}
	if len(got.Correlation) != len(f.Correlation4) {
		t.Fatalf("correlation cells: got %d, want %d", len(got.Correlation), len(f.Correlation4))
	}
	for i, c := range f.Correlation4 {
		g := got.Correlation[i]
		if g.Ticker1 != c.Ticker1 || g.Ticker2 != c.Ticker2 || !near(g.Correlation, c.Correlation) {
			t.Errorf("cell %d: got %+v, want %+v", i, g, c)
		}
	}
	var closed []string
	for _, c := range got.ClosedPositions {
		closed = append(closed, c.Ticker)
	}
	sort.Strings(closed)
	if fmt.Sprint(closed) != "[NVO SOFI USELESS]" {
		t.Errorf("closed positions: %v", closed)
	}
	if got.Best == nil || got.Best.Ticker != "ARB" || got.Worst.Ticker != "NGN" {
		t.Errorf("best/worst: %+v %+v", got.Best, got.Worst)
	}
}

func TestRealizedByTickerAgainstLegacy(t *testing.T) {
	t.Skip("needs a ledger exported from a real portfolio, left out of this repository")
	f := load[ledgerFixture](t, "testdata/legacy_ledger_fixture.json")
	groups := onlyPortfolio(Group(fixtureRows(t, f)), "4")
	got := RealizedByTicker(groups, fixtureInfo(f))
	if len(got) != len(f.Realized4) {
		t.Fatalf("got %d rows, want %d", len(got), len(f.Realized4))
	}
	for _, g := range got {
		w, ok := f.Realized4[g.Ticker]
		if !ok || !near(g.Realized, w.Realized) || g.Closed != w.Closed || g.AssetType != w.AssetType {
			t.Errorf("%s: got %+v, want %+v", g.Ticker, g, w)
		}
	}
}

func TestPearsonAndSharpeEdges(t *testing.T) {
	if Pearson(map[string]float64{"a": 1, "b": 2}, map[string]float64{"a": 1, "b": 2}) != 0.5 {
		t.Fatal("fewer than three common dates is the legacy 0.5")
	}
	if Pearson(map[string]float64{"a": 1, "b": 1, "c": 1}, map[string]float64{"a": 1, "b": 2, "c": 3}) != 0 {
		t.Fatal("a flat series has no correlation")
	}
	if s, v := SharpeVol([]float64{100}); s != 0 || v != 0 {
		t.Fatal("one point has no returns")
	}
	if s, v := SharpeVol([]float64{0, 0, 0}); s != 0 || v != 0 {
		t.Fatal("zero values are skipped")
	}
}

func TestOwnerRules(t *testing.T) {
	for _, c := range []struct {
		owner, actor string
		want         bool
	}{{"user", "mandate", false}, {"mandate", "mandate", true}, {"user", "user", true}, {"mandate", "user", true}} {
		if CanWrite(c.owner, c.actor) != c.want {
			t.Errorf("CanWrite(%s, %s) != %v", c.owner, c.actor, c.want)
		}
	}
}

func TestNormaliseSpecAndChain(t *testing.T) {
	cases := []struct {
		spec               SubjectSpec
		kind, chain, ident string
		wantErr            bool
	}{
		{SubjectSpec{AssetType: "crypto", Identifier: "pumpCmXqMfrsAkQ5r49WcJnRayYRqmXz6ae8H7H9Dfn"}, "token", "solana", "pumpCmXqMfrsAkQ5r49WcJnRayYRqmXz6ae8H7H9Dfn", false},
		{SubjectSpec{AssetType: "crypto", Identifier: "0x912CE59144191C1204E64559FE8253a0e49E6548"}, "token", "evm", "0x912CE59144191C1204E64559FE8253a0e49E6548", false},
		{SubjectSpec{AssetType: "crypto", Identifier: "ARB"}, "coin", "", "", false},
		{SubjectSpec{AssetType: "crypto", Identifier: "ARB", CoinGeckoID: "arbitrum"}, "coin", "", "arbitrum", false},
		{SubjectSpec{AssetType: "coin", Identifier: "SOL"}, "coin", "", "", false},
		{SubjectSpec{AssetType: "stock", Identifier: "nvda "}, "stock", "", "NVDA", false},
		{SubjectSpec{AssetType: "fx", Identifier: "ngn"}, "fx", "", "NGN", false},
		{SubjectSpec{AssetType: "bond", Identifier: "X"}, "", "", "", true},
		{SubjectSpec{AssetType: "stock", Identifier: " "}, "", "", "", true},
	}
	for _, c := range cases {
		k, ch, id, err := NormaliseSpec(c.spec)
		if (err != nil) != c.wantErr || k != c.kind || ch != c.chain || id != c.ident {
			t.Errorf("%+v: got %s %s %s %v", c.spec, k, ch, id, err)
		}
	}
}

func TestFXOverrideCheck(t *testing.T) {
	v := 1400.0
	if err := FXOverrideCheck(SubjectInfo{Kind: "fx", Symbol: "NGN"}, &v); err == nil {
		t.Fatal("1400 for NGN is the spoken rate and must be refused")
	}
	small := 1 / 1400.0
	if err := FXOverrideCheck(SubjectInfo{Kind: "fx", Symbol: "NGN"}, &small); err != nil {
		t.Fatal(err)
	}
	if err := FXOverrideCheck(SubjectInfo{Kind: "stock", Symbol: "NVDA"}, &v); err != nil {
		t.Fatal("a stock may cost more than 50")
	}
}

func TestDueToday(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 10, 9, h, m, 0, 0, time.UTC) }
	if DueToday(at(20, 59), FactsHour, FactsMinute, "") {
		t.Fatal("before the slot")
	}
	if !DueToday(at(21, 0), FactsHour, FactsMinute, "2026-10-08") {
		t.Fatal("at the slot, last ran yesterday")
	}
	if DueToday(at(23, 0), FactsHour, FactsMinute, "2026-10-09") {
		t.Fatal("already ran today")
	}
	if !DueToday(at(21, 31), MonitorHour, MonitorMinute, "") {
		t.Fatal("a late start still runs today's pass")
	}
}
