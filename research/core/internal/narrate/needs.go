package narrate

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// The Needs you queue's sentences. The queue, Subject, Money and Tune
// screens call these and never rewrite them.

// BudgetReason: "Today's budget is 94% spent ($9.41 of $10.00). 2 queued
// jobs would need about $0.900 more."
func BudgetReason(spent, cap float64, queued int, needed float64) string {
	pct := 0
	if cap > 0 {
		pct = int(math.Round(spent / cap * 100))
	}
	return fmt.Sprintf("Today's budget is %d%% spent (%s of %s). %s would need about %s more.",
		pct, FormatUSD(spent), FormatUSD(cap), plural(queued, "queued job"), FormatUSD(needed))
}

// LastDecision renders the cleared queue's {last} clause without its time:
// "Last decision: you vetoed $WIF". The console appends the relative time.
func LastDecision(verb events.Verb, subject string) string {
	if verb == "" {
		return ""
	}
	if subject == "" {
		subject = "an asset"
	}
	return fmt.Sprintf("Last decision: you %s %s", Surface[verb], subject)
}

// Need is one open Needs you row as the narration rule folds it from
// events: kind promote (keyed by subject), release (keyed by provider) or
// budget.
type Need struct {
	Kind     string    `json:"kind"`
	EntityID string    `json:"entity_id"`
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}

// Key is kind plus entity id, the fold's identity.
func (n Need) Key() string { return n.Kind + ":" + n.EntityID }

// NeedHref is the console target of a Needs you row: its place in the Home
// queue.
func NeedHref(key string) string { return "/#needs-you:" + key }

