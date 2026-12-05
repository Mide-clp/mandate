package gate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
)

// A fictional company throughout: Harbor Lantern Systems (HLSX, Nasdaq).

var gateNow = time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)

func goodFacts() *equity.Facts {
	zero := 0
	var bars []equity.DayBar
	for i := 0; i < 30; i++ {
		bars = append(bars, equity.DayBar{Day: gateNow.AddDate(0, 0, -30+i), Close: 40, Volume: 500_000})
	}
	tr := true
	return &equity.Facts{
		Ticker: "HLSX", At: gateNow, CIK: "1990001", Name: "HARBOR LANTERN SYSTEMS INC", SECExchange: "Nasdaq", Listed: true,
		Company: &equity.Company{CIK: "1990001", SIC: "3572", SICDescription: "Computer Storage Devices", EntityType: "operating",
			URL:     "https://data.sec.gov/submissions/CIK0001990001.json",
			Filings: []equity.Filing{{Form: "10-Q", Filed: "2026-08-05"}, {Form: "8-K", Filed: "2026-07-01", Items: "2.02"}}},
		Shares:       &equity.Shares{Shares: 50e6, AsOf: "2026-07-31", Source: "sec_frames CY2026Q2I", URL: "https://data.sec.gov/api/xbrl/frames/x"},
		Profile:      &equity.Profile{Symbol: "HLSX", Price: 40.5, MarketCap: 2.0e9, AverageVolume: 450_000, IsActivelyTrading: &tr, URL: "https://financialmodelingprep.com/stable/profile?symbol=HLSX"},
		History:      &equity.History{Ticker: "HLSX", InstrumentType: "EQUITY", Bars: bars},
		GoingConcern: &zero, GoingConcernURL: "https://efts.sec.gov/LATEST/search-index?q=x",
	}
}

func stockCand(f *equity.Facts) Candidate {
	return Candidate{ID: "c1", Kind: "stock", Chain: "xnas", Identifier: f.Ticker, Symbol: f.Ticker, Stock: f}
}

