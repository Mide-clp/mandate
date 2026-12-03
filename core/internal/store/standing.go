package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The standing agent's rows (F40 review, F41 draft, F42 replayed cases).
// Every query carries the team's id.

// ToolFact is a fact as the worker and the digest read it (API ToolFact).
type ToolFact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Label     string    `json:"label"`
	Subject   string    `json:"subject"`
	Value     *float64  `json:"value"`
	TextValue *string   `json:"text_value"`
	Unit      string    `json:"unit"`
	Display   string    `json:"display"`
	AsOf      time.Time `json:"as_of"`
}

// ToolFacts returns the team's facts by id (others' facts are left out).
func (s *Store) ToolFacts(ctx context.Context, teamID int64, ids []int64) (map[int64]ToolFact, error) {
	out := map[int64]ToolFact{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `select id, name, label, subject, value::float8, text_value, unit, display, as_of
		from mandate.fact where team_id = $1 and id = any($2)`, teamID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f ToolFact
		if err := rows.Scan(&f.ID, &f.Name, &f.Label, &f.Subject, &f.Value, &f.TextValue, &f.Unit, &f.Display, &f.AsOf); err != nil {
			return nil, err
		}
		out[f.ID] = f
	}
	return out, rows.Err()
}

// AISpentToday is what the team's AI calls cost today (UTC).
func (s *Store) AISpentToday(ctx context.Context, teamID int64) (float64, error) {
	var v float64
	err := s.Pool.QueryRow(ctx, `select coalesce(sum(usd), 0)::float8 from mandate.ai_cost where team_id = $1
		and at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`, teamID).Scan(&v)
	return v, err
}

// AddMessageRow writes an in-app message for the team and announces it on
// the team's stream (message_sent).
func (s *Store) AddMessageRow(ctx context.Context, teamID int64, kind, ref, sentence, link string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return insertMessage(ctx, tx, teamID, kind, ref, sentence, link, time.Now().UTC())
	})
}

// HoldingFactIDs returns the amount fact of each holding of a snapshot.
func (s *Store) HoldingFactIDs(ctx context.Context, teamID, snapshotID int64) (map[string]int64, error) {
	rows, err := s.Pool.Query(ctx, `select mint, amount_fact_id from mandate.holding where team_id = $1 and vault_snapshot_id = $2`, teamID, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var m string
		var id *int64
		if err := rows.Scan(&m, &id); err != nil {
			return nil, err
		}
		if id != nil {
			out[m] = *id
		}
	}
	return out, rows.Err()
}

