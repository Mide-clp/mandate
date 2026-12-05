package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/github"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// ActorWorkflow is the actor on every event the engine writes.
const ActorWorkflow = "Workflow"

// TickEvery is the driver's period.
const TickEvery = 5 * time.Second

// minStageUSD is the least a costed stage is dispatched with; below it the
// run is out of budget.
const minStageUSD = 0.01

// DefaultCodeTimeout is how long a code stage may wait for the code worker,
// queued and running together, before it fails. The settings row
// workflow_code_timeout_minutes overrides it.
const DefaultCodeTimeout = 90 * time.Minute

// JobKindStage is the jobs.kind the worker's stages.py consumes.
const JobKindStage = "stage"

// PROpener is the part of the GitHub client the PR stage calls. The client
// has no merge call, and nothing here adds one.
type PROpener interface {
	ProposeChange(ctx context.Context, ch github.Change) (github.PullRequest, string, error)
}

// Deps is what the engine needs from outside. Every field has a default.
type Deps struct {
	Store       Store                                                               // default NewPGStore(pool)
	Registry    *Registry                                                           // default Load(Agents)
	Agents      []string                                                            // default DefaultAgents
	Now         func() time.Time                                                    // default time.Now().UTC()
	Every       time.Duration                                                       // default TickEvery
	GitHub      PROpener                                                            // default PROpenerFromEnv (the fine-grained token only); nil parks the PR stage
	GitHubOff   string                                                              // why GitHub is nil, the sentence a parked PR stage shows
	BaseBranch  string                                                              // default MANDATE_RESEARCH_GITHUB_BASE or main
	Fetch       func(ctx context.Context, url string) ([]byte, error)               // the weekly watch's fetcher
	CodeRunRoot string                                                              // default /tmp/runs, the code worker's run_dir root
	CodeTimeout time.Duration                                                       // default DefaultCodeTimeout; the settings row workflow_code_timeout_minutes wins when set
	ReplayEval  func(ctx context.Context, p Proposal, run Run) (*EvalResult, error) // the prompt-change eval hook; nil means replay-pending
	// LeadApply carries out one accepted lead step (the lead_apply builtin);
	// nil fails such a stage with the reason, so nothing runs unwired.
	LeadApply LeadApplier
}

// Engine drives workflow runs. One engine per process; Tick is not
// reentrant, and the guarded updates make a second process harmless.
type Engine struct {
	store Store
	reg   *Registry
	deps  Deps
	wfIDs map[string]string
}

// NewEngine fills the defaults the tests do not set, validates the
// definitions and upserts them so every run references its version.
func NewEngine(ctx context.Context, deps Deps) (*Engine, error) {
	if deps.Store == nil {
		return nil, errors.New("workflow: no store")
	}
	if deps.Agents == nil {
		deps.Agents = DefaultAgents
	}
	if deps.Registry == nil {
		reg, err := Load(deps.Agents)
		if err != nil {
			return nil, fmt.Errorf("workflow: definitions: %w", err)
		}
		deps.Registry = reg
	}
	if deps.Now == nil {
		deps.Now = func() time.Time { return time.Now().UTC() }
	}
	if deps.Every <= 0 {
		deps.Every = TickEvery
	}
	if deps.BaseBranch == "" {
		deps.BaseBranch = envOr("MANDATE_RESEARCH_GITHUB_BASE", "main")
	}
	if deps.Fetch == nil {
		deps.Fetch = httpFetch
	}
	if deps.CodeRunRoot == "" {
		deps.CodeRunRoot = "/tmp/runs"
	}
	if deps.CodeTimeout <= 0 {
		deps.CodeTimeout = DefaultCodeTimeout
	}
	e := &Engine{store: deps.Store, reg: deps.Registry, deps: deps, wfIDs: map[string]string{}}
	for _, name := range e.reg.Names() {
		d, _ := e.reg.Get(name)
		id, err := e.store.UpsertWorkflow(ctx, d)
		if err != nil {
			return nil, fmt.Errorf("workflow: upsert %s: %w", name, err)
		}
		e.wfIDs[name] = id
	}
	return e, nil
}

