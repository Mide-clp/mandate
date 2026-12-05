// Package settings is everything the operator can set from the Settings
// page: the model catalog and its daily refresh, prices, the versioned model
// policy and its resolution, each AI service's switch and caps, the budgets,
// every typed knob in package knobs, the gate thresholds, the trading
// policy, and the history of every change with one-click revert.
//
// Every write is validated here, on the server, with a refusal the page can
// print as it is, and lands in settings_audit with its old and new value.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Areas of settings_audit.
const (
	AreaKnob     = "knob"
	AreaBudgets  = "budgets"
	AreaProvider = "provider"
	AreaPolicy   = "policy"
	AreaPrice    = "price"
	AreaGate     = "gate"
	AreaTrading  = "trading"
	// AreaPause is a pause switch from Controls (package controls).
	AreaPause = "pause"
	// AreaStageBudget is a stage's daily budget from Controls (migration 0033).
	AreaStageBudget = "stage_budget"
)

// Refusal is a validation failure: the message is a plain sentence for the
// page, and the handler answers 422.
type Refusal struct{ Msg string }

func (r *Refusal) Error() string { return r.Msg }

func refuse(msg string) error { return &Refusal{Msg: msg} }

// IsRefusal reports whether err is a validation refusal.
func IsRefusal(err error) bool {
	var r *Refusal
	return errors.As(err, &r)
}

// Change is who made a write and why.
type Change struct {
	Actor        string
	Reason       string
	RevertedFrom *int64
}

func (c Change) actor() string {
	if c.Actor == "" {
		return "console"
	}
	return c.Actor
}

// audit writes one row and returns its id. old and new are marshalled as
// JSON; nil is stored as SQL null.
func audit(ctx context.Context, tx pgx.Tx, area, key string, old, new any, c Change) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `insert into settings_audit (area, key, old_value, new_value, actor, reason, reverted_from)
		values ($1, $2, $3, $4, $5, nullif($6, ''), $7) returning id`,
		area, key, jsonOrNil(old), jsonOrNil(new), c.actor(), c.Reason, c.RevertedFrom).Scan(&id)
	return id, err
}

func jsonOrNil(v any) []byte {
	if v == nil {
		return nil
	}
	if raw, ok := v.(json.RawMessage); ok {
		if len(raw) == 0 {
			return nil
		}
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return nil
	}
	return b
}

// AuditRow is one history entry.
type AuditRow struct {
	ID           int64           `json:"id"`
	Area         string          `json:"area"`
	Key          string          `json:"key"`
	Label        string          `json:"label"`
	OldValue     json.RawMessage `json:"old_value"`
	NewValue     json.RawMessage `json:"new_value"`
	Actor        string          `json:"actor"`
	Reason       *string         `json:"reason"`
	RevertedFrom *int64          `json:"reverted_from"`
	RevertedBy   *int64          `json:"reverted_by"`
	At           time.Time       `json:"at"`
	CanRevert    bool            `json:"can_revert"`
}

// History lists changes newest first; area filters when set; before pages.
func History(ctx context.Context, pool *pgxpool.Pool, area string, before int64, limit int) ([]AuditRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := pool.Query(ctx, `select a.id, a.area, a.key, a.old_value, a.new_value, a.actor, a.reason, a.reverted_from,
			(select max(b.id) from settings_audit b where b.reverted_from = a.id), a.created_at
		from settings_audit a where ($1 = '' or a.area = $1) and ($2 = 0 or a.id < $2)
		order by a.id desc limit $3`, area, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditRow{}
	for rows.Next() {
		var r AuditRow
		var oldV, newV []byte
		if err := rows.Scan(&r.ID, &r.Area, &r.Key, &oldV, &newV, &r.Actor, &r.Reason, &r.RevertedFrom, &r.RevertedBy, &r.At); err != nil {
			return nil, err
		}
		r.OldValue, r.NewValue = rawOrNull(oldV), rawOrNull(newV)
		r.Label = labelFor(r.Area, r.Key)
		r.CanRevert = revertable(r)
		out = append(out, r)
	}
	return out, rows.Err()
}

func rawOrNull(b []byte) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return b
}

// AuditPause records a pause switch change (package controls) in the same
// history as every other setting. Pauses are changed from Controls, never
// reverted from the history.
func AuditPause(ctx context.Context, tx pgx.Tx, key string, old, new any, c Change) error {
	_, err := audit(ctx, tx, AreaPause, key, old, new, c)
	return err
}

// AuditStageBudget records a stage's daily budget change (package controls,
// migration 0033) in the same history. Like a pause it is changed from
// Controls, where the meter and the daily cap sit beside it.
func AuditStageBudget(ctx context.Context, tx pgx.Tx, key string, old, new any, c Change) error {
	_, err := audit(ctx, tx, AreaStageBudget, key, old, new, c)
	return err
}

// revertable: a price's first version has nothing to go back to, and a
// pause is resumed from Controls, where it says what it will start; a
// stage's budget is set there too, beside its meter.
func revertable(r AuditRow) bool {
	if r.Area == AreaPause || r.Area == AreaStageBudget {
		return false
	}
	if r.Area == AreaPrice && string(r.OldValue) == "null" {
		return false
	}
	return true
}

// GetAudit reads one row.
func GetAudit(ctx context.Context, pool *pgxpool.Pool, id int64) (*AuditRow, error) {
	var r AuditRow
	var oldV, newV []byte
	err := pool.QueryRow(ctx, `select id, area, key, old_value, new_value, actor, reason, reverted_from, created_at
		from settings_audit where id = $1`, id).Scan(&r.ID, &r.Area, &r.Key, &oldV, &newV, &r.Actor, &r.Reason, &r.RevertedFrom, &r.At)
	if err != nil {
		return nil, err
	}
	r.OldValue, r.NewValue = rawOrNull(oldV), rawOrNull(newV)
	r.Label = labelFor(r.Area, r.Key)
	return &r, nil
}

// Refuse builds a refusal for callers outside the package.
func Refuse(msg string) error { return refuse(msg) }

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
