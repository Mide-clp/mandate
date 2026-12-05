package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/core/internal/scoring"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// PGStore is the Store on a pgx pool. Every transition is one update with
// the expected prior status in its where clause; the returned bool says
// whether this process won it.
type PGStore struct{ pool *pgxpool.Pool }

// NewPGStore wraps a pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

var (
	_ Store  = (*PGStore)(nil)
	_ Lister = (*PGStore)(nil)
)

func (s *PGStore) UpsertWorkflow(ctx context.Context, d *Definition) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `insert into workflows (name, version, hash, definition, budget_usd) values ($1, $2, $3, $4, $5)
		on conflict (name, hash) do update set definition = excluded.definition, budget_usd = excluded.budget_usd returning id::text`,
		d.Name, d.Version, d.Hash, d.JSON(), d.BudgetUSD).Scan(&id)
	if err != nil {
		return "", err
	}
	for i, st := range d.Stages {
		cfg, _ := json.Marshal(st)
		deps := st.DependsOn
		if deps == nil {
			deps = []string{}
		}
		if _, err := s.pool.Exec(ctx, `insert into stages (workflow_id, name, position, type, depends_on, agent, budget_usd, config)
			values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8)
			on conflict (workflow_id, name) do update set position = excluded.position, type = excluded.type, depends_on = excluded.depends_on,
			    agent = excluded.agent, budget_usd = excluded.budget_usd, config = excluded.config`,
			id, st.Name, i, st.Type, deps, st.Agent, st.BudgetUSD(d.BudgetUSD), cfg); err != nil {
			return id, err
		}
	}
	return id, nil
}

const selectRun = `select id::text, workflow_id::text, name, coalesce(subject, '{}'::jsonb), coalesce(subject_id::text, ''), coalesce(proposal_id::text, ''),
	status, coalesce(state, '{}'::jsonb), budget_usd::float8, spent_usd::float8, coalesce(pinned, '{}'::jsonb), coalesce(error, ''), started_at, finished_at,
	coalesce(inline_def, 'null'::jsonb)
	from workflow_runs`

func scanRun(row pgx.Row) (Run, error) {
	var r Run
	var inline []byte
	err := row.Scan(&r.ID, &r.WorkflowID, &r.Name, &r.Subject, &r.SubjectID, &r.ProposalID, &r.Status, &r.State, &r.BudgetUSD, &r.SpentUSD,
		&r.Pinned, &r.Error, &r.StartedAt, &r.FinishedAt, &inline)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err == nil && len(inline) > 0 && string(inline) != "null" {
		var d Definition
		if jerr := json.Unmarshal(inline, &d); jerr == nil {
			r.InlineDef = &d
		}
	}
	return r, err
}

func (s *PGStore) CreateRun(ctx context.Context, r Run) (Run, error) {
	subj, _ := json.Marshal(orEmpty(r.Subject))
	state, _ := json.Marshal(orEmpty(r.State))
	pinned, _ := json.Marshal(orEmpty(r.Pinned))
	var inline []byte
	if r.InlineDef != nil {
		inline, _ = json.Marshal(r.InlineDef)
	}
	row := s.pool.QueryRow(ctx, `insert into workflow_runs (workflow_id, name, subject, subject_id, proposal_id, status, state, budget_usd, spent_usd, pinned, inline_def)
		values ($1, $2, $3, nullif($4, '')::uuid, nullif($5, '')::uuid, $6, $7, $8, 0, $9, $10::jsonb) returning `+strings.TrimPrefix(selectRun, "select ")[:strings.Index(strings.TrimPrefix(selectRun, "select "), "\n\tfrom")],
		r.WorkflowID, r.Name, subj, r.SubjectID, r.ProposalID, RunRunning, state, r.BudgetUSD, pinned, inline)
	return scanRun(row)
}

func (s *PGStore) GetRun(ctx context.Context, id string) (Run, error) {
	return scanRun(s.pool.QueryRow(ctx, selectRun+` where id = $1`, id))
}