// OpenNeeds folds rows (bursts expanded or not) in time order into the
// rows still open at now. A finished bundle opens a promote row for its
// subject, closed by promoted or vetoed on that subject; a cooldown with
// jobs parked on the provider (payload held above 0) opens a release row,
// closed by released for that provider or by its timer passing; a stop by
// Budget opens the budget row, closed by resumed or topped_up. Snoozing is
// a queue state, so a snoozed row stays open.
func OpenNeeds(rows []Row, now time.Time) []Need {
	flat := flatten(rows)
	sort.SliceStable(flat, func(i, j int) bool { return flat[i].At.Before(flat[j].At) })
	open := map[string]Need{}
	var order []string
	set := func(n Need) {
		if _, ok := open[n.Key()]; !ok {
			order = append(order, n.Key())
		}
		open[n.Key()] = n
	}
	expires := map[string]time.Time{}
	for _, r := range flat {
		p := payload(r.payloadRef)
		switch r.Verb {
		case events.Finished:
			set(Need{Kind: "promote", EntityID: subjectKey(r), Text: bundleSubject(r), At: r.At})
		case events.Promoted, events.Vetoed:
			delete(open, "promote:"+subjectKey(r))
		case events.Synthesised:
			// scored below the operator's promote_floor: it does not ask
			if b, ok := p["below_floor"].(bool); ok && b {
				delete(open, "promote:"+subjectKey(r))
			}
		case events.CooledDown:
			held, _ := p.num("held")
			if held <= 0 {
				continue
			}
			id := strings.ToLower(p.first("provider"))
			if id == "" {
				id = strings.ToLower(r.EntityID)
			}
			n := Need{Kind: "release", EntityID: id, Text: events.ProviderName(id), At: r.At}
			set(n)
			if m, ok := p.num("minutes"); ok && m > 0 {
				expires[n.Key()] = r.At.Add(time.Duration(m * float64(time.Minute)))
			}
		case events.Released:
			id := strings.ToLower(p.first("provider"))
			if id == "" {
				id = strings.ToLower(r.EntityID)
			}
			delete(open, "release:"+id)
		case events.Stopped:
			if r.Actor == events.ActorBudget {
				set(Need{Kind: "budget", EntityID: "budget", Text: "Budget", At: r.At})
			}
		case events.Resumed, events.ToppedUp:
			if r.Entity == EntityControls {
				continue // a section resumed from Controls, not Mandate
			}
			delete(open, "budget:budget")
		}
	}
	var out []Need
	for _, k := range order {
		n, ok := open[k]
		if !ok {
			continue
		}
		if until, ok := expires[k]; ok && !now.Before(until) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// CountsFrom folds the window's events into the headline's numbers:
// Candidates counts sighted, Scouted counts scouted, Researched counts
// finished, SpentUSD is the ledger's sum for the UTC day (passed in, never
// recomputed from tokens) and NeedsYou is the number of rows open at now.
func CountsFrom(evs []Event, spentUSD float64, now time.Time) Counts {
	rows := RenderAll(evs)
	c := Counts{SpentUSD: spentUSD}
	for _, r := range rows {
		switch r.Verb {
		case events.Sighted:
			c.Candidates++
		case events.Scouted:
			c.Scouted++
		case events.Finished:
			c.Researched++
		}
	}
	c.NeedsYou = len(OpenNeeds(rows, now))
	return c
}

// Tiles are Home's Runs and Verdicts counters for the UTC day: runs is the
// distinct ledger run_id count, verdicts the scouted plus synthesised rows.
type Tiles struct {
	Runs     int `json:"runs"`
	Verdicts int `json:"verdicts"`
}

// TilesFrom counts the day's verdicts from its events beside the ledger's
// distinct run count.
func TilesFrom(dayEvents []Event, ledgerRuns int) Tiles {
	t := Tiles{Runs: ledgerRuns}
	for _, e := range dayEvents {
		if e.Verb == events.Scouted || e.Verb == events.Synthesised {
			t.Verdicts++
		}
	}
	return t
}

// StopBody is the stop dialog's body: "Cancels 1 running job, drops 2
// queued jobs, and stops spend within one call. $0.210 running spend stays
// spent. Nothing is deleted; Resume starts the queue again." With nothing
// running the money sentence names the day's spend instead, so the dialog
// always carries a figure.
func StopBody(running, queued int, runningSpend, spentToday float64) string {
	var clauses []string
	if running > 0 {
		clauses = append(clauses, "cancels "+plural(running, "running job"))
	}
	if queued > 0 {
		clauses = append(clauses, "drops "+plural(queued, "queued job"))
	}
	clauses = append(clauses, "stops spend within one call")
	first := clauses[0]
	switch len(clauses) {
	case 2:
		first = clauses[0] + " and " + clauses[1]
	case 3:
		first = clauses[0] + ", " + clauses[1] + ", and " + clauses[2]
	}
	money := FormatUSD(spentToday) + " spent today stays spent."
	if running > 0 {
		money = FormatUSD(runningSpend) + " running spend stays spent."
	}
	return upperFirst(first) + ". " + money + " Nothing is deleted; Resume starts the queue again."
}

// ResumeBody is the resume dialog's body: "2 queued jobs start now,
// estimated $0.900. Daily remaining $0.590, so the second job will wait."
// fits is how many of the queued jobs the remaining budget covers; a
// negative estimate means there is no cost history to estimate from.
func ResumeBody(queued int, estimate, remaining float64, fits int) string {
	if queued == 0 {
		return fmt.Sprintf("Nothing is queued; discovery starts again on the next feed check. Daily remaining %s.", FormatUSD(remaining))
	}
	if estimate < 0 {
		return fmt.Sprintf("%s start now; there is no cost history to estimate them yet. Daily remaining %s.", plural(queued, "queued job"), FormatUSD(remaining))
	}
	s := fmt.Sprintf("%s start now, estimated %s. Daily remaining %s", plural(queued, "queued job"), FormatUSD(estimate), FormatUSD(remaining))
	switch {
	case fits >= queued:
		return s + "."
	case queued-fits == 1 && fits >= 0 && fits < len(ordinals):
		return s + ", so the " + ordinals[fits] + " job will wait."
	}
	return s + fmt.Sprintf(", so %d of them will wait.", queued-fits)
}

var ordinals = []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth"}

// Presence sentences for the strip above the tape.

// Running: "Running: narrative researcher on $PEPE, turn 4 of 8, 2 min 10 s, $0.210 so far."
func Running(role, subject string, turn, maxTurns int, elapsed time.Duration, spent float64, priced bool) string {
	s := fmt.Sprintf("Running: %s on %s, turn %d of %d, %s", role, subject, turn, maxTurns, FormatDuration(elapsed))
	if priced {
		s += ", " + FormatUSD(spent) + " so far"
	}
	return s + "."
}

// Queued: "Queued: 2 jobs, estimated $0.900."
func Queued(n int, estimate float64) string {
	return fmt.Sprintf("Queued: %s, estimated %s.", plural(n, "job"), FormatUSD(estimate))
}

// Idle: "Nothing running. Next feed check at 12:00."
func Idle(nextFeed time.Time) string {
	return fmt.Sprintf("Nothing running. Next feed check at %s.", Clock(nextFeed))
}

// StoppedStrip: "Mandate is stopped. You stopped it at 13:40. Nothing is running or queued."
func StoppedStrip(at time.Time) string {
	return fmt.Sprintf("Mandate is stopped. You stopped it at %s. Nothing is running or queued.", Clock(at))
}
