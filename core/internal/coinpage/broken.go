package coinpage

// A broken condition (HANDOFF S20, /coin/{id}/broken/{condition}): one of a
// note's conditions with its state now and when it changed, its last 8
// checks (each number opening its stored CoinGecko answer), the note it
// belongs to, the doubter's view (the note's case against, as written) and
// the note's number check as stored when it was written. It reads the
// notes' tables only; it never calls CoinGecko or the AI.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/internal/memo"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/reading"
)

// ChecksShown is how many daily checks the page draws.
const ChecksShown = 8

// Number check states.
const (
	CheckOK   = "ok"   // every number matched
	CheckMiss = "miss" // a number did not match: the note and the doubter are held back
	CheckNone = "none" // the note has no stored number check
)

// ErrNoCondition means the condition is not one of this coin's.
var ErrNoCondition = errors.New("no such condition on this coin")

// DayCheck is one check of the condition.
type DayCheck struct {
	At      time.Time `json:"at"`
	Day     string    `json:"day"` // "6 Dec"
	Value   *float64  `json:"value"`
	Text    *string   `json:"text,omitempty"`
	Display string    `json:"display"`
	State   string    `json:"state"`
	Words   string    `json:"state_words"`
	Why     string    `json:"why,omitempty"`
	FactID  *int64    `json:"fact_id"`
}

// NumberRow is one number of the note against CoinGecko's.
type NumberRow struct {
	Text    string `json:"text"`    // as the note says it
	Part    string `json:"part"`    // The case, The doubter, Condition 2
	Number  string `json:"number"`  // CoinGecko's number (or the limit's)
	Where   string `json:"where"`   // what it is
	From    string `json:"from"`    // CoinGecko API, 5 Dec 09:12 UTC; Worked out in code; Written in the note
	FactID  *int64 `json:"fact_id"` // opens its stored answer
	Matches bool   `json:"matches"`
}

// NumberCheck is the note's number check as stored when it was written.
type NumberCheck struct {
	State   string      `json:"state"`
	Checked int         `json:"checked"`
	Matched int         `json:"matched"`
	Words   string      `json:"words"` // "7 of 7 numbers match CoinGecko"
	Rows    []NumberRow `json:"rows"`
}

// BrokenNote is the note a condition belongs to.
type BrokenNote struct {
	ID               int64          `json:"id"`
	Call             *notes.CallOut `json:"call"`
	WrittenAt        *time.Time     `json:"written_at"`
	WrittenWords     string         `json:"written_words"`
	Case             string         `json:"case"`
	Doubter          string         `json:"doubter"`
	Fingerprint      string         `json:"fingerprint_state"`
	FingerprintWords string         `json:"fingerprint_words"`
	FingerprintAt    *time.Time     `json:"fingerprint_at"`
	Signature        string         `json:"fingerprint_signature,omitempty"`
	// Latest is false when Mandate has written a newer note on the coin.
	Latest bool `json:"latest"`
	// Others is how many other conditions the note has, still checked daily.
	Others int `json:"others"`
}

// ConditionPage is GET /api/coins/{q}/conditions/{id}.
type ConditionPage struct {
	Mint      string             `json:"mint"`
	Symbol    string             `json:"symbol"`
	Name      string             `json:"name"`
	ID        int64              `json:"id"`
	Condition notes.ConditionOut `json:"condition"`
	// ChangedAt is when the condition's state became what it is now.
	ChangedAt *time.Time `json:"changed_at"`
	// WasBroken is true when one of the last checks was broken but it is
	// not now.
	WasBroken   bool        `json:"was_broken"`
	Checks      []DayCheck  `json:"checks"` // oldest first, at most ChecksShown
	Note        BrokenNote  `json:"note"`
	NumberCheck NumberCheck `json:"number_check"`
	Sentence    string      `json:"sentence"`
	Sub         string      `json:"sub"`
	FactsBase   string      `json:"facts_base"`
}

