package controls

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// A scope names what a pause stops.
// A user or a team pauses its own scope. The app checks that it owns the scope.
// Only the service operator (admin access) pauses a loop for all users.
// Only the operator turns on the kill switch.
func UserScope(address string) string { return "user:" + address }
func TeamScope(id string) string      { return "team:" + id }
func LoopScope(name string) string    { return "loop:" + name }

// KillScope is the scope Stopped reports when the kill switch is on.
const KillScope = "kill_switch"

// Pause records a pause of scope.
// A second call for the same scope updates the person and the reason.
func Pause(ctx context.Context, e Execer, scope, by, reason string) error {
	if strings.TrimSpace(scope) == "" || strings.TrimSpace(by) == "" {
		return errors.New("controls: a pause needs a scope and who paused it")
	}
	_, err := e.Exec(ctx, `insert into pauses (scope, paused_by, reason) values ($1, $2, $3)
		on conflict (scope) do update set paused_by = excluded.paused_by, reason = excluded.reason, at = now()`, scope, by, reason)
	return err
}

// Resume removes the pause of scope.
// It is not an error if scope has no pause.
func Resume(ctx context.Context, e Execer, scope string) error {
	_, err := e.Exec(ctx, `delete from pauses where scope = $1`, scope)
	return err
}

// PauseInfo is one pause.
type PauseInfo struct {
	Scope, PausedBy, Reason string
	At                      time.Time
}

// Stopped reports if work in any of scopes must not run.
// The kill switch or a pause on one of the scopes stops the work.
// One query checks all of them.
// It returns the scope that stops the work, or KillScope for the kill switch.
// Unlike Killed, it returns a read error and does not count it as "running".
// Thus the caller decides, and a short database fault does not start work that a user paused.
func Stopped(ctx context.Context, q Querier, scopes ...string) (bool, PauseInfo, error) {
	var info PauseInfo
	var killed bool
	err := q.QueryRow(ctx, `select `+KillSwitchSQL+`,
		coalesce(p.scope, ''), coalesce(p.paused_by, ''), coalesce(p.reason, ''), coalesce(p.at, now())
		from (select 1) one
		left join lateral (select scope, paused_by, reason, at from pauses where scope = any($1) order by at limit 1) p on true`,
		scopes).Scan(&killed, &info.Scope, &info.PausedBy, &info.Reason, &info.At)
	if err != nil {
		return false, PauseInfo{}, err
	}
	if killed {
		return true, PauseInfo{Scope: KillScope, PausedBy: "operator"}, nil
	}
	return info.Scope != "", info, nil
}

// Paused lists the pauses whose scope starts with prefix. Use "" for all pauses.
// The operator view and a user's own list ("user:<address>") use it.
func Paused(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, prefix string) ([]PauseInfo, error) {
	rows, err := q.Query(ctx, `select scope, paused_by, reason, at from pauses where starts_with(scope, $1) order by at`, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PauseInfo
	for rows.Next() {
		var p PauseInfo
		if err := rows.Scan(&p.Scope, &p.PausedBy, &p.Reason, &p.At); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
