package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mide-clp/mandate/internal/sizing"
)

// Roles of an investigation, in order.
var Roles = []string{"market", "token", "challenger", "memo"}

// BreachToStart is an open breach with no investigation yet.
type BreachToStart struct {
	BreachID   int64
	TeamID     int64
	TreasuryID int64
	LineID     int64
	CheckID    *int64
	BudgetUSD  float64
}

// BreachesToStart lists open breaches that are running and have no run.
func (s *Store) BreachesToStart(ctx context.Context) ([]BreachToStart, error) {
	rows, err := s.Pool.Query(ctx, `select b.id, b.team_id, b.treasury_id, b.policy_line_id, b.check_id, b.budget_usd::float8
		from mandate.breach b join mandate.team t on t.id = b.team_id
		where b.closed_at is null and b.status = 'running' and b.station = 'breached' and t.status = 'active'
		and not exists (select 1 from mandate.run r where r.breach_id = b.id and (b.reopened_at is null or r.created_at >= b.reopened_at))
		order by b.opened_at, b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BreachToStart
	for rows.Next() {
		var b BreachToStart
		if err := rows.Scan(&b.BreachID, &b.TeamID, &b.TreasuryID, &b.LineID, &b.CheckID, &b.BudgetUSD); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SessionCaps are one role's limits.
type SessionCaps struct {
	MaxTurns    int
	WallSeconds int
	BudgetUSD   float64
}

// NewRun is a run to create.
type NewRun struct {
	TeamID, TreasuryID, BreachID, LineID int64
	CheckID                              *int64
	SizedFrom                            int64
	Status                               string // queued or waiting
	WaitingFor                           string // you, budget, key or ""
	ModelPolicyVersion                   int
	Caps                                 map[string]SessionCaps
}

// ErrRunOpen means the breach already has an open run (another tick made it
// first).
var ErrRunOpen = errors.New("the breach already has an open run")

// CreateRun creates a run and its four sessions.
func (s *Store) CreateRun(ctx context.Context, n NewRun) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into mandate.run (team_id, breach_id, treasury_id, policy_line_id, check_id, status, waiting_for,
			model_policy_version, sized_from_check) values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning id`,
			n.TeamID, n.BreachID, n.TreasuryID, n.LineID, n.CheckID, n.Status, nzs(n.WaitingFor), max(1, n.ModelPolicyVersion), nz(n.SizedFrom)).Scan(&id); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "run_one_per_breach" {
				return ErrRunOpen
			}
			return err
		}
		for _, role := range Roles {
			c := n.Caps[role]
			if _, err := tx.Exec(ctx, `insert into mandate.session (team_id, run_id, role, status, max_turns, wall_seconds, budget_usd)
				values ($1, $2, $3, 'pending', $4, $5, $6)`, n.TeamID, id, role, c.MaxTurns, c.WallSeconds, c.BudgetUSD); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// PlanRow is one sized plan as stored.
type PlanRow struct {
	ID       int64  `json:"id"`
	RunID    *int64 `json:"-"`
	BreachID *int64 `json:"-"`
	Label    string `json:"label"`
	// Name is the plan as a person names it: "Full sale", "Largest sale
	// allowed", "Half of that" (sizing.PlanName). Worked out on read, not
	// stored.
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	SellMint       string   `json:"sell_mint"`
	SellSymbol     string   `json:"sell_symbol"`
	BuyMint        string   `json:"buy_mint"`
	BuySymbol      string   `json:"buy_symbol"`
	SellAmount     float64  `json:"sell_amount"`
	SellUSD        float64  `json:"sell_usd"`
	ExpectedOut    float64  `json:"expected_out"`
	ExpectedOutUSD float64  `json:"expected_out_usd"`
	Pool           string   `json:"pool"`
	PoolShare      float64  `json:"pool_share"`
	VolumeShare    float64  `json:"volume_share"`
	PriceImpactPct float64  `json:"price_impact_pct"`
	Step           int      `json:"step"`
	Steps          int      `json:"steps"`
	RestoresLine   bool     `json:"restores_line"`
	ReadingAfter   *float64 `json:"reading_after"`
	WithinCaps     bool     `json:"within_caps"`
	RefusedReason  *string  `json:"refused_reason"`
	FactIDs        []int64  `json:"fact_ids"`
	Sentence       string   `json:"sentence"`
}

// SavePlans stores a run's sized plans and returns them with ids.
func (s *Store) SavePlans(ctx context.Context, teamID, runID, breachID int64, ps []PlanRow) ([]PlanRow, error) {
	out := make([]PlanRow, 0, len(ps))
	for _, p := range ps {
		if p.FactIDs == nil {
			p.FactIDs = []int64{}
		}
		if err := s.Pool.QueryRow(ctx, `insert into mandate.plan (team_id, run_id, breach_id, label, kind, sell_mint, sell_symbol, buy_mint, buy_symbol,
			sell_amount, sell_usd, expected_out, expected_out_usd, pool, pool_share, volume_share, price_impact_pct, step, steps, restores_line,
			reading_after, within_caps, refused_reason, fact_ids, sentence)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25) returning id`,
			teamID, runID, breachID, p.Label, p.Kind, p.SellMint, p.SellSymbol, p.BuyMint, p.BuySymbol, p.SellAmount, p.SellUSD, p.ExpectedOut,
			p.ExpectedOutUSD, p.Pool, p.PoolShare, p.VolumeShare, p.PriceImpactPct, p.Step, p.Steps, p.RestoresLine, p.ReadingAfter, p.WithinCaps,
			p.RefusedReason, p.FactIDs, p.Sentence).Scan(&p.ID); err != nil {
			return nil, err
		}
		r, b := runID, breachID
		p.RunID, p.BreachID = &r, &b
		out = append(out, p)
	}
	return out, nil
}

const planCols = `id, run_id, breach_id, label, kind, sell_mint, sell_symbol, buy_mint, buy_symbol, sell_amount::float8, sell_usd::float8,
	expected_out::float8, expected_out_usd::float8, pool, pool_share::float8, volume_share::float8, price_impact_pct::float8, step, steps,
	restores_line, reading_after::float8, within_caps, refused_reason, fact_ids, sentence`

func scanPlans(rows pgx.Rows) ([]PlanRow, error) {
	defer rows.Close()
	out := []PlanRow{}
	for rows.Next() {
		var p PlanRow
		if err := rows.Scan(&p.ID, &p.RunID, &p.BreachID, &p.Label, &p.Kind, &p.SellMint, &p.SellSymbol, &p.BuyMint, &p.BuySymbol, &p.SellAmount,
			&p.SellUSD, &p.ExpectedOut, &p.ExpectedOutUSD, &p.Pool, &p.PoolShare, &p.VolumeShare, &p.PriceImpactPct, &p.Step, &p.Steps,
			&p.RestoresLine, &p.ReadingAfter, &p.WithinCaps, &p.RefusedReason, &p.FactIDs, &p.Sentence); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Plans returns a run's plans in label order.
func (s *Store) Plans(ctx context.Context, teamID, runID int64) ([]PlanRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+planCols+` from mandate.plan where team_id = $1 and run_id = $2 order by label, id`, teamID, runID)
	if err != nil {
		return nil, err
	}
	ps, err := scanPlans(rows)
	if err != nil {
		return nil, err
	}
	namePlans(ps)
	return ps, nil
}

// namePlans names a run's plans from their labels: A is the full sale; when
// the full sale was too big, B is the largest sale allowed and C half of it,
// else B is half of the full sale.
func namePlans(ps []PlanRow) {
	fullFits := true
	for _, p := range ps {
		if p.Label == "A" {
			fullFits = p.WithinCaps
		}
	}
	for i := range ps {
		ps[i].Name = sizing.PlanName(ps[i].Label, fullFits)
	}
}

// Plan returns one plan.
func (s *Store) Plan(ctx context.Context, teamID, planID int64) (PlanRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+planCols+` from mandate.plan where team_id = $1 and id = $2`, teamID, planID)
	if err != nil {
		return PlanRow{}, err
	}
	ps, err := scanPlans(rows)
	if err != nil {
		return PlanRow{}, err
	}
	if len(ps) == 0 {
		return PlanRow{}, ErrNotFound
	}
	p := ps[0]
	p.Name = sizing.PlanName(p.Label, true)
	if p.Label == "B" && p.RunID != nil {
		if sib, err := s.Plans(ctx, teamID, *p.RunID); err == nil {
			for _, x := range sib {
				if x.ID == p.ID {
					p.Name = x.Name
				}
			}
		}
	}
	return p, nil
}

// RunRow is a run's own columns.
type RunRow struct {
	ID                 int64
	TeamID             int64
	BreachID           *int64
	TreasuryID         int64
	LineID             int64
	CheckID            *int64
	SizedFrom          *int64
	Status             string
	WaitingFor         *string
	Decision           *string
	ModelPolicyVersion int
	Attempt            int
	MemoAttempts       int
	StartedAt          *time.Time
	FinishedAt         *time.Time
	CreatedAt          time.Time
	CostUSD            float64
	Memo               json.RawMessage
	NumberCheck        json.RawMessage
	Score              json.RawMessage
	ChosenPlanID       *int64
	Error              *string
}

const runCols = `id, team_id, breach_id, treasury_id, policy_line_id, check_id, sized_from_check, status, waiting_for, decision,
	model_policy_version, attempt, memo_attempts, started_at, finished_at, created_at, cost_usd::float8, memo, number_check, score, chosen_plan_id, error`

func scanRun(row pgx.Row) (RunRow, error) {
	var r RunRow
	err := row.Scan(&r.ID, &r.TeamID, &r.BreachID, &r.TreasuryID, &r.LineID, &r.CheckID, &r.SizedFrom, &r.Status, &r.WaitingFor, &r.Decision,
		&r.ModelPolicyVersion, &r.Attempt, &r.MemoAttempts, &r.StartedAt, &r.FinishedAt, &r.CreatedAt, &r.CostUSD, &r.Memo, &r.NumberCheck,
		&r.Score, &r.ChosenPlanID, &r.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func collectRuns(rows pgx.Rows) ([]RunRow, error) {
	defer rows.Close()
	out := []RunRow{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Run returns one of a team's runs.
func (s *Store) Run(ctx context.Context, teamID, runID int64) (RunRow, error) {
	return scanRun(s.Pool.QueryRow(ctx, `select `+runCols+` from mandate.run where team_id = $1 and id = $2`, teamID, runID))
}

// Runs lists a team's runs, newest first.
func (s *Store) Runs(ctx context.Context, teamID int64, limit int) ([]RunRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+runCols+` from mandate.run where team_id = $1 order by created_at desc, id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	return collectRuns(rows)
}

// WaitingRuns lists runs of every team waiting for the given reason, oldest first.
func (s *Store) WaitingRuns(ctx context.Context, waitingFor string) ([]RunRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+runCols+` from mandate.run where status = 'waiting' and waiting_for = $1 order by created_at, id`, waitingFor)
	if err != nil {
		return nil, err
	}
	return collectRuns(rows)
}

// SetRunStatus moves a run (scoped to its team).
func (s *Store) SetRunStatus(ctx context.Context, teamID, runID int64, status, waitingFor string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.run set status = $3, waiting_for = $4,
		finished_at = case when $3 in ('done', 'failed', 'held') then coalesce(finished_at, now()) else finished_at end
		where team_id = $1 and id = $2`, teamID, runID, status, nzs(waitingFor))
	return err
}

// SessionRow is one role's session.
type SessionRow struct {
	ID          int64           `json:"id"`
	RunID       int64           `json:"run_id"`
	Role        string          `json:"role"`
	Status      string          `json:"status"`
	Model       string          `json:"model"`
	Turns       int             `json:"turns"`
	MaxTurns    int             `json:"max_turns"`
	WallSeconds int             `json:"wall_seconds"`
	BudgetUSD   float64         `json:"budget_usd"`
	CostUSD     float64         `json:"cost_usd"`
	Output      json.RawMessage `json:"output"`
	StartedAt   *time.Time      `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	Error       *string         `json:"error"`
}

// Sessions returns a run's sessions in role order.
func (s *Store) Sessions(ctx context.Context, teamID, runID int64) ([]SessionRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, run_id, role, status, model, turns, max_turns, wall_seconds, budget_usd::float8, cost_usd::float8,
		output, started_at, finished_at, error from mandate.session where team_id = $1 and run_id = $2
		order by array_position(array['market','token','challenger','memo'], role)`, teamID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionRow{}
	for rows.Next() {
		var x SessionRow
		if err := rows.Scan(&x.ID, &x.RunID, &x.Role, &x.Status, &x.Model, &x.Turns, &x.MaxTurns, &x.WallSeconds, &x.BudgetUSD, &x.CostUSD,
			&x.Output, &x.StartedAt, &x.FinishedAt, &x.Error); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SessionOwner returns the team and run of a session.
func (s *Store) SessionOwner(ctx context.Context, sessionID int64) (teamID, runID int64, role string, err error) {
	err = s.Pool.QueryRow(ctx, `select team_id, run_id, role from mandate.session where id = $1`, sessionID).Scan(&teamID, &runID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

// ClaimRun hands the oldest claimable run to the worker: queued, or
// running with no heartbeat for staleAfter (resumed with attempt + 1).
// Teams are taken in turn: the team that least recently had a run claimed
// goes first. skip names teams whose runs must not be claimed now.
func (s *Store) ClaimRun(ctx context.Context, staleAfter time.Duration, skip func(teamID int64) bool) (*RunRow, error) {
	var claimed *RunRow
	secs := int(staleAfter.Seconds())
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select r.id, r.team_id from mandate.run r join mandate.team t on t.id = r.team_id
			where t.status = 'active' and (r.status = 'queued' or (r.status = 'running'
				and r.claimed_at < now() - make_interval(secs => $1)
				and not exists (select 1 from mandate.session x where x.run_id = r.id and x.heartbeat_at > now() - make_interval(secs => $1))))
			order by (select max(o.claimed_at) from mandate.run o where o.team_id = r.team_id) nulls first, r.created_at, r.id
			for update of r skip locked limit 20`, secs)
		if err != nil {
			return err
		}
		type cand struct{ id, team int64 }
		var cs []cand
		for rows.Next() {
			var c cand
			if err := rows.Scan(&c.id, &c.team); err != nil {
				rows.Close()
				return err
			}
			cs = append(cs, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, c := range cs {
			if skip != nil && skip(c.team) {
				continue
			}
			r, err := scanRun(tx.QueryRow(ctx, `update mandate.run set
				attempt = case when status = 'running' then attempt + 1 else attempt end,
				status = 'running', waiting_for = null, claimed_at = now(), started_at = coalesce(started_at, now())
				where id = $1 returning `+runCols, c.id))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update mandate.session set status = 'pending' where run_id = $1 and status in ('running', 'interrupted')`, c.id); err != nil {
				return err
			}
			claimed = &r
			return nil
		}
		return nil
	})
	return claimed, err
}

// StartSession marks a session running.
func (s *Store) StartSession(ctx context.Context, teamID, sessionID int64) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.session set status = 'running', started_at = coalesce(started_at, now()), heartbeat_at = now(),
		claimed_at = now() where team_id = $1 and id = $2 and status <> 'done'`, teamID, sessionID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// HeartbeatSession records that a session is alive.
func (s *Store) HeartbeatSession(ctx context.Context, teamID, sessionID int64) error {
	_, err := s.Pool.Exec(ctx, `update mandate.session set heartbeat_at = now() where team_id = $1 and id = $2`, teamID, sessionID)
	return err
}

// SessionFinish is the worker's end of a session.
type SessionFinish struct {
	Status  string
	Output  json.RawMessage
	Turns   int
	CostUSD float64
	Model   string
	Error   string
}

// FinishSession stores a session's end.
func (s *Store) FinishSession(ctx context.Context, teamID, sessionID int64, f SessionFinish) error {
	var out any
	if len(f.Output) > 0 && string(f.Output) != "null" {
		out = []byte(f.Output)
	}
	_, err := s.Pool.Exec(ctx, `update mandate.session set status = $3, output = $4, turns = $5, cost_usd = $6, model = $7, error = $8,
		finished_at = now(), heartbeat_at = now() where team_id = $1 and id = $2`,
		teamID, sessionID, f.Status, out, f.Turns, f.CostUSD, f.Model, nzs(f.Error))
	return err
}

// ToolCallRow is one step.
type ToolCallRow struct {
	ID            int64           `json:"id"`
	SessionID     *int64          `json:"session_id"`
	Role          string          `json:"role"`
	Seq           int             `json:"seq"`
	Tool          string          `json:"tool"`
	Input         json.RawMessage `json:"input"`
	OK            *bool           `json:"ok"`
	RefusedReason *string         `json:"refused_reason"`
	ResultExcerpt string          `json:"result_excerpt"`
	FactIDs       []int64         `json:"fact_ids"`
	StartedAt     time.Time       `json:"started_at"`
	MS            *int            `json:"ms"`
}

// BeginToolCall records a step's start.
func (s *Store) BeginToolCall(ctx context.Context, teamID int64, runID, sessionID, reviewID *int64, seq int, tool string, input json.RawMessage) (int64, error) {
	if len(input) == 0 || string(input) == "null" {
		input = json.RawMessage(`{}`)
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.tool_call (team_id, run_id, session_id, review_id, seq, tool, input)
		values ($1, $2, $3, $4, $5, $6, $7) returning id`, teamID, runID, sessionID, reviewID, seq, tool, []byte(input)).Scan(&id)
	return id, err
}

// EndToolCall records a step's end.
func (s *Store) EndToolCall(ctx context.Context, teamID, id int64, ok bool, excerpt string, factIDs []int64, ms *int, refused string) error {
	if factIDs == nil {
		factIDs = []int64{}
	}
	if len(excerpt) > 2000 {
		excerpt = excerpt[:2000]
	}
	tag, err := s.Pool.Exec(ctx, `update mandate.tool_call set ok = $3, result_excerpt = $4, fact_ids = $5, ms = $6, refused_reason = $7
		where team_id = $1 and id = $2`, teamID, id, ok, excerpt, factIDs, ms, nzs(refused))
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ToolCalls returns a run's steps (or one session's), the newest limit,
// oldest first.
func (s *Store) ToolCalls(ctx context.Context, teamID, runID int64, sessionID *int64, limit int) ([]ToolCallRow, error) {
	rows, err := s.Pool.Query(ctx, `select c.id, c.session_id, coalesce(x.role, ''), c.seq, c.tool, c.input, c.ok, c.refused_reason, c.result_excerpt,
		c.fact_ids, c.started_at, c.ms from mandate.tool_call c left join mandate.session x on x.id = c.session_id
		where c.team_id = $1 and c.run_id = $2 and ($3::bigint is null or c.session_id = $3) order by c.started_at desc, c.id desc limit $4`,
		teamID, runID, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolCallRow{}
	for rows.Next() {
		var t ToolCallRow
		if err := rows.Scan(&t.ID, &t.SessionID, &t.Role, &t.Seq, &t.Tool, &t.Input, &t.OK, &t.RefusedReason, &t.ResultExcerpt, &t.FactIDs,
			&t.StartedAt, &t.MS); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// ToolCallFactIDs returns the facts one step returned.
func (s *Store) ToolCallFactIDs(ctx context.Context, teamID, id int64) ([]int64, error) {
	var ids []int64
	err := s.Pool.QueryRow(ctx, `select fact_ids from mandate.tool_call where team_id = $1 and id = $2`, teamID, id).Scan(&ids)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return ids, err
}

// RunFactIDs is every fact a run may cite: facts made for it, facts its
// steps returned and the facts behind its plans.
func (s *Store) RunFactIDs(ctx context.Context, teamID, runID int64) (map[int64]bool, error) {
	rows, err := s.Pool.Query(ctx, `select id from mandate.fact where team_id = $1 and run_id = $2
		union select unnest(fact_ids) from mandate.tool_call where team_id = $1 and run_id = $2
		union select unnest(fact_ids) from mandate.plan where team_id = $1 and run_id = $2`, teamID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ClaimIn is one analyst claim.
type ClaimIn struct {
	Text     string     `json:"text"`
	Kind     string     `json:"kind"`
	Supports bool       `json:"supports"`
	FactIDs  []int64    `json:"fact_ids"`
	AsOf     *time.Time `json:"as_of"`
}

// AddClaim stores a claim with its status.
func (s *Store) AddClaim(ctx context.Context, teamID, runID int64, sessionID *int64, c ClaimIn, status string) (int64, error) {
	if c.FactIDs == nil {
		c.FactIDs = []int64{}
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.claim (team_id, run_id, session_id, text, kind, supports, fact_ids, as_of, status)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning id`, teamID, runID, sessionID, c.Text, c.Kind, c.Supports, c.FactIDs, c.AsOf, status).Scan(&id)
	return id, err
}

// ClaimRow is a stored claim.
type ClaimRow struct {
	ID       int64   `json:"id"`
	Role     string  `json:"role"`
	Text     string  `json:"text"`
	Kind     string  `json:"kind"`
	Supports bool    `json:"supports"`
	FactIDs  []int64 `json:"fact_ids"`
	Status   string  `json:"status"`
}

// Claims returns a run's claims.
func (s *Store) Claims(ctx context.Context, teamID, runID int64) ([]ClaimRow, error) {
	rows, err := s.Pool.Query(ctx, `select c.id, coalesce(x.role, ''), c.text, c.kind, c.supports, c.fact_ids, c.status
		from mandate.claim c left join mandate.session x on x.id = c.session_id where c.team_id = $1 and c.run_id = $2 order by c.id`, teamID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClaimRow{}
	for rows.Next() {
		var c ClaimRow
		if err := rows.Scan(&c.ID, &c.Role, &c.Text, &c.Kind, &c.Supports, &c.FactIDs, &c.Status); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AttackRow is a stored attack.
type AttackRow struct {
	ID      int64   `json:"id"`
	ClaimID int64   `json:"claim_id"`
	Verdict string  `json:"verdict"`
	Reason  string  `json:"reason"`
	FactIDs []int64 `json:"fact_ids"`
}

// AddAttack stores an attack on a claim of the same run and team.
func (s *Store) AddAttack(ctx context.Context, teamID, runID int64, a AttackRow) (int64, error) {
	if a.FactIDs == nil {
		a.FactIDs = []int64{}
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.attack (team_id, run_id, claim_id, verdict, reason, fact_ids)
		select $1, $2, c.id, $4, $5, $6 from mandate.claim c where c.id = $3 and c.run_id = $2 and c.team_id = $1 returning id`,
		teamID, runID, a.ClaimID, a.Verdict, a.Reason, a.FactIDs).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// Attacks returns a run's attacks.
func (s *Store) Attacks(ctx context.Context, teamID, runID int64) ([]AttackRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, claim_id, verdict, reason, fact_ids from mandate.attack where team_id = $1 and run_id = $2 order by id`, teamID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AttackRow{}
	for rows.Next() {
		var a AttackRow
		if err := rows.Scan(&a.ID, &a.ClaimID, &a.Verdict, &a.Reason, &a.FactIDs); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MemoResult is what the core decided about a memo.
type MemoResult struct {
	Status       string // running (retry), done, held
	Decision     string
	Memo         any
	NumberCheck  any
	Score        any
	ChosenPlanID *int64
	Error        string
}

// SaveMemo stores a memo attempt and its outcome on the run.
func (s *Store) SaveMemo(ctx context.Context, teamID, runID int64, m MemoResult) error {
	memo, _ := json.Marshal(m.Memo)
	nc, _ := json.Marshal(m.NumberCheck)
	var score any
	if m.Score != nil {
		b, _ := json.Marshal(m.Score)
		score = b
	}
	_, err := s.Pool.Exec(ctx, `update mandate.run set memo = $3, number_check = $4, score = coalesce($5::jsonb, score), memo_attempts = memo_attempts + 1,
		status = $6, decision = $7, chosen_plan_id = $8, error = $9,
		finished_at = case when $6 in ('done', 'failed', 'held') then now() else finished_at end
		where team_id = $1 and id = $2`, teamID, runID, memo, nc, score, m.Status, nzs(m.Decision), m.ChosenPlanID, nzs(m.Error))
	return err
}

// SetBreachStation moves a breach and, when given, records its status and exit.
func (s *Store) SetBreachStation(ctx context.Context, teamID, breachID int64, station, status, exit string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.breach set station = $3, status = coalesce($4, status), exit = coalesce($5, exit)
		where team_id = $1 and id = $2`, teamID, breachID, station, nzs(status), nzs(exit))
	return err
}

// BreachRow is a breach's own columns.
type BreachRow struct {
	ID       int64
	LineID   int64
	Station  string
	Status   string
	Exit     *string
	ClosedAt *time.Time
}

// Breach returns one of a team's breaches.
func (s *Store) Breach(ctx context.Context, teamID, breachID int64) (BreachRow, error) {
	var b BreachRow
	err := s.Pool.QueryRow(ctx, `select id, policy_line_id, station, status, exit, closed_at from mandate.breach where team_id = $1 and id = $2`,
		teamID, breachID).Scan(&b.ID, &b.LineID, &b.Station, &b.Status, &b.Exit, &b.ClosedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

// CostIn is one AI cost row.
type CostIn struct {
	RunID, SessionID, ReviewID, DraftID, CaseRunID, CaseID *int64
	Role, Model                                            string
	TokensIn, TokensOut                                    int
	USD                                                    float64
}

// AddCost stores an AI cost and counts it against the team's day.
func (s *Store) AddCost(ctx context.Context, teamID int64, c CostIn) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into mandate.ai_cost (team_id, run_id, session_id, review_id, draft_id, case_run_id, case_id, role, model,
			tokens_in, tokens_out, usd) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, teamID, c.RunID, c.SessionID, c.ReviewID, c.DraftID,
			c.CaseRunID, c.CaseID, c.Role, c.Model, c.TokensIn, c.TokensOut, c.USD); err != nil {
			return err
		}
		if c.RunID != nil {
			if _, err := tx.Exec(ctx, `update mandate.run set cost_usd = cost_usd + $3 where team_id = $1 and id = $2`, teamID, *c.RunID, c.USD); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update mandate.breach set spent_usd = spent_usd + $3 where team_id = $1
				and id = (select breach_id from mandate.run where id = $2 and team_id = $1)`, teamID, *c.RunID, c.USD); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `insert into mandate.team_usage (team_id, day, ai_usd) values ($1, current_date, $2)
			on conflict (team_id, day) do update set ai_usd = team_usage.ai_usd + excluded.ai_usd`, teamID, c.USD)
		return err
	})
}

// SpentTodayUSD is a team's AI spend since midnight UTC.
func (s *Store) SpentTodayUSD(ctx context.Context, teamID int64) (float64, error) {
	var v float64
	err := s.Pool.QueryRow(ctx, `select coalesce(sum(usd), 0)::float8 from mandate.ai_cost where team_id = $1
		and at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`, teamID).Scan(&v)
	return v, err
}

// RecentRunCosts are the costs of a team's last finished runs, newest first.
func (s *Store) RecentRunCosts(ctx context.Context, teamID int64, n int) ([]float64, error) {
	rows, err := s.Pool.Query(ctx, `select cost_usd::float8 from mandate.run where team_id = $1 and status in ('done', 'held') and cost_usd > 0
		order by finished_at desc nulls last limit $2`, teamID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GateRow is an approval gate.
type GateRow struct {
	ID          int64   `json:"id"`
	Status      string  `json:"status"`
	EstimateUSD float64 `json:"estimate_usd"`
	LimitUSD    float64 `json:"limit_usd"`
	Basis       string  `json:"basis"`
}

// OpenGate opens an approval gate on a run.
func (s *Store) OpenGate(ctx context.Context, teamID, breachID, runID int64, estimate, limit float64, basis string) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.gate (team_id, breach_id, run_id, kind, status, estimate_usd, limit_usd, basis)
		values ($1, $2, $3, 'approve', 'open', $4, $5, $6)`, teamID, breachID, runID, estimate, limit, basis)
	return err
}

// Gate returns a run's newest gate, nil when none.
func (s *Store) Gate(ctx context.Context, teamID, runID int64) (*GateRow, error) {
	var g GateRow
	err := s.Pool.QueryRow(ctx, `select id, status, estimate_usd::float8, limit_usd::float8, basis from mandate.gate
		where team_id = $1 and run_id = $2 order by id desc limit 1`, teamID, runID).Scan(&g.ID, &g.Status, &g.EstimateUSD, &g.LimitUSD, &g.Basis)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &g, err
}

// DecideGate closes an open gate.
func (s *Store) DecideGate(ctx context.Context, teamID, gateID int64, status, by string) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.gate set status = $3, decided_by = $4, decided_at = now()
		where team_id = $1 and id = $2 and status = 'open'`, teamID, gateID, status, by)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DecisionIn is one decision row.
type DecisionIn struct {
	BreachID, RunID, ProposalID *int64
	Kind, Sentence              string
	Detail                      map[string]any
}

// AddDecision appends to a team's decisions.
func (s *Store) AddDecision(ctx context.Context, teamID int64, d DecisionIn) error {
	if d.Detail == nil {
		d.Detail = map[string]any{}
	}
	b, _ := json.Marshal(d.Detail)
	_, err := s.Pool.Exec(ctx, `insert into mandate.decision (team_id, breach_id, run_id, proposal_id, kind, sentence, detail)
		values ($1,$2,$3,$4,$5,$6,$7)`, teamID, d.BreachID, d.RunID, d.ProposalID, d.Kind, d.Sentence, b)
	return err
}

// DecisionRow is a stored decision.
type DecisionRow struct {
	ID         int64           `json:"id"`
	Kind       string          `json:"kind"`
	Sentence   string          `json:"sentence"`
	At         time.Time       `json:"at"`
	BreachID   *int64          `json:"breach_id"`
	RunID      *int64          `json:"run_id"`
	ProposalID *int64          `json:"proposal_id"`
	Detail     json.RawMessage `json:"detail"`
}

// Decisions lists a team's decisions, newest first.
func (s *Store) Decisions(ctx context.Context, teamID int64, limit int) ([]DecisionRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, kind, sentence, at, breach_id, run_id, proposal_id, detail from mandate.decision
		where team_id = $1 order by at desc, id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecisionRow{}
	for rows.Next() {
		var d DecisionRow
		if err := rows.Scan(&d.ID, &d.Kind, &d.Sentence, &d.At, &d.BreachID, &d.RunID, &d.ProposalID, &d.Detail); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CheckInputs decodes one check's stored measure inputs (team scoped).
func (s *Store) CheckInputs(ctx context.Context, teamID, checkID int64, out any) error {
	var b []byte
	err := s.Pool.QueryRow(ctx, `select inputs from mandate."check" where team_id = $1 and id = $2 and inputs is not null`, teamID, checkID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// LineByID returns one clause of a team, with its live state.
func (s *Store) LineByID(ctx context.Context, teamID, lineID int64) (Line, error) {
	var policyID int64
	if err := s.Pool.QueryRow(ctx, `select policy_id from mandate.policy_line where team_id = $1 and id = $2`, teamID, lineID).Scan(&policyID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Line{}, ErrNotFound
		}
		return Line{}, err
	}
	ls, err := s.lines(ctx, policyID)
	if err != nil {
		return Line{}, err
	}
	for _, l := range ls {
		if l.ID == lineID {
			return l, nil
		}
	}
	return Line{}, ErrNotFound
}

// PolicyOfLine returns the policy a clause belongs to (without lines).
func (s *Store) PolicyOfLine(ctx context.Context, teamID, lineID int64) (Policy, error) {
	var p Policy
	err := s.Pool.QueryRow(ctx, `select p.id, p.team_id, p.treasury_id, p.version, p.status, p.monthly_burn_usd::float8, p.stable_mints, p.created_by, p.created_at
		from mandate.policy p join mandate.policy_line l on l.policy_id = p.id where l.team_id = $1 and l.id = $2`, teamID, lineID).
		Scan(&p.ID, &p.TeamID, &p.TreasuryID, &p.Version, &p.Status, &p.MonthlyBurnUSD, &p.StableMints, &p.CreatedBy, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// ResponseMeta is where a fact's answer came from.
type ResponseMeta struct {
	Endpoint  string    `json:"endpoint"`
	FetchedAt time.Time `json:"fetched_at"`
	Recorded  bool      `json:"recorded"`
}

// ResponseMetas returns the endpoint and time of each stored answer.
func (s *Store) ResponseMetas(ctx context.Context, hashes []string) ([]ResponseMeta, error) {
	out := []ResponseMeta{}
	if len(hashes) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `select endpoint, fetched_at, recorded from mandate.response where hash = any($1) order by fetched_at`, hashes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m ResponseMeta
		if err := rows.Scan(&m.Endpoint, &m.FetchedAt, &m.Recorded); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
