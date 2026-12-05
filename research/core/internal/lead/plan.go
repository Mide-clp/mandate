package lead

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Plan is the model's answer, as the worker stored it. Every target and
// every piece of evidence is a digest ref; nothing else is trusted.
type Plan struct {
	Chains  []PlanChain `json:"chains"`
	Watch   []PlanWatch `json:"watch"`
	Nothing string      `json:"nothing_to_propose"`
}

// PlanChain is one proposed chain.
type PlanChain struct {
	Title  string     `json:"title"`
	Reason string     `json:"reason"`
	Steps  []PlanStep `json:"steps"`
}

// PlanStep is one proposed step.
type PlanStep struct {
	Seq        int            `json:"seq"`
	Action     string         `json:"action"`
	Target     string         `json:"target"`
	Params     map[string]any `json:"params"`
	Reason     string         `json:"reason"`
	IfDenied   string         `json:"if_denied"`
	Evidence   []string       `json:"evidence"`
	DependsOn  []int          `json:"depends_on"`
	ReviewGate bool           `json:"review_gate"`
}

// PlanWatch is something the lead keeps an eye on.
type PlanWatch struct {
	Target string `json:"target"`
	Why    string `json:"why"`
}

// ParsePlan decodes the stored answer.
func ParsePlan(raw []byte) (*Plan, error) {
	var p Plan
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("the plan is not the expected JSON: %w", err)
	}
	return &p, nil
}

// Chain is a validated chain, ready to store.
type Chain struct {
	Kind      string  `json:"kind"`
	Title     string  `json:"title"`
	Reason    string  `json:"reason"`
	SubjectID string  `json:"subject_id,omitempty"`
	Steps     []Step  `json:"steps"`
	EstCost   float64 `json:"est_cost_usd"`
}

// Step is a validated proposal.
type Step struct {
	Seq        int            `json:"seq"`
	DependsOn  []int          `json:"depends_on"`
	Action     string         `json:"action_type"`
	TargetRef  string         `json:"target"`
	SubjectID  string         `json:"subject_id,omitempty"`
	ThemeID    string         `json:"theme_id,omitempty"`
	Params     map[string]any `json:"params"`
	Reason     string         `json:"reason"`
	IfDenied   string         `json:"if_denied"`
	Evidence   []Evidence     `json:"evidence"`
	EstCost    float64        `json:"est_cost_usd"`
	Budget     string         `json:"budget_stage,omitempty"`
	DraftJob   map[string]any `json:"draft_job,omitempty"`
	ReviewGate bool           `json:"review_gate"`
}

// Refusal is one thing the validator would not store, and why. Every
// refusal is logged in lead_events with its reason.
type Refusal struct {
	Chain  int    `json:"chain"`
	Seq    int    `json:"seq,omitempty"`
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
	Why    string `json:"why"`
}

// Costs is what each action would cost and which budget pays.
type Costs struct {
	DeepDiveUSD    float64
	ThesisBuildUSD float64
	BookReviewUSD  float64
}

// For returns a type's estimate in USD.
func (c Costs) For(actionType string) float64 {
	switch actionType {
	case "research", "signoff_approve":
		return c.DeepDiveUSD
	case "thesis_rebuild", "theme_adopt":
		return c.ThesisBuildUSD
	case "book_review":
		return c.BookReviewUSD
	}
	return 0
}

// Options bound one validation.
type Options struct {
	MaxChains int             // chains this run may still add today
	Caps      map[string]int  // per type daily cap
	Pending   map[string]bool // action:target already pending in another chain
	Costs     Costs
	Now       time.Time
	MaxSteps  int
}

// MaxStepsPerChain keeps a chain readable.
const MaxStepsPerChain = 6

