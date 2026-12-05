// Package narrate turns Mandate events into the one-sentence rows the
// console shows, server-side, so the SSE stream, the digest and a second
// tab produce identical text. Every template here comes from the
// console-narration-summaries skill; the console formats columns and never
// composes a sentence.
package narrate

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// EnumVersion is the migration that owns the verb set.
const EnumVersion = events.EnumVersion

// MaxSentence is the longest a row sentence may be, in runes; overflow
// moves to Detail.
const MaxSentence = 110

// Separator is the middle dot between the sentence and its columns.
const Separator = " · "

// Event is the narrate view of an events row. CostUSD is the sum of the
// event's ledger rows when the caller has one: a JSON number or string,
// or null when a ledger row is unpriced. When absent the payload's
// cost_usd is used.
type Event struct {
	Seq      int64           `json:"seq"`
	TS       time.Time       `json:"ts"`
	Actor    string          `json:"actor"`
	Verb     events.Verb     `json:"verb"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entity_id"`
	Payload  map[string]any  `json:"payload"`
	CostUSD  json.RawMessage `json:"cost_usd,omitempty"`
}

// FromEvent converts a stored event.
func FromEvent(e events.Event) Event {
	ev := Event{Seq: e.Seq, TS: e.TS, Actor: e.Actor, Verb: e.Verb, Entity: e.Entity, EntityID: e.EntityID}
	_ = json.Unmarshal(e.Payload, &ev.Payload)
	if ev.Payload == nil {
		ev.Payload = map[string]any{}
	}
	return ev
}

// Row is one rendered line: the sentence plus its two columns.
type Row struct {
	Seq      int64       `json:"seq,omitempty"`
	Actor    string      `json:"actor"`
	Verb     events.Verb `json:"verb"`
	Sentence string      `json:"sentence"`
	Detail   string      `json:"detail,omitempty"`
	Cost     string      `json:"cost"`
	Duration string      `json:"duration"`
	At       time.Time   `json:"at"`
	End      time.Time   `json:"end,omitempty"`
	Unread   bool        `json:"unread"`
	Burst    int         `json:"burst"`
	Rows     []Row       `json:"rows,omitempty"`
	Entity   string      `json:"entity,omitempty"`
	EntityID string      `json:"entity_id,omitempty"`
	Error    bool        `json:"error"`

	payloadRef map[string]any
	source     string
	reason     string
	costKnown  bool
	costUnpr   bool
	costValue  float64
	bursts     bool
	nounSingle string
}

// Text is the row in text form, "sentence · cost · time", with empty
// slots and their separators dropped. The digest, copy to clipboard, the
// phone and the acceptance fixture all use it.
func (r Row) Text() string {
	parts := []string{r.Sentence}
	if r.Cost != "" {
		parts = append(parts, r.Cost)
	}
	switch {
	case r.Duration != "":
		parts = append(parts, r.Duration)
	case r.Burst > 0:
		parts = append(parts, Clock(r.At)+" to "+Clock(r.End))
	case !r.At.IsZero():
		parts = append(parts, Clock(r.At))
	}
	return strings.Join(parts, Separator)
}

// Surface is the past-tense word for each verb.
var Surface = map[events.Verb]string{
	events.Sighted: "sighted", events.PassedGate: "passed", events.FailedGate: "rejected", events.Scouted: "rated",
	events.Started: "started", events.Finished: "finished", events.Attacked: "attacked", events.Synthesised: "scored",
	events.Promoted: "promoted", events.Vetoed: "vetoed", events.CooledDown: "cooled down", events.Released: "released",
	events.Retried: "retried", events.Errored: "failed", events.Cancelled: "cancelled", events.ToppedUp: "topped up",
	events.Stopped: "stopped", events.Resumed: "resumed",
	events.Gated: "gated", events.Approved: "approved", events.Rejected: "rejected", events.Proposed: "proposed",
	events.Paused: "paused", events.OpenedPR: "opened a pull request", events.Reordered: "moved",
	events.Interrupted: "interrupted", events.Switched: "moved",
}

// costable lists the verbs whose event can carry ledger rows; the others
// print a blank cost, never "$0.00".
var costable = map[events.Verb]bool{
	events.Scouted: true, events.Finished: true, events.Attacked: true, events.Synthesised: true,
	events.Retried: true, events.Errored: true,
}

