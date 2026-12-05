package themes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// reviewNow is the review's clock in these tests.
var reviewNow = time.Date(2026, 10, 20, 21, 45, 0, 0, time.UTC)

// seedSeries stores n days ending day: bitcoin flat at 100, each coin
// starting at 10 and moving by its daily step, volume at 1M a day with the
// last week at volWeek times.
func seedSeries(t *testing.T, pool *pgxpool.Pool, day time.Time, n int, steps map[string]float64, volWeek float64) {
	t.Helper()
	ctx := context.Background()
	mk := func(id string, step float64) {
		var bars []Bar
		p := 10.0
		for k := n - 1; k >= 0; k-- {
			d := day.AddDate(0, 0, -k)
			v := 1e6
			if k < 7 {
				v *= volWeek
			}
			price := p
			if id == BTC {
				price = 100
			}
			bars = append(bars, Bar{Day: d, Price: price, MarketCap: price * 1e7, Volume: v})
			p *= 1 + step
		}
		if err := SaveBars(ctx, pool, id, bars); err != nil {
			t.Fatal(err)
		}
	}
	mk(BTC, 0)
	for id, st := range steps {
		mk(id, st)
	}
}

// reviewTheme is an adopted theme of four placeholder coins, the leader
// tt-coin-b (yesterday's review had tt-coin-a), with the loose breadth rule
// and a broken watch volume condition.
func reviewTheme(t *testing.T, pool *pgxpool.Pool, slug string) (Theme, string) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	th, err := Create(ctx, tx, NewTheme{Slug: slug, Name: "[Theme " + slug + "]", Source: "operator", Status: "active", CreatedBy: "operator"})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	exec(t, pool, `update themes set first_detected_at = $2::timestamptz - interval '60 days', status_at = $2::timestamptz - interval '20 days' where id = $1`, th.ID, reviewNow)
	for i, c := range []string{"tt-coin-a", "tt-coin-b", "tt-coin-c", "tt-coin-d"} {
		role := "member"
		if c == "tt-coin-b" {
			role = "leader"
		}
		exec(t, pool, `insert into theme_members (theme_id, coingecko_id, symbol, role, rank, added_at) values ($1, $2, $3, $4, $5, $6::timestamptz - interval '50 days')`,
			th.ID, c, strings.TrimPrefix(c, "tt-"), role, i+1, reviewNow)
	}
	var thesis string
	if err := pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body, created_at)
		values ($1, 1, 'active', 'accumulate', 3, 'The basket re-rates.', 'body', $2::timestamptz - interval '7 days') returning id::text`, th.SubjectID, reviewNow).Scan(&thesis); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, last_value) values
		($1, 'breadth_stays_zero', 'hard', 'Breadth expands beyond zero', '{"metric": "theme.breadth_30d", "op": "lte", "threshold": 0, "unit": "percent", "value_at_freeze": 0}', 'structural', 'holding', '50'),
		($1, 'volume_fades', 'hard', 'Trading volume holds up', '{"metric": "theme.volume_ratio_7v30", "op": "lt", "threshold": 0.8, "unit": "ratio"}', 'watch', 'breached', '0.749')`, thesis)
	// yesterday's review: building, led by tt-coin-a
	var rid string
	if err := pool.QueryRow(ctx, `insert into theme_reviews (day, status) values ($1, 'done') on conflict (day) do update set status = 'done' returning id::text`,
		Day(reviewNow).AddDate(0, 0, -1)).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into theme_review_items (review_id, theme_id, stage, facts) values ($1, $2, 'building', '{"leader_id": "tt-coin-a", "leader": "coin-a"}')`, rid, th.ID)
	return th, thesis
}

func reviewOn(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `insert into settings (key, value) values ('themes_enabled', 'true') on conflict (key) do update set value = excluded.value`)
}

func reviewReset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{`delete from jobs where kind = 'theme_note'`, `delete from settings where key in ('themes_review_ai_cap', 'budget_themes', 'pause_portfolio')`,
		`delete from cost_ledger where model = 'tt-model'`, `delete from theme_member_daily where coingecko_id like 'tt-%'`} {
		exec(t, pool, q)
	}
}

// The review on one adopted theme: its facts and stage stored, what
// changed in sentences, one note queued under the cap, one rebuild queued
// as a proposal, one digest notification; a second run the same day
// doubles nothing.
func TestReviewPass(t *testing.T) {
	pool := testPool(t)
	reviewReset(t, pool)
	t.Cleanup(func() { reviewReset(t, pool) })
	ctx := context.Background()
	reviewOn(t, pool)
	th, _ := reviewTheme(t, pool, "tt-rv")
	seedSeries(t, pool, Day(reviewNow), 70, map[string]float64{"tt-coin-a": 0.004, "tt-coin-b": 0.01, "tt-coin-c": 0.006, "tt-coin-d": -0.001}, 1.0)

	res, err := RunReview(ctx, pool, "schedule", reviewNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Themes != 1 || res.Changed != 1 || res.Notes != 1 || res.Rebuilds != 1 {
		t.Fatalf("result %+v", res)
	}
	v, err := ReadReview(ctx, pool, "")
	if err != nil || v.Review == nil || len(v.Items) != 1 {
		t.Fatalf("review %+v %v", v, err)
	}
	it := v.Items[0]
	if it.Stage != StageLeading || it.StageWord != "Leading" || it.PrevStage == nil || *it.PrevStage != StageBuilding {
		t.Fatalf("stage %s from %v", it.Stage, it.PrevStage)
	}
	rules := rulesOf(it.Changes)
	for _, want := range []string{"stage", "leader", "condition", "unfair"} {
		if !strings.Contains(rules, want) {
			t.Fatalf("rules %s lack %s: %+v", rules, want, it.Changes)
		}
	}
	if !strings.Contains(it.Line, "Stage moved from Building to Leading") || it.NoteState != "queued" {
		t.Fatalf("line %q note %s", it.Line, it.NoteState)
	}
	var subj []byte
	if err := pool.QueryRow(ctx, `select subject from jobs where kind = 'thesis_build' and subject_id = $1`, th.SubjectID).Scan(&subj); err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	_ = json.Unmarshal(subj, &s)
	if s["status"] != "proposed" || s["reason"] != RebuildJobReason || s["rebuild_rule"] != "leader" || !strings.Contains(s["user_reason"].(string), "COIN-B took the lead from COIN-A") {
		t.Fatalf("rebuild %v", s)
	}
	ns := openNotes(t, pool, "theme_review")
	if len(ns) != 1 || !strings.Contains(ns[0], "Daily theme review, 20 Oct: 1 of 1 theme changed") || !strings.Contains(ns[0], "(Leading)") {
		t.Fatalf("digest %v", ns)
	}
	// the card and the asset chip carry the stage
	row, err := RowOf(ctx, pool, th, reviewNow)
	if err != nil || row.Stage != StageLeading || row.Review == nil || row.Review.Line != it.Line {
		t.Fatalf("row stage %s %+v %v", row.Stage, row.Review, err)
	}

	// again the same day: one note job, one rebuild, one digest
	if _, err := RunReview(ctx, pool, "you", reviewNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var notes, builds int
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'theme_note'`).Scan(&notes)
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'thesis_build' and subject->>'reason' = 'theme_review'`).Scan(&builds)
	if notes != 1 || builds != 1 || len(openNotes(t, pool, "theme_review")) != 1 {
		t.Fatalf("a second run doubled: %d notes, %d builds", notes, builds)
	}
}

// The caps and the gates: no note past themes_review_ai_cap, none while
// the Themes budget is spent, one rebuild a day across themes, none while
// Portfolio jobs are paused, and nothing at all under the kill switch or
// with Themes off.
func TestReviewCapsAndGates(t *testing.T) {
	pool := testPool(t)
	reviewReset(t, pool)
	t.Cleanup(func() { reviewReset(t, pool) })
	ctx := context.Background()
	reviewOn(t, pool)
	a, _ := reviewTheme(t, pool, "tt-rv-a")
	b, _ := reviewTheme(t, pool, "tt-rv-b")
	seedSeries(t, pool, Day(reviewNow), 70, map[string]float64{"tt-coin-a": 0.004, "tt-coin-b": 0.01, "tt-coin-c": 0.006, "tt-coin-d": -0.001}, 1.0)

	exec(t, pool, `insert into settings (key, value) values ('themes_review_ai_cap', '1')`)
	res, err := RunReview(ctx, pool, "schedule", reviewNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Notes != 1 || res.Rebuilds != 1 || !strings.Contains(strings.Join(res.Held, ";"), "1 theme without a note: today's limit of 1") {
		t.Fatalf("cap 1 over two changed themes: %+v", res)
	}
	var builds int
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'thesis_build' and subject->>'reason' = 'theme_review' and subject_id in ($1, $2)`, a.SubjectID, b.SubjectID).Scan(&builds)
	if builds != 1 {
		t.Fatalf("one rebuild a day across themes: %d", builds)
	}

	// the next day: the Themes budget is spent, Portfolio jobs paused
	next := reviewNow.AddDate(0, 0, 1)
	exec(t, pool, `delete from jobs where kind in ('theme_note', 'thesis_build')`)
	exec(t, pool, `update themes set status_at = $1::timestamptz - interval '20 days'`, reviewNow)
	exec(t, pool, `insert into settings (key, value) values ('budget_themes', '{"usd": 0.05, "by": "you"}'), ('pause_portfolio', '{"paused": true, "by": "you"}')
		on conflict (key) do update set value = excluded.value`)
	var jid string
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, status) values ('theme_draft', '{}', 'done') returning id::text`).Scan(&jid); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd) values ($1, 'theme', 'deepseek', 'tt-model', now(), '{}', 0.06)`, jid)
	res, err = RunReview(ctx, pool, "schedule", next)
	if err != nil {
		t.Fatal(err)
	}
	held := strings.Join(res.Held, ";")
	if res.Notes != 0 || res.Rebuilds != 0 || !strings.Contains(held, "notes wait: today's Themes budget is spent") || !strings.Contains(held, "Portfolio jobs are paused") {
		t.Fatalf("gates: %+v", res)
	}
	exec(t, pool, `delete from jobs where id = $1`, jid)

	exec(t, pool, `insert into settings (key, value) values ('kill_switch', 'true') on conflict (key) do update set value = excluded.value`)
	if _, err := RunReview(ctx, pool, "you", next); err == nil {
		t.Fatal("the kill switch stops the review")
	}
	exec(t, pool, `delete from settings where key = 'kill_switch'`)
	exec(t, pool, `delete from settings where key = 'themes_enabled'`)
	if _, err := RunReview(ctx, pool, "you", next); err == nil || !strings.Contains(err.Error(), "Themes is off") {
		t.Fatalf("Themes off: %v", err)
	}
}

// The settings read and the run route.
func TestReviewSettingsAndRoutes(t *testing.T) {
	pool := testPool(t)
	reviewReset(t, pool)
	ctx := context.Background()
	s, err := ReadReviewSettings(ctx, pool, reviewNow)
	if err != nil || !s.Enabled || s.AICap != 2 || s.At != "21:45" || s.Rebuilds != 1 || !s.Paused {
		t.Fatalf("defaults %+v %v", s, err)
	}
	if !strings.Contains(s.Estimate.Rebuild, "Portfolio jobs budget") || len(s.Rules) != 3 {
		t.Fatalf("estimate %+v", s.Estimate)
	}
	mux := http.NewServeMux()
	registerRoutes(mux, pool, nil, func() time.Time { return reviewNow })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/themes/review/run", nil))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Themes is off") {
		t.Fatalf("run with Themes off: %d %s", rec.Code, rec.Body.String())
	}
	reviewOn(t, pool)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/themes/review/run", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("run: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/themes/review", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"review"`) {
		t.Fatalf("read: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/themes/review?day=yesterday", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a bad day: %d", rec.Code)
	}
}
