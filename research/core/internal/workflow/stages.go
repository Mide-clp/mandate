package workflow

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/github"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// A stage type is Go code with a start and a poll. start sees a pending
// stage run; poll sees a running or waiting one. Both move the row only
// through guarded transitions, so a second call after a crash is a no-op
// or a resume, never a duplicate.
type stageHandler struct {
	start func(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error
	poll  func(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error
}

var handlers = map[string]stageHandler{
	TypeAgent:     {start: startAgent, poll: pollAgent},
	TypeModelCall: {start: startAgent, poll: pollAgent},
	TypeFanOut:    {start: startAgent, poll: pollAgent},
	TypeGate:      {start: startGate, poll: pollGate},
	TypeBuiltin:   {start: startBuiltin, poll: pollBuiltin},
	TypeCode:      {start: startCode, poll: pollCode},
	TypeGitHubPR:  {start: startPR, poll: pollPR},
}

var (
	pendingOnly = []string{StagePending}
	runningOnly = []string{StageRunning}
)

// agentFor is the agent a stage run executes.
func agentFor(st Stage, idx int) string {
	if st.Type == TypeFanOut {
		return st.Agents[idx]
	}
	return st.Agent
}

// stageInput is the input every dispatched stage carries: the run state the
// stage depends on, the tool allowlist and the budget.
func stageInput(c *tickCtx, st Stage, sr StageRun, budget float64) map[string]any {
	deps := map[string]any{}
	for _, d := range st.DependsOn {
		deps[d] = c.run.State[d]
	}
	in := map[string]any{
		"workflow":        c.run.Name,
		"workflow_run_id": c.run.ID,
		"stage":           st.Name,
		"stage_run_id":    sr.ID,
		"attempt":         sr.Attempt,
		"fan_index":       sr.FanIndex,
		"tools":           ToolAllowlist(st),
		"budget_usd":      budget,
		"depends":         deps,
		"output":          map[string]any{"required": st.Output.Required, "validate": st.Output.Validate},
	}
	if p, ok := c.run.State["proposal"]; ok {
		in["proposal"] = p
	} else if p, ok := c.run.State["propose"]; ok {
		in["proposal"] = p
	}
	return in
}

// startAgent dispatches an agent, model_call or fan-out slot as a jobs row
// of kind stage, in one transaction with the pending to running move.
func startAgent(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	budget := e.stageBudget(c, st)
	if budget < minStageUSD {
		return e.exhaust(ctx, c, st, st.BudgetUSD(c.def.BudgetUSD)/float64(fanWidth(st)))
	}
	agent := agentFor(st, sr.FanIndex)
	runner := "agentic"
	if st.Type == TypeModelCall {
		runner = "single_shot"
	}
	payload := map[string]any{
		"name":       firstNonEmpty(subjectName(c.run.Subject), c.run.Name+" "+st.Name),
		"subject":    c.run.Subject,
		"subject_id": c.run.SubjectID,
		"agent":      agent,
		"runner":     runner,
		"input":      stageInput(c, st, sr, budget),
	}
	jobID, won, err := e.store.DispatchJob(ctx, sr.ID, JobKindStage, payload, 1, c.run.SubjectID)
	if err != nil || !won {
		return err
	}
	now := e.now()
	sr.Status, sr.JobID, sr.StartedAt = StageRunning, jobID, &now
	c.v.put(sr)
	return nil
}

// pollAgent copies a finished job's run report into the stage output once
// it validates against the stage's schema.
func pollAgent(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if sr.JobID == "" {
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("running stage run has no job"))
	}
	j, err := e.store.Job(ctx, sr.JobID)
	if errors.Is(err, ErrNotFound) {
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("job vanished"))
	}
	if err != nil {
		return err
	}
	var ar AgentRun
	if j.RunID != "" {
		if ar, err = e.store.AgentRun(ctx, j.RunID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	switch j.Status {
	case "done":
		if j.RunID == "" || ar.ID == "" {
			return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("job finished without a run"))
		}
		out := ar.Report
		verr := e.validateOutput(ctx, st, out, ar.ID)
		return e.finish(ctx, c, sr, runningOnly, out, ar.CostUSD, ar.ID, verr)
	case "failed", "cancelled":
		msg := firstNonEmpty(j.Error, ar.Error, "job "+j.Status)
		return e.finish(ctx, c, sr, runningOnly, nil, ar.CostUSD, ar.ID, errors.New(msg))
	}
	return nil
}

// validateOutput applies the stage's output spec: the required keys, the
// named validator, and the source cross-check against the session's tool
// calls.
func (e *Engine) validateOutput(ctx context.Context, st Stage, out map[string]any, agentRunID string) error {
	if out == nil {
		return fmt.Errorf("%w: stage produced no output", ErrValidation)
	}
	var missing []string
	for _, k := range st.Output.Required {
		if _, ok := out[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: output lacks %s", ErrValidation, strings.Join(missing, ", "))
	}
	switch st.Output.Validate {
	case "brief":
		b, err := ValidateBrief(out)
		if err != nil {
			return err
		}
		if st.Output.Sources {
			if agentRunID == "" {
				return fmt.Errorf("%w: no session was recorded, so the brief's sources cannot be cross-checked", ErrValidation)
			}
			calls, err := e.store.ToolCalls(ctx, agentRunID)
			if err != nil {
				return err
			}
			return CrossCheckSources(b, calls)
		}
	case "plan":
		_, err := ValidatePlan(out)
		return err
	case "patch":
		_, err := ValidatePatch(out)
		return err
	}
	return nil
}

// checkRequires re-validates the outputs a stage requires, at dispatch, so
// implement cannot start on a brief or plan that does not hold up.
func checkRequires(c *tickCtx, st Stage) error {
	for _, req := range st.Requires {
		rs, _ := c.def.Stage(req)
		out, _ := c.run.State[req].(map[string]any)
		if out == nil {
			return fmt.Errorf("%w: requires the output of %s, which is missing", ErrValidation, req)
		}
		var err error
		switch rs.Output.Validate {
		case "brief":
			_, err = ValidateBrief(out)
		case "plan":
			_, err = ValidatePlan(out)
		case "patch":
			_, err = ValidatePatch(out)
		}
		if err != nil {
			return fmt.Errorf("requires %s: %w", req, err)
		}
	}
	return nil
}

// startGate opens the gate row, or approves it at once when the auto
// expression holds over state and settings. The gate is found by its stage
// run first, so a crash between the insert and the transition does not
// open a second one.
func startGate(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	var g *Gate
	for i := range c.gates {
		if c.gates[i].StageRunID == sr.ID {
			g = &c.gates[i]
		}
	}
	spec := st.Gate
	if g == nil {
		payload := map[string]any{"workflow": c.run.Name, "stage": st.Name}
		if spec.Payload != "" {
			payload["output"] = c.run.State[spec.Payload]
		}
		if name := subjectName(c.run.Subject); name != "" {
			payload["subject"] = name
		}
		ng := Gate{RunID: c.run.ID, StageRunID: sr.ID, Kind: GateKindApprove, Status: GateOpen, Payload: payload}
		auto := false
		if spec.Auto != "" {
			ok, err := EvalExpr(spec.Auto, e.env(c))
			auto = err == nil && ok
			payload["auto"] = spec.Auto
		}
		now := e.now()
		if auto {
			ng.Status, ng.DecidedBy, ng.Note, ng.DecidedAt = GateApproved, "auto", "auto: "+spec.Auto, &now
		} else {
			hours := spec.ExpiresHours
			if hours <= 0 {
				if f, ok := number(c.settings["workflow_gate_hours"]); ok && f > 0 {
					hours = int(f)
				} else {
					hours = 48
				}
			}
			exp := now.Add(timeHours(hours))
			ng.ExpiresAt = &exp
		}
		created, err := e.store.CreateGate(ctx, ng)
		if err != nil {
			return err
		}
		c.gates = append(c.gates, created)
		g = &c.gates[len(c.gates)-1]
		if !auto {
			e.emitOn(ctx, ActorWorkflow, events.Gated, "workflow.gate_opened", "gate", created.ID, *c.run,
				map[string]any{"stage": st.Name, "expires_at": created.ExpiresAt})
		}
	}
	won, err := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageWaiting, Checkpoint: map[string]any{"gate_id": g.ID}, Started: true, At: e.now()})
	if err != nil || !won {
		return err
	}
	sr.Status = StageWaiting
	c.v.put(sr)
	return pollGate(ctx, e, c, st, sr)
}

