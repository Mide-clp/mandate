package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Run statuses.
const (
	RunRunning         = "running"
	RunWaitingGate     = "waiting_gate"
	RunBudgetExhausted = "budget_exhausted"
	RunDone            = "done"
	RunFailed          = "failed"
	RunRejected        = "rejected"
)

// Stage run statuses.
const (
	StagePending = "pending"
	StageRunning = "running"
	StageWaiting = "waiting" // a gate stage with an open gate
	StageDone    = "done"
	StageFailed  = "failed"
	StageSkipped = "skipped"
)

// Gate statuses and kinds.
const (
	GateOpen     = "open"
	GateApproved = "approved"
	GateRejected = "rejected"
	GateExpired  = "expired"

	GateKindApprove = "approve"
	GateKindTopUp   = "topup"
)

// ErrNotFound is returned by the Get methods for a missing row.
var ErrNotFound = errors.New("workflow: not found")

// Run is one workflow_runs row.
type Run struct {
	ID         string         `json:"id"`
	WorkflowID string         `json:"workflow_id"`
	Name       string         `json:"name"`
	Subject    map[string]any `json:"subject,omitempty"`
	SubjectID  string         `json:"subject_id,omitempty"`
	ProposalID string         `json:"proposal_id,omitempty"`
	Status     string         `json:"status"`
	State      map[string]any `json:"state"`
	BudgetUSD  float64        `json:"budget_usd"`
	SpentUSD   float64        `json:"spent_usd"`
	Pinned     map[string]any `json:"pinned"`
	Error      string         `json:"error,omitempty"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
	// InlineDef is the definition a run carries itself (migration 0060): a
	// lead chain compiles to one, validated by the same Parse checks plus the
	// inline allowlist, and the driver reads it instead of the registry.
	InlineDef *Definition `json:"inline_def,omitempty"`
}

// Remaining is the budget not yet spent.
func (r Run) Remaining() float64 {
	if rem := r.BudgetUSD - r.SpentUSD; rem > 0 {
		return rem
	}
	return 0
}

// StageRun is one stage_runs row.
type StageRun struct {
	ID         string         `json:"id"`
	RunID      string         `json:"run_id"`
	Stage      string         `json:"stage"`
	FanIndex   int            `json:"fan_index"`
	Attempt    int            `json:"attempt"`
	Status     string         `json:"status"`
	JobID      string         `json:"job_id,omitempty"`
	AgentRunID string         `json:"agent_run_id,omitempty"`
	CommandID  string         `json:"command_id,omitempty"`
	Input      map[string]any `json:"input,omitempty"`
	Output     map[string]any `json:"output,omitempty"`
	CostUSD    float64        `json:"cost_usd"`
	Checkpoint map[string]any `json:"checkpoint,omitempty"`
	NotBefore  *time.Time     `json:"not_before,omitempty"`
	Error      string         `json:"error,omitempty"`
	StartedAt  *time.Time     `json:"started_at,omitempty"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
}

// Terminal reports whether the stage run has reached an end state.
func (s StageRun) Terminal() bool {
	return s.Status == StageDone || s.Status == StageFailed || s.Status == StageSkipped
}

// StagePatch is what a stage run transition may set.
type StagePatch struct {
	Status     string
	Output     map[string]any
	Checkpoint map[string]any
	CostUSD    *float64
	AgentRunID string
	Error      string
	Started    bool
	Finished   bool
	At         time.Time
}

// RunPatch is what a run transition may set.
type RunPatch struct {
	Error    string
	Finished bool
	At       time.Time
}

// Gate is one gates row.
type Gate struct {
	ID         string         `json:"id"`
	RunID      string         `json:"run_id"`
	StageRunID string         `json:"stage_run_id,omitempty"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	Payload    map[string]any `json:"payload"`
	DecidedBy  string         `json:"decided_by,omitempty"`
	Note       string         `json:"note,omitempty"`
	ExpiresAt  *time.Time     `json:"expires_at,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	DecidedAt  *time.Time     `json:"decided_at,omitempty"`
}

