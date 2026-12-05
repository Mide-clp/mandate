package api

// The Activity surface (console revamp, 11 Oct 2026): one read that says what
// Mandate is doing right now. GET /api/jobs serves only the newest 100
// jobs, so a queue of 65 parked quick screens behind 100 finished safety
// checks never reached the screen; this endpoint counts the whole queue,
// names every running AI session with its spend so far, says which AI
// services are usable and why the others are paused, and groups the last
// day's failures by a plain cause with the raw error kept for a disclosure.
// Every sentence here is composed server side, in plain language
// (component-plain-language); the console formats figures and never writes
// a sentence of its own.

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/core/internal/roles"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

func (s *Server) activityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/activity", s.activity)
}

// kindNoun is a job kind in plain words, singular and plural.
func kindNoun(kind string, n int) string {
	one, many := kindWords(kind)
	if n == 1 {
		return one
	}
	return many
}

// kindWords is the shared job word map (queue.Word, the Go copy of the
// console's copy/jobs.ts), singular and plural.
func kindWords(kind string) (string, string) {
	return queue.Word(kind, 1), queue.Word(kind, 2)
}

func countNoun(n int, kind string) string { return strconv.Itoa(n) + " " + kindNoun(kind, n) }

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func andList(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

var (
	reCode              = regexp.MustCompile(`\b([45]\d\d)\b`)
	reProvider          = regexp.MustCompile(`(?i)\b(anthropic|deepseek|google|gemini)\b`)
	reNoAnswer          = regexp.MustCompile(`did not answer in (\d+) s`)
	reNoKey             = regexp.MustCompile(`(?i)(anthropic|deepseek|google|gemini)/[^:;]+: no key mounted`)
	reCooling           = regexp.MustCompile(`(?i)(anthropic|deepseek|google|gemini)/[^:;]+: provider in cooldown`)
	reResearchersFailed = regexp.MustCompile(`\d+ researchers?(\(s\))? failed`)
	reVolatile          = regexp.MustCompile(`(?i)(request_id[^,)}]*|req_[a-z0-9]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)
)

func providerID(name string) string {
	switch strings.ToLower(name) {
	case "gemini":
		return "google"
	}
	return strings.ToLower(name)
}

// A pydantic ValidationError: "N validation error(s) for Model", then per
// problem the field's path on its own line and the problem under it, for
// example "category\n  Input should be 'defi', ... [type=literal_error,
// input_value='gaming', ...]".
var (
	reValCount   = regexp.MustCompile(`(\d+) validation errors? for \w+`)
	reValProblem = regexp.MustCompile(`(?m)^([A-Za-z_][\w.]*)\s*\n\s+(.*?)\[type=(\w+)(?:, input_value=('[^']*'|[^,\]]*))?`)
)

// validationWhat names the first thing wrong with an AI answer that did not
// fit its form, in plain words ("used "gaming" for category, a word the
// Mandate does not use"), and how many more there were. Empty when the error
// does not say (the caller keeps its general sentence). Operator, 15 Oct
// 2026: several sections read "The AI's answer was missing fields the
// Mandate needs" with nothing to say which.
func validationWhat(msg string) string {
	p := reValProblem.FindStringSubmatch(msg)
	if p == nil {
		return ""
	}
	field := p[1]
	if i := strings.LastIndex(field, "."); i >= 0 {
		if parent := field[:i]; parent != "" {
			parts := strings.Split(parent, ".")
			for j, x := range parts {
				if n, err := strconv.Atoi(x); err == nil {
					parts[j] = "#" + strconv.Itoa(n+1)
				}
			}
			field = field[i+1:] + " (in " + strings.Join(parts, " ") + ")"
		}
	}
	var what string
	switch kind, val := p[3], strings.Trim(p[4], "'"); {
	case kind == "missing":
		what = "left out " + field
	case kind == "literal_error" || kind == "enum":
		if val != "" && len(val) <= 40 {
			what = fmt.Sprintf("used %q for %s, a word we do not use", val, field)
		} else {
			what = "used a word we do not use for " + field
		}
	default:
		what = "gave " + field + " in a form we cannot read"
	}
	if c := reValCount.FindStringSubmatch(msg); c != nil {
		if n, _ := strconv.Atoi(c[1]); n > 1 {
			more := "problem"
			if n > 2 {
				more = "problems"
			}
			what += fmt.Sprintf(", and %d more %s", n-1, more)
		}
	}
	return what
}

// plainError turns a job or run error into a plain cause, a fix when one is
// known, and the provider it names. The raw text stays with the caller for a
// disclosure; it is never the cause (plain language rule 6).
func plainError(msg string) (cause, fix, provider string, code int) {
	m := strings.ToLower(msg)
	if p := reProvider.FindString(msg); p != "" {
		provider = providerID(p)
	}
	if c := reCode.FindStringSubmatch(msg); c != nil && provider != "" {
		code, _ = strconv.Atoi(c[1])
	}
	name := events.ProviderName(provider)
	switch {
	case reNoAnswer.MatchString(m):
		// the worker's call limits (worker/worker/calls.py): no answer twice
		who := "The AI service"
		if provider != "" {
			who = name
		}
		return who + " did not answer in " + reNoAnswer.FindStringSubmatch(m)[1] + " s",
			"We tried once more, then moved on to the next AI in your list; it retries on its own.", provider, 0
	case strings.Contains(m, "dropped the connection before it answered"):
		return "The AI service dropped the connection before it answered",
			"We tried once more, then moved on to the next AI in your list; it retries on its own.", provider, 0
	case strings.HasPrefix(m, "waiting:") && strings.Contains(m, "over its own cap"):
		return "Every AI service it can use is at its own cap or turned off", "Raise the cap in Controls or turn a service on; otherwise it runs when the day turns.", "", 0
	case strings.HasPrefix(m, "waiting:") || strings.Contains(m, "provider in cooldown"):
		return "Every AI service it can use is paused or has no key", "It runs again once one is back.", "", 0
	case strings.Contains(m, "no key mounted"):
		return "No API key is set for " + name, "Add the key to the secrets folder.", provider, 0
	case strings.Contains(m, "no json object in the final answer"):
		if strings.Contains(m, "truncated") {
			return "The AI's answer ran out of room before the result", "Raise the answer limit for this job in Settings, or shorten its instructions.", provider, 0
		}
		return "The AI answered without a usable result", "It retries on its own; repeated misses point at the job's instructions.", provider, 0
	case strings.Contains(m, "validationerror") && strings.Contains(m, "for report"):
		if what := validationWhat(msg); what != "" {
			return "The final review's answer " + what, "", provider, 0
		}
		return "The final review's answer was missing fields the report needs", "", provider, 0
	case strings.Contains(m, "validationerror"):
		if what := validationWhat(msg); what != "" {
			return "The AI's answer " + what, "", provider, 0
		}
		return "The AI's answer was missing fields we need", "", provider, 0
	case reResearchersFailed.MatchString(m):
		return "Too many researchers stopped before they finished", "", "", 0
	case queue.IsInterrupted(msg):
		return queue.InterruptedWords, "Nothing to do: it runs again in its old place, and a deep dive keeps the parts that finished.", "", 0
	case strings.HasPrefix(m, "lost: the worker stopped responding"):
		return "The worker stopped responding in the middle of the session", "It goes back in the queue; check the worker if this repeats.", provider, 0
	case strings.Contains(m, "worker lost"):
		return "The worker stopped in the middle of the session", "It goes back in the queue; check the worker if this repeats.", provider, 0
	case strings.Contains(m, "name or service not known") || strings.Contains(m, "nodename nor servname") || strings.Contains(m, "getaddrinfo"):
		return "Could not find the server's address", "Check the network; it retries on its own.", provider, 0
	case strings.Contains(m, "connection refused"):
		return "The server refused the connection", "Check that the service is up; it retries on its own.", provider, 0
	case strings.Contains(m, "timed out") || strings.Contains(m, "timeout") || strings.Contains(m, "deadline exceeded"):
		return "Timed out", "It retries on its own.", provider, 0
	case provider != "" && (code > 0 || strings.Contains(m, "credit") || strings.Contains(m, "balance")):
		c := narrate.Cause(code, msg)
		if c == "failing" && code == 400 {
			return name + " rejected the request", "The request did not match what " + name + " accepts; check the job's instructions.", provider, code
		}
		switch c {
		case "out of credit":
			fix = "Top up at " + name + "."
		case "out of quota":
			fix = "Check the plan and billing for " + name + "."
		case "key rejected":
			fix = "Check the " + name + " API key."
		case "too many requests", "overloaded", "service error":
			fix = "It retries on its own."
		}
		return name + " " + narrate.CausePredicate(c), fix, provider, code
	case strings.Contains(m, "errno") || strings.Contains(m, "connection"):
		return "Network error", "It retries on its own.", provider, 0
	}
	return "Stopped with an error we do not recognise", "", provider, code
}

// waitingFor reads a parked job's "waiting: ..." text: which services are
// paused and which have no key.
func waitingFor(msg string) (paused, noKey []string) {
	seen := map[string]bool{}
	for _, m := range reCooling.FindAllStringSubmatch(msg, -1) {
		id := providerID(m[1])
		if !seen[id] {
			seen[id] = true
			paused = append(paused, id)
		}
	}
	for _, m := range reNoKey.FindAllStringSubmatch(msg, -1) {
		id := providerID(m[1])
		if !seen[id] {
			seen[id] = true
			noKey = append(noKey, id)
		}
	}
	return paused, noKey
}

type activityJob struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Subject   string     `json:"subject"`
	CreatedAt time.Time  `json:"created_at"`
	Attempts  int64      `json:"attempts"`
	NotBefore *time.Time `json:"not_before,omitempty"`
	Raw       string     `json:"raw,omitempty"`
}

type queueGroup struct {
	State string `json:"state"` // held, budget, service, waiting, retrying, interrupted, queued
	// Detail is the whole sentence for a service hold (controls.Block.Sentence).
	Detail   string        `json:"detail,omitempty"`
	Kind     string        `json:"kind"`
	Label    string        `json:"label"`    // "41 quick screens"
	Sentence string        `json:"sentence"` // "41 quick screens wait for an AI service"
	Count    int           `json:"count"`
	Oldest   time.Time     `json:"oldest"`
	NextTry  *time.Time    `json:"next_try,omitempty"`
	Jobs     []activityJob `json:"jobs"`
}

type session struct {
	JobID     string     `json:"job_id"`
	Kind      string     `json:"kind"`
	Label     string     `json:"label"` // "Quick screen on Ekubo Protocol"
	Subject   string     `json:"subject"`
	Doing     string     `json:"doing"` // "Last action: web search, 12 s ago" composed by the console from LastTool
	StartedAt time.Time  `json:"started_at"`
	RunID     string     `json:"run_id,omitempty"`
	BundleID  string     `json:"bundle_id,omitempty"`
	Role      string     `json:"role,omitempty"`
	Model     string     `json:"model,omitempty"`
	Provider  string     `json:"provider,omitempty"`
	Steps     int64      `json:"steps"`
	Actions   int64      `json:"actions"`
	LastTool  string     `json:"last_tool,omitempty"`
	LastAt    *time.Time `json:"last_at,omitempty"`
	CostUSD   string     `json:"cost_usd"`
	Unpriced  int64      `json:"unpriced"`
}

type service struct {
	Provider  string     `json:"provider"`
	Name      string     `json:"name"`
	State     string     `json:"state"` // usable, paused, no_key
	Word      string     `json:"word"`  // Usable, Paused, No key
	Cause     string     `json:"cause"` // "Out of credit"
	Fix       string     `json:"fix"`   // "Top up at Anthropic."
	Sentence  string     `json:"sentence"`
	Code      int        `json:"code,omitempty"`
	Raw       string     `json:"raw,omitempty"`
	Since     *time.Time `json:"since,omitempty"`
	ResumesAt *time.Time `json:"resumes_at,omitempty"`
	Waiting   int        `json:"waiting"`
	PausesDay int        `json:"pauses_today"`
	CallsDay  int64      `json:"calls_today"`
	SpentDay  string     `json:"spent_today"`
}

type failureGroup struct {
	Source   string    `json:"source"` // job, session
	Kind     string    `json:"kind"`
	Cause    string    `json:"cause"`
	Fix      string    `json:"fix"`
	Sentence string    `json:"sentence"` // "12 quick screens failed: could not find the server's address"
	Count    int       `json:"count"`
	First    time.Time `json:"first"`
	Last     time.Time `json:"last"`
	Subjects []string  `json:"subjects"`
	Raw      string    `json:"raw"`
	Code     int       `json:"code,omitempty"`
	// Times holds each failure's instant (newest first, at most 300) for the inspector's 24 hour line.
	Times []time.Time `json:"times"`
}

// recentSession is one finished or failed AI session for the stage's tabs.
type recentSession struct {
	RunID      string     `json:"run_id"`
	JobID      string     `json:"job_id,omitempty"`
	BundleID   string     `json:"bundle_id,omitempty"`
	Kind       string     `json:"kind"`
	Role       string     `json:"role,omitempty"`
	Who        string     `json:"who"` // "Project researcher", "Quick screen"
	Subject    string     `json:"subject"`
	Model      string     `json:"model"`
	Provider   string     `json:"provider,omitempty"`
	Status     string     `json:"status"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Steps      int64      `json:"steps"`
	Actions    int64      `json:"actions"`
	CostUSD    string     `json:"cost_usd"`
	Unpriced   int64      `json:"unpriced"`
	Cause      string     `json:"cause,omitempty"`
	Fix        string     `json:"fix,omitempty"`
	Raw        string     `json:"raw,omitempty"`
}

// roleWho is a deep dive role in plain words (component-plain-language
// roles), from the roles registry, so a stock's roles read as plainly as a
// coin's ("Devil's advocate" for contrarian_equity, not its key).
func roleWho(role, kind string) string {
	if r, ok := roles.Lookup(role); ok {
		return r.Label
	}
	return capFirst(kindNoun(kind, 1))
}

type tickerItem struct {
	Kind  string    `json:"kind"` // rated, passed
	Name  string    `json:"name"`
	Score *float64  `json:"score,omitempty"`
	Word  string    `json:"word,omitempty"`
	At    time.Time `json:"at"`
}

type activityBody struct {
	Now      time.Time         `json:"now"`
	Stopped  bool              `json:"stopped"`
	Lede     narrate.Lede      `json:"lede"`
	Running  []session         `json:"running"`
	Queue    activityQueue     `json:"queue"`
	Services []service         `json:"services"`
	Failures activityFailures  `json:"failures"`
	Today    activityToday     `json:"today"`
	Recent   []recentSession   `json:"recent"`
	Next     *nextExpectedBody `json:"next_expected"`
}

type activityQueue struct {
	Running  int `json:"running"`
	Waiting  int `json:"waiting"`
	Retrying int `json:"retrying"`
	Queued   int `json:"queued"` // in line, the interrupted ones included
	// Interrupted counts the queued jobs a restart put back in line (in Queued too).
	Interrupted int `json:"interrupted"`
	// Held: queued behind a section paused in Controls (also in Queued).
	Held int `json:"held"`
	// Budget: queued behind a stage's daily budget (migration 0033; also in Queued).
	Budget int `json:"budget"`
	// Service: queued because every AI service it may use is at its own
	// cap or turned off (also in Queued).
	Service int          `json:"service"`
	Groups  []queueGroup `json:"groups"`
}

type activityFailures struct {
	Window string         `json:"window"`
	Total  int            `json:"total"`
	Groups []failureGroup `json:"groups"`
}

type activityToday struct {
	Done     map[string]int `json:"done"`
	Failed   int            `json:"failed"`
	Sessions int            `json:"sessions"`
	Passed   int            `json:"passed"`
	Rejected int            `json:"rejected"`
	Rated    int            `json:"rated"`
	Ticker   []tickerItem   `json:"ticker"`
}

func jobSubject(v any) string {
	m, _ := v.(map[string]any)
	for _, k := range []string{"name", "symbol", "ticker", "subject", "identifier", "subject_id"} {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			s = strings.TrimSpace(s)
			if k == "identifier" || k == "subject_id" {
				if len(s) > 10 {
					s = s[:6] + "..." + s[len(s)-4:]
				}
			}
			return s
		}
	}
	return ""
}

func i64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int32:
		return int64(x)
	case int:
		return int64(x)
	case float64:
		return int64(x)
	}
	return 0
}

func str(v any) string { s, _ := v.(string); return s }

func tptr(v any) *time.Time {
	if t, ok := v.(time.Time); ok && !t.IsZero() {
		u := t.UTC()
		return &u
	}
	return nil
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	body, err := s.buildActivity(r.Context(), time.Now().UTC())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) buildActivity(ctx context.Context, now time.Time) (*activityBody, error) {
	b := &activityBody{Now: now, Stopped: s.killState(ctx), Running: []session{}, Services: []service{}}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	// The whole queue, not the newest 100.
	queued, err := many(ctx, s.pool, `select id::text as id, kind, subject, attempts, not_before, created_at, coalesce(error, '') as error
		from jobs where status = 'queued' order by priority desc, created_at limit 2000`)
	if err != nil {
		return nil, err
	}
	groups := map[string]*queueGroup{}
	var order []string
	// Controls (0032): a job whose section is paused is held, not waiting
	// on a service or its turn.
	held := map[string]string{}
	if ps, err := controls.Read(ctx, s.pool); err == nil {
		for _, st := range controls.Stages {
			if ps[st.Key].Paused {
				for _, k := range st.Kinds {
					held[k] = st.Label
				}
			}
		}
	}
	// Migration 0033: a job whose stage reached its daily budget waits for
	// the budget day to turn.
	budgeted := map[string]controls.Hold{}
	if l, err := controls.LoadLedger(ctx, s.pool, now); err == nil {
		budgeted = l.Holds()
	}
	// 13 Oct 2026: a kind whose every usable AI service is at its own cap or
	// turned off waits for a cap, a switch or the day to turn.
	services := map[string]controls.Block{}
	if sb := s.serviceBoard(ctx, now); sb != nil {
		services = sb.Blocks
	}
	pausedBy := map[string]int{}
	noKey := map[string]bool{}
	for _, row := range queued {
		raw := str(row["error"])
		state := "queued"
		switch {
		case held[str(row["kind"])] != "":
			state = "held"
		case budgeted[str(row["kind"])].Reason != "":
			state = "budget"
		case services[str(row["kind"])].Kind != "":
			state = "service"
		case strings.HasPrefix(raw, "waiting:"):
			state = "waiting"
			p, nk := waitingFor(raw)
			for _, id := range p {
				pausedBy[id]++
			}
			for _, id := range nk {
				noKey[id] = true
			}
		case queue.IsInterrupted(raw):
			// a restart stopped it and put it back in its old place: not an
			// error, so not "trying again after an error"
			state = "interrupted"
		case i64(row["attempts"]) > 0:
			state = "retrying"
		}
		kind := str(row["kind"])
		key := state + "|" + kind
		g := groups[key]
		if g == nil {
			g = &queueGroup{State: state, Kind: kind, Oldest: row["created_at"].(time.Time).UTC()}
			groups[key] = g
			order = append(order, key)
		}
		g.Count++
		if t := row["created_at"].(time.Time).UTC(); t.Before(g.Oldest) {
			g.Oldest = t
		}
		nb := tptr(row["not_before"])
		if nb != nil && nb.After(now) && (g.NextTry == nil || nb.Before(*g.NextTry)) {
			g.NextTry = nb
		}
		if len(g.Jobs) < 60 {
			j := activityJob{ID: str(row["id"]), Kind: kind, Subject: jobSubject(row["subject"]), CreatedAt: row["created_at"].(time.Time).UTC(),
				Attempts: i64(row["attempts"]), NotBefore: nb}
			if state != "waiting" && raw != "" {
				j.Raw = raw
			}
			g.Jobs = append(g.Jobs, j)
		}
		switch state {
		case "waiting":
			b.Queue.Waiting++
		case "retrying":
			b.Queue.Retrying++
		case "interrupted":
			b.Queue.Interrupted++
			b.Queue.Queued++
		case "held":
			b.Queue.Held++
			b.Queue.Queued++
		case "budget":
			b.Queue.Budget++
			b.Queue.Queued++
		case "service":
			b.Queue.Service++
			b.Queue.Queued++
		default:
			b.Queue.Queued++
		}
	}

	// Running jobs and the AI session inside each.
	running, err := many(ctx, s.pool, `select j.id::text as id, j.kind, j.subject, coalesce(j.started_at, j.created_at) as started_at,
		r.id::text as run_id, r.model, r.provider, r.role, coalesce(r.turns, 0) as turns, r.bundle_id::text as bundle_id,
		coalesce((select sum(c.cost_usd) from cost_ledger c where c.run_id = r.id), 0)::text as cost,
		(select count(*) from cost_ledger c where c.run_id = r.id and c.cost_usd is null) as unpriced,
		(select count(*) from tool_calls t where t.run_id = r.id) as actions,
		(select t.tool from tool_calls t where t.run_id = r.id order by t.ts desc limit 1) as last_tool,
		(select t.ts from tool_calls t where t.run_id = r.id order by t.ts desc limit 1) as last_at
		from jobs j left join lateral (select * from runs where job_id = j.id order by (status = 'running') desc, started_at desc limit 1) r on true
		where j.status = 'running' order by j.started_at`)
	if err != nil {
		return nil, err
	}
	for _, row := range running {
		kind := str(row["kind"])
		subj := jobSubject(row["subject"])
		label := capFirst(kindNoun(kind, 1))
		if subj != "" {
			label += " on " + subj
		}
		ss := session{JobID: str(row["id"]), Kind: kind, Label: label, Subject: subj, StartedAt: row["started_at"].(time.Time).UTC(),
			RunID: str(row["run_id"]), BundleID: str(row["bundle_id"]), Role: str(row["role"]), Model: str(row["model"]), Provider: str(row["provider"]),
			Steps: i64(row["turns"]), Actions: i64(row["actions"]), LastTool: str(row["last_tool"]), LastAt: tptr(row["last_at"]),
			CostUSD: str(row["cost"]), Unpriced: i64(row["unpriced"])}
		if ss.Model != "" && strings.HasPrefix(ss.Model, "code:") {
			ss.Model = ""
		}
		b.Running = append(b.Running, ss)
	}
	b.Queue.Running = len(b.Running)

	// Groups in a fixed state order, biggest first inside a state.
	rank := map[string]int{"held": 0, "budget": 1, "service": 2, "waiting": 3, "retrying": 4, "interrupted": 5, "queued": 6}
	sort.SliceStable(order, func(i, j int) bool {
		a, c := groups[order[i]], groups[order[j]]
		if rank[a.State] != rank[c.State] {
			return rank[a.State] < rank[c.State]
		}
		return a.Count > c.Count
	})
	for _, k := range order {
		g := groups[k]
		g.Label = countNoun(g.Count, g.Kind)
		verb := "wait"
		if g.Count == 1 {
			verb = "waits"
		}
		switch g.State {
		case "waiting":
			g.Sentence = g.Label + " " + verb + " for an AI service"
		case "retrying":
			g.Sentence = g.Label + " " + verb + " to try again"
		case "interrupted":
			g.Sentence = g.Label + ": " + lowerFirst(queue.InterruptedWords)
		case "held":
			g.Sentence = g.Label + " " + verb + ": " + held[g.Kind] + " is paused"
		case "budget":
			h := budgeted[g.Kind]
			g.Sentence = g.Label + " " + verb + ": " + h.Reason + "; it starts again at " + h.Until
		case "service":
			bl := services[g.Kind]
			g.Sentence, g.Detail = g.Label+" "+verb+": "+bl.Short, bl.Sentence
		default:
			g.Sentence = g.Label + " " + verb + " their turn"
			if g.Count == 1 {
				g.Sentence = g.Label + " waits its turn"
			}
		}
		b.Queue.Groups = append(b.Queue.Groups, *g)
	}
	if b.Queue.Groups == nil {
		b.Queue.Groups = []queueGroup{}
	}

	// AI services: status, cause, fix, the jobs parked on each, and today's use.
	provs, err := many(ctx, s.pool, `select p.provider, p.available, coalesce(p.reason, '') as reason, p.cooldown_until, p.updated_at,
		(p.available or p.cooldown_until is null or p.cooldown_until < now()) as usable,
		(select count(*) from cost_ledger c where c.provider = p.provider and c.day_utc = $1::date) as calls,
		(select coalesce(sum(c.cost_usd), 0) from cost_ledger c where c.provider = p.provider and c.day_utc = $1::date)::text as spent,
		(select count(*) from events e where e.app = 'research' and e.verb = 'cooled_down' and e.entity_id = p.provider and e.ts >= $2) as pauses
		from provider_status p order by p.provider`, day.Format("2006-01-02"), day)
	if err != nil {
		return nil, err
	}
	var pausedNames, pausedCauses, noKeyNames []string
	for _, row := range provs {
		id := str(row["provider"])
		sv := service{Provider: id, Name: events.ProviderName(id), Since: tptr(row["updated_at"]), Waiting: pausedBy[id],
			PausesDay: int(i64(row["pauses"])), CallsDay: i64(row["calls"]), SpentDay: str(row["spent"])}
		usable, _ := row["usable"].(bool)
		available, _ := row["available"].(bool)
		raw := str(row["reason"])
		switch {
		case noKey[id] && usable:
			sv.State, sv.Word, sv.Cause, sv.Fix = "no_key", "No key", "No API key is set", "Add the key to the secrets folder to use it."
			sv.Sentence = sv.Name + " has no API key, so we skip it."
			noKeyNames = append(noKeyNames, sv.Name)
		case usable:
			sv.State, sv.Word = "usable", "Usable"
			sv.Sentence = sv.Name + " is answering."
			if !available {
				sv.Sentence = sv.Name + " is back after a pause; the next call will show whether it holds."
			}
		default:
			code, phrase := providerPhrase(raw)
			cause := narrate.Cause(code, phrase)
			sv.State, sv.Word, sv.Code, sv.Raw = "paused", "Paused", code, raw
			sv.Cause = capFirst(cause)
			sv.ResumesAt = tptr(row["cooldown_until"])
			switch cause {
			case "out of credit":
				sv.Fix = "Top up at " + sv.Name + "; until then it pauses again after each try."
			case "out of quota":
				sv.Fix = "Check the plan and billing for " + sv.Name + "; until then it pauses again after each try."
			case "key rejected":
				sv.Fix = "Check the " + sv.Name + " API key."
			default:
				sv.Fix = "It resumes on its own."
			}
			sv.Sentence = narrate.ProviderReason(id, cause, timeOr(sv.ResumesAt))
			pausedNames = append(pausedNames, sv.Name)
			pausedCauses = append(pausedCauses, cause)
		}
		b.Services = append(b.Services, sv)
	}

	// Failures in the last 24 hours, grouped by plain cause.
	from := now.Add(-24 * time.Hour)
	fails, err := many(ctx, s.pool, `select 'job' as source, kind, subject, coalesce(error, '') as error, coalesce(finished_at, created_at) as at
		from jobs where status = 'failed' and coalesce(finished_at, created_at) > $1
		union all
		select 'session' as source, coalesce(j.kind, coalesce(r.role, 'session')) as kind, j.subject, coalesce(r.error, '') as error, coalesce(r.finished_at, r.started_at) as at
		from runs r left join jobs j on j.id = r.job_id where r.status = 'failed' and r.started_at > $1
		order by at desc limit 3000`, from)
	if err != nil {
		return nil, err
	}
	fg := map[string]*failureGroup{}
	var forder []string
	for _, row := range fails {
		raw := str(row["error"])
		cause, fix, _, code := plainError(raw)
		src, kind := str(row["source"]), str(row["kind"])
		key := src + "|" + kind + "|" + cause
		g := fg[key]
		at := row["at"].(time.Time).UTC()
		if g == nil {
			g = &failureGroup{Source: src, Kind: kind, Cause: cause, Fix: fix, First: at, Last: at, Raw: strings.TrimSpace(reVolatile.ReplaceAllString(raw, "…")), Code: code, Subjects: []string{}}
			if g.Raw == "" {
				g.Raw = "No error text was stored."
			}
			fg[key] = g
			forder = append(forder, key)
		}
		g.Count++
		if len(g.Times) < 300 {
			g.Times = append(g.Times, at)
		}
		if at.Before(g.First) {
			g.First = at
		}
		if at.After(g.Last) {
			g.Last = at
		}
		if n := jobSubject(row["subject"]); n != "" && len(g.Subjects) < 6 && !contains(g.Subjects, n) {
			g.Subjects = append(g.Subjects, n)
		}
		b.Failures.Total++
	}
	sort.SliceStable(forder, func(i, j int) bool { return fg[forder[i]].Last.After(fg[forder[j]].Last) })
	for _, k := range forder {
		g := fg[k]
		noun := countNoun(g.Count, g.Kind)
		if g.Source == "session" {
			noun = plainN(g.Count, "AI session")
		}
		g.Sentence = noun + " failed: " + lowerFirst(g.Cause)
		b.Failures.Groups = append(b.Failures.Groups, *g)
	}
	if b.Failures.Groups == nil {
		b.Failures.Groups = []failureGroup{}
	}
	b.Failures.Window = "last 24 hours"

	// Today, UTC: what finished, and the ticker's ratings and passes.
	b.Today.Done = map[string]int{}
	done, err := many(ctx, s.pool, `select kind, status, count(*) as n from jobs where status in ('done', 'failed') and finished_at >= $1 group by kind, status`, day)
	if err != nil {
		return nil, err
	}
	for _, row := range done {
		if str(row["status"]) == "done" {
			b.Today.Done[str(row["kind"])] = int(i64(row["n"]))
		} else {
			b.Today.Failed += int(i64(row["n"]))
		}
	}
	_ = s.pool.QueryRow(ctx, `select count(distinct run_id) from cost_ledger where day_utc = $1::date and run_id is not null`, day.Format("2006-01-02")).Scan(&b.Today.Sessions)
	evs, err := events.Since(ctx, s.pool, day, digestLimit)
	if err != nil {
		return nil, err
	}
	b.Today.Ticker = []tickerItem{}
	for i := len(evs) - 1; i >= 0; i-- {
		e := narrate.FromEvent(evs[i])
		name := ""
		for _, k := range []string{"subject_name", "symbol", "name", "subject", "identifier"} {
			if v, ok := e.Payload[k].(string); ok && strings.TrimSpace(v) != "" {
				name = strings.TrimSpace(v)
				break
			}
		}
		switch e.Verb {
		case events.PassedGate:
			b.Today.Passed++
			if name != "" && len(b.Today.Ticker) < 24 {
				b.Today.Ticker = append(b.Today.Ticker, tickerItem{Kind: "passed", Name: name, At: e.TS.UTC(), Word: "passed safety checks"})
			}
		case events.FailedGate:
			b.Today.Rejected++
		case events.Scouted, events.Synthesised:
			b.Today.Rated++
			it := tickerItem{Kind: "rated", Name: name, At: e.TS.UTC()}
			for _, k := range []string{"score", "score_total"} {
				if v, ok := e.Payload[k].(float64); ok {
					it.Score = &v
					break
				}
			}
			if e.Verb == events.Scouted {
				it.Word = "quick screen"
			} else {
				it.Word = "deep dive"
			}
			if name != "" && len(b.Today.Ticker) < 24 {
				b.Today.Ticker = append(b.Today.Ticker, it)
			}
		}
	}

	// Recent AI sessions for the stage: the last week, code-only runs (safety checks) left out.
	recent, err := many(ctx, s.pool, `select r.id::text as id, r.job_id::text as job_id, r.bundle_id::text as bundle_id, coalesce(j.kind, '') as kind,
		coalesce(r.role, '') as role, r.model, coalesce(r.provider, '') as provider, r.status, r.started_at, r.finished_at, coalesce(r.turns, 0) as turns,
		coalesce(r.error, '') as error, coalesce(sb.name, '') as sname, j.subject,
		coalesce((select sum(c.cost_usd) from cost_ledger c where c.run_id = r.id), 0)::text as cost,
		(select count(*) from cost_ledger c where c.run_id = r.id and c.cost_usd is null) as unpriced,
		(select count(*) from tool_calls t where t.run_id = r.id) as actions
		from runs r left join jobs j on j.id = r.job_id left join subjects sb on sb.id = r.subject_id
		where r.model not like 'code:%' and r.status <> 'running' and r.started_at > $1 order by r.started_at desc limit 40`, now.Add(-7*24*time.Hour))
	if err != nil {
		return nil, err
	}
	b.Recent = []recentSession{}
	for _, row := range recent {
		rs := recentSession{RunID: str(row["id"]), JobID: str(row["job_id"]), BundleID: str(row["bundle_id"]), Kind: str(row["kind"]), Role: str(row["role"]),
			Model: str(row["model"]), Provider: str(row["provider"]), Status: str(row["status"]), StartedAt: row["started_at"].(time.Time).UTC(),
			FinishedAt: tptr(row["finished_at"]), Steps: i64(row["turns"]), Actions: i64(row["actions"]), CostUSD: str(row["cost"]), Unpriced: i64(row["unpriced"])}
		if rs.Kind == "" && rs.BundleID != "" {
			rs.Kind = "research"
		}
		rs.Who = roleWho(rs.Role, rs.Kind)
		rs.Subject = str(row["sname"])
		if rs.Subject == "" {
			rs.Subject = jobSubject(row["subject"])
		}
		if raw := str(row["error"]); raw != "" {
			named := raw
			if reProvider.FindString(raw) == "" && rs.Provider != "" {
				named = rs.Provider + ": " + raw // a session knows its AI even when the error text does not
			}
			rs.Cause, rs.Fix, _, _ = plainError(named)
			rs.Raw = strings.TrimSpace(reVolatile.ReplaceAllString(raw, "…"))
		}
		b.Recent = append(b.Recent, rs)
	}

	b.Next = s.nextExpected(ctx)
	b.Lede = activityLede(b.Stopped, b.Running, b.Queue, pausedNames, pausedCauses, noKeyNames)
	b.Lede = serviceLede(b.Lede, b.Stopped, len(b.Running), b.Queue, b.Queue.Groups)
	return b, nil
}

func timeOr(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func plainN(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	// Keep a company name capitalised.
	for _, p := range []string{"Anthropic", "DeepSeek", "Gemini"} {
		if strings.HasPrefix(s, p) {
			return s
		}
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// serviceLede leads with the AI services' own caps and switches when they
// hold the queue and nothing runs: "6 jobs wait for an AI service. Nothing
// is running: 6 deep dives wait: DeepSeek's own ...". The kind with the
// most held jobs names the cause.
func serviceLede(l narrate.Lede, stopped bool, running int, q activityQueue, groups []queueGroup) narrate.Lede {
	if stopped || running > 0 || q.Service == 0 || q.Waiting > 0 {
		return l
	}
	var top *queueGroup
	for i := range groups {
		if groups[i].State == "service" && (top == nil || groups[i].Count > top.Count) {
			top = &groups[i]
		}
	}
	if top == nil {
		return l
	}
	head := "jobs wait for an AI service."
	if q.Service == 1 {
		head = "job waits for an AI service."
	}
	detail := top.Detail
	if detail == "" {
		detail = top.Sentence + "."
	}
	return narrate.Lede{Count: q.Service, Head: head, Detail: strings.TrimPrefix(detail, "Waiting for an AI service: ")}
}

// activityLede composes the screen's opening: a figure, a head and a detail.
// Running work leads; otherwise the queue, with the reason it is parked.
func activityLede(stopped bool, running []session, q activityQueue, paused, causes, noKey []string) narrate.Lede {
	waitingTotal := q.Waiting + q.Retrying + q.Queued
	services := servicesClause(paused, causes, noKey)
	if stopped {
		l := narrate.Lede{Head: "Mandate is stopped.", Detail: "Nothing new starts until you resume it."}
		if waitingTotal > 0 {
			l.Detail = fmt.Sprintf("%s held until you resume it.", plainN(waitingTotal, "job"))
		}
		return l
	}
	if len(running) > 0 {
		by := map[string]int{}
		var kinds []string
		for _, r := range running {
			if by[r.Kind] == 0 {
				kinds = append(kinds, r.Kind)
			}
			by[r.Kind]++
		}
		var parts []string
		for _, k := range kinds {
			parts = append(parts, countNoun(by[k], k))
		}
		l := narrate.Lede{Count: len(running), Head: "Running: " + andList(parts) + "."}
		switch {
		case q.Waiting > 0:
			l.Detail = fmt.Sprintf("%s for an AI service%s.", waitVerb(q.Waiting), services)
		case waitingTotal > 0:
			l.Detail = fmt.Sprintf("%s in the queue.", plainN(waitingTotal, "more job"))
		default:
			l.Detail = "Nothing else is queued."
		}
		return l
	}
	if q.Waiting > 0 {
		head := "jobs wait for an AI service."
		if q.Waiting == 1 {
			head = "job waits for an AI service."
		}
		detail := "Nothing is running" + services + "."
		if rest := q.Retrying + q.Queued; rest > 0 {
			detail += fmt.Sprintf(" %s more in the queue.", strconv.Itoa(rest))
		}
		return narrate.Lede{Count: q.Waiting, Head: head, Detail: detail}
	}
	if waitingTotal > 0 {
		head := "jobs are queued."
		if waitingTotal == 1 {
			head = "job is queued."
		}
		return narrate.Lede{Count: waitingTotal, Head: head, Detail: "Nothing is running yet."}
	}
	return narrate.Lede{Head: "Nothing is running or queued.", Detail: strings.TrimPrefix(services, "; ")}
}

func waitVerb(n int) string {
	if n == 1 {
		return "1 job waits"
	}
	return strconv.Itoa(n) + " jobs wait"
}

// servicesClause: "; Anthropic and DeepSeek are out of credit, Gemini has no key".
func servicesClause(paused, causes, noKey []string) string {
	var parts []string
	if len(paused) > 0 {
		same := true
		for _, c := range causes {
			if c != causes[0] {
				same = false
			}
		}
		be := "is"
		if len(paused) > 1 {
			be = "are"
		}
		if same && causes[0] == "out of credit" {
			parts = append(parts, andList(paused)+" "+be+" out of credit")
		} else if same {
			parts = append(parts, andList(paused)+" "+be+" paused ("+causes[0]+")")
		} else {
			parts = append(parts, andList(paused)+" "+be+" paused")
		}
	}
	if len(noKey) > 0 {
		has := "has"
		if len(noKey) > 1 {
			has = "have"
		}
		parts = append(parts, andList(noKey)+" "+has+" no key")
	}
	if len(parts) == 0 {
		return ""
	}
	return "; " + strings.Join(parts, ", ")
}

// PlainCause is a job or run error as a plain cause (plainError), for the
// notifications that group failed jobs by reason (core/internal/notify/watch).
func PlainCause(msg string) string {
	cause, _, _, _ := plainError(msg)
	return cause
}