func (s *PGStore) ActiveRuns(ctx context.Context) ([]Run, error) {
	rows, err := s.pool.Query(ctx, selectRun+` where status in ('running', 'waiting_gate', 'budget_exhausted') order by started_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRuns is for the API: newest first, optionally one status or name.
func (s *PGStore) ListRuns(ctx context.Context, status, name string, limit int) ([]Run, error) {
	rows, err := s.pool.Query(ctx, selectRun+` where ($1 = '' or status = $1) and ($2 = '' or name = $2) order by started_at desc limit $3`, status, name, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) TransitionRun(ctx context.Context, id string, from []string, to string, p RunPatch) (bool, error) {
	at := p.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var fin *time.Time
	if p.Finished {
		fin = &at
	}
	tag, err := s.pool.Exec(ctx, `update workflow_runs set status = $3, error = nullif($4, ''), finished_at = coalesce($5, finished_at), updated_at = $6
		where id = $1 and status = any($2)`, id, from, to, p.Error, fin, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PGStore) AddSpend(ctx context.Context, id string, usd float64) error {
	_, err := s.pool.Exec(ctx, `update workflow_runs set spent_usd = spent_usd + $2, updated_at = now() where id = $1`, id, usd)
	return err
}

func (s *PGStore) AddBudget(ctx context.Context, id string, usd float64) error {
	_, err := s.pool.Exec(ctx, `update workflow_runs set budget_usd = budget_usd + $2, updated_at = now() where id = $1`, id, usd)
	return err
}

func (s *PGStore) MergeState(ctx context.Context, id, key string, value any) error {
	b, _ := json.Marshal(value)
	_, err := s.pool.Exec(ctx, `update workflow_runs set state = coalesce(state, '{}'::jsonb) || jsonb_build_object($2::text, $3::jsonb), updated_at = now() where id = $1`, id, key, b)
	return err
}

func (s *PGStore) SetRunProposal(ctx context.Context, runID, proposalID string) error {
	_, err := s.pool.Exec(ctx, `update workflow_runs set proposal_id = $2, updated_at = now() where id = $1`, runID, proposalID)
	return err
}

const selectStageRun = `select id::text, run_id::text, stage, fan_index, attempt, status, coalesce(job_id::text, ''), coalesce(agent_run_id::text, ''),
	coalesce(command_id::text, ''), coalesce(input, '{}'::jsonb), coalesce(output, '{}'::jsonb), cost_usd::float8, coalesce(checkpoint, '{}'::jsonb),
	not_before, coalesce(error, ''), started_at, finished_at from stage_runs`

func scanStageRun(row pgx.Row) (StageRun, error) {
	var sr StageRun
	err := row.Scan(&sr.ID, &sr.RunID, &sr.Stage, &sr.FanIndex, &sr.Attempt, &sr.Status, &sr.JobID, &sr.AgentRunID, &sr.CommandID,
		&sr.Input, &sr.Output, &sr.CostUSD, &sr.Checkpoint, &sr.NotBefore, &sr.Error, &sr.StartedAt, &sr.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return sr, ErrNotFound
	}
	return sr, err
}

func (s *PGStore) StageRuns(ctx context.Context, runID string) ([]StageRun, error) {
	rows, err := s.pool.Query(ctx, selectStageRun+` where run_id = $1 order by created_at, fan_index, attempt`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StageRun{}
	for rows.Next() {
		sr, err := scanStageRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sr)
	}
	return out, rows.Err()
}

// CreateStageRun inserts the row unless (run, stage, index, attempt) exists;
// the existing row comes back with created false, so a restarted driver
// resumes it instead of duplicating it.
func (s *PGStore) CreateStageRun(ctx context.Context, sr StageRun) (StageRun, bool, error) {
	input, _ := json.Marshal(orEmpty(sr.Input))
	output, _ := json.Marshal(orEmpty(sr.Output))
	status := sr.Status
	if status == "" {
		status = StagePending
	}
	var id string
	err := s.pool.QueryRow(ctx, `insert into stage_runs (run_id, stage, fan_index, attempt, status, input, output, not_before, error, started_at, finished_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, ''), $10, $11)
		on conflict (run_id, stage, fan_index, attempt) do nothing returning id::text`,
		sr.RunID, sr.Stage, sr.FanIndex, sr.Attempt, status, input, output, sr.NotBefore, sr.Error, sr.StartedAt, sr.FinishedAt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := scanStageRun(s.pool.QueryRow(ctx, selectStageRun+` where run_id = $1 and stage = $2 and fan_index = $3 and attempt = $4`,
			sr.RunID, sr.Stage, sr.FanIndex, sr.Attempt))
		return existing, false, err
	}
	if err != nil {
		return sr, false, err
	}
	created, err := scanStageRun(s.pool.QueryRow(ctx, selectStageRun+` where id = $1`, id))
	return created, true, err
}

func (s *PGStore) TransitionStageRun(ctx context.Context, id string, from []string, p StagePatch) (bool, error) {
	at := p.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var started, finished *time.Time
	if p.Started {
		started = &at
	}
	if p.Finished {
		finished = &at
	}
	var output, checkpoint []byte
	if p.Output != nil {
		output, _ = json.Marshal(p.Output)
	}
	if p.Checkpoint != nil {
		checkpoint, _ = json.Marshal(p.Checkpoint)
	}
	tag, err := s.pool.Exec(ctx, `update stage_runs set status = $3,
			output = coalesce($4::jsonb, output), checkpoint = coalesce($5::jsonb, checkpoint), cost_usd = coalesce($6, cost_usd),
			agent_run_id = coalesce(nullif($7, '')::uuid, agent_run_id), error = nullif($8, ''),
			started_at = coalesce($9, started_at), finished_at = coalesce($10, finished_at)
		where id = $1 and status = any($2)`, id, from, p.Status, output, checkpoint, p.CostUSD, p.AgentRunID, p.Error, started, finished)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// DispatchJob inserts the jobs row and moves the stage run from pending to
// running in one transaction, so a crash cannot leave a job without its
// stage run or a running stage run without its job.
func (s *PGStore) DispatchJob(ctx context.Context, stageRunID, kind string, payload map[string]any, priority int, subjectID string) (string, bool, error) {
	b, _ := json.Marshal(payload)
	var jobID string
	ok := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id) values ($1, $2, $3, nullif($4, '')::uuid) returning id::text`,
			kind, b, priority, subjectID).Scan(&jobID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `update stage_runs set status = 'running', job_id = $2, started_at = now() where id = $1 and status = 'pending'`, stageRunID, jobID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errAlreadyDispatched
		}
		ok = true
		return nil
	})
	if errors.Is(err, errAlreadyDispatched) {
		return "", false, nil
	}
	return jobID, ok, err
}

