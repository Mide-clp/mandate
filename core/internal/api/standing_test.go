package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/testkit"
)

const internalToken = "test-internal-token-not-a-secret"

type standingFixture struct {
	*fixture
	svc *standing.Service
	ai  bool
}

func setupStanding(t *testing.T) *standingFixture {
	f := setup(t)
	dir := testkit.Dir()
	sf := &standingFixture{fixture: f}
	sf.svc = &standing.Service{Store: f.s, CG: testkit.CG(dir, f.s), AIOn: func() bool { return sf.ai },
		Now: func() time.Time { return time.Date(2026, 12, 2, 10, 6, 0, 0, time.UTC) }, AgentVersion: "test"}
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: f.s, Guard: guard, Chain: &testkit.Chain{Dir: dir}, CheckMinutes: 60,
		Mode:          func(context.Context) Mode { return Mode{Mode: "live"} },
		InternalToken: func() string { return internalToken }}
	RegisterStanding(srv, sf.svc)
	f.h = srv.Handler()
	return sf
}

// worker calls an internal route as the worker.
func (f *standingFixture) worker(path string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
	req.Header.Set("Authorization", "Bearer "+internalToken)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (f *standingFixture) list(path string, c *http.Cookie) (int, []any) {
	req := httptest.NewRequest("GET", path, nil)
	if c != nil {
		req.AddCookie(c)
	} else {
		req.Header.Set("Authorization", "Bearer "+operatorToken)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out []any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestReviewRoundTrip(t *testing.T) {
	f := setupStanding(t)
	if code, out := f.do("POST", "/api/reviews", "", nil, true); code != 409 || out["error"] != "no_ai" {
		t.Fatalf("review without AI: %d %v", code, out)
	}
	f.ai = true
	if code, _ := f.worker("/internal/reviews/claim", nil); code != 204 {
		t.Fatalf("empty claim: %d", code)
	}
	// The internal routes refuse anything but the worker's token.
	if code, _ := f.do("POST", "/internal/reviews/claim", "{}", nil, true); code != 401 {
		t.Fatalf("operator on internal route: %d", code)
	}
	code, out := f.do("POST", "/api/reviews", "", nil, true)
	if code != 202 {
		t.Fatalf("manual review: %d %v", code, out)
	}
	if code, _ := f.do("POST", "/api/reviews", "", nil, true); code != 409 {
		t.Fatalf("second review while one waits: %d", code)
	}
	answer := func(cite int64, note string) (int64, map[string]any) {
		code, cl := f.worker("/internal/reviews/claim", map[string]any{})
		if code != 200 {
			t.Fatalf("claim: %d %v", code, cl)
		}
		rv := cl["review"].(map[string]any)
		rid := int64(rv["id"].(float64))
		if int64(cl["team_id"].(float64)) != f.team.ID {
			t.Fatalf("claim team: %v", cl["team_id"])
		}
		dg := cl["digest"].(map[string]any)
		var items []map[string]any
		for _, h := range dg["holdings"].([]any) {
			hm := h.(map[string]any)
			it := map[string]any{"mint": hm["mint"], "instruction": "nothing", "note": "Nothing to do.", "fact_ids": []int64{}}
			if hm["symbol"] == "ORBT" {
				id := cite
				if id == 0 {
					id = int64(hm["share"].(map[string]any)["id"].(float64))
				}
				it = map[string]any{"mint": hm["mint"], "instruction": "watch", "note": note, "fact_ids": []int64{id}}
			}
			items = append(items, it)
		}
		// Another team cannot answer this review.
		if code, _ := f.worker(fmt.Sprintf("/internal/reviews/%d/answer", rid), map[string]any{"team_id": f.teamA.ID, "items": items}); code != 404 {
			t.Fatalf("answer as team A: %d", code)
		}
		code, res := f.worker(fmt.Sprintf("/internal/reviews/%d/answer", rid), map[string]any{"team_id": f.team.ID, "items": items,
			"model": "test-model", "cost_usd": 0.01})
		if code != 200 {
			t.Fatalf("answer: %d %v", code, res)
		}
		return rid, res
	}
	rid, res := answer(0, "ORBT is the largest position.")
	if res["status"] != "done" {
		t.Fatalf("good answer: %v", res)
	}
	code, out = f.do("GET", fmt.Sprintf("/api/reviews/%d", rid), "", nil, true)
	if code != 200 || out["status"] != "done" || len(out["items"].([]any)) != 4 {
		t.Fatalf("review page: %d %v", code, out)
	}
	if !strings.Contains(out["summary"].(string), "4 tokens") {
		t.Fatalf("summary: %v", out["summary"])
	}
	// A fact not in the digest holds the review.
	if code, _ := f.do("POST", "/api/reviews", "", nil, true); code != 202 {
		t.Fatalf("second manual review: %d", code)
	}
	_, res = answer(99999999, "Watch it.")
	if res["status"] != "held" {
		t.Fatalf("unsourced answer: %v", res)
	}
	// Team A sees none of the scenario team's reviews.
	a := f.session(walletA)
	if code, _ := f.do("GET", fmt.Sprintf("/api/reviews/%d", rid), "", a, false); code != 404 {
		t.Fatalf("A reads the scenario review: %d", code)
	}
	if code, list := f.list("/api/reviews", a); code != 200 || len(list) != 0 {
		t.Fatalf("A's reviews: %d %v", code, list)
	}
	// The next closer look: due one interval after the last start once one has run, none before; the route
	// names it for a team with one run and none for a team with none run yet.
	due, err := f.svc.NextDue(context.Background(), f.team.ID)
	if err != nil || due.IsZero() {
		t.Fatalf("next due after a review: %v %v", due, err)
	}
	if due, err := f.svc.NextDue(context.Background(), f.teamA.ID); err != nil || !due.IsZero() {
		t.Fatalf("next due with none run: %v %v", due, err)
	}
	if code, out := f.do("GET", "/api/reviews/next", "", nil, true); code != 200 || out["due_at"] == nil {
		t.Fatalf("next on the scenario team: %d %v", code, out)
	}
	if code, out := f.do("GET", "/api/reviews/next", "", a, false); code != 200 || out["due_at"] != nil || out["due_words"] != "" {
		t.Fatalf("next for team A: %d %v", code, out)
	}
}

func TestTemplateDraftAndAdopt(t *testing.T) {
	f := setupStanding(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update mandate.policy set status = 'retired' where team_id = $1`, f.team.ID); err != nil {
		t.Fatal(err)
	}
	code, out := f.do("POST", "/api/policy/draft", "", nil, true)
	if code != 202 || out["status"] != "ready" {
		t.Fatalf("template draft: %d %v", code, out)
	}
	did := int64(out["draft_id"].(float64))
	code, out = f.do("GET", "/api/policy/draft", "", nil, true)
	if code != 200 || out["source"] != "template" {
		t.Fatalf("draft: %d %v", code, out)
	}
	clauses := out["clauses"].([]any)
	if len(clauses) < 3 || len(clauses) > 10 {
		t.Fatalf("clauses = %d", len(clauses))
	}
	for _, c := range clauses {
		cm := c.(map[string]any)
		in := cm["input"].(map[string]any)
		rd := cm["reading"].(map[string]any)
		if cm["accepted"] != true {
			t.Fatalf("template clause refused: %v", cm)
		}
		v, ok := rd["value"].(float64)
		if !ok {
			t.Fatalf("clause without a reading: %v", cm)
		}
		if holds, _ := reading.Holds(in["op"].(string), v, in["threshold"].(float64)); !holds {
			t.Fatalf("clause does not hold today: %v", cm)
		}
	}
	// Another team cannot decide on it.
	a := f.session(walletA)
	if code, _ := f.do("PUT", fmt.Sprintf("/api/policy/draft/%d", did), `{"decisions":[{"n":1,"decision":"adopted"}]}`, a, false); code != 404 {
		t.Fatalf("A decides on the scenario draft: %d", code)
	}
	var before int
	_ = f.pool.QueryRow(ctx, `select max(version) from mandate.policy where team_id = $1`, f.team.ID).Scan(&before)
	var ds []string
	for i := range clauses {
		d := "rejected"
		if i < 2 {
			d = "adopted"
		}
		ds = append(ds, fmt.Sprintf(`{"n":%d,"decision":"%s"}`, i+1, d))
	}
	code, out = f.do("PUT", fmt.Sprintf("/api/policy/draft/%d", did), `{"decisions":[`+strings.Join(ds, ",")+`]}`, nil, true)
	if code != 200 {
		t.Fatalf("decide: %d %v", code, out)
	}
	pol := out["policy"].(map[string]any)
	if int(pol["version"].(float64)) != before+1 || len(pol["lines"].([]any)) != 2 {
		t.Fatalf("policy after adopting two: version %v (was %d), %d lines", pol["version"], before, len(pol["lines"].([]any)))
	}
	if out["draft"].(map[string]any)["status"] != "adopted" {
		t.Fatalf("draft status: %v", out["draft"])
	}
}

func TestReplayedCases(t *testing.T) {
	f := setupStanding(t)
	code, out := f.do("POST", "/api/record/cases/build", "", nil, true)
	if code != 200 {
		t.Fatalf("build: %d %v", code, out)
	}
	n := int(out["cases"].(float64))
	if n == 0 {
		t.Fatal("no case in a year of synthetic prices")
	}
	cases, err := f.s.Cases(context.Background(), f.team.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		in := standing.CaseInput(c)
		if len(in.Facts) == 0 {
			t.Fatalf("case %d has no facts", c.ID)
		}
		for _, x := range in.Facts {
			if x.At.After(c.Moment) {
				t.Fatalf("case %d shows a fact dated %s after its moment %s", c.ID, x.At, c.Moment)
			}
		}
		if strings.Contains(string(c.Input), "value_30d") || strings.Contains(string(c.Input), "outcomes") {
			t.Fatalf("case %d input carries an outcome", c.ID)
		}
	}
	// Before a run the outcomes are hidden.
	code, out = f.do("GET", "/api/record/cases", "", nil, true)
	if code != 200 || out["cases"].([]any)[0].(map[string]any)["outcomes"] != nil {
		t.Fatalf("outcomes shown before a run: %v", out["cases"])
	}
	if code, out := f.do("POST", "/api/record/cases/run", "", nil, true); code != 409 || out["error"] != "no_ai" {
		t.Fatalf("run without AI: %d %v", code, out)
	}
	f.ai = true
	code, out = f.do("POST", "/api/record/cases/run", "", nil, true)
	if code != 202 {
		t.Fatalf("run: %d %v", code, out)
	}
	runID := int64(out["run_id"].(float64))
	for i := 0; ; i++ {
		code, cl := f.worker("/internal/cases/claim", nil)
		if code == 204 {
			if i != n {
				t.Fatalf("claimed %d of %d", i, n)
			}
			break
		}
		cs := cl["case"].(map[string]any)
		if _, leak := cs["outcomes"]; leak {
			t.Fatal("the claim carries the outcomes")
		}
		cid := int64(cs["id"].(float64))
		body := map[string]any{"team_id": f.team.ID, "run_id": runID, "action": "decline", "reason": "Too thin.", "model": "test-model", "cost_usd": 0.001}
		if i == 0 && n > 1 { // one errored reply when there are several: it is stored, not scored
			body = map[string]any{"team_id": f.team.ID, "run_id": runID, "action": "escalate", "reason": "", "error": "the model timed out"}
		} else if plans := cs["plans"].([]any); i%2 == 0 && len(plans) > 0 {
			body["action"], body["plan_id"] = "propose", 1
		}
		// Another team cannot reply to it.
		wrong := map[string]any{"team_id": f.teamA.ID, "run_id": runID, "action": "decline"}
		if code, _ := f.worker(fmt.Sprintf("/internal/cases/%d/reply", cid), wrong); code != 404 {
			t.Fatalf("reply as team A: %d", code)
		}
		if code, res := f.worker(fmt.Sprintf("/internal/cases/%d/reply", cid), body); code != 200 {
			t.Fatalf("reply: %d %v", code, res)
		}
	}
	code, out = f.do("GET", "/api/record/cases", "", nil, true)
	latest := out["latest_run"].(map[string]any)
	want := n
	if n > 1 {
		want = n - 1
	}
	if latest["status"] != "done" || int(latest["total"].(float64)) != want {
		t.Fatalf("board: %v (n=%d; the errored reply is not scored)", latest, n)
	}
	if _, ok := latest["do_nothing_passed"].(float64); !ok {
		t.Fatalf("no baseline: %v", latest)
	}
	if !strings.Contains(latest["sentence"].(string), "doing nothing passed") {
		t.Fatalf("board sentence: %v", latest["sentence"])
	}
	if out["cases"].([]any)[0].(map[string]any)["outcomes"] == nil {
		t.Fatal("outcomes hidden after the run")
	}
	// Team A sees no case of the scenario team.
	a := f.session(walletA)
	if code, out := f.do("GET", "/api/record/cases", "", a, false); code != 200 || len(out["cases"].([]any)) != 0 {
		t.Fatalf("A's cases: %d %v", code, out)
	}
}

func TestReviewCadence(t *testing.T) {
	f := setupStanding(t)
	ctx := context.Background()
	// No AI key: nothing is queued.
	tk, id, err := f.svc.Tick(ctx, f.team)
	if err != nil || id != 0 || tk.Start {
		t.Fatalf("tick without AI: %v %d %v", tk, id, err)
	}
	f.ai = true
	tk, id, err = f.svc.Tick(ctx, f.team)
	if err != nil || id == 0 {
		t.Fatalf("first tick: %+v %d %v", tk, id, err)
	}
	// One waits: the next tick starts nothing.
	if _, id2, err := f.svc.Tick(ctx, f.team); err != nil || id2 != 0 {
		t.Fatalf("tick while one waits: %d %v", id2, err)
	}
	// Watch paused: no review, wakes dropped.
	if err := f.s.SetSetting(ctx, f.team.ID, "pause_watch", true, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update mandate.review set status = 'done' where team_id = $1`, f.team.ID); err != nil {
		t.Fatal(err)
	}
	if tk, id3, err := f.svc.Tick(ctx, f.team); err != nil || id3 != 0 || !tk.DropWakes {
		t.Fatalf("tick while paused: %+v %d %v", tk, id3, err)
	}
	// A team that has never been read has nothing to review.
	if _, id4, err := f.svc.Tick(ctx, f.teamA); err != nil || id4 != 0 {
		t.Fatalf("tick for an unread team: %d %v", id4, err)
	}
}

// When one signer alone can move the treasury, the closer look reads the
// team (signers, threshold, waiting time, activity, each as a fact it may
// cite) and must answer on the signers; its answer is passed on.
func TestReviewAsksOnTheSigners(t *testing.T) {
	f := setupStanding(t)
	f.ai = true
	ctx := context.Background()
	members := `[{"address":"` + walletA + `","permissions":["initiate","vote","execute"]},{"address":"` + walletB + `","permissions":["vote"]}]`
	if _, err := f.pool.Exec(ctx, `update mandate.treasury set threshold = 1, members = $2::jsonb, status = 'ok', read_at = now() where team_id = $1`,
		f.team.ID, members); err != nil {
		t.Fatal(err)
	}
	f.svc.ReadTeam = func(context.Context, string) (standing.TeamRead, error) {
		return standing.TeamRead{TimeLockSeconds: 0, Activity30d: 12, ActivityKnown: true, At: time.Now()}, nil
	}
	followed := 0
	f.svc.OnSigners = func(context.Context, int64) { followed++ }
	claim := func() (int64, map[string]any, []map[string]any) {
		if code, out := f.do("POST", "/api/reviews", "", nil, true); code != 202 {
			t.Fatalf("manual review: %d %v", code, out)
		}
		code, cl := f.worker("/internal/reviews/claim", map[string]any{})
		if code != 200 {
			t.Fatalf("claim: %d %v", code, cl)
		}
		dg := cl["digest"].(map[string]any)
		var items []map[string]any
		for _, h := range dg["holdings"].([]any) {
			items = append(items, map[string]any{"mint": h.(map[string]any)["mint"], "instruction": "nothing", "note": "Nothing to do.", "fact_ids": []int64{}})
		}
		return int64(cl["review"].(map[string]any)["id"].(float64)), dg, items
	}
	rid, dg, items := claim()
	team, _ := dg["team"].(map[string]any)
	if team == nil || team["below_standard"] != true || team["from"] != "1 of 2" || team["signers"] == nil || team["activity"] == nil ||
		team["time_lock"].(map[string]any)["display"] != "no waiting time" || len(team["members"].([]any)) != 2 {
		t.Fatalf("team block: %v", dg["team"])
	}
	// no answer on the signers: held, nothing passed on
	_, res := f.worker(fmt.Sprintf("/internal/reviews/%d/answer", rid), map[string]any{"team_id": f.team.ID, "items": items, "model": "m", "cost_usd": 0.01})
	if res["status"] != "held" || followed != 0 {
		t.Fatalf("no signers answer: %v (followed %d)", res, followed)
	}
	rid, dg, items = claim()
	act := int64(dg["team"].(map[string]any)["activity"].(map[string]any)["id"].(float64))
	_, res = f.worker(fmt.Sprintf("/internal/reviews/%d/answer", rid), map[string]any{"team_id": f.team.ID, "items": items, "model": "m", "cost_usd": 0.01,
		"signers": map[string]any{"decision": "propose", "why": fmt.Sprintf("The team signed {fact:%d} transactions this month, so a second approval costs little.", act), "fact_ids": []int64{act}}})
	if res["status"] != "done" || followed != 1 || !strings.Contains(res["summary"].(string), "On the signers, it suggests that more of them approve.") {
		t.Fatalf("signers answer: %v (followed %d)", res, followed)
	}
	v, err := f.s.LatestSignersVerdict(ctx, f.team.ID)
	if err != nil || v.Decision != "propose" || v.From != "1 of 2" || v.ReviewID != rid {
		t.Fatalf("stored verdict: %+v %v", v, err)
	}
}
