package portfolio

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"
)

// The per asset history (by=asset): each day's rows add up to the day's
// total, a closed position drops out on its exit day, a day with no mark
// carries the last one and says which day it was, and the snapshot era keeps
// its stored total with the gap named. Every subject is a placeholder.

func tsOn(t *testing.T, d string, hour int) time.Time {
	t.Helper()
	ts, err := time.Parse("2006-01-02", d)
	if err != nil {
		t.Fatal(err)
	}
	return ts.Add(time.Duration(hour) * time.Hour)
}

func assetBook(t *testing.T) (map[Key][]LogRow, map[string]SubjectInfo, []PricePoint) {
	t.Helper()
	info := map[string]SubjectInfo{
		"a": {ID: "a", Kind: "coin", Symbol: "[Coin A]"},
		"b": {ID: "b", Kind: "coin", Symbol: "[Coin B]"},
		"s": {ID: "s", Kind: "stock", Symbol: "[Stock C]"},
		"c": {ID: "c", Kind: "cash", Symbol: "[Cash]"},
	}
	var id int64
	row := func(sid string, at time.Time, delta, total, px float64) LogRow {
		id++
		return LogRow{ID: id, PortfolioID: "p", SubjectID: sid, QtyDelta: delta, QtyTotal: total, PriceUsed: f64(px), TS: at}
	}
	rows := []LogRow{
		row("a", tsOn(t, "2026-01-01", 9), 10, 10, 1),
		row("b", tsOn(t, "2026-01-01", 9), 5, 5, 2),
		row("c", tsOn(t, "2026-01-01", 9), 100, 100, 1),
		row("b", tsOn(t, "2026-01-02", 12), -5, 0, 3),
		row("s", tsOn(t, "2026-01-03", 10), 2, 2, 50),
	}
	mark := func(sid, d string, px float64) PricePoint {
		return PricePoint{SubjectID: sid, Day: d, Price: px, TS: tsOn(t, d, 20)}
	}
	prices := []PricePoint{
		mark("a", "2026-01-01", 1), mark("a", "2026-01-02", 2), mark("a", "2026-01-04", 3),
		mark("b", "2026-01-01", 2), mark("b", "2026-01-02", 3), mark("b", "2026-01-03", 4),
	}
	return Group(rows), info, prices
}

func assetsOf(p Point) map[string]AssetDay {
	out := map[string]AssetDay{}
	for _, a := range p.Assets {
		out[a.Ticker] = a
	}
	return out
}

func sumsMatch(t *testing.T, p Point) {
	t.Helper()
	var v, inv float64
	for _, a := range p.Assets {
		v += a.Value
		inv += a.Invested
	}
	if p.Unlogged != nil {
		v += p.Unlogged.Value
		inv += p.Unlogged.Invested
	}
	if math.Abs(v-p.Value) > 1e-6 || math.Abs(inv-p.Invested) > 1e-6 {
		t.Fatalf("%s: rows add to %.4f worth and %.4f in, the point says %.4f and %.4f", p.Date, v, inv, p.Value, p.Invested)
	}
}

func TestReconstructByAssetSumsToTotal(t *testing.T) {
	groups, info, prices := assetBook(t)
	got := ReconstructByAsset(groups, info, prices, "", nil)
	plain := ReconstructDaily(groups, info, prices, "", "")
	if len(got) != 4 || len(plain) != len(got) {
		t.Fatalf("days: %d by asset, %d plain, want 4", len(got), len(plain))
	}
	for i, p := range got {
		sumsMatch(t, p)
		if p.Value != plain[i].Value || p.Invested != plain[i].Invested || p.Date != plain[i].Date {
			t.Fatalf("%s: by asset %+v differs from the plain series %+v", p.Date, p, plain[i])
		}
		for j := 1; j < len(p.Assets); j++ {
			if p.Assets[j].Value > p.Assets[j-1].Value {
				t.Fatalf("%s: rows not largest first", p.Date)
			}
		}
	}

	d1 := assetsOf(got[0])
	if len(d1) != 3 || d1["[Coin A]"].Value != 10 || d1["[Coin B]"].Value != 10 || d1["[Cash]"].Value != 100 {
		t.Fatalf("day one rows %+v", got[0].Assets)
	}
	if d1["[Coin B]"].AssetClass != "crypto" || d1["[Cash]"].AssetClass != "cash" || d1["[Coin A]"].SubjectID != "a" {
		t.Fatalf("classes and ids %+v", got[0].Assets)
	}

	// [Coin B] is sold out on day two: gone from that day on, its money out.
	d2 := assetsOf(got[1])
	if _, ok := d2["[Coin B]"]; ok {
		t.Fatalf("a closed position must drop out on its exit day: %+v", got[1].Assets)
	}
	if d2["[Coin A]"].Value != 20 || d2["[Coin A]"].PricedOn != "2026-01-02" {
		t.Fatalf("day two [Coin A] %+v", d2["[Coin A]"])
	}

	// Day three: no mark for [Coin A], so day two's carries; [Stock C] has
	// never been marked and is valued at what it was bought at.
	d3 := assetsOf(got[2])
	if a := d3["[Coin A]"]; a.Price != 2 || a.PricedOn != "2026-01-02" || a.Value != 20 {
		t.Fatalf("carried price %+v", a)
	}
	if s := d3["[Stock C]"]; s.Price != 50 || s.PricedOn != "2026-01-03" || s.Value != 100 || s.Invested != 100 {
		t.Fatalf("unmarked stock %+v", s)
	}
	if c := d3["[Cash]"]; c.PricedOn != "2026-01-01" || c.Value != 100 {
		t.Fatalf("cash %+v", c)
	}
	if a := assetsOf(got[3])["[Coin A]"]; a.PricedOn != "2026-01-04" || a.Value != 30 {
		t.Fatalf("day four [Coin A] %+v", a)
	}

	crypto := ReconstructByAsset(groups, info, prices, "crypto", nil)
	for _, p := range crypto {
		sumsMatch(t, p)
		for _, a := range p.Assets {
			if a.AssetClass != "crypto" {
				t.Fatalf("crypto lens let in %+v", a)
			}
		}
	}

	if got := ReconstructByAsset(nil, info, prices, "", nil); len(got) != 0 {
		t.Fatalf("empty log gives an empty series, got %d", len(got))
	}
}

