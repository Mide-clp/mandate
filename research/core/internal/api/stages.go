package api

// The pipeline by stage: each stage (safety check, screened, picked for a
// deep dive, ...) has its own page and its own switch. Read only.
//
//   GET /api/stages          the rail: every stage in flow order with its
//                            switch, today's and the week's counts (in,
//                            passed, dropped), what waits and what runs
//   GET /api/stages/{stage}  one stage's page: its rail entry and its items
//                            in groups (find, screen, scout, research,
//                            verdict, portfolio)
//
// Sign-off sits in the flow between Scouting and Deep research; its page is
// GET /api/signoff, so it has a rail entry here and no item list.

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/feeds"
	"github.com/mide-clp/mandate/research/core/internal/labels"
	"github.com/mide-clp/mandate/research/core/internal/signoff"
	"github.com/mide-clp/mandate/research/core/internal/themes"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

func (s *Server) stagesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/stages", s.getStages)
	mux.HandleFunc("GET /api/stages/{stage}", s.getStagePage)
}

// FlowKeys is the pipeline in the order a find moves through it, the two
// side stages last: Portfolio jobs and Themes.
var FlowKeys = []string{"find", "screen", "scout", "signoff", "research", "verdict", "portfolio", "themes"}

// sideStages sit beside the flow: they work on what you hold and watch
// (Portfolio jobs) or find what the flow then checks (Themes).
var sideStages = map[string]bool{"portfolio": true, "themes": true}

// stageTally is one window's counts. Passed and Dropped are null where the
// stage has no such outcome (Find new only finds).
type stageTally struct {
	In      int  `json:"in"`
	Passed  *int `json:"passed"`
	Dropped *int `json:"dropped"`
}

// tallyWords names a stage's counts: Safety check "checked", "passed",
// "dropped"; Verdict "researched", "watched", "rejected".
type tallyWords struct {
	In      string `json:"in"`
	Passed  string `json:"passed,omitempty"`
	Dropped string `json:"dropped,omitempty"`
	Waiting string `json:"waiting,omitempty"`
}

// railStage is one stage on the rail.
type railStage struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Help  string `json:"help"`
	// Side marks a stage beside the flow (Portfolio jobs).
	Side bool `json:"side"`
	// Switch: Paused and State from the stage's pause; for Sign-off, On is
	// the "Ask me before each deep dive" knob and Paused is never set.
	Paused bool `json:"paused"`
	// Off: off by default and never switched on (Themes), not a pause.
	Off   bool   `json:"off,omitempty"`
	Held  string `json:"held,omitempty"`
	State string `json:"state"`
	On    *bool  `json:"on,omitempty"`
	AI    bool   `json:"ai"`

	Today   stageTally `json:"today"`
	Week    stageTally `json:"week"`
	Waiting *int       `json:"waiting"`
	Running int        `json:"running"`
	Words   tallyWords `json:"words"`
	// Line is the stage's state in one plain sentence for the rail's tip and
	// the page's lede: "12 found today; 3 feeds on."
	Line string `json:"line"`
	// Service: while every AI service its jobs may use is at its own cap or
	// off, the Controls line ("Waiting: DeepSeek's own $2.00 daily cap is
	// reached and Anthropic is off. ...").
	Service string `json:"service,omitempty"`
}

type stagesBody struct {
	Now        time.Time   `json:"now"`
	KillSwitch bool        `json:"kill_switch"`
	AllPaused  bool        `json:"all_paused"`
	Stages     []railStage `json:"stages"`
	// ServiceWait: the operator's own jobs that wait because every AI
	// service they may use is at its own cap or off (What needs you).
	ServiceWait *yourServiceWait `json:"service_wait,omitempty"`
}

// stageItem is one thing at a stage with only the essentials: name, chain,
// one key number, why, when, and what happens next. Href opens the detail.
type stageItem struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Chain      string   `json:"chain,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Feed       string   `json:"feed,omitempty"`
	Value      *float64 `json:"value"`
	Unit       string   `json:"unit,omitempty"` // usd, score, count
	ValueLabel string   `json:"value_label,omitempty"`
	Why        string   `json:"why"`
	Reasons    []string `json:"reasons,omitempty"`
	// Labels are the find's or the asset's labels (Meme, Protocol, ...), in
	// chip order; Reason is why a feed listed it; Thesis is the Scout's one
	// line on why it could matter.
	Labels      []string  `json:"labels"`
	Reason      string    `json:"reason,omitempty"`
	Thesis      string    `json:"thesis,omitempty"`
	At          time.Time `json:"at"`
	State       string    `json:"state"`
	Next        string    `json:"next"`
	Href        string    `json:"href,omitempty"`
	CandidateID string    `json:"candidate_id,omitempty"`
	SubjectID   string    `json:"subject_id,omitempty"`
	JobID       string    `json:"job_id,omitempty"`
	BundleID    string    `json:"bundle_id,omitempty"`
	CostUSD     *float64  `json:"cost_usd,omitempty"`
	Chance      *float64  `json:"chance,omitempty"`
	Error       string    `json:"error,omitempty"`
	// waitWords: Why and Next already say what a queued job waits for.
	waitWords bool
}

type stageGroup struct {
	Key   string      `json:"key"`
	Label string      `json:"label"`
	Meta  string      `json:"meta"`
	Total int         `json:"total"`
	Items []stageItem `json:"items"`
}

// feedRow is one data source on Find new.
type feedRow struct {
	Feed  string `json:"feed"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Reads is what the feed reads, in plain words (feeds.Reads).
	Reads string `json:"reads,omitempty"`
	// Every is how often it checks, in minutes (its _minutes knob).
	Every     int        `json:"every_minutes,omitempty"`
	Enabled   bool       `json:"enabled"`
	Knob      string     `json:"knob,omitempty"`
	LastRun   *time.Time `json:"last_run"`
	LastOK    *time.Time `json:"last_ok"`
	LastError string     `json:"last_error,omitempty"`
	Today     int        `json:"today"`
	Week      int        `json:"week"`
}

