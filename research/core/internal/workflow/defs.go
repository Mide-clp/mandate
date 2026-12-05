// Package workflow is the hand-written workflow engine: a
// definition is embedded YAML validated at boot, a run is a resumable state
// machine over stage runs with a budget and human gates, and every
// transition is one guarded update so a crash between ticks loses nothing.
package workflow

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed defs/*.yaml
var embedded embed.FS

// Stage types. Each one has start and poll code in stages.go.
const (
	TypeAgent     = "agent"      // an agent session the worker runs as a jobs row of kind stage
	TypeModelCall = "model_call" // a single-shot model call, same job kind, runner single_shot
	TypeFanOut    = "fan_out"    // one agent stage run per listed agent, with tolerated failures
	TypeGate      = "gate"       // a gate row the console decides, or an auto-approve expression
	TypeBuiltin   = "builtin"    // Go code in this package
	TypeCode      = "code"       // a codeworker_commands row the code worker consumes
	TypeGitHubPR  = "github_pr"  // composed and opened by the core through internal/github
)

var stageTypes = map[string]bool{
	TypeAgent: true, TypeModelCall: true, TypeFanOut: true, TypeGate: true, TypeBuiltin: true, TypeCode: true, TypeGitHubPR: true,
}

// DefaultAgents mirrors worker/agents/*.yaml by name. The worker loads the
// registry at boot and derives versions; the core only needs to know the
// names a definition may reference. Deps.Agents overrides it.
var DefaultAgents = []string{"scout", "project", "social", "narrative", "onchain", "contrarian", "synthesis", "proposer", "watch_analyst"}

// Builtins the definitions may name; builtins.go registers the functions.
var builtinNames = map[string]bool{"score": true, "commit": true, "retro_summary": true, "watch_fetch": true, "eval": true, "propose": true,
	"lead_apply": true}

// Definition is one workflow as its YAML describes it.
type Definition struct {
	Name      string  `yaml:"name" json:"name"`
	Version   int     `yaml:"version" json:"version"`
	BudgetUSD float64 `yaml:"budget_usd" json:"budget_usd"`
	Stages    []Stage `yaml:"stages" json:"stages"`

	Hash string `yaml:"-" json:"hash"`
}

// GateSpec is the gate stage's configuration.
type GateSpec struct {
	Kind         string `yaml:"kind" json:"kind"`                   // approve (default)
	Auto         string `yaml:"auto" json:"auto"`                   // expression over state and settings; empty means always human
	ExpiresHours int    `yaml:"expires_hours" json:"expires_hours"` // 0 means the settings row workflow_gate_hours
	Payload      string `yaml:"payload" json:"payload"`             // stage whose output the console shows
}

// OutputSpec says how a stage's output is validated before it is copied
// into the run state.
type OutputSpec struct {
	Required []string `yaml:"required" json:"required"` // top-level keys that must be present
	Validate string   `yaml:"validate" json:"validate"` // brief, plan, patch: the validators in enforce.go
	Sources  bool     `yaml:"sources" json:"sources"`   // cross-check brief sources against the stage run's tool calls
}

// Stage is one node of the definition.
type Stage struct {
	Name           string         `yaml:"name" json:"name"`
	Type           string         `yaml:"type" json:"type"`
	DependsOn      []string       `yaml:"depends_on" json:"depends_on"`
	Agent          string         `yaml:"agent" json:"agent,omitempty"`
	Agents         []string       `yaml:"agents" json:"agents,omitempty"`           // fan_out
	AllowedFailure int            `yaml:"allowed_failures" json:"allowed_failures"` // fan_out
	BudgetShare    float64        `yaml:"budget_share" json:"budget_share"`         // of the run budget
	Retries        int            `yaml:"retries" json:"retries"`
	Tools          []string       `yaml:"tools" json:"tools,omitempty"` // allowlist passed in the stage input
	Builtin        string         `yaml:"builtin" json:"builtin,omitempty"`
	CodeStage      string         `yaml:"code_stage" json:"code_stage,omitempty"` // research, plan, implement, test
	Command        []string       `yaml:"command" json:"command,omitempty"`       // the code worker command
	Requires       []string       `yaml:"requires" json:"requires,omitempty"`     // outputs re-validated at dispatch
	Gate           *GateSpec      `yaml:"gate" json:"gate,omitempty"`
	SkipIf         string         `yaml:"skip_if" json:"skip_if,omitempty"` // expression; true marks the stage skipped
	Output         OutputSpec     `yaml:"output" json:"output"`
	Config         map[string]any `yaml:"config" json:"config,omitempty"` // free-form, for builtins
}

// BudgetUSD is the stage's own budget: its share of the run budget.
func (s Stage) BudgetUSD(run float64) float64 { return s.BudgetShare * run }

// Registry holds every loaded definition by name.
type Registry struct {
	defs map[string]*Definition
}

// Load parses and validates every embedded definition. It fails on the first
// invalid file, which is what boot wants.
func Load(agents []string) (*Registry, error) {
	return LoadFS(embedded, "defs", agents)
}

// LoadFS is Load over any filesystem, for tests.
func LoadFS(fsys fs.FS, dir string, agents []string) (*Registry, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	reg := &Registry{defs: map[string]*Definition{}}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		b, err := fs.ReadFile(fsys, dir+"/"+e.Name())
		if err != nil {
			return nil, err
		}
		d, err := Parse(b, agents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if _, dup := reg.defs[d.Name]; dup {
			return nil, fmt.Errorf("%s: duplicate workflow name %q", e.Name(), d.Name)
		}
		reg.defs[d.Name] = d
	}
	return reg, nil
}

// Parse decodes one definition and validates it against the agent names.
func Parse(b []byte, agents []string) (*Definition, error) {
	var d Definition
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	sum := sha256.Sum256(b)
	d.Hash = hex.EncodeToString(sum[:])[:16]
	if err := d.Validate(agents); err != nil {
		return nil, err
	}
	return &d, nil
}

// Get returns a definition by name.
func (r *Registry) Get(name string) (*Definition, bool) {
	d, ok := r.defs[name]
	return d, ok
}

// Names lists the definitions in name order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.defs))
	for n := range r.defs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Stage finds a stage by name.
func (d *Definition) Stage(name string) (*Stage, bool) {
	for i := range d.Stages {
		if d.Stages[i].Name == name {
			return &d.Stages[i], true
		}
	}
	return nil, false
}

// JSON is the definition as the workflows table stores it.
func (d *Definition) JSON() []byte {
	b, _ := json.Marshal(d)
	return b
}

// Validate checks the definition: a name, known stage types, dependencies
// that exist, no cycle, agent names from the registry, builtins that exist,
// code stages with a stage name the entrypoint accepts, and budget shares
// that do not sum over one.
func (d *Definition) Validate(agents []string) error {
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("workflow has no name")
	}
	if len(d.Stages) == 0 {
		return fmt.Errorf("workflow %s has no stages", d.Name)
	}
	if d.BudgetUSD < 0 {
		return fmt.Errorf("workflow %s: budget_usd is negative", d.Name)
	}
	known := map[string]bool{}
	for _, a := range agents {
		known[a] = true
	}
	names := map[string]bool{}
	for _, s := range d.Stages {
		if s.Name == "" {
			return fmt.Errorf("workflow %s: a stage has no name", d.Name)
		}
		if names[s.Name] {
			return fmt.Errorf("workflow %s: duplicate stage %q", d.Name, s.Name)
		}
		names[s.Name] = true
	}
	share := 0.0
	for _, s := range d.Stages {
		if !stageTypes[s.Type] {
			return fmt.Errorf("stage %s: unknown stage type %q", s.Name, s.Type)
		}
		for _, dep := range s.DependsOn {
			if !names[dep] {
				return fmt.Errorf("stage %s: depends on missing stage %q", s.Name, dep)
			}
			if dep == s.Name {
				return fmt.Errorf("stage %s: depends on itself", s.Name)
			}
		}
		for _, req := range s.Requires {
			if !names[req] {
				return fmt.Errorf("stage %s: requires missing stage %q", s.Name, req)
			}
			if !contains(s.DependsOn, req) {
				return fmt.Errorf("stage %s: requires %q but does not depend on it", s.Name, req)
			}
		}
		if s.BudgetShare < 0 {
			return fmt.Errorf("stage %s: negative budget_share", s.Name)
		}
		share += s.BudgetShare
		switch s.Type {
		case TypeAgent, TypeModelCall:
			if s.Agent == "" {
				return fmt.Errorf("stage %s: %s stage needs an agent", s.Name, s.Type)
			}
			if !known[s.Agent] {
				return fmt.Errorf("stage %s: unknown agent %q", s.Name, s.Agent)
			}
		case TypeFanOut:
			if len(s.Agents) == 0 {
				return fmt.Errorf("stage %s: fan_out needs agents", s.Name)
			}
			for _, a := range s.Agents {
				if !known[a] {
					return fmt.Errorf("stage %s: unknown agent %q", s.Name, a)
				}
			}
			if s.AllowedFailure < 0 || s.AllowedFailure >= len(s.Agents) {
				return fmt.Errorf("stage %s: allowed_failures must be between 0 and %d", s.Name, len(s.Agents)-1)
			}
		case TypeGate:
			if s.Gate == nil {
				return fmt.Errorf("stage %s: gate stage needs a gate block", s.Name)
			}
			if s.Gate.Kind == "" {
				s.Gate.Kind = "approve"
			}
			if s.Gate.Auto != "" {
				if _, err := ParseExpr(s.Gate.Auto); err != nil {
					return fmt.Errorf("stage %s: auto expression: %w", s.Name, err)
				}
			}
		case TypeBuiltin:
			if !builtinNames[s.Builtin] {
				return fmt.Errorf("stage %s: unknown builtin %q", s.Name, s.Builtin)
			}
		case TypeCode:
			switch s.CodeStage {
			case "research", "plan", "implement", "test":
			default:
				return fmt.Errorf("stage %s: code_stage must be research, plan, implement or test, got %q", s.Name, s.CodeStage)
			}
			if len(s.Command) == 0 {
				return fmt.Errorf("stage %s: code stage needs a command", s.Name)
			}
			if s.CodeStage == "research" || s.CodeStage == "plan" {
				for _, t := range s.Tools {
					if writingTool(t) {
						return fmt.Errorf("stage %s: read-only code stage lists writing tool %q", s.Name, t)
					}
				}
			}
		}
		if s.SkipIf != "" {
			if _, err := ParseExpr(s.SkipIf); err != nil {
				return fmt.Errorf("stage %s: skip_if expression: %w", s.Name, err)
			}
		}
		switch s.Output.Validate {
		case "", "brief", "plan", "patch":
		default:
			return fmt.Errorf("stage %s: unknown output validator %q", s.Name, s.Output.Validate)
		}
	}
	if share > 1.0000001 {
		return fmt.Errorf("workflow %s: budget shares sum to %.2f, over 1", d.Name, share)
	}
	if err := d.checkCycle(); err != nil {
		return err
	}
	return nil
}

// checkCycle is a depth-first search over depends_on.
func (d *Definition) checkCycle() error {
	const (
		white = 0
		grey  = 1
		black = 2
	)
	colour := map[string]int{}
	var visit func(name string, path []string) error
	visit = func(name string, path []string) error {
		switch colour[name] {
		case grey:
			return fmt.Errorf("workflow %s: dependency cycle %s", d.Name, strings.Join(append(path, name), " -> "))
		case black:
			return nil
		}
		colour[name] = grey
		s, _ := d.Stage(name)
		for _, dep := range s.DependsOn {
			if err := visit(dep, append(path, name)); err != nil {
				return err
			}
		}
		colour[name] = black
		return nil
	}
	for _, s := range d.Stages {
		if err := visit(s.Name, nil); err != nil {
			return err
		}
	}
	return nil
}

// Order returns the stages in a topological order, definition order among
// peers, so the driver visits dependencies first.
func (d *Definition) Order() []Stage {
	done := map[string]bool{}
	var out []Stage
	for len(out) < len(d.Stages) {
		progressed := false
		for _, s := range d.Stages {
			if done[s.Name] {
				continue
			}
			ready := true
			for _, dep := range s.DependsOn {
				if !done[dep] {
					ready = false
					break
				}
			}
			if ready {
				done[s.Name] = true
				out = append(out, s)
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
