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
