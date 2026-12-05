package workflow

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedDefinitionsLoad(t *testing.T) {
	reg, err := Load(DefaultAgents)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(reg.Names(), ","); got != "improve,research,weekly_watch" {
		t.Fatalf("names %s", got)
	}
	imp, _ := reg.Get("improve")
	impl, _ := imp.Stage("implement")
	if !contains(impl.DependsOn, "plan") || !contains(impl.Requires, "research") || !contains(impl.Requires, "plan") {
		t.Fatalf("implement must depend on plan and require research and plan: %+v", impl)
	}
	plan, _ := imp.Stage("plan")
	if !contains(plan.DependsOn, "research") {
		t.Fatal("plan must depend on research")
	}
	for _, name := range []string{"research", "plan"} {
		st, _ := imp.Stage(name)
		for _, tool := range ToolAllowlist(*st) {
			if writingTool(tool) {
				t.Fatalf("%s carries writing tool %s", name, tool)
			}
		}
	}
	res, _ := reg.Get("research")
	fan, _ := res.Stage("research")
	if fan.Type != TypeFanOut || len(fan.Agents) != 4 || fan.AllowedFailure != 1 {
		t.Fatalf("research fan-out %+v", fan)
	}
	if res.Hash == "" || len(res.Order()) != len(res.Stages) {
		t.Fatal("hash or order")
	}
}

const validDef = `name: t
version: 1
budget_usd: 1
stages:
  - name: a
    type: builtin
    builtin: score
  - name: b
    type: agent
    agent: scout
    depends_on: [a]
    budget_share: 0.5
`

func TestParseValid(t *testing.T) {
	if _, err := Parse([]byte(validDef), DefaultAgents); err != nil {
		t.Fatal(err)
	}
}

func TestDefinitionValidationErrors(t *testing.T) {
	cases := []struct {
		name, from, to, want string
	}{
		{"unknown stage type", "type: builtin", "type: teleport", "unknown stage type"},
		{"missing dependency", "depends_on: [a]", "depends_on: [z]", "missing stage"},
		{"unknown agent", "agent: scout", "agent: oracle", "unknown agent"},
		{"budget over one", "budget_share: 0.5", "budget_share: 1.5", "over 1"},
		{"unknown builtin", "builtin: score", "builtin: launch", "unknown builtin"},
		{"unknown field", "version: 1", "version: 1\nlolwut: 2", "yaml"},
		{"self dependency", "depends_on: [a]", "depends_on: [b]", "depends on itself"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := strings.Replace(validDef, c.from, c.to, 1)
			_, err := Parse([]byte(src), DefaultAgents)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
		})
	}
}

func TestDefinitionCycle(t *testing.T) {
	src := `name: c
stages:
  - name: a
    type: builtin
    builtin: score
    depends_on: [b]
  - name: b
    type: builtin
    builtin: score
    depends_on: [a]
`
	_, err := Parse([]byte(src), DefaultAgents)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("err %v", err)
	}
}

func TestReadOnlyCodeStageRejectsWritingTool(t *testing.T) {
	src := `name: c
stages:
  - name: research
    type: code
    code_stage: research
    command: [x]
    tools: [read, edit]
`
	_, err := Parse([]byte(src), DefaultAgents)
	if err == nil || !strings.Contains(err.Error(), "writing tool") {
		t.Fatalf("err %v", err)
	}
}

func TestRequiresMustBeADependency(t *testing.T) {
	src := `name: c
stages:
  - name: a
    type: builtin
    builtin: score
  - name: b
    type: builtin
    builtin: commit
    requires: [a]
`
	_, err := Parse([]byte(src), DefaultAgents)
	if err == nil || !strings.Contains(err.Error(), "does not depend") {
		t.Fatalf("err %v", err)
	}
}

func TestLoadFSRejectsDuplicateNames(t *testing.T) {
	fsys := fstest.MapFS{"d/a.yaml": {Data: []byte(validDef)}, "d/b.yaml": {Data: []byte(validDef)}}
	if _, err := LoadFS(fsys, "d", DefaultAgents); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("err %v", err)
	}
}

func TestExpressions(t *testing.T) {
	env := map[string]any{"state": map[string]any{"scout": map[string]any{"priority": 3.0, "category": "defi"}}, "settings": map[string]any{"p": "2"},
		"run": map[string]any{"has_proposal": true}}
	cases := map[string]bool{
		"state.scout.priority >= settings.p":                      true,
		"state.scout.priority < 2":                                false,
		"state.scout.category == 'defi' and run.has_proposal":     true,
		"not run.has_proposal or state.missing.x == null":         true,
		"state.missing.x >= 1":                                    false,
		"(state.scout.priority > 5 or state.scout.priority == 3)": true,
		`state.scout.category != "meme"`:                          true,
	}
	for src, want := range cases {
		got, err := EvalExpr(src, env)
		if err != nil || got != want {
			t.Fatalf("%s: got %v err %v, want %v", src, got, err, want)
		}
	}
	for _, bad := range []string{"a = b", "(a", "a and", "a $ b", ")"} {
		if _, err := ParseExpr(bad); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}
