package models

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDefaultIsValid(t *testing.T) {
	p := Default()
	if probs := Validate(p); len(probs) != 0 {
		t.Fatalf("default policy problems: %v", probs)
	}
	caps := p.RoleCaps()
	sum := 0.0
	for _, c := range caps {
		sum += c
	}
	if len(caps) != 4 || sum < 0.79 || sum > 0.81 { // under the default $1.50 approval threshold
		t.Errorf("role caps %v", caps)
	}
}

func TestParsePolicyBothForms(t *testing.T) {
	arr, _ := json.Marshal(Default())
	p, err := ParsePolicy(arr)
	if err != nil || len(p) != 7 || p[0].Job != "market" {
		t.Fatalf("array form: %v %v", p, err)
	}
	obj := []byte(`{"memo": {"models": [" gemini-3.5-flash "], "max_turns": 6, "wall_seconds": 240, "budget_usd": 0.3},
		"market": {"models": ["gemini-3.8-flash"], "max_turns": 12, "wall_seconds": 300, "budget_usd": 0.1}}`)
	p, err = ParsePolicy(obj)
	if err != nil || len(p) != 2 || p[0].Job != "memo" || p[0].Models[0] != "gemini-3.5-flash" || p[1].Job != "market" {
		t.Fatalf("object form keeps order and trims: %+v %v", p, err)
	}
	for _, bad := range []string{"", "null", "42", "[1]"} {
		if _, err := ParsePolicy([]byte(bad)); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

func TestValidate(t *testing.T) {
	edit := func(f func(Policy) Policy) Policy { return f(Default()) }
	cases := []struct {
		name string
		p    Policy
		want string
	}{
		{"unknown model named", edit(func(p Policy) Policy { p[3].Models = []string{"gpt-9"}; return p }),
			`Memo writer, model 1: there is no model called "gpt-9". The known models are gemini-3.8-flash, gemini-3.5-flash, gemini-3.1-flash-lite.`},
		{"unknown job", append(Default(), Job{Job: "trader", Models: []string{"gemini-3.5-flash"}, MaxTurns: 1, WallSeconds: 10, BudgetUSD: 1}),
			`There is no job called "trader".`},
		{"missing job", Default()[:6], "Replayed cases is missing from the policy."},
		{"empty list", edit(func(p Policy) Policy { p[0].Models = []string{}; return p }), "Market analyst needs at least one model, or its work would wait forever."},
		{"duplicate model", edit(func(p Policy) Policy { p[1].Models = []string{"gemini-3.8-flash", "gemini-3.8-flash"}; return p }),
			"Token analyst, model 2: gemini-3.8-flash is already in this list."},
		{"turn cap", edit(func(p Policy) Policy { p[2].MaxTurns = 0; return p }), "Challenger: the step cap must be between 1 and 50 steps."},
		{"cost cap", edit(func(p Policy) Policy { p[2].BudgetUSD = 0; return p }), "Challenger: the cost cap must be more than $0 and at most $10.00."},
	}
	for _, c := range cases {
		err := Check(c.p)
		var r *Refusal
		if !errors.As(err, &r) || r.Msg != c.want {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestVersions(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	vs := []Version{{Version: 1, Policy: Default()}, {Version: 2, Policy: Default(), Active: true}}
	v, err := NewVersion(vs, Default(), "", now)
	if err != nil || v.Version != 3 || !v.Active || v.CreatedBy != "operator" {
		t.Fatalf("new version %+v %v", v, err)
	}
	if a, ok := Active(vs); !ok || a.Version != 2 {
		t.Errorf("active %+v", a)
	}
	bad := Default()
	bad[0].Models = []string{"gemini-unknown"}
	if _, err := NewVersion(vs, bad, "", now); err == nil {
		t.Error("saved an unknown model")
	}
}

func TestResolve(t *testing.T) {
	rs := Resolve(Default(), map[string]string{"gemini-3.5-flash": "rate limited until 10:15 UTC"})
	if rs[2].Chosen != "gemini-3.8-flash" || rs[2].Chain[0].State != "skipped" || rs[2].Sentence != "Challenger runs on gemini-3.8-flash now." {
		t.Errorf("challenger %+v", rs[2])
	}
	if rs[3].Chosen != "gemini-3.8-flash" || rs[3].Chain[1].State != "runs" {
		t.Errorf("memo %+v", rs[3])
	}
	rs = Resolve(Policy{{Job: "reviewer", Models: []string{"gemini-3.8-flash"}}}, map[string]string{"gemini-3.8-flash": "down"})
	if !rs[0].Waiting || rs[0].Sentence != "Vault reviewer has no usable model right now, so its work waits and retries." {
		t.Errorf("waiting %+v", rs[0])
	}
}

// TestDefaultMatchesWorkerFile keeps Default equal to the worker's
// config/models.yaml, which the worker reads (a light reader of that
// file's two shapes: "job:" with "- {provider, model, tier}" rows, and
// "caps:" with "job: {max_turns, wall_seconds, budget_usd}").
func TestDefaultMatchesWorkerFile(t *testing.T) {
	raw, err := os.ReadFile("../../../worker/config/models.yaml")
	if err != nil {
		t.Skip("worker/config/models.yaml not found")
	}
	models := map[string][]string{}
	caps := map[string]Job{}
	job, inCaps := "", false
	field := func(line, name string) string {
		i := strings.Index(line, name+":")
		if i < 0 {
			return ""
		}
		v := strings.TrimSpace(line[i+len(name)+1:])
		return strings.TrimSpace(strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '}' })[0])
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case line == "caps:":
			inCaps = true
		case !strings.HasPrefix(line, " ") && strings.HasSuffix(trimmed, ":"):
			job, inCaps = strings.TrimSuffix(trimmed, ":"), false
		case strings.HasPrefix(trimmed, "- {") && !inCaps:
			models[job] = append(models[job], field(trimmed, "model"))
		case inCaps && strings.Contains(trimmed, "{"):
			name := strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[0])
			var j Job
			j.MaxTurns, _ = strconv.Atoi(field(trimmed, "max_turns"))
			j.WallSeconds, _ = strconv.Atoi(field(trimmed, "wall_seconds"))
			j.BudgetUSD, _ = strconv.ParseFloat(field(trimmed, "budget_usd"), 64)
			caps[name] = j
		}
	}
	for _, d := range Default() {
		if !slices.Equal(models[d.Job], d.Models) {
			t.Errorf("%s models: file %v, Default %v", d.Job, models[d.Job], d.Models)
		}
		c := caps[d.Job]
		if c.MaxTurns != d.MaxTurns || c.WallSeconds != d.WallSeconds || c.BudgetUSD != d.BudgetUSD {
			t.Errorf("%s caps: file %+v, Default %+v", d.Job, c, d)
		}
	}
	if len(models) != len(Default()) {
		t.Errorf("file has %d jobs, Default %d", len(models), len(Default()))
	}
}
