package alerts

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/figures"
)

// Rule is one alert_rules row.
type Rule struct {
	ID       string
	Scope    string
	ScopeID  string
	Type     string
	Params   map[string]float64
	Channel  string
	Cooldown time.Duration
}

// ParseParams keeps the numeric params; anything else is ignored.
func ParseParams(raw []byte) map[string]float64 {
	var m map[string]any
	out := map[string]float64{}
	if json.Unmarshal(raw, &m) != nil {
		return out
	}
	for k, v := range m {
		if f, ok := v.(float64); ok {
			out[k] = f
		}
	}
	return out
}

// Observation is what a rule sees for one subject (a level rule) or one
// event (an edge rule).
type Observation struct {
	SubjectID   string
	Label       string // ticker shown in the message
	State       string // level rules: the current state; "" or "inside" is quiet
	Event       bool   // edge rules: every observation is a transition already
	EventKey    string // edge rules: makes the dedupe key unique per event
	Severity    string
	Title       string
	Body        string
	ThesisID    string
	PredicateID string
	Payload     map[string]any
}

// State is one alert_state row.
type State struct {
	LastState   string
	LastFiredAt *time.Time
}

// Fire is one alert to write.
type Fire struct {
	Rule        Rule
	Obs         Observation
	DedupeKey   string
	StateKey    string
	NewState    string
	ShouldFire  bool
	StateChange bool
}

// StateKey is the alert_state key a level rule tracks per subject.
func StateKey(ruleID, subjectID string) string { return ruleID + ":" + subjectID }

// Quiet states do not fire.
func Quiet(state string) bool { return state == "" || state == "inside" }

// Decide applies the edge trigger and the cooldown. A level observation
// fires only when its state differs from the last recorded one, is not
// quiet, and the cooldown since the last fire has passed; the state is
// recorded either way, so a condition that clears and returns can fire
// again after the cooldown. Edge observations always fire (the event cursor
// guarantees each is seen once) unless the cooldown for that key holds.
func Decide(rule Rule, obs Observation, prev *State, now time.Time) Fire {
	f := Fire{Rule: rule, Obs: obs}
	if obs.Event {
		f.StateKey = StateKey(rule.ID, obs.SubjectID+":"+obs.EventKey)
		f.DedupeKey = rule.ID + ":" + obs.SubjectID + ":" + obs.EventKey
		f.NewState = "fired"
		f.ShouldFire = true
		f.StateChange = true
		if prev != nil && prev.LastFiredAt != nil && rule.Cooldown > 0 && now.Sub(*prev.LastFiredAt) < rule.Cooldown {
			f.ShouldFire = false
		}
		return f
	}
	f.StateKey = StateKey(rule.ID, obs.SubjectID)
	f.DedupeKey = rule.ID + ":" + obs.SubjectID + ":" + obs.State
	f.NewState = obs.State
	last := ""
	if prev != nil {
		last = prev.LastState
	}
	f.StateChange = last != obs.State
	if !f.StateChange || Quiet(obs.State) {
		return f
	}
	if prev != nil && prev.LastFiredAt != nil && rule.Cooldown > 0 && now.Sub(*prev.LastFiredAt) < rule.Cooldown {
		return f
	}
	f.ShouldFire = true
	return f
}

// PriceInput is what price_vs_entry needs for one subject.
type PriceInput struct {
	SubjectID string
	Label     string
	Reference float64 // position average cost, else the watchlist entry price
	RefKind   string  // avg_cost or entry
	Price     float64
}

// PriceVsEntry states: up_<pct> at or past the up threshold, down_<pct> at
// or past the down threshold, inside otherwise.
func PriceVsEntry(rule Rule, in PriceInput) Observation {
	o := Observation{SubjectID: in.SubjectID, Label: in.Label, State: "inside", Severity: "watch"}
	if in.Reference <= 0 || in.Price <= 0 {
		o.State = ""
		return o
	}
	pct := (in.Price - in.Reference) / in.Reference * 100
	up, down := rule.Params["up_pct"], rule.Params["down_pct"]
	switch {
	case up > 0 && pct >= up:
		o.State = fmt.Sprintf("up_%g", up)
	case down > 0 && pct <= -down:
		o.State = fmt.Sprintf("down_%g", down)
		o.Severity = "structural"
	}
	o.Title = fmt.Sprintf("%s %+.1f%% vs %s", in.Label, pct, refName(in.RefKind))
	o.Body = fmt.Sprintf("%s is at %s against a %s of %s (%+.1f%%).", in.Label, money(in.Price), refName(in.RefKind), money(in.Reference), pct)
	o.Payload = map[string]any{"price": in.Price, "reference": in.Reference, "reference_kind": in.RefKind, "pct": pct}
	return o
}

