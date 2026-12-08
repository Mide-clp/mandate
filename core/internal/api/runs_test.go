package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
	"github.com/mide-clp/mandate/internal/testkit"
)

const runsWorkerToken = "test-internal-token-not-a-secret"

type runsFix struct {
	t     *testing.T
	s     *store.Store
	srv   *Server
	h     http.Handler
	st    *station.Station
	team  store.Team
	other store.Team
	pool  *pgxpool.Pool
}

func runsSetup(t *testing.T, opts ...func(*Server)) *runsFix {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir := testkit.Dir()
	sc, err := testkit.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	home, err := testkit.Team(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 8, 5, 0, 0, time.UTC)
	runner := &check.Runner{Store: s, Chain: &testkit.Chain{Dir: dir}, CG: testkit.CG(dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := runner.Run(ctx, home, "scheduled"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
	}
	other, err := s.CreateTeam(ctx, "Other Team", "MuLtisigOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOOO", 0, "placeholder")
	if err != nil {
		t.Fatal(err)
	}
	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803")
	srv := &Server{Store: s, Guard: guard, Runner: runner, Chain: &testkit.Chain{Dir: dir}, CheckMinutes: 60,
		Mode:          func(context.Context) Mode { return Mode{Mode: "live"} },
		InternalToken: func() string { return runsWorkerToken }}
	for _, o := range opts {
		o(srv)
	}
	st := UseRuns(ctx, srv, 0)
	return &runsFix{t: t, s: s, srv: srv, h: srv.Handler(), st: st, team: home, other: other, pool: pool}
}

// post calls an internal route as the worker.
func (f *runsFix) post(path string, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+runsWorkerToken)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (f *runsFix) get(path string) (int, map[string]any) {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer test-operator-token-not-a-secret")
	if !strings.Contains(path, "team=") && !strings.HasPrefix(path, "/api/t/") {
		req.Header.Set("X-Mandate-Team", strconv.FormatInt(f.team.ID, 10)) // the operator names the scenario's team
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func num(v any) int64 { f, _ := v.(float64); return int64(f) }

// claimed opens the run and claims it as the worker.
func (f *runsFix) claimed() (team, runID int64, sessions map[string]int64) {
	f.t.Helper()
	if _, err := f.st.Tick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	code, out := f.post("/internal/runs/claim", nil)
	if code != 200 {
		f.t.Fatalf("claim: %d %v", code, out)
	}
	team = num(out["team_id"])
	run := out["run"].(map[string]any)
	runID = num(run["id"])
	sessions = map[string]int64{}
	for _, x := range out["sessions"].([]any) {
		m := x.(map[string]any)
		sessions[m["role"].(string)] = num(m["id"])
	}
	if team != f.team.ID || len(sessions) != 4 || run["line_number"] != float64(2) {
		f.t.Fatalf("claim reply: %v", out)
	}
	return
}

// step runs one tool through begin, call and end, and returns the fact ids.
func (f *runsFix) step(team, runID, sessionID int64, seq int, tool string, args map[string]any) ([]int64, map[string]any) {
	f.t.Helper()
	refs := map[string]any{"team_id": team, "run_id": runID, "session_id": sessionID}
	code, begin := f.post("/internal/tool_calls", merge(refs, map[string]any{"seq": seq, "tool": tool, "input": args}))
	if code != 200 {
		f.t.Fatalf("begin %s: %d %v", tool, code, begin)
	}
	code, ans := f.post("/internal/tools/"+tool, merge(refs, map[string]any{"args": args}))
	if code != 200 {
		f.t.Fatalf("tool %s: %d %v", tool, code, ans)
	}
	var ids []int64
	for _, x := range ans["facts"].([]any) {
		ids = append(ids, num(x.(map[string]any)["id"]))
	}
	if code, out := f.post(fmt.Sprintf("/internal/tool_calls/%d", num(begin["id"])), map[string]any{"team_id": team, "ok": true,
		"result_excerpt": "ok", "fact_ids": ids, "ms": 5}); code != 200 {
		f.t.Fatalf("end %s: %d %v", tool, code, out)
	}
	return ids, ans
}

func merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func TestRunProposesViaWorker(t *testing.T) {
	f := runsSetup(t)
	team, runID, sess := f.claimed()
	if code, out := f.post(fmt.Sprintf("/internal/sessions/%d/start", sess["token"]), map[string]any{"team_id": team}); code != 200 {
		t.Fatalf("start: %d %v", code, out)
	}
	holdings, _ := f.step(team, runID, sess["token"], 1, "vault_holdings", map[string]any{})
	if len(holdings) == 0 {
		t.Fatal("vault_holdings returned no facts")
	}
	_, plansAns := f.step(team, runID, sess["token"], 2, "candidate_plans", map[string]any{})
	var planID int64
	for _, x := range plansAns["plans"].([]any) {
		p := x.(map[string]any)
		if p["within_caps"] == true && planID == 0 {
			planID = num(p["id"])
		}
	}
	if planID == 0 {
		t.Fatalf("no plan within caps: %v", plansAns["text"])
	}
	// A mint outside the vault is refused.
	code, out := f.post("/internal/tools/token_info", map[string]any{"team_id": team, "run_id": runID, "session_id": sess["token"],
		"args": map[string]any{"mint": "PLACEHOLDERmintNotInTheVault"}})
	if code != 422 {
		t.Fatalf("outside mint: %d %v", code, out)
	}
	// Claims: one citing a fact the run fetched is kept, one citing an unknown fact is dropped.
	code, out = f.post(fmt.Sprintf("/internal/runs/%d/claims", runID), map[string]any{"team_id": team, "session_id": sess["token"],
		"claims": []map[string]any{
			{"text": "The token is the largest holding.", "kind": "price", "supports": true, "fact_ids": []int64{holdings[0]}},
			{"text": "Made up.", "kind": "flow", "supports": true, "fact_ids": []int64{999999}},
		}})
	if code != 200 || len(out["kept"].([]any)) != 1 || out["dropped"] != float64(1) {
		t.Fatalf("claims: %d %v", code, out)
	}
	claimID := num(out["kept"].([]any)[0])
	if code, out := f.post(fmt.Sprintf("/internal/runs/%d/attacks", runID), map[string]any{"team_id": team,
		"attacks": []map[string]any{{"claim_id": claimID, "verdict": "weakened", "reason": "The move may be market-wide.", "fact_ids": []int64{}}}}); code != 200 || len(out["kept"].([]any)) != 1 {
		t.Fatalf("attacks: %d %v", code, out)
	}
	if code, out := f.post("/internal/costs", map[string]any{"team_id": team, "run_id": runID, "session_id": sess["token"],
		"role": "token", "model": "test-model", "tokens_in": 100, "tokens_out": 50, "usd": 0.01}); code != 200 {
		t.Fatalf("cost: %d %v", code, out)
	}
	memo := map[string]any{"decision": "propose", "headline": "Sell part of the largest holding.", "plan_id": planID,
		"paragraphs": []map[string]any{{"n": 1, "heading": "Finding", "text": fmt.Sprintf("The vault total is {fact:%d}.", holdings[0]), "fact_ids": []int64{holdings[0]}}}}
	code, out = f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": memo})
	if code != 200 || out["ok"] != true || out["status"] != "done" {
		t.Fatalf("memo: %d %v", code, out)
	}
	ready, err := station.ReadyToFile(context.Background(), f.s, team)
	if err != nil || len(ready) != 1 || ready[0].Plan.ID != planID {
		t.Fatalf("ready to file: %v %v", ready, err)
	}
	code, run := f.get(fmt.Sprintf("/api/runs/%d", runID))
	if code != 200 || run["stamp"] != "proposed" || run["memo"] == nil || len(run["roles"].([]any)) != 4 || run["score"] == nil {
		t.Fatalf("run page: %d %v", code, run)
	}
	req := httptest.NewRequest("GET", "/api/decisions", nil)
	req.Header.Set("Authorization", "Bearer test-operator-token-not-a-secret")
	req.Header.Set("X-Mandate-Team", strconv.FormatInt(f.team.ID, 10))
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var ds []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ds); rec.Code != 200 || err != nil || len(ds) == 0 {
		t.Fatalf("decisions: %d %s", rec.Code, rec.Body.String())
	}
	// the suggested sale carries the investigation's own reasons, figures
	// written out, with its sources and date
	g := &suggest.Suggester{Store: f.s}
	sid, err := g.Sell(context.Background(), ready[0])
	if err != nil || sid == 0 {
		t.Fatalf("sell: %d %v", sid, err)
	}
	sg, _ := f.s.Suggestion(context.Background(), team, sid)
	var card suggest.Card
	_ = json.Unmarshal(sg.Card, &card)
	if card.Why == nil || !strings.HasPrefix(card.Why.Text, "Sell part of the largest holding. The vault total is ") || strings.Contains(card.Why.Text, "{fact:") ||
		len(card.Why.Sources) == 0 || card.Why.From != fmt.Sprintf("run:%d", runID) || sg.Reason != card.Why.Text {
		t.Fatalf("why: %+v reason %q", card.Why, sg.Reason)
	}
}

func TestMemoWithUnsourcedNumberIsHeld(t *testing.T) {
	f := runsSetup(t)
	team, runID, _ := f.claimed()
	memo := map[string]any{"decision": "decline", "headline": "Wait.",
		"paragraphs": []map[string]any{{"n": 1, "heading": "Finding", "text": "The pool holds $123,456 of depth.", "fact_ids": []int64{}}}}
	code, out := f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": memo})
	if code != 200 || out["retry"] != true {
		t.Fatalf("first memo: %d %v", code, out)
	}
	code, out = f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": memo})
	if code != 200 || out["status"] != "held" || out["ok"] != false {
		t.Fatalf("second memo: %d %v", code, out)
	}
	run, _ := f.s.Run(context.Background(), team, runID)
	if run.Status != "held" {
		t.Fatalf("run %s, want held", run.Status)
	}
	var kind string
	_ = f.pool.QueryRow(context.Background(), `select kind from mandate.decision where run_id = $1 order by id desc limit 1`, runID).Scan(&kind)
	if kind != "held" {
		t.Fatalf("decision %q, want held", kind)
	}
}

func TestThinPoolEndsDeclined(t *testing.T) {
	f := runsSetup(t)
	ctx := context.Background()
	// Thin every pool in the latest check's inputs before the run is sized.
	if _, err := f.pool.Exec(ctx, `update mandate."check" set inputs = jsonb_set(inputs, '{Pools}',
		(select coalesce(jsonb_agg(jsonb_set(jsonb_set(p, '{ReserveUSD}', '2000'), '{Volume24hUSD}', '500')), '[]'::jsonb)
		 from jsonb_array_elements(inputs->'Pools') p)) where team_id = $1`, f.team.ID); err != nil {
		t.Fatal(err)
	}
	team, runID, _ := f.claimed()
	plans, _ := f.s.Plans(ctx, team, runID)
	for _, p := range plans {
		if p.WithinCaps {
			t.Fatalf("plan %s fits a thin pool: %s", p.Label, p.Sentence)
		}
	}
	// A memo that proposes anyway is refused (no plan within caps), then held on the second try.
	if len(plans) > 0 {
		bad := map[string]any{"decision": "propose", "headline": "Sell.", "plan_id": plans[0].ID,
			"paragraphs": []map[string]any{{"n": 1, "heading": "Decision", "text": "Sell now.", "fact_ids": []int64{}}}}
		code, out := f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": bad})
		if code != 200 || out["retry"] != true {
			t.Fatalf("proposing on a thin pool: %d %v", code, out)
		}
	}
	decline := map[string]any{"decision": "decline", "headline": "The only pool is too thin to sell into.",
		"paragraphs": []map[string]any{{"n": 1, "heading": "Decision", "text": "No trade fits within the caps.", "fact_ids": []int64{}}}}
	code, out := f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": team, "memo": decline})
	if code != 200 || out["status"] != "done" {
		t.Fatalf("decline: %d %v", code, out)
	}
	run, _ := f.s.Run(ctx, team, runID)
	b, _ := f.s.Breach(ctx, team, *run.BreachID)
	if run.Decision == nil || *run.Decision != "decline" || b.Exit == nil || *b.Exit != "declined" {
		t.Fatalf("run %v breach exit %v", run.Decision, b.Exit)
	}
}

func TestRunsTeamScopedAndPaused(t *testing.T) {
	f := runsSetup(t)
	ctx := context.Background()
	// Investigate paused: the run opens later, nothing is claimed.
	if err := f.s.SetSetting(ctx, f.team.ID, "pause_investigate", true, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.post("/internal/runs/claim", nil); code != 204 {
		t.Fatalf("claim while paused: %d", code)
	}
	if err := f.s.SetSetting(ctx, f.team.ID, "pause_investigate", false, "test"); err != nil {
		t.Fatal(err)
	}
	team, runID, sess := f.claimed()
	other := f.other.ID
	// Another team's id cannot touch this run, its sessions or its tools.
	for _, c := range []struct {
		path string
		body map[string]any
	}{
		{fmt.Sprintf("/internal/sessions/%d/start", sess["memo"]), map[string]any{"team_id": other}},
		{fmt.Sprintf("/internal/runs/%d/claims", runID), map[string]any{"team_id": other, "claims": []any{}}},
		{fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"team_id": other, "memo": map[string]any{"decision": "decline"}}},
		{"/internal/tools/vault_holdings", map[string]any{"team_id": other, "run_id": runID, "session_id": sess["token"], "args": map[string]any{}}},
		{"/internal/tool_calls", map[string]any{"team_id": other, "run_id": runID, "session_id": sess["token"], "seq": 1, "tool": "x"}},
		{"/internal/costs", map[string]any{"team_id": other, "run_id": runID, "role": "token", "usd": 0.01}},
	} {
		if code, out := f.post(c.path, c.body); code != 404 {
			t.Fatalf("%s as another team: %d %v", c.path, code, out)
		}
	}
	// A write without a team is refused.
	if code, _ := f.post(fmt.Sprintf("/internal/runs/%d/memo", runID), map[string]any{"memo": map[string]any{}}); code != 400 {
		t.Fatalf("memo without team_id: %d", code)
	}
	// Without the worker's token the internal routes refuse.
	req := httptest.NewRequest("POST", "/internal/runs/claim", nil)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("claim without token: %d", rec.Code)
	}
	// The team's own controls.
	code, out := f.get(fmt.Sprintf("/internal/controls?team_id=%d", team))
	if code != 401 { // the operator's bearer is not the worker's
		t.Fatalf("controls with the operator's token: %d %v", code, out)
	}
}
