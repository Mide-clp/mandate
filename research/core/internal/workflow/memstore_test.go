package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// memStore is the Store in memory, with the same guarded-update semantics
// as PGStore: a transition applies only from the expected prior status and
// a stage run is unique per (run, stage, index, attempt).
type memStore struct {
	clock func() time.Time

	mu        sync.Mutex
	seq       int
	workflows map[string]string
	runs      map[string]*Run
	stageRuns map[string]*StageRun
	order     []string
	gates     map[string]*Gate
	gateOrder []string
	jobs      map[string]*memJob
	agentRuns map[string]*AgentRun
	toolCalls map[string][]ToolCall
	commands  map[string]*CodeCommand
	proposals map[string]*Proposal
	settings  map[string]any
	evidence  map[string][]scoring.Row
	reports   map[string]ReportRow
	subjects  map[string]string
	watch     map[string][2]string
	diffs     []string
	evalItems []EvalItem
	evals     []EvalResult
	outcomes  []retro.Graded
	events    []memEvent
	createdAt map[string]time.Time
}

type memJob struct {
	ID      string
	Kind    string
	Payload map[string]any
	State   JobState
}

type memEvent struct {
	Verb  events.Verb
	Topic string
}

// clock, when set, stamps dispatched commands the way the database's now()
// does, so the code stage timeout can be tested.
func newMemStore() *memStore {
	return &memStore{workflows: map[string]string{}, runs: map[string]*Run{}, stageRuns: map[string]*StageRun{}, gates: map[string]*Gate{},
		jobs: map[string]*memJob{}, agentRuns: map[string]*AgentRun{}, toolCalls: map[string][]ToolCall{}, commands: map[string]*CodeCommand{},
		proposals: map[string]*Proposal{}, settings: map[string]any{"workflow_auto_priority": 2.0, "workflow_gate_hours": 48.0, "improve_weekly_budget_usd": 25.0},
		evidence: map[string][]scoring.Row{}, reports: map[string]ReportRow{}, subjects: map[string]string{}, watch: map[string][2]string{},
		createdAt: map[string]time.Time{}}
}

func (m *memStore) id(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%04d-0000-0000", prefix, m.seq)
}

func clone(v map[string]any) map[string]any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func in(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (m *memStore) UpsertWorkflow(ctx context.Context, d *Definition) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := d.Name + "/" + d.Hash
	if id, ok := m.workflows[key]; ok {
		return id, nil
	}
	id := m.id("wf")
	m.workflows[key] = id
	return id, nil
}

func (m *memStore) CreateRun(ctx context.Context, r Run) (Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.ID = m.id("run")
	r.Status = RunRunning
	r.State = clone(orEmpty(r.State))
	r.StartedAt = time.Now()
	cp := r
	m.runs[r.ID] = &cp
	return r, nil
}

func (m *memStore) GetRun(ctx context.Context, id string) (Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return Run{}, ErrNotFound
	}
	cp := *r
	cp.State = clone(r.State)
	return cp, nil
}

