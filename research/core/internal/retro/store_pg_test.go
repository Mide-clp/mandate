package retro

import (
	"context"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
)

// TestPGStoreRoundTrip needs a real database: set MANDATE_RESEARCH_TEST_DSN to a
// Postgres URL the test may create tables in. It is skipped otherwise.
func TestPGStoreRoundTrip(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := NewPGStore(pool)
	tag := time.Now().UTC().Format("20060102150405")

	var subjectID string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, $1, 'researched') returning id::text`,
		"retro-test-"+tag).Scan(&subjectID); err != nil {
		t.Fatal(err)
	}
	var jobID, runID string
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, subject_id) values ('research', '{}', $1) returning id::text`, subjectID).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id, cost_usd, report)
		values (gen_random_uuid(), $1, 'done', 'm', 'p', $2, 1.5, '{"benchmark":"SOL","outperformance_band_pct":10}') returning id::text`, jobID, subjectID).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	var evidenceID int64
	if err := pool.QueryRow(ctx, `insert into evidence (run_id, subject, subject_id, source_type, source_url, claim, snapshot_hash)
		values ($1, '{}', $2, 'primary', 'https://example.com/retro-'||$3, 'c', 'abc') returning id`, runID, subjectID, tag).Scan(&evidenceID); err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC().AddDate(0, 0, -8)
	var reportID string
	if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, created_at, confidence, risks, direction, horizon_days, score_total)
		values ($1, $2, $3, 0.7, '["r1","r2"]', 'undervalued', 30, 61.5) returning id::text`, subjectID, runID, created).Scan(&reportID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from reports where id = $1`, reportID)
		_, _ = pool.Exec(ctx, `delete from evidence where id = $1`, evidenceID)
		_, _ = pool.Exec(ctx, `delete from runs where id = $1`, runID)
		_, _ = pool.Exec(ctx, `delete from jobs where id = $1`, jobID)
		_, _ = pool.Exec(ctx, `delete from subjects where id = $1`, subjectID)
	})

	subjects, err := store.ActiveSubjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range subjects {
		if s.ID == subjectID && s.Chain == "solana" && s.Kind == "token" {
			found = true
		}
	}
	if !found {
		t.Fatalf("researched subject must be active")
	}

	day := dayOf(time.Now().UTC())
	snap := MarketSnapshot{SubjectID: subjectID, Day: day, PriceUSD: ptr(1.5), LiquidityUSD: ptr(100), Source: "dexscreener", PoolAddress: "pool"}
	if err := store.InsertSnapshot(ctx, snap); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertSnapshot(ctx, snap); err != nil {
		t.Fatalf("second insert same day must be ignored: %v", err)
	}
	done, err := store.SnapshottedOn(ctx, day)
	if err != nil || !done[subjectID] {
		t.Fatalf("SnapshottedOn: %v %v", done, err)
	}
	snaps, err := store.Snapshots(ctx, subjectID, day.AddDate(0, 0, -1), day)
	if err != nil || len(snaps) != 1 || *snaps[0].PriceUSD != 1.5 || snaps[0].FDVUSD != nil || snaps[0].PoolAddress != "pool" {
		t.Fatalf("Snapshots: %+v %v", snaps, err)
	}

	due, err := store.SourcesDue(ctx, day, 10000)
	if err != nil {
		t.Fatal(err)
	}
	var mine *Source
	for i := range due {
		if due[i].EvidenceID == evidenceID {
			mine = &due[i]
		}
	}
	if mine == nil || mine.BaselineHash != "abc" {
		t.Fatalf("evidence must be due with its snapshot hash: %+v", mine)
	}
	if err := store.RecordSourceCheck(ctx, SourceCheck{EvidenceID: evidenceID, CheckedAt: time.Now().UTC(), Status: "changed", Hash: "def", HTTPStatus: 200}); err != nil {
		t.Fatal(err)
	}
	due, _ = store.SourcesDue(ctx, day, 10000)
	for _, d := range due {
		if d.EvidenceID == evidenceID {
			t.Fatalf("checked evidence must not be due again today")
		}
	}
	counts, err := store.SourceCounts(ctx, reportID)
	if err != nil || counts != (SourceCounts{Changed: 1}) {
		t.Fatalf("SourceCounts: %+v %v", counts, err)
	}

	reports, err := store.ReportsDue(ctx, time.Now().UTC(), 7, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var r *Report
	for i := range reports {
		if reports[i].ID == reportID {
			r = &reports[i]
		}
	}
	if r == nil {
		t.Fatalf("report 8 days old must be due at 7 days")
	}
	if r.Benchmark != "SOL" || r.BandPct != 10 || r.Confidence != 0.7 || len(r.Risks) != 2 || r.Score == nil || *r.Score != 61.5 || r.CostUSD != 1.5 || r.Subject.Chain != "solana" {
		t.Fatalf("report fields: %+v", *r)
	}
	if rs, _ := store.ReportsDue(ctx, time.Now().UTC(), 30, 1000); containsReport(rs, reportID) {
		t.Fatalf("30 day horizon is not due yet")
	}
	o := Outcome{ReportID: reportID, HorizonDays: 7, Benchmark: "SOL", ReturnPct: ptr(20), ExcessReturnPct: ptr(18), Brier: ptr(0.09),
		RisksTotal: 2, CostUSD: 1.5, GradedAt: time.Now().UTC()}
	correct := true
	o.DirectionCorrect = &correct
	if err := store.InsertOutcome(ctx, o); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertOutcome(ctx, o); err != nil {
		t.Fatalf("duplicate outcome must be ignored: %v", err)
	}
	if rs, _ := store.ReportsDue(ctx, time.Now().UTC(), 7, 1000); containsReport(rs, reportID) {
		t.Fatalf("graded report must not be due again")
	}
	graded, err := store.Outcomes(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range graded {
		if g.ReportID == reportID {
			if g.Score == nil || *g.Score != 61.5 || *g.ExcessReturnPct != 18 || g.DirectionCorrect == nil || !*g.DirectionCorrect {
				t.Fatalf("Outcomes: %+v", g)
			}
			return
		}
	}
	t.Fatalf("outcome not listed")
}

func containsReport(rs []Report, id string) bool {
	for _, r := range rs {
		if r.ID == id {
			return true
		}
	}
	return false
}

// Stored prices: price_history wins a day over the theme archive, a coin's
// archive is keyed by its id, a stock's by us:TICKER, and SPY and BTC come
// from the archive as benchmarks.
func TestPGStoredPrices(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := NewPGStore(pool)
	tag := time.Now().UTC().Format("150405.000000")
	coin, tick := "retro-coin-"+tag, "RT"+tag[len(tag)-4:]
	var cid, sid string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('coin', $1, '[Coin T]', 'watchlist') returning id::text`, coin).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('stock', 'XNAS', $1, '[Company T]', 'position') returning id::text`, tick).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	d0 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		day := d0.AddDate(0, 0, i)
		for _, row := range []struct {
			key string
			px  float64
		}{{coin, 10 + float64(i)}, {"us:" + tick, 50 + float64(i)}, {"us:SPY", 500}, {"bitcoin", 60000}} {
			if _, err := pool.Exec(ctx, `insert into theme_member_daily (coingecko_id, day, price_usd) values ($1, $2, $3)
				on conflict (coingecko_id, day) do update set price_usd = excluded.price_usd`, row.key, day, row.px); err != nil {
				t.Fatal(err)
			}
		}
	}
	// price_history on day 2 beats the archive
	if _, err := pool.Exec(ctx, `insert into price_history (subject_id, price_usd, source, ts) values ($1, 99, 'test', $2)`, cid, d0.AddDate(0, 0, 2).Add(15*time.Hour)); err != nil {
		t.Fatal(err)
	}
	ps, err := store.StoredPrices(ctx, Subject{ID: cid, Kind: "coin", Identifier: coin}, d0, d0.AddDate(0, 0, 4))
	if err != nil || len(ps) != 5 || ps[d0] != 10 || ps[d0.AddDate(0, 0, 2)] != 99 {
		t.Fatalf("coin series %v %v", ps, err)
	}
	st, err := store.StoredPrices(ctx, Subject{ID: sid, Kind: "stock", Identifier: tick}, d0, d0.AddDate(0, 0, 4))
	if err != nil || len(st) != 5 || st[d0.AddDate(0, 0, 4)] != 54 {
		t.Fatalf("stock series %v %v", st, err)
	}
	for sym, want := range map[string]float64{"SPY": 500, "BTC": 60000} {
		b, err := store.StoredBenchmark(ctx, sym, d0, d0.AddDate(0, 0, 4))
		if err != nil || len(b) != 5 || b[d0] != want {
			t.Fatalf("%s benchmark %v %v", sym, b, err)
		}
	}
}
