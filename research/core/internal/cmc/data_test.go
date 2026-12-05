package cmc

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, files map[string]string) (*Client, *recorded, *memGuard) {
	t.Helper()
	return newClient(t, func(w http.ResponseWriter, r *http.Request) {
		name, ok := files[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			w.Write(fixture(t, "refused.json"))
			return
		}
		w.Write(fixture(t, name))
	})
}

func f(p *float64) float64 {
	if p == nil {
		return -1
	}
	return *p
}

// The full latest quote keeps every field the research context reads,
// adjusted volumes only, and an unverified supply (reported as 0) as
// unknown with the reason; the prices it read fill Quotes' cache.
func TestQuotesDetailParses(t *testing.T) {
	c, rec, g := serve(t, map[string]string{"/v3/cryptocurrency/quotes/latest": "quotes_full.json"})
	qs, err := c.QuotesDetail(context.Background(), Essential, []int{102, 101, 101})
	if err != nil {
		t.Fatal(err)
	}
	a := qs[101]
	if f(a.Price) != 0.0042 || f(a.CirculatingSupply) != 6e8 || f(a.UnlockedCirculatingSupply) != 5.5e8 || f(a.UnlockedMarketCap) != 2310000 ||
		f(a.FullyDilutedMarketCap) != 4.2e6 || f(a.MarketCapDominance) != 0.0001 || f(a.PercentChange90d) != -31.25 ||
		f(a.Volume24h) != 125000 || f(a.Volume7d) != 910000 || f(a.Volume30d) != 3.6e6 || f(a.CexVolume24h) != 100000 ||
		f(a.DexVolume24h) != 25000 || f(a.TVLRatio) != 0.42 || a.NumMarketPairs == nil || *a.NumMarketPairs != 212 ||
		a.CMCRank == nil || *a.CMCRank != 88 || a.SupplyNote != "" || a.QuotedAt == nil {
		t.Fatalf("coin a: %+v", a)
	}
	b := qs[102]
	if b.CirculatingSupply != nil || b.TotalSupply != nil || b.MarketCap != nil || b.UnlockedCirculatingSupply != nil ||
		b.FullyDilutedMarketCap != nil || !strings.Contains(b.SupplyNote, "not verified") || b.PercentChange90d != nil {
		t.Fatalf("an unverified supply must be unknown with a reason: %+v", b)
	}
	if rec.n() != 1 || g.used != 1 || len(g.settled) != 1 || g.settled[0] != 1 {
		t.Fatalf("one call of 1 credit: calls %d used %d settled %v", rec.n(), g.used, g.settled)
	}
	if got := rec.calls[0].URL.Query().Get("id"); got != "101,102" {
		t.Fatalf("ids asked: %q", got)
	}
	// the price loop reuses what the daily pass read
	if _, err := c.Quotes(context.Background(), Optional, []int{101, 102}); err != nil || rec.n() != 1 {
		t.Fatalf("cached: %v, calls %d", err, rec.n())
	}
}

// The profile: the description cut at a word to 600 characters, tags with
// their names and groups, urls by kind (empty kinds dropped), contracts on
// every chain without repeats, dates, the notice, the self reported fields.
func TestInfoParses(t *testing.T) {
	c, _, g := serve(t, map[string]string{"/v2/cryptocurrency/info": "info.json"})
	got, err := c.Info(context.Background(), Optional, []int{101, 102})
	if err != nil {
		t.Fatal(err)
	}
	a := got[101]
	if n := len([]rune(a.Description)); n > DescriptionMax || n < 500 || !strings.HasSuffix(a.Description, "…") || strings.Contains(a.Description, "  ") {
		t.Fatalf("description %d: %q", n, a.Description)
	}
	if len(a.Tags) != 3 || a.Tags[1] != (Tag{Slug: "layer-2", Name: "Layer 2", Group: "CATEGORY"}) {
		t.Fatalf("tags: %+v", a.Tags)
	}
	if len(a.URLs["website"]) != 2 || len(a.URLs["source_code"]) != 1 || a.URLs["reddit"] != nil {
		t.Fatalf("urls: %+v", a.URLs)
	}
	if len(a.Contracts) != 2 || a.Contracts[0].Chain != "ethereum" || a.Contracts[1].Chain != "arbitrum" {
		t.Fatalf("contracts: %+v", a.Contracts)
	}
	if a.DateLaunched == nil || a.DateLaunched.Format("2006-01-02") != "2021-02-15" || a.Notice == "" || a.Category != "token" {
		t.Fatalf("dates and notice: %+v", a)
	}
	b := got[102]
	if b.Description != "" || len(b.Tags) != 0 || b.DateLaunched != nil || f(b.SelfReportedCirculatingSupply) != 5e6 ||
		b.InfiniteSupply == nil || !*b.InfiniteSupply || len(b.Contracts) != 0 {
		t.Fatalf("coin b: %+v", b)
	}
	if links := FirstLinks(a.URLs); len(links) != 5 || links[0].URL != "https://coin-a.example.com/" || links[2].Kind != "source_code" {
		t.Fatalf("one link per kind: %+v", links)
	}
	if g.used != 1 {
		t.Fatalf("credits %d", g.used)
	}
}

