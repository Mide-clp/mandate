// Package models is which AI model does each job and how far it may go
// (F28): each job has an ordered list of models (a first choice and what to
// use if it fails) and caps on steps, time and cost. A change is a new
// version; a running investigation keeps the version it started with.
//
// Ported from the harness's core/internal/settings/policy.go (commit
// 6053522e, pick H34): ParsePolicy (line 84, both the array and the object
// form, keeping key order), Validate (152, every problem as a sentence) and
// Resolve (448, walk each job's list and take the first usable model), and
// the versioning shape. Changes: Anthropic models only, so a list entry is a
// model id (no provider or tier); each job carries its caps (max_turns,
// wall_seconds, budget_usd) from worker/config/models.yaml's role settings;
// the jobs are market, token, challenger, memo, reviewer, drafter, case, analyst and note_doubter; no database, knobs,
// ledger prices, EstimateFor or Cheapest.
package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// KnownModels are the model ids a policy may name: the Gemini rows of the
// worker's dated price table (harness_platform prices 2026-12-03.1). To add
// a provider, add its models here and in Providers, and its key in the
// worker's config.
var KnownModels = []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-3.1-flash-lite"}

// Providers names the provider of each known model.
var Providers = map[string]string{"gemini-3.8-flash": "google", "gemini-3.5-flash": "google", "gemini-3.1-flash-lite": "google"}

// JobInfo describes a job in plain words.
type JobInfo struct {
	Job   string `json:"job"`
	Label string `json:"label"`
	Help  string `json:"help"`
	// Investigation is true for the four roles of an investigation.
	Investigation bool `json:"investigation"`
	// Optional jobs may be left out of a saved policy: the worker then
	// takes them from its config/models.yaml (jobs added after a policy
	// was first saved, such as the notes').
	Optional bool `json:"optional"`
}

// Jobs in display order.
var Jobs = []JobInfo{
	{"market", "Market checker", "Checks whether the price move is in this token or the whole market.", true, false},
	{"token", "Token checker", "Reads where the token trades, how easily it can be sold and who holds it.", true, false},
	{"challenger", "Doubter", "Argues against acting and tests every finding.", true, false},
	{"memo", "Note writer", "Weighs both sides and writes the agent's note and its decision.", true, false},
	{"reviewer", "Closer look", "Reads the treasury a few times a day and says what each token needs.", false, false},
	{"drafter", "Suggested rules", "Suggests rules for the treasury from its own figures.", false, false},
	{"case", "Practice runs", "Answers past moments with what came next hidden.", false, false},
	{"analyst", "Coin analyst", "Writes a coin's case, its call and the conditions that would prove it wrong.", false, true},
	{"note_doubter", "Coin doubter", "Writes the case against a coin's note.", false, true},
}

// Limits on caps a policy may set.
const (
	MaxEntries     = 4
	MaxTurnsLimit  = 50
	MaxWallSeconds = 1800
	MaxBudgetUSD   = 10.0
)

// Job is one job's list and caps.
type Job struct {
	Job         string   `json:"job"`
	Models      []string `json:"models"`
	MaxTurns    int      `json:"max_turns"`
	WallSeconds int      `json:"wall_seconds"`
	BudgetUSD   float64  `json:"budget_usd"`
}

// Policy keeps the job order the page shows.
type Policy []Job