// pollGate reads the gate: approved finishes the stage, rejected ends the
// run as rejected, an open gate past its expiry is marked expired and the
// run stays paused.
func pollGate(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	var g *Gate
	for i := range c.gates {
		if c.gates[i].StageRunID == sr.ID {
			g = &c.gates[i]
		}
	}
	if g == nil {
		// The waiting row lost its gate (deleted by hand): open a new one.
		won, err := e.store.TransitionStageRun(ctx, sr.ID, []string{StageWaiting}, StagePatch{Status: StagePending, At: e.now()})
		if err != nil || !won {
			return err
		}
		sr.Status = StagePending
		c.v.put(sr)
		return nil
	}
	waiting := []string{StageWaiting}
	switch g.Status {
	case GateApproved:
		out := map[string]any{"approved": true, "decided_by": g.DecidedBy, "note": g.Note, "gate_id": g.ID}
		if err := e.finish(ctx, c, sr, waiting, out, 0, "", nil); err != nil {
			return err
		}
		if c.run.ProposalID != "" && c.run.Name == "improve" {
			if p, err := e.store.GetProposal(ctx, c.run.ProposalID); err == nil && (p.Status == "proposed" || p.Status == "approved") {
				p.Status, p.ImproveRunID = "implementing", c.run.ID
				_ = e.store.UpdateProposal(ctx, p)
			}
		}
	case GateRejected:
		if err := e.finish(ctx, c, sr, waiting, map[string]any{"approved": false, "decided_by": g.DecidedBy, "note": g.Note, "gate_id": g.ID},
			0, "", fmt.Errorf("gate rejected%s", suffix(g.Note))); err != nil {
			return err
		}
		e.endRun(ctx, *c.run, RunRejected, "gate "+st.Name+" rejected"+suffix(g.Note), st.Name)
		c.stop = true
	case GateOpen:
		if g.ExpiresAt != nil && !e.now().Before(*g.ExpiresAt) {
			won, err := e.store.DecideGate(ctx, g.ID, []string{GateOpen}, GateExpired, "", "", e.now())
			if err != nil {
				return err
			}
			if won {
				g.Status = GateExpired
				e.store.Emit(ctx, ActorWorkflow, "", "workflow.gate_expired", "gate", g.ID,
					map[string]any{"workflow": c.run.Name, "run_id": c.run.ID, "stage": st.Name})
			}
		}
	}
	return nil
}

