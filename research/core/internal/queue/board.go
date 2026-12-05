package queue

import (
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

// Job is one jobs row with what the queue page links to.
type Job struct {
	ID         string
	Kind       string
	Subject    string // the coin or asset in words
	SubjectID  string
	BundleID   string // the deep dive it belongs to, when there is one
	RunID      string // its newest AI session, when there is one
	Priority   int
	Status     string
	QueuedBy   string
	Trigger    string // jobs.subject.trigger: retry, watchlist, list_add
	Attempts   int
	NotBefore  *time.Time
	ParkedAt   *time.Time
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
	Error      string
	CostUSD    string
	Unpriced   int
	// Running only: the AI session inside it.
	Role     string
	Model    string
	Provider string
	Turns    int
	Steps    []Step
}

// Step is one part of a running deep dive: a researcher, the devil's
// advocate or the final review, with where it stands.
type Step struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	State string `json:"state"` // done, running, failed, skipped, waiting
}

// Typical is how long jobs of a kind take, from recent finished ones.
type Typical struct {
	Kind    string        `json:"kind"`
	Word    string        `json:"word"`
	Seconds int           `json:"seconds"`
	Samples int           `json:"samples"`
	Default bool          `json:"default"` // too few finished to measure; a fixed guess
	d       time.Duration // the same, for sums
}

// Defaults are the guesses used until a kind has three finished jobs in the
// last two weeks to measure.
var Defaults = map[string]time.Duration{
	"scout": time.Minute, "research": 15 * time.Minute, "research_single": 5 * time.Minute, "synthesis": 3 * time.Minute,
	"stage": 3 * time.Minute, "retro": 30 * time.Second, "fact_pack": 30 * time.Second, "predicate_check": 2 * time.Minute,
	"thesis_build": 5 * time.Minute, "book_review": 5 * time.Minute, "eval_replay": 10 * time.Minute,
	"position_note": 30 * time.Second, "idea_lines": time.Minute, "theme_note": 30 * time.Second, "theme_upside": time.Minute, "lead_plan": time.Minute, "asset_ask": time.Minute,
}

// Env is Mandate state that decides whether anything can start.
type Env struct {
	Stopped  bool   // the kill switch is on
	AllOff   bool   // every AI service is switched off
	Budget   string // "daily" or "monthly" when that budget is spent; the worker idles
	Lanes    int    // workers taking jobs; 1 today
	Expected []string
	// PausedAll: everything is paused from Controls (0032); running work
	// finishes, nothing new starts.
	PausedAll bool
	// Paused maps a job kind whose section is paused to that section's
	// name ("Deep research"); the worker does not claim those kinds.
	Paused map[string]string
	// Budgeted maps a job kind its stage's daily budget holds (migration
	// 0033) to why; the worker does not claim those kinds until the reset.
	Budgeted map[string]controls.Hold
	// Services maps a job kind whose every usable AI service is at its own
	// cap or turned off (controls.Plan) to why; the worker does not claim
	// those kinds until a cap or a switch changes or the day turns.
	Services map[string]controls.Block
	// Switches maps a job kind that runs on another AI service than its
	// step's first (the first is capped or off) to the move: a job that
	// waited for the first can run now.
	Switches map[string]controls.Switch
}

// Input is everything Build needs; Load fills it from the database.
type Input struct {
	Now       time.Time
	Running   []Job
	Queued    []Job
	Recent    []Job // finished, failed or cancelled in the last 24 hours, newest first
	Providers map[string]Provider
	Durations map[string]Typical
	Env       Env
	// Plain turns a raw error into a cause and a fix (api.plainError).
	Plain func(raw string) (cause, fix string)
}

// Links are the pages a row opens.
type Links struct {
	Asset    string `json:"asset,omitempty"`     // /assets/{id}
	DeepDive string `json:"deep_dive,omitempty"` // /deep-dives/{id}
	Session  string `json:"session,omitempty"`   // /runs/{id}
}

func linksOf(j Job) Links {
	var l Links
	if j.SubjectID != "" {
		l.Asset = "/assets/" + j.SubjectID
	}
	if j.BundleID != "" {
		l.DeepDive = "/deep-dives/" + j.BundleID
	}
	if j.RunID != "" {
		l.Session = "/runs/" + j.RunID
	}
	return l
}

