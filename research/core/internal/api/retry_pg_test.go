package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/settings"
)

// Try this step again against a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never
// Mandate database): each step mapping queues the smallest job, a
// duplicate and the kill switch are refused, the preview's cost is the
// policy's quote, the tape gets its row, and Undo puts everything back while
// the job has not started. Synthetic data only; no AI service is called (the
// worker is not running, nothing claims the jobs).

const retryToken = "test-token-placeholder"

func retrySrv(t *testing.T) (*pgxpool.Pool, *httptest.Server) {
	t.Helper()
	pool := testPool(t)
	srv := httptest.NewServer(New(pool, retryToken, t.TempDir()).Handler())
	t.Cleanup(srv.Close)
	return pool, srv
}

func call(t *testing.T, srv *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	if method != http.MethodGet {
		req.Header.Set("Authorization", "Bearer "+retryToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

type seeded struct {
	subject, job, bundle, synthRun, narrativeRun string
}

func one1(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// seedDeepDive writes a deep dive in the Rhea Dex shape: project, social and
// narrative finished, onchain skipped, the devil's advocate finished, the
// final review failed on a schema error; the bundle and its research job
// failed. failNarrative makes the market story researcher fail instead.
func seedDeepDive(t *testing.T, pool *pgxpool.Pool, name string, failNarrative bool) seeded {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	var s seeded
	s.subject = one1(t, pool, `insert into subjects (kind, chain, identifier, name, status) values ('protocol', 'near', $1, $2, 'scouted') returning id::text`,
		"retry-"+tag, name)
	s.job = one1(t, pool, `insert into jobs (kind, subject, priority, subject_id, status, started_at, finished_at, error)
		values ('research', jsonb_build_object('kind', 'protocol', 'chain', 'near', 'identifier', $1::text, 'name', $2::text), 2, $3, 'failed', now(), now(),
		'ValidationError: 4 validation errors for Report') returning id::text`, "retry-"+tag, name, s.subject)
	s.bundle = one1(t, pool, `insert into run_bundles (subject_id, job_id, status, error, finished_at, budget_usd)
		values ($1, $2, 'failed', 'ValidationError: 4 validation errors for Report', now(), 6) returning id::text`, s.subject, s.job)
	versions := map[string]string{}
	rows, err := pool.Query(ctx, `select name, agent_version from agent_defaults`)
	if err == nil {
		for rows.Next() {
			var n, v string
			_ = rows.Scan(&n, &v)
			versions[n] = v
		}
		rows.Close()
	}
	run := func(role, status, errText string, report bool) string {
		v := versions[role]
		if v == "" {
			v = role + "-v1"
		}
		var rep any
		if report {
			rep = `{"summary": "synthetic"}`
		}
		return one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, provider, agent_version, finished_at, error, report)
			values (gen_random_uuid(), $1, $2, 'deepseek-flash', $3, $4, $5, $6, 'deepseek', $3, now(), nullif($7, ''), $8::jsonb) returning id::text`,
			s.job, status, v, s.subject, s.bundle, role, errText, rep)
	}
	run("onchain", "skipped", "skipped: chain near is not covered by the data tools", false)
	run("project", "done", "", true)
	run("social", "done", "", true)
	if failNarrative {
		s.narrativeRun = run("narrative", "failed", "Timed out", false)
	} else {
		s.narrativeRun = run("narrative", "done", "", true)
		run("contrarian", "done", "", true)
	}
	s.synthRun = run("synthesis", "failed", "ValidationError: 4 validation errors for Report\nscenarios.0.assumption\n  Field required", false)
	_, _ = pool.Exec(ctx, `update settings set value = '["project", "social", "narrative", "onchain"]'::jsonb where key = 'research_roles'`)
	return s
}

func setKill(t *testing.T, pool *pgxpool.Pool, on bool) {
	t.Helper()
	v := "false"
	if on {
		v = "true"
	}
	if _, err := pool.Exec(context.Background(), `insert into settings (key, value) values ('kill_switch', $1::jsonb)
		on conflict (key) do update set value = excluded.value`, v); err != nil {
		t.Fatal(err)
	}
}

// sizeLastWeek writes ledger rows so every policy entry of the tasks a retry
// pays for has last week's sessions to be sized on; removed after the test.
func sizeLastWeek(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	v, err := settings.Active(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string][]string{"agent_research": {"project", "narrative"}, "contrarian": {"contrarian"}, "compile": {"synthesis"}, "classify": {"scout"}}
	for _, task := range v.Policy {
		for _, e := range task.Entries {
			for _, k := range kinds[task.Task] {
				if _, err := pool.Exec(ctx, `insert into cost_ledger (kind, provider, model, called_at, usage_raw, uncached_input, output, cost_usd)
					values ($1, $2, $3, now() - interval '1 day', '{"seed": "retry-step"}', 40000, 6000, 0.01)`, k, e.Provider, e.Model); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from cost_ledger where usage_raw->>'seed' = 'retry-step'`)
	})
}

// quiet makes sure no other test's open job makes a duplicate here.
func quiet(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	setKill(t, pool, false)
	t.Cleanup(func() { setKill(t, pool, false) })
}

func TestRetryFinalReviewQueuesOneSynthesisJobAndUndoes(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	sizeLastWeek(t, pool)
	s := seedDeepDive(t, pool, "Retry Rhea", false)

	code, p := call(t, srv, http.MethodGet, "/api/bundles/"+s.bundle+"/retry", nil)
	if code != http.StatusOK || p["step"] != "synthesis" || p["retryable"] != true {
		t.Fatalf("preview %d: %v", code, p)
	}
	if got := fmt.Sprint(p["runs_again"]); got != "[synthesis]" {
		t.Fatalf("runs_again = %s", got)
	}
	if got := fmt.Sprint(p["kept"]); got != "[project social narrative contrarian]" {
		t.Fatalf("kept = %s", got)
	}
	why, _ := p["why"].(map[string]any)
	if why["cause"] != "The final review's answer was missing fields the report needs" {
		t.Fatalf("why = %v", why)
	}
	// the cost is the policy's quote for one report, and the sentence says it
	q, err := settings.StepCost(context.Background(), pool, []settings.StepPart{{Task: "compile", Sessions: 1}})
	if err != nil {
		t.Fatal(err)
	}
	cost, _ := p["cost"].(map[string]any)
	if q.USD == nil || fmt.Sprint(cost["usd"]) != q.USD.String() {
		t.Fatalf("cost %v, quote %v", cost["usd"], q.USD)
	}
	want := "Run the final review again for Retry Rhea: " + costClause(q) + "; the work of 3 researchers and the devil's advocate is kept."
	if p["sentence"] != want {
		t.Fatalf("sentence\n got %q\nwant %q", p["sentence"], want)
	}
	if p["hint"] != "Runs the final review again; the work of 3 researchers and the devil's advocate is kept." {
		t.Fatal(p["hint"])
	}

	code, res := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "synthesis"})
	if code != http.StatusAccepted {
		t.Fatalf("post %d: %v", code, res)
	}
	r, _ := res["retry"].(map[string]any)
	jobID, retryID := fmt.Sprint(r["job_id"]), fmt.Sprint(r["id"])
	if r["new_job"] != true || jobID == "" || jobID == s.job {
		t.Fatalf("retry = %v", r)
	}
	if got := one1(t, pool, `select kind || ' ' || status || ' ' || (subject->>'bundle_id') from jobs where id = $1`, jobID); got != "synthesis queued "+s.bundle {
		t.Fatal(got)
	}
	if got := one1(t, pool, `select status || ' ' || error from run_bundles where id = $1`, s.bundle); got != "queued queued again by you: the final review" {
		t.Fatal(got)
	}
	if got := one1(t, pool, `select status from jobs where id = $1`, s.job); got != "failed" {
		t.Fatalf("the deep dive's own job is untouched by a final review retry: %s", got)
	}
	// the tape
	if got := one1(t, pool, `select actor || ' ' || verb || ' ' || (payload->>'what') from events where topic = 'retry.queued' and payload->>'retry_id' = $1`, retryID); got != "You retried the final review" {
		t.Fatal(got)
	}
	// a second press is refused: one job for the deep dive is queued
	code, dup := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "synthesis"})
	if code != http.StatusConflict || dup["reason"] != "duplicate" {
		t.Fatalf("duplicate %d: %v", code, dup)
	}
	if n := one1(t, pool, `select count(*)::text from jobs where kind = 'synthesis' and subject->>'bundle_id' = $1`, s.bundle); n != "1" {
		t.Fatalf("synthesis jobs = %s", n)
	}
	// the preview now shows the pending retry, undoable
	_, p2 := call(t, srv, http.MethodGet, "/api/bundles/"+s.bundle+"/retry", nil)
	pend, _ := p2["pending"].(map[string]any)
	if p2["retryable"] != false || pend["id"] != retryID || pend["undoable"] != true {
		t.Fatalf("after queueing: %v", p2)
	}

	// Undo: the job is cancelled and the bundle is failed again with its own reason
	code, u := call(t, srv, http.MethodPost, "/api/retries/"+retryID+"/undo", nil)
	if code != http.StatusOK || u["undone"] != true {
		t.Fatalf("undo %d: %v", code, u)
	}
	if got := one1(t, pool, `select status from jobs where id = $1`, jobID); got != "cancelled" {
		t.Fatal(got)
	}
	if got := one1(t, pool, `select status || ' ' || left(error, 15) || ' ' || (finished_at is not null)::text from run_bundles where id = $1`, s.bundle); got != "failed ValidationError true" {
		t.Fatal(got)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/retries/"+retryID+"/undo", nil); code != http.StatusConflict {
		t.Fatalf("second undo %d", code)
	}
}