func TestStockSafetyCheckPassesAClearCompany(t *testing.T) {
	v := Evaluate(context.Background(), stockCand(goodFacts()), nil, Defaults)
	if !v.Passed || v.Retry || v.Market != "stocks" {
		t.Fatalf("verdict %+v", v)
	}
	for _, name := range []string{"listed_exchange", "instrument_type", "stock_market_cap", "price_floor", "dollar_volume", "reverse_split", "blocklist"} {
		if r, ok := v.Hard[name]; !ok || !r.Pass {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	if _, ok := v.Soft["website_and_social"]; ok {
		t.Fatal("the crypto website check ran on a stock")
	}
	if len(v.Soft) != 2 || !v.Soft["going_concern"].Pass || !v.Soft["filing_current"].Pass {
		t.Fatalf("soft %+v", v.Soft)
	}
	// both market cap readings are named, and the lower one decides
	if r := v.Hard["stock_market_cap"]; r.Value != 2.0e9 || !strings.Contains(r.Claim, "SEC shares outstanding") {
		t.Fatalf("market cap %+v", r)
	}
}

func TestStockSafetyCheckRefusals(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(f *equity.Facts)
		check string
	}{
		{"an ETF", func(f *equity.Facts) { f.Fund = &equity.Fund{CIK: "1990900", SeriesID: "S000099001"} }, "instrument_type"},
		{"a SPAC", func(f *equity.Facts) { f.Company.SIC = "6770" }, "instrument_type"},
		{"a warrant", func(f *equity.Facts) { f.Ticker = "HLSX-WT" }, "instrument_type"},
		{"OTC", func(f *equity.Facts) { f.SECExchange = "OTC" }, "listed_exchange"},
		{"small", func(f *equity.Facts) { f.Shares.Shares = 5e6; f.Profile.MarketCap = 2.1e8 }, "stock_market_cap"},
		{"cheap", func(f *equity.Facts) { f.Profile.Price = 4.2 }, "price_floor"},
		{"thin", func(f *equity.Facts) {
			for i := range f.History.Bars {
				f.History.Bars[i].Volume = 50_000
			}
		}, "dollar_volume"},
		{"reverse split", func(f *equity.Facts) {
			f.History.Splits = []equity.Split{{Day: gateNow.AddDate(0, -4, 0), Numerator: 1, Denominator: 10}}
		}, "reverse_split"},
	}
	for _, c := range cases {
		f := goodFacts()
		c.edit(f)
		v := Evaluate(context.Background(), stockCand(f), nil, Defaults)
		if v.Passed || v.Retry {
			t.Fatalf("%s passed: %+v", c.name, v)
		}
		if r := v.Hard[c.check]; r.Pass || r.Skipped {
			t.Fatalf("%s: %s did not fail: %+v", c.name, c.check, r)
		}
	}
}

// No gate passes on Yahoo alone: without FMP the price and dollar volume
// are retried, never passed; a failing Yahoo reading may still keep a
// stock out.
func TestStockSafetyCheckNeverPassesOnYahooAlone(t *testing.T) {
	f := goodFacts()
	f.Profile, f.ProfileErr = nil, equity.ErrNoFMP.Error()
	v := Evaluate(context.Background(), stockCand(f), nil, Defaults)
	if v.Passed || !v.Retry {
		t.Fatalf("passed or dropped without FMP: %+v", v)
	}
	if r := v.Hard["price_floor"]; !r.Retry {
		t.Fatalf("price floor %+v", r)
	}
	// the SEC based market cap stands without FMP
	if r := v.Hard["stock_market_cap"]; !r.Pass {
		t.Fatalf("market cap %+v", r)
	}
	f.History.Bars[len(f.History.Bars)-1].Close = 3
	v = Evaluate(context.Background(), stockCand(f), nil, Defaults)
	if v.Passed || v.Retry || v.Hard["price_floor"].Pass || v.Hard["price_floor"].Skipped {
		t.Fatalf("a $3 Yahoo close did not fail: %+v", v.Hard["price_floor"])
	}
}

// One soft flag alone does not drop a company (the stock soft share is
// 0.5); both do.
func TestStockSoftShare(t *testing.T) {
	f := goodFacts()
	hits := 2
	f.GoingConcern = &hits
	v := Evaluate(context.Background(), stockCand(f), nil, Defaults)
	if !v.Passed || v.Soft["going_concern"].Pass {
		t.Fatalf("one flag dropped it: %+v", v)
	}
	f.Company.Filings = []equity.Filing{{Form: "10-K", Filed: "2025-03-01"}}
	v = Evaluate(context.Background(), stockCand(f), nil, Defaults)
	if v.Passed {
		t.Fatalf("two flags passed: %+v", v)
	}
	if Rejudge(v, "HLSX", Defaults) != v.Passed {
		t.Fatal("rejudge disagrees with the verdict")
	}
}

func TestStockThresholdsValidateAndVersion(t *testing.T) {
	if Defaults.Version != "2026.10.2" || Defaults.MinStockMarketCapUSD != 300e6 || Defaults.MinStockPriceUSD != 5 || Defaults.MinStockDollarVolumeUSD != 5e6 {
		t.Fatalf("defaults %+v", Defaults)
	}
	bad := Defaults
	bad.MinStockPriceUSD = -1
	if bad.Validate() == nil {
		t.Fatal("a negative stock floor validated")
	}
}

// A stock that passes keeps the subject a watchlist already made for its
// ticker (one row per stock whatever its exchange), and a new one gets the
// listing's MIC in upper case, as the stock identity keeps it.
func TestRecordStockReusesTickerSubject(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	var resolved []string
	prev := ResolveStock
	ResolveStock = func(_ *pgxpool.Pool, sid string) { resolved = append(resolved, sid) }
	t.Cleanup(func() { ResolveStock = prev })
	clean := func() {
		_, _ = pool.Exec(ctx, `delete from evidence where subject_id in (select id from subjects where kind = 'stock' and identifier in ('HLSX', 'QBFC'))`)
		_, _ = pool.Exec(ctx, `delete from runs where subject_id in (select id from subjects where kind = 'stock' and identifier in ('HLSX', 'QBFC'))`)
		_, _ = pool.Exec(ctx, `delete from candidates where kind = 'stock' and identifier in ('HLSX', 'QBFC')`)
		_, _ = pool.Exec(ctx, `delete from jobs where kind = 'gate' and subject->>'identifier' in ('HLSX', 'QBFC')`)
		_, _ = pool.Exec(ctx, `delete from subjects where kind = 'stock' and identifier in ('HLSX', 'QBFC')`)
	}
	clean()
	t.Cleanup(clean)
	// another package's test may have left its own HLSX row (a list holds it): that is the stock's one subject
	var existing string
	if err := pool.QueryRow(ctx, `select id::text from subjects where kind = 'stock' and upper(identifier) = 'HLSX' order by created_at limit 1`).Scan(&existing); err != nil {
		if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('stock', 'XNAS', 'HLSX', 'Harbor Lantern Systems', 'watchlist')
			returning id::text`).Scan(&existing); err != nil {
			t.Fatal(err)
		}
	}
	for _, tk := range []string{"HLSX", "QBFC"} {
		var id string
		if err := pool.QueryRow(ctx, `insert into candidates (chain, identifier, name, feed, kind, status, gating_since)
			values ('xnas', $1, $1, 'theme', 'stock', 'gating', now()) returning id::text`, tk).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f := goodFacts()
		f.Ticker = tk
		c := Candidate{ID: id, Kind: "stock", Chain: "xnas", Identifier: tk, Name: tk, Feeds: []string{"theme"}, Stock: f}
		v := Evaluate(ctx, c, nil, Defaults)
		if _, err := Record(ctx, pool, c, v, Defaults); err != nil {
			t.Fatal(err)
		}
		var sid, chain, status string
		if err := pool.QueryRow(ctx, `select c.subject_id::text, coalesce(s.chain, ''), c.status from candidates c join subjects s on s.id = c.subject_id where c.id = $1`, id).Scan(&sid, &chain, &status); err != nil {
			t.Fatal(err)
		}
		if status != "gated" || chain != "XNAS" {
			t.Fatalf("%s: status %s chain %s", tk, status, chain)
		}
		if tk == "HLSX" && sid != existing {
			t.Fatalf("HLSX got a second subject %s, not %s", sid, existing)
		}
		var n int
		_ = pool.QueryRow(ctx, `select count(*) from evidence where subject_id = $1`, sid).Scan(&n)
		if n < 8 {
			t.Fatalf("%s: %d evidence rows, want one per check", tk, n)
		}
	}
	var stocks int
	_ = pool.QueryRow(ctx, `select count(*) from subjects where kind = 'stock' and identifier = 'HLSX'`).Scan(&stocks)
	if stocks != 1 {
		t.Fatalf("%d HLSX subjects", stocks)
	}
	if len(resolved) != 2 {
		t.Fatalf("identity resolutions asked for %v, want both stocks", resolved)
	}
}
