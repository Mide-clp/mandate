package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/settings"
)

// The same 13 Oct morning with the automatic fallback on (the default):
// DeepSeek is over its own cap and Anthropic is off, but Gemini has room,
// so the deep dives are not held. Every page says which service runs them
// now, and the six that waited with the old reason can run. With
// FALLBACK_FIXTURE_OUT set, the answers are written there for the
// console's Playwright fixture.
func TestProviderFallbackAcrossThePages(t *testing.T) {
	c, _ := capsMorning(t, true)
	get := func(path string) map[string]any {
		t.Helper()
		code, body := c.do("GET", path, nil, false)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", path, code, body)
		}
		return body
	}
	dump := map[string]any{}
	moved := "DeepSeek reached its cap and Anthropic is off; deep dives now run on Gemini 3.8 Flash."

	ctl := get("/api/controls")
	dump["GET /api/controls"] = ctl
	if ctl["fallback"] != true {
		t.Fatalf("fallback %v", ctl["fallback"])
	}
	var research map[string]any
	for _, x := range ctl["stages"].([]any) {
		if m := x.(map[string]any); m["key"] == "research" {
			research = m
		}
	}
	if research["service"] != nil {
		t.Fatalf("research is not held: %v", research["service"])
	}
	mv, _ := research["moved"].(map[string]any)
	if mv == nil || mv["sentence"] != moved || mv["to"] != "google" || mv["to_name"] != "Gemini 3.8 Flash" || mv["auto"] != true {
		t.Fatalf("moved %v", research["moved"])
	}
	if research["state"] != "Running on Gemini 3.8 Flash" {
		t.Fatalf("state %v", research["state"])
	}
	if !strings.Contains(ctl["sentence"].(string), moved) || strings.Contains(ctl["sentence"].(string), "waits for an AI service") {
		t.Fatalf("sentence %v", ctl["sentence"])
	}
	chains := ctl["chains"].([]any)
	first := chains[0].(map[string]any)
	if first["task"] != "agent_research" || first["sentence"] != "Research runs on Gemini 3.8 Flash: DeepSeek reached its cap and Anthropic is off." || first["runs"] != float64(2) {
		t.Fatalf("chain %v", first)
	}
	dump["GET /api/controls/research"] = get("/api/controls/research")

	// the queue: nothing held on the services; the six that waited can run
	q := get("/api/queue")
	dump["GET /api/queue"] = q
	if q["service_wait"] != nil {
		t.Fatalf("service wait %v", q["service_wait"])
	}
	wait := q["waiting"].([]any)
	if len(wait) != 6 {
		t.Fatalf("waiting %d", len(wait))
	}
	w0 := wait[0].(map[string]any)
	if w0["service"] == true || w0["held"] == true || w0["resolved"] != true || w0["reason"] != strings.TrimSuffix(moved, ".") ||
		!strings.HasPrefix(w0["sentence"].(string), strings.TrimSuffix(moved, ".")+", so it can run now.") {
		t.Fatalf("row %v", w0)
	}

	// sign-off: the approved finds' deep dives run on Gemini
	so := get("/api/signoff")
	dump["GET /api/signoff"] = so
	a0 := so["approved"].([]any)[0].(map[string]any)
	if a0["job_wait"] != "It can run now: "+moved || a0["job_next"] != "Starts when a researcher is free" {
		t.Fatalf("approved row %v", a0)
	}
	ny := get("/api/needs_you")
	dump["GET /api/needs_you"] = ny
	if ny["service_wait"] != nil {
		t.Fatalf("needs you %v", ny["service_wait"])
	}
	act := get("/api/activity")
	dump["GET /api/activity"] = act
	for _, g := range act["queue"].(map[string]any)["groups"].([]any) {
		if g.(map[string]any)["state"] == "service" {
			t.Fatalf("a service group %v", g)
		}
	}
	dump["GET /api/stages"] = get("/api/stages")

	// AI models in Settings: the 13 Oct policy filled to one model from each
	// service per step (settings.FillThree), Anthropic's row turned off for
	// the devil's advocate; each step's chain now, and why a service cannot
	// do web search
	raw, err := os.ReadFile("../controls/testdata/fallback_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Policy json.RawMessage `json:"policy_13_oct"`
	}
	_ = json.Unmarshal(raw, &doc)
	p13, err := settings.ParsePolicy(doc.Policy)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool := testPool(t)
	filled := settings.FillThree(p13, settings.BlendedPrices(ctx, pool))
	for i := range filled {
		if filled[i].Task == "contrarian" {
			for j := range filled[i].Entries {
				if filled[i].Entries[j].Provider == "anthropic" {
					filled[i].Entries[j].Off = true
				}
			}
		}
	}
	fb, _ := json.Marshal(filled)
	if _, err := pool.Exec(ctx, `update model_policy_versions set active = false where active`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into model_policy_versions (policy, active, author, source, note) values ($1, true, 'test', 'test', $2)`, fb, settings.FillNote); err != nil {
		t.Fatal(err)
	}
	pol := get("/api/settings/policy")
	dump["GET /api/settings/policy"] = pol
	res := get("/api/settings/policy/resolved")
	dump["GET /api/settings/policy/resolved"] = res
	jobs := res["jobs"].([]any)
	var gs, ctr map[string]any
	for _, j := range jobs {
		m := j.(map[string]any)
		switch m["task"] {
		case "grounded_search":
			gs = m
		case "contrarian":
			ctr = m
		}
	}
	if c, _ := gs["cannot"].(map[string]any); c["deepseek"] != "has no grounded web search here (only Gemini does)" {
		t.Fatalf("web search %v", gs)
	}
	chain := ctr["chain"].([]any)
	if len(chain) != 3 || chain[1].(map[string]any)["state"] != "row_off" || chain[2].(map[string]any)["state"] != "runs" {
		t.Fatalf("contrarian chain %v", chain)
	}
	dump["GET /api/controls#filled"] = get("/api/controls")
	if out := os.Getenv("FALLBACK_FIXTURE_OUT"); out != "" {
		b, _ := json.MarshalIndent(dump, "", "  ")
		if err := os.WriteFile(out, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