func TestRetryFromTheFailedSessionMapsToItsStep(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	s := seedDeepDive(t, pool, "Retry Session", false)
	code, p := call(t, srv, http.MethodGet, "/api/runs/"+s.synthRun+"/retry", nil)
	if code != http.StatusOK || p["target"] != "run" || p["step"] != "synthesis" || p["bundle_id"] != s.bundle {
		t.Fatalf("run preview %d: %v", code, p)
	}
	code, res := call(t, srv, http.MethodPost, "/api/runs/"+s.synthRun+"/retry", map[string]any{})
	if code != http.StatusAccepted {
		t.Fatalf("post %d: %v", code, res)
	}
	if got := one1(t, pool, `select run_id::text from step_retries where bundle_id = $1`, s.bundle); got != s.synthRun {
		t.Fatalf("the retry remembers the session it came from: %s", got)
	}
	// a finished session is not a step to run again
	done := one1(t, pool, `select id::text from runs where bundle_id = $1 and role = 'project'`, s.bundle)
	if code, out := call(t, srv, http.MethodPost, "/api/runs/"+done+"/retry", nil); code != http.StatusConflict {
		t.Fatalf("finished session %d: %v", code, out)
	}
}

func TestRetryFailedResearcherQueuesTheDeepDiveJobAgain(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	sizeLastWeek(t, pool)
	s := seedDeepDive(t, pool, "Retry Narrative", true)
	code, p := call(t, srv, http.MethodGet, "/api/runs/"+s.narrativeRun+"/retry", nil)
	if code != http.StatusOK || p["step"] != "role" || p["role"] != "narrative" {
		t.Fatalf("preview %d: %v", code, p)
	}
	if got := fmt.Sprint(p["runs_again"]); got != "[narrative contrarian synthesis]" {
		t.Fatalf("runs_again = %s", got)
	}
	q, _ := settings.StepCost(context.Background(), pool, []settings.StepPart{{Task: "agent_research", Sessions: 1}, {Task: "contrarian", Sessions: 1}, {Task: "compile", Sessions: 1}})
	if cost, _ := p["cost"].(map[string]any); q.USD == nil || fmt.Sprint(cost["usd"]) != q.USD.String() {
		t.Fatalf("cost %v, quote %v", p["cost"], q.USD)
	}
	if why, _ := p["why"].(map[string]any); why["cause"] != "Timed out" {
		t.Fatalf("why from the session itself: %v", why)
	}
	code, res := call(t, srv, http.MethodPost, "/api/runs/"+s.narrativeRun+"/retry", nil)
	if code != http.StatusAccepted {
		t.Fatalf("post %d: %v", code, res)
	}
	r, _ := res["retry"].(map[string]any)
	if r["job_id"] != s.job || r["new_job"] != false || r["step"] != "role" {
		t.Fatalf("the deep dive's own job is queued again: %v", r)
	}
	if got := one1(t, pool, `select status || ' ' || error || ' ' || (started_at is null)::text || ' ' || attempts::text from jobs where id = $1`, s.job); got != "queued queued again by you: the market story researcher, the devil's advocate and the final review true 0" {
		t.Fatal(got)
	}
	if got := one1(t, pool, `select status from run_bundles where id = $1`, s.bundle); got != "queued" {
		t.Fatal(got)
	}
	// started: too late to take back, nothing changes
	retryID := fmt.Sprint(r["id"])
	if _, err := pool.Exec(context.Background(), `update jobs set started_at = now() where id = $1`, s.job); err != nil {
		t.Fatal(err)
	}
	if code, out := call(t, srv, http.MethodPost, "/api/retries/"+retryID+"/undo", nil); code != http.StatusConflict || out["reason"] != "started" {
		t.Fatalf("undo after start %d: %v", code, out)
	}
	// not started: Undo restores the job as it was, failed with its own error
	if _, err := pool.Exec(context.Background(), `update jobs set started_at = null where id = $1`, s.job); err != nil {
		t.Fatal(err)
	}
	if code, out := call(t, srv, http.MethodPost, "/api/retries/"+retryID+"/undo", nil); code != http.StatusOK {
		t.Fatalf("undo %d: %v", code, out)
	}
	if got := one1(t, pool, `select status || ' ' || left(error, 15) || ' ' || (finished_at is not null)::text from jobs where id = $1`, s.job); got != "failed ValidationError true" {
		t.Fatal(got)
	}
}

