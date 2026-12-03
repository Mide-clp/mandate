package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Team is one team.
type Team struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Multisig   string    `json:"multisig"`
	VaultIndex int       `json:"vault_index"`
	Status     string    `json:"status"`
	IsDemo     bool      `json:"is_demo"`
	CreatedBy  string    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}

const teamCols = `id, name, multisig, vault_index, status, is_demo, created_by, created_at`

func scanTeam(row pgx.Row) (Team, error) {
	var t Team
	err := row.Scan(&t.ID, &t.Name, &t.Multisig, &t.VaultIndex, &t.Status, &t.IsDemo, &t.CreatedBy, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CreateTeam registers a multisig as a team.
func (s *Store) CreateTeam(ctx context.Context, name, multisig string, vaultIndex int, by string, demo bool) (Team, error) {
	return scanTeam(s.Pool.QueryRow(ctx, `insert into mandate.team (name, multisig, vault_index, created_by, is_demo)
		values ($1, $2, $3, $4, $5) returning `+teamCols, name, multisig, vaultIndex, by, demo))
}

// Team returns a team by id.
func (s *Store) Team(ctx context.Context, id int64) (Team, error) {
	return scanTeam(s.Pool.QueryRow(ctx, `select `+teamCols+` from mandate.team where id = $1 and status <> 'deleted'`, id))
}

// TeamByMultisig returns the team that registered a multisig.
func (s *Store) TeamByMultisig(ctx context.Context, multisig string) (Team, error) {
	return scanTeam(s.Pool.QueryRow(ctx, `select `+teamCols+` from mandate.team where multisig = $1 and status <> 'deleted'`, multisig))
}

// ActiveTeams lists teams whose loops should run, oldest first.
func (s *Store) ActiveTeams(ctx context.Context) ([]Team, error) {
	rows, err := s.Pool.Query(ctx, `select `+teamCols+` from mandate.team where status = 'active' order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Team
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, err
		}
		if t.IsDemo && s.HideDemo != nil && s.HideDemo() {
			continue // the demo team rests while the app runs live
		}
		if s.IsFrozen(t.ID) {
			continue // the sample team keeps its story's clock
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TeamsForWallet lists the teams a wallet is a verified member of.
func (s *Store) TeamsForWallet(ctx context.Context, wallet string) ([]Team, error) {
	rows, err := s.Pool.Query(ctx, `select t.id, t.name, t.multisig, t.vault_index, t.status, t.is_demo, t.created_by, t.created_at
		from mandate.team t join mandate.team_member m on m.team_id = t.id where m.wallet = $1 and t.status <> 'deleted' order by t.id`, wallet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Team
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetMembers replaces a team's member list with what the chain says.
func (s *Store) SetMembers(ctx context.Context, teamID int64, members map[string][]string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from mandate.team_member where team_id = $1`, teamID); err != nil {
			return err
		}
		for w, p := range members {
			if p == nil {
				p = []string{}
			}
			if _, err := tx.Exec(ctx, `insert into mandate.team_member (team_id, wallet, permissions) values ($1, $2, $3)`, teamID, w, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// IsMember reports whether wallet is a member of the team.
func (s *Store) IsMember(ctx context.Context, teamID int64, wallet string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists (select 1 from mandate.team_member where team_id = $1 and wallet = $2)`, teamID, wallet).Scan(&ok)
	return ok, err
}

// DeleteTeam removes a team and everything it owns (PRODUCT-PRINCIPLES:
// a user can delete their data). Answers shared with other teams stay.
func (s *Store) DeleteTeam(ctx context.Context, teamID int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for _, t := range []string{"draft_clause", "policy_draft", "review_item", "review", "wake_mark", "eval_reply", "eval_run", "eval_case",
			"message", "message_state", "event", "ai_cost", "control_event", "decision", "grade", "proposal_event", "guard_result", "proposal",
			"plan", "attack", "claim", "tool_call", "session", "gate", "station_run"} {
			if _, err := tx.Exec(ctx, `delete from mandate.`+t+` where team_id = $1`, teamID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `delete from mandate.run where team_id = $1`, teamID); err != nil {
			return err
		}
		for _, t := range []string{"breach", "reading", "holding", `"check"`, "vault_snapshot", "line_event", "policy_line", "policy", "treasury", "fact"} {
			if _, err := tx.Exec(ctx, `delete from mandate.`+t+` where team_id = $1`, teamID); err != nil {
				return err
			}
		}
		for _, t := range []string{"agent_key", "team_member", "team_setting", "team_usage"} {
			if _, err := tx.Exec(ctx, `delete from mandate.`+t+` where team_id = $1`, teamID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `update mandate.team set status = 'deleted', deleted_at = now(), multisig = multisig || ':deleted:' || id where id = $1`, teamID)
		return err
	})
}

// Settings defaults for a team (F13, F25, F26).
var settingDefaults = map[string]any{
	"pause_watch":           false,
	"pause_investigate":     false,
	"pause_propose":         false,
	"kill_switch":           false,
	"approval":              map[string]any{"on": true, "usd": 1.50},
	"daily_ai_usd":          5.00,
	"max_proposals_per_day": 2,
	"max_proposal_usd":      50000.0, // station.DefaultMaxProposalUSD
	"expiry_hours":          72,      // filing.DefaultExpiryHours
	"trading_account":       "",      // filing.SettingTradingAccount; "" until a member sets it
	"live_move_pct":         8.0,     // live.DefaultMovePct: a move this large starts a check (F18); 0 is off
}

// Setting reads one of a team's settings into out, using the default when unset.
func (s *Store) Setting(ctx context.Context, teamID int64, key string, out any) (by string, at *time.Time, err error) {
	var raw []byte
	var t time.Time
	err = s.Pool.QueryRow(ctx, `select value, updated_by, updated_at from mandate.team_setting where team_id = $1 and key = $2`, teamID, key).Scan(&raw, &by, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		d, ok := settingDefaults[key]
		if !ok {
			return "", nil, ErrNotFound
		}
		raw, _ = json.Marshal(d)
		return "", nil, json.Unmarshal(raw, out)
	}
	if err != nil {
		return "", nil, err
	}
	return by, &t, json.Unmarshal(raw, out)
}

// Bool reads a boolean setting; a read error is treated as the safe value
// for pauses and the kill switch (true: stopped).
func (s *Store) Bool(ctx context.Context, teamID int64, key string) bool {
	var v bool
	if _, _, err := s.Setting(ctx, teamID, key, &v); err != nil {
		return true
	}
	return v
}

// SetSetting writes a team setting and records who set it.
func (s *Store) SetSetting(ctx context.Context, teamID int64, key string, value any, by string) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into mandate.team_setting (team_id, key, value, updated_by, updated_at) values ($1, $2, $3, $4, now())
			on conflict (team_id, key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`,
			teamID, key, raw, by); err != nil {
			return err
		}
		part := map[string]string{"pause_watch": "watch", "pause_investigate": "investigate", "pause_propose": "propose",
			"kill_switch": "everything", "approval": "approval"}[key]
		if part != "" {
			_, err := tx.Exec(ctx, `insert into mandate.control_event (team_id, part, value, by) values ($1, $2, $3, $4)`, teamID, part, string(raw), by)
			return err
		}
		return nil
	})
}

// ServicePaused reads a service-wide pause (admin): public.settings rows
// kill_switch, pause_watch, pause_investigate, pause_propose.
func (s *Store) ServicePaused(ctx context.Context, key string) bool {
	var on bool
	err := s.Pool.QueryRow(ctx, `select coalesce((select value = 'true'::jsonb from public.settings where key = $1), false)`, key).Scan(&on)
	if err != nil {
		return true
	}
	return on
}

// Halted says whether a part is stopped for a team: the service kill
// switch, the team's own Stop everything, or the part's pause (here or
// service-wide). part is watch, investigate or propose.
func (s *Store) Halted(ctx context.Context, teamID int64, part string) (bool, string) {
	switch {
	case s.ServicePaused(ctx, "kill_switch"):
		return true, "The service operator has stopped everything."
	case s.Bool(ctx, teamID, "kill_switch"):
		return true, "Everything is stopped."
	case s.ServicePaused(ctx, "pause_"+part):
		return true, "The service operator has paused " + strings.ToLower(partWord(part)) + " for every team."
	case s.Bool(ctx, teamID, "pause_"+part):
		return true, partWord(part) + " is paused."
	}
	return false, ""
}

func partWord(p string) string {
	switch p {
	case "watch":
		return "Checks"
	case "investigate":
		return "Looking into problems"
	case "propose":
		return "Proposing fixes"
	}
	return p
}

// Emit appends an event to the team's live stream and returns its id. Its
// time is now; EmitAt gives the time the thing happened.
func (s *Store) Emit(ctx context.Context, teamID int64, kind, ref, sentence string) (int64, error) {
	return s.EmitAt(ctx, teamID, kind, ref, sentence, time.Time{})
}

// EmitAt appends an event that happened at a given time (a check's reading
// time), so a timeline replayed or written late shows when the thing
// happened, not when the row was written. A zero time is now.
func (s *Store) EmitAt(ctx context.Context, teamID int64, kind, ref, sentence string, at time.Time) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		id, err = insertEvent(ctx, tx, teamID, kind, ref, sentence, at)
		return err
	})
	return id, err
}

