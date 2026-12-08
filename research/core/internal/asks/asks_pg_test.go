package asks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

const testToken = "test-token-not-a-secret"

// The settings these tests flip; each is put back as it was.
var touched = []string{"asks_enabled", "budget_asks", "kill_switch", "pause_all", "asks_cap_usd", "asks_cap_fresh_usd"}

type fx struct {
	t                *testing.T
	ctx              context.Context
	pool             *pgxpool.Pool
	url              string
	coin, beta, them string
}

func setup(t *testing.T) *fx {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	f := &fx{t: t, ctx: ctx, pool: pool}
	saved := map[string][]byte{}
	for _, k := range touched {
		var v []byte
		if pool.QueryRow(ctx, `select value from settings where key = $1`, k).Scan(&v) == nil {
			saved[k] = v
		}
	}
	tag := fmt.Sprintf("%d", time.Now().UnixNano()%1e9)
	f.coin = f.one(`insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Example Coin]', 'EXC', 'candidate') returning id::text`, "example-coin-"+tag)
	f.beta = f.one(`insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, '[Example Beta]', 'EXB', 'watchlist') returning id::text`, "example-beta-"+tag)
	f.them = f.one(`insert into subjects (kind, identifier, name, status) values ('theme', $1, '[Example Theme]', 'theme') returning id::text`, "example-theme-"+tag)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from cost_ledger where job_id in (select id from jobs where kind = 'asset_ask')`)
		_, _ = pool.Exec(ctx, `delete from asset_asks where subject_id = any($1::uuid[])`, []string{f.coin, f.beta, f.them})
		_, _ = pool.Exec(ctx, `delete from jobs where kind = 'asset_ask'`)
		_, _ = pool.Exec(ctx, `delete from subjects where id = any($1::uuid[])`, []string{f.coin, f.beta, f.them})
		for _, k := range touched {
			if v, ok := saved[k]; ok {
				_, _ = pool.Exec(ctx, `insert into settings (key, value) values ($1, $2) on conflict (key) do update set value = excluded.value`, k, v)
			} else {
				_, _ = pool.Exec(ctx, `delete from settings where key = $1`, k)
			}
		}
	})
	f.exec(`delete from cost_ledger where job_id in (select id from jobs where kind = 'asset_ask')`)
	f.exec(`update asset_asks set status = 'cancelled' where status in ('queued', 'running')`)
	f.set("asks_enabled", `true`)
	f.set("kill_switch", `false`)
	f.set("pause_all", `{"paused": false}`)
	f.set("budget_asks", `{"usd": 1.0, "by": "mandate"}`)
	f.exec(`delete from settings where key in ('asks_cap_usd', 'asks_cap_fresh_usd')`)
	guard := authz.New(testToken, authz.PGStore{Pool: pool})
	mux := http.NewServeMux()
	RegisterRoutes(mux, pool, guard)
	srv := httptest.NewServer(guard.Middleware(mux))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) one(sql string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *fx) set(key, value string) {
	f.t.Helper()
	f.exec(`insert into settings (key, value) values ($1, $2::jsonb) on conflict (key) do update set value = excluded.value`, key, value)
}

func (f *fx) do(method, path string, body any, bearer bool) (int, map[string]any) {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, f.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+testToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func errOf(out map[string]any) string { return fmt.Sprint(out["error"]) }

// spend puts today's Asks spend at usd, on a finished asset_ask job.
func (f *fx) spend(usd float64) {
	f.exec(`delete from cost_ledger where job_id in (select id from jobs where kind = 'asset_ask')`)
	job := f.one(`insert into jobs (kind, subject, status) values ('asset_ask', '{}', 'done') returning id::text`)
	f.exec(`insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd) values ($1, 'other', 'deepseek', 'm', now(), '{}', $2)`, job, usd)
}

func TestPGAskValidatesAndNeedsTheToken(t *testing.T) {
	f := setup(t)
	path := "/api/subjects/" + f.coin + "/asks"
	if code, _ := f.do("POST", path, map[string]any{"question": "Upside against downside?"}, false); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Fatalf("a write without the token: %d", code)
	}
	for _, c := range []struct {
		body map[string]any
		code int
		want string
	}{
		{map[string]any{"question": "   "}, 400, "Type a question first."},
		{map[string]any{"question": strings.Repeat("a", 1001)}, 400, "1001 characters"},
		{map[string]any{"question": "Compare?", "compare_subject_id": f.coin}, 400, "different asset"},
		{map[string]any{"question": "Compare?", "compare_subject_id": "00000000-0000-4000-8000-000000000000"}, 400, "not found"},
		{map[string]any{"question": "Compare?", "compare_subject_id": f.them}, 400, "not found"},
	} {
		code, out := f.do("POST", path, c.body, true)
		if code != c.code || !strings.Contains(errOf(out), c.want) {
			t.Fatalf("%v: %d %v", c.body, code, out)
		}
	}
	if code, _ := f.do("POST", "/api/subjects/00000000-0000-4000-8000-000000000000/asks", map[string]any{"question": "x"}, true); code != 404 {
		t.Fatalf("unknown asset %d", code)
	}
	if code, out := f.do("POST", "/api/subjects/"+f.them+"/asks", map[string]any{"question": "x"}, true); code != 400 || !strings.Contains(errOf(out), "theme") {
		t.Fatalf("theme %d %v", code, out)
	}
	if n := f.one(`select count(*)::text from jobs where kind = 'asset_ask' and status = 'queued'`); n != "0" {
		t.Fatalf("a refused question queued %s jobs", n)
	}
}

func TestPGAskQueuesOneJobAndRefusesASecondWhileOpen(t *testing.T) {
	f := setup(t)
	path := "/api/subjects/" + f.coin + "/asks"
	q := "  Research this coin and compare the upside   with the downside risk  "
	code, out := f.do("POST", path, map[string]any{"question": q, "compare_subject_id": f.beta}, true)
	if code != http.StatusCreated {
		t.Fatalf("ask %d %v", code, out)
	}
	ask := out["ask"].(map[string]any)
	if ask["question"] != "Research this coin and compare the upside with the downside risk" || ask["fresh"] != true || ask["cap_usd"] != 0.4 ||
		ask["compare_name"] != "[Example Beta]" || ask["state"] != "Waiting to be answered" {
		t.Fatalf("stored %v", ask)
	}
	if ask["est_cost_usd"] != 0.12 || out["line"] != "Question sent. The answer will appear on this page." {
		t.Fatalf("estimate %v %v", ask["est_cost_usd"], out["line"])
	}
	// one job in the operator's lane, carrying the question's id and fresh switch only
	var kind, by string
	var prio int
	var subj map[string]any
	if err := f.pool.QueryRow(f.ctx, `select kind, queued_by, priority, subject from jobs where id::text = $1`, out["job_id"]).Scan(&kind, &by, &prio, &subj); err != nil {
		t.Fatal(err)
	}
	if kind != "asset_ask" || by != "you" || prio != 3 || subj["ask_id"] != ask["id"] || subj["fresh"] != true {
		t.Fatalf("job %s %s %d %v", kind, by, prio, subj)
	}
	code, out = f.do("POST", path, map[string]any{"question": "Again?", "fresh": false}, true)
	if code != http.StatusConflict || !strings.Contains(errOf(out), "still being answered") {
		t.Fatalf("second while open: %d %v", code, out)
	}
	// the list says one is open, and why a queued question waits
	f.set("pause_all", `{"paused": true}`)
	code, out = f.do("GET", path, nil, false)
	asks := out["asks"].([]any)
	if code != 200 || out["open"] != true || len(asks) != 1 || asks[0].(map[string]any)["held"] != "Mandate is not answering questions right now, so it waits." {
		t.Fatalf("list %d %v", code, out)
	}
	if out["quote"].(map[string]any)["ready"] != false {
		t.Fatal("ready while everything is paused")
	}
	f.set("pause_all", `{"paused": false}`)
	// a plain question on another asset goes in, at its own cap
	code, out = f.do("POST", "/api/subjects/"+f.beta+"/asks", map[string]any{"question": "Is now a good entry?", "fresh": false}, true)
	if code != http.StatusCreated || out["ask"].(map[string]any)["cap_usd"] != 0.1 || out["ask"].(map[string]any)["fresh"] != false {
		t.Fatalf("plain %d %v", code, out)
	}
}

func TestPGAskOffOrOverBudgetIsRefusedPlainly(t *testing.T) {
	f := setup(t)
	path := "/api/subjects/" + f.coin + "/asks"
	f.set("asks_enabled", `false`)
	code, out := f.do("POST", path, map[string]any{"question": "Upside?"}, true)
	if code != http.StatusConflict || !strings.Contains(errOf(out), "not answering questions") || strings.Contains(errOf(out), "Settings") {
		t.Fatalf("off: %d %v", code, out)
	}
	_, out = f.do("GET", path, nil, false)
	quote := out["quote"].(map[string]any)
	if quote["ready"] != false || quote["fix"] != "wait" || !strings.Contains(fmt.Sprint(quote["line"]), "not answering questions") {
		t.Fatalf("off quote %v", quote)
	}
	f.set("asks_enabled", `true`)
	f.set("budget_asks", `{"usd": 0}`)
	if code, out = f.do("POST", path, map[string]any{"question": "Upside?"}, true); code != http.StatusConflict || !strings.Contains(errOf(out), "not answering questions today") {
		t.Fatalf("$0 budget: %d %v", code, out)
	}
	// $0.20 left: a fresh question ($0.40 cap) is refused, a plain one ($0.10) goes in
	f.set("budget_asks", `{"usd": 1.0}`)
	f.spend(0.80)
	code, out = f.do("POST", path, map[string]any{"question": "Upside?", "fresh": true}, true)
	if code != http.StatusConflict || !strings.Contains(errOf(out), "answered all the questions it can today") || strings.Contains(errOf(out), "budget") {
		t.Fatalf("fresh over the budget: %d %v", code, out)
	}
	if code, out = f.do("POST", path, map[string]any{"question": "Upside?", "fresh": false}, true); code != http.StatusCreated {
		t.Fatalf("plain within the budget: %d %v", code, out)
	}
	// the kill switch refuses before anything is queued
	f.exec(`update asset_asks set status = 'cancelled' where subject_id = $1::uuid`, f.coin)
	f.set("kill_switch", `true`)
	if code, out = f.do("POST", path, map[string]any{"question": "Upside?", "fresh": false}, true); code != http.StatusConflict || !strings.Contains(errOf(out), "not answering questions right now") {
		t.Fatalf("kill switch: %d %v", code, out)
	}
	f.set("kill_switch", `false`)
	// $0.05 left: below one question's cap, the quote says so and a question waits with the reason
	f.spend(0.95)
	_, out = f.do("GET", path, nil, false)
	if q := out["quote"].(map[string]any); q["ready"] != false || !strings.Contains(fmt.Sprint(q["line"]), "answered all the questions it can today") {
		t.Fatalf("low quote %v", q)
	}
	f.exec(`insert into asset_asks (subject_id, question, fresh, cap_usd) values ($1::uuid, 'Waiting?', false, 0.10)`, f.coin)
	_, out = f.do("GET", path, nil, false)
	held := fmt.Sprint(out["asks"].([]any)[0].(map[string]any)["held"])
	if !strings.HasPrefix(held, "Mandate has answered all the questions it can today, so it waits until") {
		t.Fatalf("held %q", held)
	}
}

func TestPGProposalsAreDecidedNeverRun(t *testing.T) {
	f := setup(t)
	ask := f.one(`insert into asset_asks (subject_id, question, fresh, cap_usd, status, answer, cost_usd, model)
		values ($1::uuid, 'Upside against downside?', false, 0.10, 'done', $2, 0.031, 'recorded/fake') returning id::text`, f.coin,
		`{"answer": "[Answer]", "ratio_line": "About 2.4x more upside than downside on these numbers."}`)
	for i, a := range []string{"watch", "buy", "add_condition"} {
		f.exec(`insert into asset_ask_proposals (ask_id, seq, action, subject_id, title, reason, detail) values ($1::uuid, $2, $3, $4::uuid, '[Title]', '[Reason]', '{}')`,
			ask, i+1, a, f.coin)
	}
	f.exec(`insert into asset_ask_proposals (ask_id, seq, action, subject_id, title, reason, created_at) values ($1::uuid, 4, 'close', $2::uuid, '[Old]', '[Reason]', now() - interval '8 days')`,
		ask, f.coin)
	base := "/api/asks/" + ask + "/proposals/"
	if code, _ := f.do("POST", base+"1/decide", map[string]any{"decision": "accept"}, false); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Fatalf("a decision without the token: %d", code)
	}
	code, out := f.do("POST", base+"1/decide", map[string]any{"decision": "accept"}, true)
	next, _ := out["next"].(map[string]any)
	if code != 200 || out["proposal"].(map[string]any)["status"] != "accepted" || next["watch"] != true {
		t.Fatalf("accept watch %d %v", code, out)
	}
	if f.one(`select status from subjects where id = $1::uuid`, f.coin) != "candidate" {
		t.Fatal("accepting a watch proposal moved the asset: only the operator's own Add to watchlist may")
	}
	code, out = f.do("POST", base+"2/decide", map[string]any{"decision": "accept"}, true)
	if code != 200 || out["next"].(map[string]any)["href"] != "/portfolio" || !strings.Contains(fmt.Sprint(out["line"]), "Nothing is bought") {
		t.Fatalf("accept buy %d %v", code, out)
	}
	if code, out = f.do("POST", base+"3/decide", map[string]any{"decision": "deny"}, true); code != 200 || out["line"] != "Denied. Nothing changes." {
		t.Fatalf("deny %d %v", code, out)
	}
	if code, out = f.do("POST", base+"3/decide", map[string]any{"decision": "accept"}, true); code != http.StatusConflict || !strings.Contains(errOf(out), "already denied") {
		t.Fatalf("twice %d %v", code, out)
	}
	if code, out = f.do("POST", base+"4/decide", map[string]any{"decision": "accept"}, true); code != http.StatusConflict || !strings.Contains(errOf(out), "expired") {
		t.Fatalf("expired %d %v", code, out)
	}
	if code, _ = f.do("POST", base+"9/decide", map[string]any{"decision": "accept"}, true); code != 404 {
		t.Fatalf("unknown step %d", code)
	}
	if code, _ = f.do("POST", base+"1/decide", map[string]any{"decision": "maybe"}, true); code != 400 {
		t.Fatalf("a third word %d", code)
	}
	// the answer reads back with its decisions
	code, out = f.do("GET", "/api/asks/"+ask, nil, false)
	ps := out["proposals"].([]any)
	if code != 200 || out["state"] != "Answered" || len(ps) != 4 || ps[0].(map[string]any)["status"] != "accepted" || ps[3].(map[string]any)["status"] != "expired" ||
		out["answer"].(map[string]any)["ratio_line"] != "About 2.4x more upside than downside on these numbers." {
		t.Fatalf("one %d %v", code, out)
	}
	if code, _ = f.do("GET", "/api/asks/00000000-0000-4000-8000-000000000000", nil, false); code != 404 {
		t.Fatalf("unknown ask %d", code)
	}
}

func TestPGASameQuestionTheSameDayIsAnsweredFromTheFirstAnswer(t *testing.T) {
	f := setup(t)
	now := time.Now().UTC()
	// an answer given today
	f.one(`insert into asset_asks (subject_id, question, fresh, status, cap_usd, answer, model, cost_usd, finished_at)
		values ($1::uuid, 'What could break it?', true, 'done', 0.25, '{"summary":"[Example answer]"}', 'm', 0.12, $2) returning id::text`, f.coin, now)
	got, err := Create(f.ctx, f.pool, f.coin, Input{Question: "  what could   break it "}, now)
	if err != nil || got == nil || got.Ask == nil {
		t.Fatalf("a repeated question was not answered: %v", err)
	}
	if got.JobID != "" || got.Ask.Status != "done" {
		t.Fatalf("a repeated question started work: job %q, status %q", got.JobID, got.Ask.Status)
	}
	var n int
	var cost float64
	if err := f.pool.QueryRow(f.ctx, `select count(*)::int, coalesce(sum(cost_usd), 0)::float8 from asset_asks where subject_id = $1::uuid`, f.coin).Scan(&n, &cost); err != nil || n != 2 || cost != 0.12 {
		t.Fatalf("rows %d, cost %v, err %v: want 2 rows and no new cost", n, cost, err)
	}
	// a different question is not answered from it
	if other, err := Create(f.ctx, f.pool, f.coin, Input{Question: "Who holds it?"}, now); err == nil && other.JobID == "" {
		t.Fatal("a new question was answered without any work")
	}
}

// A question the AI service turned away says when it is tried again.
func TestPGABusyServiceSaysWhenItTriesAgain(t *testing.T) {
	f := setup(t)
	job := f.one(`insert into jobs (kind, subject, status, error, not_before) values ('asset_ask', '{}', 'queued',
		'waiting: provider outage', now() + interval '2 minutes') returning id::text`)
	t.Cleanup(func() { _, _ = f.pool.Exec(f.ctx, `delete from jobs where id = $1::uuid`, job) })
	f.exec(`insert into asset_asks (subject_id, question, fresh, cap_usd, job_id) values ($1::uuid, 'Busy?', false, 0.10, $2::uuid)`, f.coin, job)
	_, out := f.do("GET", "/api/subjects/"+f.coin+"/asks", nil, false)
	a := out["asks"].([]any)[0].(map[string]any)
	if a["retry_at"] == nil || !strings.Contains(fmt.Sprint(a["held"]), "Mandate tries again at ") {
		t.Fatalf("held %q retry_at %v", a["held"], a["retry_at"])
	}
}
