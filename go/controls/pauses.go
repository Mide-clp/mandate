package controls

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Scopes name what a pause stops. A user or team pauses its own scope (the
// app checks it owns the scope); only the service operator (admin access)
// pauses a loop for everyone or turns on the kill switch.
func UserScope(address string) string { return "user:" + address }
func TeamScope(id string) string      { return "team:" + id }
func LoopScope(name string) string    { return "loop:" + name }

// KillScope is the scope Stopped reports when the kill switch is on.
const KillScope = "kill_switch"

// Pause records a pause of scope (repeating it updates who and why).
func Pause(ctx context.Context, e Execer, scope, by, reason string) error {
	if strings.TrimSpace(scope) == "" || strings.TrimSpace(by) == "" {
		return errors.New("controls: a pause needs a scope and who paused it")
	}
	_, err := e.Exec(ctx, `insert into pauses (scope, paused_by, reason) values ($1, $2, $3)
		on conflict (scope) do update set paused_by = excluded.paused_by, reason = excluded.reason, at = now()`, scope, by, reason)
	return err
}

// Resume removes scope's pause; resuming what is not paused is not an error.
func Resume(ctx context.Context, e Execer, scope string) error {
	_, err := e.Exec(ctx, `delete from pauses where scope = $1`, scope)
	return err
}

// PauseInfo is one pause.
type PauseInfo struct {
	Scope, PausedBy, Reason string
	At                      time.Time
}

// Stopped reports whether work belonging to any of scopes must not run: the
// kill switch, or a pause on one of the scopes (checked in one query). It
// names the scope that stops it (KillScope for the kill switch). Unlike
// Killed, a read error is returned, not read as "running": the caller
// decides, and work a user paused should not start on a database blip.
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

// Paused lists the pauses whose scope starts with prefix ("" for all), for
// an operator's view or a user's own list ("user:<address>").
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