// Row is the common part of every job row on the page.
type Row struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Word      string    `json:"word"` // "Deep dive"
	Subject   string    `json:"subject"`
	Title     string    `json:"title"` // "Deep dive on NEAR"
	Priority  int       `json:"priority"`
	YouQueued bool      `json:"you_queued"`
	By        string    `json:"by"` // "Queued by you", "Queued by Mandate"
	CreatedAt time.Time `json:"created_at"`
	Links     Links     `json:"links"`
}

// RunningRow is a job the worker is on now.
type RunningRow struct {
	Row
	StartedAt  time.Time `json:"started_at"`
	ElapsedS   int       `json:"elapsed_s"`
	TypicalS   int       `json:"typical_s"`
	RemainingS *int      `json:"remaining_s"`
	Over       bool      `json:"over"` // running longer than usual
	Who        string    `json:"who"`  // "Wallet data researcher"
	Model      string    `json:"model,omitempty"`
	Provider   string    `json:"provider,omitempty"`
	CostUSD    string    `json:"cost_usd"`
	Unpriced   int       `json:"unpriced"`
	Steps      []Step    `json:"steps"`
	Doing      string    `json:"doing"`    // "Wallet data researcher on DeepSeek V4 Pro"
	Sentence   string    `json:"sentence"` // "Usually takes about 15 minutes; about 4 minutes left."
}

// NextRow is a job that is due, in the worker's claim order.
type NextRow struct {
	Row
	Position   int        `json:"position"`
	Place      string     `json:"place"` // "4th in line, about 30 minutes"
	StartsInS  *int       `json:"starts_in_s"`
	StartsAt   *time.Time `json:"starts_at"`
	Why        string     `json:"why"`         // "It goes before the desk's own work"
	WasWaiting string     `json:"was_waiting"` // "Was waiting: DeepSeek was turned off in Settings. Ready now."
	// Interrupted: a restart stopped it mid-run and it went back in line in
	// its old place (worker/worker/shutdown.py); WasWaiting says so.
	Interrupted bool   `json:"interrupted"`
	Attempts    int    `json:"attempts"`
	Cause       string `json:"cause,omitempty"` // the error it is trying again after
	CanFront    bool   `json:"can_front"`
}

// WaitRow is a queued job that is not due yet: deferred or parked.
type WaitRow struct {
	Row
	Reason   string    `json:"reason"`
	Resolved bool      `json:"resolved"`
	Sentence string    `json:"sentence"` // the reason and when it is tried again
	RetryAt  time.Time `json:"retry_at"`
	Parked   bool      `json:"parked"`
	Raw      string    `json:"raw"`
	CanFront bool      `json:"can_front"`
	// Held: its section is paused in Controls; Stage names it.
	Held  bool   `json:"held"`
	Stage string `json:"stage,omitempty"`
	// Budget: its stage reached its daily budget (or has less left than
	// this job needs) and it waits for the budget day to turn; Held too.
	Budget bool `json:"budget,omitempty"`
	// Service: every AI service it may use is at its own cap or turned
	// off; Held too. Until is when the day (or month) turns, if that frees it.
	Service bool   `json:"service,omitempty"`
	Until   string `json:"until,omitempty"`
}

// DoneRow is a job that finished, failed or was cancelled in the last 24 hours.
type DoneRow struct {
	Row
	Status     string     `json:"status"` // done, failed, cancelled
	FinishedAt time.Time  `json:"finished_at"`
	TookS      *int       `json:"took_s"`
	CostUSD    string     `json:"cost_usd"`
	Cause      string     `json:"cause,omitempty"`
	Fix        string     `json:"fix,omitempty"`
	Raw        string     `json:"raw,omitempty"`
	Retry      *RetryLink `json:"retry"`
}

// RetryLink names the Try this step again endpoint for a failed job
// (api/retry.go): a deep dive by its bundle, anything else by its session.
type RetryLink struct {
	Target string `json:"target"` // bundle, run
	ID     string `json:"id"`
}

// KindCount is one kind's jobs by state.
type KindCount struct {
	Kind    string `json:"kind"`
	Word    string `json:"word"`
	Running int    `json:"running"`
	Next    int    `json:"next"`
	Waiting int    `json:"waiting"`
	Done    int    `json:"done"`
	Failed  int    `json:"failed"`
}

// Counts are the page's figures.
type Counts struct {
	Running   int         `json:"running"`
	Next      int         `json:"next"`
	Waiting   int         `json:"waiting"`
	Done      int         `json:"done"`
	Failed    int         `json:"failed"`
	Cancelled int         `json:"cancelled"`
	Yours     int         `json:"yours"` // queued by you, not started
	ByKind    []KindCount `json:"by_kind"`
}

