package lead

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

// Header is the top of the Lead page.
type Header struct {
	Config       Config    `json:"config"`
	LeftUSD      float64   `json:"left_usd"`
	Halted       bool      `json:"halted"`
	Held         string    `json:"held,omitempty"`
	Pending      int       `json:"pending_chains"`
	Running      int       `json:"running_chains"`
	ChainsToday  int       `json:"chains_today"`
	AcceptRate30 *float64  `json:"accept_rate_30d"`
	Decided30    int       `json:"decided_30d"`
	LastRun      *RunView  `json:"last_run,omitempty"`
	NextRun      string    `json:"next_run"`
	AsOf         time.Time `json:"as_of"`
}

// RunView is one lead_runs row for the page.
type RunView struct {
	ID         string     `json:"id"`
	Day        string     `json:"day"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"`
	Chains     int        `json:"chains"`
	Refused    int        `json:"refused"`
	CostUSD    *float64   `json:"cost_usd"`
	Model      string     `json:"model,omitempty"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Missing    []string   `json:"missing,omitempty"`
}

// ReadHeader reads the page head.
func ReadHeader(ctx context.Context, pool *pgxpool.Pool, now time.Time) (*Header, error) {
	h := &Header{Config: ReadConfig(ctx, pool, now), AsOf: now.UTC()}
	if h.Config.HasBudget {
		h.LeftUSD = round4(maxf(0, h.Config.BudgetUSD-h.Config.SpentUSD))
	}
	h.Halted = controls.Halted(ctx, pool)
	switch {
	case h.Halted:
		h.Held = "Everything is stopped or paused: accepted steps wait and nothing new starts until you resume."
	case !h.Config.Enabled:
		h.Held = "The lead is off. It reads nothing and proposes nothing until you switch it on."
	}
	_ = pool.QueryRow(ctx, `select count(*) filter (where status = 'pending')::int,
			count(*) filter (where status in ('accepted', 'partly_accepted', 'running', 'waiting_review'))::int from lead_chains`).Scan(&h.Pending, &h.Running)
	h.ChainsToday = chainsToday(ctx, pool, now)
	var acc, dec int
	_ = pool.QueryRow(ctx, `select count(*) filter (where status not in ('pending', 'denied', 'expired', 'skipped'))::int,
			count(*) filter (where status <> 'pending' and status <> 'skipped')::int
		from lead_proposals where created_at > $1`, now.Add(-30*24*time.Hour)).Scan(&acc, &dec)
	h.Decided30 = dec
	if dec > 0 {
		r := round4(float64(acc) / float64(dec))
		h.AcceptRate30 = &r
	}
	runs, _ := ListRuns(ctx, pool, 1)
	if len(runs) > 0 {
		h.LastRun = &runs[0]
	}
	h.NextRun = firstNonEmpty(h.Config.Schedule, "22:30") + " UTC daily"
	return h, nil
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// ListRuns lists recent runs, newest first.
func ListRuns(ctx context.Context, pool *pgxpool.Pool, limit int) ([]RunView, error) {
	rows, err := pool.Query(ctx, `select id::text, day::text, trigger, status, chains, jsonb_array_length(refused), cost_usd::float8, coalesce(model, ''),
			coalesce(error, ''), started_at, finished_at, coalesce(digest->'missing', '[]'::jsonb)
		from lead_runs order by started_at desc limit $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunView{}
	for rows.Next() {
		var r RunView
		var missing []byte
		if err := rows.Scan(&r.ID, &r.Day, &r.Trigger, &r.Status, &r.Chains, &r.Refused, &r.CostUSD, &r.Model, &r.Error, &r.StartedAt, &r.FinishedAt, &missing); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(missing, &r.Missing)
		out = append(out, r)
	}
	return out, rows.Err()
}

// StepView is one proposal for the page.
type StepView struct {
	ID             string         `json:"id"`
	Seq            int            `json:"seq"`
	DependsOn      []int          `json:"depends_on"`
	Action         string         `json:"action_type"`
	ActionLabel    string         `json:"action_label"`
	Tier           int            `json:"tier"`
	Target         string         `json:"target"`
	SubjectID      string         `json:"subject_id,omitempty"`
	ThemeID        string         `json:"theme_id,omitempty"`
	Params         map[string]any `json:"params"`
	OriginalParams map[string]any `json:"original_params,omitempty"`
	Reason         string         `json:"reason"`
	IfDenied       string         `json:"if_denied"`
	Evidence       []Evidence     `json:"evidence"`
	EstCostUSD     float64        `json:"est_cost_usd"`
	Budget         string         `json:"budget_stage,omitempty"`
	BudgetLabel    string         `json:"budget_label,omitempty"`
	DraftJob       map[string]any `json:"draft_job,omitempty"`
	ReviewGate     bool           `json:"review_gate"`
	Status         string         `json:"status"`
	AutoAccepted   bool           `json:"auto_accepted"`
	JobID          string         `json:"job_id,omitempty"`
	JobStatus      string         `json:"job_status,omitempty"`
	ResultLine     string         `json:"result_line,omitempty"`
	Undo           string         `json:"undo"`
	CanUndo        bool           `json:"can_undo"`
	Outcome        map[string]any `json:"outcome,omitempty"`
	ExpiresAt      time.Time      `json:"expires_at"`
}

