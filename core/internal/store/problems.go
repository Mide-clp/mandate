package store

import (
	"context"
	"time"
)

// ProblemRow is one problem as the Problems screen lists it: a breach of one
// rule, the latest look the agent took at it, and the fix that came of it.
type ProblemRow struct {
	BreachID       int64
	LineID         int64
	Metric         string
	LineNumber     int
	Sentence       string
	Station        string
	Status         string
	Exit           *string
	OpenedAt       time.Time
	ClosedAt       *time.Time
	SpentUSD       float64
	RunID          *int64
	RunStatus      *string
	RunDecision    *string
	ProposalID     *int64
	ProposalStatus *string
	Approvals      *int
	Symbol         *string // the token the chosen fix sells
}

// Problems returns a team's problems, open ones first, then newest first.
func (s *Store) Problems(ctx context.Context, teamID int64, limit int) ([]ProblemRow, error) {
	rows, err := s.Pool.Query(ctx, `
		select b.id, b.policy_line_id, l.metric, l.number, l.sentence, b.station, b.status, b.exit, b.opened_at, b.closed_at,
		       b.spent_usd::float8, r.id, r.status, r.decision, p.id, p.status, p.approvals,
		       (select sell_symbol from mandate.plan where id = r.chosen_plan_id)
		  from mandate.breach b
		  join mandate.policy_line l on l.id = b.policy_line_id
		  left join lateral (select id, status, decision, chosen_plan_id from mandate.run
		                      where team_id = b.team_id and breach_id = b.id order by id desc limit 1) r on true
		  left join lateral (select id, status, approvals from mandate.proposal
		                      where team_id = b.team_id and breach_id = b.id order by id desc limit 1) p on true
		 where b.team_id = $1
		 order by (b.closed_at is null) desc, b.opened_at desc
		 limit $2`, teamID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProblemRow
	for rows.Next() {
		var p ProblemRow
		if err := rows.Scan(&p.BreachID, &p.LineID, &p.Metric, &p.LineNumber, &p.Sentence, &p.Station, &p.Status, &p.Exit,
			&p.OpenedAt, &p.ClosedAt, &p.SpentUSD, &p.RunID, &p.RunStatus, &p.RunDecision, &p.ProposalID, &p.ProposalStatus, &p.Approvals, &p.Symbol); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