// Order says why the queue is in this order.
type Order struct {
	Lanes    int      `json:"lanes"`
	Sentence string   `json:"sentence"`
	Rules    []string `json:"rules"`
}

// Board is GET /api/queue.
type Board struct {
	Now     time.Time `json:"now"`
	Stopped bool      `json:"stopped"`
	Blocked string    `json:"blocked"` // why nothing starts now, when nothing does
	// ServiceWait: "6 deep dives wait for an AI service: DeepSeek's cap is
	// reached and Anthropic is off."; empty when nothing waits on one.
	ServiceWait string       `json:"service_wait,omitempty"`
	Head        string       `json:"head"` // one sentence for the top of the page
	Detail      string       `json:"detail"`
	Order       Order        `json:"order"`
	Running     []RunningRow `json:"running"`
	Next        []NextRow    `json:"next"`
	NextTotal   int          `json:"next_total"`
	Waiting     []WaitRow    `json:"waiting"`
	WaitTotal   int          `json:"waiting_total"`
	Recent      []DoneRow    `json:"recent"`
	Counts      Counts       `json:"counts"`
	Typical     []Typical    `json:"typical"`
}

// Caps on the rows sent; the counts always cover every job.
const (
	MaxNext    = 200
	MaxWaiting = 200
	MaxRecent  = 60
)

// TypicalFor is the expected run time of a kind: measured, else the default.
func (in Input) TypicalFor(kind string) time.Duration {
	if t, ok := in.Durations[kind]; ok && t.Samples >= 3 && t.Seconds > 0 {
		return time.Duration(t.Seconds) * time.Second
	}
	if d, ok := Defaults[kind]; ok {
		return d
	}
	return 2 * time.Minute
}

func rowOf(j Job) Row {
	r := Row{ID: j.ID, Kind: j.Kind, Word: Title(j.Kind), Subject: j.Subject, Priority: j.Priority, YouQueued: j.QueuedBy == ByYou,
		CreatedAt: j.CreatedAt.UTC(), Links: linksOf(j)}
	r.Title = r.Word
	if j.Subject != "" {
		r.Title += " on " + j.Subject
	}
	r.By = "Queued by the desk"
	if r.YouQueued {
		r.By = "Queued by you"
		switch j.Trigger {
		case "retry":
			r.By = "Queued again by you"
		case "signoff":
			r.By = "Approved by you"
		case "list_add":
			r.By = "Queued by your list"
		}
	}
	return r
}

// Due reports whether the worker would claim j now: queued, a kind it
// handles, and no not_before in the future.
func Due(j Job, now time.Time) bool {
	return j.Status == "queued" && Known(j.Kind) && (j.NotBefore == nil || !j.NotBefore.After(now))
}

// ClaimOrder sorts jobs the way claim_job picks them: priority, then age.
func ClaimOrder(jobs []Job) {
	sort.SliceStable(jobs, func(a, b int) bool {
		if jobs[a].Priority != jobs[b].Priority {
			return jobs[a].Priority > jobs[b].Priority
		}
		if !jobs[a].CreatedAt.Equal(jobs[b].CreatedAt) {
			return jobs[a].CreatedAt.Before(jobs[b].CreatedAt)
		}
		return jobs[a].ID < jobs[b].ID
	})
}

// aiFree are the kinds that call no AI service, so they run with every
// service off.
var aiFree = map[string]bool{"retro": true, "fact_pack": true}

