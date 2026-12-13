package notes

import (
	"context"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/usercoins"
)

// Break is a condition of a coin's current note that broke: it was checked
// as holding (or close to its limit), and every check since then that
// found a number found it broken. BrokeAt is the first of those checks, so
// a condition that stays broken is one break, however many days it lasts.
// A condition that was already broken when the note was written is not a
// break: it never held.
type Break struct {
	ConditionID int64
	Mint        string
	Symbol      string
	Sentence    string
	Limit       string // the limit, as the page shows it
	Number      string // the number checked when it broke, as the page shows it
	BrokeAt     time.Time
}

// Breaks lists the conditions that are broken now after holding, on the
// newest ready note of each coin a person still has. A check that found no
// number says nothing either way and is skipped. It reads stored checks
// only: nothing is checked again and the note is left as written.
func (d DB) Breaks(ctx context.Context) ([]Break, error) {
	rows, err := d.Pool.Query(ctx, `with known as (
			select condition_id, state, read_at, id, value::float8 as value, text_value
			from mandate.analyst_reading where state <> 'unknown'
		), held as (
			select condition_id, max(read_at) as at from known where state <> 'broken' group by condition_id
		), broke as (
			select distinct on (k.condition_id) k.condition_id, k.read_at, k.value, k.text_value
			from known k join held h on h.condition_id = k.condition_id
			where k.state = 'broken' and k.read_at > h.at
			order by k.condition_id, k.read_at, k.id
		)
		select c.id, n.mint, n.symbol, c.sentence, c.limit_value::float8, coalesce(c.limit_text, ''), c.unit, b.read_at, b.value, b.text_value
		from broke b join mandate.analyst_condition c on c.id = b.condition_id join mandate.analyst_note n on n.id = c.note_id
		where n.status = 'ready' and n.mint in (`+usercoins.SQL+`)
			and n.id = (select x.id from mandate.analyst_note x where x.mint = n.mint and x.status = 'ready'
			            order by x.written_at desc, x.id desc limit 1)
		order by b.read_at, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Break{}
	for rows.Next() {
		var b Break
		var c Condition
		var unit string
		var value *float64
		var text *string
		if err := rows.Scan(&b.ConditionID, &b.Mint, &b.Symbol, &b.Sentence, &c.Limit, &c.LimitText, &unit, &b.BrokeAt, &value, &text); err != nil {
			return nil, err
		}
		b.Limit = LimitDisplay(c, unit)
		switch {
		case value != nil:
			b.Number = reading.Display(*value, unit)
		case text != nil:
			b.Number = *text
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
