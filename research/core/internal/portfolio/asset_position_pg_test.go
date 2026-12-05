package portfolio

import (
	"context"
	"math"
	"testing"
	"time"
)

// The asset page's position across two books (synthetic rows): a buy in one
// book, a buy and a partial sell in another, valued at the newest mark, with
// a daily value series that sums both books and marks the trades.
func TestAssetPositionAcrossBooks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var second string
	if err := f.pool.QueryRow(ctx, `insert into portfolios (name) values ('Second synthetic book') returning id::text`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	day := func(n int) *time.Time {
		t := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -n).Add(12 * time.Hour)
		return &t
	}
	for i, px := range []float64{2, 2.5, 3, 4} {
		if _, err := f.pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, $2, 'synthetic', $3)`, f.sid, px, *day(6 - 2*i)); err != nil {
			t.Fatal(err)
		}
	}
	q := func(v float64) *float64 { return &v }
	for _, in := range []LogInput{
		{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: q(10), Price: 2, Source: "manual", TS: day(6)},
		{PortfolioID: second, SubjectID: f.sid, QtyDelta: q(4), Price: 3, Source: "manual", TS: day(2)},
		{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: q(-5), Price: 4, Source: "manual", TS: day(0)},
	} {
		if _, err := InsertLog(ctx, f.pool, in); err != nil {
			t.Fatal(err)
		}
	}
	var p AssetPosition
	if code := f.call(t, "GET", "/api/subjects/"+f.sid+"/position", nil, &p); code != 200 {
		t.Fatalf("position %d", code)
	}
	if !p.Held || math.Abs(p.Qty-9) > 1e-9 || len(p.Books) != 2 {
		t.Fatalf("held 9 across two books: %+v", p)
	}
	// 5 left at an average of 2 (10 put in less half) and 4 at 3
	if math.Abs(p.Invested-22) > 1e-6 || math.Abs(p.Value-36) > 1e-6 || p.PnLPct == nil || math.Abs(*p.PnLPct-(14.0/22*100)) > 1e-6 {
		t.Fatalf("figures: %+v", p)
	}
	if len(p.Trades) != 3 || p.Trades[2].Side != "sell" || p.Trades[1].Book != "Second synthetic book" {
		t.Fatalf("trades: %+v", p.Trades)
	}
	if len(p.History) < 3 {
		t.Fatalf("history: %+v", p.History)
	}
	first, last := p.History[0], p.History[len(p.History)-1]
	if first.Qty != 10 || first.Value != 20 || len(first.Books) != 1 {
		t.Fatalf("first day: %+v", first)
	}
	if math.Abs(last.Qty-9) > 1e-9 || len(last.Books) != 2 || math.Abs(last.Value-36) > 1e-6 {
		t.Fatalf("last day: %+v", last)
	}
	for _, d := range p.History {
		if d.Day == day(2).Format("2006-01-02") && (math.Abs(d.Qty-14) > 1e-9 || math.Abs(d.Value-42) > 1e-6) {
			t.Fatalf("the second book's buy day sums both books: %+v", d)
		}
	}

	// an asset never held: not held, empty lists; a non id: the same
	var none AssetPosition
	other, _ := seedSubject(t, f.pool, "token", "watchlist")
	if code := f.call(t, "GET", "/api/subjects/"+other+"/position", nil, &none); code != 200 || none.Held || len(none.History) != 0 || none.Books == nil {
		t.Fatalf("not held: %d %+v", code, none)
	}
	if code := f.call(t, "GET", "/api/subjects/not-an-id/position", nil, &none); code != 200 || none.Held {
		t.Fatalf("not an id: %d %+v", code, none)
	}
}

func TestFundamentalsFromSnapshot(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	pack := `{"market": {"market_cap": {"value": 1500000000, "source": "synthetic"}, "gross_margin": {"value": 0.42},
		"forward_pe": {"value": null, "reason": "not carried"}, "target_mean_price": {"value": 9.5}, "analyst_count": {"value": 7},
		"recommendation_key": {"value": "buy"}}}`
	if _, err := f.pool.Exec(ctx, `insert into subject_facts (subject_id, fact_pack, fact_hash, trigger_hash, built_at) values ($1, $2::jsonb, 'h', 'h', now())`, f.sid, pack); err != nil {
		t.Fatal(err)
	}
	var out Fundamentals
	if code := f.call(t, "GET", "/api/subjects/"+f.sid+"/fundamentals", nil, &out); code != 200 {
		t.Fatalf("fundamentals %d", code)
	}
	got := map[string]Fundamental{}
	for _, x := range out.Figures {
		got[x.Key] = x
	}
	if got["market_cap"].Value == nil || *got["market_cap"].Value != 1.5e9 || got["market_cap"].Label != "Market cap" {
		t.Fatalf("market cap: %+v", got["market_cap"])
	}
	if got["gross_margin"].Value == nil || math.Abs(*got["gross_margin"].Value-42) > 1e-9 || got["gross_margin"].Unit != "pct" {
		t.Fatalf("a fraction reads as a percent: %+v", got["gross_margin"])
	}
	if got["forward_pe"].Value != nil || got["forward_pe"].Reason != "not carried" {
		t.Fatalf("a missing figure keeps its reason: %+v", got["forward_pe"])
	}
	if out.Consensus == nil || *out.Consensus.Mean != 9.5 || *out.Consensus.Analysts != 7 || out.Consensus.Rating != "buy" {
		t.Fatalf("consensus: %+v", out.Consensus)
	}
}