// Build composes the board. It is pure: the same input gives the same board.
func Build(in Input) Board {
	now := in.Now.UTC()
	lanes := in.Env.Lanes
	if lanes < 1 {
		lanes = 1
	}
	b := Board{Now: now, Stopped: in.Env.Stopped, Running: []RunningRow{}, Next: []NextRow{}, Waiting: []WaitRow{}, Recent: []DoneRow{}}
	kinds := map[string]*KindCount{}
	kc := func(kind string) *KindCount {
		if kinds[kind] == nil {
			kinds[kind] = &KindCount{Kind: kind, Word: capFirst(Word(kind, 2))}
		}
		return kinds[kind]
	}

	// Running now, and when each lane frees up.
	free := make([]time.Duration, 0, lanes)
	for _, j := range in.Running {
		started := j.CreatedAt
		if j.StartedAt != nil {
			started = *j.StartedAt
		}
		elapsed := now.Sub(started)
		if elapsed < 0 {
			elapsed = 0
		}
		typ := in.TypicalFor(j.Kind)
		rr := RunningRow{Row: rowOf(j), StartedAt: started.UTC(), ElapsedS: int(elapsed / time.Second), TypicalS: int(typ / time.Second),
			Who: RoleTitle(j.Role, j.Kind), Model: j.Model, Provider: j.Provider, CostUSD: j.CostUSD, Unpriced: j.Unpriced, Steps: j.Steps}
		if rr.Steps == nil {
			rr.Steps = []Step{}
		}
		rr.Doing = rr.Who
		if j.Model != "" {
			rr.Doing += " on " + j.Model
		}
		left := typ - elapsed
		if left <= 0 {
			rr.Over = true
			// past its usual time: assume it ends soon, not never
			left = typ / 10
			if left < time.Minute {
				left = time.Minute
			}
			rr.Sentence = "Running longer than usual: " + strings.TrimPrefix(About(typ), "about ") + " is typical for a " + Word(j.Kind, 1) + "."
		} else {
			s := int(left / time.Second)
			rr.RemainingS = &s
			rr.Sentence = "Usually takes " + About(typ) + "; " + About(left) + " left."
		}
		if len(free) < lanes {
			free = append(free, left)
		}
		b.Running = append(b.Running, rr)
		kc(j.Kind).Running++
	}
	for len(free) < lanes {
		free = append(free, 0)
	}

	// Due jobs in claim order, and the ones waiting on a reason or a time.
	var due, later, held []Job
	for _, j := range in.Queued {
		if !Known(j.Kind) {
			continue // the worker fails these on its next pass
		}
		if _, ok := in.Env.Paused[j.Kind]; ok {
			held = append(held, j)
			continue
		}
		if _, ok := in.Env.Budgeted[j.Kind]; ok {
			held = append(held, j)
			continue
		}
		if _, ok := in.Env.Services[j.Kind]; ok {
			held = append(held, j)
			continue
		}
		if Due(j, now) {
			due = append(due, j)
		} else {
			later = append(later, j)
		}
	}
	ClaimOrder(due)
	blocked := in.Env.Stopped || in.Env.Budget != "" || in.Env.PausedAll
	firstMandate := true
	for i, j := range due {
		pos := i + 1
		nr := NextRow{Row: rowOf(j), Position: pos, Attempts: j.Attempts, CanFront: j.Priority < PriorityYou}
		// the soonest lane takes the next job
		li := 0
		for k := range free {
			if free[k] < free[li] {
				li = k
			}
		}
		start := free[li]
		free[li] += in.TypicalFor(j.Kind)
		if !blocked && !(in.Env.AllOff && !aiFree[j.Kind]) {
			s := int(start / time.Second)
			at := now.Add(start)
			nr.StartsInS, nr.StartsAt = &s, &at
		}
		nr.Place = Place(pos, nr.StartsInS)
		switch {
		case j.Priority >= PriorityYou:
			nr.Why = "It goes before the desk's own work"
		case firstMandate && pos > 1:
			nr.Why = "The desk's own work goes after the jobs you queued"
		}
		if j.Priority < PriorityYou {
			firstMandate = false
		}
		if IsInterrupted(j.Error) {
			nr.Interrupted = true
			nr.WasWaiting = InterruptedWords + ". It keeps its place in line."
		} else if sw, moved := in.Env.Switches[j.Kind]; moved && ServiceReason(j.Error) {
			nr.WasWaiting = "Was waiting for an AI service. " + sw.Sentence + " Ready now."
		} else if IsWaiting(j.Error) {
			w := ReadWait(j.Error, in.Providers)
			if strings.HasPrefix(w.Reason, "Back in the queue") {
				nr.WasWaiting = w.Reason + "."
			} else {
				nr.WasWaiting = "Was waiting: " + lowerFirst(w.Reason) + ". Ready now."
			}
		} else if j.Attempts > 0 && j.Error != "" && in.Plain != nil && !strings.HasPrefix(j.Error, "queued again by you") {
			nr.Cause, _ = in.Plain(j.Error)
		}
		if len(b.Next) < MaxNext {
			b.Next = append(b.Next, nr)
		}
		kc(j.Kind).Next++
		if nr.YouQueued {
			b.Counts.Yours++
		}
	}
	b.NextTotal = len(due)
	b.Counts.Next = len(due)

	sort.SliceStable(later, func(a, c int) bool { return nb(later[a]).Before(nb(later[c])) })
	for _, j := range later {
		wr := WaitRow{Row: rowOf(j), RetryAt: nb(j).UTC(), Parked: j.ParkedAt != nil, Raw: strings.TrimSpace(j.Error), CanFront: true}
		if sw, moved := in.Env.Switches[j.Kind]; moved && ServiceReason(j.Error) {
			w := ReadWait(j.Error, in.Providers)
			wr.Reason, wr.Resolved, wr.Parked = strings.TrimSuffix(sw.Sentence, "."), true, wr.Parked || w.Parked
		} else if IsWaiting(j.Error) {
			w := ReadWait(j.Error, in.Providers)
			wr.Reason, wr.Resolved, wr.Parked = w.Reason, w.Resolved, wr.Parked || w.Parked
		} else {
			wr.Reason = "Set to start later"
		}
		switch {
		case wr.Resolved:
			wr.Sentence = wr.Reason + ", so it can run now. It is tried again at " + Clock(wr.RetryAt) + "; Move to front tries it sooner."
		case wr.Parked:
			wr.Sentence = wr.Reason + ". It comes back when an AI service is switched on or released."
		default:
			wr.Sentence = wr.Reason + ". It is tried again at " + Clock(wr.RetryAt) + "."
		}
		if len(b.Waiting) < MaxWaiting {
			b.Waiting = append(b.Waiting, wr)
		}
		kc(j.Kind).Waiting++
		if wr.YouQueued {
			b.Counts.Yours++
		}
	}
	// Held behind a paused section, a stage budget or the AI services' own
	// caps and switches: they wait for the operator or the reset.
	serviceHeld := map[string]int{}
	for _, j := range held {
		stage, paused := in.Env.Paused[j.Kind]
		wr := WaitRow{Row: rowOf(j), RetryAt: nb(j).UTC(), Raw: strings.TrimSpace(j.Error), Held: true, Stage: stage,
			Reason: stage + " is paused"}
		wr.Sentence = stage + " is paused, so it waits. It starts when you resume " + stage + " in Controls."
		if h, ok := in.Env.Budgeted[j.Kind]; !paused && ok {
			wr.Stage, wr.Budget, wr.Reason, wr.Sentence = h.Label, true, h.Reason, h.Sentence
		} else if sv, ok := in.Env.Services[j.Kind]; !paused && ok {
			wr.Stage, wr.Service, wr.Until = "", true, sv.Until
			if st, ok := controls.Find(sv.Stage); ok {
				wr.Stage = st.Label
			}
			wr.Reason, wr.Sentence = "Waiting for an AI service: "+sv.Pill, sv.Sentence
			serviceHeld[j.Kind]++
		}
		if len(b.Waiting) < MaxWaiting {
			b.Waiting = append(b.Waiting, wr)
		}
		kc(j.Kind).Waiting++
		if wr.YouQueued {
			b.Counts.Yours++
		}
	}
	b.ServiceWait = ServiceWaitSentence(serviceHeld, in.Env.Services)
	b.WaitTotal = len(later) + len(held)
	b.Counts.Waiting = len(later) + len(held)
	b.Counts.Running = len(in.Running)

	// The last day's finished and failed.
	for _, j := range in.Recent {
		fin := j.CreatedAt
		if j.FinishedAt != nil {
			fin = *j.FinishedAt
		}
		dr := DoneRow{Row: rowOf(j), Status: j.Status, FinishedAt: fin.UTC(), CostUSD: j.CostUSD}
		if j.StartedAt != nil && j.FinishedAt != nil {
			s := int(j.FinishedAt.Sub(*j.StartedAt) / time.Second)
			dr.TookS = &s
		}
		switch j.Status {
		case "done":
			b.Counts.Done++
			kc(j.Kind).Done++
		case "failed":
			b.Counts.Failed++
			kc(j.Kind).Failed++
			dr.Raw = strings.TrimSpace(j.Error)
			if in.Plain != nil {
				dr.Cause, dr.Fix = in.Plain(j.Error)
			}
			switch {
			case j.BundleID != "" && (j.Kind == "research" || j.Kind == "synthesis"):
				dr.Retry = &RetryLink{Target: "bundle", ID: j.BundleID}
			case j.RunID != "" && j.Kind == "scout":
				dr.Retry = &RetryLink{Target: "run", ID: j.RunID}
			}
		case "cancelled":
			b.Counts.Cancelled++
			dr.Cause = capFirst(strings.TrimSpace(j.Error))
			if dr.Cause == "" {
				dr.Cause = "Cancelled"
			}
		}
		if len(b.Recent) < MaxRecent {
			b.Recent = append(b.Recent, dr)
		}
	}

	for _, k := range kinds {
		b.Counts.ByKind = append(b.Counts.ByKind, *k)
	}
	sort.Slice(b.Counts.ByKind, func(a, c int) bool {
		x, y := b.Counts.ByKind[a], b.Counts.ByKind[c]
		tx, ty := x.Running+x.Next+x.Waiting, y.Running+y.Next+y.Waiting
		if tx != ty {
			return tx > ty
		}
		return x.Kind < y.Kind
	})
	if b.Counts.ByKind == nil {
		b.Counts.ByKind = []KindCount{}
	}
	for _, k := range Kinds {
		t := Typical{Kind: k, Word: Title(k), Seconds: int(in.TypicalFor(k) / time.Second)}
		if m, ok := in.Durations[k]; ok {
			t.Samples = m.Samples
		}
		t.Default = t.Samples < 3
		b.Typical = append(b.Typical, t)
	}

	b.Order = order(lanes)
	b.Blocked = blockedSentence(in.Env)
	b.Head, b.Detail = head(b)
	return b
}