func TestReconstructByAssetSingleHolding(t *testing.T) {
	groups, info, prices := assetBook(t)
	only := map[Key][]LogRow{}
	for k, v := range groups {
		if k.SubjectID == "a" {
			only[k] = v
		}
	}
	for _, p := range ReconstructByAsset(only, info, prices, "", nil) {
		if len(p.Assets) != 1 || p.Assets[0].Ticker != "[Coin A]" {
			t.Fatalf("%s: a one holding book has one row, got %+v", p.Date, p.Assets)
		}
		sumsMatch(t, p)
	}
}

func TestMergeByAssetKeepsSnapshotTotals(t *testing.T) {
	groups, info, prices := assetBook(t)
	snaps := []SnapshotRow{
		{Value: 999, Invested: 999, TS: tsOn(t, "2026-01-03", 8)},
		{Value: 220, Invested: 210, TS: tsOn(t, "2026-01-03", 22)}, // exactly the rows
		{Value: 280, Invested: 210, TS: tsOn(t, "2026-01-04", 22)}, // 50 the log does not explain
	}
	extra := []string{"2026-01-03", "2026-01-04"}
	got := MergeByAsset(ReconstructByAsset(groups, info, prices, "", extra), snaps, "")
	if len(got) != 4 {
		t.Fatalf("points %d, want two reconstructed days and one per snapshot day", len(got))
	}
	for _, p := range got {
		sumsMatch(t, p)
	}
	if got[2].Value != 220 || got[2].Unlogged != nil || got[2].Date != "2026-01-03T22:00:00Z" {
		t.Fatalf("the last snapshot of the day, fully explained: %+v", got[2])
	}
	if u := got[3].Unlogged; u == nil || math.Abs(u.Value-50) > 1e-9 || math.Abs(u.Invested) > 1e-9 {
		t.Fatalf("gap %+v", got[3].Unlogged)
	}
	stock := ReconstructByAsset(groups, info, prices, "stock", extra)
	lens := MergeByAsset(stock, snaps, "stock")
	if len(lens) != len(stock) || lens[len(lens)-1].Value != 100 || lens[len(lens)-1].Unlogged != nil {
		t.Fatalf("a lens is the reconstruction alone (snapshots are whole book), got %+v", lens)
	}
}

func TestHistoryByAssetEndpoint(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	coin, _ := seedSubject(t, f.pool, "coin", "candidate")
	for _, c := range []struct {
		sid   string
		delta float64
		px    float64
	}{{f.sid, 4, 25}, {coin, 10, 3}, {coin, -10, 4}} {
		if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: c.sid, QtyDelta: f64(c.delta), Price: c.px, Source: "manual"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	var plain []Point
	if code := f.call(t, "GET", "/api/portfolio/history?portfolioId="+f.pid, nil, &plain); code != 200 || len(plain) == 0 {
		t.Fatalf("plain read %d, %d points", code, len(plain))
	}
	for _, p := range plain {
		if p.Assets != nil || p.Unlogged != nil {
			t.Fatalf("the plain read must not carry rows: %+v", p)
		}
	}
	var by []Point
	if code := f.call(t, "GET", "/api/portfolio/history?portfolioId="+f.pid+"&by=asset", nil, &by); code != 200 || len(by) == 0 {
		t.Fatalf("by asset read %d, %d points", code, len(by))
	}
	last := by[len(by)-1]
	sumsMatch(t, last)
	if len(last.Assets) != 1 || last.Assets[0].SubjectID != f.sid || last.Assets[0].AssetClass != "stock" {
		t.Fatalf("the sold coin must be gone and the stock left: %+v", last.Assets)
	}
	var lensed []Point
	if code := f.call(t, "GET", "/api/portfolio/history?portfolioId="+f.pid+"&by=asset&assetType=crypto", nil, &lensed); code != 200 {
		t.Fatalf("lens read %d", code)
	}
	for _, p := range lensed {
		for _, a := range p.Assets {
			if a.AssetClass != "crypto" {
				t.Fatalf("crypto lens let in %+v", a)
			}
		}
	}
	if code := f.call(t, "GET", fmt.Sprintf("/api/portfolio/history?portfolioId=%s&by=ticker", f.pid), nil, nil); code != 400 {
		t.Fatalf("unknown by %d, want 400", code)
	}
}