func refName(kind string) string {
	if kind == "avg_cost" {
		return "average cost"
	}
	return "watchlist entry"
}

// LiquidityInput is the newest and the day old liquidity of one subject.
type LiquidityInput struct {
	SubjectID string
	Label     string
	Now       float64
	DayAgo    float64
}

// LiquidityChange states: drained when liquidity fell by down_pct or more
// over 24 hours, inside otherwise.
func LiquidityChange(rule Rule, in LiquidityInput) Observation {
	o := Observation{SubjectID: in.SubjectID, Label: in.Label, State: "inside", Severity: "watch"}
	if in.DayAgo <= 0 {
		o.State = ""
		return o
	}
	pct := (in.Now - in.DayAgo) / in.DayAgo * 100
	down := rule.Params["down_pct"]
	if down <= 0 {
		down = 40
	}
	if pct <= -down {
		o.State = fmt.Sprintf("drained_%g", down)
		o.Severity = "structural"
	}
	o.Title = fmt.Sprintf("%s liquidity %+.0f%% in 24h", in.Label, pct)
	o.Body = fmt.Sprintf("%s pool liquidity moved from %s to %s in a day (%+.1f%%).", in.Label, money(in.DayAgo), money(in.Now), pct)
	o.Payload = map[string]any{"liquidity_now": in.Now, "liquidity_day_ago": in.DayAgo, "pct": pct}
	return o
}

// ScoreInput is a report's score and the previous one for the subject.
type ScoreInput struct {
	SubjectID string
	Label     string
	ReportID  string
	Score     float64
	Previous  float64
	HasPrev   bool
}

// ScoreChange is an edge observation when the score moved by delta or more.
func ScoreChange(rule Rule, in ScoreInput) (Observation, bool) {
	delta := rule.Params["delta"]
	if delta <= 0 {
		delta = 15
	}
	if !in.HasPrev || math.Abs(in.Score-in.Previous) < delta {
		return Observation{}, false
	}
	return Observation{SubjectID: in.SubjectID, Label: in.Label, Event: true, EventKey: "report:" + in.ReportID, Severity: "watch",
		Title:   fmt.Sprintf("%s score %.0f to %.0f", in.Label, in.Previous, in.Score),
		Body:    fmt.Sprintf("The research score for %s moved from %.1f to %.1f.", in.Label, in.Previous, in.Score),
		Payload: map[string]any{"report_id": in.ReportID, "score": in.Score, "previous": in.Previous}}, true
}

// ThesisEvent is one thesis_event row joined to its thesis.
type ThesisEvent struct {
	ID          int64
	ThesisID    string
	SubjectID   string
	Label       string
	Kind        string
	PredicateID string
	Severity    string
	Claim       string
	Headline    string
	// Held: the asset is an open trade with a locked thesis (migration
	// 0043). Its exit is judged on the locked conditions (the exit prompt),
	// so a thesis row's trip or breach is only worth knowing. Research: the
	// thesis is the research (watchlist) scope's.
	Held     bool
	Research bool
	// Figures is what the check compared, one sentence from the event's
	// own reading (figures.Reading); "" when it carried none.
	Figures string
	// Faulty: the same condition is faulty in an open trade's lock
	// (migration 0046), so its trips are not counted and raise nothing.
	Faulty bool
}

// PredicateBreach turns trip, breach and untrip events into edge
// observations; severity comes from the predicate. For a held asset with
// a locked trade thesis it is worth knowing at most: a research thesis
// tripping says the research view changed, never "close the trade".
func PredicateBreach(ev ThesisEvent) (Observation, bool) {
	// one state set on every screen (18 Oct 2026): at risk, broken, back within rule
	var verb string
	switch ev.Kind {
	case "trip":
		verb = "at risk"
	case "breach":
		verb = "broken"
	case "untrip":
		verb = "back within rule"
	default:
		return Observation{}, false
	}
	if ev.Faulty {
		return Observation{}, false
	}
	sev := ev.Severity
	if sev == "" {
		sev = "watch"
	}
	if ev.Kind == "untrip" {
		sev = "watch"
	}
	// the title says the condition's own sentence, never its id (open_interest_collapse)
	claim := strings.TrimSuffix(strings.TrimSpace(ev.Claim), ".")
	if claim == "" {
		claim = strings.ReplaceAll(ev.PredicateID, "_", " ")
	}
	title := fmt.Sprintf("%s thesis condition %s: %s", ev.Label, verb, claim)
	body := fmt.Sprintf("%s: %s (%s, %s).", ev.Label, claim, verb, sev)
	if ev.Figures != "" {
		body += " " + ev.Figures
	}
	if ev.Held {
		if sev == "fatal" || sev == "act" {
			sev = "structural"
		}
		if ev.Research {
			title = fmt.Sprintf("%s: the research thesis changed (%s, %s)", ev.Label, claim, verb)
		}
		body += " The trade is judged on its locked conditions, not on this."
	}
	return Observation{SubjectID: ev.SubjectID, Label: ev.Label, Event: true, EventKey: fmt.Sprintf("event:%d", ev.ID), Severity: sev,
		ThesisID: ev.ThesisID, PredicateID: ev.PredicateID, Title: title, Body: body,
		Payload: map[string]any{"event_id": ev.ID, "kind": ev.Kind, "headline": ev.Headline, "held": ev.Held}}, true
}