// Validate turns a plan into chains and refusals. It trusts nothing the
// model wrote beyond picking among the digest's own refs: types come from
// the allowlist, targets from the digest index, evidence from the digest's
// rows (with their stored figures), costs from code.
func Validate(p *Plan, d *Digest, o Options) ([]Chain, []Refusal) {
	var chains []Chain
	var refused []Refusal
	if o.MaxSteps <= 0 {
		o.MaxSteps = MaxStepsPerChain
	}
	seen := map[string]bool{}
	for k, v := range o.Pending {
		seen[k] = v
	}
	evIdx := map[string]Evidence{}
	for _, e := range d.Evidence {
		evIdx[e.Ref] = e
	}
	for ci, pc := range p.Chains {
		cn := ci + 1
		if len(chains) >= o.MaxChains {
			refused = append(refused, Refusal{Chain: cn, Why: fmt.Sprintf("the daily limit of chains is reached (%d left today)", max(o.MaxChains, 0))})
			continue
		}
		title, tflag := Clean(pc.Title, 160)
		reason, rflag := Clean(pc.Reason, 600)
		if tflag || rflag {
			refused = append(refused, Refusal{Chain: cn, Why: "the chain's words read like an instruction, not a reason"})
			continue
		}
		if reason == "" {
			refused = append(refused, Refusal{Chain: cn, Why: "the chain has no reason"})
			continue
		}
		if len(pc.Steps) == 0 {
			refused = append(refused, Refusal{Chain: cn, Why: "the chain has no steps"})
			continue
		}
		if len(pc.Steps) > o.MaxSteps {
			refused = append(refused, Refusal{Chain: cn, Why: fmt.Sprintf("a chain holds at most %d steps", o.MaxSteps)})
			continue
		}
		// steps are numbered by their place; depends_on uses the model's
		// numbers, mapped onto the places
		place := map[int]int{}
		for i, ps := range pc.Steps {
			n := ps.Seq
			if n == 0 {
				n = i + 1
			}
			place[n] = i + 1
		}
		var steps []Step
		bad := map[int]bool{}
		for i, ps := range pc.Steps {
			seq := i + 1
			st, why := validateStep(ps, seq, place, d, evIdx, o)
			if why == "" {
				for _, dep := range st.DependsOn {
					if bad[dep] {
						why = fmt.Sprintf("it depends on step %d, which was refused", dep)
					}
				}
			}
			key := st.Action + ":" + st.TargetRef
			if why == "" && seen[key] {
				why = "the same action on the same target is already proposed"
			}
			if why != "" {
				bad[seq] = true
				refused = append(refused, Refusal{Chain: cn, Seq: seq, Action: ps.Action, Target: ps.Target, Why: why})
				continue
			}
			seen[key] = true
			steps = append(steps, st)
		}
		if len(steps) == 0 {
			refused = append(refused, Refusal{Chain: cn, Why: "every step was refused"})
			continue
		}
		steps = renumber(steps, bad)
		kind, subject, why := chainKind(steps)
		if why != "" {
			refused = append(refused, Refusal{Chain: cn, Why: why})
			continue
		}
		if kind == "batch" {
			if c, ok := o.Caps[steps[0].Action]; ok && len(steps) > c {
				refused = append(refused, Refusal{Chain: cn, Why: fmt.Sprintf("a batch of %d is more than the daily cap of %d for %s", len(steps), c, steps[0].Action)})
				continue
			}
		}
		total := 0.0
		for _, s := range steps {
			total += s.EstCost
		}
		chains = append(chains, Chain{Kind: kind, Title: firstNonEmpty(title, steps[0].Action), Reason: reason, SubjectID: subject, Steps: steps, EstCost: round4(total)})
	}
	return chains, refused
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// renumber closes the gaps refused steps left, keeping dependencies.
func renumber(steps []Step, bad map[int]bool) []Step {
	if len(bad) == 0 {
		return steps
	}
	m := map[int]int{}
	for i, s := range steps {
		m[s.Seq] = i + 1
	}
	for i := range steps {
		steps[i].Seq = i + 1
		var deps []int
		for _, d := range steps[i].DependsOn {
			if n, ok := m[d]; ok {
				deps = append(deps, n)
			}
		}
		steps[i].DependsOn = deps
	}
	return steps
}

// chainKind derives the kind from the steps, never from the model: one
// step is single, one asset is an asset chain, one action is a batch.
func chainKind(steps []Step) (kind, subject, why string) {
	if len(steps) == 1 {
		return "single", steps[0].SubjectID, ""
	}
	sameSubject, sameAction := true, true
	for _, s := range steps[1:] {
		if s.SubjectID == "" || s.SubjectID != steps[0].SubjectID {
			sameSubject = false
		}
		if s.Action != steps[0].Action {
			sameAction = false
		}
	}
	switch {
	case sameSubject && steps[0].SubjectID != "":
		return "asset", steps[0].SubjectID, ""
	case sameAction:
		return "batch", "", ""
	}
	return "", "", "a chain is several actions on one asset, or one action across several; this one mixes both"
}

var errParam = errors.New("parameter")

func withArticle(w string) string {
	if w != "" && strings.ContainsRune("aeiou", rune(w[0])) {
		return "an " + w
	}
	return "a " + w
}

func validateStep(ps PlanStep, seq int, place map[int]int, d *Digest, evIdx map[string]Evidence, o Options) (Step, string) {
	a, err := Find(ps.Action)
	if err != nil {
		return Step{}, err.Error()
	}
	st := Step{Seq: seq, Action: a.Type, TargetRef: strings.TrimSpace(ps.Target), ReviewGate: ps.ReviewGate, Params: map[string]any{}}
	for _, dep := range ps.DependsOn {
		n, ok := place[dep]
		if !ok || n >= seq {
			return st, fmt.Sprintf("it depends on step %d, which does not come before it", dep)
		}
		st.DependsOn = append(st.DependsOn, n)
	}
	// the target: a digest ref of the kind the action takes
	t, ok := d.Index[st.TargetRef]
	if !ok {
		return st, fmt.Sprintf("the target %q is not in today's digest", ps.Target)
	}
	if t.Kind != a.Target {
		return st, fmt.Sprintf("%s acts on %s, and %s is %s", a.Type, withArticle(a.Target), st.TargetRef, withArticle(t.Kind))
	}
	meta := d.Meta[st.TargetRef]
	switch a.Target {
	case TargetAsset:
		if _, ok := d.Validity[st.TargetRef]; !ok {
			return st, "the asset is not validated; the lead never proposes this on an unvalidated discovery"
		}
		st.SubjectID = t.ID
	case TargetThesis, TargetIdea, TargetCandidate:
		st.SubjectID = t.SubjectID
		st.Params["target_id"] = t.ID
	case TargetTheme:
		st.ThemeID = t.ID
		if status, _ := meta["theme_status"].(string); status != "proposed" {
			return st, "only a proposed theme can be adopted or dismissed"
		}
	case TargetPortfolio:
		st.Params["portfolio_id"] = t.ID
	}
	if a.Heavy && a.Target == TargetAsset {
		if _, ok := d.Validity[st.TargetRef]; !ok {
			return st, "a heavy action needs a validated asset"
		}
	}
	switch a.Type {
	case "research":
		if on, _ := meta["open_research"].(bool); on {
			return st, "a deep dive on it is already queued or running"
		}
	case "thesis_rebuild":
		if _, ok := meta["thesis_id"].(string); !ok {
			return st, "it has no standing thesis to rebuild; build one from the asset page"
		}
		if on, _ := meta["open_thesis_build"].(bool); on {
			return st, "a thesis build for it is already queued or running"
		}
		st.Params["rebuild_of"] = meta["thesis_id"]
	case "paper_close_prompt":
		if held, _ := meta["held"].(bool); !held {
			return st, "there is no open paper position to close"
		}
	case "paper_open_prompt":
		if held, _ := meta["held"].(bool); held {
			return st, "it is already held; a close prompt or a review fits better"
		}
	}
	if err := cleanParams(a, ps.Params, d, st.Params); err != nil {
		return st, err.Error()
	}
	reason, flagged := Clean(ps.Reason, 600)
	if flagged {
		return st, "the reason reads like an instruction, not a reason"
	}
	if len(reason) < 12 {
		return st, "the step has no plain reason"
	}
	st.Reason = reason
	ifDenied, flagged := Clean(ps.IfDenied, 400)
	if flagged || ifDenied == "" {
		ifDenied = a.IfDenied
	}
	st.IfDenied = ifDenied
	// evidence: digest refs only, with the stored figure
	got := map[string]bool{}
	for _, r := range ps.Evidence {
		r = strings.TrimSpace(r)
		e, ok := evIdx[r]
		if !ok {
			return st, fmt.Sprintf("evidence %q is not a stored row in today's digest", r)
		}
		if !got[r] {
			got[r] = true
			st.Evidence = append(st.Evidence, e)
		}
	}
	if len(st.Evidence) == 0 {
		return st, "a step needs at least one piece of evidence from a stored row"
	}
	st.EstCost = round4(o.Costs.For(a.Type))
	st.Budget = a.Stage
	if a.Heavy && a.JobKind != "" && st.EstCost <= 0 {
		return st, "no cost estimate is available for a step that spends"
	}
	if a.JobKind != "" {
		st.DraftJob = map[string]any{"kind": a.JobKind, "queued_by": "lead", "budget_stage": a.Stage, "trigger": "lead",
			"subject_id": st.SubjectID, "est_cost_usd": st.EstCost, "note": "not queued until you accept"}
		if a.Type == "thesis_rebuild" {
			st.DraftJob["status"] = "proposed"
			st.DraftJob["rebuild_of"] = st.Params["rebuild_of"]
		}
		if q, ok := st.Params["questions"]; ok {
			st.DraftJob["questions"] = q
		}
	}
	return st, ""
}

// cleanParams copies the parameters an action takes, refusing any other.
func cleanParams(a Action, in map[string]any, d *Digest, out map[string]any) error {
	allowed := map[string]bool{}
	for _, p := range a.Params {
		allowed[p] = true
	}
	for k, v := range in {
		if sensitiveParam.MatchString(k) {
			return fmt.Errorf("%w: the %s parameter %q touches money, settings or services (tier 3)", ErrBlocked, a.Type, k)
		}
		if !allowed[k] {
			return fmt.Errorf("%s does not take the parameter %q", a.Type, k)
		}
		switch k {
		case "questions":
			list, ok := v.([]any)
			if !ok {
				return fmt.Errorf("%w questions: a list of short questions", errParam)
			}
			var qs []string
			for i, q := range list {
				if i >= 3 {
					break
				}
				s, _ := q.(string)
				c, flagged := Clean(s, 200)
				if flagged {
					return errors.New("a question reads like an instruction")
				}
				if c != "" {
					qs = append(qs, c)
				}
			}
			out[k] = qs
		case "reason", "entry", "invalidation":
			s, _ := v.(string)
			c, flagged := Clean(s, 200)
			if flagged {
				return fmt.Errorf("the %s reads like an instruction", k)
			}
			out[k] = c
		case "size_pct":
			f, ok := v.(float64)
			if !ok || f <= 0 || f > 10 {
				return fmt.Errorf("%w size_pct: a suggested size between 0 and 10 percent of the book", errParam)
			}
			out[k] = round4(f)
		case "list":
			s, _ := v.(string)
			t, ok := d.Index[strings.TrimSpace(s)]
			if !ok || t.Kind != "list" {
				return fmt.Errorf("%w list: %q is not a watchlist in today's digest", errParam, s)
			}
			out["list"], out["list_id"], out["list_name"] = t.Ref, t.ID, t.Label
		}
	}
	switch a.Type {
	case "watchlist_add", "watchlist_remove", "idea_accept":
		if _, ok := out["list_id"]; !ok {
			return fmt.Errorf("%w list: %s needs the watchlist it acts on", errParam, a.Type)
		}
	case "paper_open_prompt":
		if s, _ := out["invalidation"].(string); s == "" {
			return fmt.Errorf("%w invalidation: an open prompt says what would prove it wrong", errParam)
		}
	}
	return nil
}