// Priority lists the verbs the tape's Priority tab shows.
var Priority = map[events.Verb]bool{
	events.Errored: true, events.CooledDown: true, events.Released: true, events.Retried: true,
	events.Cancelled: true, events.ToppedUp: true, events.Stopped: true, events.Resumed: true,
	events.Finished: true, events.Gated: true, events.Paused: true, events.OpenedPR: true,
	events.Interrupted: true, events.Switched: true,
}

// RenderAll renders every event that has a verb, in the order given.
func RenderAll(evs []Event) []Row {
	out := make([]Row, 0, len(evs))
	for _, ev := range evs {
		if ev.Verb == "" {
			continue
		}
		out = append(out, Render(ev))
	}
	return out
}

// Render produces the row for one event.
func Render(ev Event) Row {
	p := payload(ev.Payload)
	r := Row{Seq: ev.Seq, Verb: ev.Verb, At: ev.TS.UTC(), Entity: ev.Entity, EntityID: ev.EntityID, payloadRef: ev.Payload}
	r.Actor = actorOf(ev, p)
	subj := subjectOf(ev, p)

	var core, sep, outcome, detail string
	sep = " ("
	// A theme's events carry their whole sentence (core/internal/themes, the
	// worker's theme_draft): found, drafted, adopted, dismissed, weakening,
	// invalidated, back to active.
	if (ev.Entity == EntityTheme || ev.Entity == EntityPortfolioReview) && p.str("line") != "" {
		r.Sentence, r.Detail = assemble(strings.TrimSuffix(p.str("line"), "."), "", "", "")
		return r
	}
	switch ev.Verb {
	case events.Sighted:
		core = fmt.Sprintf("%s sighted %s", r.Actor, subj)
		var parts []string
		if liq, ok := p.num("liquidity_usd"); ok {
			parts = append(parts, "liquidity "+FormatUSDCompact(liq))
		}
		if age, ok := p.num("age_days"); ok {
			parts = append(parts, "age "+ageWord(age))
		} else if a := p.str("age"); a != "" {
			parts = append(parts, "age "+a)
		}
		outcome = strings.Join(parts, ", ")
		r.bursts, r.nounSingle = true, "idea"
	case events.PassedGate:
		core = fmt.Sprintf("%s passed %s", r.Actor, subj)
		if n, ok := p.num("passed"); ok {
			total := 16.0
			if t, ok := p.num("total"); ok {
				total = t
			}
			outcome = fmt.Sprintf("%d of %d checks", int(n), int(total))
			if w, ok := p.num("warnings"); ok && w > 0 {
				outcome += ", " + plural(int(w), "warning")
			}
		}
	case events.FailedGate:
		core = fmt.Sprintf("%s rejected %s", r.Actor, subj)
		check := checkWord(p)
		r.reason = check
		r.source = p.first("source", "feed")
		r.bursts, r.nounSingle = true, "idea"
		unit := p.str("unit")
		if v, ok := p.num("value"); ok {
			outcome = check + " " + quantity(v, unit)
			if m, ok := p.num("min"); ok {
				outcome += ", minimum " + quantity(m, unit)
			} else if m, ok := p.num("max"); ok {
				outcome += ", maximum " + quantity(m, unit)
			}
		} else if reason := p.str("reason"); reason != "" {
			outcome = reasonText(reason)
		} else {
			outcome = check
		}
	case events.Scouted:
		if s, ok := p.num("score"); ok {
			core = fmt.Sprintf("%s rated %s %s", r.Actor, subj, Band(s))
			outcome = Score(s)
			r.reason = Band(s)
		} else {
			core = fmt.Sprintf("%s rated %s %s", r.Actor, subj, p.or("n/a", "band"))
			r.reason = p.or("n/a", "band")
		}
		r.bursts, r.nounSingle = true, "idea"
	case events.Started:
		if ev.Entity == entityWorkflowRun {
			core = fmt.Sprintf("%s started %s", r.Actor, workflowOf(p, subj))
			var parts []string
			if n, ok := p.num("stages"); ok {
				parts = append(parts, plural(int(n), "stage"))
			}
			if b, ok := p.num("budget_usd"); ok {
				parts = append(parts, "budget "+FormatUSD(b))
			}
			outcome = strings.Join(parts, ", ")
			break
		}
		core = fmt.Sprintf("%s started deep dive %s on %s", r.Actor, bundleOf(ev, p), subj)
		var parts []string
		if n, ok := p.num("roles"); ok {
			parts = append(parts, plural(int(n), "analyst"))
		}
		if b, ok := p.num("budget_usd"); ok {
			parts = append(parts, "budget "+FormatUSD(b))
		}
		outcome = strings.Join(parts, ", ")
	case events.Finished:
		if ev.Entity == entityWorkflowRun {
			core = fmt.Sprintf("%s finished %s", r.Actor, workflowOf(p, subj))
			if s, ok := p.num("spent_usd"); ok {
				outcome = "spent " + FormatUSD(s)
			}
			break
		}
		core = bundlePrefix(ev, p, r.Actor, subj) + " finished"
		sep = ": "
		var parts []string
		if n, ok := p.num("roles"); ok {
			parts = append(parts, plural(int(n), "analyst"))
		}
		if u, ok := p.num("upheld"); ok && u > 0 {
			if int(u) == 1 {
				parts = append(parts, "1 contrarian attack upheld")
			} else {
				parts = append(parts, fmt.Sprintf("%d contrarian attacks upheld", int(u)))
			}
		}
		if s, ok := p.num("score"); ok {
			parts = append(parts, fmt.Sprintf("score %d", int(math.Round(s))))
		}
		outcome = strings.Join(parts, ", ")
	case events.Attacked:
		core = fmt.Sprintf("%s attacked the %s claim on %s", r.Actor, p.or("n/a", "claim"), subj)
		outcome = p.str("verdict")
	case events.Synthesised:
		if s, ok := p.num("score"); ok {
			core = fmt.Sprintf("%s scored %s %s", r.Actor, subj, Score(s))
		} else {
			core = fmt.Sprintf("%s scored %s", r.Actor, subj)
		}
		var parts []string
		if d := p.str("direction"); d != "" {
			parts = append(parts, d)
		}
		if c := confidenceOf(p); c != "" {
			parts = append(parts, c)
		}
		outcome = strings.Join(parts, ", ")
	case events.Promoted:
		core = fmt.Sprintf("%s promoted %s to %s", r.Actor, subj, p.or("watchlist", "stage", "to"))
	case events.Vetoed:
		core = fmt.Sprintf("%s vetoed %s", r.Actor, subj)
		if note := p.first("note", "reason"); note != "" {
			outcome = "note: " + note
		}
	case events.CooledDown:
		m, _ := p.num("minutes")
		core = fmt.Sprintf("%s cooled down for %d min", r.Actor, int(m))
		outcome = responses(p)
	case events.Released:
		prov := providerOf(ev, p)
		if r.Actor == events.ActorYou {
			core = fmt.Sprintf("You released %s from cooldown", prov)
			if e, ok := p.num("early_min"); ok && e > 0 {
				outcome = fmt.Sprintf("%d min early", int(e))
			}
		} else {
			core = fmt.Sprintf("%s released %s", r.Actor, prov)
			outcome = "cooldown ended"
		}
	case events.Retried:
		if step := p.str("step"); step != "" {
			// Try this step again: the operator queued one step a second time (api/retry.go)
			core = fmt.Sprintf("%s queued %s again for %s", r.Actor, p.or("a step", "what"), subj)
			outcome = p.str("expected")
			break
		}
		core = fmt.Sprintf("%s retried on %s after %s %s", r.Actor, events.ProviderName(p.str("provider")),
			events.ProviderName(p.str("failed_provider")), codeOf(p))
		outcome = p.str("result")
		r.source = events.ProviderName(p.str("provider")) + "|" + events.ProviderName(p.str("failed_provider")) + "|" + codeOf(p)
		r.reason = p.str("result")
		r.bursts, r.nounSingle = true, "run"
	case events.Errored:
		r.Error = true
		if ev.Entity == entityWorkflowRun {
			core = fmt.Sprintf("%s failed %s", r.Actor, workflowOf(p, subj))
			if at := p.str("failed_at"); at != "" {
				core += " at " + at
			}
			outcome = p.first("cause", "error")
			break
		}
		if ev.Entity == "bundle" || strings.HasPrefix(r.Actor, deepDiveActor) {
			outcome = p.first("cause", "error")
			at := p.first("failed_at", "role")
			if at == "" {
				// rows written before the role was recorded: the synthesis step
				// names itself in its error, anything else failed in research
				at = "research"
				if strings.HasPrefix(outcome, "synthesis") {
					at = "synthesis"
				}
			}
			if at == "synthesis" {
				core = bundlePrefix(ev, p, r.Actor, subj) + " failed while writing the report"
			} else {
				core = fmt.Sprintf("%s failed at %s", bundlePrefix(ev, p, r.Actor, subj), at)
			}
			detail = bundleCostNote(p)
		} else {
			if t, ok := p.num("turns"); ok {
				core = fmt.Sprintf("%s failed on %s after %s", r.Actor, subj, plural(int(t), "turn"))
			} else {
				core = fmt.Sprintf("%s failed on %s", r.Actor, subj)
			}
			phrase := shortPhrase(providerPhrase(p))
			outcome = strings.TrimSpace(events.ProviderName(p.str("provider")) + " " + codeOf(p) + " " + phrase)
			if p.str("provider") == "" {
				// a job the worker stopped itself (its wall clock limit) has no
				// provider and no status code: the phrase stands alone
				code := codeOf(p)
				if code == "error" && phrase != "" {
					code = ""
				}
				outcome = strings.TrimSpace(code + " " + phrase)
			}
			detail = RunError(r.Actor, p)
		}
	case events.Cancelled:
		if ev.Entity == entityWorkflowRun {
			core = fmt.Sprintf("%s ended %s", r.Actor, workflowOf(p, subj))
			outcome = p.str("reason")
			break
		}
		core = fmt.Sprintf("%s cancelled job %s on %s", r.Actor, jobOf(ev, p), subj)
		if n, ok := p.num("queued_min"); ok {
			outcome = fmt.Sprintf("queued %d min", int(n))
		}
	case events.Reordered:
		// the queue page (api/queue.go): the operator moved a queued job
		what := p.or("job "+jobOf(ev, p), "what")
		switch p.str("action") {
		case "back":
			core = fmt.Sprintf("%s put %s on %s back where it was in the queue", r.Actor, what, subj)
		case "restored":
			core = fmt.Sprintf("%s put %s on %s back in the queue", r.Actor, what, subj)
		default:
			core = fmt.Sprintf("%s moved %s on %s to the front of the queue", r.Actor, what, subj)
		}
		outcome = p.str("place")
	case events.Interrupted:
		// worker/worker/shutdown.py: a restart (a deploy, a crash) stopped the
		// job mid-session and it went back in line in its old place, no
		// attempt counted; a deep dive keeps the roles that finished
		core = fmt.Sprintf("%s on %s interrupted by a restart, picked up again", queue.Title(p.str("kind")), subj)
		if n, ok := p.num("sessions"); ok && n > 0 {
			outcome = plural(int(n), "AI session") + " to run again"
		}
	case events.Switched:
		core, outcome = switchedRow(r.Actor, p)
	case events.ToppedUp:
		a, _ := p.num("amount_usd")
		core = fmt.Sprintf("%s topped up %s by %s", r.Actor, providerOf(ev, p), FormatUSD(a))
		if b, ok := p.num("balance_usd"); ok {
			outcome = "balance " + FormatUSD(b)
		}
	case events.Stopped:
		if ev.EntityID == "trading_halt" {
			core = fmt.Sprintf("%s halted trading", r.Actor)
			outcome = p.first("reason")
			break
		}
		if ev.Entity == "policy_version" {
			core = fmt.Sprintf("%s moved trading to %s mode", r.Actor, p.or("paper", "mode"))
			outcome = p.first("note")
			break
		}
		if r.Actor == events.ActorBudget {
			core = "Budget stopped everything"
			cap, _ := p.num("cap_usd")
			spent, _ := p.num("spent_usd")
			outcome = fmt.Sprintf("daily cap %s reached, %s spent", FormatUSD(cap), FormatUSD(spent))
		} else {
			core = fmt.Sprintf("%s stopped everything", r.Actor)
			running, _ := p.num("running")
			queued, _ := p.num("queued")
			outcome = fmt.Sprintf("%d running cancelled, %d queued dropped", int(running), int(queued))
		}
	case events.Resumed:
		if ev.Entity == EntityControls {
			core, outcome = controlsRow(r.Actor, false, p)
			break
		}
		if ev.EntityID == "trading_halt" {
			core = fmt.Sprintf("%s lifted the trading halt", r.Actor)
			outcome = p.first("reason")
			break
		}
		if ev.Entity == "policy_version" {
			core = fmt.Sprintf("%s moved trading to %s mode", r.Actor, p.or("live", "mode"))
			outcome = p.first("note")
			break
		}
		core = fmt.Sprintf("%s resumed everything", r.Actor)
		if q, ok := p.num("queued"); ok {
			outcome = fmt.Sprintf("%d queued", int(q))
		}
	case events.Gated:
		if ev.Entity == EntityCandidate {
			core, outcome = signoffRow(r.Actor, ev.Verb, subj, p)
			break
		}
		core = fmt.Sprintf("%s is waiting on your approval for %s", r.Actor, workflowOf(p, subj))
		var parts []string
		if st := p.str("stage"); st != "" && st != "gate" {
			parts = append(parts, "stage "+st)
		}
		if e := p.str("expires_at"); e != "" {
			if t, err := time.Parse(time.RFC3339Nano, e); err == nil {
				parts = append(parts, "expires "+t.UTC().Format("2 Jan 15:04"))
			}
		}
		outcome = strings.Join(parts, ", ")
	case events.Approved, events.Rejected:
		if ev.Entity == EntityCandidate {
			core, outcome = signoffRow(r.Actor, ev.Verb, subj, p)
			break
		}
		word := "approved"
		if ev.Verb == events.Rejected {
			word = "rejected"
		}
		if p.str("kind") == "topup" {
			core = fmt.Sprintf("%s %s the top up for %s", r.Actor, word, workflowOf(p, subj))
		} else {
			core = fmt.Sprintf("%s %s %s", r.Actor, word, workflowOf(p, subj))
			if st := p.str("stage"); st != "" && st != "gate" {
				core += " at stage " + st
			}
		}
		outcome = p.first("note")
	case events.Proposed:
		core = fmt.Sprintf("%s proposed %q", r.Actor, p.or("a change", "title"))
		var parts []string
		if m := p.str("metric"); m != "" {
			if d, ok := p.num("expected_delta"); ok {
				parts = append(parts, fmt.Sprintf("%s by %s", m, strconv.FormatFloat(d, 'f', -1, 64)))
			} else {
				parts = append(parts, m)
			}
		}
		if k := p.str("change_kind"); k != "" {
			parts = append(parts, k+" change")
		}
		outcome = strings.Join(parts, ", ")
	case events.Paused:
		if ev.Entity == EntityControls {
			core, outcome = controlsRow(r.Actor, true, p)
			break
		}
		core = fmt.Sprintf("%s paused %s", r.Actor, workflowOf(p, subj))
		spent, okS := p.num("spent_usd")
		budget, okB := p.num("budget_usd")
		if okS && okB {
			outcome = fmt.Sprintf("out of budget, %s of %s spent", FormatUSD(spent), FormatUSD(budget))
		} else {
			outcome = "out of budget"
		}
		if st := p.str("stage"); st != "" {
			outcome += ", next stage " + st
		}
	case events.OpenedPR:
		if n, ok := p.num("pr_number"); ok && n > 0 {
			core = fmt.Sprintf("%s opened pull request #%d for %s", r.Actor, int(n), workflowOf(p, subj))
		} else {
			core = fmt.Sprintf("%s opened a pull request for %s", r.Actor, workflowOf(p, subj))
		}
		if v := p.str("eval_verdict"); v != "" {
			outcome = "eval " + v
		}
		detail = p.str("pr_url")
	default:
		core = fmt.Sprintf("%s %s %s", r.Actor, string(ev.Verb), subj)
	}

	r.Sentence, r.Detail = assemble(core, sep, outcome, detail)

	// cost column
	// a retry you queued has spent nothing yet: its row prints a blank cost, never "unpriced"
	if costable[ev.Verb] && ev.Entity != entityWorkflowRun && !(ev.Verb == events.Retried && p.str("step") != "") {
		v, known, unpriced := costOf(ev, p)
		r.costKnown, r.costUnpr, r.costValue = known, unpriced, v
		switch {
		case unpriced:
			r.Cost = "unpriced"
		case known:
			r.Cost = FormatUSD(v)
		}
	}
	// time column: a duration for finished, failed and cancelled rows
	if d, ok := p.num("duration_s"); ok && (ev.Verb == events.Finished || ev.Verb == events.Errored || ev.Verb == events.Cancelled) {
		r.Duration = FormatDuration(time.Duration(d * float64(time.Second)))
	}
	return r
}