// Builtins run inside the tick: pending to running, the function, then
// done or failed. A builtin found running at the start of a tick was cut
// off by a crash and runs again; every builtin is written to be safe to
// repeat (commit finds its report by run, propose by the run's proposal).
type builtinFunc func(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) (map[string]any, error)

var builtins = map[string]builtinFunc{}

func init() {
	builtins["score"] = builtinScore
	builtins["commit"] = builtinCommit
	builtins["retro_summary"] = builtinRetroSummary
	builtins["watch_fetch"] = builtinWatchFetch
	builtins["eval"] = builtinEval
	builtins["propose"] = builtinPropose
}

func startBuiltin(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if st.Builtin == LeadApplyBuiltin {
		return startLeadApply(ctx, e, c, st, sr)
	}
	won, err := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageRunning, Started: true, At: e.now()})
	if err != nil || !won {
		return err
	}
	sr.Status = StageRunning
	c.v.put(sr)
	return pollBuiltin(ctx, e, c, st, sr)
}

func pollBuiltin(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if st.Builtin == LeadApplyBuiltin {
		return pollLeadApply(ctx, e, c, st, sr)
	}
	fn, ok := builtins[st.Builtin]
	if !ok {
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", fmt.Errorf("unknown builtin %s", st.Builtin))
	}
	out, ferr := fn(ctx, e, c, st, sr)
	if ferr == nil {
		ferr = e.validateOutput(ctx, st, orEmpty(out), "")
	}
	return e.finish(ctx, c, sr, runningOnly, out, 0, "", ferr)
}