// ExecutedProposals lists the ids of the team's executed proposals, those
// executed before `before` when it is set.
func (s *Store) ExecutedProposals(ctx context.Context, teamID int64, before *time.Time) ([]int64, error) {
	rows, err := s.Pool.Query(ctx, `select p.id from mandate.proposal p where p.team_id = $1 and p.status = 'executed'
		and ($2::timestamptz is null or coalesce((select min(e.at) from mandate.proposal_event e where e.proposal_id = p.id and e.kind = 'executed'), p.created_at) < $2)
		order by p.id`, teamID, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// WakeMarkRow is the value a wake compares against for one holding.
type WakeMarkRow struct {
	Mint      string
	Price     *float64
	Depth     *float64
	Authority *string // "mint=<state>;freeze=<state>"
	At        time.Time
}

// WakeMarks returns the team's marks.
func (s *Store) WakeMarks(ctx context.Context, teamID int64) ([]WakeMarkRow, error) {
	rows, err := s.Pool.Query(ctx, `select mint, price::float8, depth::float8, authority, at from mandate.wake_mark where team_id = $1 order by mint`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WakeMarkRow{}
	for rows.Next() {
		var m WakeMarkRow
		if err := rows.Scan(&m.Mint, &m.Price, &m.Depth, &m.Authority, &m.At); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetWakeMarks replaces the team's marks.
func (s *Store) SetWakeMarks(ctx context.Context, teamID int64, marks []WakeMarkRow, at time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from mandate.wake_mark where team_id = $1`, teamID); err != nil {
			return err
		}
		for _, m := range marks {
			if _, err := tx.Exec(ctx, `insert into mandate.wake_mark (team_id, mint, price, depth, authority, at) values ($1,$2,$3,$4,$5,$6)`,
				teamID, m.Mint, m.Price, m.Depth, m.Authority, at); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReviewRow is one review.
type ReviewRow struct {
	ID          int64           `json:"id"`
	TeamID      int64           `json:"-"`
	Trigger     string          `json:"trigger"`
	Wake        json.RawMessage `json:"wake"`
	Status      string          `json:"status"`
	Step        string          `json:"step"`
	Digest      json.RawMessage `json:"-"`
	DigestHash  string          `json:"digest_hash"`
	Model       string          `json:"model"`
	CostUSD     float64         `json:"cost_usd"`
	Summary     string          `json:"summary"`
	NumberCheck json.RawMessage `json:"number_check"`
	Error       *string         `json:"error"`
	StartedAt   *time.Time      `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	CreatedAt   time.Time       `json:"created_at"`
}

const reviewCols = `id, team_id, trigger, wake, status, step, digest, digest_hash, model, cost_usd::float8, summary, number_check, error, started_at, finished_at, created_at`

func scanReview(row pgx.Row) (ReviewRow, error) {
	var r ReviewRow
	err := row.Scan(&r.ID, &r.TeamID, &r.Trigger, &r.Wake, &r.Status, &r.Step, &r.Digest, &r.DigestHash, &r.Model, &r.CostUSD, &r.Summary,
		&r.NumberCheck, &r.Error, &r.StartedAt, &r.FinishedAt, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func rawOrNil(v any) []byte {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return nil
	}
	return b
}

// QueueReview stores a review waiting for the worker (status queued) or one
// that will not run (skipped, with the reason in error).
func (s *Store) QueueReview(ctx context.Context, teamID int64, trigger string, wake any, status, step string, digest any, hash, errText string, at time.Time) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.review (team_id, trigger, wake, status, step, digest, digest_hash, error, created_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning id`,
		teamID, trigger, rawOrNil(wake), status, step, rawOrNil(digest), hash, nzs(errText), at).Scan(&id)
	return id, err
}

// LastReviewStart is when the team's newest review that ran (or is
// waiting to) was created; nil when none.
func (s *Store) LastReviewStart(ctx context.Context, teamID int64) (*time.Time, error) {
	var t *time.Time
	err := s.Pool.QueryRow(ctx, `select max(created_at) from mandate.review where team_id = $1 and status <> 'skipped'`, teamID).Scan(&t)
	return t, err
}

// LastReview is the team's newest review that ran or waits.
func (s *Store) LastReview(ctx context.Context, teamID int64) (ReviewRow, error) {
	return scanReview(s.Pool.QueryRow(ctx, `select `+reviewCols+` from mandate.review where team_id = $1 and status <> 'skipped'
		order by created_at desc, id desc limit 1`, teamID))
}

// ReviewInFlight reports whether a review is queued or running.
func (s *Store) ReviewInFlight(ctx context.Context, teamID int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from mandate.review where team_id = $1 and status in ('queued', 'running'))`, teamID).Scan(&ok)
	return ok, err
}

// ClaimReview hands the oldest queued review of a team whose Watch is not
// stopped to the worker and marks it running.
func (s *Store) ClaimReview(ctx context.Context, at time.Time) (ReviewRow, error) {
	return scanReview(s.Pool.QueryRow(ctx, `update mandate.review set status = 'running', claimed_at = $1, started_at = $1
		where id = (select r.id from mandate.review r join mandate.team t on t.id = r.team_id
			where r.status = 'queued' and t.status = 'active' order by r.created_at, r.id limit 1 for update of r skip locked)
		returning `+reviewCols, at))
}

// Review returns one of the team's reviews.
func (s *Store) Review(ctx context.Context, teamID, id int64) (ReviewRow, error) {
	return scanReview(s.Pool.QueryRow(ctx, `select `+reviewCols+` from mandate.review where team_id = $1 and id = $2`, teamID, id))
}

// Reviews lists the team's reviews, newest first.
func (s *Store) Reviews(ctx context.Context, teamID int64, limit int) ([]ReviewRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+reviewCols+` from mandate.review where team_id = $1 order by created_at desc, id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReviewRow{}
	for rows.Next() {
		r, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReviewItemRow is one instruction of a review.
type ReviewItemRow struct {
	ReviewID    int64   `json:"-"`
	Mint        string  `json:"mint"`
	Symbol      string  `json:"symbol"`
	Instruction string  `json:"instruction"`
	Note        string  `json:"note"`
	FactIDs     []int64 `json:"fact_ids"`
	Refused     *string `json:"refused"`
	BreachID    *int64  `json:"breach_id"`
}

// FinishReview stores the answer: the items, the status and the cost. Only
// a running review of the team can be finished; ErrNotFound otherwise.
func (s *Store) FinishReview(ctx context.Context, teamID, id int64, status, summary string, numberCheck any, model string, cost float64,
	errText string, items []ReviewItemRow, at time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update mandate.review set status = $3, summary = $4, number_check = $5, model = $6, cost_usd = $7,
			error = $8, finished_at = $9 where team_id = $1 and id = $2 and status = 'running'`,
			teamID, id, status, summary, rawOrNil(numberCheck), model, cost, nzs(errText), at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		for _, it := range items {
			if it.FactIDs == nil {
				it.FactIDs = []int64{}
			}
			if _, err := tx.Exec(ctx, `insert into mandate.review_item (team_id, review_id, mint, symbol, instruction, note, fact_ids, refused)
				values ($1,$2,$3,$4,$5,$6,$7,$8) on conflict (review_id, mint) do nothing`,
				teamID, id, it.Mint, it.Symbol, it.Instruction, it.Note, it.FactIDs, it.Refused); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReviewItems returns the items of the given reviews of the team.
func (s *Store) ReviewItems(ctx context.Context, teamID int64, reviewIDs []int64) (map[int64][]ReviewItemRow, error) {
	out := map[int64][]ReviewItemRow{}
	rows, err := s.Pool.Query(ctx, `select review_id, mint, symbol, instruction, note, fact_ids, refused, breach_id from mandate.review_item
		where team_id = $1 and review_id = any($2) order by review_id, mint`, teamID, reviewIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ReviewItemRow
		if err := rows.Scan(&it.ReviewID, &it.Mint, &it.Symbol, &it.Instruction, &it.Note, &it.FactIDs, &it.Refused, &it.BreachID); err != nil {
			return nil, err
		}
		out[it.ReviewID] = append(out[it.ReviewID], it)
	}
	return out, rows.Err()
}

// DraftRow is one policy draft.
type DraftRow struct {
	ID        int64           `json:"id"`
	TeamID    int64           `json:"-"`
	Status    string          `json:"status"`
	Source    string          `json:"source"`
	Digest    json.RawMessage `json:"-"`
	Model     *string         `json:"model"`
	CostUSD   float64         `json:"cost_usd"`
	Sentence  string          `json:"sentence"`
	Error     *string         `json:"error"`
	CreatedAt time.Time       `json:"created_at"`
}

const draftCols = `id, team_id, status, source, digest, model, cost_usd::float8, sentence, error, created_at`

func scanDraft(row pgx.Row) (DraftRow, error) {
	var d DraftRow
	err := row.Scan(&d.ID, &d.TeamID, &d.Status, &d.Source, &d.Digest, &d.Model, &d.CostUSD, &d.Sentence, &d.Error, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// DraftClauseRow is one drafted clause.
type DraftClauseRow struct {
	N         int             `json:"n"`
	Input     json.RawMessage `json:"input"`
	Sentence  string          `json:"sentence"`
	Rationale string          `json:"rationale"`
	Reading   json.RawMessage `json:"reading"`
	Accepted  bool            `json:"accepted"`
	Refused   *string         `json:"refused"`
	Decision  string          `json:"decision"`
	FactIDs   []int64         `json:"fact_ids"`
}

// NewDraft stores a draft (drafting for the worker, or a finished template).
func (s *Store) NewDraft(ctx context.Context, teamID int64, status, source string, digest any, sentence string, at time.Time) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.policy_draft (team_id, status, source, digest, sentence, created_at)
		values ($1,$2,$3,$4,$5,$6) returning id`, teamID, status, source, rawOrNil(digest), sentence, at).Scan(&id)
	return id, err
}

// DraftInFlight reports whether a draft is waiting for the worker.
func (s *Store) DraftInFlight(ctx context.Context, teamID int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from mandate.policy_draft where team_id = $1 and status = 'drafting')`, teamID).Scan(&ok)
	return ok, err
}

// ClaimDraft hands the oldest unclaimed drafting draft to the worker.
func (s *Store) ClaimDraft(ctx context.Context, at time.Time) (DraftRow, error) {
	return scanDraft(s.Pool.QueryRow(ctx, `update mandate.policy_draft set claimed_at = $1
		where id = (select d.id from mandate.policy_draft d join mandate.team t on t.id = d.team_id
			where d.status = 'drafting' and d.claimed_at is null and t.status = 'active' order by d.created_at, d.id limit 1 for update of d skip locked)
		returning `+draftCols, at))
}

// FinishDraft stores the checked clauses and the draft's end state. Only a
// drafting draft of the team can be finished.
func (s *Store) FinishDraft(ctx context.Context, teamID, id int64, status, sentence string, model *string, cost float64, errText string, clauses []DraftClauseRow) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update mandate.policy_draft set status = $3, sentence = $4, model = $5, cost_usd = $6, error = $7
			where team_id = $1 and id = $2 and status = 'drafting'`, teamID, id, status, sentence, model, cost, nzs(errText))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return insertClauses(ctx, tx, teamID, id, clauses)
	})
}

func insertClauses(ctx context.Context, tx pgx.Tx, teamID, draftID int64, clauses []DraftClauseRow) error {
	for _, c := range clauses {
		if c.FactIDs == nil {
			c.FactIDs = []int64{}
		}
		if _, err := tx.Exec(ctx, `insert into mandate.draft_clause (team_id, draft_id, n, input, sentence, rationale, reading, accepted, refused, fact_ids)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, teamID, draftID, c.N, []byte(c.Input), c.Sentence, c.Rationale, []byte(c.Reading),
			c.Accepted, c.Refused, c.FactIDs); err != nil {
			return err
		}
	}
	return nil
}

// AddDraftClauses stores the clauses of a draft made in one step (template).
func (s *Store) AddDraftClauses(ctx context.Context, teamID, draftID int64, clauses []DraftClauseRow) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error { return insertClauses(ctx, tx, teamID, draftID, clauses) })
}

// Draft returns one of the team's drafts.
func (s *Store) Draft(ctx context.Context, teamID, id int64) (DraftRow, error) {
	return scanDraft(s.Pool.QueryRow(ctx, `select `+draftCols+` from mandate.policy_draft where team_id = $1 and id = $2`, teamID, id))
}

// LatestDraft returns the team's newest draft.
func (s *Store) LatestDraft(ctx context.Context, teamID int64) (DraftRow, error) {
	return scanDraft(s.Pool.QueryRow(ctx, `select `+draftCols+` from mandate.policy_draft where team_id = $1 order by created_at desc, id desc limit 1`, teamID))
}

// DraftClauses returns a draft's clauses in order.
func (s *Store) DraftClauses(ctx context.Context, teamID, draftID int64) ([]DraftClauseRow, error) {
	rows, err := s.Pool.Query(ctx, `select n, input, sentence, rationale, coalesce(reading, 'null'::jsonb), accepted, refused, decision, fact_ids
		from mandate.draft_clause where team_id = $1 and draft_id = $2 order by n`, teamID, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DraftClauseRow{}
	for rows.Next() {
		var c DraftClauseRow
		if err := rows.Scan(&c.N, &c.Input, &c.Sentence, &c.Rationale, &c.Reading, &c.Accepted, &c.Refused, &c.Decision, &c.FactIDs); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DecideClause records a person's decision on one clause (and the edited
// input when given).
func (s *Store) DecideClause(ctx context.Context, teamID, draftID int64, n int, decision string, input []byte) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.draft_clause set decision = $4, input = coalesce($5, input)
		where team_id = $1 and draft_id = $2 and n = $3`, teamID, draftID, n, decision, input)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetDraftStatus sets a ready draft's status after the decisions.
func (s *Store) SetDraftStatus(ctx context.Context, teamID, draftID int64, status string) error {
	_, err := s.Pool.Exec(ctx, `update mandate.policy_draft set status = $3, decided_at = now() where team_id = $1 and id = $2`, teamID, draftID, status)
	return err
}

// CaseRow is one replayed case.
type CaseRow struct {
	ID              int64           `json:"id"`
	Mint            string          `json:"mint"`
	Symbol          string          `json:"symbol"`
	Title           string          `json:"title"`
	Moment          time.Time       `json:"moment"`
	Line            json.RawMessage `json:"line"`
	FactIDs         []int64         `json:"-"`
	Input           json.RawMessage `json:"-"`
	Outcomes        json.RawMessage `json:"-"`
	Score           json.RawMessage `json:"-"`
	Limits          []string        `json:"limits"`
	HiddenAfterDays int             `json:"hidden_after_days"`
}

const caseCols = `id, mint, symbol, title, moment, line, fact_ids, coalesce(input, 'null'::jsonb), outcomes, coalesce(score, 'null'::jsonb), limits, hidden_after_days`

func scanCase(row pgx.Row) (CaseRow, error) {
	var c CaseRow
	err := row.Scan(&c.ID, &c.Mint, &c.Symbol, &c.Title, &c.Moment, &c.Line, &c.FactIDs, &c.Input, &c.Outcomes, &c.Score, &c.Limits, &c.HiddenAfterDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// PutCase stores a case once (the same mint, moment and clause is kept).
func (s *Store) PutCase(ctx context.Context, teamID int64, c CaseRow) (int64, error) {
	if c.FactIDs == nil {
		c.FactIDs = []int64{}
	}
	if c.Limits == nil {
		c.Limits = []string{}
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.eval_case (team_id, mint, symbol, title, moment, line, fact_ids, input, outcomes, score, limits, hidden_after_days)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) on conflict (team_id, mint, moment, line) do update set title = excluded.title returning id`,
		teamID, c.Mint, c.Symbol, c.Title, c.Moment, []byte(c.Line), c.FactIDs, []byte(c.Input), []byte(c.Outcomes), []byte(c.Score), c.Limits, c.HiddenAfterDays).Scan(&id)
	return id, err
}

// Cases lists the team's cases, oldest moment first.
func (s *Store) Cases(ctx context.Context, teamID int64) ([]CaseRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+caseCols+` from mandate.eval_case where team_id = $1 order by moment, id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CaseRow{}
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Case returns one of the team's cases.
func (s *Store) Case(ctx context.Context, teamID, id int64) (CaseRow, error) {
	return scanCase(s.Pool.QueryRow(ctx, `select `+caseCols+` from mandate.eval_case where team_id = $1 and id = $2`, teamID, id))
}

// CaseRunRow is one run of the replayed cases.
type CaseRunRow struct {
	ID                 int64      `json:"id"`
	Status             string     `json:"status"`
	AgentVersion       string     `json:"agent_version"`
	ModelPolicyVersion int        `json:"model_policy_version"`
	CostUSD            float64    `json:"cost_usd"`
	StartedAt          time.Time  `json:"started_at"`
	FinishedAt         *time.Time `json:"finished_at"`
}

// StartCaseRun creates a run and queues every given case for the worker.
func (s *Store) StartCaseRun(ctx context.Context, teamID int64, agentVersion string, modelPolicy int, caseIDs []int64, at time.Time) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into mandate.eval_run (team_id, agent_version, model_policy_version, started_at) values ($1,$2,$3,$4) returning id`,
			teamID, agentVersion, modelPolicy, at).Scan(&id); err != nil {
			return err
		}
		for _, c := range caseIDs {
			if _, err := tx.Exec(ctx, `insert into mandate.eval_queue (team_id, eval_run_id, eval_case_id)
				select $1, $2, id from mandate.eval_case where team_id = $1 and id = $3`, teamID, id, c); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// CaseRunInFlight reports whether a run is still running.
func (s *Store) CaseRunInFlight(ctx context.Context, teamID int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from mandate.eval_run where team_id = $1 and status = 'running')`, teamID).Scan(&ok)
	return ok, err
}

// ClaimedCase is a queued case handed to the worker.
type ClaimedCase struct {
	TeamID int64
	RunID  int64
	Case   CaseRow
}

// ClaimCase hands the oldest unclaimed queued case to the worker.
func (s *Store) ClaimCase(ctx context.Context, at time.Time) (ClaimedCase, error) {
	var c ClaimedCase
	var caseID int64
	err := s.Pool.QueryRow(ctx, `update mandate.eval_queue set claimed_at = $1
		where (eval_run_id, eval_case_id) = (select q.eval_run_id, q.eval_case_id from mandate.eval_queue q
			join mandate.eval_run r on r.id = q.eval_run_id join mandate.team t on t.id = q.team_id
			where q.claimed_at is null and r.status = 'running' and t.status = 'active'
			order by q.eval_run_id, q.eval_case_id limit 1 for update of q skip locked)
		returning team_id, eval_run_id, eval_case_id`, at).Scan(&c.TeamID, &c.RunID, &caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.Case, err = s.Case(ctx, c.TeamID, caseID)
	return c, err
}

// SaveCaseReply stores a reply, takes the case off the queue, adds its cost
// and closes the run when nothing is left. ErrNotFound when the case is not
// queued in that run of that team.
func (s *Store) SaveCaseReply(ctx context.Context, teamID, runID, caseID int64, action string, passed bool, reason string, detail any, cost float64, at time.Time) (bool, error) {
	done := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from mandate.eval_queue where team_id = $1 and eval_run_id = $2 and eval_case_id = $3`, teamID, runID, caseID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `insert into mandate.eval_reply (team_id, eval_run_id, eval_case_id, action, passed, reason, detail)
			values ($1,$2,$3,$4,$5,$6,$7)`, teamID, runID, caseID, action, passed, reason, rawOrNil(detail)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update mandate.eval_run set cost_usd = cost_usd + $3 where team_id = $1 and id = $2`, teamID, runID, cost); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRow(ctx, `select count(*) from mandate.eval_queue where eval_run_id = $1`, runID).Scan(&left); err != nil {
			return err
		}
		if left == 0 {
			done = true
			_, err := tx.Exec(ctx, `update mandate.eval_run set status = 'done', finished_at = $3 where team_id = $1 and id = $2`, teamID, runID, at)
			return err
		}
		return nil
	})
	return done, err
}

// CaseRuns lists the team's runs, newest first.
func (s *Store) CaseRuns(ctx context.Context, teamID int64, limit int) ([]CaseRunRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, status, agent_version, model_policy_version, cost_usd::float8, started_at, finished_at
		from mandate.eval_run where team_id = $1 order by started_at desc, id desc limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CaseRunRow{}
	for rows.Next() {
		var r CaseRunRow
		if err := rows.Scan(&r.ID, &r.Status, &r.AgentVersion, &r.ModelPolicyVersion, &r.CostUSD, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CaseReplyRow is one stored reply.
type CaseReplyRow struct {
	RunID  int64           `json:"-"`
	CaseID int64           `json:"case_id"`
	Action string          `json:"action"`
	Passed bool            `json:"passed"`
	Reason string          `json:"reason"`
	Detail json.RawMessage `json:"-"`
}

// CaseReplies returns the replies of the team's given runs.
func (s *Store) CaseReplies(ctx context.Context, teamID int64, runIDs []int64) ([]CaseReplyRow, error) {
	rows, err := s.Pool.Query(ctx, `select eval_run_id, eval_case_id, action, passed, reason, detail from mandate.eval_reply
		where team_id = $1 and eval_run_id = any($2) order by eval_run_id, eval_case_id`, teamID, runIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CaseReplyRow{}
	for rows.Next() {
		var r CaseReplyRow
		if err := rows.Scan(&r.RunID, &r.CaseID, &r.Action, &r.Passed, &r.Reason, &r.Detail); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ActiveModelPolicy returns the active model policy's version and body.
func (s *Store) ActiveModelPolicy(ctx context.Context) (int, json.RawMessage) {
	var v int
	var b json.RawMessage
	if err := s.Pool.QueryRow(ctx, `select version, body from mandate.model_policy where active`).Scan(&v, &b); err != nil {
		return 0, nil
	}
	return v, b
}
