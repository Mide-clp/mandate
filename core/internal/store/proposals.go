package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProposalRow is a stored proposal (F10, F23). Every read and write below
// carries the team's id.
type ProposalRow struct {
	ID                int64
	TeamID            int64
	RunID             *int64
	PlanID            *int64
	TreasuryID        int64
	BreachID          *int64
	Status            string
	NotFiledReason    *string
	Title             string
	Reason            string
	IfIgnored         string
	Evidence          []int64
	InnerMessage      []byte
	InnerHash         *string
	OuterTx           []byte
	TransactionIndex  *int64
	SquadsTransaction *string
	SquadsProposal    *string
	Signature         *string
	Approvals         int
	Rejections        int
	ExecutedSignature *string
	Outcome           json.RawMessage
	ExpiresAt         time.Time
	FiledAt           *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ProposalOpen are the statuses Mandate still tracks on chain.
var ProposalOpen = []string{"drafted", "filed", "approved"}

const proposalCols = `id, team_id, run_id, plan_id, treasury_id, breach_id, status, not_filed_reason, title, reason, if_ignored, evidence,
	inner_message, inner_hash, outer_tx, transaction_index, squads_transaction, squads_proposal, signature, approvals, rejections,
	executed_signature, outcome, expires_at, filed_at, created_at, updated_at`

func scanProposals(rows pgx.Rows) ([]ProposalRow, error) {
	defer rows.Close()
	out := []ProposalRow{}
	for rows.Next() {
		var p ProposalRow
		if err := rows.Scan(&p.ID, &p.TeamID, &p.RunID, &p.PlanID, &p.TreasuryID, &p.BreachID, &p.Status, &p.NotFiledReason, &p.Title,
			&p.Reason, &p.IfIgnored, &p.Evidence, &p.InnerMessage, &p.InnerHash, &p.OuterTx, &p.TransactionIndex, &p.SquadsTransaction,
			&p.SquadsProposal, &p.Signature, &p.Approvals, &p.Rejections, &p.ExecutedSignature, &p.Outcome, &p.ExpiresAt, &p.FiledAt,
			&p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProposalIn is a new proposal row.
type ProposalIn struct {
	RunID, PlanID, BreachID *int64
	TreasuryID              int64
	Status                  string
	NotFiledReason          string
	Title, Reason           string
	IfIgnored               string
	Evidence                []int64
	InnerMessage            []byte
	InnerHash               string
	TransactionIndex        *int64
	SquadsTransaction       string
	SquadsProposal          string
	ExpiresAt               time.Time
}

// InsertProposal stores a new proposal and returns its id.
func (s *Store) InsertProposal(ctx context.Context, teamID int64, p ProposalIn) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `insert into mandate.proposal (team_id, run_id, plan_id, treasury_id, breach_id, status, not_filed_reason,
		title, reason, if_ignored, evidence, inner_message, inner_hash, transaction_index, squads_transaction, squads_proposal, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) returning id`,
		teamID, p.RunID, p.PlanID, p.TreasuryID, p.BreachID, p.Status, nzs(p.NotFiledReason), p.Title, p.Reason, p.IfIgnored, p.Evidence,
		p.InnerMessage, nzs(p.InnerHash), p.TransactionIndex, nzs(p.SquadsTransaction), nzs(p.SquadsProposal), p.ExpiresAt).Scan(&id)
	return id, err
}

// Proposal returns one of a team's proposals.
func (s *Store) Proposal(ctx context.Context, teamID, id int64) (ProposalRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+proposalCols+` from mandate.proposal where team_id = $1 and id = $2`, teamID, id)
	if err != nil {
		return ProposalRow{}, err
	}
	ps, err := scanProposals(rows)
	if err != nil {
		return ProposalRow{}, err
	}
	if len(ps) == 0 {
		return ProposalRow{}, ErrNotFound
	}
	return ps[0], nil
}

// Proposals lists a team's proposals newest first, optionally of one status.
func (s *Store) Proposals(ctx context.Context, teamID int64, status string) ([]ProposalRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+proposalCols+` from mandate.proposal where team_id = $1 and ($2 = '' or status = $2)
		order by created_at desc, id desc limit 200`, teamID, status)
	if err != nil {
		return nil, err
	}
	return scanProposals(rows)
}

// TrackedProposals are the filed or approved proposals whose Squads state
// is polled; teamID 0 lists every team's.
func (s *Store) TrackedProposals(ctx context.Context, teamID int64) ([]ProposalRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+proposalCols+` from mandate.proposal where status in ('filed', 'approved')
		and ($1 = 0 or team_id = $1) order by id`, teamID)
	if err != nil {
		return nil, err
	}
	return scanProposals(rows)
}

// ProposalsSentToday counts a team's proposals created since midnight UTC
// that reached Squads (the max_proposals_per_day limit): not-filed and
// refused ones do not count.
func (s *Store) ProposalsSentToday(ctx context.Context, teamID int64) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from mandate.proposal where team_id = $1
		and status not in ('not_filed', 'guard_failed', 'held', 'failed')
		and created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc'`, teamID).Scan(&n)
	return n, err
}

