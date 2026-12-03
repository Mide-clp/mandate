package api

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// doList is do for routes that answer a JSON array.
func (f *fixture) doList(path string) (int, []map[string]any) {
	req := httptest.NewRequest("GET", path, nil)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestVaultSnapshots(t *testing.T) {
	f := setup(t)
	// the fixture's boot check is dated 2 Dec, so ask for the last week
	code, pts := f.doList("/api/vault/snapshots?hours=168")
	if code != 200 || len(pts) == 0 {
		t.Fatalf("snapshots: %d %v", code, pts)
	}
	last := pts[len(pts)-1]
	hs, _ := last["holdings"].([]any)
	if len(hs) == 0 || last["total_usd"] == nil {
		t.Fatalf("snapshot holdings: %v", last)
	}
	first, _ := hs[0].(map[string]any)
	if first["symbol"] == "" || first["share"] == nil {
		t.Fatalf("holding: %v", first)
	}
	// the team path names the same team
	code, again := f.doList("/api/t/" + itoa(int(f.demo.ID)) + "/vault/snapshots?hours=168")
	if code != 200 || len(again) != len(pts) {
		t.Fatalf("team path: %d %d", code, len(again))
	}
	// the default window is 30 hours: the fixture's check is older than that
	if code, recent := f.doList("/api/vault/snapshots"); code != 200 || recent == nil {
		t.Fatalf("default window: %d %v", code, recent)
	}
	// the vault names the amount's fact, so "Held" opens its source
	code, v := f.do("GET", "/api/vault", "", nil, false)
	h0, _ := v["holdings"].([]any)
	if code != 200 || len(h0) == 0 || h0[0].(map[string]any)["amount_fact"] == nil {
		t.Fatalf("vault amount fact: %d %v", code, h0)
	}
}

// A tool that failed when the investigation was recorded and answers now
// (coin_insights: 502 then, "Mandate does not read news" now) does not stop
// the replay; any other difference still does.
func TestToolFailedThen(t *testing.T) {
	cases := []struct {
		path      string
		then, now int
		want      bool
	}{
		{"/internal/tools/coin_insights", 502, 200, true},
		{"/internal/tools/coin_insights", 200, 502, false},
		{"/internal/runs/1/memo", 502, 200, false},
		{"/internal/tools/pools", 200, 200, false},
	}
	for _, c := range cases {
		if got := toolFailedThen(Exchange{Path: c.path, Status: c.then}, c.now); got != c.want {
			t.Errorf("%s %d->%d: %v", c.path, c.then, c.now, got)
		}
	}
}

// "Who changed what" names who paused a part: the operator, or a member by
// their label in the multisig ("A member" while the chain has not been read,
// as for Team A here), and marks the caller's own changes.
func TestControlLog(t *testing.T) {
	f := setup(t)
	if code, _ := f.do("PUT", "/api/controls/propose", `{"paused":true}`, nil, true); code != 200 {
		t.Fatalf("pause: %d", code)
	}
	c := f.session(walletA)
	if code, _ := f.do("PUT", "/api/t/"+itoa(int(f.teamA.ID))+"/controls/watch", `{"paused":true}`, c, false); code != 200 {
		t.Fatalf("member pause: %d", code)
	}
	code, log := f.doList("/api/controls/log")
	if code != 200 || len(log) == 0 || log[0]["who"] != "The operator" || log[0]["part"] != "propose" {
		t.Fatalf("operator log: %d %v", code, log)
	}
	req := httptest.NewRequest("GET", "/api/t/"+itoa(int(f.teamA.ID))+"/controls/log", nil)
	req.AddCookie(c)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var mine []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &mine)
	if len(mine) != 1 || mine[0]["who"] != "A member" || mine[0]["you"] != true {
		t.Fatalf("member log: %s", rec.Body.String())
	}
}

// TestProblems lists the demo team's broken rule by name, open, at the stage
// the agent's look reached, with the run that looked into it; another team
// sees none of it.
func TestProblems(t *testing.T) {
	f := runsSetup(t)
	_, runID, _ := f.claimed()
	list := func(team int64) []map[string]any {
		req := httptest.NewRequest("GET", "/api/t/"+itoa(int(team))+"/problems", nil)
		req.Header.Set("Authorization", "Bearer test-operator-token-not-a-secret")
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("problems: %d %s", rec.Code, rec.Body.String())
		}
		var out []map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	ps := list(f.demo.ID)
	if len(ps) != 1 || ps[0]["name"] != "One token too big" || ps[0]["open"] != true || num(ps[0]["run_id"]) != runID || ps[0]["ending"] != nil {
		t.Fatalf("problems: %v", ps)
	}
	if s := num(ps[0]["stage"]); s < 1 || s > 2 {
		t.Fatalf("stage %d before a fix", s)
	}
	if len(list(f.other.ID)) != 0 {
		t.Fatal("another team sees the demo team's problems")
	}
	if stageOf("proposed") != 3 || stageOf("executed") != 4 || stageOf("checked_again") != 5 || stageOf("breached") != 1 {
		t.Fatal("stages")
	}
}