// insertEvent writes one event inside tx. Writers take turns under a
// transaction-scoped advisory lock so event ids commit in the order they are
// handed out: a stream reader whose cursor is at id N never later finds a
// committed event below N (the platform's stream.PGStore does the same since
// v0.7). The two-int lock form keeps clear of the migration runner's lock
// and of the platform's stream lock. A zero at is now.
func insertEvent(ctx context.Context, tx pgx.Tx, teamID int64, kind, ref, sentence string, at time.Time) (int64, error) {
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('mandate.event'), 0)`); err != nil {
		return 0, err
	}
	var when *time.Time
	if !at.IsZero() {
		when = &at
	}
	var id int64
	err := tx.QueryRow(ctx, `insert into mandate.event (team_id, kind, ref, sentence, at) values ($1, $2, $3, $4, coalesce($5, now())) returning id`,
		nz(teamID), kind, ref, sentence, when).Scan(&id)
	return id, err
}

// AddUsage counts a team's use of a shared key for today.
func (s *Store) AddUsage(ctx context.Context, teamID int64, cgCalls int, aiUSD float64, rpcCalls int) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.team_usage (team_id, day, cg_calls, ai_usd, rpc_calls) values ($1, current_date, $2, $3, $4)
		on conflict (team_id, day) do update set cg_calls = team_usage.cg_calls + excluded.cg_calls,
		ai_usd = team_usage.ai_usd + excluded.ai_usd, rpc_calls = team_usage.rpc_calls + excluded.rpc_calls`, teamID, cgCalls, aiUSD, rpcCalls)
	return err
}

// Usage is a team's use today.
func (s *Store) Usage(ctx context.Context, teamID int64) (cgCalls int, aiUSD float64, err error) {
	err = s.Pool.QueryRow(ctx, `select coalesce(sum(cg_calls),0), coalesce(sum(ai_usd),0)::float8 from mandate.team_usage where team_id = $1 and day = current_date`, teamID).Scan(&cgCalls, &aiUSD)
	return
}