type stagePage struct {
	Stage    railStage         `json:"stage"`
	Groups   []stageGroup      `json:"groups"`
	Feeds    []feedRow         `json:"feeds,omitempty"`
	Estimate *signoff.Estimate `json:"estimate,omitempty"`
}

// windows returns the start of today (UTC) and seven days ago.
func windows(now time.Time) (time.Time, time.Time) {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC), n.Add(-7 * 24 * time.Hour)
}

// tallySQL counts in, passed and dropped since $1 for each stage.
var tallySQL = map[string]string{
	"find": `select count(*), null::int, null::int from candidates where first_seen >= $1`,
	"screen": `select count(*), count(*) filter (where gate_passed), count(*) filter (where not gate_passed)
		from candidates where gate_at >= $1`,
	"scout": `select count(*), count(*) filter (where coalesce(priority, 0) >= 2), count(*) filter (where coalesce(priority, 0) = 0)
		from candidates where scouted_at >= $1 and scout is not null`,
	"signoff": `select (select count(*) from candidates where signoff_at >= $1),
		(select count(*) from candidates where signoff_decision = 'approved' and signoff_decided_at >= $1),
		(select count(*) from candidates where signoff_decision = 'rejected' and signoff_decided_at >= $1)`,
	"research": `select (select count(*) from run_bundles where started_at >= $1),
		(select count(*) from run_bundles where status = 'done' and finished_at >= $1),
		(select count(*) from run_bundles where status = 'failed' and finished_at >= $1)`,
	"verdict": `select (select count(*) from reports where created_at >= $1),
		(select count(*) from subject_events where to_status = 'watchlist' and ts >= $1),
		(select count(*) from subject_events where to_status = 'vetoed' and ts >= $1)`,
	"portfolio": `select (select count(*) from jobs where kind = any($2) and created_at >= $1),
		(select count(*) from jobs where kind = any($2) and status = 'done' and finished_at >= $1),
		(select count(*) from jobs where kind = any($2) and status = 'failed' and finished_at >= $1)`,
	"themes": `select (select count(*) from themes where first_detected_at >= $1),
		(select count(*) from themes where adopted_at >= $1),
		(select count(*) from theme_event where kind = 'dismissed' and created_at >= $1)`,
}

var stageWords = map[string]tallyWords{
	"find":      {In: "found"},
	"screen":    {In: "checked", Passed: "passed", Dropped: "dropped", Waiting: "waiting for a check"},
	"scout":     {In: "scouted", Passed: "rated high", Dropped: "rated low", Waiting: "waiting for the initial screen"},
	"signoff":   {In: "came to you", Passed: "approved", Dropped: "turned down", Waiting: "waiting for you"},
	"research":  {In: "started", Passed: "finished", Dropped: "failed", Waiting: "queued"},
	"verdict":   {In: "researched", Passed: "watched", Dropped: "rejected", Waiting: "waiting for your call"},
	"portfolio": {In: "queued", Passed: "done", Dropped: "failed", Waiting: "queued"},
	"themes":    {In: "found", Passed: "adopted", Dropped: "dismissed", Waiting: "proposals to adopt"},
}

func portfolioKinds() []string {
	st, _ := controls.Find("portfolio")
	return st.Kinds
}

func researchKinds() []string { return []string{"research", "research_single"} }

func (s *Server) tally(ctx context.Context, key string, since time.Time) stageTally {
	var t stageTally
	args := []any{since}
	if key == "portfolio" {
		args = append(args, portfolioKinds())
	}
	_ = s.pool.QueryRow(ctx, tallySQL[key], args...).Scan(&t.In, &t.Passed, &t.Dropped)
	return t
}

func (s *Server) count(ctx context.Context, sql string, args ...any) int {
	var n int
	_ = s.pool.QueryRow(ctx, sql, args...).Scan(&n)
	return n
}

// withService marks a running stage whose jobs wait for an AI service's own
// cap or switch: its state says so and Service carries the Controls line.
func withService(e railStage, sb *controls.ServiceBoard) railStage {
	if sb == nil || e.Paused || e.Held != "" {
		return e
	}
	if bl, _, ok := sb.StageBlock(e.Key); ok {
		e.State, e.Service = "Waiting for an AI service: "+bl.Pill, bl.Waiting
	}
	return e
}

// readRail builds every stage's rail entry in flow order.
func (s *Server) readRail(ctx context.Context, now time.Time) (stagesBody, error) {
	ps, err := controls.Read(ctx, s.pool)
	if err != nil {
		return stagesBody{}, err
	}
	kill := s.killState(ctx)
	out := stagesBody{Now: now.UTC(), KillSwitch: kill, AllPaused: ps[controls.All].Paused, Stages: []railStage{}}
	sb := s.serviceBoard(ctx, now)
	for _, k := range FlowKeys {
		out.Stages = append(out.Stages, withService(s.railEntry(ctx, k, ps, kill, now), sb))
	}
	out.ServiceWait = s.yourWait(ctx, sb)
	return out, nil
}