// startCode dispatches a code stage as a codeworker_commands row after
// re-validating the outputs it requires.
func startCode(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if err := checkRequires(c, st); err != nil {
		won, terr := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageRunning, Started: true, At: e.now()})
		if terr != nil || !won {
			return terr
		}
		sr.Status = StageRunning
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", err)
	}
	budget := e.stageBudget(c, st)
	if budget < minStageUSD && st.BudgetShare > 0 {
		return e.exhaust(ctx, c, st, st.BudgetUSD(c.def.BudgetUSD))
	}
	in := stageInput(c, st, sr, budget)
	in["code_stage"] = st.CodeStage
	in["read_only"] = ReadOnlyStage(st.CodeStage)
	for _, k := range []string{"research", "plan", "implement"} {
		if v, ok := c.run.State[k]; ok {
			in[k] = v
		}
	}
	cmd := CodeCommand{
		StageRunID: sr.ID,
		Stage:      st.CodeStage,
		RunDir:     path.Join(e.deps.CodeRunRoot, c.run.ID, fmt.Sprintf("%s-%d", st.Name, sr.Attempt)),
		Cmd:        st.Command,
		Input:      in,
	}
	id, won, err := e.store.DispatchCommand(ctx, cmd)
	if err != nil || !won {
		return err
	}
	now := e.now()
	sr.Status, sr.CommandID, sr.StartedAt = StageRunning, id, &now
	c.v.put(sr)
	return nil
}

// codeTimeout is the code stage's limit: the settings row
// workflow_code_timeout_minutes when it is a positive number, else the
// engine's default.
func (e *Engine) codeTimeout(c *tickCtx) time.Duration {
	if f, ok := number(c.settings["workflow_code_timeout_minutes"]); ok && f > 0 {
		return time.Duration(f * float64(time.Minute))
	}
	return e.deps.CodeTimeout
}

// pollCode reads the command row the code worker consumer wrote back. A
// command still queued or running past the code stage timeout is failed
// first in its own row (so a consumer that finishes late cannot overwrite
// it) and then the stage fails with the reason; a code stage never waits
// forever on a consumer that is not running or a command that hangs.
func pollCode(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if sr.CommandID == "" {
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("running code stage has no command"))
	}
	cmd, err := e.store.Command(ctx, sr.CommandID)
	if errors.Is(err, ErrNotFound) {
		return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New("code worker command vanished"))
	}
	if err != nil {
		return err
	}
	if (cmd.Status == "queued" || cmd.Status == "running") && sr.StartedAt != nil {
		limit := e.codeTimeout(c)
		if waited := e.now().Sub(*sr.StartedAt); waited >= limit {
			reason := fmt.Sprintf("code stage %s timed out after %s with its command still %s", st.Name, limit.Round(time.Second), cmd.Status)
			if cmd.Status == "queued" {
				reason += "; no code worker consumer claimed it (is the improve profile's codeworker running?)"
			}
			won, err := e.store.ExpireCommand(ctx, cmd.ID, reason)
			if err != nil {
				return err
			}
			if !won {
				return nil // the consumer finished it just now; the next tick reads the result
			}
			return e.finish(ctx, c, sr, runningOnly, nil, 0, "", errors.New(reason))
		}
	}
	cost := 0.0
	if cmd.AgentRunID != "" {
		if ar, err := e.store.AgentRun(ctx, cmd.AgentRunID); err == nil {
			cost = ar.CostUSD
		}
	}
	switch cmd.Status {
	case "failed":
		return e.finish(ctx, c, sr, runningOnly, nil, cost, cmd.AgentRunID, errors.New(firstNonEmpty(cmd.Error, "code worker failed")))
	case "done":
		out := map[string]any{}
		for k, v := range cmd.Output {
			out[k] = v
		}
		ok, _ := cmd.Reply["ok"].(bool)
		out["reply"] = cmd.Reply
		if _, has := out["ok"]; !has {
			out["ok"] = ok
		}
		if !ok {
			msg := firstNonEmpty(str(cmd.Reply["error"]), "code worker replied not ok")
			if f := toList(cmd.Reply["forbidden"]); len(f) > 0 {
				msg = fmt.Sprintf("%s: %s (%v)", github.ErrForbiddenPath, msg, f)
			} else if ReadOnlyStage(st.CodeStage) && strings.Contains(msg, "read-only") {
				msg = ErrValidation.Error() + ": " + msg
			}
			return e.finish(ctx, c, sr, runningOnly, out, cost, cmd.AgentRunID, errors.New(msg))
		}
		verr := e.validateOutput(ctx, st, out, cmd.AgentRunID)
		return e.finish(ctx, c, sr, runningOnly, out, cost, cmd.AgentRunID, verr)
	}
	return nil
}

