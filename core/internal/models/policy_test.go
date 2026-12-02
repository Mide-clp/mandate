package models

import (
	"encoding/json"
	"errors"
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
	if len(caps) != 4 || sum < 1.99 || sum > 2.01 {
		t.Errorf("role caps %v", caps)
	}
}

func TestParsePolicyBothForms(t *testing.T) {
	arr, _ := json.Marshal(Default())
	p, err := ParsePolicy(arr)
	if err != nil || len(p) != 5 || p[0].Job != "market" {
		t.Fatalf("array form: %v %v", p, err)
	}
	obj := []byte(`{"memo": {"models": [" claude-sonnet-5-5 "], "max_turns": 6, "wall_seconds": 240, "budget_usd": 0.6},
		"market": {"models": ["claude-haiku-5-5"], "max_turns": 12, "wall_seconds": 300, "budget_usd": 0.4}}`)
	p, err = ParsePolicy(obj)
	if err != nil || len(p) != 2 || p[0].Job != "memo" || p[0].Models[0] != "claude-sonnet-5-5" || p[1].Job != "market" {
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
			`Memo writer, model 1: there is no model called "gpt-9". The known models are claude-opus-5-5, claude-sonnet-5-5, claude-haiku-5-5, claude-fable-5-2.`},
		{"unknown job", append(Default(), Job{Job: "trader", Models: []string{"claude-opus-5-5"}, MaxTurns: 1, WallSeconds: 10, BudgetUSD: 1}),
			`There is no job called "trader".`},
		{"missing job", Default()[:4], "Questions is missing from the policy."},
		{"empty list", edit(func(p Policy) Policy { p[0].Models = []string{}; return p }), "Market analyst needs at least one model, or its work would wait forever."},
		{"duplicate model", edit(func(p Policy) Policy { p[1].Models = []string{"claude-haiku-5-5", "claude-haiku-5-5"}; return p }),
			"Token analyst, model 2: claude-haiku-5-5 is already in this list."},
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
	bad[0].Models = []string{"claude-unknown"}
	if _, err := NewVersion(vs, bad, "", now); err == nil {
		t.Error("saved an unknown model")
	}
}

func TestResolve(t *testing.T) {
	rs := Resolve(Default(), map[string]string{"claude-haiku-5-5": "rate limited until 10:15 UTC"})
	if rs[0].Chosen != "claude-sonnet-5-5" || rs[0].Chain[0].State != "skipped" || rs[0].Sentence != "Market analyst runs on claude-sonnet-5-5 now." {
		t.Errorf("market %+v", rs[0])
	}
	if rs[3].Chosen != "claude-sonnet-5-5" || rs[3].Chain[1].State != "ready" {
		t.Errorf("memo %+v", rs[3])
	}
	rs = Resolve(Policy{{Job: "ask", Models: []string{"claude-haiku-5-5"}}}, map[string]string{"claude-haiku-5-5": "down"})
	if !rs[0].Waiting || rs[0].Sentence != "Questions has no usable model right now, so its work waits and retries." {
		t.Errorf("waiting %+v", rs[0])
	}
}