func (s *Server) railEntry(ctx context.Context, key string, ps map[string]controls.Pause, kill bool, now time.Time) railStage {
	day, week := windows(now)
	r := railStage{Key: key, Words: stageWords[key], Today: s.tally(ctx, key, day), Week: s.tally(ctx, key, week)}
	all := ps[controls.All]
	if key == "signoff" {
		on := signoff.On(ctx, s.pool)
		r.Label, r.On = "Research approvals", &on
		r.Help = "Ideas that rate high at the initial screen wait for your yes before their deep dive, which is what costs."
		r.State = "Off: high finds go straight to deep research"
		if on {
			r.State = "On: you approve each deep dive"
		}
	} else {
		st, _ := controls.Find(key)
		p := ps[key]
		r.Label, r.Help, r.AI, r.Paused, r.Side = st.Label, st.Help, st.AI, p.Paused, sideStages[key]
		switch {
		case p.Paused && key == "themes" && p.Default:
			r.State, r.Off = "Off: switch it on to look for themes", true
		case p.Paused:
			r.State = "Paused by " + controls.Who(p.By) + " at " + clock(p.At)
		case kill:
			r.State, r.Held = "Held: everything is stopped", "Everything is stopped (Stop everything), so nothing starts."
		case all.Paused:
			r.State, r.Held = "Held: everything is paused", "Everything is paused, so this does not start new work either."
		default:
			r.State = "Running"
		}
	}
	waiting := func(n int) { r.Waiting = &n }
	switch key {
	case "screen":
		waiting(s.count(ctx, `select count(*) from candidates where status in ('new', 'gating')`))
		r.Running = s.count(ctx, `select count(*) from candidates where status = 'gating'`)
	case "scout":
		n, _ := controls.Behind(ctx, s.pool, "scout")
		waiting(n)
		r.Running = s.count(ctx, `select count(*) from jobs where status = 'running' and kind = 'scout'`)
	case "signoff":
		n, _ := signoff.Count(ctx, s.pool)
		waiting(n)
	case "research":
		waiting(s.count(ctx, `select count(*) from jobs where status = 'queued' and kind = any($1)`, researchKinds()))
		r.Running = s.count(ctx, `select count(*) from run_bundles where status = 'running'`)
	case "verdict":
		waiting(s.count(ctx, `select count(*) from subjects where status = 'researched'`))
	case "portfolio":
		waiting(s.count(ctx, `select count(*) from jobs where status = 'queued' and kind = any($1)`, portfolioKinds()))
		r.Running = s.count(ctx, `select count(*) from jobs where status = 'running' and kind = any($1)`, portfolioKinds())
	case "themes":
		waiting(s.count(ctx, `select count(*) from themes where status = 'proposed'`))
		r.Running = s.count(ctx, `select count(*) from jobs where status = 'running' and kind in ('theme_draft', 'theme_note', 'theme_upside')`)
	}
	r.Line = railLine(r, s.feedsOn(ctx))
	return r
}

// feedsOn counts the data sources switched on, and how many there are.
func (s *Server) feedsOn(ctx context.Context) [2]int {
	var on [2]int
	for _, f := range feedNames {
		on[1]++
		if knobs.Bool(ctx, s.pool, "feed_"+f+"_enabled") {
			on[0]++
		}
	}
	return on
}

func railLine(r railStage, feeds [2]int) string {
	w := r.Words
	parts := []string{countWord(r.Today.In) + " " + w.In + " today"}
	if r.Today.Passed != nil && r.Today.In > 0 {
		parts[0] += ", " + countWord(*r.Today.Passed) + " " + w.Passed
		if r.Today.Dropped != nil && *r.Today.Dropped > 0 {
			parts[0] += ", " + countWord(*r.Today.Dropped) + " " + w.Dropped
		}
	}
	if r.Running > 0 {
		parts = append(parts, countWord(r.Running)+" running now")
	}
	if r.Waiting != nil && *r.Waiting > 0 {
		parts = append(parts, countWord(*r.Waiting)+" "+w.Waiting)
	}
	if r.Key == "find" {
		parts = append(parts, countWord(feeds[0])+" of "+countWord(feeds[1])+" sources on")
	}
	return upper(strings.Join(parts, "; ")) + "."
}