// startPR opens the pull request. The core composes the body from the stage
// outputs, refuses any forbidden path before the client does it again, and
// never merges.
func startPR(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if e.deps.GitHub == nil {
		return e.parkPR(ctx, c, sr)
	}
	branch := "mandate/improve-" + shortID(c.run.ID)
	won, err := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageRunning, Started: true,
		Checkpoint: map[string]any{"branch": branch, "opening": true}, At: e.now()})
	if err != nil || !won {
		return err
	}
	sr.Status = StageRunning
	c.v.put(sr)
	out, perr := e.openPR(ctx, c, st, branch)
	return e.finish(ctx, c, sr, runningOnly, out, 0, "", perr)
}

// parkPR holds a PR stage that has no suitable GitHub client: the stage
// run waits with the reason as its error (so the console shows it) and
// nothing is sent. It is not a failure; once the core restarts with the
// fine-grained token, the stage goes back to pending and opens the PR.
func (e *Engine) parkPR(ctx context.Context, c *tickCtx, sr StageRun) error {
	reason := "pull request not opened: " + firstNonEmpty(e.deps.GitHubOff, "no GitHub client is configured") +
		"; the stage waits and resumes after the core restarts with the token"
	won, err := e.store.TransitionStageRun(ctx, sr.ID, pendingOnly, StagePatch{Status: StageWaiting, Error: reason,
		Checkpoint: map[string]any{"parked": true}, At: e.now()})
	if err != nil || !won {
		return err
	}
	sr.Status, sr.Error = StageWaiting, reason
	c.v.put(sr)
	e.store.Emit(ctx, ActorWorkflow, "", "workflow.pr_parked", "stage_run", sr.ID,
		map[string]any{"workflow": c.run.Name, "run_id": c.run.ID, "reason": reason})
	return nil
}

// pollPR sees a parked PR stage, which goes back to pending once a client
// exists, or a PR stage left running by a crash mid-call. Whether the
// branch or the PR exists then is unknown, so it fails with the branch
// named rather than risk a second PR.
func pollPR(ctx context.Context, e *Engine, c *tickCtx, st Stage, sr StageRun) error {
	if sr.Status == StageWaiting {
		if e.deps.GitHub == nil {
			return nil
		}
		won, err := e.store.TransitionStageRun(ctx, sr.ID, []string{StageWaiting}, StagePatch{Status: StagePending, At: e.now()})
		if err != nil || !won {
			return err
		}
		sr.Status, sr.Error = StagePending, ""
		c.v.put(sr)
		return nil
	}
	return e.finish(ctx, c, sr, runningOnly, nil, 0, "", fmt.Errorf("interrupted while opening the pull request; check branch %v before retrying", sr.Checkpoint["branch"]))
}

// openPR does the PR stage's work and returns its output.
func (e *Engine) openPR(ctx context.Context, c *tickCtx, st Stage, branch string) (map[string]any, error) {
	if err := checkRequires(c, st); err != nil {
		return nil, err
	}
	brief, err := ValidateBrief(asMap(c.run.State["research"]))
	if err != nil {
		return nil, err
	}
	plan, err := ValidatePlan(asMap(c.run.State["plan"]))
	if err != nil {
		return nil, err
	}
	patch, err := ValidatePatch(asMap(c.run.State["implement"]))
	if err != nil {
		return nil, err
	}
	prop := e.runProposal(ctx, c)
	evalOut := asMap(c.run.State["eval"])
	verdict := str(evalOut["verdict"])
	labels := []string{"mandate-improve"}
	if verdict != VerdictPass {
		labels = append(labels, "eval-failed")
	}
	body := ComposePRBody(c.run, prop, brief, plan, asMap(c.run.State["test"]), evalOut)
	files := map[string][]byte{}
	for p, content := range patch.Files {
		files[p] = []byte(content)
	}
	title := firstNonEmpty(prop.Title, "Mandate improvement")
	if e.deps.GitHub == nil {
		return nil, errors.New("no GitHub client configured; the PR was not opened")
	}
	pr, sha, err := e.deps.GitHub.ProposeChange(ctx, github.Change{
		Base: e.deps.BaseBranch, Branch: branch, Message: "mandate: " + title, Title: "[mandate] " + title,
		Body: body, Labels: labels, Files: files, Deletions: patch.Deletions,
	})
	if err != nil {
		if errors.Is(err, github.ErrForbiddenPath) {
			return nil, fmt.Errorf("%w: %v", ErrValidation, err)
		}
		return nil, err
	}
	if prop.ID != "" {
		prop.PRURL, prop.PRNumber, prop.CommitSHA, prop.Status = pr.URL, pr.Number, sha, "pr_opened"
		_ = e.store.UpdateProposal(ctx, prop)
	}
	e.emit(ctx, events.OpenedPR, "workflow.pr_opened", *c.run, map[string]any{"pr_url": pr.URL, "pr_number": pr.Number,
		"branch": branch, "eval_verdict": verdict, "title": title, "labels": labels})
	return map[string]any{"pr_url": pr.URL, "pr_number": pr.Number, "commit_sha": sha, "branch": branch, "labels": labels, "eval_verdict": verdict}, nil
}

