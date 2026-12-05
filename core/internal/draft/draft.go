// Package draft checks a drafted policy (F41) and computes the fixed
// template used when there is no AI key. The agent writes clauses; code
// accepts a clause only when it names a known measure in that measure's
// unit, can be read today, and is not already broken.
//
// Ported from the harness's thesis freeze, worker/worker/thesis/engine.py
// (commit 6053522e): MIN_PREDICATES and MAX_PREDICATES (lines 81 and 82),
// the count offences in validate_thesis (lines 1550 to 1555), the registry
// and unit checks on a hard predicate, the "could not be evaluated today"
// offence and the "already breaks its own rule today" offence with its
// reading (lines 1662 to 1680), and the "at least 2 conditions checkable in
// code" offence (line 1706), read here as at least 2 different measures.
// Changes: every clause is a hard condition over internal/measures (soft
// predicates, search queries, judge rubrics, the thesis prose, stance,
// valuation and the theme rules are cut); a refused clause stays in the
// draft with its reason instead of triggering one retry; the count and
// measure offences refuse the whole draft. The template is new.
package draft

import (
	"fmt"
	"math"
	"strings"

	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/memo"
	"github.com/mide-clp/mandate/internal/reading"
)

// The freeze's bounds.
const (
	MinClauses  = 3
	MaxClauses  = 10
	MinMeasures = 2
	// DefaultChecks is the consecutive checks a drafted clause carries when
	// it gives none.
	DefaultChecks = 3
	// DefaultSeverity is the severity a drafted clause carries when it gives
	// none.
	DefaultSeverity = "warn"
)

// Sources of a draft.
const (
	SourceAgent    = "agent"
	SourceTemplate = "template"
)

// Statuses a checked draft can have.
const (
	StatusReady   = "ready"
	StatusRefused = "refused"
)

// Clause is one drafted clause (the API's LineInput plus the drafter's
// rationale and the facts its limit came from).
type Clause struct {
	Metric            string          `json:"metric"`
	Params            measures.Params `json:"params,omitempty"`
	Op                string          `json:"op"`
	Threshold         float64         `json:"threshold"`
	Unit              string          `json:"unit"`
	Severity          string          `json:"severity"`
	ConsecutiveChecks int             `json:"consecutive_checks"`
	// Rationale says why this limit, with stored numbers as {fact:id}.
	Rationale string  `json:"rationale"`
	FactIDs   []int64 `json:"fact_ids"`
}

// Checked is one clause after the check.
type Checked struct {
	N int `json:"n"`
	Clause
	Sentence string `json:"sentence"`
	// Reading is today's value of the measure.
	Reading  measures.Result `json:"reading"`
	Accepted bool            `json:"accepted"`
	// Refused says why code refused it ("" when accepted).
	Refused string `json:"refused"`
}

// Refusal is one refused clause.
type Refusal struct {
	N      int    `json:"n"`
	Reason string `json:"reason"`
}

// Draft is a checked draft.
type Draft struct {
	Source  string    `json:"source"`
	Status  string    `json:"status"`
	Clauses []Checked `json:"clauses"`
	// Offences are problems with the draft as a whole; any refuses it.
	Offences []string  `json:"offences"`
	Accepted int       `json:"accepted"`
	Refused  []Refusal `json:"refused"`
	Sentence string    `json:"sentence"`
}

