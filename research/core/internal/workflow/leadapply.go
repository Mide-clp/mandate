package workflow

// The lead agent's extension of the engine (migration 0060): a run may carry its own definition (an accepted
// chain compiles to one), one builtin, lead_apply, carries out an accepted
// step through the existing queue functions and polls its job to done, and
// the driver holds every pending stage while the kill switch, Pause
// everything or the run's own section pause is on.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// LeadChainWorkflow is the name every inline lead chain run carries.
const LeadChainWorkflow = "lead_chain"

// LeadApplyBuiltin is the builtin an accepted lead step runs as.
const LeadApplyBuiltin = "lead_apply"

// LeadStep is what the applier reports for one step.
type LeadStep struct {
	JobID  string         // the job the step queued, polled until it ends
	Done   bool           // the step finished (at once, or its job did)
	Failed bool           // the step or its job failed; Line says why
	Output map[string]any // copied into the stage output and the run state
	Line   string         // one plain sentence for the page
}

// LeadApplier carries out accepted lead steps. Package lead implements it;
// the engine never imports that package.
type LeadApplier interface {
	// Held says why a step may not start now, or "" when it may.
	Held(ctx context.Context, step map[string]any) string
	// Apply carries the step out once. It must be safe to call again after
	// a crash (the applier finds the job it already queued for the step).
	Apply(ctx context.Context, step map[string]any) (LeadStep, error)
	// Poll reads the progress of the job a step queued.
	Poll(ctx context.Context, step map[string]any, jobID string) (LeadStep, error)
}

// ParseInline validates a definition a run carries itself. On top of the
// embedded checks, an inline definition is a lead chain: it is named
// lead_chain, it has no budget of its own (each step's job pays from its
// stage budget), and its stages are lead_apply builtins and gates only, so
// no inline definition can dispatch an agent, a code stage or a pull
// request. Its hash is that of its JSON.
func ParseInline(d *Definition, agents []string) error {
	if d == nil {
		return errors.New("no definition")
	}
	if d.Name != LeadChainWorkflow {
		return fmt.Errorf("an inline definition must be named %s, not %q", LeadChainWorkflow, d.Name)
	}
	if d.BudgetUSD != 0 {
		return errors.New("an inline definition has no budget of its own; each step pays from its stage budget")
	}
	for _, s := range d.Stages {
		switch {
		case s.Type == TypeBuiltin && s.Builtin == LeadApplyBuiltin:
		case s.Type == TypeGate:
		default:
			return fmt.Errorf("stage %s: an inline definition may hold only lead_apply builtins and gates, not %s %s", s.Name, s.Type, s.Builtin)
		}
		if s.Retries != 0 {
			return fmt.Errorf("stage %s: lead steps are not retried on their own", s.Name)
		}
	}
	if err := d.Validate(agents); err != nil {
		return err
	}
	d.Hash = ""
	b, _ := json.Marshal(d)
	sum := sha256.Sum256(b)
	d.Hash = hex.EncodeToString(sum[:])[:16]
	return nil
}

// workflowSection is the Controls section whose pause holds a workflow's
// pending stages: the research workflow sits in Deep research.
var workflowSection = map[string]string{"research": "research"}

// HeldBy says why no pending stage of a run of this workflow may start now,
// from the settings rows: the kill switch, Pause everything, the pause of
// the workflow's own section, and for a lead chain the lead's own switch.
// "" means nothing holds it.
func HeldBy(settings map[string]any, workflow string) string {
	if isOn(settings["kill_switch"]) {
		return "the kill switch is on"
	}
	if pausedRow(settings["pause_all"]) {
		return "everything is paused"
	}
	if sec, ok := workflowSection[workflow]; ok && pausedRow(settings["pause_"+sec]) {
		return "its section is paused in Controls"
	}
	if workflow == LeadChainWorkflow && !isOn(settings["lead_enabled"]) {
		return "the lead is switched off"
	}
	return ""
}

func isOn(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(x, "true")
	}
	return false
}

func pausedRow(v any) bool {
	m, ok := v.(map[string]any)
	return ok && isOn(m["paused"])
}

// startLeadApply is lead_apply's start: held stays pending (the reason in
// its checkpoint, for the page); otherwise the step is applied once, and a
// queued job moves it to running with the job in its checkpoint.
func startLeadApply(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	step := leadStepOf(st)
	if e.deps.LeadApply == nil {
		return e.failPending(ctx, c, sr, errors.New("the lead applier is not wired into this engine; nothing was run"))
	}
	if why := e.deps.LeadApply.Held(ctx, step); why != "" {
		if str(sr.Checkpoint["held"]) != why {
			_, err := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StagePending, Checkpoint: map[string]any{"held": why}, At: e.now()})
			return err
		}
		return nil
	}
	res, err := e.deps.LeadApply.Apply(ctx, step)
	if err != nil {
		return e.failPending(ctx, c, sr, err)
	}
	cp := map[string]any{"applied": true}
	if res.JobID != "" {
		cp["job_id"] = res.JobID
	}
	won, terr := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageRunning, Checkpoint: cp, Started: true, At: e.now()})
	if terr != nil || !won {
		return terr
	}
	sr.Status, sr.Checkpoint = StageRunning, cp
	c.v.put(sr)
	return e.leadResult(ctx, c, sr, res)
}

// pollLeadApply polls the job a running step queued.
func pollLeadApply(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	jobID := str(sr.Checkpoint["job_id"])
	if jobID == "" {
		if e.deps.LeadApply == nil {
			return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("the lead applier is not wired into this engine"))
		}
		// applied with no job, then cut off before finishing: apply again,
		// which the applier answers from what it already did
		res, err := e.deps.LeadApply.Apply(ctx, leadStepOf(st))
		if err != nil {
			return e.finish(ctx, c, sr, runningOnly, nil, 0, "", err)
		}
		return e.leadResult(ctx, c, sr, res)
	}
	if e.deps.LeadApply == nil {
		return nil
	}
	res, err := e.deps.LeadApply.Poll(ctx, leadStepOf(st), jobID)
	if err != nil {
		return err
	}
	return e.leadResult(ctx, c, sr, res)
}

func (e *Engine) leadResult(ctx context.Context, c *tickCtx, sr StageRun, res LeadStep) error {
	out := map[string]any{}
	for k, v := range res.Output {
		out[k] = v
	}
	if res.JobID != "" {
		out["job_id"] = res.JobID
	}
	if res.Line != "" {
		out["line"] = res.Line
	}
	switch {
	case res.Failed:
		return e.finish(ctx, c, sr, runningOnly, out, 0, "", errors.New(firstNonEmpty(res.Line, "the step failed")))
	case res.Done:
		return e.finish(ctx, c, sr, runningOnly, out, 0, "", nil)
	}
	return nil
}

// failPending moves a pending stage run through running to failed.
func (e *Engine) failPending(ctx context.Context, c *tickCtx, sr StageRun, err error) error {
	won, terr := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageRunning, Started: true, At: e.now()})
	if terr != nil || !won {
		return terr
	}
	sr.Status = StageRunning
	c.v.put(sr)
	return e.finish(ctx, c, sr, runningOnly, nil, 0, "", err)
}

// leadStepOf is the step a lead_apply stage carries in its config.
func leadStepOf(st Stage) map[string]any {
	out := map[string]any{"stage": st.Name}
	for k, v := range st.Config {
		out[k] = v
	}
	return out
}
