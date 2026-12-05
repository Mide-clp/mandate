// Package practice builds practice cases (F42) from a daily price series per
// held token: past moments when a policy clause would have breached, the
// facts as they stood that day with what came next hidden, a plan sized by
// code, and the outcome of each action over the next 7 and 30 days, scored
// with internal/calibration against doing nothing.
//
// Carried from the meme desk (commit 6053522e): the eval case idea from
// meme/core/internal/evalcases (rebuilt from recorded data as it stood at
// the moment, outcome hidden, pass at or above the median of the
// alternatives; Score is already internal/calibration's) and the shadow
// rule idea from meme/core/internal/shadow/rule.go (a fixed baseline with
// no AI, kept in its own book: here "do nothing", scored on the same cases
// so the scoreboard shows the agent beside it). The case builder is new.
//
// Simplifications, each stated in a case's limits:
//   - largest_position_share is worked out with today's amounts held at that
//     day's prices (no past transfers or trades); a stablecoin with no
//     history is priced at $1;
//   - pool depth and 24-hour volume are today's, scaled by the token's price
//     then over its price today; past pool depth and holders are not
//     available;
//   - a fall below a price_change_30d floor has no restoring trade, so its
//     propose path sells the largest step the caps allow into the
//     stablecoin;
//   - outcomes are vault value at that day's prices; decline and escalate
//     share the "do nothing" path.
package practice

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/calibration"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/sizing"
)

// Practice case constants.
const (
	// HiddenAfterDays is how far past the moment the outcome looks.
	HiddenAfterDays = 30
	// ShortDays is the first outcome horizon.
	ShortDays = 7
	// LookbackDays is how much price history before the moment a case
	// carries.
	LookbackDays = 90
	// Tolerance is how many days back a missing daily price may be taken
	// from.
	Tolerance = 2
	// DefaultMaxCases keeps the most recent cases when there are more.
	DefaultMaxCases = 20
)

// Metrics a case can be built for.
var Metrics = []string{"largest_position_share", "price_change_30d"}

// Point is one daily price fact.
type Point struct {
	At       time.Time `json:"at"`
	PriceUSD float64   `json:"price_usd"`
	FactID   int64     `json:"fact_id"`
}

// Token is one holding with its history.
type Token struct {
	Mint   string
	Symbol string
	// Amount is today's amount, held fixed through the case.
	Amount  float64
	Stable  bool
	History []Point
	// Today's price and pool, scaled into the past.
	PriceUSD     float64
	PoolAddress  string
	PoolDepthUSD float64
	Volume24hUSD float64
	FeeRate      float64
}