// Validate checks drafted clauses against today's facts. facts are the
// facts the drafter was shown: when not nil, each clause must cite at least
// one of them, may cite no other, and its rationale passes the number check
// (the clause's own limit may be quoted). With facts nil (the template,
// whose clauses come from code) those three checks are skipped.
func Validate(source string, clauses []Clause, in measures.Inputs, facts map[int64]memo.Fact) Draft {
	d := Draft{Source: source, Clauses: []Checked{}, Offences: []string{}, Refused: []Refusal{}}
	n := len(clauses)
	switch {
	case n < MinClauses:
		d.Offences = append(d.Offences, fmt.Sprintf("The suggestions have %s; a team needs at least %d.", count(n, "rule", "rules"), MinClauses))
	case n > MaxClauses:
		d.Offences = append(d.Offences, fmt.Sprintf("The suggestions have %d rules; keep to %d or fewer that each matter.", n, MaxClauses))
	}
	distinct := map[string]bool{}
	seen := map[string]int{}
	for i, c := range clauses {
		c.Metric, c.Op, c.Unit = strings.TrimSpace(c.Metric), strings.TrimSpace(c.Op), strings.TrimSpace(c.Unit)
		if c.Unit == "" {
			c.Unit = reading.MetricUnit(c.Metric, "")
		}
		if c.ConsecutiveChecks <= 0 {
			c.ConsecutiveChecks = DefaultChecks
		}
		if c.Severity == "" {
			c.Severity = DefaultSeverity
		}
		ch := Checked{N: i + 1, Clause: c}
		ch.Refused = check(&ch, in, facts, seen)
		if _, known := measures.Find(c.Metric); known {
			distinct[c.Metric] = true
		}
		ch.Accepted = ch.Refused == ""
		if ch.Accepted {
			d.Accepted++
		} else {
			d.Refused = append(d.Refused, Refusal{N: ch.N, Reason: ch.Refused})
		}
		d.Clauses = append(d.Clauses, ch)
	}
	if n > 0 && len(distinct) < MinMeasures {
		d.Offences = append(d.Offences, fmt.Sprintf("The suggestions cover %s; they need at least %d different kinds of rule.", count(len(distinct), "kind of rule", "kinds of rule"), MinMeasures))
	}
	d.Status = StatusReady
	if len(d.Offences) > 0 {
		d.Status = StatusRefused
	}
	d.Sentence = sentence(d)
	return d
}

func check(ch *Checked, in measures.Inputs, facts map[int64]memo.Fact, seen map[string]int) string {
	c := ch.Clause
	if why := measures.Validate(c.Metric, c.Op, c.Threshold, c.Unit); why != "" {
		return why
	}
	ch.Sentence = reading.Clause(c.Metric, c.Op, c.Threshold, c.Unit)
	key := fmt.Sprintf("%s|%v|%s|%g", c.Metric, c.Params, c.Op, c.Threshold)
	if first, dup := seen[key]; dup {
		return fmt.Sprintf("This rule repeats suggestion %d.", first)
	}
	seen[key] = ch.N
	if facts != nil {
		if len(c.FactIDs) == 0 {
			return "The rule names no number behind its limit."
		}
		for _, id := range c.FactIDs {
			if _, ok := facts[id]; !ok {
				return fmt.Sprintf("The rule points to number %d, which the agent was not shown.", id)
			}
		}
		chk := memo.CheckNumbers([]memo.Paragraph{{N: ch.N, Text: c.Rationale, FactIDs: c.FactIDs}}, facts, []memo.Known{{Value: c.Threshold, Unit: c.Unit}})
		if !chk.OK {
			return fmt.Sprintf("The reason quotes %s with no number behind it.", chk.Unsourced[0].Text)
		}
	}
	r := measures.Compute(c.Metric, c.Params, in)
	ch.Reading = r
	if r.Value == nil {
		why := strings.TrimSuffix(strings.TrimPrefix(r.Reason, "Could not check: "), ".")
		if why == "" {
			why = "no value came back"
		}
		return fmt.Sprintf("%s could not be checked (%s), so this rule could never be tested.", reading.MetricLabel(c.Metric), why)
	}
	if breach, _ := reading.Breaches(c.Op, *r.Value, c.Threshold); breach {
		return fmt.Sprintf("This rule is already outside its limit. %s is %s, and the rule says it stays %s %s, so it would fail on its first check.",
			reading.MetricLabel(c.Metric), reading.Display(*r.Value, c.Unit), reading.OpWords(c.Op), reading.Value(c.Threshold, c.Unit))
	}
	return ""
}

func sentence(d Draft) string {
	label := "The agent's suggestions"
	if d.Source == SourceTemplate {
		label = "The starter rules, worked out from the treasury's numbers"
	}
	if d.Status == StatusRefused {
		return fmt.Sprintf("%s could not be used: %s", label, d.Offences[0])
	}
	if len(d.Refused) == 0 {
		return fmt.Sprintf("%s: %s, each can be checked and none is outside its limit.", label, count(d.Accepted, "rule", "rules"))
	}
	verb := "were"
	if len(d.Refused) == 1 {
		verb = "was"
	}
	return fmt.Sprintf("%s: %d rules; %d can be used and %d %s left out.", label, len(d.Clauses), d.Accepted, len(d.Refused), verb)
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// roundUp and roundDown move v to the next multiple of step.
func roundUp(v, step float64) float64   { return math.Ceil(v/step-1e-9) * step }
func roundDown(v, step float64) float64 { return math.Floor(v/step+1e-9) * step }

// clean removes float noise so 0.6000000000000001 reads 0.6.
func clean(v float64) float64 { return math.Round(v*1e6) / 1e6 }
