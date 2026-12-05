package api

// Pause controls and sign-off before deep research (migration 0032).
//
//   GET  /api/controls                 every switch, Pause everything first
//   GET  /api/controls/{stage}         one switch (all, find, screen, scout,
//                                      research, verdict, portfolio)
//   POST /api/controls/{stage}/pause   pause it; running work finishes
//   POST /api/controls/{stage}/resume  resume it
//   PUT  /api/controls/{stage}/budget  a stage's daily AI budget {usd}
//                                      (scout, research, portfolio;
//                                      migration 0033)
//   GET  /api/signoff                  the finds waiting for sign-off, the
//                                      ones turned down and the week's approvals
//   POST /api/signoff/{decision}       approve, reject or reopen {ids: [...]}
//
// Writes need the console sign-in or the bearer token, like every other
// write (authz.Guard.Middleware). Every switch view carries its own confirm
// copy, so the console's dialog never composes a sentence.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

func (s *Server) controlsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/controls", s.getControls)
	mux.HandleFunc("GET /api/controls/{stage}", s.getControl)
	mux.HandleFunc("POST /api/controls/{stage}/pause", s.pauseControl)
	mux.HandleFunc("POST /api/controls/{stage}/resume", s.resumeControl)
	mux.HandleFunc("PUT /api/controls/{stage}/budget", s.putStageBudget)
	mux.HandleFunc("GET /api/signoff", s.getSignoff)
	mux.HandleFunc("POST /api/signoff/{decision}", s.decideSignoff)
}

// confirmCopy is a switch's dialog: the forms skill's kind, title, body and
// the two verbs.
type confirmCopy struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Confirm string `json:"confirm"`
	BackOut string `json:"back_out"`
}

// stageView is one switch as the console shows it.
type stageView struct {
	controls.Stage
	Paused bool       `json:"paused"`
	By     string     `json:"by,omitempty"`
	At     *time.Time `json:"at,omitempty"`
	Note   string     `json:"note,omitempty"`
	// Off: a stage that is off by default and was never switched on
	// (Themes); the console says Off, not Paused.
	Off bool `json:"off,omitempty"`
	// Held is set when the stage itself runs but something above holds it:
	// "Everything is paused" or "Mandate is stopped".
	Held string `json:"held,omitempty"`
	// Queued is what waits behind it (null when nothing queues: Find new),
	// Behind the same in words.
	Queued *int   `json:"queued"`
	Behind string `json:"behind"`
	// State is one line: "Running", "Paused by you at 14:02 UTC",
	// "Waiting for budget until 00:00 UTC (1:00 pm NZ)".
	State   string      `json:"state"`
	Confirm confirmCopy `json:"confirm"`
	stageBudget
	// Service is set while every AI service one of its kinds may use is at
	// its own cap or turned off (controls.Blocks), although the stage runs
	// and has budget left.
	Service *serviceWait `json:"service,omitempty"`
	// Moved is set while the stage runs, but on another AI service than its
	// step's first because that one is at its own cap or turned off:
	// "DeepSeek reached its cap; deep dives now run on Gemini 3.8 Flash."
	Moved *controls.Switch `json:"moved,omitempty"`
}

