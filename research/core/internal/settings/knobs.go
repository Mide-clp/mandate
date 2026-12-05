package settings

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// KnobView is one knob with its value for the page.
type KnobView struct {
	knobs.Knob
	Value     any     `json:"value"`
	IsDefault bool    `json:"is_default"`
	UpdatedAt *string `json:"updated_at"`
}

// SectionView groups knobs as the page shows them.
type SectionView struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Knobs []KnobView `json:"knobs"`
}

// Knobs returns every knob grouped by section, with its value in force.
func Knobs(ctx context.Context, pool *pgxpool.Pool) ([]SectionView, error) {
	stored := map[string]json.RawMessage{}
	updated := map[string]string{}
	rows, err := pool.Query(ctx, `select key, value, to_char(updated_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') from settings`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k, at string
		var v []byte
		if err := rows.Scan(&k, &v, &at); err != nil {
			rows.Close()
			return nil, err
		}
		stored[k], updated[k] = v, at
	}
	rows.Close()
	out := []SectionView{}
	for _, s := range knobs.Sections {
		sec := SectionView{ID: s.Value, Title: s.Label, Knobs: []KnobView{}}
		for i := range knobs.Registry {
			k := &knobs.Registry[i]
			if k.Section != s.Value {
				continue
			}
			kv := KnobView{Knob: *k, Value: k.Default, IsDefault: true}
			if raw, ok := stored[k.Key]; ok && string(raw) != "null" {
				if v, err := knobs.Validate(k, raw); err == nil {
					kv.Value, kv.IsDefault = v, false
					at := updated[k.Key]
					kv.UpdatedAt = &at
				}
			}
			sec.Knobs = append(sec.Knobs, kv)
		}
		out = append(out, sec)
	}
	return out, nil
}

// PutKnob validates and stores one knob. A null value removes the row, so
// the knob reads its default again.
func PutKnob(ctx context.Context, pool *pgxpool.Pool, key string, raw json.RawMessage, c Change) (int64, any, error) {
	k, ok := knobs.Find(key)
	if !ok {
		return 0, nil, refuse("there is no setting called " + key)
	}
	var norm any
	clear := len(raw) == 0 || string(raw) == "null"
	if clear {
		norm = k.Default
	} else {
		v, err := knobs.Validate(k, raw)
		if err != nil {
			return 0, nil, refuse(err.Error())
		}
		norm = v
	}
	var id int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var oldRaw []byte
		err := tx.QueryRow(ctx, `select value from settings where key = $1 for update`, key).Scan(&oldRaw)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var old any
		if len(oldRaw) > 0 {
			old = json.RawMessage(oldRaw)
		}
		if clear {
			if _, err := tx.Exec(ctx, `delete from settings where key = $1`, key); err != nil {
				return err
			}
			id, err = audit(ctx, tx, AreaKnob, key, old, nil, c)
			return err
		}
		b, _ := json.Marshal(norm)
		if _, err := tx.Exec(ctx, `insert into settings (key, value) values ($1, $2)
			on conflict (key) do update set value = excluded.value, updated_at = now()`, key, b); err != nil {
			return err
		}
		id, err = audit(ctx, tx, AreaKnob, key, old, json.RawMessage(b), c)
		return err
	})
	return id, norm, err
}

func labelFor(area, key string) string {
	switch area {
	case AreaKnob:
		if k, ok := knobs.Find(key); ok {
			return k.Label
		}
	case AreaBudgets:
		return "Budgets"
	case AreaProvider:
		return providerLabel(key) + " settings"
	case AreaPolicy:
		return "Which AI does each job"
	case AreaPrice:
		return "Price of " + key
	case AreaGate:
		return "Safety screen thresholds"
	case AreaPause:
		switch strings.TrimPrefix(key, "pause_") {
		case "all":
			return "Pause everything"
		case "screen":
			return "Pause Safety check"
		case "scout":
			return "Pause Scouting"
		case "research":
			return "Pause Deep research"
		case "verdict":
			return "Pause Verdict"
		case "portfolio":
			return "Pause Portfolio jobs"
		}
	case AreaStageBudget:
		switch strings.TrimPrefix(key, "budget_") {
		case "scout":
			return "Scouting daily budget"
		case "research":
			return "Deep research daily budget"
		case "portfolio":
			return "Portfolio jobs daily budget"
		case "themes":
			return "Themes daily budget"
		case "lead":
			return "Lead daily budget"
		case "asks":
			return "Asks daily budget"
		}
	case AreaTrading:
		if key == "trading_halt" {
			return "Halt trading"
		}
		return "Paper trading rules"
	}
	return key
}

func providerLabel(p string) string {
	switch p {
	case "anthropic":
		return "Anthropic"
	case "deepseek":
		return "DeepSeek"
	case "google":
		return "Google"
	}
	return p
}