// Driver runs the engine every five seconds until ctx ends. Register it in
// main.go with `go workflow.Driver(ctx, pool, workflow.Deps{})`.
func Driver(ctx context.Context, pool *pgxpool.Pool, deps Deps) {
	if deps.Store == nil {
		deps.Store = NewPGStore(pool)
	}
	if deps.GitHub == nil && deps.GitHubOff == "" {
		deps.GitHub, deps.GitHubOff = PROpenerFromEnv()
	}
	if deps.GitHub == nil {
		log.Printf("workflow: PR stages will park: %s", deps.GitHubOff)
	}
	if deps.ReplayEval == nil {
		log.Printf("workflow: no replay eval hook; prompt and code proposals get the verdict %s", VerdictReplayPending)
	}
	e, err := NewEngine(ctx, deps)
	if err != nil {
		log.Printf("workflow: driver not started: %v", err)
		return
	}
	loops.Go(ctx, WeeklyWatchLoopName, func(ctx context.Context) { WeeklyWatch(ctx, pool, e) })
	log.Printf("workflow: driver ticking every %s over %s", e.deps.Every, strings.Join(e.reg.Names(), ", "))
	t := time.NewTicker(e.deps.Every)
	defer t.Stop()
	for {
		if err := e.Tick(ctx); err != nil && ctx.Err() == nil {
			log.Printf("workflow: tick: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// PROpenerFromEnv is the PR stage's GitHub client: the fine-grained token in
// GITHUB_PR_TOKEN_FILE and nothing else. It never falls back to the classic
// token in GITHUB_API_TOKEN_FILE. Without a usable token it returns nil and
// the plain reason a parked PR stage shows.
func PROpenerFromEnv() (PROpener, string) {
	c, err := github.NewForPRs(envOr("MANDATE_RESEARCH_GITHUB_OWNER", "mide-clp"), envOr("MANDATE_RESEARCH_GITHUB_REPO", "mandate"))
	if err != nil {
		return nil, err.Error()
	}
	return c, ""
}

// Registry returns the loaded definitions.
func (e *Engine) Registry() *Registry { return e.reg }

// Store returns the engine's store.
func (e *Engine) Store() Store { return e.store }

func (e *Engine) now() time.Time { return e.deps.Now() }

// StartRequest is what a run starts from.
type StartRequest struct {
	Subject    map[string]any `json:"subject"`
	SubjectID  string         `json:"subject_id"`
	ProposalID string         `json:"proposal_id"`
}

// ErrRefused is returned when a run may not start; the message says why.
var ErrRefused = errors.New("refused")

// Start creates a run of the named workflow.
func (e *Engine) Start(ctx context.Context, name string, req StartRequest) (Run, error) {
	d, ok := e.reg.Get(name)
	if !ok {
		return Run{}, fmt.Errorf("%w: no workflow named %q", ErrRefused, name)
	}
	run := Run{WorkflowID: e.wfIDs[name], Name: name, Subject: req.Subject, SubjectID: req.SubjectID, BudgetUSD: d.BudgetUSD, State: map[string]any{}}
	if name == "research" {
		if run.Subject == nil && run.SubjectID == "" {
			return Run{}, fmt.Errorf("%w: a research run needs a subject", ErrRefused)
		}
		if run.SubjectID == "" {
			id, err := e.store.UpsertSubject(ctx, run.Subject)
			if err != nil {
				return Run{}, err
			}
			run.SubjectID = id
		}
	}
	if req.ProposalID != "" {
		p, err := e.store.GetProposal(ctx, req.ProposalID)
		if err != nil {
			return Run{}, fmt.Errorf("proposal %s: %w", req.ProposalID, err)
		}
		switch p.Status {
		case "proposed", "approved":
		default:
			return Run{}, fmt.Errorf("%w: proposal %s is %s", ErrRefused, p.ID, p.Status)
		}
		run.ProposalID = p.ID
		run.State["proposal"] = p.Map()
	}
	settings, err := e.store.Settings(ctx)
	if err != nil {
		return Run{}, err
	}
	if name == "improve" {
		weekly := 25.0
		if f, ok := number(settings["improve_weekly_budget_usd"]); ok {
			weekly = f
		}
		spent, err := e.store.WorkflowSpendSince(ctx, name, e.now().Add(-7*24*time.Hour))
		if err != nil {
			return Run{}, err
		}
		if spent+d.BudgetUSD > weekly+1e-9 {
			return Run{}, fmt.Errorf("%w: the improve workflow has %s committed this week; another run of %s would pass the weekly budget of %s (settings improve_weekly_budget_usd)",
				ErrRefused, usd(spent), usd(d.BudgetUSD), usd(weekly))
		}
	}
	run.Pinned = map[string]any{
		"definition_hash":    d.Hash,
		"definition_version": d.Version,
		"score_version":      scoring.Version,
		"agents":             e.deps.Agents,
	}
	if mp, ok := settings["model_policy"]; ok {
		run.Pinned["model_policy"] = mp
	}
	created, err := e.store.CreateRun(ctx, run)
	if err != nil {
		return Run{}, err
	}
	if created.ProposalID != "" {
		if p, err := e.store.GetProposal(ctx, created.ProposalID); err == nil && name == "improve" {
			p.ImproveRunID = created.ID
			_ = e.store.UpdateProposal(ctx, p)
		}
	}
	e.emit(ctx, events.Started, "workflow.started", created, map[string]any{"budget_usd": created.BudgetUSD, "stages": len(d.Stages)})
	return created, nil
}

// StartInline creates a run that carries its own definition: an accepted
// lead chain. The definition passes the same checks as an embedded one
// (ParseInline) and is stored as a workflows row by its hash, so the run
// references a version like any other.
func (e *Engine) StartInline(ctx context.Context, d *Definition, req StartRequest) (Run, error) {
	if err := ParseInline(d, e.deps.Agents); err != nil {
		return Run{}, fmt.Errorf("%w: %v", ErrRefused, err)
	}
	wfID, err := e.store.UpsertWorkflow(ctx, d)
	if err != nil {
		return Run{}, err
	}
	run := Run{WorkflowID: wfID, Name: d.Name, Subject: req.Subject, SubjectID: req.SubjectID, BudgetUSD: d.BudgetUSD,
		State: map[string]any{}, InlineDef: d}
	run.Pinned = map[string]any{"definition_hash": d.Hash, "definition_version": d.Version, "inline": true}
	created, err := e.store.CreateRun(ctx, run)
	if err != nil {
		return Run{}, err
	}
	e.emit(ctx, events.Started, "workflow.started", created, map[string]any{"budget_usd": created.BudgetUSD, "stages": len(d.Stages), "inline": true})
	return created, nil
}

// defFor is the definition a run follows: its own inline one, else the
// registry's by name.
func (e *Engine) defFor(run Run) (*Definition, bool) {
	if run.InlineDef != nil {
		return run.InlineDef, true
	}
	return e.reg.Get(run.Name)
}

// Tick advances every active run once.
func (e *Engine) Tick(ctx context.Context) error {
	runs, err := e.store.ActiveRuns(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range runs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := e.advance(ctx, r); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r, err))
		}
	}
	return errors.Join(errs...)
}

// TopUp adds money to a run, approves its open top-up gate and resumes it.
func (e *Engine) TopUp(ctx context.Context, runID string, amount float64, by, note string) (Run, error) {
	if amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return Run{}, fmt.Errorf("%w: a top-up needs a positive amount", ErrRefused)
	}
	run, err := e.store.GetRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	switch run.Status {
	case RunDone, RunFailed, RunRejected:
		return Run{}, fmt.Errorf("%w: run is %s", ErrRefused, run.Status)
	}
	if err := e.store.AddBudget(ctx, runID, amount); err != nil {
		return Run{}, err
	}
	gates, err := e.store.GatesForRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	for _, g := range gates {
		if g.Kind == GateKindTopUp && (g.Status == GateOpen || g.Status == GateExpired) {
			if _, err := e.store.DecideGate(ctx, g.ID, []string{GateOpen, GateExpired}, GateApproved, by, note, e.now()); err != nil {
				return Run{}, err
			}
		}
	}
	if _, err := e.store.TransitionRun(ctx, runID, []string{RunBudgetExhausted}, RunRunning, RunPatch{At: e.now()}); err != nil {
		return Run{}, err
	}
	run, err = e.store.GetRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	e.emit(ctx, events.ToppedUp, "workflow.topped_up", run, map[string]any{"amount_usd": amount, "provider": run.Name + " run", "balance_usd": run.Remaining()})
	return run, nil
}

