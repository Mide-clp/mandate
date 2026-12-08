package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// SetReviewSigners stores a finished review's answer on the signers.
func (s *Store) SetReviewSigners(ctx context.Context, teamID, id int64, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.review set signers = $3 where team_id = $1 and id = $2`, teamID, id, b)
	return err
}

// SignersVerdict is the latest closer look's answer on the signers.
type SignersVerdict struct {
	ReviewID int64
	Decision string
	Why      string
	FactIDs  []int64
	// From is the threshold the review read, "1 of 2".
	From string
	At   time.Time
}

// LatestSignersVerdict is the newest finished review that answered on the
// signers; ErrNotFound when none has.
func (s *Store) LatestSignersVerdict(ctx context.Context, teamID int64) (SignersVerdict, error) {
	var v SignersVerdict
	var raw []byte
	var from *string
	err := s.Pool.QueryRow(ctx, `select id, signers, digest->'team'->>'from', coalesce(finished_at, created_at) from mandate.review
		where team_id = $1 and status = 'done' and signers is not null order by created_at desc, id desc limit 1`, teamID).Scan(&v.ReviewID, &raw, &from, &v.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	var a struct {
		Decision string  `json:"decision"`
		Why      string  `json:"why"`
		FactIDs  []int64 `json:"fact_ids"`
	}
	_ = json.Unmarshal(raw, &a)
	v.Decision, v.Why, v.FactIDs = a.Decision, a.Why, a.FactIDs
	if from != nil {
		v.From = *from
	}
	return v, nil
}

// FactSource is where a fact came from and when it was read.
type FactSource struct {
	ID      int64
	Source  string // coingecko, solana_rpc, derived, declared
	Label   string
	Display string
	AsOf    time.Time
}

// FactSources returns the team's facts' sources by id (others' facts are
// left out).
func (s *Store) FactSources(ctx context.Context, teamID int64, ids []int64) (map[int64]FactSource, error) {
	out := map[int64]FactSource{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `select id, source, label, display, as_of from mandate.fact where team_id = $1 and id = any($2)`, teamID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f FactSource
		if err := rows.Scan(&f.ID, &f.Source, &f.Label, &f.Display, &f.AsOf); err != nil {
			return nil, err
		}
		out[f.ID] = f
	}
	return out, rows.Err()
}

// ReopenBreach lets the sale investigation look again at an open breach it
// declined or sent to the members, when its last run finished before
// notBefore. It reports whether the breach was reopened.
func (s *Store) ReopenBreach(ctx context.Context, teamID, breachID int64, notBefore, at time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `update mandate.breach b set station = 'breached', status = 'running', reopened_at = $4
		where b.team_id = $1 and b.id = $2 and b.closed_at is null and b.station = 'investigated'
		and not exists (select 1 from mandate.run r where r.breach_id = b.id and (r.status <> 'done' or coalesce(r.finished_at, r.created_at) >= $3))`,
		teamID, breachID, notBefore, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// DeclinedRun is a finished sale investigation that suggested no change.
type DeclinedRun struct {
	RunID    int64
	LineID   int64
	Decision string // decline or escalate
	Headline string
	FactIDs  []int64
	At       time.Time
}

// DeclinedRuns are the newest decline or escalate per rule whose breach is
// still open.
func (s *Store) DeclinedRuns(ctx context.Context, teamID int64) ([]DeclinedRun, error) {
	rows, err := s.Pool.Query(ctx, `select distinct on (r.policy_line_id) r.id, r.policy_line_id, r.decision, coalesce(r.memo->>'headline', ''),
		coalesce(r.finished_at, r.created_at), r.memo
		from mandate.run r join mandate.breach b on b.id = r.breach_id and b.team_id = r.team_id
		where r.team_id = $1 and r.status = 'done' and r.decision in ('decline', 'escalate') and b.closed_at is null
		order by r.policy_line_id, r.created_at desc, r.id desc`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeclinedRun{}
	for rows.Next() {
		var d DeclinedRun
		var memo []byte
		if err := rows.Scan(&d.RunID, &d.LineID, &d.Decision, &d.Headline, &d.At, &memo); err != nil {
			return nil, err
		}
		d.FactIDs = MemoFactIDs(memo)
		out = append(out, d)
	}
	return out, rows.Err()
}

// MemoFactIDs are the fact ids a stored memo's paragraphs cite.
func MemoFactIDs(raw []byte) []int64 {
	var m struct {
		Paragraphs []struct {
			FactIDs []int64 `json:"fact_ids"`
		} `json:"paragraphs"`
	}
	_ = json.Unmarshal(raw, &m)
	seen := map[int64]bool{}
	out := []int64{}
	for _, p := range m.Paragraphs {
		for _, id := range p.FactIDs {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}
