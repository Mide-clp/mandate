// Package record grades whether a memo's advice held up (F29): 7 and 30
// days after a memo, code reads the clause again and the token's price, and
// grades the advice. No AI is used. A missing price or reading is retried
// the next day, never guessed.
//
// Ported from the harness's core/internal/retro/grade.go (commit 6053522e,
// pick H35): Series, Set, At (the value nearest a day within a tolerance of
// 2 days, preferring the exact day, then later days, then earlier ones),
// nearestTolerance and ErrNoPrices. Changes: Compute's return against a
// benchmark, volatility, direction and Brier scores are replaced by two
// plain results: the clause's reading on the grading day (inside its limit
// or not) and the token's change since the memo. The loop and store stay
// with the caller.
package record

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Tolerance is how many days either side of a day a value may come from.
const Tolerance = 2

// Horizons are the grading horizons in days.
var Horizons = []int{7, 30}

// ErrNoPrices means the token has no price near the memo's day or the
// grading day; the grade is retried the next day.
var ErrNoPrices = errors.New("record: no price near the memo or the grading day")

// ErrNoReading means the clause has no reading near the grading day.
var ErrNoReading = errors.New("record: no clause reading near the grading day")

// Series is a daily value keyed by UTC midnight.
type Series map[time.Time]float64

func dayOf(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// Set records a value for the day.
func (s Series) Set(day time.Time, v float64) { s[dayOf(day)] = v }

// At returns the value for the day, or the nearest within tolerance days,
// preferring the exact day, then later days, then earlier ones.
func (s Series) At(day time.Time, tolerance int) (float64, bool) {
	day = dayOf(day)
	if v, ok := s[day]; ok {
		return v, true
	}
	for d := 1; d <= tolerance; d++ {
		if v, ok := s[day.AddDate(0, 0, d)]; ok {
			return v, true
		}
		if v, ok := s[day.AddDate(0, 0, -d)]; ok {
			return v, true
		}
	}
	return 0, false
}

// Days lists the series' days, oldest first.
func (s Series) Days() []time.Time {
	out := make([]time.Time, 0, len(s))
	for d := range s {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// Memo is the part of a memo the grade reads.
type Memo struct {
	RunID     int64
	Line      int // the rule's position in the policy
	Metric    string
	Op        string
	Threshold float64
	Unit      string
	Symbol    string
	WrittenAt time.Time
}

// Inputs are the series the grader gathered.
type Inputs struct {
	Prices   Series // the token's daily closes
	Readings Series // the clause's daily readings
}

// Grade statuses, as stored in grade.status.
const (
	Due     = "due"
	Graded  = "graded"
	NoPrice = "no_price"
)

// Grade is one grade row.
type Grade struct {
	RunID          int64     `json:"run_id"`
	HorizonDays    int       `json:"horizon_days"`
	DueOn          time.Time `json:"due_on"`
	Status         string    `json:"status"`
	ReadingThen    *float64  `json:"reading_then"`
	InsideLimit    *bool     `json:"inside_limit"`
	TokenChangePct *float64  `json:"token_change_pct"`
	Sentence       string    `json:"sentence"`
}

// DueOn is the grading day for a horizon.
func DueOn(written time.Time, horizon int) time.Time { return dayOf(written).AddDate(0, 0, horizon) }

// Compute grades one memo at one horizon. Before the due day it returns a
// Due grade and no error. ErrNoPrices or ErrNoReading means retry tomorrow;
// the returned grade then carries status no_price and a sentence.
func Compute(m Memo, horizon int, in Inputs, now time.Time) (Grade, error) {
	due := DueOn(m.WrittenAt, horizon)
	g := Grade{RunID: m.RunID, HorizonDays: horizon, DueOn: due}
	if dayOf(now).Before(due) {
		g.Status = Due
		g.Sentence = fmt.Sprintf("The %d-day grade is due on %s.", horizon, reading.Day(due))
		return g, nil
	}
	start := dayOf(m.WrittenAt)
	p0, ok0 := in.Prices.At(start, Tolerance)
	p1, ok1 := in.Prices.At(due, Tolerance)
	if !ok0 || !ok1 || p0 <= 0 {
		g.Status = NoPrice
		g.Sentence = fmt.Sprintf("The %d-day grade could not be made: there is no price for %s near %s. It is tried again tomorrow.", horizon, m.Symbol, reading.Day(due))
		return g, ErrNoPrices
	}
	r, okR := in.Readings.At(due, Tolerance)
	if !okR {
		g.Status = NoPrice
		g.Sentence = fmt.Sprintf("The %d-day grade could not be made: Mandate could not check %s near %s. It tries again the next day.", horizon, reading.Quoted(m.Metric), reading.Day(due))
		return g, ErrNoReading
	}
	inside, _ := reading.Holds(m.Op, r, m.Threshold)
	change := (p1 - p0) / p0 * 100
	g.Status, g.ReadingThen, g.InsideLimit, g.TokenChangePct = Graded, &r, &inside, &change
	unit := m.Unit
	if unit == "" {
		unit = reading.MetricUnit(m.Metric, "")
	}
	where := "back inside its limit"
	if !inside {
		where = "still outside its limit"
	}
	dir := "rose"
	if change < 0 {
		dir = "fell"
	}
	g.Sentence = fmt.Sprintf("After %d days %s read %s, %s, and %s %s %s since the agent's note.",
		horizon, reading.Quoted(m.Metric), reading.Value(r, unit), where, m.Symbol, dir, reading.Value(abs(change), "percent"))
	return g, nil
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// Counts summarises grades with their sample size: graded, held up (inside
// the limit) and due.
type Counts struct {
	Graded int `json:"graded"`
	HeldUp int `json:"held_up"`
	Due    int `json:"due"`
}

// Count tallies grades.
func Count(gs []Grade) Counts {
	var c Counts
	for _, g := range gs {
		switch g.Status {
		case Graded:
			c.Graded++
			if g.InsideLimit != nil && *g.InsideLimit {
				c.HeldUp++
			}
		case Due, NoPrice:
			c.Due++
		}
	}
	return c
}

// Sentence says the counts with their sample size.
func (c Counts) Sentence() string {
	due := plural(c.Due, "grade is", "grades are")
	if c.Graded == 0 {
		return fmt.Sprintf("No advice has been graded yet; %s due.", due)
	}
	return fmt.Sprintf("The advice held up in %d of %s (each of the agent's notes is graded at 7 and at 30 days); %s due.",
		c.HeldUp, plural(c.Graded, "grade", "grades"), due)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