// DecideGate approves or rejects a gate. A top-up gate is approved through
// TopUp with an amount; rejecting one ends the run as rejected.
func (e *Engine) DecideGate(ctx context.Context, gateID string, approve bool, amount float64, by, note string) (Gate, error) {
	g, err := e.store.GetGate(ctx, gateID)
	if err != nil {
		return Gate{}, err
	}
	if g.Status != GateOpen && g.Status != GateExpired {
		return g, fmt.Errorf("%w: gate is already %s", ErrRefused, g.Status)
	}
	if g.Kind == GateKindTopUp {
		if approve {
			if _, err := e.TopUp(ctx, g.RunID, amount, by, note); err != nil {
				return g, err
			}
			return e.store.GetGate(ctx, gateID)
		}
		won, err := e.store.DecideGate(ctx, gateID, []string{GateOpen, GateExpired}, GateRejected, by, note, e.now())
		if err != nil {
			return g, err
		}
		run, err := e.store.GetRun(ctx, g.RunID)
		if err == nil {
			if won {
				e.emitOn(ctx, actorFor(by), events.Rejected, "workflow.gate_decided", "gate", gateID, run,
					map[string]any{"kind": g.Kind, "decision": GateRejected, "decided_by": by, "note": note})
			}
			e.endRun(ctx, run, RunRejected, "budget top-up declined"+suffix(note), "")
		}
		return e.store.GetGate(ctx, gateID)
	}
	status := GateRejected
	if approve {
		status = GateApproved
	}
	won, err := e.store.DecideGate(ctx, gateID, []string{GateOpen, GateExpired}, status, by, note, e.now())
	if err != nil {
		return g, err
	}
	if !won {
		return g, fmt.Errorf("%w: gate was decided concurrently", ErrRefused)
	}
	if run, err := e.store.GetRun(ctx, g.RunID); err == nil {
		verb := events.Rejected
		if approve {
			verb = events.Approved
		}
		stage := str(g.Payload["stage"])
		e.emitOn(ctx, actorFor(by), verb, "workflow.gate_decided", "gate", gateID, run,
			map[string]any{"kind": g.Kind, "decision": status, "stage": stage, "decided_by": by, "note": note})
	}
	return e.store.GetGate(ctx, gateID)
}