// RunError is the two-sentence form for the disclosure and the Run page:
// "{Actor} stopped after {n} turns: {provider} returned {code} {phrase}.
// {Retry clause}."
func RunError(actor string, p payload) string {
	turns, _ := p.num("turns")
	first := fmt.Sprintf("%s stopped after %s: %s returned %s %s.", actor, plural(int(turns), "turn"),
		events.ProviderName(p.str("provider")), codeOf(p), providerPhrase(p))
	clause := retryClause(p)
	if clause == "" {
		return first
	}
	return first + " " + clause + "."
}

// providerPhrase is the provider's own error message (payload
// provider_message; rows written before the rename carry phrase), first
// letter lowercased, whole.
func providerPhrase(p payload) string {
	s := strings.TrimSpace(p.first("provider_message", "phrase", "error"))
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToLower(string(r)) + s[n:]
}

// shortPhrase is the sentence form of the provider's message: the first 40
// runes cut back to the last space, with no ellipsis.
func shortPhrase(s string) string {
	runes := []rune(s)
	if len(runes) <= 40 {
		return s
	}
	cut := string(runes[:40])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut)
}

func retryClause(p payload) string {
	retry, ok := p["retry"].(map[string]any)
	if !ok {
		if p.truthy("all_cooldown") {
			return "No retry: every provider in policy is on cooldown"
		}
		return ""
	}
	rp := payload(retry)
	n, _ := rp.num("count")
	if n == 0 {
		n = 1
	}
	prov := events.ProviderName(rp.str("provider"))
	if rp.str("result") == "succeeded" {
		cost := ""
		if c, ok := rp.num("cost_usd"); ok {
			cost = " (" + FormatUSD(c) + ")"
		}
		if int(n) == 1 {
			return fmt.Sprintf("Retried once on %s, succeeded%s", prov, cost)
		}
		return fmt.Sprintf("Retried %d times on %s, succeeded%s", int(n), prov, cost)
	}
	if int(n) == 1 {
		return fmt.Sprintf("Retried once on %s, failed", prov)
	}
	return fmt.Sprintf("Retried %d times on %s, failed", int(n), prov)
}