func TestRetryRefusedUnderTheKillSwitch(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	s := seedDeepDive(t, pool, "Retry Kill", false)
	setKill(t, pool, true)
	_, p := call(t, srv, http.MethodGet, "/api/bundles/"+s.bundle+"/retry", nil)
	if p["retryable"] != false || !strings.Contains(fmt.Sprint(p["blocked"]), "kill switch") {
		t.Fatalf("preview under the kill switch: %v", p)
	}
	code, out := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "synthesis"})
	if code != http.StatusConflict || out["reason"] != "kill_switch" {
		t.Fatalf("post %d: %v", code, out)
	}
	if n := one1(t, pool, `select count(*)::text from jobs where kind = 'synthesis' and subject->>'bundle_id' = $1`, s.bundle); n != "0" {
		t.Fatalf("queued under the kill switch: %s", n)
	}
	if got := one1(t, pool, `select status from run_bundles where id = $1`, s.bundle); got != "failed" {
		t.Fatal(got)
	}
}

func TestRetryRefusesWhileTheDeepDiveJobIsOpen(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	s := seedDeepDive(t, pool, "Retry Open", true)
	if _, err := pool.Exec(context.Background(), `update jobs set status = 'queued' where id = $1`, s.job); err != nil {
		t.Fatal(err)
	}
	code, out := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "failed_roles"})
	if code != http.StatusConflict || out["reason"] != "duplicate" || out["open"] == nil {
		t.Fatalf("post %d: %v", code, out)
	}
	if code, out := call(t, srv, http.MethodPost, "/api/bundles/"+s.bundle+"/retry", map[string]any{"step": "everything"}); code != http.StatusBadRequest {
		t.Fatalf("bad step %d: %v", code, out)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/bundles/not-a-uuid/retry", nil); code != http.StatusNotFound {
		t.Fatalf("bad id %d", code)
	}
	if code, _ := call(t, srv, http.MethodPost, "/api/bundles/00000000-0000-0000-0000-000000000000/retry", nil); code != http.StatusNotFound {
		t.Fatalf("no bundle %d", code)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/bundles/"+s.bundle+"/retry", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token %d", resp.StatusCode)
	}
}