// view is one run's stage runs indexed by stage and fan index, latest
// attempt last.
type view struct {
	rows map[string]map[int][]StageRun
}

func newView(srs []StageRun) *view {
	v := &view{rows: map[string]map[int][]StageRun{}}
	for _, sr := range srs {
		v.put(sr)
	}
	return v
}

func (v *view) put(sr StageRun) {
	m := v.rows[sr.Stage]
	if m == nil {
		m = map[int][]StageRun{}
		v.rows[sr.Stage] = m
	}
	list := m[sr.FanIndex]
	for i := range list {
		if list[i].ID == sr.ID || list[i].Attempt == sr.Attempt {
			list[i] = sr
			m[sr.FanIndex] = list
			return
		}
	}
	list = append(list, sr)
	for i := len(list) - 1; i > 0 && list[i].Attempt < list[i-1].Attempt; i-- {
		list[i], list[i-1] = list[i-1], list[i]
	}
	m[sr.FanIndex] = list
}

func (v *view) latest(stage string, idx int) (StageRun, bool) {
	list := v.rows[stage][idx]
	if len(list) == 0 {
		return StageRun{}, false
	}
	return list[len(list)-1], true
}

// Aggregate stage statuses the driver reasons about.
const (
	aggNone     = ""
	aggActive   = "active"
	aggRetrying = "retrying"
	aggDone     = "done"
	aggSkipped  = "skipped"
	aggFailed   = "failed"
)

func fanWidth(st Stage) int {
	if st.Type == TypeFanOut {
		return len(st.Agents)
	}
	return 1
}

// slotStatus is one fan index's status.
func (v *view) slotStatus(st Stage, idx int) (string, StageRun) {
	sr, ok := v.latest(st.Name, idx)
	if !ok {
		return aggNone, sr
	}
	switch sr.Status {
	case StageDone:
		return aggDone, sr
	case StageSkipped:
		return aggSkipped, sr
	case StageFailed:
		if retryable(sr.Error) && sr.Attempt <= st.Retries {
			return aggRetrying, sr
		}
		return aggFailed, sr
	}
	return aggActive, sr
}

// status aggregates a stage over its fan indexes.
func (v *view) status(st Stage) string {
	n := fanWidth(st)
	none, active, failed, skipped := 0, 0, 0, 0
	for i := 0; i < n; i++ {
		s, _ := v.slotStatus(st, i)
		switch s {
		case aggNone:
			none++
		case aggActive, aggRetrying:
			active++
		case aggFailed:
			failed++
		case aggSkipped:
			skipped++
		}
	}
	switch {
	case none == n:
		return aggNone
	case none > 0 || active > 0:
		return aggActive
	case skipped == n:
		return aggSkipped
	case st.Type == TypeFanOut && failed <= st.AllowedFailure:
		return aggDone
	case failed > 0:
		return aggFailed
	}
	return aggDone
}