// Default is the policy seeded at first start, the same as the worker's
// config/models.yaml (a test keeps them equal): the analysts and the
// reviewer on the cheaper Gemini model; the challenger, memo writer, drafter
// and case replier on the standard one, the first two with the cheaper one
// behind it.
func Default() Policy {
	return Policy{
		{Job: "market", Models: []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-3.1-flash-lite"}, MaxTurns: 12, WallSeconds: 300, BudgetUSD: 0.10},
		{Job: "token", Models: []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-3.1-flash-lite"}, MaxTurns: 12, WallSeconds: 300, BudgetUSD: 0.10},
		{Job: "challenger", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 8, WallSeconds: 300, BudgetUSD: 0.30},
		{Job: "memo", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 6, WallSeconds: 240, BudgetUSD: 0.30},
		{Job: "reviewer", Models: []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-3.1-flash-lite"}, MaxTurns: 6, WallSeconds: 240, BudgetUSD: 0.10},
		{Job: "drafter", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 1, WallSeconds: 180, BudgetUSD: 0.20},
		{Job: "case", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 1, WallSeconds: 180, BudgetUSD: 0.10},
		{Job: "analyst", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 1, WallSeconds: 180, BudgetUSD: 0.10},
		{Job: "note_doubter", Models: []string{"gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"}, MaxTurns: 1, WallSeconds: 180, BudgetUSD: 0.05},
	}
}

// Refusal is a policy that cannot be read or saved; its message is a
// sentence for the page.
type Refusal struct{ Msg string }

func (r *Refusal) Error() string { return r.Msg }

func refuse(msg string) error { return &Refusal{Msg: msg} }

// ParsePolicy reads either the array form ([{job, models, caps}]) or the
// object form ({job: {models, caps}}), keeping key order.
func ParsePolicy(raw []byte) (Policy, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, refuse("The model settings are empty.")
	}
	var out Policy
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, refuse("The model settings must be a list of tasks, each with its ordered models and limits.")
		}
	} else {
		dec := json.NewDecoder(bytes.NewReader(raw))
		tok, err := dec.Token()
		if d, ok := tok.(json.Delim); err != nil || !ok || d != '{' {
			return nil, refuse("The model settings must be a list of tasks, each with its ordered models and limits.")
		}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, refuse("The model settings could not be read.")
			}
			key, _ := kt.(string)
			var j Job
			if err := dec.Decode(&j); err != nil {
				return nil, refuse("The settings for " + key + " could not be read.")
			}
			j.Job = key
			out = append(out, j)
		}
	}
	for i := range out {
		out[i].Job = strings.ToLower(strings.TrimSpace(out[i].Job))
		if out[i].Models == nil {
			out[i].Models = []string{}
		}
		for k := range out[i].Models {
			out[i].Models[k] = strings.TrimSpace(out[i].Models[k])
		}
	}
	return out, nil
}

// Info finds a job's description.
func Info(job string) (JobInfo, bool) {
	i := slices.IndexFunc(Jobs, func(j JobInfo) bool { return j.Job == job })
	if i < 0 {
		return JobInfo{}, false
	}
	return Jobs[i], true
}

// Problem is one reason a policy cannot be saved.
type Problem struct {
	Job     string `json:"job"`
	Index   int    `json:"index"` // -1 for the whole job
	Message string `json:"message"`
}

// Validate lists every problem: unknown, repeated or missing jobs, empty
// lists, unknown or repeated models, and caps out of range.
func Validate(p Policy) []Problem {
	probs := []Problem{}
	seen := map[string]bool{}
	for _, j := range p {
		info, ok := Info(j.Job)
		if !ok {
			probs = append(probs, Problem{j.Job, -1, fmt.Sprintf("There is no task called %q.", j.Job)})
			continue
		}
		if seen[j.Job] {
			probs = append(probs, Problem{j.Job, -1, info.Label + " is listed twice."})
			continue
		}
		seen[j.Job] = true
		if len(j.Models) == 0 {
			probs = append(probs, Problem{j.Job, -1, info.Label + " needs at least one model, or its work would wait forever."})
		}
		if len(j.Models) > MaxEntries {
			probs = append(probs, Problem{j.Job, -1, fmt.Sprintf("%s can list at most %d models.", info.Label, MaxEntries)})
		}
		dup := map[string]bool{}
		for i, m := range j.Models {
			switch {
			case !slices.Contains(KnownModels, m):
				probs = append(probs, Problem{j.Job, i, fmt.Sprintf("%s, model %d: there is no model called %q. The known models are %s.",
					info.Label, i+1, m, strings.Join(KnownModels, ", "))})
			case dup[m]:
				probs = append(probs, Problem{j.Job, i, fmt.Sprintf("%s, model %d: %s is already in this list.", info.Label, i+1, m)})
			}
			dup[m] = true
		}
		if j.MaxTurns < 1 || j.MaxTurns > MaxTurnsLimit {
			probs = append(probs, Problem{j.Job, -1, fmt.Sprintf("%s: the step cap must be between 1 and %d steps.", info.Label, MaxTurnsLimit)})
		}
		if j.WallSeconds < 10 || j.WallSeconds > MaxWallSeconds {
			probs = append(probs, Problem{j.Job, -1, fmt.Sprintf("%s: the time cap must be between 10 and %d seconds.", info.Label, MaxWallSeconds)})
		}
		if !(j.BudgetUSD > 0 && j.BudgetUSD <= MaxBudgetUSD) {
			probs = append(probs, Problem{j.Job, -1, fmt.Sprintf("%s: the cost cap must be more than $0 and at most $%.2f.", info.Label, MaxBudgetUSD)})
		}
	}
	for _, info := range Jobs {
		if !seen[info.Job] && !info.Optional {
			probs = append(probs, Problem{info.Job, -1, info.Label + " is missing from the model settings."})
		}
	}
	return probs
}

