package narrate

import (
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// EntityControls is the entity of a pause or resume from Controls
// (migration 0032); the entity id is the stage key, "all" for everything.
const EntityControls = "controls"

// EntityCandidate is a new find; sign-off rows carry it.
const EntityCandidate = "candidate"

// EntityTheme is a theme (core/internal/themes): its events carry their sentence as payload.line.
const EntityTheme = "theme"

// EntityPortfolioReview is the daily portfolio review
// (core/internal/portfolio/review.go); its rows carry their whole line.
const EntityPortfolioReview = "portfolio_review"

// controlsRow is a pause switch row: "You paused Deep research (running
// sessions finish; 3 deep research jobs queued wait)", "You resumed
// everything (12 jobs queued can start)".
func controlsRow(actor string, paused bool, p payload) (string, string) {
	what := p.or("a section", "label")
	if p.str("stage") == "all" {
		what = "everything"
	}
	if paused && p.str("reason") == "budget" {
		return budgetRow(actor, what, p)
	}
	behind := p.str("behind")
	if paused {
		out := "running sessions finish"
		if p.str("stage") == "find" {
			out = "no data source is checked"
		}
		if n, ok := p.num("queued"); ok && n > 0 && behind != "" {
			out += "; " + behind + " wait"
		}
		return fmt.Sprintf("%s paused %s", actor, what), out
	}
	out := ""
	if n, ok := p.num("queued"); ok && n > 0 && behind != "" {
		out = behind + " can start"
	}
	return fmt.Sprintf("%s resumed %s", actor, what), out
}

// Money is a figure in the sign-off and controls words: two decimals, three
// only under a cent ("$0.13", "$0.84", "$0.004").
func Money(x float64) string {
	if x > 0 && x < 0.01 {
		return fmt.Sprintf("$%.3f", x)
	}
	return fmt.Sprintf("$%.2f", x)
}

// CostWords is what a deep dive costs, from the payload's cost_usd (what one
// usually costs, from recent finished deep dives when typical is set, else
// the estimate) and cost_max_usd (the most one may cost): "usually about
// $0.13, at most $0.84", or "about $0.84".
func CostWords(typical, max float64, isTypical bool) string {
	if typical <= 0 {
		return ""
	}
	if !isTypical {
		return "about " + Money(typical)
	}
	s := "usually about " + Money(typical)
	if max > typical {
		s += ", at most " + Money(max)
	}
	return s
}

// SignoffRating is the Scout's priority in the words the sign-off rows use.
func SignoffRating(priority int) string {
	switch {
	case priority >= 3:
		return "very high"
	case priority <= 1:
		// a theme's coin waits for sign-off at medium too (worker/worker/scout.py)
		return "medium"
	}
	return "high"
}

// signoffRow is a sign-off row. Waiting: "$PEPE waits for your sign-off
// (scout rated it high, usually about $0.13 to research, at most $0.84)".
// Approved: "You approved a deep dive on $PEPE (usually about $0.13, at most
// $0.84, queued first)". Rejected: "You turned
// down a deep dive on $PEPE (stays listed as not worth it)". Reopened: "You
// sent $PEPE back to wait for your sign-off".
func signoffRow(actor string, verb events.Verb, subj string, p payload) (string, string) {
	c, _ := p.num("cost_usd")
	m, _ := p.num("cost_max_usd")
	cost := CostWords(c, m, p.truthy("cost_typical"))
	switch verb {
	case events.Approved:
		out := "queued first"
		if cost != "" {
			out = cost + ", " + out
		}
		return fmt.Sprintf("%s approved a deep dive on %s", actor, subj), out
	case events.Rejected:
		return fmt.Sprintf("%s turned down a deep dive on %s", actor, subj), "stays listed as passed"
	}
	if p.str("signoff") == "reopened" {
		return fmt.Sprintf("%s sent %s back to wait for research approval", actor, subj), ""
	}
	pr, _ := p.num("priority")
	parts := []string{"screen rating " + SignoffRating(int(pr))}
	if cost != "" {
		// "usually about $0.13 to research, at most $0.84"
		head, tail, _ := strings.Cut(cost, ", ")
		parts = append(parts, head+" to research")
		if tail != "" {
			parts = append(parts, tail)
		}
	}
	return fmt.Sprintf("%s waits for research approval", subj), strings.Join(parts, ", ")
}

// budgetRow is a stage reaching its own daily budget (migration 0033),
// written by the worker once per stage per budget day: "Budget held
// Scouting (reached its $0.10 for today; waits until 00:00 UTC (1:00 pm
// NZ))". When at_cap is "stop and tell me" the stage is paused instead:
// "Budget paused Deep research (reached its $1.70 for today; resume it in
// Controls)".
func budgetRow(actor, what string, p payload) (string, string) {
	b, _ := p.num("budget_usd")
	out := "reached its " + controls.Money(b) + " for today"
	if p.truthy("stopped") {
		return fmt.Sprintf("%s paused %s", actor, what), out + "; resume it in Controls"
	}
	if t, err := time.Parse(time.RFC3339, p.str("resets_at")); err == nil {
		out += "; waits until " + controls.ResetWords(t)
	} else {
		out += "; waits for the budget day to turn"
	}
	return fmt.Sprintf("%s held %s", actor, what), out
}

// switchedRow is a stage moving to another AI service because the one
// before it in a step's list reached its own cap (migration 0040), written
// by the worker once per stage, per move, per budget day: "Budget moved
// Deep research to Gemini 3.8 Flash (DeepSeek reached its cap; Anthropic is
// off)".
func switchedRow(actor string, p payload) (string, string) {
	what := p.or("a stage", "label")
	to := p.or(events.ProviderName(p.str("to")), "to_model_name")
	var causes []string
	for _, n := range p.strs("from_names") {
		causes = append(causes, n+" reached its cap")
	}
	for _, id := range p.strs("off") {
		causes = append(causes, controls.ServiceName(id)+" is off")
	}
	return fmt.Sprintf("%s moved %s to %s", actor, what, to), strings.Join(causes, "; ")
}
