package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/thesis"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

// thesisRow is what the thesis store adds to a note it wrote.
type thesisRow struct {
	id       int64
	headline string
	packAt   *time.Time
	missing  []struct{ Field, Reason string }
	news     []News
	byCond   map[int64]thesis.Predicate
	soft     []thesis.Predicate
	checks   map[string][]traceRow
}

type traceRow struct {
	at time.Time
	t  struct {
		State     string   `json:"state"`
		TripCount int      `json:"trip_count"`
		Value     *float64 `json:"value"`
		Reason    string   `json:"reason"`
		Error     string   `json:"error"`
		Judge     struct {
			Citations []string `json:"citations"`
			Reason    string   `json:"reason"`
		} `json:"judge"`
	}
}

// spec is the part of a stored condition the page reads.
type spec struct {
	Op            string   `json:"op"`
	Threshold     *float64 `json:"threshold"`
	Unit          string   `json:"unit"`
	BreachMeans   string   `json:"breach_means"`
	ValueAtFreeze *float64 `json:"value_at_freeze"`
	Persistence   struct {
		Checks int `json:"consecutive_checks"`
	} `json:"persistence"`
	ConfirmSources int `json:"confirm_sources"`
}

// thesisOf loads the thesis that wrote a note, or nil.
func (s *Service) thesisOf(ctx context.Context, noteID int64) (*thesisRow, error) {
	var th thesisRow
	var mint, factHash string
	var sources []byte
	err := s.Pool.QueryRow(ctx, `select id, mint, headline, fact_hash, sources from mandate.thesis where note_id = $1 order by version desc limit 1`, noteID).
		Scan(&th.id, &mint, &th.headline, &factHash, &sources)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var src []map[string]any
	_ = json.Unmarshal(sources, &src)
	th.news = []News{}
	for _, x := range src {
		n := News{Title: str(x["title"]), URL: str(x["url"]), Publisher: first(str(x["publisher"]), str(x["source"])), Published: first(str(x["published"]), str(x["published_at"]), str(x["date"]))}
		if n.Title != "" && strings.HasPrefix(n.URL, "http") {
			th.news = append(th.news, n)
		}
	}
	// The pack the thesis was written from, when it is still the stored one.
	var at time.Time
	var missing []byte
	if err := s.Pool.QueryRow(ctx, `select built_at, coalesce(fact_pack->'missing', '[]') from mandate.subject_facts where mint = $1 and fact_hash = $2 and $2 <> ''`,
		mint, factHash).Scan(&at, &missing); err == nil {
		t := at.UTC()
		th.packAt = &t
		var ms []struct {
			Field  string `json:"field"`
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(missing, &ms)
		for _, m := range ms {
			th.missing = append(th.missing, struct{ Field, Reason string }{m.Field, m.Reason})
		}
	}
	preds, err := thesis.DB{Pool: s.Pool}.Predicates(ctx, th.id)
	if err != nil {
		return nil, err
	}
	th.byCond = map[int64]thesis.Predicate{}
	for _, p := range preds {
		switch {
		case p.ConditionID != nil:
			th.byCond[*p.ConditionID] = p
		case p.Kind == "soft":
			th.soft = append(th.soft, p)
		}
	}
	rows, err := s.Pool.Query(ctx, `select coalesce(predicate_id, ''), detail, created_at from mandate.thesis_event where thesis_id = $1 and kind = 'check' order by created_at, id`, th.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	th.checks = map[string][]traceRow{}
	for rows.Next() {
		var pid string
		var detail []byte
		var tr traceRow
		if err := rows.Scan(&pid, &detail, &tr.at); err != nil {
			return nil, err
		}
		tr.at = tr.at.UTC()
		_ = json.Unmarshal(detail, &tr.t)
		th.checks[pid] = append(th.checks[pid], tr)
	}
	return &th, rows.Err()
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func first(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// Weight is a condition's weight in words.
func Weight(severity string) string {
	switch severity {
	case "fatal":
		return "The call depends on this"
	case "structural":
		return "Weakens the call"
	case "watch":
		return "Worth watching"
	}
	return ""
}

// limitText is a condition's limit as the page says it. An engine
// condition's comparison names when it trips; an earlier note's names when
// it holds.
func limitText(engine bool, op, display string) string {
	if display == "" {
		return ""
	}
	if engine {
		switch op {
		case "lt":
			return "at least " + display
		case "lte":
			return "over " + display
		case "gt":
			return "at most " + display
		case "gte":
			return "under " + display
		case "eq":
			return "not " + display
		case "pct_change_lt":
			return "no fall past " + strings.TrimPrefix(display, "-")
		case "pct_change_gt":
			return "no rise past " + display
		}
		return display
	}
	switch op {
	case "lt":
		return "under " + display
	case "lte":
		return "at most " + display
	case "gt":
		return "over " + display
	case "gte":
		return "at least " + display
	}
	return display
}

func stateOfThesis(s string) string {
	switch s {
	case "holding":
		return Holds
	case "tripping":
		return Out
	case "breached":
		return Broken
	}
	return Unknown
}

func stateOfReading(s string) string {
	switch s {
	case notes.Holds, notes.Close:
		return Holds
	case notes.Broken:
		return Broken
	}
	return Unknown
}

func show(v *float64, text *string, unit, measure string) string {
	switch {
	case text != nil && (measure == tokenmeasures.MintAuthority || measure == tokenmeasures.FreezeAuthority):
		return authorityWords(measure, *text)
	case text != nil && *text != "":
		return *text
	case v != nil:
		return reading.Value(*v, unit)
	}
	return "Not known"
}

// conditions reads a note's conditions with every check, from the thesis
// store when the engine wrote the note, else from the note's readings.
func (s *Service) conditions(ctx context.Context, n *notes.NoteOut, ids map[int]int64, th *thesisRow, byID map[int64]int) ([]Condition, error) {
	out := []Condition{}
	written := time.Time{}
	if n.WrittenAt != nil {
		written = n.WrittenAt.UTC()
	}
	for _, nc := range n.Conditions {
		cid := ids[nc.N]
		c := Condition{N: nc.N, ID: cid, Text: strings.TrimSpace(nc.Sentence), Kind: "counted", unit: nc.Unit, factIDs: nc.FactIDs, Limit: nc.Limit.Value,
			Checks: []Check{}, Sources: []string{}, Persistence: 1}
		for _, id := range append(append([]int64{}, nc.FactIDs...), ptrOr(nc.LastRead.FactID)...) {
			if num, ok := byID[id]; ok {
				x := num
				c.Fact = &x
				break
			}
		}
		if p, ok := th.pred(cid); ok {
			var sp spec
			_ = json.Unmarshal(p.Spec, &sp)
			c.Severity, c.BreachMeans, c.ValueAtFreeze = p.Severity, strings.TrimSpace(sp.BreachMeans), sp.ValueAtFreeze
			c.Persistence = max(sp.Persistence.Checks, 1)
			if sp.Persistence.Checks == 0 {
				c.Persistence = 3
			}
			c.LimitText = limitText(true, nc.Op, nc.Limit.Display)
			c.TripCount, c.FirstTripAt, c.BrokenAt = p.TripCount, utc(p.FirstTripAt), utc(p.BreachedAt)
			if c.ValueAtFreeze == nil {
				c.ValueAtFreeze = nc.LastRead.Value
			}
			for _, tr := range th.checks[p.PredicateID] {
				c.Checks = append(c.Checks, traceCheck(tr, nc.Unit, nc.Measure))
			}
		} else {
			c.BreachMeans = strings.TrimSpace(nc.Why)
			c.LimitText = limitText(false, nc.Op, nc.Limit.Display)
			if err := s.readings(ctx, &c, cid, written, nc.Measure); err != nil {
				return nil, err
			}
		}
		if c.ValueAtFreeze != nil {
			c.AtFreeze = reading.Value(*c.ValueAtFreeze, nc.Unit)
		}
		c.Weight = Weight(c.Severity)
		settle(&c)
		out = append(out, c)
	}
	if th != nil {
		for _, p := range th.soft {
			var sp spec
			_ = json.Unmarshal(p.Spec, &sp)
			c := Condition{N: len(out) + 1, Text: strings.TrimSpace(p.Claim), Kind: "event", Severity: p.Severity, Weight: Weight(p.Severity),
				BreachMeans: strings.TrimSpace(sp.BreachMeans), Persistence: max(sp.Persistence.Checks, 1), TripCount: p.TripCount,
				FirstTripAt: utc(p.FirstTripAt), BrokenAt: utc(p.BreachedAt), Checks: []Check{}, Sources: []string{}}
			for _, tr := range th.checks[p.PredicateID] {
				c.Checks = append(c.Checks, traceCheck(tr, "", ""))
				if len(tr.t.Judge.Citations) > 0 {
					c.Sources = tr.t.Judge.Citations
				}
			}
			settle(&c)
			out = append(out, c)
		}
	}
	return out, nil
}

func (th *thesisRow) pred(cid int64) (thesis.Predicate, bool) {
	if th == nil || cid == 0 {
		return thesis.Predicate{}, false
	}
	p, ok := th.byCond[cid]
	return p, ok
}

func ptrOr(p *int64) []int64 {
	if p == nil {
		return nil
	}
	return []int64{*p}
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	x := t.UTC()
	return &x
}

func traceCheck(tr traceRow, unit, measure string) Check {
	k := Check{At: tr.at, Value: tr.t.Value, State: stateOfThesis(tr.t.State)}
	if k.State == Out {
		k.Streak = tr.t.TripCount
	}
	switch {
	case k.State == Unknown:
		k.Display = "Not known"
		k.Reason = reasonWords(first(tr.t.Reason, tr.t.Error, tr.t.Judge.Reason))
		if tr.t.Judge.Reason == "" && first(tr.t.Reason, tr.t.Error) == "" {
			k.Reason = "The number was not available at the check."
		}
	case unit == "" && measure == "":
		k.Display = map[string]string{Holds: "Not found", Out: "Found", Broken: "Found"}[k.State]
	default:
		k.Display = show(tr.t.Value, nil, unit, measure)
	}
	return k
}

// readings loads an earlier note's condition readings: the one taken when
// the note was written, then each daily check.
func (s *Service) readings(ctx context.Context, c *Condition, cid int64, written time.Time, measure string) error {
	if cid == 0 {
		return nil
	}
	rows, err := s.Pool.Query(ctx, `select value::float8, text_value, state, why, read_at from mandate.analyst_reading where condition_id = $1 order by read_at, id`, cid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v *float64
		var text *string
		var state, why string
		var at time.Time
		if err := rows.Scan(&v, &text, &state, &why, &at); err != nil {
			return err
		}
		at = at.UTC()
		if !written.IsZero() && !at.After(written.Add(10*time.Minute)) {
			if v != nil {
				c.ValueAtFreeze = v
			}
			if text != nil && c.ValueAtFreeze == nil {
				c.AtFreeze = show(nil, text, c.unit, measure)
			}
			continue
		}
		k := Check{At: at, Value: v, State: stateOfReading(state), Display: show(v, text, c.unit, measure)}
		if k.State == Unknown {
			k.Display, k.Reason = "Not known", reasonWords(why)
		}
		c.Checks = append(c.Checks, k)
	}
	return rows.Err()
}

// settle works out a condition's state from its checks: a broken condition
// stays broken; outside its limit carries its streak; the time of the last
// change of state.
func settle(c *Condition) {
	prev := Holds
	c.State = Holds
	for i := range c.Checks {
		k := &c.Checks[i]
		if prev == Broken {
			k.State = Broken
		}
		if k.State == Broken && c.BrokenAt == nil {
			t := k.At
			c.BrokenAt = &t
		}
		if k.State != prev {
			t := k.At
			c.ChangedAt = &t
		}
		prev = k.State
	}
	if n := len(c.Checks); n > 0 {
		last := c.Checks[n-1]
		c.State, c.Streak = last.State, last.Streak
		c.Now = last.Display
		for i := n - 1; i >= 0; i-- {
			if c.Checks[i].State != Unknown {
				c.Now = c.Checks[i].Display
				break
			}
		}
	} else {
		c.Now = c.AtFreeze
	}
	if c.BrokenAt != nil {
		c.State = Broken
	}
	if c.State == Out && c.Streak == 0 {
		c.Streak = 1
	}
}

// Say is one change of state in plain words.
func Say(c Condition, k Check, from string, again bool) Event {
	t := strings.TrimSuffix(strings.TrimSpace(c.Text), ".")
	e := Event{At: k.At, Condition: c.N, From: from, To: k.State, State: k.State}
	lim := c.LimitText
	switch k.State {
	case Broken:
		e.Head = "A condition broke"
		switch {
		case c.Kind == "event":
			e.Text = fmt.Sprintf("%s. Found on %d %s in a row.", t, c.Persistence, plural(c.Persistence, "check", "checks"))
		case c.Persistence > 1:
			e.Text = fmt.Sprintf("%s. It was %s on %d checks in a row, and the limit is %s.", t, k.Display, c.Persistence, lim)
		default:
			e.Text = fmt.Sprintf("%s. It was %s at the check, and the limit is %s.", t, k.Display, lim)
		}
	case Out:
		e.Head = "Outside its limit"
		if again {
			e.Head = "Still outside its limit"
		}
		if c.Kind == "event" {
			e.Text = fmt.Sprintf("%s. Found at this check. That is %d of %d checks in a row.", t, k.Streak, c.Persistence)
		} else {
			e.Text = fmt.Sprintf("%s. It was %s, and the limit is %s. That is %d of %d checks in a row.", t, k.Display, lim, k.Streak, c.Persistence)
		}
	case Unknown:
		e.Head = "Could not check"
		e.Text = fmt.Sprintf("%s. %s", t, first(k.Reason, "The number was not available at the check."))
	default:
		e.Head = "Back within its limit"
		if from == Unknown {
			e.Head = "Checked again"
		}
		if c.Kind == "event" {
			e.Text = t + ". Nothing found at this check."
		} else {
			e.Text = fmt.Sprintf("%s. It was %s.", t, k.Display)
		}
	}
	if lim == "" {
		e.Text = strings.ReplaceAll(e.Text, ", and the limit is ", "")
	}
	return e
}

// events lists every change of state across the conditions, newest first.
func events(conds []Condition) []Event {
	out := []Event{}
	for _, c := range conds {
		prev := Holds
		for _, k := range c.Checks {
			switch {
			case k.State != prev:
				out = append(out, Say(c, k, prev, false))
			case k.State == Out:
				out = append(out, Say(c, k, prev, true))
			}
			prev = k.State
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].Condition < out[j].Condition
	})
	return out
}

// changedOf is the coin's changes at its last daily check, when that check
// ran within the last 36 hours.
func changedOf(sym, mint string, evs []Event, last *time.Time, now time.Time) []Change {
	out := []Change{}
	if last == nil || last.Before(now.Add(-36*time.Hour)) {
		return out
	}
	day := last.Format("2006-01-02")
	for _, e := range evs {
		if e.At.Format("2006-01-02") != day {
			continue
		}
		out = append(out, Change{Coin: sym, CoinID: mint, State: e.State, Head: e.Head + ".", Text: e.Text, Condition: e.Condition,
			Href: fmt.Sprintf("/coin/%s/conditions/%d", mint, e.Condition), At: e.At})
	}
	sortChanges(out)
	return out
}
