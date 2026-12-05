package narrate

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Plain-language queue copy (component-plain-language, operator decision
// 11 Oct 2026): every number says what it counts, chances are "about N in
// 10", direction names the benchmark, errors give cause and fix, and a
// decision row says what its verb does.

// Chance: "about 7 in 10". p rounds to the nearest tenth; below 0.05 is
// "less than 1 in 10", 0.95 and above "more than 9 in 10".
func Chance(p float64) string {
	switch {
	case p < 0.05:
		return "less than 1 in 10"
	case p >= 0.95:
		return "more than 9 in 10"
	}
	return fmt.Sprintf("about %d in 10", int(math.Round(p*10)))
}

// Direction: the report's call against BTC. "" (no call) is "no clear
// call yet".
func Direction(direction string) string {
	d := strings.ToLower(direction)
	switch {
	case strings.Contains(d, "undervalued"):
		return "outperform vs BTC"
	case strings.Contains(d, "overvalued"):
		return "underperform vs BTC"
	case strings.Contains(d, "neutral"):
		return "market perform vs BTC"
	}
	return "no clear call yet"
}

// Confidence: "confidence low (30%)", the word first and the percent beside
// it (operator glossary, 18 Oct 2026): low under 45%, medium 45 to 69%,
// high 70% and up.
func Confidence(p float64) string {
	word := "low"
	switch {
	case p >= 0.695:
		word = "high"
	case p >= 0.445:
		word = "medium"
	}
	return fmt.Sprintf("confidence %s (%d%%)", word, int(math.Round(p*100)))
}

// PromoteWhy is the short line under the name on a Watch row:
// "Confidence medium (50%) · no clear call yet". A missing confidence drops
// its clause.
func PromoteWhy(direction string, confidence float64, hasConfidence bool) string {
	dir := Direction(direction)
	if !hasConfidence {
		return upperFirst(dir)
	}
	return upperFirst(Confidence(confidence)) + " · " + dir
}

// PromoteReason is the full sentence (title, screen readers, tape):
// "Jupiter: evidence strength 25/100, no clear call yet. Add it to the watchlist?"
func PromoteReason(subject string, score float64, direction string, confidence float64, hasConfidence bool) string {
	s := fmt.Sprintf("%s: evidence strength %s, %s", subject, Score(score), Direction(direction))
	if hasConfidence {
		s += ", " + Confidence(confidence)
	}
	return s + ". Add it to the watchlist?"
}

// PromoteConsequence says what the verbs do.
const PromoteConsequence = "Watching keeps the report and researches it again when it is listed again. Rejecting drops it."

// Cause turns a provider's status code and its own words into a plain
// cause: "out of credit", "too many requests".
func Cause(code int, message string) string {
	m := strings.ToLower(message)
	switch {
	case code == 402 || strings.Contains(m, "credit") || strings.Contains(m, "balance") || strings.Contains(m, "insufficient"):
		return "out of credit"
	case strings.Contains(m, "quota") || strings.Contains(m, "billing"):
		// Gemini answers 429 "You exceeded your current quota, please check your plan and billing details": a plan
		// or billing limit, not a burst of traffic, so it does not clear by waiting a minute.
		return "out of quota"
	case code == 401 || code == 403:
		return "key rejected"
	case code == 404:
		return "model not found"
	case code == 408:
		return "timed out"
	case code == 429:
		return "too many requests"
	case code == 529:
		return "overloaded"
	case code >= 500:
		return "service error"
	}
	return "failing"
}

// ProviderTitle: "Anthropic is paused".
func ProviderTitle(provider string) string { return events.ProviderName(provider) + " is paused" }

// ProviderWhy: "Out of credit · 41 jobs waiting · top up to resume".
func ProviderWhy(cause string, waiting int) string {
	parts := []string{upperFirst(cause), plural(waiting, "job") + " waiting"}
	if cause == "out of credit" {
		parts = append(parts, "top up to resume")
	}
	if cause == "out of quota" {
		parts = append(parts, "check its plan and billing")
	}
	return strings.Join(parts, " · ")
}

// ProviderReason: "Anthropic is paused: it is out of credit. Use it now,
// or it resumes on its own at 01:18 UTC."
func ProviderReason(provider, cause string, until time.Time) string {
	s := fmt.Sprintf("%s: %s.", ProviderTitle(provider), causeClause(cause))
	if until.IsZero() {
		return s + " Use it now, or it stays paused."
	}
	return s + " Use it now, or it resumes on its own at " + Clock(until) + " UTC."
}

// CausePredicate says a Cause after the service's name: "Gemini is getting
// too many requests", "DeepSeek had its key rejected".
func CausePredicate(cause string) string {
	switch cause {
	case "out of credit", "out of quota", "overloaded":
		return "is " + cause
	case "too many requests":
		return "is getting too many requests"
	case "key rejected":
		return "had its key rejected"
	case "model not found":
		return "does not know the model asked for"
	case "timed out":
		return "timed out"
	case "service error":
		return "had a service error"
	case "failing", "":
		return "keeps failing"
	}
	return "failed (" + cause + ")"
}

// causeClause says a Cause as a clause about the service: "it is out of
// credit", "it is getting too many requests". Not every cause reads after
// "it is" ("it is too many requests" was the bug this fixes).
func causeClause(cause string) string {
	switch cause {
	case "out of credit", "out of quota", "overloaded":
		return "it is " + cause
	case "too many requests":
		return "it is getting too many requests"
	case "key rejected":
		return "its key was rejected"
	case "model not found":
		return "it does not know the model asked for"
	case "timed out":
		return "it timed out"
	case "service error":
		return "it had a service error"
	case "failing", "":
		return "it keeps failing"
	}
	return "the cause is " + cause
}

// Lede is the Home queue's opening: a count, a head ("decisions wait.")
// and a detail sentence naming the strongest find and any paused AI.
type Lede struct {
	Count  int    `json:"count"`
	Head   string `json:"head"`
	Detail string `json:"detail"`
}

// LedeFor composes the lede from the top Watch row and the paused AI
// services. leader is "" when no Watch row exists.
func LedeFor(count int, leader string, leaderScore float64, paused []string, pausedCause string) Lede {
	l := Lede{Count: count, Head: "decisions wait."}
	if count == 1 {
		l.Head = "decision waits."
	}
	if count == 0 {
		l.Head = "Nothing waits on you."
	}
	var parts []string
	if leader != "" {
		parts = append(parts, fmt.Sprintf("%s leads with an evidence strength of %d", leader, int(math.Round(leaderScore))))
	}
	// Only "out of credit" reads after "is"; any other cause is named in brackets after "paused".
	state := "paused"
	if pausedCause == "out of credit" {
		state = pausedCause
	} else if pausedCause != "" {
		state = "paused (" + pausedCause + ")"
	}
	switch len(paused) {
	case 0:
	case 1:
		parts = append(parts, events.ProviderName(paused[0])+" is "+state)
	case 2:
		parts = append(parts, "both AI services are "+state)
	default:
		parts = append(parts, fmt.Sprintf("%d AI services are %s", len(paused), state))
	}
	if len(parts) > 0 {
		l.Detail = upperFirst(strings.Join(parts, "; ")) + "."
	}
	return l
}