// Condition builds the page of condition id on the coin q (a ticker or a
// mint).
func (s *Service) Condition(ctx context.Context, q string, id int64) (ConditionPage, error) {
	var p ConditionPage
	t, state, err := s.find(ctx, strings.TrimSpace(q))
	if err != nil {
		return p, err
	}
	if state != "" || t.Mint == "" {
		return p, ErrNoCondition
	}
	var noteID int64
	err = s.Pool.QueryRow(ctx, `select c.note_id from mandate.analyst_condition c join mandate.analyst_note n on n.id = c.note_id
		where c.id = $1 and n.mint = $2 and n.status = 'ready'`, id, t.Mint).Scan(&noteID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNoCondition
	}
	if err != nil {
		return p, err
	}
	n, err := s.Notes.DB.Note(ctx, noteID)
	if err != nil {
		return p, err
	}
	out, err := s.Notes.View(ctx, n)
	if err != nil {
		return p, err
	}
	if err := s.fillReads(ctx, out); err != nil {
		return p, err
	}
	views, err := s.Notes.DB.Conditions(ctx, noteID)
	if err != nil {
		return p, err
	}
	found := false
	for i, v := range views {
		if v.ID == id && i < len(out.Conditions) {
			p.Condition, p.ChangedAt, found = out.Conditions[i], v.Changed, true
		}
	}
	if !found {
		return p, ErrNoCondition
	}
	if l := &p.Condition.Limit; l.Value != nil {
		l.Display = reading.Value(*l.Value, p.Condition.Unit)
	}
	p.ID, p.Mint, p.Name = id, n.Token.Mint, n.Token.Name
	p.Symbol = strings.ToUpper(orStr(n.Token.Symbol, t.Symbol))
	p.FactsBase = "/api/coins/" + n.Token.Mint + "/"

	if p.Checks, err = s.checks(ctx, id); err != nil {
		return p, err
	}
	for _, c := range p.Checks {
		if c.State == notes.Broken && p.Condition.State != notes.Broken {
			p.WasBroken = true
		}
	}

	p.Note = BrokenNote{ID: n.ID, Call: out.Call, WrittenAt: n.WrittenAt, WrittenWords: out.WrittenWords, Case: out.Case,
		Doubter: out.CaseAgainst, Latest: true, Others: len(out.Conditions) - 1}
	var fp Page
	s.fingerprint(&fp, n)
	p.Note.Fingerprint, p.Note.FingerprintWords, p.Note.FingerprintAt, p.Note.Signature = fp.Fingerprint, fp.FingerprintWords, fp.FingerprintAt, fp.Signature
	if latest, err := s.Notes.DB.Latest(ctx, n.Token.Mint); err == nil && latest.ID != n.ID {
		p.Note.Latest = false
	}

	var raw []byte
	if err := s.Pool.QueryRow(ctx, `select number_check from mandate.analyst_note where id = $1`, n.ID).Scan(&raw); err != nil {
		return p, err
	}
	facts := map[int64]notes.Fact{}
	for _, f := range out.Facts {
		facts[f.ID] = f
	}
	p.NumberCheck = numberCheck(raw, facts, len(out.Conditions))
	if p.NumberCheck.State == CheckMiss {
		p.Note.Case, p.Note.Doubter = "", ""
	}
	p.Sentence, p.Sub = conditionSentence(p)
	return p, nil
}

