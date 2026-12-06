package portfolio

import (
	"context"
	"testing"
	"time"
)

// The asset's thesis state, the states list, reject and the build guard,
// against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN). Every row is synthetic.

func seedThesis(t *testing.T, f *fixture, sid, status string, version int, pid any, states ...string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := f.pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, conviction, horizon_months, headline, body)
		values ($1, $2, $3, $4, 'hold', 3, 12, 'Synthetic claim that stays falsifiable', 'Synthetic body.') returning id::text`,
		sid, pid, version, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for i, st := range states {
		var checked any
		if st != "holding" {
			checked = time.Now().UTC()
		}
		if _, err := f.pool.Exec(ctx, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, last_checked_at)
			values ($1, $2, 'hard', 'Synthetic condition', '{}', 'watch', $3, $4)`, id, "p"+string(rune('a'+i)), st, checked); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestSubjectThesisStates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `delete from runs where job_id in (select id from jobs where subject_id = $1) or subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from jobs where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from thesis where subject_id = $1`, f.sid)
		_, _ = f.pool.Exec(ctx, `delete from watchlist_items where subject_id = $1`, f.sid)
	})
	var v ThesisView

	// On no list: says so, and offers no build.
	if code := f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v); code != 200 || v.State != ThesisUnlisted || v.CanBuild || v.Why != "Not on any list: add it to a list to get a thesis." {
		t.Fatalf("unlisted %d %+v", code, v)
	}
	if v.NextCheckAt.Before(time.Now()) || v.NextCheckAt.After(time.Now().Add(25*time.Hour)) {
		t.Fatalf("next check %v", v.NextCheckAt)
	}

	// On a list: no thesis yet, a build is offered with its estimate and budget.
	if _, err := f.pool.Exec(ctx, `insert into watchlist_items (watchlist_id, subject_id) values ($1, $2)`, f.list, f.sid); err != nil {
		t.Fatal(err)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisNone || !v.CanBuild || v.BuildLabel != "Build the thesis" || v.Estimate.Text == "" || v.Budget.Sentence == "" {
		t.Fatalf("none %+v", v)
	}

	// Build: queued once, a second is refused while it waits.
	var q map[string]any
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid, "user_reason": "built from the asset page"}, &q); code != 202 {
		t.Fatalf("build %d %v", code, q)
	}
	if code := f.call(t, "POST", "/api/thesis/build", map[string]any{"subject_id": f.sid}, nil); code != 409 {
		t.Fatalf("second build %d", code)
	}
	var queuedBy string
	_ = f.pool.QueryRow(ctx, `select queued_by from jobs where id = $1`, q["job_id"]).Scan(&queuedBy)
	if queuedBy != "you" {
		t.Fatalf("operator lane: %q", queuedBy)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisBuilding || v.CanBuild || v.Why != "The thesis is being written." {
		t.Fatalf("building %+v", v)
	}

	// Failed: the run's offences in plain words, and Build again.
	var run string
	if err := f.pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, report, error, subject_id)
		values (gen_random_uuid(), $1, 'failed', 'fixture', 'thesis-engine-v1', $2, 'the compile pass could not produce a thesis that passes validation, so nothing was written', $3) returning id::text`,
		q["job_id"], `{"result": {"offences": ["predicate x: metric 'fund.gross_margin' was marked UNAVAILABLE TODAY in the fact pack"]}}`, f.sid).Scan(&run); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update jobs set status = 'failed', finished_at = now(), error = 'the compile pass could not produce a thesis that passes validation, so nothing was written' where id = $1`, q["job_id"]); err != nil {
		t.Fatal(err)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisFailed || !v.CanBuild || v.BuildLabel != "Build again" || v.Build == nil || len(v.Build.Offences) != 1 || v.Build.Reason == "" {
		t.Fatalf("failed %+v", v)
	}
	var states []ThesisStateRow
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	if row := findState(states, f.sid); row == nil || row.State != ThesisFailed || row.Reason == "" || !row.BuildFailed {
		t.Fatalf("states failed %+v", row)
	}

	// Active, then tripping; a proposed successor wins the chip and is rejected.
	active := seedThesis(t, f, f.sid, "active", 1, nil, "holding", "holding")
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisActive || v.Current == nil || v.Current.ID != active || len(v.Current.Predicates) != 2 || v.CanBuild || v.Current.Scope != "your watchlists" {
		t.Fatalf("active %+v", v)
	}
	if v.Current.Predicates[0].StateLine != "Not checked yet" || v.Current.Predicates[0].Required != 3 {
		t.Fatalf("not checked yet: %+v", v.Current.Predicates[0])
	}
	if _, err := f.pool.Exec(ctx, `update thesis_predicate set state = 'tripping', last_checked_at = now() where thesis_id = $1 and predicate_id = 'pa'`, active); err != nil {
		t.Fatal(err)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisTripping || v.Current.LastCheckedAt == nil {
		t.Fatalf("tripping %+v", v)
	}
	if v.Current.Predicates[0].StateLine != "At risk, 0 of 3 checks" {
		t.Fatalf("tripping line: %q", v.Current.Predicates[0].StateLine)
	}
	proposed := seedThesis(t, f, f.sid, "proposed", 2, nil, "holding")
	states = nil
	f.call(t, "GET", "/api/thesis/states", nil, &states)
	if row := findState(states, f.sid); row == nil || row.State != ThesisProposed || row.ProposedID != proposed || row.ThesisID != active || !row.BuildFailed {
		t.Fatalf("states proposed %+v", row)
	}
	if code := f.call(t, "POST", "/api/thesis/"+active+"/reject", map[string]any{}, nil); code != 409 {
		t.Fatalf("reject an active one %d", code)
	}
	if code := f.call(t, "POST", "/api/thesis/"+proposed+"/reject", map[string]any{"reason": "not convinced"}, nil); code != 200 {
		t.Fatalf("reject %d", code)
	}
	var status, why string
	_ = f.pool.QueryRow(ctx, `select status, supersede_reason from thesis where id = $1`, proposed).Scan(&status, &why)
	if status != "closed" || why != "rejected by you: not convinced" {
		t.Fatalf("rejected row %s %q", status, why)
	}
	var ev int
	_ = f.pool.QueryRow(ctx, `select count(*) from thesis_event where thesis_id = $1 and kind = 'rejected'`, proposed).Scan(&ev)
	if ev != 1 {
		t.Fatalf("rejected event %d", ev)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisTripping || v.Proposed != nil || len(v.Versions) != 2 {
		t.Fatalf("after reject %+v", v)
	}

	// Accept (the existing endpoint) supersedes the active one.
	third := seedThesis(t, f, f.sid, "proposed", 3, nil, "holding")
	if code := f.call(t, "POST", "/api/thesis/"+third+"/accept", map[string]any{}, nil); code != 200 {
		t.Fatalf("accept %d", code)
	}
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisActive || v.Current == nil || v.Current.ID != third || len(v.Versions) != 3 {
		t.Fatalf("after accept %+v", v)
	}

	// The book's version leads, the watchlist's sits beside it.
	book := seedThesis(t, f, f.sid, "broken", 1, f.pid, "breached")
	v = ThesisView{}
	f.call(t, "GET", "/api/subjects/"+f.sid+"/thesis", nil, &v)
	if v.State != ThesisBroken || v.Current.ID != book || v.Current.Scope != "Synthetic book" || len(v.Others) != 1 {
		t.Fatalf("book first %+v", v)
	}
}

func findState(rows []ThesisStateRow, sid string) *ThesisStateRow {
	for i := range rows {
		if rows[i].SubjectID == sid {
			return &rows[i]
		}
	}
	return nil
}
