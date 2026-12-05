package workflow

import (
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/github"
	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

func TestValidateBrief(t *testing.T) {
	if _, err := ValidateBrief(validBrief()); err != nil {
		t.Fatal(err)
	}
	mut := func(f func(m map[string]any)) map[string]any {
		m := clone(validBrief())
		f(m)
		return m
	}
	cases := map[string]map[string]any{
		"two sources": mut(func(m map[string]any) { m["sources"] = toList(m["sources"])[:2] }),
		"no excerpt": mut(func(m map[string]any) {
			asMap(toList(m["sources"])[0])["excerpt"] = " "
		}),
		"bad time": mut(func(m map[string]any) {
			asMap(toList(m["sources"])[1])["retrieved_at"] = "yesterday"
		}),
		"relative url": mut(func(m map[string]any) {
			asMap(toList(m["sources"])[2])["url"] = "/docs"
		}),
		"duplicate": mut(func(m map[string]any) {
			asMap(toList(m["sources"])[2])["url"] = "https://A.example/one/"
		}),
		"no summary": mut(func(m map[string]any) { delete(m, "summary") }),
	}
	for name, m := range cases {
		if _, err := ValidateBrief(m); !errors.Is(err, ErrValidation) {
			t.Fatalf("%s: err %v", name, err)
		}
	}
}

func TestValidatePlan(t *testing.T) {
	if _, err := ValidatePlan(validPlan()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"code_map", "tests", "completion_criteria"} {
		m := clone(validPlan())
		m[key] = []any{}
		if _, err := ValidatePlan(m); !errors.Is(err, ErrValidation) {
			t.Fatalf("%s empty: err %v", key, err)
		}
	}
	m := clone(validPlan())
	m["code_map"] = []any{"secrets/x: read the key"}
	if _, err := ValidatePlan(m); !errors.Is(err, ErrValidation) {
		t.Fatalf("forbidden code map: err %v", err)
	}
}

func TestCrossCheckSources(t *testing.T) {
	b, _ := ValidateBrief(validBrief())
	if err := CrossCheckSources(b, briefCalls()); err != nil {
		t.Fatal(err)
	}
	// a search that mentions the URL is not an open
	calls := append(briefCalls()[:2], ToolCall{Tool: "search", URL: "https://c.example/three"})
	err := CrossCheckSources(b, calls)
	if !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), "c.example/three") {
		t.Fatalf("err %v", err)
	}
}

func TestValidatePatchForbidden(t *testing.T) {
	for _, p := range []string{"secrets/x", "docker-compose.yml", "core/internal/github/client.go", "worker/trader/a.py", ".env", "../x"} {
		_, err := ValidatePatch(map[string]any{"files": map[string]any{p: "x"}})
		if !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), github.ErrForbiddenPath.Error()) {
			t.Fatalf("%s: err %v", p, err)
		}
	}
	if _, err := ValidatePatch(map[string]any{"deletions": []any{"secrets"}}); err == nil {
		t.Fatal("deleting secrets allowed")
	}
	if _, err := ValidatePatch(map[string]any{}); err == nil {
		t.Fatal("empty patch allowed")
	}
	if _, err := ValidatePatch(goodPatch()); err != nil {
		t.Fatal(err)
	}
}

func TestToolAllowlistStripsWritingToolsFromReadOnlyStages(t *testing.T) {
	st := Stage{Type: TypeCode, CodeStage: "plan", Tools: []string{"read", "Edit", "write", "bash", "grep"}}
	got := strings.Join(ToolAllowlist(st), ",")
	if got != "read,grep" {
		t.Fatalf("allowlist %s", got)
	}
	st.CodeStage = "implement"
	if len(ToolAllowlist(st)) != 5 {
		t.Fatal("implement lost its tools")
	}
}

// The research workflow's researchers and devil's advocate keep their own
// registry tools (a null allowlist); the final review keeps none.
func TestResearchStagesKeepTheAgentsTools(t *testing.T) {
	reg, err := Load(DefaultAgents)
	if err != nil {
		t.Fatal(err)
	}
	def, ok := reg.Get("research")
	if !ok {
		t.Fatal("no research workflow")
	}
	for _, name := range []string{"research", "contrarian"} {
		st, _ := def.Stage(name)
		if got := ToolAllowlist(*st); got != nil {
			t.Fatalf("%s narrows the agent's tools to %v", name, got)
		}
		in, _ := json.Marshal(map[string]any{"tools": ToolAllowlist(*st)})
		if string(in) != `{"tools":null}` {
			t.Fatalf("%s input %s", name, in)
		}
	}
	syn, _ := def.Stage("synthesis")
	if got := ToolAllowlist(*syn); got == nil || len(got) != 0 {
		t.Fatalf("synthesis tools %v, want an empty list", got)
	}
}

