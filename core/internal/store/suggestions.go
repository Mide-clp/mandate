package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// SuggestionRow is a suggested change for a team's Squads (migration
// 0052): Mandate holds no key, so a member proposes and approves the change
// in Squads. It lives in mandate.proposal with status open, done or
// dismissed.
type SuggestionRow struct {
	ID        int64
	TeamID    int64
	BreachID  *int64
	RunID     *int64
	PlanID    *int64
	Kind      string // sell or threshold
	Status    string // open, done or dismissed
	Title     string
	Reason    string
	Evidence  []int64
	Card      json.RawMessage
	CreatedAt time.Time
	EndedAt   *time.Time
	EndedBy   *string
}

// SuggestionStates are the statuses a suggestion takes.
var SuggestionStates = []string{"open", "done", "dismissed"}

// SuggestionIn is a new suggestion.
type SuggestionIn struct {
	RunID, PlanID, BreachID *int64
	TreasuryID              int64
	Kind                    string
	Title, Reason           string
	Evidence                []int64
	Card                    any
}

const suggestionCols = `id, team_id, breach_id, run_id, plan_id, coalesce(kind, 'sell'), status, title, reason, evidence,
	coalesce(card, '{}'::jsonb), created_at, ended_at, ended_by`

func scanSuggestions(rows pgx.Rows) ([]SuggestionRow, error) {
	defer rows.Close()
	out := []SuggestionRow{}
	for rows.Next() {
		var p SuggestionRow
		if err := rows.Scan(&p.ID, &p.TeamID, &p.BreachID, &p.RunID, &p.PlanID, &p.Kind, &p.Status, &p.Title, &p.Reason, &p.Evidence,
			&p.Card, &p.CreatedAt, &p.EndedAt, &p.EndedBy); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// InsertSuggestion stores an open suggestion and returns its id. It never
// expires: expires_at (now) only fills the column older rows use.
func (s *Store) InsertSuggestion(ctx context.Context, teamID int64, in SuggestionIn) (int64, error) {
	card, err := json.Marshal(in.Card)
	if err != nil {
		return 0, err
	}
	if in.Evidence == nil {
		in.Evidence = []int64{}
	}
	var id int64
	err = s.Pool.QueryRow(ctx, `insert into mandate.proposal (team_id, run_id, plan_id, treasury_id, breach_id, status, kind, title, reason,
		evidence, card, expires_at) values ($1, $2, $3, $4, $5, 'open', $6, $7, $8, $9, $10, now()) returning id`,
		teamID, in.RunID, in.PlanID, in.TreasuryID, in.BreachID, in.Kind, in.Title, in.Reason, in.Evidence, card).Scan(&id)
	return id, err
}

// Suggestion returns one of a team's suggestions.
func (s *Store) Suggestion(ctx context.Context, teamID, id int64) (SuggestionRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+suggestionCols+` from mandate.proposal where team_id = $1 and id = $2
		and status in ('open', 'done', 'dismissed')`, teamID, id)
	if err != nil {
		return SuggestionRow{}, err
	}
	ps, err := scanSuggestions(rows)
	if err != nil {
		return SuggestionRow{}, err
	}
	if len(ps) == 0 {
		return SuggestionRow{}, ErrNotFound
	}
	return ps[0], nil
}

// Suggestions lists a team's suggestions, newest first.
func (s *Store) Suggestions(ctx context.Context, teamID int64) ([]SuggestionRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+suggestionCols+` from mandate.proposal where team_id = $1
		and status in ('open', 'done', 'dismissed') order by created_at desc, id desc limit 200`, teamID)
	if err != nil {
		return nil, err
	}
	return scanSuggestions(rows)
}

// OpenSuggestions lists the open suggestions; teamID 0 lists every team's.
func (s *Store) OpenSuggestions(ctx context.Context, teamID int64) ([]SuggestionRow, error) {
	rows, err := s.Pool.Query(ctx, `select `+suggestionCols+` from mandate.proposal where status = 'open'
		and ($1 = 0 or team_id = $1) order by id`, teamID)
	if err != nil {
		return nil, err
	}
	return scanSuggestions(rows)
}

// ErrNotOpen is returned when a suggestion has already ended.
var ErrNotOpen = errors.New("store: the suggestion is not open")

// EndSuggestion moves an open suggestion to done or dismissed.
func (s *Store) EndSuggestion(ctx context.Context, teamID, id int64, status, by string, at time.Time) error {
	tag, err := s.Pool.Exec(ctx, `update mandate.proposal set status = $3, ended_at = $4, ended_by = $5, updated_at = now()
		where team_id = $1 and id = $2 and status = 'open'`, teamID, id, status, at, nzs(by))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotOpen
	}
	return nil
}

// ThresholdSuggested reports whether the team has a threshold suggestion
// that is open, or was dismissed for the same reading (from: "1 of 3").
func (s *Store) ThresholdSuggested(ctx context.Context, teamID int64, from string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from mandate.proposal where team_id = $1 and kind = 'threshold'
		and (status = 'open' or (status = 'dismissed' and card->>'from' = $2 and coalesce(ended_by, '') <> 'mandate')))`, teamID, from).Scan(&ok)
	return ok, err
}