// A year of history: one point a UTC day (the first), none without a price,
// an unverified market cap unknown, and the credits settled from the
// answer (4 for a year).
func TestQuotesHistoricalParses(t *testing.T) {
	c, rec, g := serve(t, map[string]string{"/v3/cryptocurrency/quotes/historical": "historical.json"})
	end := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	pts, err := c.QuotesHistorical(context.Background(), Optional, 101, end.AddDate(0, 0, -BackfillDays), end)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 2 || pts[0].Day.Format("2006-01-02") != "2026-10-18" || f(pts[0].Price) != 0.0045 || f(pts[1].Price) != 0.0044 {
		t.Fatalf("points: %+v", pts)
	}
	if pts[1].MarketCap != nil || pts[1].CirculatingSupply != nil || pts[1].SupplyNote == "" || f(pts[0].CirculatingSupply) != 6e8 {
		t.Fatalf("unverified supply: %+v", pts[1])
	}
	q := rec.calls[0].URL.Query()
	if q.Get("interval") != "daily" || q.Get("id") != "101" || q.Get("count") != "366" {
		t.Fatalf("asked: %v", q)
	}
	if BackfillCost != 4 || g.used != 4 || g.settled[0] != 4 {
		t.Fatalf("credits: cost %d used %d", BackfillCost, g.used)
	}
}

// The regime: global metrics (USD block preferred) and CoinMarketCap's
// fear and greed.
func TestRegimeParses(t *testing.T) {
	c, _, g := serve(t, map[string]string{"/v1/global-metrics/quotes/latest": "global.json", "/v3/fear-and-greed/latest": "fear_greed.json"})
	gl, err := c.GlobalLatest(context.Background(), Optional)
	if err != nil {
		t.Fatal(err)
	}
	if f(gl.BTCDominance) != 58.21 || f(gl.ETHDominance) != 12.4 || f(gl.TotalMarketCap) != 3.5e12 || f(gl.StablecoinMarketCap) != 2.51e11 ||
		f(gl.DefiMarketCap) != 1.015e11 || f(gl.DerivativesVolume24h) != 9.1e11 {
		t.Fatalf("global: %+v", gl)
	}
	fg, err := c.FearGreedLatest(context.Background(), Optional)
	if err != nil || fg.Value != 38 || fg.Label != "Fear" || fg.At == nil {
		t.Fatalf("fear and greed: %+v %v", fg, err)
	}
	if g.used != 2 {
		t.Fatalf("credits %d", g.used)
	}
}

// Categories (a row with no id is dropped, the credits settle at what the
// answer says) and price performance.
func TestCategoriesAndPerformanceParse(t *testing.T) {
	c, _, g := serve(t, map[string]string{"/v1/cryptocurrency/categories": "categories.json",
		"/v2/cryptocurrency/price-performance-stats/latest": "perf.json"})
	cats, err := c.Categories(context.Background(), Optional, 0)
	if err != nil || len(cats) != 2 || cats[1].Name != "Layer 2" || f(cats[1].MarketCap) != 3e10 || f(cats[0].MarketCapChange) != -2.5 {
		t.Fatalf("categories: %+v %v", cats, err)
	}
	if g.used != 3 || g.settled[0] != 3 {
		t.Fatalf("categories settle at the answer's 3: used %d", g.used)
	}
	perf, err := c.PricePerformance(context.Background(), Optional, 101, "")
	if err != nil || len(perf) != 2 || perf[1].Period != "all_time" || f(perf[1].High) != 0.09 || f(perf[0].PercentChange) != -30 {
		t.Fatalf("performance: %+v %v", perf, err)
	}
}