// ChainView is one chain with its steps.
type ChainView struct {
	ID           string      `json:"id"`
	RunID        string      `json:"run_id"`
	Kind         string      `json:"kind"`
	Title        string      `json:"title"`
	Reason       string      `json:"reason"`
	Status       string      `json:"status"`
	SubjectID    string      `json:"subject_id,omitempty"`
	Subject      string      `json:"subject,omitempty"`
	EstCostUSD   float64     `json:"est_cost_usd"`
	ExpiresAt    time.Time   `json:"expires_at"`
	CreatedAt    time.Time   `json:"created_at"`
	DecidedBy    string      `json:"decided_by,omitempty"`
	DecidedAt    *time.Time  `json:"decided_at,omitempty"`
	DecisionNote string      `json:"decision_note,omitempty"`
	AutoAccepted bool        `json:"auto_accepted"`
	WorkflowRun  string      `json:"workflow_run_id,omitempty"`
	Steps        []StepView  `json:"steps"`
	Events       []EventView `json:"events,omitempty"`
	Budgets      []string    `json:"budgets"`
}

// EventView is one lead_events row.
type EventView struct {
	ID         int64          `json:"id"`
	ChainID    string         `json:"chain_id,omitempty"`
	ProposalID string         `json:"proposal_id,omitempty"`
	Kind       string         `json:"kind"`
	Actor      string         `json:"actor"`
	Reason     string         `json:"reason"`
	Detail     map[string]any `json:"detail"`
	At         time.Time      `json:"at"`
}