// RerearchResult is an edge observation for a newly proposed thesis.
func RerearchResult(ev ThesisEvent) (Observation, bool) {
	if ev.Kind != "proposed" {
		return Observation{}, false
	}
	return Observation{SubjectID: ev.SubjectID, Label: ev.Label, Event: true, EventKey: fmt.Sprintf("event:%d", ev.ID), Severity: "watch",
		ThesisID: ev.ThesisID, Title: ev.Label + ": new thesis proposed", Body: ev.Label + ": " + ev.Headline,
		Payload: map[string]any{"event_id": ev.ID}}, true
}

// ExitInput is one log row that took a position to zero.
type ExitInput struct {
	LogID     int64
	SubjectID string
	Label     string
	Price     float64
	Realized  float64
}

// ExitLogged is an edge observation for a closed position.
func ExitLogged(in ExitInput) Observation {
	return Observation{SubjectID: in.SubjectID, Label: in.Label, Event: true, EventKey: fmt.Sprintf("log:%d", in.LogID), Severity: "watch",
		Title:   in.Label + " position closed",
		Body:    fmt.Sprintf("%s exited at %s; realized %s.", in.Label, money(in.Price), money(in.Realized)),
		Payload: map[string]any{"log_id": in.LogID, "price": in.Price, "realized": in.Realized}}
}

// Message is the plain text sent to Telegram or Pushover.
func Message(o Observation) string {
	tag := strings.ToUpper(o.Severity)
	if tag == "" {
		tag = "WATCH"
	}
	return fmt.Sprintf("[%s] %s\n%s", tag, o.Title, o.Body)
}

func money(v float64) string {
	a := math.Abs(v)
	switch {
	case a == 0:
		return "$0"
	case a < 0.01:
		return fmt.Sprintf("$%.6g", v)
	case a < 1:
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

// ThemeEvent is one theme_event row an alert rule reads.
type ThemeEvent struct {
	ID        int64
	SubjectID string
	Name      string
	Kind      string // status, drafted
	To        string // a status flip's new status
	Line      string
}

// ThemeAlert is an edge observation for a theme weakening or invalidated
// (theme_status) or a new theme drafted (theme_new). A theme back to active
// or expired is not alerted (the page and Activity show it).
func ThemeAlert(ev ThemeEvent) (Observation, bool) {
	o := Observation{SubjectID: ev.SubjectID, Label: ev.Name, Event: true, EventKey: fmt.Sprintf("theme:%d", ev.ID),
		Body: ev.Line, Payload: map[string]any{"theme_event_id": ev.ID, "kind": ev.Kind, "to": ev.To}}
	switch {
	case ev.Kind == "status" && ev.To == "weakening":
		o.Severity, o.Title = "structural", ev.Name+" theme weakening"
	case ev.Kind == "status" && ev.To == "invalidated":
		o.Severity, o.Title = "fatal", ev.Name+" theme invalidated"
	case ev.Kind == "drafted":
		o.Severity, o.Title = "watch", "New theme proposed: "+ev.Name
	default:
		return Observation{}, false
	}
	if o.Body == "" {
		o.Body = o.Title + "."
	}
	return o, true
}

// EventFigures is the sentence a trip, breach or untrip event's own reading
// says ("Revenue floor: total value locked read $347.5M on 16 Oct, below the
// $400.0M floor (2 checks in a row). When written it read $349.7M."), from
// the event's detail (value, trip_count, required) and the condition's spec;
// "" for a soft condition or an event with no reading.
func EventFigures(predicateID, kind string, spec, detail []byte, at time.Time) string {
	if kind != "hard" || len(spec) == 0 {
		return ""
	}
	var d struct {
		Value     any `json:"value"`
		TripCount int `json:"trip_count"`
		Required  int `json:"required"`
	}
	if json.Unmarshal(detail, &d) != nil || d.Value == nil {
		return ""
	}
	var v string
	switch x := d.Value.(type) {
	case float64:
		v = strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		v = x
	default:
		return ""
	}
	when := at
	r := figures.Build(figures.Input{ID: predicateID, Kind: "hard", Spec: spec, State: "tripping", LastValue: &v, LastChecked: &when,
		TripCount: d.TripCount, Needed: d.Required, AtWord: "when written"})
	return r.Words.Line
}