// runProposal is the run's proposal row, or the one in its state.
func (e *Engine) runProposal(ctx context.Context, c *tickCtx) Proposal {
	if c.run.ProposalID != "" {
		if p, err := e.store.GetProposal(ctx, c.run.ProposalID); err == nil {
			return p
		}
	}
	m := asMap(c.run.State["propose"])
	if m == nil {
		m = asMap(c.run.State["proposal"])
	}
	var p Proposal
	if m != nil {
		p.ID, p.Title, p.Metric, p.Rationale, p.ChangeKind = str(m["id"]), str(m["title"]), str(m["metric"]), str(m["rationale"]), str(m["change_kind"])
		p.ExpectedDelta, _ = number(m["expected_delta"])
		p.Scope = asMap(m["scope"])
	}
	return p
}

// ComposePRBody writes the pull request body from the stage outputs: the
// proposal, the research brief with its sources, the plan, the test log and
// the eval deltas. A PR without a research stage cannot be composed.
func ComposePRBody(run *Run, p Proposal, b Brief, plan Plan, test, eval map[string]any) string {
	var sb strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&sb, format, args...) }
	w("Opened by Mandate improve workflow, run %s. The core never merges; review and merge by hand.\n\n", run.ID)
	w("## Proposal\n\n")
	w("%s\n\n", firstNonEmpty(p.Title, "(untitled)"))
	if p.Rationale != "" {
		w("%s\n\n", p.Rationale)
	}
	w("Primary metric: %s, expected delta %.4f. Change kind: %s.\n\n", firstNonEmpty(p.Metric, "n/a"), p.ExpectedDelta, firstNonEmpty(p.ChangeKind, "n/a"))
	w("## Research brief\n\n%s\n\n", b.Summary)
	for _, f := range b.Findings {
		w("- %s\n", f)
	}
	if len(b.Findings) > 0 {
		w("\n")
	}
	w("Sources (each opened by the research session, cross-checked against its tool calls):\n\n")
	for _, s := range b.Sources {
		w("- %s (retrieved %s): \"%s\"\n", s.URL, s.RetrievedAt, oneLine(truncate(s.Excerpt, 240)))
	}
	w("\n## Plan\n\n")
	if plan.Summary != "" {
		w("%s\n\n", plan.Summary)
	}
	list := func(title string, items []string) {
		w("%s:\n\n", title)
		for _, it := range items {
			w("- %s\n", it)
		}
		w("\n")
	}
	list("Code map", plan.CodeMap)
	list("Tests", plan.Tests)
	list("Completion criteria", plan.CompletionCriteria)
	w("## Test log\n\n")
	if test == nil {
		w("No test stage output.\n\n")
	} else {
		w("Result: ok=%v", test["ok"])
		if r := asMap(test["reply"]); r != nil {
			w(", exit %v", r["exit"])
		}
		w("\n\n")
		if lg := firstNonEmpty(str(test["log_tail"]), str(test["log"])); lg != "" {
			w("```\n%s\n```\n\n", truncate(lg, 6000))
		}
	}
	w("## Eval\n\n")
	if eval == nil {
		w("No eval output.\n")
	} else {
		w("Verdict: %s. Primary %s moved %v (expected %v) over %v held-out items.\n\n", str(eval["verdict"]), str(eval["primary"]),
			eval["actual_delta"], eval["expected_delta"], eval["items"])
		if d := asMap(eval["deltas"]); len(d) > 0 {
			keys := make([]string, 0, len(d))
			for k := range d {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			w("| metric | delta |\n| --- | --- |\n")
			for _, k := range keys {
				w("| %s | %v |\n", k, d[k])
			}
			w("\n")
		}
		for _, r := range toList(eval["reasons"]) {
			w("- %v\n", r)
		}
	}
	return sb.String()
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
