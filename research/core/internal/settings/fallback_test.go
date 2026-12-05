package settings

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The 13 Oct policy (agent_research on DeepSeek Flash then Claude Haiku,
// the report on DeepSeek V4 Pro then DeepSeek Flash) filled to one model
// from each AI service per step, first choices first.
var policy13Oct = Policy{
	{Task: "agent_research", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"}, {Provider: "anthropic", Model: "claude-haiku-5-5", Tier: "cheap"}}},
	{Task: "contrarian", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"}, {Provider: "anthropic", Model: "claude-haiku-5-5", Tier: "cheap"}}},
	{Task: "classify", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"}, {Provider: "google", Model: "gemini-3.8-flash", Tier: "cheap"}, {Provider: "anthropic", Model: "claude-haiku-5-5", Tier: "cheap"}}},
	{Task: "extract", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"}, {Provider: "google", Model: "gemini-3.8-flash", Tier: "cheap"}, {Provider: "anthropic", Model: "claude-haiku-5-5", Tier: "cheap"}}},
	{Task: "grounded_search", Entries: []Entry{{Provider: "google", Model: "gemini-3.8-flash", Tier: "standard"}}},
	{Task: "compile", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-v4-pro", Tier: "standard"}, {Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"}}},
}

// blended prices of the shipped table (controls.testPrices computes the
// same from the JSON; here by hand at the Mix).
var testBlended = map[string]float64{
	"deepseek/deepseek-flash": (2*0.30 + 8*0.006 + 1.20) / 11, "deepseek/deepseek-v4-pro": (2*1.32 + 8*0.044 + 3.96) / 11,
	"google/gemini-3.8-flash": (2*0.75 + 8*0.075 + 3.75) / 11, "anthropic/claude-haiku-5-5": (2*0.10 + 8*0.01 + 0.50) / 11,
	"anthropic/claude-sonnet-5-5": (2*2.00 + 8*0.20 + 10.00) / 11, "anthropic/claude-opus-5-5": (2*4.00 + 8*0.20 + 20.00) / 11,
}

func chainWords(es []Entry) string {
	var out []string
	for _, e := range es {
		s := e.Provider + "/" + e.Model + ":" + e.Tier
		if e.Auto {
			s += "*"
		}
		if e.Off {
			s += "(off)"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestFillThreeKeepsFirstChoicesAndAddsTheTierModel(t *testing.T) {
	got := FillThree(policy13Oct, testBlended)
	want := map[string]string{
		"agent_research":  "deepseek/deepseek-flash:cheap anthropic/claude-haiku-5-5:cheap google/gemini-3.8-flash:cheap",
		"contrarian":      "deepseek/deepseek-flash:cheap anthropic/claude-haiku-5-5:cheap google/gemini-3.8-flash:cheap",
		"classify":        "deepseek/deepseek-flash:cheap google/gemini-3.8-flash:cheap anthropic/claude-haiku-5-5:cheap",
		"extract":         "deepseek/deepseek-flash:cheap google/gemini-3.8-flash:cheap anthropic/claude-haiku-5-5:cheap",
		"grounded_search": "google/gemini-3.8-flash:standard",
		// one row per service: the second DeepSeek row goes; the report's
		// standard tier takes Claude Sonnet, Gemini 3.8 Flash is cheap
		"compile": "deepseek/deepseek-v4-pro:standard anthropic/claude-sonnet-5-5:standard google/gemini-3.8-flash:cheap",
	}
	for _, task := range got {
		if w := chainWords(task.Entries); w != want[task.Task] {
			t.Errorf("%s: %s\n want %s", task.Task, w, want[task.Task])
		}
	}
	// a second fill changes nothing
	again := FillThree(got, testBlended)
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatal("not stable")
	}
}

func TestCannotSaysWhy(t *testing.T) {
	for _, p := range []string{"deepseek", "anthropic"} {
		if got := Cannot("grounded_search", p); got != "has no grounded web search here (only Gemini does)" {
			t.Errorf("%s: %q", p, got)
		}
	}
	for task := range StepNeeds {
		if got := Cannot(task, "google"); got != "" {
			t.Errorf("Gemini can do %s: %q", task, got)
		}
	}
	if Cannot("agent_research", "deepseek") != "" || Cannot("compile", "anthropic") != "" {
		t.Fatal("research and the report run on every service")
	}
}

func TestOffRowsLeaveTheirServiceOut(t *testing.T) {
	p := Policy{{Task: "agent_research", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap"},
		{Provider: "google", Model: "gemini-3.8-flash", Tier: "cheap", Off: true}}}}
	if w := chainWords(Chain("agent_research", p, true, testBlended)); w != "deepseek/deepseek-flash:cheap google/gemini-3.8-flash:cheap(off) anthropic/claude-haiku-5-5:cheap*" {
		t.Fatal(w)
	}
	if w := chainWords(Chain("agent_research", p, false, testBlended)); w != "deepseek/deepseek-flash:cheap google/gemini-3.8-flash:cheap(off)" {
		t.Fatal(w)
	}
	// parsed rows never carry Auto, so a saved policy never holds one
	pp, err := ParsePolicy([]byte(`[{"task":"classify","entries":[{"provider":"google","model":"gemini-3.8-flash","tier":"cheap","auto":true,"off":true}]}]`))
	if err != nil || pp[0].Entries[0].Auto || !pp[0].Entries[0].Off {
		t.Fatalf("%v %+v", err, pp)
	}
}

// Against Postgres: the fill is a new version through SavePolicy, once,
// with its audit row; a step with every row off cannot be saved; the
// resolved answer carries the chain with the fallback's rows.
func TestFillThreePolicyAndResolvedChain(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	for _, q := range []string{`delete from settings where key in ('policy_filled_three', 'ai_fallback')`, `update model_policy_versions set active = false where active`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := json.Marshal(policy13Oct)
	if _, err := pool.Exec(ctx, `insert into model_policy_versions (policy, active, author, source) values ($1, true, 'test', 'test')`, b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `delete from settings where key in ('policy_filled_three', 'ai_fallback')`)
	})
	before, _ := Active(ctx, pool)
	v, err := FillThreePolicy(ctx, pool)
	if err != nil || v == nil {
		t.Fatalf("%v %v", v, err)
	}
	if v.ID == before.ID || v.Source != "mandate" || v.Note == nil || *v.Note != FillNote {
		t.Fatalf("%+v", v)
	}
	for _, task := range v.Policy {
		seen := map[string]bool{}
		for _, e := range task.Entries {
			seen[e.Provider] = true
		}
		if task.Task != "grounded_search" && len(seen) != 3 {
			t.Errorf("%s holds %v", task.Task, task.Entries)
		}
	}
	var audits int
	_ = pool.QueryRow(ctx, `select count(*) from settings_audit where area = 'policy' and actor = 'mandate' and reason = $1`, FillNote).Scan(&audits)
	if audits < 1 {
		t.Fatal("no audit row")
	}
	if again, err := FillThreePolicy(ctx, pool); err != nil || again != nil {
		t.Fatalf("ran twice: %v %v", again, err)
	}
	// every row off: refused
	off := Policy{{Task: "classify", Entries: []Entry{{Provider: "deepseek", Model: "deepseek-flash", Tier: "cheap", Off: true}}}}
	if probs, _ := Validate(ctx, pool, off); len(probs) != 1 || !strings.Contains(probs[0].Message, "at least one AI turned on") {
		t.Fatalf("%v", probs)
	}
	// the resolved answer: DeepSeek at its cap, Anthropic off, research runs on Gemini
	if _, err := pool.Exec(ctx, `update provider_settings set enabled = false where provider = 'anthropic'`); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	ds := st.Providers["deepseek"]
	ds.State = "over_cap"
	st.Providers["deepseek"] = ds
	g := st.Providers["google"]
	g.State = "usable"
	st.Providers["google"] = g
	res := Resolve(ctx, pool, before.Policy, st)
	r := res[0]
	if r.Task != "agent_research" || r.Chosen == nil || r.Chosen.Provider != "google" || !r.Chosen.Auto || r.Index != 2 {
		t.Fatalf("%+v", r)
	}
	if len(r.Chain) != 3 || r.Chain[0].State != "over_cap" || r.Chain[1].State != "off" || r.Chain[2].State != "runs" {
		t.Fatalf("%+v", r.Chain)
	}
	if !strings.Contains(r.Sentence, "Research runs on Gemini 3.8 Flash now, added by the automatic fallback") {
		t.Fatalf("%q", r.Sentence)
	}
	if r.Cannot["deepseek"] != "" || res[4].Cannot["deepseek"] == "" {
		t.Fatalf("cannot %v %v", r.Cannot, res[4].Cannot)
	}
	_, _ = pool.Exec(ctx, `update provider_settings set enabled = true where provider = 'anthropic'`)
}