// output is a finished stage's contribution to the run state.
func (v *view) output(st Stage) map[string]any {
	if st.Type != TypeFanOut {
		sr, _ := v.latest(st.Name, 0)
		return sr.Output
	}
	out := map[string]any{}
	var failed []string
	for i, agent := range st.Agents {
		sr, ok := v.latest(st.Name, i)
		if ok && sr.Status == StageDone {
			out[agent] = sr.Output
		} else {
			failed = append(failed, agent)
		}
	}
	if len(failed) > 0 {
		out["_failed"] = failed
	}
	return out
}

// failure names the failing slot of a failed stage.
func (v *view) failure(st Stage) string {
	var parts []string
	for i := 0; i < fanWidth(st); i++ {
		if s, sr := v.slotStatus(st, i); s == aggFailed {
			who := st.Name
			if st.Type == TypeFanOut {
				who = st.Name + "/" + st.Agents[i]
			}
			parts = append(parts, who+": "+sr.Error)
		}
	}
	return strings.Join(parts, "; ")
}

func (v *view) depsMet(st Stage, def *Definition) bool {
	for _, dep := range st.DependsOn {
		ds, _ := def.Stage(dep)
		switch v.status(*ds) {
		case aggDone, aggSkipped:
		default:
			return false
		}
	}
	return true
}

// retryable is false for validation and policy refusals, which would fail
// the same way again.
func retryable(errText string) bool {
	if errText == "" {
		return true
	}
	return !strings.HasPrefix(errText, ErrValidation.Error()) && !strings.Contains(errText, github.ErrForbiddenPath.Error()) &&
		!strings.HasPrefix(errText, "gate rejected")
}

// backoff before attempt n+1.
func backoff(attempt int) time.Duration {
	d := 30 * time.Second
	for i := 1; i < attempt && d < 30*time.Minute; i++ {
		d *= 2
	}
	return d
}

// advance moves one run as far as it can go this tick.
func (e *Engine) advance(ctx context.Context, run Run) error {
	def, ok := e.defFor(run)
	if !ok {
		e.endRun(ctx, run, RunFailed, "no definition named "+run.Name, "")
		return nil
	}
	srs, err := e.store.StageRuns(ctx, run.ID)
	if err != nil {
		return err
	}
	if err := e.reconcileSpend(ctx, &run, srs); err != nil {
		return err
	}
	if run.Status == RunBudgetExhausted {
		if run.Remaining() < minStageUSD {
			return nil
		}
		// Money arrived (a top-up whose transition was lost): resume.
		if won, err := e.store.TransitionRun(ctx, run.ID, []string{RunBudgetExhausted}, RunRunning, RunPatch{At: e.now()}); err != nil || !won {
			return err
		}
		run.Status = RunRunning
	}
	v := newView(srs)
	if run.State == nil {
		run.State = map[string]any{}
	}
	// A crash between a stage's done transition and the state merge is
	// repaired here: every finished stage's output is in the state.
	for _, st := range def.Stages {
		if s := v.status(st); s == aggDone || s == aggSkipped {
			if _, ok := run.State[st.Name]; !ok {
				out := v.output(st)
				if out == nil {
					out = map[string]any{}
				}
				if err := e.store.MergeState(ctx, run.ID, st.Name, out); err != nil {
					return err
				}
				run.State[st.Name] = out
			}
		}
	}
	settings, err := e.store.Settings(ctx)
	if err != nil {
		return err
	}
	gates, err := e.store.GatesForRun(ctx, run.ID)
	if err != nil {
		return err
	}
	c := &tickCtx{run: &run, def: def, v: v, settings: settings, gates: gates}
	c.held = HeldBy(settings, run.Name)
	for _, st := range def.Order() {
		switch v.status(st) {
		case aggDone, aggSkipped:
			continue
		case aggFailed:
			e.endRun(ctx, run, RunFailed, "stage "+v.failure(st), st.Name)
			return nil
		}
		if !v.depsMet(st, def) {
			continue
		}
		if err := e.stepStage(ctx, c, st); err != nil {
			return fmt.Errorf("stage %s: %w", st.Name, err)
		}
		if c.stop {
			return nil
		}
		switch v.status(st) {
		case aggDone, aggSkipped:
			out := v.output(st)
			if out == nil {
				out = map[string]any{}
			}
			if err := e.store.MergeState(ctx, run.ID, st.Name, out); err != nil {
				return err
			}
			run.State[st.Name] = out
		case aggFailed:
			e.endRun(ctx, run, RunFailed, "stage "+v.failure(st), st.Name)
			return nil
		}
	}
	waiting, done := false, true
	for _, st := range def.Stages {
		s := v.status(st)
		if s != aggDone && s != aggSkipped {
			done = false
		}
		for i := 0; i < fanWidth(st); i++ {
			if sr, ok := v.latest(st.Name, i); ok && sr.Status == StageWaiting {
				waiting = true
			}
		}
	}
	switch {
	case done:
		e.endRun(ctx, run, RunDone, "", "")
	case waiting && run.Status == RunRunning:
		_, err = e.store.TransitionRun(ctx, run.ID, []string{RunRunning}, RunWaitingGate, RunPatch{At: e.now()})
	case !waiting && run.Status == RunWaitingGate:
		_, err = e.store.TransitionRun(ctx, run.ID, []string{RunWaitingGate}, RunRunning, RunPatch{At: e.now()})
	}
	return err
}