// ListChains lists chains: pending (and running), or history.
func ListChains(ctx context.Context, pool *pgxpool.Pool, which string, limit int) ([]ChainView, error) {
	where := `c.status in ('pending', 'accepted', 'partly_accepted', 'running', 'waiting_review')`
	if which == "history" {
		where = `c.status in ('denied', 'expired', 'done', 'failed', 'cancelled')`
	}
	rows, err := pool.Query(ctx, `select c.id::text from lead_chains c where `+where+` order by c.created_at desc limit $1`, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	out := []ChainView{}
	for _, id := range ids {
		c, err := ReadChain(ctx, pool, id, false)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, nil
}

var stageLabels = map[string]string{"research": "Deep research", "portfolio": "Portfolio jobs", "lead": "Lead"}

// ReadChain reads one chain with its steps, and its events when asked.
func ReadChain(ctx context.Context, pool *pgxpool.Pool, id string, withEvents bool) (*ChainView, error) {
	var c ChainView
	err := pool.QueryRow(ctx, `select c.id::text, c.run_id::text, c.kind, c.title, c.reason, c.status, coalesce(c.subject_id::text, ''),
			coalesce((select coalesce(s.symbol, s.name, s.identifier) from subjects s where s.id = c.subject_id), ''),
			coalesce(c.est_cost_usd, 0)::float8, c.expires_at, c.created_at, coalesce(c.decided_by, ''), c.decided_at, coalesce(c.decision_note, ''),
			c.auto_accepted, coalesce(c.workflow_run_id::text, '')
		from lead_chains c where c.id = $1`, id).Scan(&c.ID, &c.RunID, &c.Kind, &c.Title, &c.Reason, &c.Status, &c.SubjectID, &c.Subject,
		&c.EstCostUSD, &c.ExpiresAt, &c.CreatedAt, &c.DecidedBy, &c.DecidedAt, &c.DecisionNote, &c.AutoAccepted, &c.WorkflowRun)
	if err != nil {
		return nil, ErrNotFound
	}
	rows, err := pool.Query(ctx, `select p.id::text, p.seq, p.depends_on, p.action_type, coalesce(p.subject_id::text, ''), coalesce(p.theme_id::text, ''),
			p.params, p.original_params, p.reason, p.if_denied, p.evidence, coalesce(p.est_cost_usd, 0)::float8, coalesce(p.budget_stage, ''), p.draft_job,
			p.review_gate, p.status, p.auto_accepted, coalesce(p.job_id::text, ''), coalesce((select j.status from jobs j where j.id = p.job_id), ''),
			coalesce(p.result_line, ''), coalesce(p.undo_ref, ''), p.outcome, p.expires_at,
			coalesce((select coalesce(s.symbol, s.name, s.identifier) from subjects s where s.id = p.subject_id),
			         (select t.name from themes t where t.id = p.theme_id),
			         (select pf.name from portfolios pf where pf.id::text = p.params->>'portfolio_id'), '')
		from lead_proposals p where p.chain_id = $1 order by p.seq`, id)
	if err != nil {
		return nil, err
	}
	budgets := map[string]bool{}
	for rows.Next() {
		var s StepView
		var params, orig, evid, draft, outcome []byte
		var undo string
		if err := rows.Scan(&s.ID, &s.Seq, &s.DependsOn, &s.Action, &s.SubjectID, &s.ThemeID, &params, &orig, &s.Reason, &s.IfDenied, &evid,
			&s.EstCostUSD, &s.Budget, &draft, &s.ReviewGate, &s.Status, &s.AutoAccepted, &s.JobID, &s.JobStatus, &s.ResultLine, &undo, &outcome,
			&s.ExpiresAt, &s.Target); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal(params, &s.Params)
		if len(orig) > 0 {
			_ = json.Unmarshal(orig, &s.OriginalParams)
		}
		_ = json.Unmarshal(evid, &s.Evidence)
		if len(draft) > 0 {
			_ = json.Unmarshal(draft, &s.DraftJob)
		}
		_ = json.Unmarshal(outcome, &s.Outcome)
		if s.DependsOn == nil {
			s.DependsOn = []int{}
		}
		if a, err := Find(s.Action); err == nil {
			s.ActionLabel, s.Tier, s.Undo = a.Label, int(a.Tier), a.Undo
		}
		if s.Target == "" {
			if t, ok := s.Params["list_name"].(string); ok {
				s.Target = t
			}
		}
		s.BudgetLabel = stageLabels[s.Budget]
		if s.Budget != "" {
			budgets[s.BudgetLabel] = true
		}
		s.CanUndo = undo != "" && (s.Status == "done" || s.Status == "queued" || s.Status == "waiting_review")
		c.Steps = append(c.Steps, s)
	}
	rows.Close()
	c.Budgets = []string{}
	for b := range budgets {
		c.Budgets = append(c.Budgets, b)
	}
	if withEvents {
		c.Events, _ = ListEvents(ctx, pool, id, 200)
	}
	return &c, nil
}

// ListEvents lists events, for one chain or all, newest first.
func ListEvents(ctx context.Context, pool *pgxpool.Pool, chainID string, limit int) ([]EventView, error) {
	rows, err := pool.Query(ctx, `select id, coalesce(chain_id::text, ''), coalesce(proposal_id::text, ''), kind, actor, coalesce(reason, ''), detail, created_at
		from lead_events where ($1 = '' or chain_id::text = $1) order by id desc limit $2`, chainID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventView{}
	for rows.Next() {
		var e EventView
		if err := rows.Scan(&e.ID, &e.ChainID, &e.ProposalID, &e.Kind, &e.Actor, &e.Reason, &e.Detail, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// WatchView is one thing the lead watches.
type WatchView struct {
	SubjectID string    `json:"subject_id,omitempty"`
	ThemeID   string    `json:"theme_id,omitempty"`
	Label     string    `json:"label"`
	Why       string    `json:"why"`
	Since     time.Time `json:"since"`
}

// ListWatching lists open lead_watch rows.
func ListWatching(ctx context.Context, pool *pgxpool.Pool) ([]WatchView, error) {
	rows, err := pool.Query(ctx, `select coalesce(w.subject_id::text, ''), coalesce(w.theme_id::text, ''),
			coalesce((select coalesce(s.symbol, s.name) from subjects s where s.id = w.subject_id), (select t.name from themes t where t.id = w.theme_id), ''),
			w.why, w.since
		from lead_watch w where w.cleared_at is null order by w.since desc limit 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WatchView{}
	for rows.Next() {
		var w WatchView
		if err := rows.Scan(&w.SubjectID, &w.ThemeID, &w.Label, &w.Why, &w.Since); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// CostDay is one day of the lead's own spend against its budget.
type CostDay struct {
	Day     string  `json:"day"`
	CostUSD float64 `json:"cost_usd"`
	Runs    int     `json:"runs"`
}

// CostView is the lead's own spend.
type CostView struct {
	BudgetUSD  float64   `json:"budget_usd"`
	SpentToday float64   `json:"spent_today_usd"`
	Days       []CostDay `json:"days"`
	Line       string    `json:"line"`
}

// ReadCost reads the lead's own AI spend over 14 days.
func ReadCost(ctx context.Context, pool *pgxpool.Pool, now time.Time) (*CostView, error) {
	cfg := ReadConfig(ctx, pool, now)
	v := &CostView{BudgetUSD: cfg.BudgetUSD, SpentToday: round4(cfg.SpentUSD), Days: []CostDay{}}
	rows, err := pool.Query(ctx, `select day::text, coalesce(sum(cost_usd), 0)::float8, count(*)::int from lead_runs
		where day > $1::date - 14 group by day order by day`, dayStart(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d CostDay
		if err := rows.Scan(&d.Day, &d.CostUSD, &d.Runs); err != nil {
			return nil, err
		}
		v.Days = append(v.Days, d)
	}
	v.Line = fmt.Sprintf("Today %s of %s. What it proposes is paid from the other budgets, and only after you accept.", money(v.SpentToday), money(v.BudgetUSD))
	return v, rows.Err()
}

// typeLabel is a type's label, for messages.
func typeLabel(t string) string {
	if a, err := Find(t); err == nil {
		return a.Label
	}
	return strings.ReplaceAll(t, "_", " ")
}