// serviceWait is a stage held by the AI services' own caps or switches.
type serviceWait struct {
	// Waiting: "Waiting: $0.69 left, but DeepSeek's own $2.00 daily cap is
	// reached and Anthropic is off. Raise DeepSeek's cap or turn Anthropic
	// on, or it starts again at 00:00 UTC (1:00 pm NZ)."
	Waiting  string     `json:"waiting"`
	Short    string     `json:"short"`
	Fix      string     `json:"fix"`
	Pill     string     `json:"pill"`
	Until    string     `json:"until,omitempty"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	Capped   []string   `json:"capped"`
	Off      []string   `json:"off"`
	// Kinds are the stage's job kinds that wait (a deep dive may wait while
	// a final review still runs on another service).
	Kinds []string `json:"kinds"`
}

// stageBudget is a stage's daily AI budget against today's spend
// (migration 0033). A stage with no AI (ai false) has none: budget_usd and
// spent_usd are null and the console says "No AI, no cost".
type stageBudget struct {
	BudgetUSD *float64 `json:"budget_usd"`
	SpentUSD  *float64 `json:"spent_usd"`
	LeftUSD   *float64 `json:"left_usd"`
	// AtBudget: today's spend reached the budget, so it waits for the reset
	// (the switch still reads Running: the operator did not pause it).
	AtBudget bool       `json:"at_budget"`
	ResetsAt *time.Time `json:"resets_at"`
	// Spent: "$0.01 of $0.10 today"; Waiting: the sentence while a budget
	// holds it or one of its kinds ("Scouting reached its $0.10 for today,
	// so it waits until 00:00 UTC (1:00 pm NZ)."), else empty.
	Spent   string `json:"spent,omitempty"`
	Waiting string `json:"waiting,omitempty"`
	// Edit is the body of the change dialog, the console adds the amounts.
	Edit string `json:"edit,omitempty"`
}

// budgetBoard is the daily cap beside the stage budgets, for the Pause
// everything row.
type budgetBoard struct {
	DailyUSD   float64   `json:"daily_usd"`
	SpentUSD   float64   `json:"spent_usd"`   // every ledger row today
	CountedUSD float64   `json:"counted_usd"` // what the cap counts (rule 2)
	SumUSD     float64   `json:"sum_usd"`     // the stage budgets added up
	Over       bool      `json:"over"`        // SumUSD above the daily cap
	AtCap      bool      `json:"at_cap"`
	AtCapMode  string    `json:"at_cap_mode"` // wait or stop
	ResetsAt   time.Time `json:"resets_at"`
	Resets     string    `json:"resets"` // "00:00 UTC (1:00 pm NZ)"
	Sentence   string    `json:"sentence"`
	Warning    string    `json:"warning,omitempty"`
}

// controlsBody is GET /api/controls.
type controlsBody struct {
	KillSwitch bool        `json:"kill_switch"`
	AnyPaused  bool        `json:"any_paused"`
	Paused     []string    `json:"paused"` // the paused stage keys, all included
	Sentence   string      `json:"sentence"`
	Running    int         `json:"running"` // jobs running now (they finish under a pause)
	All        stageView   `json:"all"`
	Stages     []stageView `json:"stages"`
	Signoff    signoffMini `json:"signoff"`
	Budget     budgetBoard `json:"budget"`
	// Services are the AI services' switches and own caps against today's
	// spend, beside the stage budgets; Resets is when the day turns.
	Services []controls.Service `json:"services"`
	Resets   string             `json:"resets"`
	// Fallback is the setting "Move to another AI service when one reaches
	// its cap" (ai_fallback); Chains each step's effective chain now.
	Fallback bool                 `json:"fallback"`
	Chains   []controls.StepChain `json:"chains"`
}

// signoffMini is the sign-off switch and its count, for the Controls panel.
type signoffMini struct {
	On      bool `json:"on"`
	Waiting int  `json:"waiting"`
}

func clock(t *time.Time) string {
	if t == nil {
		return "n/a"
	}
	return t.UTC().Format("15:04") + " UTC"
}

// neverOn is a stage that is off by default and was never switched on
// (Themes before the operator first turns it on): off, not paused, so the
// head of Controls does not call it a pause.
func neverOn(key string, p controls.Pause) bool {
	return (key == "themes" || key == "lead" || key == "asks") && p.Paused && p.Default
}

func (s *Server) view(ctx context.Context, st controls.Stage, p controls.Pause, all controls.Pause, kill bool, running int, l *controls.Ledger, sb *controls.ServiceBoard) stageView {
	v := stageView{Stage: st, Paused: p.Paused, By: p.By, At: p.At, Note: p.Note, Off: neverOn(st.Key, p)}
	v.stageBudget = budgetOf(st, l)
	if sb != nil {
		v.Service = serviceWaitOf(st, sb, v.LeftUSD)
		if sw, ok := sb.StageSwitch(st.Key); ok && v.Service == nil {
			v.Moved = &sw
		}
	}
	if v.Kinds == nil {
		v.Kinds = []string{}
	}
	n, words := controls.Behind(ctx, s.pool, st.Key)
	if n >= 0 {
		v.Queued = &n
	}
	v.Behind = words
	name := st.Label
	if st.Key == controls.All {
		name = "everything"
	}
	switch {
	case p.Paused && neverOn(st.Key, p) && st.Key == "lead":
		v.State = "Off: switch it on from the Lead page"
	case p.Paused && neverOn(st.Key, p) && st.Key == "asks":
		v.State = "Off: switch it on in Settings, Asking about an asset"
	case p.Paused && neverOn(st.Key, p):
		v.State = "Off: switch it on to look for themes"
	case p.Paused:
		v.State = "Paused by " + controls.Who(p.By) + " at " + clock(p.At)
		if p.At != nil && time.Since(*p.At) > 20*time.Hour {
			v.State = "Paused by " + controls.Who(p.By) + " on " + p.At.UTC().Format("2 Jan 15:04") + " UTC"
		}
	case kill:
		v.State, v.Held = "Held: everything is stopped", "Everything is stopped (Stop everything), so nothing starts."
	case st.Key != controls.All && all.Paused:
		v.State, v.Held = "Held: everything is paused", "Everything is paused, so this does not start new work either."
	case v.AtBudget:
		v.State = "Waiting for budget until " + controls.ResetWords(*v.ResetsAt)
	case v.Service != nil:
		v.State = "Waiting for an AI service: " + v.Service.Pill
	case v.Moved != nil:
		v.State = "Running on " + v.Moved.ToName
	default:
		v.State = "Running"
	}
	queued := ""
	if n > 0 {
		queued = " " + upper(words) + " wait until you resume."
	}
	if !p.Paused {
		body := "Stops " + st.Stops + ". Running sessions finish normally; nothing is cancelled or deleted." + queued
		if st.Key == controls.All {
			now := "Nothing is running now."
			if running > 0 {
				now = fmt.Sprintf("%s finish%s normally.", upper(plural(running, "running job")), sIf(running == 1))
			}
			body = "Nothing new starts anywhere: no feed checks, no safety checks, no AI jobs, no scoring. " + now +
				" Unlike Stop everything, nothing is cancelled." + queued
		}
		v.Confirm = confirmCopy{Kind: "PAUSE", Title: "Pause " + name + "?", Body: body, Confirm: "Pause " + name, BackOut: "Keep running"}
	} else {
		body := "Nothing is waiting behind it; it starts again on its next tick."
		if n > 0 {
			body = upper(words) + " can start again."
		}
		if st.Key == "find" {
			body = "The data sources start checking for new ideas again on their next tick."
		}
		if st.Key == "themes" {
			body = "The theme scan runs at its next daily slot; proposals are drafted (at most a few a day, on the cheap model) and their coins go on to the safety check."
		}
		if st.Key == "lead" {
			cost := "its Lead budget"
			if v.BudgetUSD != nil {
				cost = fmt.Sprintf("up to $%.2f a day, its Lead budget", *v.BudgetUSD)
			}
			body = "The lead reads the day at its next daily slot and proposes at most a few chains; its one AI call costs " + cost + ", and nothing it proposes runs until you accept it."
		}
		if st.Key == "asks" {
			cost := "its Asks budget"
			if v.BudgetUSD != nil {
				cost = fmt.Sprintf("up to $%.2f a day, its Asks budget", *v.BudgetUSD)
			}
			body = "Questions you ask on an asset's page are answered again, each one only after you press Ask, paid from " + cost + "; nothing an answer proposes runs until you accept it."
		}
		if kill {
			body += " Everything is still stopped, so nothing starts until you resume it in the top bar."
		} else if st.Key != controls.All && all.Paused {
			body += " Everything is still paused, so nothing starts until you resume everything too."
		}
		v.Confirm = confirmCopy{Kind: "RESUME", Title: "Resume " + name + "?", Body: body, Confirm: "Resume " + name, BackOut: "Keep paused"}
	}
	return v
}

func sIf(one bool) string {
	if one {
		return "es"
	}
	return ""
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// budgetOf is a stage's budget fields from the day's ledger (nil when it
// could not be read: the fields stay empty).
func budgetOf(st controls.Stage, l *controls.Ledger) stageBudget {
	var b stageBudget
	if l == nil || !controls.Budgeted(st.Key) {
		return b
	}
	a := l.Stages[st.Key]
	r := l.ResetsAt
	spent := a.SpentUSD
	b.SpentUSD, b.ResetsAt = &spent, &r
	until := controls.ResetWords(r)
	if !a.Has {
		b.Spent = controls.Money(spent) + " today, no budget of its own: only the daily cap"
		return b
	}
	budget, left := a.BudgetUSD, a.LeftUSD
	b.BudgetUSD, b.LeftUSD, b.AtBudget = &budget, &left, a.AtBudget
	b.Spent = controls.Money(spent) + " of " + controls.Money(budget) + " today"
	holds := l.Holds()
	for _, k := range st.Kinds {
		if h, ok := holds[k]; ok && (b.Waiting == "" || !h.Headroom) {
			b.Waiting = h.Sentence
		}
	}
	b.Edit = "Spent today " + controls.Money(spent) + ". Applies from the next job; a job already running finishes. The budget day resets at " + until + "."
	return b
}

// serviceWaitOf is a stage's service hold, worded with what is left of its
// own budget when it has one: the budget is not what stops it.
func serviceWaitOf(st controls.Stage, sb *controls.ServiceBoard, left *float64) *serviceWait {
	bl, kinds, ok := sb.StageBlock(st.Key)
	if !ok {
		return nil
	}
	w := &serviceWait{Waiting: bl.Waiting, Short: bl.Short, Fix: bl.Fix, Pill: bl.Pill, Until: bl.Until, ResetsAt: bl.ResetsAt,
		Capped: bl.Capped, Off: bl.Off, Kinds: kinds}
	if w.Capped == nil {
		w.Capped = []string{}
	}
	if w.Off == nil {
		w.Off = []string{}
	}
	if left != nil && *left > 0 {
		w.Waiting = "Waiting: " + controls.Money(*left) + " left, but " + bl.Short + ". " + bl.Fix
		if bl.Until != "" {
			w.Waiting += ", or it starts again at " + bl.Until
		}
		w.Waiting += "."
	}
	return w
}

// serviceBoard reads the AI services and what they hold now; nil when it
// cannot be read (the rows then say nothing about services).
func (s *Server) serviceBoard(ctx context.Context, now time.Time) *controls.ServiceBoard {
	b, err := controls.LoadServiceBoard(ctx, s.pool, now)
	if err != nil {
		return nil
	}
	return &b
}

// budgetBoardOf is the daily cap row: the cap, the stage budgets summed and
// a warning when they add up to more.
func (s *Server) budgetBoardOf(ctx context.Context, l *controls.Ledger) budgetBoard {
	if l == nil {
		return budgetBoard{AtCapMode: "wait"}
	}
	b := budgetBoard{DailyUSD: l.DailyUSD, SpentUSD: l.Spend.Total, CountedUSD: l.Counted, SumUSD: l.Sum, Over: l.Over, AtCap: l.AtCap,
		AtCapMode: "wait", ResetsAt: l.ResetsAt, Resets: controls.ResetWords(l.ResetsAt)}
	if bs, err := settings.GetBudgets(ctx, s.pool); err == nil && bs.AtCap != "" {
		b.AtCapMode = bs.AtCap
	}
	b.Sentence = "Daily cap " + controls.Money(l.DailyUSD) + ", the ceiling for every stage. Stage budgets add up to " + controls.Money(l.Sum) + "."
	if l.Over {
		b.Warning = "The stage budgets add up to " + controls.Money(l.Sum) + ", more than the daily cap of " + controls.Money(l.DailyUSD) +
			". The daily cap wins: whichever stage spends first can leave the others less than their budget."
	}
	return b
}

func (s *Server) readControls(ctx context.Context) (controlsBody, error) {
	ps, err := controls.Read(ctx, s.pool)
	if err != nil {
		return controlsBody{}, err
	}
	kill := s.killState(ctx)
	running, _ := s.jobCounts(ctx)
	out := controlsBody{KillSwitch: kill, Running: running, Paused: []string{}, Stages: []stageView{}}
	var l *controls.Ledger
	if got, err := controls.LoadLedger(ctx, s.pool, time.Now()); err == nil {
		l = &got
	}
	out.Budget = s.budgetBoardOf(ctx, l)
	sb := s.serviceBoard(ctx, time.Now())
	out.Services = []controls.Service{}
	out.Chains = []controls.StepChain{}
	out.Fallback = settings.FallbackOn(ctx, s.pool)
	if sb != nil {
		out.Services, out.Resets, out.Fallback, out.Chains = sb.Services, sb.Resets, sb.Fallback, sb.Chains
	}
	out.All = s.view(ctx, controls.Everything, ps[controls.All], ps[controls.All], kill, running, l, nil)
	var names []string
	if ps[controls.All].Paused {
		out.Paused = append(out.Paused, controls.All)
	}
	for _, st := range controls.Stages {
		v := s.view(ctx, st, ps[st.Key], ps[controls.All], kill, running, l, sb)
		out.Stages = append(out.Stages, v)
		if v.Paused && !neverOn(st.Key, ps[st.Key]) {
			out.Paused = append(out.Paused, st.Key)
			names = append(names, st.Label)
		}
	}
	out.AnyPaused = len(out.Paused) > 0
	switch {
	case ps[controls.All].Paused:
		out.Sentence = "Everything is paused: " + strings.ToLower(out.All.State[:1]) + out.All.State[1:] + ". Running sessions finish; nothing new starts."
	case len(names) == 1:
		out.Sentence = names[0] + " is paused."
	case len(names) > 1:
		out.Sentence = andWords(names) + " are paused."
	default:
		out.Sentence = "Nothing is paused."
	}
	var waits []string
	for _, v := range out.Stages {
		if v.Service != nil && !v.Paused {
			waits = append(waits, v.Label+" waits for an AI service: "+v.Service.Pill+".")
		}
	}
	if len(waits) > 0 {
		out.Sentence += " " + strings.Join(waits, " ")
	}
	for _, v := range out.Stages {
		if v.Moved != nil && !v.Paused && v.Service == nil && !v.AtBudget {
			out.Sentence += " " + v.Moved.Sentence
		}
	}
	n, _ := signoff.Count(ctx, s.pool)
	out.Signoff = signoffMini{On: signoff.On(ctx, s.pool), Waiting: n}
	return out, nil
}

func andWords(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func (s *Server) getControls(w http.ResponseWriter, r *http.Request) {
	out, err := s.readControls(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) controlView(ctx context.Context, key string) (stageView, bool, error) {
	st, ok := controls.Find(key)
	if !ok {
		return stageView{}, false, nil
	}
	ps, err := controls.Read(ctx, s.pool)
	if err != nil {
		return stageView{}, true, err
	}
	running, _ := s.jobCounts(ctx)
	var l *controls.Ledger
	if got, err := controls.LoadLedger(ctx, s.pool, time.Now()); err == nil {
		l = &got
	}
	return s.view(ctx, st, ps[key], ps[controls.All], s.killState(ctx), running, l, s.serviceBoard(ctx, time.Now())), true, nil
}

func unknownStage(w http.ResponseWriter, key string) {
	writeErr(w, http.StatusNotFound, "there is no stage called "+key+"; the stages are "+strings.Join(controls.Keys(), ", "))
}

func (s *Server) getControl(w http.ResponseWriter, r *http.Request) {
	v, ok, err := s.controlView(r.Context(), r.PathValue("stage"))
	if !ok {
		unknownStage(w, r.PathValue("stage"))
		return
	}
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) pauseControl(w http.ResponseWriter, r *http.Request)  { s.setControl(w, r, true) }
func (s *Server) resumeControl(w http.ResponseWriter, r *http.Request) { s.setControl(w, r, false) }

// setControl pauses or resumes a stage and narrates the change: "You paused
// Deep research (running sessions finish; 3 deep research jobs queued
// wait)". The answer is the stage's view with changed.
func (s *Server) setControl(w http.ResponseWriter, r *http.Request, paused bool) {
	ctx := r.Context()
	key := r.PathValue("stage")
	st, ok := controls.Find(key)
	if !ok {
		unknownStage(w, key)
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	note := strings.TrimSpace(in.Note)
	if len(note) > 200 {
		note = note[:200]
	}
	_, changed, err := controls.Set(ctx, s.pool, key, paused, "you", note)
	if err != nil {
		if errors.Is(err, controls.ErrUnknown) {
			unknownStage(w, key)
			return
		}
		writeDBErr(w, err)
		return
	}
	v, _, err := s.controlView(ctx, key)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	if changed {
		verb := events.Resumed
		if paused {
			verb = events.Paused
		}
		running, _ := s.jobCounts(ctx)
		p := map[string]any{"stage": key, "label": st.Label, "behind": v.Behind, "running": running, "actor": "console"}
		if v.Queued != nil {
			p["queued"] = *v.Queued
		}
		if note != "" {
			p["note"] = note
		}
		events.EmitAs(ctx, s.pool, events.ActorYou, verb, "controls."+key, narrate.EntityControls, key, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"stage": v, "changed": changed})
}

// putStageBudget sets a stage's daily AI budget {usd} (migration 0033) and
// answers with the stage's view, whether it changed, and the daily cap row
// (its warning when the stage budgets now add up to more than the cap).
func (s *Server) putStageBudget(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.PathValue("stage")
	if _, ok := controls.Find(key); !ok || key == controls.All {
		unknownStage(w, key)
		return
	}
	var in struct {
		USD *json.Number `json:"usd"`
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil || in.USD == nil {
		writeErr(w, http.StatusBadRequest, "body must be {usd: a dollar amount}")
		return
	}
	usd, err := in.USD.Float64()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {usd: a dollar amount}")
		return
	}
	_, changed, err := controls.SetBudget(ctx, s.pool, key, usd, "you")
	if err != nil {
		switch {
		case settings.IsRefusal(err):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		case errors.Is(err, controls.ErrUnknown):
			unknownStage(w, key)
		default:
			writeDBErr(w, err)
		}
		return
	}
	v, _, err := s.controlView(ctx, key)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	var l *controls.Ledger
	if got, err := controls.LoadLedger(ctx, s.pool, time.Now()); err == nil {
		l = &got
	}
	writeJSON(w, http.StatusOK, map[string]any{"stage": v, "changed": changed, "budget": s.budgetBoardOf(ctx, l)})
}

func (s *Server) getSignoff(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now().UTC()
	b, err := signoff.Read(ctx, s.pool, now)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	s.approvedWaits(ctx, b.Approved, now)
	writeJSON(w, http.StatusOK, b)
}

// approvedWaits says, for each approved find, where its deep dive stands
// and, while it is queued, what it waits for in plain words: on 13 Oct six
// approved deep dives waited behind DeepSeek's own cap and the list only
// said "its deep dive is in the queue or done".
func (s *Server) approvedWaits(ctx context.Context, rows []signoff.Row, now time.Time) {
	var sb *controls.ServiceBoard
	read := false
	for i := range rows {
		if rows[i].JobID == "" {
			continue
		}
		var status, kind, raw string
		if err := s.pool.QueryRow(ctx, `select status, kind, coalesce(error, '') from jobs where id::text = $1`, rows[i].JobID).Scan(&status, &kind, &raw); err != nil {
			continue
		}
		rows[i].JobState = status
		if status != "queued" {
			continue
		}
		if !read {
			sb, read = s.serviceBoard(ctx, now), true
		}
		if why, next, ok := jobWaitWords(kind, raw, sb); ok {
			rows[i].JobWait, rows[i].JobNext = why, next
		}
		if strings.HasPrefix(strings.TrimSpace(raw), "waiting:") {
			rows[i].JobRaw = strings.TrimSpace(raw)
		}
	}
}

// decideSignoff applies one decision to every id in the body and answers
// with each outcome and the toast's sentence.
func (s *Server) decideSignoff(w http.ResponseWriter, r *http.Request) {
	d := signoff.Decision(r.PathValue("decision"))
	if d != signoff.Approve && d != signoff.Reject && d != signoff.Reopen {
		writeErr(w, http.StatusNotFound, "the decisions are approve, reject and reopen")
		return
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "body must be {ids: [candidate id, ...]}")
		return
	}
	if len(in.IDs) > 200 {
		writeErr(w, http.StatusBadRequest, "at most 200 finds at once")
		return
	}
	out, err := signoff.Decide(r.Context(), s.pool, d, in.IDs, "you")
	if err != nil {
		writeDBErr(w, err)
		return
	}
	var done []string
	for _, o := range out {
		if o.OK {
			done = append(done, o.Label)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"outcomes": out, "changed": len(done), "sentence": decidedSentence(d, done, len(out)-len(done))})
}

func decidedSentence(d signoff.Decision, done []string, skipped int) string {
	what := andWords(done)
	if len(done) > 3 {
		what = fmt.Sprintf("%d finds", len(done))
	}
	var s string
	switch {
	case len(done) == 0:
		s = "Nothing changed."
	case d == signoff.Approve:
		s = "Deep research queued for " + what + "."
	case d == signoff.Reject:
		s = "Turned down " + what + "; listed under Passed."
	default:
		s = upper(what) + " back to waiting for research approval."
	}
	if skipped > 0 {
		s += fmt.Sprintf(" %s had already moved on.", plural(skipped, "find"))
	}
	return s
}