// Check validates and returns the first problem as a Refusal carrying its
// sentence, or nil.
func Check(p Policy) error {
	if probs := Validate(p); len(probs) > 0 {
		return refuse(probs[0].Message)
	}
	return nil
}

// Job finds one job's settings.
func (p Policy) Job(job string) (Job, bool) {
	i := slices.IndexFunc(p, func(j Job) bool { return j.Job == job })
	if i < 0 {
		return Job{}, false
	}
	return p[i], true
}

// RoleCaps lists the cost caps of the four investigation roles, for the
// approval estimate.
func (p Policy) RoleCaps() []float64 {
	out := []float64{}
	for _, info := range Jobs {
		if !info.Investigation {
			continue
		}
		if j, ok := p.Job(info.Job); ok {
			out = append(out, j.BudgetUSD)
		}
	}
	return out
}

// ---- versions ----

// Version is one model_policy row.
type Version struct {
	Version   int       `json:"version"`
	Policy    Policy    `json:"policy"`
	Active    bool      `json:"active"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// Active is the version in force, if any.
func Active(vs []Version) (Version, bool) {
	for _, v := range vs {
		if v.Active {
			return v, true
		}
	}
	return Version{}, false
}

// NewVersion validates p and returns the next version, active, with every
// earlier version left as it was apart from no longer being active. The
// caller stores the new row and clears the old active flag in one
// transaction.
func NewVersion(vs []Version, p Policy, by string, now time.Time) (Version, error) {
	if err := Check(p); err != nil {
		return Version{}, err
	}
	next := 1
	for _, v := range vs {
		if v.Version >= next {
			next = v.Version + 1
		}
	}
	if by == "" {
		by = "operator"
	}
	return Version{Version: next, Policy: p, Active: true, CreatedBy: by, CreatedAt: now.UTC()}, nil
}

// ---- resolve ----

// Link is one model in a job's chain with its state.
type Link struct {
	Model  string `json:"model"`
	State  string `json:"state"` // runs, ready, skipped
	Reason string `json:"reason,omitempty"`
}

// Resolved is one job's chain as it stands now.
type Resolved struct {
	Job      string `json:"job"`
	Label    string `json:"label"`
	Chosen   string `json:"chosen"`
	Index    int    `json:"index"`
	Chain    []Link `json:"chain"`
	Waiting  bool   `json:"waiting"`
	Sentence string `json:"sentence"`
}

// Resolve walks each job's list in order and takes the first model that is
// not unavailable. unavailable maps a model id to the plain reason it cannot
// be used now ("rate limited until 10:15 UTC").
func Resolve(p Policy, unavailable map[string]string) []Resolved {
	out := []Resolved{}
	for _, j := range p {
		info, _ := Info(j.Job)
		label := info.Label
		if label == "" {
			label = j.Job
		}
		r := Resolved{Job: j.Job, Label: label, Index: -1, Chain: []Link{}}
		for i, m := range j.Models {
			l := Link{Model: m}
			why, down := unavailable[m]
			switch {
			case !slices.Contains(KnownModels, m):
				l.State, l.Reason = "skipped", "not a known model"
			case down:
				l.State, l.Reason = "skipped", why
			case r.Chosen != "":
				l.State = "ready"
			default:
				l.State = "runs"
				r.Chosen, r.Index = m, i
			}
			r.Chain = append(r.Chain, l)
		}
		if r.Chosen != "" {
			r.Sentence = fmt.Sprintf("%s uses %s.", label, r.Chosen)
		} else {
			r.Waiting = true
			r.Sentence = label + " has no AI model it can use, so its work waits and tries again."
		}
		out = append(out, r)
	}
	return out
}
