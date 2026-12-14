package notes

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/usercoins"
)

// The daily check: once each UTC day the conditions of every ready note in
// the check are read again and judged with State, the same rule as at
// writing. A note is in the check while its coin is still had (in a
// wallet's or a vault's latest read, or on someone's list) and, whoever
// has the coin, while its own call is running: for HorizonDays from its
// writing (InDailyCheck). A measure the daily collection already read today (the
// now-only ones: holders, top-10 share, creator share, the two
// authorities, pool money, fully diluted value) is taken from it, at no
// CoinGecko call; any other measure is read through the notes' own
// CoinGecko client while its daily allowance lasts. A condition that could
// not be read says why; nothing is carried over from an earlier day.

// CallsPerToken is what one token's full read costs (Reader.Read).
const CallsPerToken = 6

// NotReadToday is the reason a condition gives when the day's allowance
// ran out before its token was read.
const NotReadToday = "Not read today. Mandate reads it again at the next daily check."

const collectedFormula = "Read by Mandate's daily collection."

// DueCondition is a condition whose last reading is from an earlier day.
type DueCondition struct {
	ID     int64
	NoteID int64
	Token  Token
	Cond   Condition
	Unit   string
}

// InDailyCheck says whether a note on mint, written at written, is in the
// daily check at now: the coin is still had, or the note's call is still
// running. DueToday selects by the same rule.
func (d DB) InDailyCheck(ctx context.Context, mint string, written *time.Time, now time.Time) bool {
	if written != nil && GradedOn(*written).After(now) {
		return true
	}
	return usercoins.Has(ctx, d.Pool, mint)
}

// DueToday lists the conditions, with no reading since the start of day
// (UTC), of the ready notes in the daily check at now, by token.
func (d DB) DueToday(ctx context.Context, day, now time.Time) ([]DueCondition, error) {
	rows, err := d.Pool.Query(ctx, `select c.id, c.note_id, n.mint, n.symbol, n.name, n.coin_id, c.measure, c.op,
			c.limit_value::float8, coalesce(c.limit_text, ''), c.unit
		from mandate.analyst_condition c join mandate.analyst_note n on n.id = c.note_id
		where n.status = 'ready' and (n.mint in (`+usercoins.SQL+`) or n.written_at > $2)
			and coalesce((select max(r.read_at) from mandate.analyst_reading r where r.condition_id = c.id), '-infinity') < $1
		order by n.mint, c.note_id, c.n`, day, now.UTC().AddDate(0, 0, -HorizonDays))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DueCondition, error) {
		var c DueCondition
		err := r.Scan(&c.ID, &c.NoteID, &c.Token.Mint, &c.Token.Symbol, &c.Token.Name, &c.Token.CoinID,
			&c.Cond.Measure, &c.Cond.Op, &c.Cond.Limit, &c.Cond.LimitText, &c.Unit)
		return c, err
	})
}

// CollectedToday is the daily collection's readings of a token on day,
// one per measure (the token's own, not a single pool's).
func (d DB) CollectedToday(ctx context.Context, mint string, day time.Time) (map[string]Reading, error) {
	rows, err := d.Pool.Query(ctx, `select measure, value, text, unit, response_hash, json_path, fetched_at
		from mandate.collect_reading where day = $1 and network = 'solana' and address = $2 and pool = ''`, day, mint)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Reading{}
	for rows.Next() {
		var r Reading
		if err := rows.Scan(&r.Measure, &r.Value, &r.Text, &r.Unit, &r.ResponseHash, &r.JSONPath, &r.AsOf); err != nil {
			return nil, err
		}
		r.Formula = collectedFormula
		out[r.Measure] = r
	}
	return out, rows.Err()
}

// AddReading stores one condition's reading.
func (d DB) AddReading(ctx context.Context, conditionID int64, factID *int64, value *float64, text *string, state, why string, at time.Time) error {
	_, err := d.Pool.Exec(ctx, `insert into mandate.analyst_reading (condition_id, fact_id, value, text_value, state, why, read_at)
		values ($1,$2,$3,$4,$5,$6,$7)`, conditionID, factID, value, text, state, why, at)
	return err
}

// DailyResult counts one pass.
type DailyResult struct {
	Tokens, Conditions, FromCollection, Called, NotRead int
	States                                              map[string]int
}

