package portfolio

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// An out of date thesis through the API, against a throwaway Postgres
// (MANDATE_RESEARCH_TEST_DSN, never Mandate database): the asset's thesis block
// says so with Build again, the states list carries it for the chips and
// What needs you, Build again queues a proposed successor for the version's
// own scope and never touches the accepted one, a version built from the
// newest report leads when no book holds the asset, and a build's What
// changed comes back with its version. Fictional stock, filings and figures.

func TestThesisOutOfDate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `delete from thesis_event where thesis_id in (select id from thesis where subject_id = $1)`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from thesis where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from reports where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from evidence where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from runs where subject_id = $1 or job_id in (select id from jobs where subject_id = $1)`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from run_bundles where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from jobs where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from portfolio_positions where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, f.sid)
	})
	// EDGAR, faked: the 10-Q the report cites, filed three days after the thesis.
	was := FilingsSource
	FilingsSource = func(context.Context, *pgxpool.Pool, string) []staleFiling {
		return []staleFiling{{Form: "10-Q", Filed: time.Now().UTC().AddDate(0, 0, -61).Truncate(24 * time.Hour), Accession: "0000000000-26-000042"}}
	}
	t.Cleanup(func() { FilingsSource = was })

	exec := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := f.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	exec(`insert into watchlist_items (watchlist_id, subject_id) values ($1, $2) returning id::text`, f.list, f.sid)
	// The book's version 2, written 64 days ago, holding with a 9.77 mid target.
	old := exec(`insert into thesis (subject_id, portfolio_id, version, status, stance, conviction, horizon_months, headline, body, valuation, created_at)
		values ($1, $2, 2, 'active', 'hold', 3, 12, 'A fictional hold claim', 'Body.', '{"target_mid": 9.77, "spot": 9.31, "upside_pct": 4.9}', now() - interval '64 days')
		returning id::text`, f.sid, f.pid)
	// The deep dive two hours ago: overvalued against SPY, a value range far below that target, and a claim citing the 10-Q.
	job := exec(`insert into jobs (kind, subject, subject_id, status) values ('research', '{}', $1, 'done') returning id::text`, f.sid)
	bundle := exec(`insert into run_bundles (subject_id, job_id, status) values ($1, $2, 'done') returning id::text`, f.sid, job)
	role := exec(`insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role) values (gen_random_uuid(), $1, 'done', 'recorded', 't', $2, $3, 'fundamentals') returning id::text`, job, f.sid, bundle)
	exec(`insert into evidence (run_id, subject, subject_id, source_type, source_url, claim, claim_id, published_at) values ($1, '{}', $2, 'filing',
		'https://www.sec.gov/Archives/edgar/data/1234567/000000000026000042/fict-20260630.htm', 'Q2 gross margin fell', 'fundamentals-1', '') returning id::text`, role, f.sid)
	synth := exec(`insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, report) values (gen_random_uuid(), $1, 'done', 'recorded', 't', $2, $3, 'synthesis', '{"benchmark": "SPY"}') returning id::text`, job, f.sid, bundle)
	rid := exec(`insert into reports (subject_id, run_id, bundle_id, direction, value_word, value_gap_pct, value_low_pct, value_high_pct, value_anchor_usd, created_at)
		values ($1, $2, $3, 'overvalued', 'overvalued', -33.3, -75, 8.4, 6.67, now() - interval '2 hours') returning id::text`, f.sid, synth, bundle)

	var v ThesisView
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisOutOfDate || v.Word != "Thesis out of date" || v.Current == nil || v.Current.ID != old || v.Current.Stale == nil || !v.Current.CanRebuild {
		t.Fatalf("out of date %+v", v)
	}
	st := v.Current.Stale
	if !strings.Contains(st.Short, "research disagrees (overvalued vs hold; value 1.67 to 7.23 vs the 9.77 target)") || st.ReportID != rid ||
		!strings.HasSuffix(st.Sentence, "; rebuild to refresh.") {
		t.Fatalf("stale %+v", st)
	}
	var ruleList []string
	for _, r := range st.Reasons {
		ruleList = append(ruleList, r.Rule)
	}
	if strings.Join(ruleList, ",") != "direction,targets,filings,age_filings" {
		t.Fatalf("rules %v", ruleList)
	}
	if !strings.Contains(st.Reasons[2].Text, "the 10-Q filed") {
		t.Fatalf("EDGAR names the cited filing: %q", st.Reasons[2].Text)
	}
	if v.Versions[0].Stale == nil {
		t.Fatal("the version history carries it too")
	}

	var states []ThesisStateRow
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	row := findState(states, f.sid)
	if row == nil || row.State != ThesisOutOfDate || !row.Stale || row.StaleScope != "Synthetic book" || row.StaleVersion != 2 || row.StaleShort != st.Short || row.StaleWaiting {
		t.Fatalf("states %+v", row)
	}

	// Build again: a proposed successor for the book, from the newest report; the accepted one stays.
	var q map[string]any
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid, "rebuild_of": old}, &q); code != 202 {
		t.Fatalf("rebuild %d %v", code, q)
	}
	var subj map[string]any
	var raw []byte
	_ = f.pool.QueryRow(ctx, `select subject from jobs where id = $1`, q["job_id"]).Scan(&raw)
	_ = json.Unmarshal(raw, &subj)
	if subj["status"] != "proposed" || subj["portfolio_id"] != f.pid || subj["force"] != true || subj["report_id"] != rid || subj["rebuild_of"] != old ||
		subj["reason"] != "out_of_date" || subj["horizon_months"] != float64(12) || !strings.Contains(subj["user_reason"].(string), "version 2 is out of date") {
		t.Fatalf("rebuild job %+v", subj)
	}
	var status string
	_ = f.pool.QueryRow(ctx, `select status from thesis where id = $1`, old).Scan(&status)
	if status != "active" {
		t.Fatalf("the accepted version is untouched: %s", status)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.Current.CanRebuild || v.Current.Stale == nil {
		t.Fatalf("no second rebuild while one is queued %+v", v.Current)
	}
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid, "rebuild_of": old}, nil); code != 409 {
		t.Fatalf("second rebuild %d", code)
	}
	if _, err := f.pool.Exec(ctx, `update jobs set status = 'done', finished_at = now() where id = $1`, q["job_id"]); err != nil {
		t.Fatal(err)
	}

	// A watchlist version built from that report leads while no book holds the asset; the book's sits beside it, still out of date.
	fresh := exec(`insert into thesis (subject_id, portfolio_id, report_id, version, status, stance, horizon_months, headline, body)
		values ($1, null, $2, 1, 'active', 'avoid', 12, 'A fictional avoid claim', 'Body.') returning id::text`, f.sid, rid)
	exec(`insert into thesis_event (thesis_id, kind, detail) values ($1, 'created', '{"what_changed": {"since_version": 2, "since_date": "2026-08-10", "lines": ["Stance: hold to avoid."]}}') returning id::text`, fresh)
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisActive || v.Current.ID != fresh || v.Current.Stale != nil || len(v.Others) != 1 || v.Others[0].ID != old || v.Others[0].Stale == nil || !v.Others[0].CanRebuild {
		t.Fatalf("fresh leads %+v", v)
	}
	if v.Current.WhatChanged == nil || v.Current.WhatChanged.SinceVersion != 2 || v.Current.WhatChanged.Lines[0] != "Stance: hold to avoid." {
		t.Fatalf("what changed %+v", v.Current.WhatChanged)
	}
	states = nil
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	if row = findState(states, f.sid); row == nil || row.State != ThesisActive || row.ThesisID != fresh || !row.Stale || row.StaleScope != "Synthetic book" {
		t.Fatalf("states with a fresh lead %+v", row)
	}

	// Held in the book: the book's version leads again.
	if _, err := f.pool.Exec(ctx, `insert into portfolio_positions (portfolio_id, subject_id, qty, status) values ($1, $2, 10, 'open')`, f.pid, f.sid); err != nil {
		t.Fatal(err)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisOutOfDate || v.Current.ID != old {
		t.Fatalf("held book leads %+v", v.Current)
	}
	states = nil
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	if row = findState(states, f.sid); row == nil || row.State != ThesisOutOfDate || row.ThesisID != old {
		t.Fatalf("states held %+v", row)
	}

	// A proposed successor for the book already waits: it says so and offers no second build.
	exec(`insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body) values ($1, $2, 3, 'proposed', 'avoid', 12, 'A fictional successor', 'Body.') returning id::text`, f.sid, f.pid)
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisProposed || v.Current.CanRebuild || !strings.HasSuffix(v.Current.Stale.Sentence, "a newer version waits for you to accept it.") {
		t.Fatalf("waiting %+v", v.Current.Stale)
	}
	states = nil
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	if row = findState(states, f.sid); row == nil || !row.StaleWaiting {
		t.Fatalf("states waiting %+v", row)
	}
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid, "rebuild_of": old}, nil); code != 409 {
		t.Fatalf("rebuild beside a waiting proposal %d", code)
	}
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid, "rebuild_of": "00000000-0000-4000-8000-000000000000"}, nil); code != 404 {
		t.Fatalf("rebuild of no thesis %d", code)
	}
}
