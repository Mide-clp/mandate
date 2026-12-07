package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProposalRow is a proposal Mandate filed before it held no key (kept as
// history; new rows are suggestions, see suggestions.go). Every read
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
