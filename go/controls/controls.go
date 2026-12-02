// Package controls is the platform's kill switch (TECHNICAL 7.2): one switch,
// the settings row kill_switch, that stops every app's trading and model
// calls. Moved from the research app's core/internal/controls in P1a; the
// research app's own pause switches and stage budgets stay there and read the
// switch through this package.
package controls

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// KillSwitchSQL is the SQL expression that is true when the kill switch is
// on; a missing row is off.
const KillSwitchSQL = `coalesce((select value = 'true'::jsonb from settings where key = 'kill_switch'), false)`

// Querier is the part of a pool or transaction a read needs.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Execer is the part of a pool or transaction a write needs.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Killed is true when the kill switch is on; a read error is off, so a
// database blip never stops everything.
func Killed(ctx context.Context, q Querier) bool {
	var on bool
	if err := q.QueryRow(ctx, `select `+KillSwitchSQL).Scan(&on); err != nil {
		return false
	}
	return on
}

// SetKill writes the kill switch row, the one row Killed and every app read.
func SetKill(ctx context.Context, e Execer, on bool) error {
	b, _ := json.Marshal(on)
	_, err := e.Exec(ctx, `insert into settings (key, value) values ('kill_switch', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, b)
	return err
}