var errAlreadyDispatched = errors.New("stage run already dispatched")

func (s *PGStore) DispatchCommand(ctx context.Context, c CodeCommand) (string, bool, error) {
	cmd, _ := json.Marshal(c.Cmd)
	input, _ := json.Marshal(orEmpty(c.Input))
	var id string
	ok := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into codeworker_commands (stage_run_id, stage, run_dir, cmd, input) values ($1, $2, $3, $4, $5) returning id::text`,
			c.StageRunID, c.Stage, c.RunDir, cmd, input).Scan(&id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `update stage_runs set status = 'running', command_id = $2, started_at = now() where id = $1 and status = 'pending'`, c.StageRunID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errAlreadyDispatched
		}
		ok = true
		return nil
	})
	if errors.Is(err, errAlreadyDispatched) {
		return "", false, nil
	}
	return id, ok, err
}

func (s *PGStore) Job(ctx context.Context, id string) (JobState, error) {
	var j JobState
	err := s.pool.QueryRow(ctx, `select status, coalesce(run_id::text, ''), coalesce(error, '') from jobs where id = $1`, id).Scan(&j.Status, &j.RunID, &j.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

func (s *PGStore) AgentRun(ctx context.Context, id string) (AgentRun, error) {
	var r AgentRun
	err := s.pool.QueryRow(ctx, `select id::text, status, coalesce(report, '{}'::jsonb), coalesce(cost_usd::float8, 0), coalesce(error, '') from runs where id = $1`, id).
		Scan(&r.ID, &r.Status, &r.Report, &r.CostUSD, &r.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func (s *PGStore) ToolCalls(ctx context.Context, runID string) ([]ToolCall, error) {
	rows, err := s.pool.Query(ctx, `select tool, coalesce(input->>'url', input->>'file_path', input->>'path', ''), coalesce(input->>'query', '')
		from tool_calls where run_id = $1 order by ts`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolCall
	for rows.Next() {
		var c ToolCall
		if err := rows.Scan(&c.Tool, &c.URL, &c.Query); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) Command(ctx context.Context, id string) (CodeCommand, error) {
	var c CodeCommand
	var cmd []byte
	err := s.pool.QueryRow(ctx, `select id::text, stage_run_id::text, stage, run_dir, cmd, coalesce(input, '{}'::jsonb), status, coalesce(reply, '{}'::jsonb),
		coalesce(output, '{}'::jsonb), coalesce(agent_run_id::text, ''), coalesce(error, '') from codeworker_commands where id = $1`, id).
		Scan(&c.ID, &c.StageRunID, &c.Stage, &c.RunDir, &cmd, &c.Input, &c.Status, &c.Reply, &c.Output, &c.AgentRunID, &c.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	_ = json.Unmarshal(cmd, &c.Cmd)
	return c, err
}

func (s *PGStore) ExpireCommand(ctx context.Context, id, reason string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `update codeworker_commands set status = 'failed', error = $2, finished_at = now()
		where id = $1 and status in ('queued', 'running')`, id, reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

const selectGate = `select id::text, run_id::text, coalesce(stage_run_id::text, ''), kind, status, coalesce(payload, '{}'::jsonb), coalesce(decided_by, ''),
	coalesce(note, ''), expires_at, created_at, decided_at from gates`

func scanGate(row pgx.Row) (Gate, error) {
	var g Gate
	err := row.Scan(&g.ID, &g.RunID, &g.StageRunID, &g.Kind, &g.Status, &g.Payload, &g.DecidedBy, &g.Note, &g.ExpiresAt, &g.CreatedAt, &g.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ErrNotFound
	}
	return g, err
}

func (s *PGStore) CreateGate(ctx context.Context, g Gate) (Gate, error) {
	payload, _ := json.Marshal(orEmpty(g.Payload))
	status := g.Status
	if status == "" {
		status = GateOpen
	}
	var id string
	if err := s.pool.QueryRow(ctx, `insert into gates (run_id, stage_run_id, kind, status, payload, decided_by, note, expires_at, decided_at)
		values ($1, nullif($2, '')::uuid, $3, $4, $5, nullif($6, ''), nullif($7, ''), $8, $9) returning id::text`,
		g.RunID, g.StageRunID, g.Kind, status, payload, g.DecidedBy, g.Note, g.ExpiresAt, g.DecidedAt).Scan(&id); err != nil {
		return g, err
	}
	return s.GetGate(ctx, id)
}

func (s *PGStore) GetGate(ctx context.Context, id string) (Gate, error) {
	return scanGate(s.pool.QueryRow(ctx, selectGate+` where id = $1`, id))
}

func (s *PGStore) GatesForRun(ctx context.Context, runID string) ([]Gate, error) {
	rows, err := s.pool.Query(ctx, selectGate+` where run_id = $1 order by created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Gate{}
	for rows.Next() {
		g, err := scanGate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ListGates lists gates for the API, newest first. status "" means every
// gate; "pending" means open or expired, the ones awaiting a decision.
func (s *PGStore) ListGates(ctx context.Context, status string, limit int) ([]Gate, error) {
	statuses := []string{GateOpen, GateApproved, GateRejected, GateExpired}
	switch status {
	case "":
	case "pending":
		statuses = []string{GateOpen, GateExpired}
	default:
		statuses = []string{status}
	}
	rows, err := s.pool.Query(ctx, selectGate+` where status = any($1) order by created_at desc limit $2`, statuses, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Gate{}
	for rows.Next() {
		g, err := scanGate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *PGStore) DecideGate(ctx context.Context, id string, from []string, status, decidedBy, note string, at time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `update gates set status = $3, decided_by = nullif($4, ''), note = nullif($5, ''), decided_at = case when $3 = 'expired' then decided_at else $6 end
		where id = $1 and status = any($2)`, id, from, status, decidedBy, note, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PGStore) Setting(ctx context.Context, key string) (any, error) {
	var v any
	err := s.pool.QueryRow(ctx, `select value from settings where key = $1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

func (s *PGStore) Settings(ctx context.Context) (map[string]any, error) {
	rows, err := s.pool.Query(ctx, `select key, value from settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var k string
		var v any
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

const selectProposal = `select id::text, coalesce(run_id::text, ''), source, title, coalesce(rationale, ''), metric, expected_delta, change_kind,
	coalesce(scope, '{}'::jsonb), status, coalesce(improve_run_id::text, ''), coalesce(pr_url, ''), coalesce(pr_number, 0), coalesce(commit_sha, ''),
	coalesce(eval_run_id::text, ''), coalesce(eval_verdict, ''), created_at from proposals`

func scanProposal(row pgx.Row) (Proposal, error) {
	var p Proposal
	err := row.Scan(&p.ID, &p.RunID, &p.Source, &p.Title, &p.Rationale, &p.Metric, &p.ExpectedDelta, &p.ChangeKind, &p.Scope, &p.Status,
		&p.ImproveRunID, &p.PRURL, &p.PRNumber, &p.CommitSHA, &p.EvalRunID, &p.EvalVerdict, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *PGStore) CreateProposal(ctx context.Context, p Proposal) (Proposal, error) {
	scope, _ := json.Marshal(orEmpty(p.Scope))
	if p.Status == "" {
		p.Status = "proposed"
	}
	if p.ChangeKind == "" {
		p.ChangeKind = "weights"
	}
	if p.Source == "" {
		p.Source = "manual"
	}
	var id string
	if err := s.pool.QueryRow(ctx, `insert into proposals (run_id, source, title, rationale, metric, expected_delta, change_kind, scope, status)
		values (nullif($1, '')::uuid, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text`,
		p.RunID, p.Source, p.Title, p.Rationale, p.Metric, p.ExpectedDelta, p.ChangeKind, scope, p.Status).Scan(&id); err != nil {
		return p, err
	}
	return s.GetProposal(ctx, id)
}

func (s *PGStore) GetProposal(ctx context.Context, id string) (Proposal, error) {
	return scanProposal(s.pool.QueryRow(ctx, selectProposal+` where id = $1`, id))
}

// ListProposals is for the API, newest first.
func (s *PGStore) ListProposals(ctx context.Context, status string, limit int) ([]Proposal, error) {
	rows, err := s.pool.Query(ctx, selectProposal+` where ($1 = '' or status = $1) order by created_at desc limit $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Proposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateProposal(ctx context.Context, p Proposal) error {
	_, err := s.pool.Exec(ctx, `update proposals set status = $2, improve_run_id = nullif($3, '')::uuid, pr_url = nullif($4, ''), pr_number = nullif($5, 0),
		commit_sha = nullif($6, ''), eval_run_id = nullif($7, '')::uuid, eval_verdict = nullif($8, ''), updated_at = now() where id = $1`,
		p.ID, p.Status, p.ImproveRunID, p.PRURL, p.PRNumber, p.CommitSHA, p.EvalRunID, p.EvalVerdict)
	return err
}

func (s *PGStore) Emit(ctx context.Context, actor string, verb events.Verb, topic, entity, id string, payload map[string]any) {
	events.EmitAs(ctx, s.pool, actor, verb, topic, entity, id, payload)
}

func (s *PGStore) UpsertSubject(ctx context.Context, subject map[string]any) (string, error) {
	kind := str(subject["kind"])
	if kind == "" {
		kind = "project"
	}
	var id string
	err := s.pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, url) values ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), nullif($5, ''))
		on conflict (kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, ''))
		do update set url = coalesce(excluded.url, subjects.url), updated_at = now() returning id::text`,
		kind, str(subject["chain"]), str(subject["identifier"]), str(subject["name"]), str(subject["url"])).Scan(&id)
	return id, err
}

func (s *PGStore) SetSubjectStatus(ctx context.Context, subjectID, status string) error {
	_, err := s.pool.Exec(ctx, `update subjects set status = $2, updated_at = now() where id = $1`, subjectID, status)
	return err
}

func (s *PGStore) EvidenceForRuns(ctx context.Context, runIDs []string) ([]scoring.Row, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `select coalesce(component, ''), coalesce(reliability, 'unknown'), supports from evidence where run_id = any($1::uuid[])`, runIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scoring.Row
	for rows.Next() {
		var r scoring.Row
		if err := rows.Scan(&r.Component, &r.Reliability, &r.Supports); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) InsertReport(ctx context.Context, r ReportRow) (string, error) {
	rep := r.Report
	unknowns, _ := json.Marshal(rep["unknowns"])
	risks, _ := json.Marshal(rep["risks"])
	blocked, _ := json.Marshal(rep["blocked_fetches"])
	valuation, _ := json.Marshal(rep["valuation"])
	var claimIDs []string
	for _, c := range toList(rep["claims"]) {
		if m, ok := c.(map[string]any); ok {
			if id := str(m["claim_id"]); id != "" {
				claimIDs = append(claimIDs, id)
			}
		}
	}
	var total *float64
	var components []byte
	version := ""
	if r.Score != nil {
		total = f64(r.Score.Total)
		components, _ = json.Marshal(r.Score)
		version = r.Score.Version
	}
	var confidence *float64
	if c, ok := number(rep["confidence"]); ok {
		confidence = &c
	}
	var horizon *int
	if h, ok := number(rep["horizon_days"]); ok {
		hi := int(h)
		horizon = &hi
	}
	// One report per synthesis run: a commit builtin re-run after a crash
	// finds the row it wrote instead of writing a second one.
	var id string
	err := s.pool.QueryRow(ctx, `select id::text from reports where run_id = $1 order by created_at limit 1`, r.RunID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	err = s.pool.QueryRow(ctx, `insert into reports (subject_id, run_id, summary, thesis, counter_thesis, confidence, unknowns, risks, blocked_fetches,
			score_total, score_components, score_version, scored_at, direction, horizon_days, valuation, claim_ids)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, nullif($12, ''), case when $10::numeric is null then null else now() end, nullif($13, ''), $14, $15, $16)
		returning id::text`,
		r.SubjectID, r.RunID, str(rep["summary"]), str(rep["thesis"]), str(rep["counter_thesis"]), confidence, unknowns, risks, blocked,
		total, components, version, str(rep["direction"]), horizon, valuation, claimIDs).Scan(&id)
	return id, err
}

func (s *PGStore) WatchLast(ctx context.Context, url string) (string, string, error) {
	var hash, body string
	err := s.pool.QueryRow(ctx, `select coalesce(last_hash, ''), coalesce(last_body, '') from watch_sources where url = $1`, url).Scan(&hash, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return hash, body, err
}

func (s *PGStore) WatchRecord(ctx context.Context, url, label, hash, body, diff, runID string, changed bool, at time.Time) error {
	var oldHash string
	_ = s.pool.QueryRow(ctx, `select coalesce(last_hash, '') from watch_sources where url = $1`, url).Scan(&oldHash)
	if _, err := s.pool.Exec(ctx, `insert into watch_sources (url, label, last_hash, last_body, checked_at, changed_at) values ($1, $2, $3, $4, $5::timestamptz, case when $6::boolean then $5::timestamptz else null end)
		on conflict (url) do update set label = excluded.label, last_hash = excluded.last_hash, last_body = excluded.last_body, checked_at = excluded.checked_at,
		changed_at = case when $6::boolean then excluded.checked_at else watch_sources.changed_at end`, url, label, hash, body, at, changed); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	_, err := s.pool.Exec(ctx, `insert into watch_diffs (url, run_id, old_hash, new_hash, diff, fetched_at) values ($1, nullif($2, '')::uuid, nullif($3, ''), $4, $5, $6)`,
		url, runID, oldHash, hash, diff, at)
	return err
}

func (s *PGStore) WorkflowSpendSince(ctx context.Context, name string, since time.Time) (float64, error) {
	var v float64
	err := s.pool.QueryRow(ctx, `select coalesce(sum(case when status in ('running', 'waiting_gate', 'budget_exhausted')
			then greatest(budget_usd, spent_usd) else spent_usd end), 0)::float8
		from workflow_runs where name = $1 and started_at >= $2`, name, since).Scan(&v)
	return v, err
}

func (s *PGStore) RetroOutcomes(ctx context.Context, horizon int) ([]retro.Graded, error) {
	return retro.NewPGStore(s.pool).Outcomes(ctx, horizon)
}

// EvalItems joins every 30-day outcome with its report's subject and the
// evidence rows behind it: the report's own run, its bundle's runs, and,
// for a report a research workflow committed, the agent runs of that
// workflow run. With a set tag only the frozen eval_cases of that set count.
func (s *PGStore) EvalItems(ctx context.Context, setTag string) ([]EvalItem, error) {
	rows, err := s.pool.Query(ctx, `select o.report_id::text, r.subject_id::text, r.score_total::float8, o.excess_return_pct, o.brier,
			o.direction_correct, coalesce(o.cost_usd, 0)
		from retro_outcomes o join reports r on r.id = o.report_id
		where o.horizon_days = 30 and ($1 = '' or r.id in (select report_id from eval_cases where set_tag = $1 and report_id is not null))
		order by o.graded_at`, setTag)
	if err != nil {
		return nil, err
	}
	var items []EvalItem
	index := map[string]int{}
	for rows.Next() {
		var it EvalItem
		g := &it.Outcome
		if err := rows.Scan(&it.ReportID, &it.SubjectID, &g.Score, &g.ExcessReturnPct, &g.Brier, &g.DirectionCorrect, &g.CostUSD); err != nil {
			rows.Close()
			return nil, err
		}
		g.ReportID, g.HorizonDays = it.ReportID, 30
		index[it.ReportID] = len(items)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ReportID)
	}
	ev, err := s.pool.Query(ctx, `with src as (
			select r.id as report_id, r.run_id from reports r where r.id = any($1::uuid[])
			union select r.id, x.id from reports r join runs x on x.bundle_id = r.bundle_id where r.id = any($1::uuid[]) and r.bundle_id is not null
			union select r.id, sr.agent_run_id from reports r
			    join stage_runs c on c.stage = 'commit' and c.output->>'report_id' = r.id::text
			    join stage_runs sr on sr.run_id = c.run_id and sr.agent_run_id is not null
			    where r.id = any($1::uuid[]))
		select src.report_id::text, coalesce(e.component, ''), coalesce(e.reliability, 'unknown'), e.supports
		from src join evidence e on e.run_id = src.run_id`, ids)
	if err != nil {
		return nil, err
	}
	defer ev.Close()
	for ev.Next() {
		var id string
		var row scoring.Row
		if err := ev.Scan(&id, &row.Component, &row.Reliability, &row.Supports); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			items[i].Rows = append(items[i].Rows, row)
		}
	}
	return items, ev.Err()
}

func (s *PGStore) RecordEval(ctx context.Context, proposalID, setTag string, r EvalResult) (string, error) {
	base, _ := json.Marshal(r.Baseline)
	cand, _ := json.Marshal(r.Candidate)
	metrics, _ := json.Marshal(map[string]any{"deltas": r.Deltas, "reasons": r.Reasons, "train_items": r.TrainItems})
	var id string
	err := s.pool.QueryRow(ctx, `insert into eval_runs (set_tag, kind, proposal_id, primary_metric, expected_delta, actual_delta, verdict, cost_usd,
			items, metrics, baseline, candidate, finished_at)
		values (nullif($1, ''), $2, nullif($3, '')::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, now()) returning id::text`,
		setTag, r.Kind, proposalID, r.Primary, r.Expected, r.Actual, r.Verdict, r.CostUSD, r.Items, metrics, base, cand).Scan(&id)
	return id, err
}

// OutcomeRows lists retro outcomes with their report and subject, newest
// first, for the API.
func (s *PGStore) OutcomeRows(ctx context.Context, horizon, limit int) ([]map[string]any, error) {
	rows, err := s.pool.Query(ctx, `select coalesce(jsonb_agg(x order by x.graded_at desc), '[]'::jsonb) from (
		select o.report_id::text as report_id, o.horizon_days, o.benchmark, o.return_pct, o.benchmark_return_pct, o.excess_return_pct,
		       o.max_drawdown_pct, o.liquidity_change_pct, o.volume_change_pct, o.sources_alive, o.sources_changed, o.sources_gone,
		       o.risks_materialised, o.risks_total, o.direction_correct, o.brier, o.cost_usd, o.graded_at,
		       r.subject_id::text as subject_id, s.name as subject_name, r.score_total::float8 as score, r.direction, r.confidence::float8 as confidence
		from retro_outcomes o join reports r on r.id = o.report_id left join subjects s on s.id = r.subject_id
		where ($1 = 0 or o.horizon_days = $1) order by o.graded_at desc limit $2) x`, horizon, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	if rows.Next() {
		if err := rows.Scan(&out); err != nil {
			return nil, err
		}
	}
	return out, rows.Err()
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// hashOf is sha256 hex of a body, the watch's change detector.
func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// String is for logs.
func (r Run) String() string { return fmt.Sprintf("%s run %s (%s)", r.Name, r.ID, r.Status) }