// tickCtx is one run's working set during a tick.
type tickCtx struct {
	run      *Run
	def      *Definition
	v        *view
	settings map[string]any
	gates    []Gate
	stop     bool // the run left running or waiting_gate this tick
	// held is why no pending stage may start this tick: the kill switch,
	// Pause everything, or the pause of the section the run belongs to.
	// Running stages are still polled, so work already under way finishes.
	held string
}

// stepStage creates missing stage runs, retries failed ones and steps the
// active ones.
func (e *Engine) stepStage(ctx context.Context, c *tickCtx, st Stage) error {
	for idx := 0; idx < fanWidth(st); idx++ {
		status, sr := c.v.slotStatus(st, idx)
		switch status {
		case aggNone:
			nsr, err := e.createStageRun(ctx, c, st, idx, 1, nil)
			if err != nil {
				return err
			}
			sr = nsr
		case aggRetrying:
			nb := e.now().Add(backoff(sr.Attempt))
			nsr, err := e.createStageRun(ctx, c, st, idx, sr.Attempt+1, &nb)
			if err != nil {
				return err
			}
			e.store.Emit(ctx, ActorWorkflow, "", "workflow.stage_retry", "stage_run", nsr.ID,
				map[string]any{"workflow": c.run.Name, "run_id": c.run.ID, "stage": st.Name, "attempt": nsr.Attempt, "previous_error": sr.Error})
			sr = nsr
		case aggActive:
		default:
			continue
		}
		if sr.Terminal() {
			continue
		}
		if err := e.stepRow(ctx, c, st, sr); err != nil {
			return err
		}
		if c.stop {
			return nil
		}
	}
	return nil
}

// createStageRun inserts a stage run unless one exists for the same slot
// and attempt; a skip_if that holds creates it skipped.
func (e *Engine) createStageRun(ctx context.Context, c *tickCtx, st Stage, idx, attempt int, notBefore *time.Time) (StageRun, error) {
	sr := StageRun{RunID: c.run.ID, Stage: st.Name, FanIndex: idx, Attempt: attempt, Status: StagePending, NotBefore: notBefore}
	if st.SkipIf != "" {
		if ok, err := EvalExpr(st.SkipIf, e.env(c)); err == nil && ok {
			now := e.now()
			sr.Status, sr.FinishedAt, sr.Output = StageSkipped, &now, map[string]any{"skipped": st.SkipIf}
		}
	}
	created, _, err := e.store.CreateStageRun(ctx, sr)
	if err != nil {
		return created, err
	}
	c.v.put(created)
	return created, nil
}

// env is what expressions see: the run state, the settings and a few run
// facts.
func (e *Engine) env(c *tickCtx) map[string]any {
	return map[string]any{
		"state":    c.run.State,
		"settings": c.settings,
		"run": map[string]any{
			"id": c.run.ID, "name": c.run.Name, "has_proposal": c.run.ProposalID != "", "has_subject": c.run.SubjectID != "",
			"budget_usd": c.run.BudgetUSD, "spent_usd": c.run.SpentUSD, "remaining_usd": c.run.Remaining(),
		},
	}
}