func (m *memStore) ActiveRuns(ctx context.Context) ([]Run, error) {
	m.mu.Lock()
	ids := []string{}
	for id, r := range m.runs {
		if in(r.Status, []string{RunRunning, RunWaitingGate, RunBudgetExhausted}) {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	sort.Strings(ids)
	var out []Run
	for _, id := range ids {
		r, _ := m.GetRun(ctx, id)
		out = append(out, r)
	}
	return out, nil
}

func (m *memStore) TransitionRun(ctx context.Context, id string, from []string, to string, p RunPatch) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok || !in(r.Status, from) {
		return false, nil
	}
	r.Status, r.Error = to, p.Error
	if p.Finished {
		at := p.At
		r.FinishedAt = &at
	}
	return true, nil
}

func (m *memStore) AddSpend(ctx context.Context, id string, usd float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[id].SpentUSD += usd
	return nil
}

func (m *memStore) AddBudget(ctx context.Context, id string, usd float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[id].BudgetUSD += usd
	return nil
}

func (m *memStore) MergeState(ctx context.Context, id, key string, value any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, _ := json.Marshal(value)
	var v any
	_ = json.Unmarshal(b, &v)
	if m.runs[id].State == nil {
		m.runs[id].State = map[string]any{}
	}
	m.runs[id].State[key] = v
	return nil
}

func (m *memStore) SetRunProposal(ctx context.Context, runID, proposalID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[runID].ProposalID = proposalID
	return nil
}

func (m *memStore) StageRuns(ctx context.Context, runID string) ([]StageRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []StageRun{}
	for _, id := range m.order {
		if sr := m.stageRuns[id]; sr.RunID == runID {
			cp := *sr
			cp.Output, cp.Input, cp.Checkpoint = clone(sr.Output), clone(sr.Input), clone(sr.Checkpoint)
			out = append(out, cp)
		}
	}
	return out, nil
}

func (m *memStore) CreateStageRun(ctx context.Context, s StageRun) (StageRun, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.order {
		sr := m.stageRuns[id]
		if sr.RunID == s.RunID && sr.Stage == s.Stage && sr.FanIndex == s.FanIndex && sr.Attempt == s.Attempt {
			return *sr, false, nil
		}
	}
	s.ID = m.id("sr")
	if s.Status == "" {
		s.Status = StagePending
	}
	cp := s
	m.stageRuns[s.ID] = &cp
	m.order = append(m.order, s.ID)
	return s, true, nil
}

func (m *memStore) TransitionStageRun(ctx context.Context, id string, from []string, p StagePatch) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sr, ok := m.stageRuns[id]
	if !ok || !in(sr.Status, from) {
		return false, nil
	}
	sr.Status = p.Status
	if p.Output != nil {
		sr.Output = clone(p.Output)
	}
	if p.Checkpoint != nil {
		sr.Checkpoint = clone(p.Checkpoint)
	}
	if p.CostUSD != nil {
		sr.CostUSD = *p.CostUSD
	}
	if p.AgentRunID != "" {
		sr.AgentRunID = p.AgentRunID
	}
	sr.Error = p.Error
	at := p.At
	if p.Started {
		sr.StartedAt = &at
	}
	if p.Finished {
		sr.FinishedAt = &at
	}
	return true, nil
}

func (m *memStore) DispatchJob(ctx context.Context, stageRunID, kind string, payload map[string]any, priority int, subjectID string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sr := m.stageRuns[stageRunID]
	if sr.Status != StagePending {
		return "", false, nil
	}
	id := m.id("job")
	m.jobs[id] = &memJob{ID: id, Kind: kind, Payload: clone(payload), State: JobState{Status: "queued"}}
	sr.Status, sr.JobID = StageRunning, id
	return id, true, nil
}

func (m *memStore) DispatchCommand(ctx context.Context, c CodeCommand) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sr := m.stageRuns[c.StageRunID]
	if sr.Status != StagePending {
		return "", false, nil
	}
	c.ID = m.id("cmd")
	c.Status = "queued"
	c.Input = clone(c.Input)
	cp := c
	m.commands[c.ID] = &cp
	sr.Status, sr.CommandID = StageRunning, c.ID
	if m.clock != nil {
		now := m.clock()
		sr.StartedAt = &now
	}
	return c.ID, true, nil
}

func (m *memStore) Job(ctx context.Context, id string) (JobState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return JobState{}, ErrNotFound
	}
	return j.State, nil
}

func (m *memStore) AgentRun(ctx context.Context, id string) (AgentRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.agentRuns[id]
	if !ok {
		return AgentRun{}, ErrNotFound
	}
	cp := *r
	cp.Report = clone(r.Report)
	return cp, nil
}

func (m *memStore) ToolCalls(ctx context.Context, runID string) ([]ToolCall, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]ToolCall(nil), m.toolCalls[runID]...), nil
}

func (m *memStore) Command(ctx context.Context, id string) (CodeCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.commands[id]
	if !ok {
		return CodeCommand{}, ErrNotFound
	}
	cp := *c
	cp.Output, cp.Reply = clone(c.Output), clone(c.Reply)
	return cp, nil
}