func countWord(n int) string {
	if n == 0 {
		return "none"
	}
	return itoa(n)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (s *Server) getStages(w http.ResponseWriter, r *http.Request) {
	out, err := s.readRail(r.Context(), time.Now())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getStagePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.PathValue("stage")
	build, ok := map[string]func(context.Context, time.Time) ([]stageGroup, error){
		"find": s.findGroups, "screen": s.screenGroups, "scout": s.scoutGroups,
		"research": s.researchGroups, "verdict": s.verdictGroups, "portfolio": s.portfolioGroups, "themes": s.themeGroups,
	}[key]
	if !ok {
		msg := "there is no stage page called " + key + "; the stages are find, screen, scout, research, verdict, portfolio and themes" // words-ok: the stage page keys
		if key == "signoff" {
			msg = "sign-off has its own page: GET /api/signoff"
		}
		writeErr(w, http.StatusNotFound, msg)
		return
	}
	now := time.Now()
	ps, err := controls.Read(ctx, s.pool)
	if err != nil {
		writeDBErr(w, err)
		return
	}
	page := stagePage{Stage: withService(s.railEntry(ctx, key, ps, s.killState(ctx), now), s.serviceBoard(ctx, now))}
	if page.Groups, err = build(ctx, now); err != nil {
		writeDBErr(w, err)
		return
	}
	switch key {
	case "find":
		if page.Feeds, err = s.feedRows(ctx, now); err != nil {
			writeDBErr(w, err)
			return
		}
	case "research":
		e := signoff.Quote(ctx, s.pool)
		page.Estimate = &e
	}
	writeJSON(w, http.StatusOK, page)
}

// The data sources, in the order Settings lists them.
var feedNames = []string{"dexscreener", "geckoterminal", "coingecko", "exchange_listings", "defillama", "defillama_fees", "coingecko_categories", "mispricing", "theme"}

func (s *Server) feedRows(ctx context.Context, now time.Time) ([]feedRow, error) {
	day, week := windows(now)
	out := []feedRow{}
	seen := map[string]bool{}
	add := func(f string) error {
		seen[f] = true
		row := feedRow{Feed: f, Label: f, Enabled: true, Reads: feeds.Reads[f]}
		if k, ok := knobs.Find("feed_" + f + "_enabled"); ok {
			row.Label, row.Help, row.Knob = k.Label, k.Help, k.Key
			row.Enabled = knobs.Bool(ctx, s.pool, k.Key)
		}
		if _, ok := knobs.Find("feed_" + f + "_minutes"); ok {
			row.Every = int(knobs.Minutes(ctx, s.pool, "feed_"+f+"_minutes").Minutes())
		}
		var lastErr *string
		_ = s.pool.QueryRow(ctx, `select last_run, last_ok, left(last_error, 200) from feed_status where feed = $1`, f).Scan(&row.LastRun, &row.LastOK, &lastErr)
		if lastErr != nil {
			row.LastError = *lastErr
		}
		if err := s.pool.QueryRow(ctx, `select count(*) filter (where first_seen >= $2), count(*) from candidates
			where $1 = any(feeds) and first_seen >= $3`, f, day, week).Scan(&row.Today, &row.Week); err != nil {
			return err
		}
		out = append(out, row)
		return nil
	}
	for _, f := range feedNames {
		if err := add(f); err != nil {
			return nil, err
		}
	}
	rows, err := s.pool.Query(ctx, `select feed from feed_status order by feed`)
	if err != nil {
		return nil, err
	}
	var extra []string
	for rows.Next() {
		var f string
		if rows.Scan(&f) == nil && !seen[f] {
			extra = append(extra, f)
		}
	}
	rows.Close()
	for _, f := range extra {
		if err := add(f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// candCols reads a candidate as a stage item (candidates as c).
const candCols = `c.id::text, coalesce(c.symbol, ''), coalesce(c.name, ''), c.identifier, coalesce(c.chain, ''), coalesce(c.kind, 'token'),
	coalesce(c.feeds, '{}'), c.status, c.gate_passed, coalesce(c.priority, -1), coalesce(c.signals, '{}'::jsonb),
	coalesce(c.gate_result->'reasons', '[]'::jsonb), coalesce(c.drop_reason, ''), coalesce(c.scout, '{}'::jsonb),
	coalesce(c.subject_id::text, ''), c.first_seen, c.gate_at, c.scouted_at, c.last_seen, c.seen_count,
	coalesce(c.labels, '{}'), coalesce(c.reason, '')`

type candRow struct {
	stageItem
	status     string
	gatePassed *bool
	priority   int
	signals    map[string]float64
	reasons    []string
	dropReason string
	scout      struct {
		OneLine    string   `json:"one_line"`
		Why        []string `json:"why"`
		RedFlags   []string `json:"red_flags"`
		Confidence float64  `json:"confidence"`
		Thesis     string   `json:"thesis"`
	}
	firstSeen, lastSeen time.Time
	gateAt, scoutedAt   *time.Time
	seenCount           int
}

func (s *Server) candidates(ctx context.Context, where string, args ...any) ([]candRow, error) {
	rows, err := s.pool.Query(ctx, `select `+candCols+` from candidates c where `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []candRow{}
	for rows.Next() {
		var c candRow
		var symbol, name, ident string
		var feeds []string
		var signals, reasons, scout []byte
		if err := rows.Scan(&c.ID, &symbol, &name, &ident, &c.Chain, &c.Kind, &feeds, &c.status, &c.gatePassed, &c.priority, &signals,
			&reasons, &c.dropReason, &scout, &c.SubjectID, &c.firstSeen, &c.gateAt, &c.scoutedAt, &c.lastSeen, &c.seenCount,
			&c.Labels, &c.Reason); err != nil {
			return nil, err
		}
		c.Labels = labels.Normalise(c.Labels)
		c.Name = signoff.Label(symbol, name, ident)
		if symbol != "" && name != "" && !strings.EqualFold(symbol, name) {
			c.Name = name + " ($" + strings.ToUpper(symbol) + ")"
		}
		c.Feed = strings.Join(feeds, ", ")
		_ = json.Unmarshal(signals, &c.signals)
		_ = json.Unmarshal(reasons, &c.reasons)
		_ = json.Unmarshal(scout, &c.scout)
		c.Thesis = c.scout.Thesis
		c.CandidateID = c.ID
		c.Href = "/ideas?pick=" + c.ID
		if c.SubjectID != "" {
			c.Href = "/assets/" + c.SubjectID
		}
		c.State = c.status
		c.Next = nextFor(c.status, c.priority)
		out = append(out, c)
	}
	return out, rows.Err()
}

// nextFor is what happens next to a find with this status, in words.
func nextFor(status string, priority int) string {
	switch status {
	case "new":
		return "Waits for the safety check"
	case "gating":
		return "Being checked now"
	case "gated":
		return "Passed; waits for the initial screen"
	case "scouted":
		return "Rated medium: kept, no deep dive"
	case "picked":
		return "Picked for a deep dive"
	case "awaiting_signoff":
		return "Waits for research approval"
	case "signoff_rejected":
		return "Turned down by you"
	case "promoted":
		return "Researched"
	case "dropped":
		if priority == 0 {
			return "Screened out: a low screen rating"
		}
		return "Dropped at the safety check"
	}
	return upper(strings.ReplaceAll(status, "_", " "))
}

// money picks the one number that says most about a find: money locked for a
// protocol, money in its trading pools for a token, else nothing.
func (c *candRow) money() {
	for _, k := range []struct{ key, label string }{{"tvl_usd", "TVL"}, {"liquidity_usd", "liquidity"}, {"market_cap_usd", "market cap"}} {
		if v, ok := c.signals[k.key]; ok && v > 0 {
			f := v
			c.Value, c.Unit, c.ValueLabel = &f, "usd", k.label
			return
		}
	}
}

func (c *candRow) scoutScore() {
	if c.priority < 0 {
		return
	}
	f := math.Min(100, math.Round(float64(c.priority)*25+c.scout.Confidence*25))
	c.Value, c.Unit, c.ValueLabel = &f, "score", "Screen rating"
}

func group(key, label, meta string, total int, items []stageItem) stageGroup {
	if items == nil {
		items = []stageItem{}
	}
	return stageGroup{Key: key, Label: label, Meta: meta, Total: total, Items: items}
}

const groupLimit = 25

func (s *Server) findGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	day, week := windows(now)
	cs, err := s.candidates(ctx, `c.first_seen >= $1 order by c.first_seen desc limit 60`, week)
	if err != nil {
		return nil, err
	}
	var today, earlier []stageItem
	for _, c := range cs {
		c.money()
		c.At = c.firstSeen
		c.Why = "Listed by " + feedWords(c.Feed)
		if c.seenCount > 1 {
			c.Why += ", seen " + itoa(c.seenCount) + " times"
		}
		if c.firstSeen.After(day) || c.firstSeen.Equal(day) {
			today = append(today, c.stageItem)
		} else {
			earlier = append(earlier, c.stageItem)
		}
	}
	t, wk := s.tally(ctx, "find", day).In, s.tally(ctx, "find", week).In
	return []stageGroup{
		group("today", "Found today", "newest first", t, cap25(today)),
		group("week", "Earlier this week", "newest first", wk-t, cap25(earlier)),
	}, nil
}

func cap25(xs []stageItem) []stageItem {
	if len(xs) > groupLimit {
		return xs[:groupLimit]
	}
	return xs
}

var feedWord = map[string]string{"dexscreener": "DexScreener", "coingecko": "CoinGecko", "defillama": "DefiLlama", "mispricing": "the valuation check", "manual": "you",
	"geckoterminal": "GeckoTerminal", "defillama_fees": "DefiLlama fees", "exchange_listings": "an exchange listing", "coingecko_categories": "CoinGecko categories", "theme": "a theme"}

func feedWords(feeds string) string {
	if feeds == "" {
		return "a data source"
	}
	parts := strings.Split(feeds, ", ")
	for i, p := range parts {
		if w, ok := feedWord[p]; ok {
			parts[i] = w
		}
	}
	return andWords(parts)
}

// checkWords names a safety check by what failing it means.
var checkWords = map[string]string{
	"blocklist":                "On the blocklist",
	"mint_authority_revoked":   "Its maker can still create new tokens",
	"freeze_authority_revoked": "Its maker can still freeze wallets",
	"token2022_extensions":     "Risky token features",
	"top10_concentration":      "Too much held by the top 10 wallets",
	"holder_count":             "Too few holders",
	"liquidity_usd":            "Too little liquidity",
	"volume_to_liquidity":      "Unhealthy trading volume",
	"pair_age":                 "Trading pair too new",
	"lp_locked_or_burned":      "Pool money not locked",
	"goplus_flags":             "Flagged by a contract scanner",
	"website_and_social":       "No website or social accounts",
	"tvl_floor":                "TVL too low",
	"fees_exist":               "Earns no fees",
	"dev_activity":             "Too little work on its code",
	"mcap_band":                "Market cap out of range",
}

// CompactUSD prints a market-sized dollar figure the way the console does:
// $940, $3.1k, $50k, $1.2M, $2B (a trailing .0 dropped).
func CompactUSD(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	f := func(x float64, unit string) string {
		t := strconv.FormatFloat(math.Round(x*10)/10, 'f', 1, 64)
		return sign + "$" + strings.TrimSuffix(t, ".0") + unit
	}
	switch {
	case v >= 1e9:
		return f(v/1e9, "B")
	case v >= 1e6:
		return f(v/1e6, "M")
	case v >= 1e3:
		return f(v/1e3, "k")
	}
	return sign + "$" + strconv.FormatFloat(math.Round(v), 'f', 0, 64)
}

var (
	liquidityRe = regexp.MustCompile(`^best pair liquidity is (-?[\d.]+) USD, below (-?[\d.]+)$`)
	tvlRe       = regexp.MustCompile(`^TVL is (-?[\d.]+) USD with a 7-day change of (-?[\d.]+)%`)
	mcapRe      = regexp.MustCompile(`^market cap (-?[\d.]+) USD, volume to cap ([\d.]+)`)
	feesRe      = regexp.MustCompile(`^30-day fees are (-?[\d.]+) USD`)
	usdRe       = regexp.MustCompile(`(-?\d+(?:\.\d+)?) USD\b`)
)

func parseNum(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

// plainMoney rewrites a check's claim so its money reads in plain words:
// "best pair liquidity is 3120 USD, below 50000" becomes "best pair has
// $3.1k in liquidity, below $50k"; any other "N USD" becomes "$N" compact.
func plainMoney(claim string) string {
	if m := liquidityRe.FindStringSubmatch(claim); m != nil {
		return "best pair has " + CompactUSD(parseNum(m[1])) + " in liquidity, below " + CompactUSD(parseNum(m[2]))
	}
	if m := tvlRe.FindStringSubmatchIndex(claim); m != nil {
		return CompactUSD(parseNum(claim[m[2]:m[3]])) + " locked, " + claim[m[4]:m[5]] + "% in 7 days" + claim[m[1]:]
	}
	if m := mcapRe.FindStringSubmatchIndex(claim); m != nil {
		return "market cap " + CompactUSD(parseNum(claim[m[2]:m[3]])) + ", daily volume " + claim[m[4]:m[5]] + " of it" + claim[m[1]:]
	}
	if m := feesRe.FindStringSubmatchIndex(claim); m != nil {
		return CompactUSD(parseNum(claim[m[2]:m[3]])) + " in fees over 30 days" + claim[m[1]:]
	}
	return usdRe.ReplaceAllStringFunc(claim, func(x string) string { return CompactUSD(parseNum(strings.TrimSuffix(x, " USD"))) })
}

var softRe = regexp.MustCompile(`^soft checks: (\d+) of (\d+) passed$`)
var triesRe = regexp.MustCompile(`^could not be checked after (\d+) tries: (\w+):`)

// CheckWords turns one gate reason ("holder_count: fewer than 100 holders
// (40 seen)") into plain words: "Too few holders: fewer than 100 holders (40
// seen)".
func CheckWords(reason string) string {
	if m := softRe.FindStringSubmatch(reason); m != nil {
		return "Passed only " + m[1] + " of " + m[2] + " softer checks"
	}
	if m := triesRe.FindStringSubmatch(reason); m != nil {
		name := checkWords[m[2]]
		if name == "" {
			name = strings.ReplaceAll(m[2], "_", " ")
		}
		return "Could not be checked after " + m[1] + " tries: " + strings.ToLower(name[:1]) + name[1:]
	}
	name, rest, ok := strings.Cut(reason, ": ")
	if !ok {
		return upper(reason)
	}
	rest = plainMoney(rest)
	if w, ok := checkWords[name]; ok {
		return w + ": " + rest
	}
	return upper(strings.ReplaceAll(name, "_", " ")) + ": " + rest
}

func (c *candRow) dropWhy() string {
	if c.dropReason != "" {
		return upper(c.dropReason)
	}
	if len(c.reasons) > 0 {
		return CheckWords(c.reasons[0])
	}
	return "Failed the safety check"
}

func (s *Server) screenGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	_, week := windows(now)
	waiting, err := s.candidates(ctx, `c.status in ('new', 'gating') order by c.status = 'gating' desc, c.last_seen asc limit $1`, groupLimit)
	if err != nil {
		return nil, err
	}
	var w []stageItem
	for _, c := range waiting {
		c.money()
		c.At = c.lastSeen
		c.Why = "Listed by " + feedWords(c.Feed)
		if c.status == "gating" {
			c.Why = "Being checked now"
		}
		w = append(w, c.stageItem)
	}
	passed, err := s.candidates(ctx, `c.gate_passed and c.gate_at >= $1 order by c.gate_at desc limit $2`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	var p []stageItem
	for _, c := range passed {
		c.money()
		c.At = *c.gateAt
		c.State = "passed"
		c.Why = "Passed every hard check"
		p = append(p, c.stageItem)
	}
	dropped, err := s.candidates(ctx, `c.gate_passed = false and c.gate_at >= $1 order by c.gate_at desc limit $2`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	var d []stageItem
	for _, c := range dropped {
		c.money()
		c.At = *c.gateAt
		c.State = "dropped"
		c.Next = "Dropped at the safety check"
		c.Why = c.dropWhy()
		// the other checks that failed; the first is the why
		if c.dropReason == "" && len(c.reasons) > 1 {
			for _, r := range c.reasons[1:] {
				c.Reasons = append(c.Reasons, CheckWords(r))
			}
		}
		d = append(d, c.stageItem)
	}
	nw := s.count(ctx, `select count(*) from candidates where status in ('new', 'gating')`)
	np := s.count(ctx, `select count(*) from candidates where gate_passed and gate_at >= $1`, week)
	nd := s.count(ctx, `select count(*) from candidates where gate_passed = false and gate_at >= $1`, week)
	return []stageGroup{
		group("waiting", "Waiting for a check", "oldest first", nw, w),
		group("dropped", "Dropped", "the check that failed; last 7 days", nd, d),
		group("passed", "Passed", "on to the initial screen; last 7 days", np, p),
	}, nil
}

func (s *Server) scoutGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	_, week := windows(now)
	band := func(where string) ([]stageItem, int, error) {
		cs, err := s.candidates(ctx, `c.scout is not null and c.scouted_at >= $1 and `+where+` order by c.scouted_at desc limit $2`, week, groupLimit)
		if err != nil {
			return nil, 0, err
		}
		var out []stageItem
		for _, c := range cs {
			c.scoutScore()
			c.At = *c.scoutedAt
			c.Why = c.scout.OneLine
			c.Reasons = append(append([]string{}, firstN(c.scout.Why, 2)...), firstN(c.scout.RedFlags, 1)...)
			if c.Why == "" && len(c.scout.Why) > 0 {
				c.Why = c.scout.Why[0]
			}
			out = append(out, c.stageItem)
		}
		n := s.count(ctx, `select count(*) from candidates c where c.scout is not null and c.scouted_at >= $1 and `+where, week)
		return out, n, nil
	}
	hi, nh, err := band(`coalesce(c.priority, 0) >= 2`)
	if err != nil {
		return nil, err
	}
	md, nm, err := band(`c.priority = 1`)
	if err != nil {
		return nil, err
	}
	lo, nl, err := band(`coalesce(c.priority, 0) = 0`)
	if err != nil {
		return nil, err
	}
	return []stageGroup{
		group("high", "Rated high", "picked for a deep dive; last 7 days", nh, hi),
		group("medium", "Rated medium", "kept as screened, no deep dive", nm, md),
		group("low", "Rated low", "dropped", nl, lo),
	}, nil
}

func firstN(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func (s *Server) researchGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	_, week := windows(now)
	bundles := func(where string, args ...any) ([]stageItem, error) {
		rows, err := s.pool.Query(ctx, `select b.id::text, coalesce(s.name, s.identifier, 'Unknown asset'), coalesce(s.chain, ''), coalesce(s.kind, ''),
			coalesce(b.subject_id::text, ''), coalesce(b.job_id::text, ''), b.status, b.cost_usd::float8, b.started_at, b.finished_at,
			coalesce(left(b.error, 300), ''), p.score_total::float8, p.confidence::float8, coalesce(p.summary, '')
			from run_bundles b left join subjects s on s.id = b.subject_id
			left join lateral (select score_total, confidence, summary from reports where bundle_id = b.id order by created_at desc limit 1) p on true
			where `+where, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []stageItem
		for rows.Next() {
			var it stageItem
			var cost, score, conf *float64
			var started time.Time
			var finished *time.Time
			var summary string
			if err := rows.Scan(&it.BundleID, &it.Name, &it.Chain, &it.Kind, &it.SubjectID, &it.JobID, &it.State, &cost, &started, &finished,
				&it.Error, &score, &conf, &summary); err != nil {
				return nil, err
			}
			it.ID, it.Href, it.CostUSD, it.At, it.Chance = it.BundleID, "/deep-dives/"+it.BundleID, cost, started, conf
			it.Value, it.Unit, it.ValueLabel = cost, "usd", "cost so far"
			if finished != nil {
				it.At = *finished
			}
			switch it.State {
			case "running":
				it.Why, it.Next = "Researchers are working on it", "A verdict when it finishes"
			case "done":
				it.ValueLabel = "cost"
				it.Why = firstSentence(summary)
				if it.Why == "" {
					it.Why = "Finished with a report"
				}
				if score != nil {
					it.Reasons = []string{"Evidence strength " + trimFloat(*score) + "/100"}
				}
				it.Next = "Waits for your Watch or Reject"
			case "failed":
				it.ValueLabel = "spent"
				it.Why = it.Error
				it.Next = "Open it to try the failed step again"
				if strings.HasPrefix(strings.ToLower(it.Error), "interrupted by a restart") {
					it.State, it.Next = "interrupted", "Picked up again from where it stopped"
				}
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}
	running, err := bundles(`b.status = 'running' order by b.started_at limit $1`, groupLimit)
	if err != nil {
		return nil, err
	}
	finished, err := bundles(`b.status = 'done' and b.finished_at >= $1 order by b.finished_at desc limit $2`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	failed, err := bundles(`b.status = 'failed' and b.finished_at >= $1 order by b.finished_at desc limit $2`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	queued, err := s.jobItems(ctx, `j.status = 'queued' and j.kind = any($1) order by j.priority desc, j.created_at limit $2`, researchKinds(), groupLimit)
	if err != nil {
		return nil, err
	}
	for i := range queued {
		if queued[i].waitWords {
			continue
		}
		queued[i].Why, queued[i].Next = "Waiting for a free researcher", "Starts when a researcher is free"
	}
	return []stageGroup{
		group("running", "Running now", "each step as it happens", len(running), running),
		group("queued", "Queued", "in the order they start", s.count(ctx, `select count(*) from jobs where status = 'queued' and kind = any($1)`, researchKinds()), queued),
		group("failed", "Stopped or interrupted", "last 7 days", s.count(ctx, `select count(*) from run_bundles where status = 'failed' and finished_at >= $1`, week), failed),
		group("done", "Finished", "newest first; last 7 days", s.count(ctx, `select count(*) from run_bundles where status = 'done' and finished_at >= $1`, week), finished),
	}, nil
}

func trimFloat(f float64) string {
	b, _ := json.Marshal(math.Round(f*10) / 10)
	return string(b)
}

var sentenceRe = regexp.MustCompile(`^(.+?[.!?])(\s|$)`)

func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if m := sentenceRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

// jobWord names a job kind on the Portfolio jobs page.
var jobWord = map[string]string{
	"fact_pack": "Data snapshot", "predicate_check": "Thesis check", "thesis_build": "Thesis building", "book_review": "Book review",
	"position_note": "Position note", "idea_lines": "Idea lines", "theme_note": "Theme note", "theme_upside": "Theme upside pick", "lead_plan": "Lead reading", "asset_ask": "Asset question",
	"research": "Deep dive", "research_single": "Deep dive", "scout": "Initial screen", "synthesis": "Final review",
}

func (s *Server) jobItems(ctx context.Context, where string, args ...any) ([]stageItem, error) {
	rows, err := s.pool.Query(ctx, `select j.id::text, j.kind, j.status, coalesce(s.name, j.subject->>'name', j.subject->>'identifier', 'Unknown asset'),
		coalesce(s.chain, j.subject->>'chain', ''), coalesce(j.subject_id::text, ''), j.created_at, j.started_at, j.finished_at, coalesce(left(j.error, 300), ''),
		(select sum(r.cost_usd)::float8 from runs r where r.job_id = j.id)
		from jobs j left join subjects s on s.id = j.subject_id where `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []stageItem
	var sb *controls.ServiceBoard
	sbRead := false
	for rows.Next() {
		var it stageItem
		var created time.Time
		var started, finished *time.Time
		var cost *float64
		if err := rows.Scan(&it.JobID, &it.Kind, &it.State, &it.Name, &it.Chain, &it.SubjectID, &created, &started, &finished, &it.Error, &cost); err != nil {
			return nil, err
		}
		it.ID, it.At, it.CostUSD = it.JobID, created, cost
		if started != nil {
			it.At = *started
		}
		if finished != nil {
			it.At = *finished
		}
		if cost != nil {
			it.Value, it.Unit, it.ValueLabel = cost, "usd", "cost"
		}
		if it.SubjectID != "" {
			it.Href = "/assets/" + it.SubjectID
		}
		word := jobWord[it.Kind]
		if word == "" {
			word = upper(strings.ReplaceAll(it.Kind, "_", " "))
		}
		it.Why = word
		switch it.State {
		case "queued":
			it.Next = "Starts when a researcher is free"
			if !sbRead {
				sb, sbRead = s.serviceBoard(ctx, time.Now()), true
			}
			if why, next, ok := jobWaitWords(it.Kind, it.Error, sb); ok {
				it.Why, it.Next, it.waitWords = word+": "+lowerFirst(why), next, true
			}
		case "running":
			it.Next = "Working now"
		case "done":
			it.Next = "Done"
		case "failed":
			it.Why, it.Next = word+": "+firstSentence(it.Error), "Open the queue to try again"
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Server) verdictGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	_, week := windows(now)
	subjects := func(where string, args ...any) ([]stageItem, error) {
		rows, err := s.pool.Query(ctx, `select s.id::text, coalesce(s.name, s.identifier, 'Unknown asset'), coalesce(s.chain, ''), s.kind, s.status,
			coalesce(p.created_at, s.updated_at), p.score_total::float8, p.confidence::float8, coalesce(p.summary, ''), coalesce(p.bundle_id::text, ''), e.ts,
			coalesce(s.labels, '{}')
			from subjects s
			left join lateral (select created_at, score_total, confidence, summary, bundle_id from reports where subject_id = s.id order by created_at desc limit 1) p on true
			left join lateral (select ts from subject_events where subject_id = s.id and to_status in ('watchlist', 'vetoed') order by ts desc limit 1) e on true
			where `+where, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []stageItem
		for rows.Next() {
			var it stageItem
			var score, conf *float64
			var summary string
			var decided *time.Time
			if err := rows.Scan(&it.SubjectID, &it.Name, &it.Chain, &it.Kind, &it.State, &it.At, &score, &conf, &summary, &it.BundleID, &decided, &it.Labels); err != nil {
				return nil, err
			}
			it.Labels = labels.Normalise(it.Labels)
			it.ID, it.Href, it.Chance = it.SubjectID, "/assets/"+it.SubjectID, conf
			if score != nil {
				it.Value, it.Unit, it.ValueLabel = score, "score", "evidence strength"
			}
			it.Why = firstSentence(summary)
			if it.Why == "" {
				it.Why = "No summary in the report"
			}
			switch it.State {
			case "researched":
				it.Next = "Watch or Reject"
				if score == nil {
					it.Next = "Being scored"
				}
			case "watchlist":
				it.Next = "You are watching it"
			case "vetoed":
				it.Next = "You rejected it"
			}
			if decided != nil && it.State != "researched" {
				it.At = *decided
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}
	waiting, err := subjects(`s.status = 'researched' order by p.created_at desc nulls last limit $1`, groupLimit)
	if err != nil {
		return nil, err
	}
	decided, err := subjects(`s.status in ('watchlist', 'vetoed') and e.ts >= $1 order by e.ts desc limit $2`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	return []stageGroup{
		group("waiting", "Waiting for your call", "newest research first", s.count(ctx, `select count(*) from subjects where status = 'researched'`), waiting),
		group("decided", "Decided this week", "your Watch and Reject calls",
			s.count(ctx, `select count(distinct subject_id) from subject_events where to_status in ('watchlist', 'vetoed') and ts >= $1`, week), decided),
	}, nil
}

func (s *Server) portfolioGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	_, week := windows(now)
	kinds := portfolioKinds()
	get := func(where string, args ...any) ([]stageItem, error) {
		return s.jobItems(ctx, `j.kind = any($1) and `+where, append([]any{kinds}, args...)...)
	}
	running, err := get(`j.status = 'running' order by j.started_at limit $2`, groupLimit)
	if err != nil {
		return nil, err
	}
	queued, err := get(`j.status = 'queued' order by j.priority desc, j.created_at limit $2`, groupLimit)
	if err != nil {
		return nil, err
	}
	failed, err := get(`j.status = 'failed' and j.finished_at >= $2 order by j.finished_at desc limit $3`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	done, err := get(`j.status = 'done' and j.finished_at >= $2 order by j.finished_at desc limit $3`, week, groupLimit)
	if err != nil {
		return nil, err
	}
	n := func(where string, args ...any) int {
		return s.count(ctx, `select count(*) from jobs j where j.kind = any($1) and `+where, append([]any{kinds}, args...)...)
	}
	return []stageGroup{
		group("running", "Running now", "", n(`j.status = 'running'`), running),
		group("queued", "Queued", "in the order they start", n(`j.status = 'queued'`), queued),
		group("failed", "Failed", "last 7 days", n(`j.status = 'failed' and j.finished_at >= $2`, week), failed),
		group("done", "Done", "newest first; last 7 days", n(`j.status = 'done' and j.finished_at >= $2`, week), done),
	}, nil
}

// themeGroups is the Themes stage as groups: proposals waiting for you,
// adopted themes, and what the scan is still watching.
func (s *Server) themeGroups(ctx context.Context, now time.Time) ([]stageGroup, error) {
	ts, err := themes.List(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	by := map[string][]stageItem{}
	for _, t := range ts {
		key := map[string]string{"proposed": "proposed", "active": "adopted", "weakening": "adopted", "candidate": "watching",
			"invalidated": "ended", "expired": "ended", "dismissed": "ended"}[t.Status]
		row, err := themes.RowOf(ctx, s.pool, t, now)
		if err != nil {
			return nil, err
		}
		next := map[string]string{"proposed": "Adopt or dismiss it", "active": "Checked every night", "weakening": "Checked every night",
			"candidate": "Drafted when the day's drafts allow", "invalidated": "Ended", "expired": "Renew or close it", "dismissed": "Ended"}[t.Status]
		it := stageItem{ID: t.ID, Name: t.Name, Kind: "theme", Why: row.Line, At: t.StatusAt, State: t.Status, Next: next, Href: "/themes/" + t.Slug,
			SubjectID: t.SubjectID, Labels: []string{}}
		if row.Basket30 != nil {
			v := *row.Basket30
			it.Value, it.ValueLabel = &v, "basket vs BTC, 30 days (%)"
		}
		by[key] = append(by[key], it)
	}
	return []stageGroup{
		group("proposed", "Proposals waiting for you", "adopt or dismiss", len(by["proposed"]), cap25(by["proposed"])),
		group("adopted", "Adopted", "checked every night", len(by["adopted"]), cap25(by["adopted"])),
		group("watching", "Watching", "found, not drafted yet", len(by["watching"]), cap25(by["watching"])),
		group("ended", "Ended", "invalidated, closed or dismissed", len(by["ended"]), cap25(by["ended"])),
	}, nil
}