// bundleCostNote is the disclosure under a failed bundle: what the failed
// turns cost against what the roles cost.
func bundleCostNote(p payload) string {
	roles, ok := p.num("roles_cost_usd")
	if !ok {
		return ""
	}
	failed, _ := p.num("failed_cost_usd")
	if failed == 0 {
		return fmt.Sprintf("Nothing charged for the failed turns; roles cost %s.", FormatUSD(roles))
	}
	return fmt.Sprintf("The failed turns cost %s; roles cost %s.", FormatUSD(failed), FormatUSD(roles))
}

// assemble joins the core and the outcome and enforces the length rule:
// over MaxSentence runes the outcome moves to the detail, and a core that
// is still too long is cut at a word with the full text in the detail.
func assemble(core, sep, outcome, detail string) (string, string) {
	closer := ""
	if sep == " (" {
		closer = ")"
	}
	sentence := core
	if outcome != "" {
		sentence = core + sep + outcome + closer
	}
	if utf8.RuneCountInString(sentence) <= MaxSentence {
		return sentence, detail
	}
	if outcome != "" {
		detail = joinDetail(upperFirst(outcome)+".", detail)
	}
	if utf8.RuneCountInString(core) <= MaxSentence {
		return core, detail
	}
	full := core
	runes := []rune(core)
	cut := string(runes[:MaxSentence])
	if i := strings.LastIndex(cut, " "); i > 60 {
		cut = cut[:i]
	}
	return cut, joinDetail(full+".", detail)
}