func TestRescoreMatchesLiveScorer(t *testing.T) {
	comps := []string{"traction", "team", "risk", "liquidity", "social", "mispricing", "nonsense"}
	rels := []string{"primary", "secondary", "official", "social", "unknown", "made-up"}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		var rows []scoring.Row
		for j := rng.Intn(40); j > 0; j-- {
			rows = append(rows, scoring.Row{Component: comps[rng.Intn(len(comps))], Reliability: rels[rng.Intn(len(rels))], Supports: rng.Intn(3) > 0})
		}
		if got, want := Rescore(CurrentParams(), rows), scoring.Score(rows).Total; got != want {
			t.Fatalf("case %d: rescore %.1f live %.1f", i, got, want)
		}
	}
}

func TestHeldOutSplitIsStableAndRoughlyThirty(t *testing.T) {
	held := 0
	for i := 0; i < 2000; i++ {
		id := "subject-" + string(rune('a'+i%26)) + strings.Repeat("x", i%7) + string(rune(i))
		if HeldOut(id) != HeldOut(id) {
			t.Fatal("unstable")
		}
		if HeldOut(id) {
			held++
		}
	}
	if held < 500 || held > 700 {
		t.Fatalf("held out %d of 2000", held)
	}
}

// evalItems builds n held-out items whose traction evidence reliability
// predicts the excess return: primary rows go up, social rows go down.
func evalItems(n int) []EvalItem {
	var items []EvalItem
	for i := 0; len(items) < n; i++ {
		subj := "s-" + strings.Repeat("y", i%5) + string(rune('A'+i))
		if !HeldOut(subj) {
			continue
		}
		good := len(items)%2 == 0
		rel := "social"
		ex := -10.0 - float64(len(items)%7)
		if good {
			rel, ex = "primary", 10.0+float64(len(items)%5)
		}
		rows := []scoring.Row{{Component: "traction", Reliability: rel, Supports: true}, {Component: "team", Reliability: "secondary", Supports: true}}
		ex2 := ex
		items = append(items, EvalItem{ReportID: subj, SubjectID: subj, Rows: rows, Outcome: retro.Graded{ReportID: subj, HorizonDays: 30, ExcessReturnPct: &ex2, CostUSD: 1}})
	}
	return items
}

func TestEvaluateRescorePassAndFail(t *testing.T) {
	items := evalItems(40)
	pass := EvaluateRescore(items, Proposal{Metric: "precision_top_decile", ExpectedDelta: 0, ChangeKind: "weights",
		Scope: map[string]any{"weights": map[string]any{"primary": 2.0, "social": 0.0}}})
	if pass.Verdict != VerdictPass || pass.Items != 40 || pass.CostUSD != 0 {
		t.Fatalf("pass %+v", pass)
	}
	fail := EvaluateRescore(items, Proposal{Metric: "spearman", ExpectedDelta: 5, ChangeKind: "weights",
		Scope: map[string]any{"weights": map[string]any{"primary": 2.0}}})
	if fail.Verdict != VerdictFailed || len(fail.Reasons) == 0 {
		t.Fatalf("fail %+v", fail)
	}
	few := EvaluateRescore(items[:10], Proposal{Metric: "spearman", ExpectedDelta: 0})
	if few.Verdict != VerdictTooFewItems {
		t.Fatalf("few %+v", few)
	}
}

func TestPassRuleWorsenAndCost(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	base := retro.Result{Spearman: f(0.30), MeanBrier: f(0.20), DirectionAccuracy: f(0.60), CostPerReport: 1}
	cand := retro.Result{Spearman: f(0.35), MeanBrier: f(0.22), DirectionAccuracy: f(0.60), CostPerReport: 1}
	r := ApplyPassRule(EvalResult{Primary: "spearman", Expected: 0.05, Items: 30, Baseline: base, Candidate: cand})
	if r.Verdict != VerdictFailed || !strings.Contains(strings.Join(r.Reasons, ";"), "mean_brier worsened") {
		t.Fatalf("brier worsened 10 percent: %+v", r)
	}
	cand.MeanBrier = f(0.205)
	cand.CostPerReport = 1.3
	r = ApplyPassRule(EvalResult{Primary: "spearman", Expected: 0.05, Items: 30, Baseline: base, Candidate: cand})
	if r.Verdict != VerdictFailed || !strings.Contains(strings.Join(r.Reasons, ";"), "cost per report rose") {
		t.Fatalf("cost rose 30 percent: %+v", r)
	}
	cand.CostPerReport = 1.1
	r = ApplyPassRule(EvalResult{Primary: "spearman", Expected: 0.05, Items: 30, Baseline: base, Candidate: cand})
	if r.Verdict != VerdictPass {
		t.Fatalf("should pass: %+v", r)
	}
	r = ApplyPassRule(EvalResult{Primary: "mean_brier", Expected: -0.01, Items: 30, Baseline: base, Candidate: retro.Result{Spearman: f(0.30), MeanBrier: f(0.18), DirectionAccuracy: f(0.6), CostPerReport: 1}})
	if r.Verdict != VerdictPass || r.Actual < 0.0199 {
		t.Fatalf("lower brier is better: %+v", r)
	}
}

func TestLineDiff(t *testing.T) {
	d := LineDiff("a\nb\n", "a\nc\n", 10)
	if !strings.Contains(d, "+ c") || !strings.Contains(d, "- b") || strings.Contains(d, "a") {
		t.Fatalf("diff %q", d)
	}
}