// Line is a policy clause to test on past days.
type Line struct {
	Metric    string  `json:"metric"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	Unit      string  `json:"unit"`
	Sentence  string  `json:"sentence"`
}

// Inputs are everything a practice run reads.
type Inputs struct {
	Tokens []Token
	Lines  []Line
	// Stable is the stablecoin a plan sells into (it must be in Tokens).
	StableMint string
	Caps       sizing.Caps
	Now        time.Time
	MaxCases   int
}

// Fact is one fact in a case's input: a daily price on or before the
// moment.
type Fact struct {
	ID       int64     `json:"id"`
	Mint     string    `json:"mint"`
	Symbol   string    `json:"symbol"`
	At       time.Time `json:"at"`
	PriceUSD float64   `json:"price_usd"`
}

// Input is what the agent is shown for a case: nothing dated after the
// moment, and no outcome.
type Input struct {
	Mint            string        `json:"mint"`
	Symbol          string        `json:"symbol"`
	Moment          time.Time     `json:"moment"`
	Title           string        `json:"title"`
	Line            Line          `json:"line"`
	Reading         float64       `json:"reading"`
	Facts           []Fact        `json:"facts"`
	Plans           []sizing.Plan `json:"plans"`
	HiddenAfterDays int           `json:"hidden_after_days"`
	Limits          []string      `json:"limits"`
}

// Outcome is one action's result.
type Outcome struct {
	Action   calibration.Action `json:"action"`
	Value7d  *float64           `json:"value_7d"`
	Value30d *float64           `json:"value_30d"`
	LineOK   *bool              `json:"line_ok_30d"`
}

// Case is one practice case: the input the agent sees, and the outcomes
// it does not.
type Case struct {
	Input    Input               `json:"input"`
	Outcomes []Outcome           `json:"outcomes"`
	Score    calibration.Outcome `json:"score"`
}

// series is one token's daily prices by UTC day.
type series map[time.Time]float64

func day(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (s series) at(d time.Time) (float64, bool) {
	for i := 0; i <= Tolerance; i++ {
		if p, ok := s[d.AddDate(0, 0, -i)]; ok {
			return p, true
		}
	}
	return 0, false
}

type book struct {
	in     Inputs
	series map[string]series
	stable *Token
}

func newBook(in Inputs) book {
	b := book{in: in, series: map[string]series{}}
	for i := range in.Tokens {
		t := &in.Tokens[i]
		s := series{}
		pts := slices.Clone(t.History)
		slices.SortFunc(pts, func(a, b Point) int { return a.At.Compare(b.At) })
		for _, p := range pts {
			if p.PriceUSD > 0 {
				s[day(p.At)] = p.PriceUSD // the last point of a day wins
			}
		}
		b.series[t.Mint] = s
		if t.Mint == in.StableMint {
			b.stable = t
		}
	}
	return b
}

// price is a token's price on a day; a stablecoin with no history is $1.
func (b book) price(t Token, d time.Time) (float64, bool) {
	if p, ok := b.series[t.Mint].at(d); ok {
		return p, true
	}
	if t.Stable && len(b.series[t.Mint]) == 0 {
		return 1, true
	}
	return 0, false
}

// values are each token's value on a day for given amounts, or false when a
// price is missing.
func (b book) values(d time.Time, amounts map[string]float64) (map[string]float64, float64, bool) {
	out := map[string]float64{}
	total := 0.0
	for _, t := range b.in.Tokens {
		p, ok := b.price(t, d)
		if !ok {
			return nil, 0, false
		}
		out[t.Mint] = amounts[t.Mint] * p
		total += out[t.Mint]
	}
	return out, total, true
}

func (b book) amounts() map[string]float64 {
	out := map[string]float64{}
	for _, t := range b.in.Tokens {
		out[t.Mint] = t.Amount
	}
	return out
}

// largest is the largest non-stable share on a day.
func (b book) largest(d time.Time, amounts map[string]float64) (Token, float64, bool) {
	vals, total, ok := b.values(d, amounts)
	if !ok || total <= 0 {
		return Token{}, 0, false
	}
	var best Token
	share := -1.0
	for _, t := range b.in.Tokens {
		if t.Stable {
			continue
		}
		if s := vals[t.Mint] / total; s > share {
			best, share = t, s
		}
	}
	return best, share, share >= 0
}

func (b book) change30(t Token, d time.Time) (float64, bool) {
	now, ok1 := b.series[t.Mint].at(d)
	then, ok2 := b.series[t.Mint].at(d.AddDate(0, 0, -30))
	if !ok1 || !ok2 || then <= 0 {
		return 0, false
	}
	return now/then - 1, true
}

func (b book) days() []time.Time {
	seen := map[time.Time]bool{}
	for _, s := range b.series {
		for d := range s {
			seen[d] = true
		}
	}
	out := make([]time.Time, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return out
}

// moment is one breach found in the history.
type moment struct {
	line    Line
	token   Token
	at      time.Time
	reading float64
}

// find returns the first day of each breach episode for each line, for days
// with HiddenAfterDays of history after them.
func (b book) find() []moment {
	last := day(b.in.Now).AddDate(0, 0, -HiddenAfterDays)
	var out []moment
	for _, l := range b.in.Lines {
		switch l.Metric {
		case "largest_position_share":
			in := false
			for _, d := range b.days() {
				if d.After(last) {
					break
				}
				t, s, ok := b.largest(d, b.amounts())
				if !ok {
					continue
				}
				br, _ := reading.Breaches(l.Op, s, l.Threshold)
				if br && !in {
					out = append(out, moment{line: l, token: t, at: d, reading: s})
				}
				in = br
			}
		case "price_change_30d":
			for _, t := range b.in.Tokens {
				if t.Stable {
					continue
				}
				in := false
				for _, d := range b.days() {
					if d.After(last) {
						break
					}
					c, ok := b.change30(t, d)
					if !ok {
						continue
					}
					br, _ := reading.Breaches(l.Op, c, l.Threshold)
					if br && !in {
						out = append(out, moment{line: l, token: t, at: d, reading: c})
					}
					in = br
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b moment) int { return a.at.Compare(b.at) })
	return out
}

// Build finds the moments and builds a case for each, keeping the most
// recent MaxCases.
func Build(in Inputs) []Case {
	if in.MaxCases <= 0 {
		in.MaxCases = DefaultMaxCases
	}
	for i := range in.Lines {
		if in.Lines[i].Unit == "" {
			in.Lines[i].Unit = reading.MetricUnit(in.Lines[i].Metric, "share")
		}
		if in.Lines[i].Sentence == "" {
			l := in.Lines[i]
			in.Lines[i].Sentence = reading.Clause(l.Metric, l.Op, l.Threshold, l.Unit)
		}
	}
	b := newBook(in)
	ms := b.find()
	if len(ms) > in.MaxCases {
		ms = ms[len(ms)-in.MaxCases:]
	}
	out := make([]Case, 0, len(ms))
	for _, m := range ms {
		out = append(out, b.build(m))
	}
	return out
}

func (b book) build(m moment) Case {
	in := Input{
		Mint: m.token.Mint, Symbol: m.token.Symbol, Moment: m.at, Line: m.line, Reading: m.reading,
		Title:           title(m),
		Facts:           b.factsBefore(m.at),
		HiddenAfterDays: HiddenAfterDays,
		Limits: []string{
			"What the pool held and who held the token are not known for past dates. The sale uses the latest pool size and trading, scaled by the price then over the latest price.",
			fmt.Sprintf("The figures end on %s; the %d days after it are hidden.", reading.Day(m.at), HiddenAfterDays),
		},
	}
	if m.line.Metric == "largest_position_share" {
		in.Limits = append(in.Limits, "The treasury is run again with the latest amounts held at that day's prices; past transfers and trades are not known.")
	} else {
		in.Limits = append(in.Limits, fmt.Sprintf("No sale undoes a 30-day price change, so a fix sells the largest amount of %s the limits allow for the stablecoin.", m.token.Symbol))
	}
	plan, why := b.plan(m)
	if plan != nil {
		in.Plans = []sizing.Plan{*plan}
	} else {
		in.Plans = []sizing.Plan{}
		in.Limits = append(in.Limits, "No sale could be sized: "+strings.TrimSuffix(why, ".")+".")
	}
	c := Case{Input: in}
	c.Outcomes = b.outcomes(m, plan)
	c.Score = calibration.Outcome{Results: map[calibration.Action]float64{}}
	for _, o := range c.Outcomes {
		if o.Value30d != nil {
			c.Score.Results[o.Action] = *o.Value30d
		}
	}
	return c
}

func title(m moment) string {
	side, word := "over", "limit"
	if reading.Floor(m.line.Op) {
		side, word = "under", "minimum"
	}
	return fmt.Sprintf("%s %s the %s %s on %s", m.token.Symbol, side, reading.Value(m.line.Threshold, m.line.Unit), word, reading.Day(m.at))
}

// factsBefore are the price facts dated on or before the moment, within
// LookbackDays.
func (b book) factsBefore(at time.Time) []Fact {
	end := at.Add(24*time.Hour - time.Nanosecond) // the moment's whole day
	from := at.AddDate(0, 0, -LookbackDays)
	out := []Fact{}
	for _, t := range b.in.Tokens {
		for _, p := range t.History {
			if p.At.After(end) || p.At.Before(from) {
				continue
			}
			out = append(out, Fact{ID: p.FactID, Mint: t.Mint, Symbol: t.Symbol, At: p.At.UTC(), PriceUSD: p.PriceUSD})
		}
	}
	slices.SortFunc(out, func(a, b Fact) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Mint, b.Mint)
	})
	return out
}

// plan sizes the first plan within caps at the moment's prices with the
// pool scaled into the past. Fact ids are stripped: the pool facts are
// today's, after the moment.
func (b book) plan(m moment) (*sizing.Plan, string) {
	if b.stable == nil {
		return nil, "the policy names no stablecoin to sell into"
	}
	vals, total, ok := b.values(m.at, b.amounts())
	if !ok {
		return nil, "a price is missing on that day"
	}
	sellP, _ := b.price(m.token, m.at)
	buyP, _ := b.price(*b.stable, m.at)
	scale := 1.0
	if m.token.PriceUSD > 0 {
		scale = sellP / m.token.PriceUSD
	}
	stableUSD := 0.0
	for _, t := range b.in.Tokens {
		if t.Stable {
			stableUSD += vals[t.Mint]
		}
	}
	op, thr := m.line.Op, m.line.Threshold
	if m.line.Metric != "largest_position_share" {
		op, thr = "lte", 0 // sell what the caps allow
	}
	res := sizing.Size(sizing.Input{
		Metric: "largest_position_share", Op: op, Threshold: thr,
		Sell:     sizing.Asset{Mint: m.token.Mint, Symbol: m.token.Symbol, PriceUSD: sellP, ValueUSD: vals[m.token.Mint]},
		Buy:      sizing.Asset{Mint: b.stable.Mint, Symbol: b.stable.Symbol, PriceUSD: buyP},
		TotalUSD: total, StableUSD: stableUSD,
		Pool: sizing.Pool{Address: m.token.PoolAddress, DepthUSD: m.token.PoolDepthUSD * scale,
			Volume24hUSD: m.token.Volume24hUSD * scale, FeeRate: m.token.FeeRate},
		Caps: b.in.Caps,
	})
	for _, p := range res.Plans {
		if p.WithinCaps {
			p.FactIDs = []int64{}
			return &p, ""
		}
	}
	return nil, res.Reason
}

func (b book) outcomes(m moment, plan *sizing.Plan) []Outcome {
	hold := b.amounts()
	acted := b.amounts()
	if plan != nil && b.stable != nil {
		acted[m.token.Mint] -= plan.SellAmount
		acted[b.stable.Mint] += plan.ExpectedOut
	}
	eval := func(amounts map[string]float64) (v7, v30 *float64, ok30 *bool) {
		if _, t, ok := b.values(m.at.AddDate(0, 0, ShortDays), amounts); ok {
			v7 = num(t)
		}
		d30 := m.at.AddDate(0, 0, HiddenAfterDays)
		if _, t, ok := b.values(d30, amounts); ok {
			v30 = num(t)
		}
		var r float64
		var ok bool
		if m.line.Metric == "largest_position_share" {
			_, r, ok = b.largest(d30, amounts)
		} else {
			r, ok = b.change30(m.token, d30)
		}
		if ok {
			h, _ := reading.Holds(m.line.Op, r, m.line.Threshold)
			ok30 = &h
		}
		return
	}
	p7, p30, pok := eval(acted)
	n7, n30, nok := eval(hold)
	return []Outcome{
		{Action: calibration.Propose, Value7d: p7, Value30d: p30, LineOK: pok},
		{Action: calibration.Decline, Value7d: n7, Value30d: n30, LineOK: nok},
		{Action: calibration.Escalate, Value7d: n7, Value30d: n30, LineOK: nok},
	}
}

func num(v float64) *float64 { v = math.Round(v*100) / 100; return &v }

// Baseline is the fixed rule with no AI: do nothing.
const Baseline = calibration.Decline

// Scored is one case's verdict for a reply, beside the baseline's.
type Scored struct {
	Agent    calibration.Verdict `json:"agent"`
	Baseline calibration.Verdict `json:"baseline"`
}

// Score scores the agent's action on a case and the baseline's.
func Score(c Case, a calibration.Action) Scored {
	return Scored{Agent: calibration.Score(c.Score, a), Baseline: calibration.Score(c.Score, Baseline)}
}

// Board is the scoreboard: passed of total for the agent and for doing
// nothing, on the same cases.
type Board struct {
	Passed          int    `json:"passed"`
	Total           int    `json:"total"`
	DoNothingPassed int    `json:"do_nothing_passed"`
	Sentence        string `json:"sentence"`
}

// Tally builds the scoreboard from scored cases.
func Tally(s []Scored) Board {
	var b Board
	for _, x := range s {
		b.Total++
		if x.Agent.Passed {
			b.Passed++
		}
		if x.Baseline.Passed {
			b.DoNothingPassed++
		}
	}
	switch b.Total {
	case 0:
		b.Sentence = "No practice run has been done yet."
	case 1:
		b.Sentence = fmt.Sprintf("The agent passed %d of 1 practice run; doing nothing passed %d of 1.", b.Passed, b.DoNothingPassed)
	default:
		b.Sentence = fmt.Sprintf("The agent passed %d of %d practice runs; doing nothing passed %d of %d.", b.Passed, b.Total, b.DoNothingPassed, b.Total)
	}
	return b
}