// stepRow advances one stage run by its type.
func (e *Engine) stepRow(ctx context.Context, c *tickCtx, st Stage, sr StageRun) error {
	if sr.Status == StagePending && sr.NotBefore != nil && e.now().Before(*sr.NotBefore) {
		return nil
	}
	if sr.Status == StagePending && c.held != "" {
		return nil // nothing new starts while halted or paused; it resumes on the tick after
	}
	h, ok := handlers[st.Type]
	if !ok {
		return fmt.Errorf("no handler for stage type %s", st.Type)
	}
	switch sr.Status {
	case StagePending:
		return h.start(ctx, e, c, st, sr)
	case StageRunning, StageWaiting:
		return h.poll(ctx, e, c, st, sr)
	}
	return nil
}

// finish moves a stage run to done or failed with the guarded update and
// records it in the view.
func (e *Engine) finish(ctx context.Context, c *tickCtx, sr StageRun, from []string, output map[string]any, cost float64, agentRunID string, ferr error) error {
	p := StagePatch{Status: StageDone, Output: output, CostUSD: f64(cost), AgentRunID: agentRunID, Finished: true, At: e.now()}
	if ferr != nil {
		p.Status, p.Error = StageFailed, ferr.Error()
	}
	won, err := e.store.TransitionStageRun(ctx, sr.ID, from, p)
	if err != nil || !won {
		return err
	}
	c.run.SpentUSD += cost - sr.CostUSD // the store catches up at the next reconcile
	sr.Status, sr.Error, sr.CostUSD = p.Status, p.Error, cost
	if output != nil {
		sr.Output = output
	}
	if agentRunID != "" {
		sr.AgentRunID = agentRunID
	}
	now := e.now()
	sr.FinishedAt = &now
	c.v.put(sr)
	payload := map[string]any{"workflow": c.run.Name, "run_id": c.run.ID, "stage": sr.Stage, "fan_index": sr.FanIndex,
		"attempt": sr.Attempt, "status": sr.Status, "cost_usd": cost}
	if ferr != nil {
		payload["error"] = truncate(ferr.Error(), 300)
	}
	e.store.Emit(ctx, ActorWorkflow, "", "workflow.stage", "stage_run", sr.ID, payload)
	return nil
}

// reconcileSpend makes the run's spend the sum of its stage runs' costs.
// Spend is derived, never accumulated, so a crash between a stage's finish
// and the spend update cannot lose or double money.
func (e *Engine) reconcileSpend(ctx context.Context, run *Run, srs []StageRun) error {
	if srs == nil {
		var err error
		if srs, err = e.store.StageRuns(ctx, run.ID); err != nil {
			return err
		}
	}
	spent := 0.0
	for _, sr := range srs {
		spent += sr.CostUSD
	}
	if d := spent - run.SpentUSD; math.Abs(d) > 1e-9 {
		if err := e.store.AddSpend(ctx, run.ID, d); err != nil {
			return err
		}
		run.SpentUSD = spent
	}
	return nil
}

// endRun moves a run to a terminal status once and narrates it.
func (e *Engine) endRun(ctx context.Context, run Run, status, reason, stage string) {
	if fresh, err := e.store.GetRun(ctx, run.ID); err == nil {
		run.SpentUSD = fresh.SpentUSD // the in-memory figure may be ahead of the row
	}
	if err := e.reconcileSpend(ctx, &run, nil); err != nil {
		log.Printf("workflow: %s: spend: %v", run, err)
	}
	won, err := e.store.TransitionRun(ctx, run.ID, []string{RunRunning, RunWaitingGate, RunBudgetExhausted}, status,
		RunPatch{Error: reason, Finished: true, At: e.now()})
	if err != nil {
		log.Printf("workflow: %s: end %s: %v", run, status, err)
		return
	}
	if !won {
		return
	}
	payload := map[string]any{"status": status, "spent_usd": run.SpentUSD}
	verb := events.Finished
	switch status {
	case RunFailed:
		verb = events.Errored
		payload["error"] = truncate(reason, 300)
		payload["cause"] = truncate(reason, 300)
		payload["failed_at"] = stage
	case RunRejected:
		verb = events.Cancelled
		payload["reason"] = reason
	}
	e.emit(ctx, verb, "workflow.finished", run, payload)
	if run.ProposalID != "" && run.Name == "improve" {
		if p, err := e.store.GetProposal(ctx, run.ProposalID); err == nil {
			switch status {
			case RunRejected:
				p.Status = "rejected"
			case RunFailed:
				p.Status = "failed"
			case RunDone:
				if p.Status != "pr_opened" {
					p.Status = "done"
				}
			}
			_ = e.store.UpdateProposal(ctx, p)
		}
	}
}