func seedCandidate(t *testing.T, pool *pgxpool.Pool, status string, gatePassed bool) (cand, run string) {
	t.Helper()
	tag := fmt.Sprintf("%d%04d", time.Now().UnixNano()%1e9, rand.Intn(10000))
	cand = one1(t, pool, `insert into candidates (chain, identifier, name, feed, kind, status, gate_passed)
		values ('solana', $1, 'Retry Candidate', 'test', 'token', $2, $3) returning id::text`, "MINTR"+tag, status, gatePassed)
	return cand, ""
}

func TestRetryScoutOnADroppedCandidate(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	cand, _ := seedCandidate(t, pool, "dropped", true)
	job := one1(t, pool, `insert into jobs (kind, subject, priority, status, finished_at) values ('scout', jsonb_build_object('candidate_id', $1::text), 1, 'done', now())
		returning id::text`, cand)
	run := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, finished_at) values (gen_random_uuid(), $1, 'done', 'deepseek-flash', 'scout-v2', now())
		returning id::text`, job)
	code, p := call(t, srv, http.MethodGet, "/api/runs/"+run+"/retry", nil)
	if code != http.StatusOK || p["step"] != "scout" || p["retryable"] != true || p["candidate_id"] != cand {
		t.Fatalf("preview %d: %v", code, p)
	}
	code, res := call(t, srv, http.MethodPost, "/api/runs/"+run+"/retry", nil)
	if code != http.StatusAccepted {
		t.Fatalf("post %d: %v", code, res)
	}
	if got := one1(t, pool, `select status from candidates where id = $1`, cand); got != "gated" {
		t.Fatal(got)
	}
	if n := one1(t, pool, `select count(*)::text from jobs where kind = 'scout' and status = 'queued' and subject->>'candidate_id' = $1`, cand); n != "1" {
		t.Fatal(n)
	}
	if code, out := call(t, srv, http.MethodPost, "/api/runs/"+run+"/retry", nil); code != http.StatusConflict || out["reason"] != "duplicate" {
		t.Fatalf("duplicate %d: %v", code, out)
	}
	r, _ := res["retry"].(map[string]any)
	if code, _ := call(t, srv, http.MethodPost, "/api/retries/"+fmt.Sprint(r["id"])+"/undo", nil); code != http.StatusOK {
		t.Fatalf("undo %d", code)
	}
	if got := one1(t, pool, `select status from candidates where id = $1`, cand); got != "dropped" {
		t.Fatal(got)
	}
}

func TestRetryGateOnACandidateItDropped(t *testing.T) {
	pool, srv := retrySrv(t)
	quiet(t, pool)
	cand, _ := seedCandidate(t, pool, "dropped", false)
	job := one1(t, pool, `insert into jobs (kind, subject, priority, status, finished_at) values ('gate', jsonb_build_object('candidate_id', $1::text), 0, 'done', now())
		returning id::text`, cand)
	run := one1(t, pool, `insert into runs (id, job_id, status, model, prompt_version, finished_at, cost_usd, turns) values (gen_random_uuid(), $1, 'done', 'code:gate', 'gate-v1', now(), 0, 0)
		returning id::text`, job)
	if _, err := pool.Exec(context.Background(), `update candidates set gate_run_id = $1 where id = $2`, run, cand); err != nil {
		t.Fatal(err)
	}
	code, p := call(t, srv, http.MethodGet, "/api/runs/"+run+"/retry", nil)
	if code != http.StatusOK || p["step"] != "gate" || p["free"] != true || p["retryable"] != true {
		t.Fatalf("preview %d: %v", code, p)
	}
	if !strings.Contains(fmt.Sprint(p["sentence"]), "no AI cost") {
		t.Fatal(p["sentence"])
	}
	code, res := call(t, srv, http.MethodPost, "/api/runs/"+run+"/retry", nil)
	if code != http.StatusAccepted {
		t.Fatalf("post %d: %v", code, res)
	}
	if got := one1(t, pool, `select status from candidates where id = $1`, cand); got != "new" {
		t.Fatal(got)
	}
	if code, out := call(t, srv, http.MethodPost, "/api/runs/"+run+"/retry", nil); code != http.StatusConflict || out["reason"] != "duplicate" {
		t.Fatalf("duplicate %d: %v", code, out)
	}
	// the scout is not the step for a candidate the gate dropped
	r, _ := res["retry"].(map[string]any)
	if code, _ := call(t, srv, http.MethodPost, "/api/retries/"+fmt.Sprint(r["id"])+"/undo", nil); code != http.StatusOK {
		t.Fatalf("undo %d", code)
	}
	if got := one1(t, pool, `select status from candidates where id = $1`, cand); got != "dropped" {
		t.Fatal(got)
	}
}