func (r DailyResult) String() string {
	return fmt.Sprintf("%d conditions on %d tokens (%d from the daily collection, %d read from CoinGecko, %d not read); %d hold, %d close, %d broken, %d cannot be measured",
		r.Conditions, r.Tokens, r.FromCollection, r.Called, r.NotRead, r.States[Holds], r.States[Close], r.States[Broken], r.States[Unknown])
}

// DailyCheck reads every due condition once. callsLeft, when set, says how
// many of the notes' CoinGecko calls remain today; a token that needs a
// call is read only while a full read fits.
func (s *Service) DailyCheck(ctx context.Context, callsLeft func(context.Context) int) (DailyResult, error) {
	res := DailyResult{States: map[string]int{}}
	now := s.now()
	day := now.Truncate(24 * time.Hour)
	due, err := s.DB.DueToday(ctx, day, now)
	if err != nil {
		return res, err
	}
	labels := map[string]string{}
	for _, m := range s.Measures() {
		labels[m.ID] = m.Label
	}
	for i := 0; i < len(due); {
		j := i
		for j < len(due) && due[j].Token.Mint == due[i].Token.Mint {
			j++
		}
		group := due[i:j]
		i = j
		if err := ctx.Err(); err != nil {
			return res, err
		}
		res.Tokens++
		t := group[0].Token
		got, err := s.DB.CollectedToday(ctx, t.Mint, day)
		if err != nil {
			return res, err
		}
		need := false
		for _, c := range group {
			if _, ok := got[c.Cond.Measure]; !ok {
				need = true
			}
		}
		called := false
		if need && (callsLeft == nil || callsLeft(ctx) >= CallsPerToken) {
			if rs, err := s.Reader.Read(ctx, t); err == nil {
				called = true
				for _, r := range rs {
					if _, ok := got[r.Measure]; !ok {
						got[r.Measure] = r
					}
				}
			} else {
				log.Printf("notes: daily check: %s: %v", orStr(t.Symbol, ShortAddress(t.Mint)), err)
			}
		}
		for _, c := range group {
			res.Conditions++
			r, ok := got[c.Cond.Measure]
			var state, why string
			var fid *int64
			var rp *Reading
			switch {
			case ok:
				rr := r
				rp = &rr
				if r.Value == nil && r.Text == nil && r.Why == "" {
					rp.Why = "The number could not be found today."
				}
				f, err := s.DB.AddFact(ctx, t.Mint, dailyFact(t, rr, labels[c.Cond.Measure], now))
				if err != nil {
					return res, err
				}
				id := f.ID
				fid = &id
				if r.Formula == collectedFormula {
					res.FromCollection++
				} else {
					res.Called++
				}
				state, why = State(c.Cond, c.Unit, rp)
			case need && !called:
				res.NotRead++
				state, why = Unknown, NotReadToday
			default:
				state, why = State(c.Cond, c.Unit, nil)
			}
			res.States[state]++
			var v *float64
			var tx *string
			if rp != nil {
				v, tx = rp.Value, rp.Text
			}
			if err := s.DB.AddReading(ctx, c.ID, fid, v, tx, state, why, now); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// dailyFact is a reading kept as a fact, so the condition's number opens
// the CoinGecko answer it came from, like a note's own facts.
func dailyFact(t Token, r Reading, label string, now time.Time) Fact {
	f := Fact{Measure: r.Measure, Name: r.Measure, Label: strings.TrimSpace(orStr(t.Symbol, "Token") + " " + orStr(r.Label, label)),
		Value: r.Value, Text: r.Text, Unit: r.Unit, AsOf: r.AsOf, ResponseHash: r.ResponseHash, JSONPath: r.JSONPath,
		Formula: strings.TrimSpace(r.Formula + " " + r.Worked), Source: "coingecko"}
	if r.ResponseHash == "" {
		f.Source = "derived"
	}
	if f.AsOf.IsZero() {
		f.AsOf = now
	}
	switch {
	case r.Value != nil:
		f.Display = reading.Display(*r.Value, r.Unit)
	case r.Text != nil:
		f.Display = *r.Text
	default:
		f.Display = "not known"
		f.Formula = strings.TrimSpace("Could not be read: " + r.Why)
		f.Source = "derived"
	}
	return f
}