// exhaust pauses a run that cannot fund its next stage and opens a top-up
// gate, once.
func (e *Engine) exhaust(ctx context.Context, c *tickCtx, st Stage, need float64) error {
	won, err := e.store.TransitionRun(ctx, c.run.ID, []string{RunRunning, RunWaitingGate}, RunBudgetExhausted, RunPatch{At: e.now()})
	if err != nil {
		return err
	}
	c.stop = true
	for _, g := range c.gates {
		if g.Kind == GateKindTopUp && (g.Status == GateOpen || g.Status == GateExpired) {
			return nil
		}
	}
	if !won {
		return nil
	}
	g, err := e.store.CreateGate(ctx, Gate{RunID: c.run.ID, Kind: GateKindTopUp, Status: GateOpen, Payload: map[string]any{
		"stage": st.Name, "budget_usd": c.run.BudgetUSD, "spent_usd": c.run.SpentUSD, "needed_usd": need,
		"reason": fmt.Sprintf("the run has %s left and stage %s needs %s", usd(c.run.Remaining()), st.Name, usd(need)),
	}})
	if err != nil {
		return err
	}
	c.gates = append(c.gates, g)
	e.emit(ctx, events.Paused, "workflow.budget_exhausted", *c.run,
		map[string]any{"stage": st.Name, "budget_usd": c.run.BudgetUSD, "spent_usd": c.run.SpentUSD, "gate_id": g.ID})
	return nil
}

// stageBudget is the lesser of the stage's own budget (its share of the run
// budget, split across a fan-out) and what the run has left after the
// budgets of stage runs still in flight.
func (e *Engine) stageBudget(c *tickCtx, st Stage) float64 {
	own := st.BudgetUSD(c.def.BudgetUSD) / float64(fanWidth(st))
	if st.BudgetShare == 0 {
		own = math.Inf(1)
	}
	inflight := 0.0
	for name, slots := range c.v.rows {
		ds, ok := c.def.Stage(name)
		if !ok || !costed(ds.Type) {
			continue
		}
		for _, list := range slots {
			if len(list) > 0 && list[len(list)-1].Status == StageRunning {
				if ds.BudgetShare > 0 {
					inflight += ds.BudgetUSD(c.def.BudgetUSD) / float64(fanWidth(*ds))
				}
			}
		}
	}
	left := c.run.BudgetUSD - c.run.SpentUSD - inflight
	if left < 0 {
		left = 0
	}
	return math.Min(own, left)
}

func costed(t string) bool {
	return t == TypeAgent || t == TypeModelCall || t == TypeFanOut || t == TypeCode
}

func (e *Engine) emit(ctx context.Context, verb events.Verb, topic string, run Run, extra map[string]any) {
	e.emitOn(ctx, ActorWorkflow, verb, topic, "workflow_run", run.ID, run, extra)
}

// emitOn writes one event about a run on any entity (a gate, a proposal),
// with the run's workflow and subject in the payload so the narration can
// name it.
func (e *Engine) emitOn(ctx context.Context, actor string, verb events.Verb, topic, entity, id string, run Run, extra map[string]any) {
	payload := map[string]any{"workflow": run.Name, "run_id": run.ID}
	if run.SubjectID != "" {
		payload["subject_id"] = run.SubjectID
	}
	if name := subjectName(run.Subject); name != "" {
		payload["subject"], payload["subject_name"] = name, name
	} else {
		payload["subject"] = run.Name + " run"
	}
	for k, v := range extra {
		payload[k] = v
	}
	e.store.Emit(ctx, actor, verb, topic, entity, id, payload)
}

// actorFor is the tape's actor for a decision: the operator for the console
// and the API, the engine for anything automatic.
func actorFor(by string) string {
	switch by {
	case "", "auto":
		return ActorWorkflow
	}
	return events.ActorYou
}

func subjectName(s map[string]any) string {
	if s == nil {
		return ""
	}
	if n := str(s["name"]); n != "" {
		return n
	}
	return str(s["identifier"])
}

// httpFetch is the weekly watch's default fetcher: a plain GET with a
// timeout and a 2 MB cap.
func httpFetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mandate weekly-watch")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func usd(v float64) string { return fmt.Sprintf("$%.2f", v) }

func suffix(note string) string {
	if strings.TrimSpace(note) == "" {
		return ""
	}
	return ": " + note
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// toMap round-trips a value through JSON into a map.
func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}