// Credits settle from status.credit_count, a refused call costs nothing,
// and each answered call is counted under its job.
func TestCreditsSettleAndJobs(t *testing.T) {
	c, _, g := serve(t, map[string]string{"/v1/cryptocurrency/categories": "categories.json"})
	jobs := map[string]int{}
	c.Spent = func(_ context.Context, job string, n int) { jobs[job] += n }
	if _, err := c.Categories(WithJob(context.Background(), JobCategories), Optional, 0); err != nil {
		t.Fatal(err)
	}
	_, err := c.FearGreedLatest(context.Background(), Optional)
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusForbidden || ae.Code != 1006 {
		t.Fatalf("refused: %v", err)
	}
	if g.used != 3 || g.settled[1] != 0 {
		t.Fatalf("a refused call costs nothing: used %d settled %v", g.used, g.settled)
	}
	if jobs[JobCategories] != 3 || len(jobs) != 1 {
		t.Fatalf("jobs: %v", jobs)
	}
	if jobName(context.Background(), "/v3/cryptocurrency/quotes/latest") != JobPrices || jobName(context.Background(), "/v1/dex/token/price") != JobDex {
		t.Fatal("default jobs")
	}
}

// The guard classes for the new calls: daily quotes are Essential and may
// use the reserve; everything else is Optional and stops at 300.
func TestGuardClassesForContext(t *testing.T) {
	u := Usage{Today: DailyCeiling - DailyReserve, MonthLimit: MonthlyCredits}
	if ok, _ := Allow(u, Optional, 1); ok {
		t.Fatal("an Optional call past 300")
	}
	if ok, _ := Allow(u, Essential, 2); !ok {
		t.Fatal("the daily quotes may use the reserve")
	}
	u.Today = DailyCeiling - 1
	if ok, _ := Allow(u, Essential, 2); ok {
		t.Fatal("past the ceiling")
	}
	c, _, g := serve(t, map[string]string{"/v2/cryptocurrency/info": "info.json"})
	g.used = DailyCeiling - DailyReserve
	if _, err := c.Info(context.Background(), Optional, []int{101}); !isBudget(err) {
		t.Fatalf("profiles are Optional: %v", err)
	}
}

// The probe's verdicts: answered, refused as not on the plan, and anything
// else not known; no key or a refused guard records nothing.
func TestVerdict(t *testing.T) {
	if a, s, _, _, ok := Verdict(nil); !ok || a == nil || !*a || s != 200 {
		t.Fatal("answered")
	}
	if a, s, c, d, ok := Verdict(&APIError{Path: "/x", Status: 403, Code: 1006}); !ok || a == nil || *a || s != 403 || c != 1006 || !strings.Contains(d, "costs nothing") {
		t.Fatal("refused")
	}
	if a, _, _, _, ok := Verdict(&APIError{Path: "/x", Status: 429, Code: 1008}); !ok || a != nil {
		t.Fatal("a minute limit is not a verdict")
	}
	if _, _, _, _, ok := Verdict(ErrOff); ok {
		t.Fatal("no key")
	}
	if _, _, _, _, ok := Verdict(&BudgetError{Why: "x"}); ok {
		t.Fatal("guard refused")
	}
}

// The cadence: the daily snapshot is due once per 00:30 UTC.
func TestDailyCadence(t *testing.T) {
	at := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	if got := DailySlot(at("2026-10-21T00:10:00Z")); !got.Equal(at("2026-10-20T00:30:00Z")) {
		t.Fatalf("before 00:30: %v", got)
	}
	if got := DailySlot(at("2026-10-21T00:30:00Z")); !got.Equal(at("2026-10-21T00:30:00Z")) {
		t.Fatalf("at 00:30: %v", got)
	}
	last := at("2026-10-21T00:31:00Z")
	if DailyDue(at("2026-10-21T13:00:00Z"), &last) {
		t.Fatal("due twice in a day")
	}
	if !DailyDue(at("2026-10-22T00:35:00Z"), &last) || !DailyDue(at("2026-10-21T13:00:00Z"), nil) {
		t.Fatal("not due the next day, or never taken")
	}
	early := at("2026-10-21T00:20:00Z")
	if !DailyDue(at("2026-10-21T00:45:00Z"), &early) {
		t.Fatal("a snapshot before 00:30 is the day before's")
	}
}
