package ledger

import (
	"context"
	"encoding/json"
	"github.com/mide-clp/longtail-platform/go/dbtest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestHomeEqualsLedger needs a real database: set LONGTAIL_TEST_DSN to a
// Postgres URL the test may create tables in. It inserts the seven fixture
// rows with called_at = now(), reads the Home numbers and the
// reconciliation rows, then runs "Price unpriced rows" with a table that
// adds claude-sonnet-9 and checks the Anthropic status under both methods.
func TestHomeEqualsLedger(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	dbtest.RequireTables(t, pool, "cost_ledger", "provider_reports", "provider_balance_samples", "runs", "events")
	// a clean slate for today's figures: the test owns this database
	for _, q := range []string{`delete from cost_ledger`, `delete from provider_reports`, `delete from provider_balance_samples`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	tb := tableV1(t)
	fixtures := loadFixtures(t)
	var runID string
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject) values ('research', '{}') returning id::text`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	jobID := runID
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version) values (gen_random_uuid(), $1::uuid, 'done', 'claude-sonnet-5-5', 'v') returning id::text`, jobID).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	for name, fx := range fixtures {
		row := PriceCall(fx.Provider, fx.Model, fx.Usage, fx.CalledAt, tb)
		row.CalledAt = now
		row.Kind = "social"
		row.RunID = &runID
		if err := Insert(ctx, pool, &row); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := RefreshRunCache(ctx, pool, runID); err != nil {
		t.Fatal(err)
	}
	home, err := HomeNumbers(ctx, pool, now)
	if err != nil {
		t.Fatal(err)
	}
	if home.SpentToday != "0.19140000" {
		t.Fatalf("spent_today: want 0.19140000, got %s", home.SpentToday)
	}
	if home.UnpricedCallsToday != 2 || !home.Estimated || home.ReportedToday != nil {
		t.Fatalf("home: %+v", home)
	}
	var cache string
	if err := pool.QueryRow(ctx, `select cost_usd::text from runs where id = $1::uuid`, runID).Scan(&cache); err != nil || cache != "0.19140000" {
		t.Fatalf("runs.cost_usd cache: %q %v", cache, err)
	}
	manual := func(string) string { return MethodManual }
	withKey := func(p string) string {
		if p == "anthropic" {
			return MethodCostReport
		}
		return MethodBalance
	}
	day := Today(now)
	rows, err := Reconciliation(ctx, pool, day, day, now, manual)
	if err != nil {
		t.Fatal(err)
	}
	find := func(rows []ReconRow, provider string) ReconRow {
		for _, r := range rows {
			if r.Provider == provider {
				return r
			}
		}
		t.Fatalf("no row for %s", provider)
		return ReconRow{}
	}
	a := find(rows, "anthropic")
	if a.Status != StatusUnpriced || a.UnversionedRows != 2 || !a.Estimated {
		t.Fatalf("anthropic before pricing: %+v", a)
	}
	// metered equals the ledger sum per provider
	sum := map[string]string{}
	for _, r := range rows {
		sum[r.Provider] = r.Metered
	}
	if sum["anthropic"] != "0.13365000" || sum["deepseek"] != "0.04125000" || sum["google"] != "0.01650000" {
		t.Fatalf("metered: %v", sum)
	}
	// Price unpriced rows with a table that adds claude-sonnet-9
	v2 := *tb
	v2.Version = "2026-10-09.2"
	v2.Models = append(append([]ModelPrice(nil), tb.Models...), ModelPrice{Model: "claude-sonnet-9", Provider: "anthropic", WebSearchUSDPer1000: tb.Models[1].WebSearchUSDPer1000,
		Tiers: map[string]Rates{"standard": tb.Find("anthropic", "claude-sonnet-5-5").Tiers["standard"]}})
	visited, priced, err := PriceUnpriced(ctx, pool, &v2)
	if err != nil || visited != 2 || priced != 1 {
		t.Fatalf("price unpriced: visited %d priced %d err %v", visited, priced, err)
	}
	home, _ = HomeNumbers(ctx, pool, now)
	if home.UnpricedCallsToday != 1 || home.SpentToday != "0.22880000" {
		t.Fatalf("home after pricing: %+v", home)
	}
	rows, _ = Reconciliation(ctx, pool, day, day, now.Add(10*time.Minute), withKey)
	if a = find(rows, "anthropic"); a.Status != StatusPending {
		t.Fatalf("with an Admin key: want Provider pending, got %s", a.Status)
	}
	rows, _ = Reconciliation(ctx, pool, day, day, now.Add(10*time.Minute), manual)
	if a = find(rows, "anthropic"); a.Status != StatusNoReport || a.Method != MethodManual {
		t.Fatalf("without an Admin key: want No provider report, got %s %s", a.Status, a.Method)
	}
	// a pasted figure makes the manual row compare, and Home reports it
	if err := ManualReport(ctx, pool, "anthropic", day, dec("0.17365"), "USD"); err != nil {
		t.Fatal(err)
	}
	rows, _ = Reconciliation(ctx, pool, day, day, now.Add(10*time.Minute), manual)
	if a = find(rows, "anthropic"); a.Status != StatusMatched || a.Estimated {
		t.Fatalf("after paste: %+v", a)
	}
	home, _ = HomeNumbers(ctx, pool, now)
	if home.ReportedToday == nil || *home.ReportedToday != "0.17365000" || len(home.ReportedCovers) != 1 || !home.Estimated {
		t.Fatalf("home after paste: %+v", home)
	}
	// a CNY-only balance is stored, shown, and not compared
	if err := upsertReport(ctx, pool, "deepseek", day, MethodBalance, dec("0.30"), "CNY", now, nil); err != nil {
		t.Fatal(err)
	}
	rows, _ = Reconciliation(ctx, pool, day, day, now.Add(10*time.Minute), withKey)
	d := find(rows, "deepseek")
	if d.Status != StatusNoReport || d.Currency == nil || *d.Currency != "CNY" {
		t.Fatalf("CNY only: %+v", d)
	}
	// the audit finds a drifted cache and repairs it
	if _, err := pool.Exec(ctx, `update runs set cost_usd = 0.5 where id = $1::uuid`, runID); err != nil {
		t.Fatal(err)
	}
	drifts, err := Audit(ctx, pool)
	if err != nil || len(drifts) != 1 {
		t.Fatalf("audit: %v %v", drifts, err)
	}
	var verb string
	if err := pool.QueryRow(ctx, `select verb from events where topic = 'ledger.audit' order by seq desc limit 1`).Scan(&verb); err != nil || verb != "errored" {
		t.Fatalf("audit tape row: %q %v", verb, err)
	}
	if err := pool.QueryRow(ctx, `select cost_usd::text from runs where id = $1::uuid`, runID).Scan(&cache); err != nil || cache != "0.22880000" {
		t.Fatalf("cache after audit: %q", cache)
	}
	// the run endpoint's rows carry every bucket and the version
	got, _ := RunRows(ctx, pool, runID)
	if len(got) != 7 {
		t.Fatalf("run rows: %d", len(got))
	}
	b, _ := json.Marshal(got[0].JSON())
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"uncached_input", "cache_read", "output", "thoughts", "web_searches", "rate_tier", "price_table_version", "cost_usd"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("run row json lacks %s", k)
		}
	}
	// grouped ledger by provider equals the reconciliation metered column
	grouped, err := Grouped(ctx, pool, day, day, []string{"provider"})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range grouped {
		p := *(g["provider"].(*string))
		want := "0.01650000"
		if p == "anthropic" {
			want = "0.17105000"
		} else if p == "deepseek" {
			want = "0.04125000"
		}
		if g["cost_usd"] != want {
			t.Fatalf("grouped %s: want %s, got %v", p, want, g["cost_usd"])
		}
	}
}