func (m *memStore) ExpireCommand(ctx context.Context, id, reason string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.commands[id]
	if !ok || (c.Status != "queued" && c.Status != "running") {
		return false, nil
	}
	c.Status, c.Error = "failed", reason
	return true, nil
}

func (m *memStore) CreateGate(ctx context.Context, g Gate) (Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g.ID = m.id("gate")
	if g.Status == "" {
		g.Status = GateOpen
	}
	g.Payload = clone(orEmpty(g.Payload))
	g.CreatedAt = time.Now()
	cp := g
	m.gates[g.ID] = &cp
	m.gateOrder = append(m.gateOrder, g.ID)
	return g, nil
}

func (m *memStore) GetGate(ctx context.Context, id string) (Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[id]
	if !ok {
		return Gate{}, ErrNotFound
	}
	return *g, nil
}

func (m *memStore) GatesForRun(ctx context.Context, runID string) ([]Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Gate{}
	for _, id := range m.gateOrder {
		if g := m.gates[id]; g.RunID == runID {
			out = append(out, *g)
		}
	}
	return out, nil
}

func (m *memStore) DecideGate(ctx context.Context, id string, from []string, status, decidedBy, note string, at time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[id]
	if !ok || !in(g.Status, from) {
		return false, nil
	}
	g.Status, g.DecidedBy, g.Note = status, decidedBy, note
	if status != GateExpired {
		g.DecidedAt = &at
	}
	return true, nil
}

func (m *memStore) Setting(ctx context.Context, key string) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings[key], nil
}

func (m *memStore) Settings(ctx context.Context) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]any{}
	for k, v := range m.settings {
		out[k] = v
	}
	return out, nil
}

func (m *memStore) CreateProposal(ctx context.Context, p Proposal) (Proposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.ID = m.id("prop")
	if p.Status == "" {
		p.Status = "proposed"
	}
	cp := p
	m.proposals[p.ID] = &cp
	return p, nil
}

func (m *memStore) GetProposal(ctx context.Context, id string) (Proposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.proposals[id]
	if !ok {
		return Proposal{}, ErrNotFound
	}
	return *p, nil
}

func (m *memStore) UpdateProposal(ctx context.Context, p Proposal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.proposals[p.ID]
	if !ok {
		return ErrNotFound
	}
	cur.Status, cur.ImproveRunID, cur.PRURL, cur.PRNumber, cur.CommitSHA, cur.EvalRunID, cur.EvalVerdict =
		p.Status, p.ImproveRunID, p.PRURL, p.PRNumber, p.CommitSHA, p.EvalRunID, p.EvalVerdict
	return nil
}

func (m *memStore) Emit(ctx context.Context, actor string, verb events.Verb, topic, entity, id string, payload map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, memEvent{Verb: verb, Topic: topic})
}

func (m *memStore) UpsertSubject(ctx context.Context, subject map[string]any) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := str(subject["name"]) + "/" + str(subject["identifier"])
	if id, ok := m.subjects[key]; ok {
		return id, nil
	}
	id := m.id("subj")
	m.subjects[key] = id
	return id, nil
}

func (m *memStore) SetSubjectStatus(ctx context.Context, subjectID, status string) error { return nil }

func (m *memStore) EvidenceForRuns(ctx context.Context, runIDs []string) ([]scoring.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []scoring.Row
	for _, id := range runIDs {
		out = append(out, m.evidence[id]...)
	}
	return out, nil
}

func (m *memStore) InsertReport(ctx context.Context, r ReportRow) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, x := range m.reports {
		if x.RunID == r.RunID {
			return id, nil
		}
	}
	id := m.id("rep")
	m.reports[id] = r
	return id, nil
}

func (m *memStore) WatchLast(ctx context.Context, url string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.watch[url]
	return w[0], w[1], nil
}

func (m *memStore) WatchRecord(ctx context.Context, url, label, hash, body, diff, runID string, changed bool, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.watch[url] = [2]string{hash, body}
	if changed {
		m.diffs = append(m.diffs, diff)
	}
	return nil
}

