package store

import (
	"context"
	"time"
)

// LastCheckWith is when the team's newest check with this trigger started,
// or nil when there is none.
func (s *Store) LastCheckWith(ctx context.Context, teamID int64, trigger string) (*time.Time, error) {
	var at *time.Time
	err := s.Pool.QueryRow(ctx, `select max(started_at) from mandate."check" where team_id = $1 and trigger = $2`, teamID, trigger).Scan(&at)
	return at, err
}
