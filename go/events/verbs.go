package events

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Verb is the closed enum of things the harness narrates. The surface word
// and the sentence template for each live in core/internal/narrate; the
// check constraint in migration 0040_provider_fallback.sql (first set by 0007, then 0023, 0029 and 0031)
// lists the same values.
// A new row type is born here and in a migration, never as free text.
type Verb string

const (
	Sighted     Verb = "sighted"
	PassedGate  Verb = "passed_gate"
	FailedGate  Verb = "failed_gate"
	Scouted     Verb = "scouted"
	Started     Verb = "started"
	Finished    Verb = "finished"
	Attacked    Verb = "attacked"
	Synthesised Verb = "synthesised"
	Promoted    Verb = "promoted"
	Vetoed      Verb = "vetoed"
	CooledDown  Verb = "cooled_down"
	Released    Verb = "released"
	Retried     Verb = "retried"
	Errored     Verb = "errored"
	Cancelled   Verb = "cancelled"
	ToppedUp    Verb = "topped_up"
	Stopped     Verb = "stopped"
	Resumed     Verb = "resumed"

	// The workflow verbs, migration 0023.
	Gated    Verb = "gated"
	Approved Verb = "approved"
	Rejected Verb = "rejected"
	Proposed Verb = "proposed"
	Paused   Verb = "paused"
	OpenedPR Verb = "opened_pr"

	// The queue verb, migration 0029: the operator moved a queued job.
	Reordered Verb = "reordered"

	// Migration 0031: a restart stopped a job and it went back in line.
	Interrupted Verb = "interrupted"

	// Migration 0040: a stage moved to another AI service because the one
	// before it in a step's list reached its own cap.
	Switched Verb = "switched"
)

// Verbs lists every member, in the order of the narration skill's table.
var Verbs = []Verb{
	Sighted, PassedGate, FailedGate, Scouted, Started, Finished, Attacked, Synthesised,
	Promoted, Vetoed, CooledDown, Released, Retried, Errored, Cancelled, ToppedUp, Stopped, Resumed,
	Gated, Approved, Rejected, Proposed, Paused, OpenedPR, Reordered, Interrupted, Switched,
}

// EnumVersion is the migration that owns the verb set; the SSE stream
// carries it so a client built against another set can tell.
const EnumVersion = "0040"

// Actors used by the Go side. Roles, feeds, providers and bundles compose
// their own actor strings.
const (
	ActorHarness   = "harness"
	ActorGate      = "Gate"
	ActorScout     = "Scout"
	ActorScheduler = "Scheduler"
	ActorSynthesis = "Synthesis"
	ActorYou       = "You"
	ActorBudget    = "Budget"
)

// Valid reports whether v is a member of the enum.
func Valid(v Verb) bool {
	for _, k := range Verbs {
		if k == v {
			return true
		}
	}
	return false
}

// VerbFor maps a topic plus its payload to a verb, for callers that still
// speak topics. Topics with no row (evidence.added, execute_tool,
// run.started, job.claimed) return "".
func VerbFor(topic string, payload map[string]any) Verb {
	str := func(k string) string {
		v, _ := payload[k].(string)
		return v
	}
	truthy := func(k string) bool {
		switch v := payload[k].(type) {
		case bool:
			return v
		case string:
			return v == "true"
		}
		return false
	}
	switch topic {
	case "gate.decided":
		if truthy("passed") {
			return PassedGate
		}
		return FailedGate
	case "scout.verdict":
		return Scouted
	case "bundle.started":
		return Started
	case "report.scored":
		return Synthesised
	case "subject.status":
		switch str("to") {
		case "watchlist", "promoted", "position":
			return Promoted
		case "dropped", "exited":
			return Vetoed
		}
	case "provider.cooldown":
		if truthy("available") {
			return Released
		}
		return CooledDown
	case "kill_switch":
		if truthy("value") {
			return Stopped
		}
		return Resumed
	case "bundle.finished", "job.finished":
		switch str("status") {
		case "done":
			if topic == "bundle.finished" {
				return Finished
			}
		case "failed":
			return Errored
		case "cancelled":
			return Cancelled
		}
	case "run.finished":
		if str("status") == "failed" && str("role") != "" {
			return Errored
		}
	}
	return ""
}

// ProviderName is the provider as the operator names it in policy, with
// the capitalisation the sentences use.
func ProviderName(id string) string {
	switch strings.ToLower(id) {
	case "anthropic":
		return "Anthropic"
	case "deepseek":
		return "DeepSeek"
	case "google", "gemini":
		return "Gemini"
	case "":
		return "n/a"
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

// EmitAs writes one event with its actor and verb. Errors are logged, never
// fatal: an event is a trace, not state. A verb outside the enum is dropped
// to "" rather than failing the insert on the check constraint.
func EmitAs(ctx context.Context, pool *pgxpool.Pool, actor string, verb Verb, topic, entity, entityID string, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	if actor == "" {
		actor = ActorHarness
	}
	var v *string
	if verb != "" {
		if !Valid(verb) {
			log.Printf("events: %s: verb %q is not in the enum, dropped", topic, verb)
		} else {
			s := string(verb)
			v = &s
		}
	}
	b, _ := json.Marshal(payload)
	if _, err := pool.Exec(ctx, `insert into events (topic, entity, entity_id, payload, actor, verb) values ($1, $2, $3, $4, $5, $6)`,
		topic, entity, entityID, b, actor, v); err != nil {
		log.Printf("events: %s: %v", topic, err)
		return
	}
	notify()
}

// bus wakes SSE handlers for messages that are not table rows (the read
// marker) and nudges them when a row lands, so a tab sees it inside the
// poll interval.
type message struct {
	Name string
	Data any
}

var bus = struct {
	mu   sync.Mutex
	subs map[chan message]struct{}
}{subs: map[chan message]struct{}{}}

func subscribe() (chan message, func()) {
	ch := make(chan message, 8)
	bus.mu.Lock()
	bus.subs[ch] = struct{}{}
	bus.mu.Unlock()
	return ch, func() {
		bus.mu.Lock()
		delete(bus.subs, ch)
		bus.mu.Unlock()
	}
}

// Broadcast sends a named SSE message to every connected stream in this
// process. The core is one process, so this is enough for a second tab.
func Broadcast(name string, data any) {
	bus.mu.Lock()
	defer bus.mu.Unlock()
	for ch := range bus.subs {
		select {
		case ch <- message{Name: name, Data: data}:
		default:
		}
	}
}

func notify() {
	Broadcast("", nil)
}