func (m *memStore) WorkflowSpendSince(ctx context.Context, name string, since time.Time) (float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0.0
	for _, r := range m.runs {
		if r.Name != name {
			continue
		}
		if in(r.Status, []string{RunRunning, RunWaitingGate, RunBudgetExhausted}) {
			total += max(r.BudgetUSD, r.SpentUSD)
		} else {
			total += r.SpentUSD
		}
	}
	return total, nil
}

func (m *memStore) RetroOutcomes(ctx context.Context, horizon int) ([]retro.Graded, error) {
	return m.outcomes, nil
}

func (m *memStore) EvalItems(ctx context.Context, setTag string) ([]EvalItem, error) {
	return m.evalItems, nil
}

func (m *memStore) RecordEval(ctx context.Context, proposalID, setTag string, r EvalResult) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evals = append(m.evals, r)
	return m.id("eval"), nil
}

func (m *memStore) ListRuns(ctx context.Context, status, name string, limit int) ([]Run, error) {
	var out []Run
	m.mu.Lock()
	for _, r := range m.runs {
		if (status == "" || r.Status == status) && (name == "" || r.Name == name) {
			out = append(out, *r)
		}
	}
	m.mu.Unlock()
	return out, nil
}

func (m *memStore) ListGates(ctx context.Context, status string, limit int) ([]Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Gate
	for _, id := range m.gateOrder {
		g := m.gates[id]
		if status == "" || g.Status == status || (status == "pending" && (g.Status == GateOpen || g.Status == GateExpired)) {
			out = append(out, *g)
		}
	}
	return out, nil
}

func (m *memStore) ListProposals(ctx context.Context, status string, limit int) ([]Proposal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Proposal
	for _, p := range m.proposals {
		if status == "" || p.Status == status {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m *memStore) OutcomeRows(ctx context.Context, horizon, limit int) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

var (
	_ Store  = (*memStore)(nil)
	_ Lister = (*memStore)(nil)
)

// Worker simulation helpers.

// queuedJobs returns the jobs a worker would claim, in creation order.
func (m *memStore) queuedJobs() []*memJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*memJob
	for _, j := range m.jobs {
		if j.State.Status == "queued" {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// completeJob finishes a job as the worker would: a runs row with the
// report and the cost, the job done (or failed when report is nil).
func (m *memStore) completeJob(jobID string, report map[string]any, cost float64, calls ...ToolCall) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[jobID]
	runID := m.id("arun")
	status := "done"
	if report == nil {
		status = "failed"
	}
	m.agentRuns[runID] = &AgentRun{ID: runID, Status: status, Report: clone(report), CostUSD: cost}
	m.toolCalls[runID] = calls
	j.State = JobState{Status: status, RunID: runID}
	if report == nil {
		j.State.Error = "agent failed"
	}
	return runID
}

// queuedCommands returns the code worker commands waiting.
func (m *memStore) queuedCommands() []*CodeCommand {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*CodeCommand
	for _, c := range m.commands {
		if c.Status == "queued" {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// completeCommand finishes a code command as the consumer would.
func (m *memStore) completeCommand(id string, ok bool, output map[string]any, cost float64, calls ...ToolCall) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.commands[id]
	runID := m.id("arun")
	m.agentRuns[runID] = &AgentRun{ID: runID, Status: "done", CostUSD: cost}
	m.toolCalls[runID] = calls
	c.Status, c.AgentRunID, c.Output = "done", runID, clone(output)
	c.Reply = map[string]any{"stage": c.Stage, "ok": ok, "exit": 0, "error": "", "changed": []any{}, "forbidden": []any{}}
	if !ok {
		c.Reply["error"] = "read-only stage changed the working tree; changes reverted"
	}
}

func (m *memStore) stageRunCount(runID, stage string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, sr := range m.stageRuns {
		if sr.RunID == runID && sr.Stage == stage {
			n++
		}
	}
	return n
}