func joinDetail(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}

// payload helpers

type payload map[string]any

func (p payload) str(k string) string {
	switch v := p[k].(type) {
	case string:
		return v
	case float64:
		return trimFloat(v, 3)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// first returns the first non-empty string among keys.
func (p payload) first(keys ...string) string {
	for _, k := range keys {
		if v := p.str(k); v != "" {
			return v
		}
	}
	return ""
}

// strs is a list of strings (a JSON array) under k.
func (p payload) strs(k string) []string {
	var out []string
	if xs, ok := p[k].([]any); ok {
		for _, x := range xs {
			if v, ok := x.(string); ok && v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// or is first with a default.
func (p payload) or(def string, keys ...string) string {
	if v := p.first(keys...); v != "" {
		return v
	}
	return def
}

func (p payload) num(k string) (float64, bool) {
	switch v := p[k].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	}
	return 0, false
}

func (p payload) truthy(k string) bool {
	switch v := p[k].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

// actorOf is the actor column, or the verb's default when the row was
// written with Mandate default.
func actorOf(ev Event, p payload) string {
	a := ev.Actor
	if a != "" && a != events.ActorMandate {
		if ev.Verb == events.CooledDown || ev.Verb == events.ToppedUp {
			if strings.EqualFold(a, ev.EntityID) || strings.EqualFold(a, p.str("provider")) {
				return events.ProviderName(a)
			}
		}
		// rows stored with the old actor word ("Bundle #b142 on $PEPE") read as a deep dive
		if rest, ok := strings.CutPrefix(a, legacyBundleActor); ok {
			return deepDiveActor + rest
		}
		if a == events.ActorScout {
			return actorScreen
		}
		return a
	}
	switch ev.Verb {
	case events.Sighted:
		return p.or("Feed", "feed", "source")
	case events.PassedGate, events.FailedGate:
		return events.ActorGate
	case events.Scouted:
		return actorScreen
	case events.Started:
		return events.ActorScheduler
	case events.Finished:
		return bundlePrefix(ev, p, "", subjectOf(ev, p))
	case events.Attacked:
		return "Contrarian"
	case events.Synthesised:
		return events.ActorSynthesis
	case events.CooledDown, events.ToppedUp:
		return providerOf(ev, p)
	case events.Retried, events.Errored:
		if ev.Entity == "bundle" {
			return bundlePrefix(ev, p, "", subjectOf(ev, p))
		}
		return titleRole(p.str("role"))
	case events.Interrupted:
		return events.ActorScheduler
	case events.Switched:
		return events.ActorBudget
	case events.Cancelled, events.Released:
		if p.str("actor") == "console" {
			return events.ActorYou
		}
		return events.ActorScheduler
	case events.Stopped:
		if p.str("actor") == "budget" {
			return events.ActorBudget
		}
		return events.ActorYou
	case events.Gated, events.Paused, events.Proposed, events.OpenedPR:
		return "Workflow"
	case events.Approved, events.Rejected:
		if by := p.str("decided_by"); by == "auto" {
			return "Workflow"
		}
		return events.ActorYou
	}
	return events.ActorYou
}

// entityWorkflowRun is the entity on the workflow engine's run rows.
const entityWorkflowRun = "workflow_run"

// workflowOf names a workflow run: "the improve run", or "the research run
// on $PEPE" when the run has a subject.
func workflowOf(p payload, subj string) string {
	name := p.str("workflow")
	if name == "" {
		return subj
	}
	if s := p.first("subject_name"); s != "" {
		return fmt.Sprintf("the %s run on %s", name, s)
	}
	return fmt.Sprintf("the %s run", name)
}

// subjectOf is the subject as the sentence names it: the payload's display
// string, else a ticker with "$", else a name, else a shortened id.
func subjectOf(ev Event, p payload) string {
	if s := p.first("subject", "subject_name", "name"); s != "" {
		return s
	}
	if ev.Entity == "subject" || ev.Entity == "candidate" {
		if isTicker(ev.EntityID) {
			return "$" + ev.EntityID
		}
	}
	if id := p.str("identifier"); id != "" {
		return shortID(id)
	}
	if isTicker(ev.EntityID) {
		return "$" + ev.EntityID
	}
	return "n/a"
}

func isTicker(s string) bool {
	if s == "" || len(s) > 10 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func bundleOf(ev Event, p payload) string {
	b := p.str("bundle")
	if b == "" && ev.Entity == "bundle" {
		b = ev.EntityID
	}
	if b == "" {
		b = p.str("bundle_id")
	}
	if b == "" {
		return "n/a"
	}
	b = strings.TrimPrefix(b, "#")
	return "#" + shortID(b)
}

// deepDiveActor opens a deep dive's own row: "Deep dive #b142 on $PEPE".
// legacyBundleActor is the same row as older events stored it.
const (
	deepDiveActor     = "Deep dive "
	legacyBundleActor = "Bundle " // words-ok: the stored actor word, read and rewritten by actorOf
	// actorScreen is the Scout agent as the screen names it.
	actorScreen = "Initial screen"
)

// bundlePrefix is "Deep dive #b142 on $PEPE", from the actor column when it
// already carries it.
func bundlePrefix(ev Event, p payload, actor, subj string) string {
	if strings.HasPrefix(actor, deepDiveActor) {
		return actor
	}
	if rest, ok := strings.CutPrefix(actor, legacyBundleActor); ok {
		return deepDiveActor + rest
	}
	return fmt.Sprintf("Deep dive %s on %s", bundleOf(ev, p), subj)
}

func jobOf(ev Event, p payload) string {
	j := p.str("job")
	if j == "" && ev.Entity == "job" {
		j = ev.EntityID
	}
	if j == "" {
		return "n/a"
	}
	return "#" + shortID(strings.TrimPrefix(j, "#"))
}

func providerOf(ev Event, p payload) string {
	if v := p.str("provider"); v != "" {
		return events.ProviderName(v)
	}
	if ev.Entity == "provider" {
		return events.ProviderName(ev.EntityID)
	}
	return "n/a"
}

func codeOf(p payload) string {
	if c, ok := p.num("code"); ok && c > 0 {
		return strconv.Itoa(int(c))
	}
	if s := p.str("code"); s != "" {
		return s
	}
	return "error"
}

// responses is "(three 529 responses)" or the provider's phrase when the
// cooldown has no status code.
func responses(p payload) string {
	n, _ := p.num("count")
	if n == 0 {
		n = 1
	}
	if c, ok := p.num("code"); ok && c > 0 {
		word := "responses"
		if int(n) == 1 {
			word = "response"
		}
		return fmt.Sprintf("%s %d %s", countWord(int(n)), int(c), word)
	}
	if phrase := p.first("phrase", "reason"); phrase != "" {
		return reasonText(phrase)
	}
	return ""
}

func confidenceOf(p payload) string {
	switch v := p["confidence"].(type) {
	case string:
		return v
	case float64:
		return ConfidenceWord(v)
	}
	return ""
}

// checkWord is the gate check as a plain word: "liquidity_usd" to
// "liquidity", from the check field or the prefix of the reason.
func checkWord(p payload) string {
	c := p.str("check")
	if c == "" {
		if reason := p.str("reason"); reason != "" {
			c = reason
			if i := strings.Index(reason, ":"); i > 0 {
				c = reason[:i]
			}
		}
	}
	c = strings.TrimSpace(c)
	for _, suffix := range []string{"_usd", "_days", "_pct", "_share", "_90d"} {
		c = strings.TrimSuffix(c, suffix)
	}
	c = strings.ReplaceAll(c, "_", " ")
	if c == "" {
		return "check"
	}
	return c
}

// reasonText trims a stored reason to its explanation, past the "check:"
// prefix, so an old row still reads.
func reasonText(reason string) string {
	if i := strings.Index(reason, ": "); i > 0 && i < 40 {
		reason = reason[i+2:]
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 70 {
		runes := []rune(reason)
		reason = strings.TrimSpace(string(runes[:70]))
	}
	return reason
}

func quantity(v float64, unit string) string {
	switch unit {
	case "usd":
		return FormatUSDCompact(v)
	case "days":
		return trimFloat(v, 1) + " days"
	case "pct":
		return trimFloat(v, 1) + "%"
	case "share":
		return trimFloat(v*100, 0) + "%"
	}
	return trimFloat(v, 2)
}

func ageWord(days float64) string {
	if days < 1 {
		return fmt.Sprintf("%d h", int(math.Round(days*24)))
	}
	return fmt.Sprintf("%d d", int(math.Round(days)))
}

// costOf resolves the ledger sum: the top-level cost first, then the
// payload. A null in either, or unpriced true, means a ledger row is
// unpriced.
func costOf(ev Event, p payload) (float64, bool, bool) {
	if p.truthy("unpriced") {
		return 0, false, true
	}
	if len(ev.CostUSD) > 0 {
		s := strings.TrimSpace(string(ev.CostUSD))
		if s == "null" {
			return 0, false, true
		}
		s = strings.Trim(s, `"`)
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, true, false
		}
		return 0, false, true
	}
	if raw, present := p["cost_usd"]; present {
		if raw == nil {
			return 0, false, true
		}
		if f, ok := p.num("cost_usd"); ok {
			return f, true, false
		}
	}
	return 0, false, true
}

// Message is the JSON an SSE message carries: the stored row plus the
// rendered sentence and the enum version.
func Message(e events.Event) map[string]any {
	m := map[string]any{
		"seq": e.Seq, "ts": e.TS, "topic": e.Topic, "entity": e.Entity, "entity_id": e.EntityID,
		"payload": e.Payload, "actor": e.Actor, "verb": e.Verb, "sentence": "", "enum_version": EnumVersion,
	}
	if e.Verb != "" {
		r := Render(FromEvent(e))
		m["actor"] = r.Actor
		m["sentence"] = r.Sentence
		m["detail"] = r.Detail
		m["cost"] = r.Cost
		m["duration"] = r.Duration
		m["text"] = r.Text()
		m["error"] = r.Error
	}
	return m
}