func nb(j Job) time.Time {
	if j.NotBefore == nil {
		return j.CreatedAt
	}
	return *j.NotBefore
}

// Place is "Next in line, under a minute" or "4th in line, about 30 minutes";
// with no estimate (nothing can start now) just the position.
func Place(pos int, startsIn *int) string {
	p := Ordinal(pos) + " in line"
	if pos == 1 {
		p = "Next in line"
	}
	if startsIn == nil {
		return p
	}
	d := time.Duration(*startsIn) * time.Second
	if d < 50*time.Second {
		if pos == 1 {
			return "Next in line, starting shortly"
		}
		return p + ", starting shortly"
	}
	return p + ", " + About(d)
}

func order(lanes int) Order {
	o := Order{Lanes: lanes}
	if lanes == 1 {
		o.Sentence = "One worker takes one job at a time. It picks the jobs you queued first, then the desk's own work by its priority, oldest first within each."
	} else {
		o.Sentence = Plural(lanes, "worker", "workers") + " each take one job at a time. They pick the jobs you queued first, then the desk's own work by its priority, oldest first within each."
	}
	o.Rules = []string{
		"Jobs you queue go first: Try this step again, Research this coin, a list's research on add, and Move to front.",
		"Then the desk's own work: deep dives the initial screen picked, then initial screens, data snapshots and daily checks.",
		"Within the same priority, the oldest job goes first.",
		"A job waiting for an AI service, or set to start later, joins the line when its time comes.",
	}
	return o
}