// conditionIDs are a note's conditions' ids by their number.
func (s *Service) conditionIDs(ctx context.Context, noteID int64) (map[int]int64, error) {
	rows, err := s.Pool.Query(ctx, `select n, id from mandate.analyst_condition where note_id = $1`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int64{}
	for rows.Next() {
		var n int
		var id int64
		if err := rows.Scan(&n, &id); err != nil {
			return nil, err
		}
		out[n] = id
	}
	return out, rows.Err()
}

// fillReads gives each condition's last check its number. The note's view
// knows only the note's own facts, so a daily check's number (a fact of its
// own) would print "not known".
func (s *Service) fillReads(ctx context.Context, n *notes.NoteOut) error {
	var ids []int64
	for _, c := range n.Conditions {
		if c.LastRead.FactID != nil && c.LastRead.Display == "not known" {
			ids = append(ids, *c.LastRead.FactID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	facts, err := s.Notes.DB.Facts(ctx, ids)
	if err != nil {
		return err
	}
	for i := range n.Conditions {
		r := &n.Conditions[i].LastRead
		if r.FactID == nil {
			continue
		}
		if f, ok := facts[*r.FactID]; ok && f.Display != "" {
			r.Display = f.Display
		}
	}
	return nil
}

// checks are the condition's last ChecksShown checks, oldest first.
func (s *Service) checks(ctx context.Context, id int64) ([]DayCheck, error) {
	rows, err := s.Pool.Query(ctx, `select r.read_at, r.value::float8, r.text_value, r.state, r.why, r.fact_id, coalesce(f.display, ''), c.unit
		from mandate.analyst_reading r join mandate.analyst_condition c on c.id = r.condition_id
		left join mandate.analyst_fact f on f.id = r.fact_id
		where r.condition_id = $1 order by r.read_at desc, r.id desc limit $2`, id, ChecksShown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCheck{}
	for rows.Next() {
		var c DayCheck
		var shown, unit string
		if err := rows.Scan(&c.At, &c.Value, &c.Text, &c.State, &c.Why, &c.FactID, &shown, &unit); err != nil {
			return nil, err
		}
		c.At = c.At.UTC()
		c.Day = c.At.Format("2 Jan")
		c.Words = notes.StateWords(c.State)
		switch {
		case c.Value != nil:
			c.Display = orStr(shown, display(*c.Value, unit))
		case c.Text != nil:
			c.Display = *c.Text
		default:
			c.Display = "Could not check"
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// oldest first; two checks on one day are told apart by their time
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	seen := map[string]int{}
	for _, c := range out {
		seen[c.Day]++
	}
	for i := range out {
		if seen[out[i].Day] > 1 {
			out[i].Day += ", " + out[i].At.Format("15:04")
		}
	}
	return out, nil
}

// numberCheck turns the note's stored number check into rows: each number
// in the note against the CoinGecko number it matched.
func numberCheck(raw []byte, facts map[int64]notes.Fact, conds int) NumberCheck {
	nc := NumberCheck{State: CheckNone, Rows: []NumberRow{}}
	var c memo.Check
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &c) != nil {
		return nc
	}
	for _, x := range c.Numbers {
		r := NumberRow{Text: x.Text, Part: partName(x.Paragraph, conds), Matches: x.Matches}
		switch f, ok := facts[x.FactID]; {
		case !x.Matches:
			r.Number, r.Where, r.From = "No match", "Mandate found no CoinGecko number like it", ""
		case x.FactID == 0:
			r.Number, r.Where, r.From = x.Text, "A limit in the note", "Written in the note"
		case ok:
			id := f.ID
			r.FactID = &id
			r.Number, r.Where = f.Display, capFirst(f.Label)
			r.From = "CoinGecko API, " + f.AsOf.UTC().Format("2 Jan 15:04") + " UTC"
			if f.Source != "coingecko" || f.ResponseHash == "" {
				r.From = "Worked out in code"
			}
		default:
			r.Number, r.Where, r.From = "", "A number the note cites", ""
		}
		nc.Rows = append(nc.Rows, r)
		if x.Matches {
			nc.Matched++
		}
	}
	// A check from before numbers were kept one by one still says how many.
	nc.Checked = max(c.Checked, len(c.Numbers))
	if len(c.Numbers) == 0 {
		nc.Matched = c.Checked - len(c.Unsourced)
		for _, u := range c.Unsourced {
			nc.Rows = append(nc.Rows, NumberRow{Text: u.Text, Part: partName(u.Paragraph, conds), Number: "No match",
				Where: "Mandate found no CoinGecko number like it"})
		}
	}
	nc.State = CheckOK
	if !c.OK || nc.Matched < nc.Checked {
		nc.State = CheckMiss
	}
	switch {
	case nc.Checked == 1:
		nc.Words = fmt.Sprintf("%d of 1 number matches CoinGecko", nc.Matched)
	default:
		nc.Words = fmt.Sprintf("%d of %d numbers match CoinGecko", nc.Matched, nc.Checked)
	}
	if nc.Checked == 0 {
		nc.Words = "The note has no numbers to check"
	}
	return nc
}

// partName names a paragraph of the note as the number check reads it:
// 1 the case, 2 the case against (the doubter), then each condition's why.
func partName(p, conds int) string {
	switch {
	case p == 1:
		return "The case"
	case p == 2:
		return "The doubter"
	case p >= 3 && p < 3+conds:
		return fmt.Sprintf("Condition %d", p-2)
	}
	return "The note"
}

// conditionSentence opens the page: a break is stated plainly, with both
// numbers; a condition that is not broken says its state, no alarm.
func conditionSentence(p ConditionPage) (string, string) {
	who := orStr(p.Symbol, notes.ShortAddress(p.Mint))
	c := p.Condition
	said := lowerFirst(strings.TrimSuffix(c.Sentence, "."))
	at := c.LastRead.Display
	when := "the last check"
	if c.LastRead.At != nil {
		when = "the daily check on " + c.LastRead.At.UTC().Format("2 Jan 2006")
	}
	numbers := fmt.Sprintf("It was at %s at %s, and the limit is %s.", at, when, c.Limit.Display)
	switch c.State {
	case notes.Broken:
		if p.NumberCheck.State == CheckMiss {
			return fmt.Sprintf("A condition on %s broke. Mandate is holding back its note about it.", who),
				fmt.Sprintf("One number in the note did not match CoinGecko. The break itself comes from CoinGecko's numbers: %s", lowerFirst(numbers))
		}
		return fmt.Sprintf("A condition on %s broke: %s.", who, said), numbers + " Mandate only ever prepares; you sign in your own wallet."
	case notes.Close:
		return fmt.Sprintf("A condition on %s is close to its limit: %s.", who, said),
			numbers + " Close means within a tenth of its limit. It has not broken."
	case notes.Holds:
		sub := numbers + " It has not broken."
		if p.WasBroken {
			sub = numbers + " It went past its limit at an earlier check and is back within it."
		}
		return fmt.Sprintf("A condition on %s is within its limit: %s.", who, said), sub
	}
	sub := "Mandate checks it again at the next daily check."
	if c.StateWhy != "" {
		sub = strings.TrimSuffix(c.StateWhy, ".") + ". " + sub
	}
	return fmt.Sprintf("Mandate could not check a condition on %s at the last check: %s.", who, said), sub
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