// Proposal is one proposals row.
type Proposal struct {
	ID            string         `json:"id"`
	RunID         string         `json:"run_id,omitempty"`
	Source        string         `json:"source"`
	Title         string         `json:"title"`
	Rationale     string         `json:"rationale"`
	Metric        string         `json:"metric"`
	ExpectedDelta float64        `json:"expected_delta"`
	ChangeKind    string         `json:"change_kind"`
	Scope         map[string]any `json:"scope"`
	Status        string         `json:"status"`
	ImproveRunID  string         `json:"improve_run_id,omitempty"`
	PRURL         string         `json:"pr_url,omitempty"`
	PRNumber      int            `json:"pr_number,omitempty"`
	CommitSHA     string         `json:"commit_sha,omitempty"`
	EvalRunID     string         `json:"eval_run_id,omitempty"`
	EvalVerdict   string         `json:"eval_verdict,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

// Map is the proposal as the run state and the gate payload carry it.
func (p Proposal) Map() map[string]any {
	b, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// JobState is the part of a jobs row the driver polls.
type JobState struct {
	Status string
	RunID  string
	Error  string
}

// AgentRun is the part of a runs row the driver copies.
type AgentRun struct {
	ID      string
	Status  string
	Report  map[string]any
	CostUSD float64
	Error   string
}

// CodeCommand is one codeworker_commands row.
type CodeCommand struct {
	ID         string         `json:"id"`
	StageRunID string         `json:"stage_run_id"`
	Stage      string         `json:"stage"`
	RunDir     string         `json:"run_dir"`
	Cmd        []string       `json:"cmd"`
	Input      map[string]any `json:"input"`
	Status     string         `json:"status"`
	Reply      map[string]any `json:"reply,omitempty"`
	Output     map[string]any `json:"output,omitempty"`
	AgentRunID string         `json:"agent_run_id,omitempty"`
	Error      string         `json:"error,omitempty"`
}

// ReportRow is what the commit builtin writes.
type ReportRow struct {
	SubjectID string
	RunID     string // the synthesis agent run
	Report    map[string]any
	Score     *scoring.Result
}

// Store is everything the driver, the builtins and the API read and write.
// PGStore implements it on a pool; the tests use an in-memory store.
type Store interface {
	UpsertWorkflow(ctx context.Context, d *Definition) (string, error)
	CreateRun(ctx context.Context, r Run) (Run, error)
	GetRun(ctx context.Context, id string) (Run, error)
	ActiveRuns(ctx context.Context) ([]Run, error)
	TransitionRun(ctx context.Context, id string, from []string, to string, p RunPatch) (bool, error)
	AddSpend(ctx context.Context, id string, usd float64) error
	AddBudget(ctx context.Context, id string, usd float64) error
	MergeState(ctx context.Context, id, key string, value any) error

	StageRuns(ctx context.Context, runID string) ([]StageRun, error)
	CreateStageRun(ctx context.Context, s StageRun) (StageRun, bool, error)
	TransitionStageRun(ctx context.Context, id string, from []string, p StagePatch) (bool, error)
	DispatchJob(ctx context.Context, stageRunID, kind string, payload map[string]any, priority int, subjectID string) (string, bool, error)
	DispatchCommand(ctx context.Context, c CodeCommand) (string, bool, error)
	Job(ctx context.Context, id string) (JobState, error)
	AgentRun(ctx context.Context, id string) (AgentRun, error)
	ToolCalls(ctx context.Context, runID string) ([]ToolCall, error)
	Command(ctx context.Context, id string) (CodeCommand, error)
	// ExpireCommand fails a queued or running command with reason, so a
	// consumer that finishes it later cannot overwrite the verdict. It
	// reports whether this call moved the row.
	ExpireCommand(ctx context.Context, id, reason string) (bool, error)

	CreateGate(ctx context.Context, g Gate) (Gate, error)
	GetGate(ctx context.Context, id string) (Gate, error)
	GatesForRun(ctx context.Context, runID string) ([]Gate, error)
	DecideGate(ctx context.Context, id string, from []string, status, decidedBy, note string, at time.Time) (bool, error)

	Setting(ctx context.Context, key string) (any, error)
	Settings(ctx context.Context) (map[string]any, error)

	CreateProposal(ctx context.Context, p Proposal) (Proposal, error)
	GetProposal(ctx context.Context, id string) (Proposal, error)
	UpdateProposal(ctx context.Context, p Proposal) error
	SetRunProposal(ctx context.Context, runID, proposalID string) error

	Emit(ctx context.Context, actor string, verb events.Verb, topic, entity, id string, payload map[string]any)

	UpsertSubject(ctx context.Context, subject map[string]any) (string, error)
	SetSubjectStatus(ctx context.Context, subjectID, status string) error
	EvidenceForRuns(ctx context.Context, runIDs []string) ([]scoring.Row, error)
	InsertReport(ctx context.Context, r ReportRow) (string, error)

	WatchLast(ctx context.Context, url string) (hash, body string, err error)
	WatchRecord(ctx context.Context, url, label, hash, body, diff, runID string, changed bool, at time.Time) error

	// WorkflowSpendSince is the money committed to runs of one workflow
	// started at or after since: the budget of an active run, the spend of
	// a finished one. The improve workflow's weekly cap reads it.
	WorkflowSpendSince(ctx context.Context, name string, since time.Time) (float64, error)
	RetroOutcomes(ctx context.Context, horizon int) ([]retro.Graded, error)
	EvalItems(ctx context.Context, setTag string) ([]EvalItem, error)
	RecordEval(ctx context.Context, proposalID, setTag string, r EvalResult) (string, error)
}

// Lister is the read side the API needs on top of Store.
type Lister interface {
	ListRuns(ctx context.Context, status, name string, limit int) ([]Run, error)
	ListGates(ctx context.Context, status string, limit int) ([]Gate, error)
	ListProposals(ctx context.Context, status string, limit int) ([]Proposal, error)
	OutcomeRows(ctx context.Context, horizon, limit int) ([]map[string]any, error)
}

// Patch helpers.

func f64(v float64) *float64 { return &v }
