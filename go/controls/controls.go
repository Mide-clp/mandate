// Package controls holds the stop controls of the service.
// Only the service operator uses the kill switch (the settings row kill_switch).
// It stops the trading and model calls of every app.
// Pauses (pauses.go) have a scope.
// A user or a team pauses its own work.
// The operator pauses one loop for all users.
package controls

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// KillSwitchSQL is a SQL expression that is true when the kill switch is on.
// When the row is missing, the switch is off.
const KillSwitchSQL = `coalesce((select value = 'true'::jsonb from settings where key = 'kill_switch'), false)`

// Querier is the part of a pool or transaction that a read uses.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Execer is the part of a pool or transaction that a write uses.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Killed is true when the kill switch is on.
// A read error counts as off, so a short database fault does not stop all work.
func Killed(ctx context.Context, q Querier) bool {
	var on bool
	if err := q.QueryRow(ctx, `select `+KillSwitchSQL).Scan(&on); err != nil {
		return false
	}
	return on
}

// SetKill writes the kill switch row. Killed and every app read this row.
func SetKill(ctx context.Context, e Execer, on bool) error {
	b, _ := json.Marshal(on)
	_, err := e.Exec(ctx, `insert into settings (key, value) values ('kill_switch', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, b)
	return err
}