func blockedSentence(e Env) string {
	switch {
	case e.Stopped:
		return "Everything is stopped, so nothing starts. Resume in the top bar to start the line again."
	case e.PausedAll:
		return "Everything is paused, so nothing new starts; running sessions finish. Resume everything in Controls to start the line again."
	case e.Budget == "monthly":
		return "This month's budget is spent, so nothing starts until the month turns or you raise it in Settings."
	case e.Budget != "":
		return "Today's budget is spent, so nothing starts until the budget day turns or you raise it in Settings."
	case e.AllOff:
		return "Every AI service is off, so jobs that need one wait. Switch one on in Settings."
	}
	return ""
}

func head(b Board) (string, string) {
	var parts []string
	if n := len(b.Running); n > 0 {
		parts = append(parts, Plural(n, "job", "jobs")+" running")
	} else {
		parts = append(parts, "Nothing running")
	}
	parts = append(parts, Plural(b.NextTotal, "job", "jobs")+" in line")
	if b.WaitTotal > 0 {
		parts = append(parts, Plural(b.WaitTotal, "job", "jobs")+" waiting")
	}
	h := andList(parts) + "."
	if strings.HasPrefix(h, "Nothing running and 0 jobs in line") && b.WaitTotal == 0 {
		h = "The queue is empty."
	}
	var detail string
	switch {
	case b.Blocked != "":
		detail = b.Blocked
	case b.ServiceWait != "" && len(b.Next) == 0:
		detail = b.ServiceWait
	case len(b.Next) > 0:
		n := b.Next[0]
		detail = "Next: " + lowerFirst(n.Title)
		if n.StartsInS != nil {
			if d := time.Duration(*n.StartsInS) * time.Second; d < 50*time.Second {
				detail += ", starting shortly"
			} else {
				detail += ", in " + About(d)
			}
		}
		detail += "."
	case len(b.Running) > 0:
		detail = "Nothing is waiting behind it."
	default:
		detail = "New work arrives from discovery, your lists and the daily passes."
	}
	return h, detail
}