// SetProposalStatus moves a proposal from one of the from statuses (any
// when empty), with an optional not-filed reason. ErrNotFound when the
// proposal is not in one of them.
func (s *Store) SetProposalStatus(ctx context.Context, teamID, id int64, status, notFiledReason string, from []string) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.proposal set status = $3, not_filed_reason = coalesce($4, not_filed_reason), updated_at = now()
		where team_id = $1 and id = $2 and (coalesce(cardinality($5::text[]), 0) = 0 or status = any($5))`, teamID, id, status, nzs(notFiledReason), from)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ProposalFiled is what sending the filing produced.
type ProposalFiled struct {
	OuterTx   []byte
	Signature string
	At        time.Time
}

// SetProposalFiled records the sent filing and moves drafted → filed.
func (s *Store) SetProposalFiled(ctx context.Context, teamID, id int64, f ProposalFiled) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.proposal set status = 'filed', outer_tx = $3, signature = $4, filed_at = $5, updated_at = now()
		where team_id = $1 and id = $2 and status = 'drafted'`, teamID, id, f.OuterTx, f.Signature, f.At)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ProposalChain is a Squads status read.
type ProposalChain struct {
	Status            string // the new proposal status; "" keeps it
	Approvals         int
	Rejections        int
	ExecutedSignature *string
}

// SetProposalChain records a Squads read on a tracked proposal. It returns
// false when the proposal was no longer in one of from (another poll or a
// cancel got there first).
func (s *Store) SetProposalChain(ctx context.Context, teamID, id int64, c ProposalChain, from []string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.proposal set status = coalesce($3, status), approvals = $4, rejections = $5,
		executed_signature = coalesce($6, executed_signature), updated_at = now()
		where team_id = $1 and id = $2 and status = any($7)`, teamID, id, nzs(c.Status), c.Approvals, c.Rejections, c.ExecutedSignature, from)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetProposalOutcome stores the post-execution outcome.
func (s *Store) SetProposalOutcome(ctx context.Context, teamID, id int64, outcome any) error {
	b, err := json.Marshal(outcome)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.proposal set outcome = $3, updated_at = now() where team_id = $1 and id = $2`, teamID, id, b)
	return err
}

// GuardResultIn is one check's stored result.
type GuardResultIn struct {
	Step     string
	OK       bool
	Reason   string
	Sentence string
	Detail   map[string]any
	FactIDs  []int64
}

// GuardResultRow is a stored check result.
type GuardResultRow struct {
	ID       int64
	Step     string
	OK       bool
	Reason   *string
	Sentence string
	Detail   json.RawMessage
	FactIDs  []int64
	At       time.Time
}

// AddGuardResult stores one check's result for a proposal.
func (s *Store) AddGuardResult(ctx context.Context, teamID, proposalID int64, g GuardResultIn) error {
	if g.Detail == nil {
		g.Detail = map[string]any{}
	}
	if g.FactIDs == nil {
		g.FactIDs = []int64{}
	}
	d, err := json.Marshal(g.Detail)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `insert into mandate.guard_result (team_id, proposal_id, step, ok, reason, sentence, detail, fact_ids)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`, teamID, proposalID, g.Step, g.OK, nzs(g.Reason), g.Sentence, d, g.FactIDs)
	return err
}

// GuardResults lists a proposal's check results in the order they ran.
func (s *Store) GuardResults(ctx context.Context, teamID, proposalID int64) ([]GuardResultRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, step, ok, reason, sentence, detail, fact_ids, at from mandate.guard_result
		where team_id = $1 and proposal_id = $2 order by id`, teamID, proposalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GuardResultRow{}
	for rows.Next() {
		var g GuardResultRow
		if err := rows.Scan(&g.ID, &g.Step, &g.OK, &g.Reason, &g.Sentence, &g.Detail, &g.FactIDs, &g.At); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ProposalEventRow is a stored proposal event.
type ProposalEventRow struct {
	ID     int64
	Kind   string
	Actor  string
	Detail json.RawMessage
	At     time.Time
}

// AddProposalEvent appends to a proposal's history. actor is agent,
// signer, operator or system.
func (s *Store) AddProposalEvent(ctx context.Context, teamID, proposalID int64, kind, actor string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	d, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `insert into mandate.proposal_event (team_id, proposal_id, kind, actor, detail) values ($1,$2,$3,$4,$5)`,
		teamID, proposalID, kind, actor, d)
	return err
}

// ProposalEvents lists a proposal's history, oldest first.
func (s *Store) ProposalEvents(ctx context.Context, teamID, proposalID int64) ([]ProposalEventRow, error) {
	rows, err := s.Pool.Query(ctx, `select id, kind, actor, detail, at from mandate.proposal_event
		where team_id = $1 and proposal_id = $2 order by at, id`, teamID, proposalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProposalEventRow{}
	for rows.Next() {
		var e ProposalEventRow
		if err := rows.Scan(&e.ID, &e.Kind, &e.Actor, &e.Detail, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PriceFact is the CoinGecko market price fact (price_usd_market) for a
// mint: one of prefer (the plan's facts) when there is one, else the
// team's newest. ErrNotFound when there is none.
func (s *Store) PriceFact(ctx context.Context, teamID int64, mint string, prefer []int64) (Fact, error) {
	if prefer == nil {
		prefer = []int64{}
	}
	var id int64
	err := s.Pool.QueryRow(ctx, `select id from mandate.fact where (team_id = $1 or (team_id is null and checkup_id is null)) and name = 'price_usd_market'
		and subject = $2 and value is not null order by (id = any($3)) desc, as_of desc, id desc limit 1`, teamID, mint, prefer).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Fact{}, ErrNotFound
	}
	if err != nil {
		return Fact{}, err
	}
	return s.GetFact(ctx, teamID, id)
}
