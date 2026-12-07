package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/figures"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// The monitored thesis as the research views show it (operator, 13 Oct
// 2026: "I don't see thesis or no thesis in research section or page").
// GET /api/subjects/{id}/thesis is one asset's whole thesis state: the
// standing version with each invalidation condition and its live state,
// a proposed successor waiting for the operator, the version history, the
// newest build job, and, when there is none, exactly why. GET
// /api/thesis/states is the same state, one line per asset that has a
// thesis or a build job, for the stage chips and What needs you. POST
// /api/thesis/{id}/reject closes a proposed version the operator does not
// want (accept already exists).

// Thesis states, most urgent first for a chip.
const (
	ThesisProposed      = "proposed"       // a version waits for the operator to accept or reject
	ThesisBroken        = "broken"         // a fatal condition breached
	ThesisOutOfDate     = "stale"          // active, and newer research disagrees with it (thesis_stale.go)
	ThesisTripping      = "tripping"       // active, with a condition tripping or breached
	ThesisActive        = "active"         // active and every condition holds (or is not checked yet)
	ThesisBuilding      = "building"       // a build is queued or running, nothing standing yet
	ThesisFailed        = "failed"         // the newest build failed, nothing standing
	ThesisNone          = "none"           // on a list or in the book, no thesis yet
	ThesisUnlisted      = "unlisted"       // on no list and not in the book: nothing builds one
	ThesisNotApplicable = "not_applicable" // a currency or cash, or a theme (its own page)
)

// ThesisWord is the short chip word for a state.
func ThesisWord(state string) string {
	switch state {
	case ThesisProposed:
		return "Thesis proposed"
	case ThesisBroken:
		return "Thesis broken"
	case ThesisOutOfDate:
		return "Thesis out of date"
	case ThesisTripping:
		return "Thesis at risk"
	case ThesisActive:
		return "Thesis intact"
	case ThesisBuilding:
		return "Thesis building"
	case ThesisFailed:
		return "Thesis failed"
	}
	return "No thesis"
}

// thesisFacts is what the state is derived from, read in bulk or for one
// asset alike.
type thesisFacts struct {
	Kind       string
	Listed     bool // on a watchlist, or at a watched stage
	InBook     bool // an open position
	Researched bool
	Current    string // the standing version's status: active, broken or ""
	Tripping   int    // its conditions tripping
	Breached   int    // its conditions breached
	Stale      bool   // newer research makes it out of date
	Proposed   bool
	Build      string // the newest build job's status: queued, running, done, failed, cancelled or ""
	Versions   int    // every version ever written
}

// deriveThesisState is the one rule both endpoints use.
func deriveThesisState(f thesisFacts) string {
	switch {
	case f.Kind == "fx" || f.Kind == "cash" || f.Kind == "theme":
		return ThesisNotApplicable
	case f.Proposed:
		return ThesisProposed
	case f.Current == "broken":
		return ThesisBroken
	case f.Current == "active" && f.Stale:
		return ThesisOutOfDate
	case f.Current == "active" && (f.Tripping > 0 || f.Breached > 0):
		return ThesisTripping
	case f.Current == "active":
		return ThesisActive
	case f.Build == "queued" || f.Build == "running":
		return ThesisBuilding
	case f.Build == "failed":
		return ThesisFailed
	case !f.Listed && !f.InBook:
		return ThesisUnlisted
	}
	return ThesisNone
}

// ThesisPredicate is one invalidation condition with its live state, the
// same line the theme checklist reads (themes.PredView, which this package
// cannot import).
type ThesisPredicate struct {
	ID          string     `json:"predicate_id"`
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	Claim       string     `json:"claim"`
	BreachMeans string     `json:"breach_means"`
	State       string     `json:"state"`
	TripCount   int        `json:"trip_count"`
	Required    int        `json:"required"`
	FirstTripAt *time.Time `json:"first_trip_at"`
	// BrokenAt is the latest breach; BackAt the first check back inside the
	// limit after it, null while still broken or never broken.
	BrokenAt    *time.Time `json:"broken_at"`
	BackAt      *time.Time `json:"back_at"`
	LastValue   *string    `json:"last_value"`
	LastChecked *time.Time `json:"last_checked_at"`
	Metric      string     `json:"metric"`
	Op          string     `json:"op"`
	Threshold   *float64   `json:"threshold"`
	Unit        string     `json:"unit"`
	Cadence     string     `json:"cadence"`
	StateLine   string     `json:"state_line"`
	// Name, Reading: what the condition compared, as numbers and words
	// (figures.Reading); the kept reading is "when written".
	Name    string          `json:"name"`
	Reading figures.Reading `json:"reading"`
	// Faulty says why this condition could never have been a fair test
	// (figures.Faults): a trade that locks it marks it faulty and never
	// counts it. Shown on the version; the thesis's own checks are as they
	// were.
	Faulty string `json:"faulty,omitempty"`
}

// predicateStateLine is a condition's live state in words (holding,
// tripping, breached, cannot check, not checked yet).
func predicateStateLine(p ThesisPredicate, reason string) string {
	if p.LastChecked == nil && p.State == "holding" {
		return "Not checked yet"
	}
	switch p.State {
	case "holding":
		return "Intact"
	case "tripping":
		return fmt.Sprintf("At risk, %d of %d checks", p.TripCount, max(p.Required, 1))
	case "breached":
		return "Broken"
	case "unevaluable":
		if reason == "" {
			reason = "the figure could not be read"
		}
		return "Cannot check: " + reason
	}
	return p.State
}

// ThesisVersion is one version as it stands: the claim, the engine's own
// stance word, and, for a standing or proposed one, its conditions.
type ThesisVersion struct {
	ID              string     `json:"id"`
	Version         int        `json:"version"`
	Status          string     `json:"status"`
	Stance          string     `json:"stance"`
	Conviction      *int       `json:"conviction"`
	HorizonMonths   int        `json:"horizon_months"`
	Headline        string     `json:"headline"`
	Body            string     `json:"body,omitempty"`
	Confidence      string     `json:"confidence"`
	CreatedAt       time.Time  `json:"created_at"`
	SupersededAt    *time.Time `json:"superseded_at"`
	SupersedeReason *string    `json:"supersede_reason"`
	PortfolioID     *string    `json:"portfolio_id"`
	// Scope: "your watchlists" or the book's name.
	Scope      string            `json:"scope"`
	ReportID   *string           `json:"report_id"`
	Predicates []ThesisPredicate `json:"predicates,omitempty"`
	// LastCheckedAt is the newest check of any of its conditions.
	LastCheckedAt *time.Time `json:"last_checked_at"`
	// Stale says why newer research makes a standing version out of date
	// (null when it does not); CanRebuild offers Build again for it, a
	// proposed successor in the same scope (never a silent replacement).
	Stale      *ThesisStale `json:"stale"`
	CanRebuild bool         `json:"can_rebuild,omitempty"`
	// WhatChanged is what the build recorded against the version before it
	// in the same scope ("What changed since v2"), when there was one.
	WhatChanged *WhatChanged `json:"what_changed,omitempty"`
}

// WhatChanged is the build's own comparison with the previous version, in
// code (stance, targets, conviction, conditions, the research it rests on).
type WhatChanged struct {
	SinceVersion int      `json:"since_version"`
	SinceDate    string   `json:"since_date,omitempty"`
	Lines        []string `json:"lines"`
}

// ThesisBuild is the newest thesis_build job for the asset.
type ThesisBuild struct {
	JobID      string     `json:"job_id"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Error      string     `json:"error,omitempty"`
	// Reason is the failure in plain words; Offences what Mandate's
	// checks rejected in the last draft, as the run recorded them.
	Reason   string   `json:"reason,omitempty"`
	Offences []string `json:"offences,omitempty"`
	// Held says why a queued build has not started (a pause, the budget).
	Held string `json:"held,omitempty"`
}

// ThesisEstimate is what a build usually costs.
type ThesisEstimate struct {
	USD     *float64 `json:"usd"`
	Typical bool     `json:"typical"`
	Samples int      `json:"samples"`
	Text    string   `json:"text"`
}

// ThesisBudget is the Portfolio jobs budget a build is paid from.
type ThesisBudget struct {
	Has       bool    `json:"has_budget"`
	BudgetUSD float64 `json:"budget_usd"`
	LeftUSD   float64 `json:"left_usd"`
	Paused    bool    `json:"paused"`
	Halted    bool    `json:"halted"`
	Sentence  string  `json:"sentence"`
}

// ThesisView is GET /api/subjects/{id}/thesis.
type ThesisView struct {
	SubjectID string `json:"subject_id"`
	Kind      string `json:"kind"`
	State     string `json:"state"`
	Word      string `json:"word"`
	// Why is the plain sentence for every state without a standing thesis.
	Why        string         `json:"why,omitempty"`
	Listed     bool           `json:"listed"`
	InBook     bool           `json:"in_book"`
	Researched bool           `json:"researched"`
	Current    *ThesisVersion `json:"current"`
	Proposed   *ThesisVersion `json:"proposed"`
	// Others are standing versions in another scope (a watchlist version
	// beside the book's), headline only.
	Others   []ThesisVersion `json:"others"`
	Versions []ThesisVersion `json:"versions"`
	Build    *ThesisBuild    `json:"build"`
	// NextCheckAt is the nightly monitor's next pass (the schedule_monitor
	// knob); ChecksPaused says the Portfolio jobs stage or everything is
	// paused, so the pass will not run.
	NextCheckAt  time.Time `json:"next_check_at"`
	ChecksPaused bool      `json:"checks_paused"`
	CanBuild     bool      `json:"can_build"`
	BuildLabel   string    `json:"build_label,omitempty"`
	// Trade is the held asset's locked trade thesis (locks.go), shown first
	// as "Trade thesis, locked [date]". Research is the standing research
	// (watchlist) version when it is another one, with its conditions,
	// shown below it as the "Research view" (ResearchDiffers).
	Trade           *TradeLock     `json:"trade"`
	ResearchDiffers bool           `json:"research_differs"`
	Research        *ThesisVersion `json:"research"`
	Estimate        ThesisEstimate `json:"estimate"`
	Budget          ThesisBudget   `json:"budget"`
	// VerdictLine settles the position thesis, the research thesis and the
	// latest report in one sentence (verdict.go).
	VerdictLine string `json:"verdict_line"`
}

// NextMonitorCheck is when the nightly monitor pass next runs after now.
func NextMonitorCheck(ctx context.Context, q knobs.Querier, now time.Time) time.Time {
	hh, mm, loc := knobs.SlotOf(q, "schedule_monitor", MonitorHour, MonitorMinute)(ctx)
	return loops.PrevSlotIn(now, hh, mm, loc).AddDate(0, 0, 1).UTC()
}

// buildFailWords puts a failed build into plain words.
func buildFailWords(errText string, offences []string) string {
	e := strings.ToLower(errText)
	unreadable := false
	for _, o := range offences {
		lo := strings.ToLower(o)
		if strings.Contains(lo, "unavailable today") || strings.Contains(lo, "could not be evaluated") {
			unreadable = true
		}
	}
	switch {
	case strings.Contains(e, "could not produce a thesis that passes validation") && unreadable:
		return "its draft leaned on figures we cannot read today (for a stock, company fundamentals such as margins and revenue growth), so the conditions could never be checked and nothing was saved"
	case strings.Contains(e, "could not produce a thesis that passes validation"):
		return "its draft failed our own checks twice, so nothing was saved"
	case strings.Contains(e, "thesis engine covers"):
		return "the thesis engine covers stocks, crypto and market themes only"
	case strings.Contains(e, "provider") || strings.Contains(e, "api key") || strings.Contains(e, "no ai"):
		return "no AI service answered, so nothing was written"
	case errText == "":
		return "it stopped without saying why"
	}
	s := strings.TrimSpace(errText)
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

const thesisVersionCols = `t.id::text, t.version, t.status, t.stance, t.conviction, t.horizon_months, t.headline, t.body, t.confidence,
	t.created_at, t.superseded_at, t.supersede_reason, t.portfolio_id::text, coalesce(p.name, ''), t.report_id::text,
	(select max(q.last_checked_at) from thesis_predicate q where q.thesis_id = t.id),
	(select e.detail->'what_changed' from thesis_event e where e.thesis_id = t.id and e.kind = 'created' and e.detail->'what_changed' is not null
		order by e.id desc limit 1)`

func scanVersion(row pgx.Row) (ThesisVersion, error) {
	var v ThesisVersion
	var book string
	var changed []byte
	err := row.Scan(&v.ID, &v.Version, &v.Status, &v.Stance, &v.Conviction, &v.HorizonMonths, &v.Headline, &v.Body, &v.Confidence,
		&v.CreatedAt, &v.SupersededAt, &v.SupersedeReason, &v.PortfolioID, &book, &v.ReportID, &v.LastCheckedAt, &changed)
	if len(changed) > 0 {
		var w WhatChanged
		if json.Unmarshal(changed, &w) == nil && len(w.Lines) > 0 {
			v.WhatChanged = &w
		}
	}
	v.Scope = "your watchlists"
	if v.PortfolioID != nil {
		v.Scope = "the book"
		if book != "" {
			v.Scope = book
		}
	}
	return v, err
}

func loadPredicates(ctx context.Context, pool *pgxpool.Pool, id string) ([]ThesisPredicate, error) {
	rows, err := pool.Query(ctx, `select p.predicate_id, p.kind, p.severity, p.claim, coalesce(p.spec->>'breach_means', ''), p.state, p.trip_count,
		coalesce((p.spec->'persistence'->>'consecutive_checks')::int, 3), p.first_trip_at, p.last_value, p.last_checked_at, coalesce(p.spec->>'metric', ''),
		coalesce(p.spec->>'op', ''), case when jsonb_typeof(p.spec->'threshold') = 'number' then (p.spec->>'threshold')::float8 end,
		coalesce(p.spec->>'unit', ''), coalesce(p.spec->>'cadence', 'daily'),
		coalesce((select e.detail->>'error' from thesis_event e where e.thesis_id = p.thesis_id and e.kind = 'check' order by e.id desc limit 1), ''),
		p.spec, coalesce((select coalesce(e.detail->>'reasoning', e.detail->>'reason', '') from thesis_event e
			where e.thesis_id = p.thesis_id and e.predicate_id = p.predicate_id and e.kind in ('trip', 'untrip', 'judged') order by e.id desc limit 1), ''),
		b.at, case when p.state <> 'breached' then (select min(e.created_at) from thesis_event e
			where e.thesis_id = p.thesis_id and e.predicate_id = p.predicate_id and e.kind = 'untrip' and e.created_at > b.at) end
		from thesis_predicate p
		left join lateral (select max(e.created_at) as at from thesis_event e
			where e.thesis_id = p.thesis_id and e.predicate_id = p.predicate_id and e.kind = 'breach') b on true
		where p.thesis_id = $1 order by case p.severity when 'fatal' then 0 when 'structural' then 1 else 2 end, p.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ThesisPredicate{}
	for rows.Next() {
		var p ThesisPredicate
		var reason, why string
		var spec []byte
		if err := rows.Scan(&p.ID, &p.Kind, &p.Severity, &p.Claim, &p.BreachMeans, &p.State, &p.TripCount, &p.Required, &p.FirstTripAt, &p.LastValue,
			&p.LastChecked, &p.Metric, &p.Op, &p.Threshold, &p.Unit, &p.Cadence, &reason, &spec, &why, &p.BrokenAt, &p.BackAt); err != nil {
			return nil, err
		}
		p.Name = figures.Name(p.ID)
		p.Reading = figures.Build(figures.Input{ID: p.ID, Kind: p.Kind, Claim: p.Claim, Spec: spec, State: p.State, LastValue: p.LastValue,
			LastChecked: p.LastChecked, LastReason: why, TripCount: p.TripCount, Needed: p.Required, AtWord: "when written"})
		p.Faulty = figures.FaultReason(figures.Faults(p.Kind, p.Claim, spec, "when written"))
		if p.Kind == "soft" {
			p.Unit = "event"
		}
		if p.State == "unevaluable" && reason == "" && p.LastValue != nil {
			reason = *p.LastValue
		}
		p.StateLine = predicateStateLine(p, reason)
		out = append(out, p)
	}
	return out, rows.Err()
}

// thesisEstimate is what a build usually costs: the median of the builds
// that finished in the last 30 days, when at least three did.
func thesisEstimate(ctx context.Context, pool *pgxpool.Pool) ThesisEstimate {
	var n int
	var med *float64
	_ = pool.QueryRow(ctx, `select count(*)::int, percentile_cont(0.5) within group (order by r.cost_usd)::float8
		from runs r join jobs j on j.id = r.job_id
		where j.kind = 'thesis_build' and r.status in ('done', 'failed') and r.cost_usd is not null and r.cost_usd > 0
		  and r.started_at > now() - interval '30 days'`).Scan(&n, &med)
	e := ThesisEstimate{Samples: n, Text: "not sized yet"}
	if n >= 3 && med != nil && *med > 0 {
		e.USD, e.Typical = med, true
		e.Text = "about " + controls.Money(*med)
	}
	return e
}

// thesisBudget reads the Portfolio jobs stage's budget and pause.
func thesisBudget(ctx context.Context, pool *pgxpool.Pool, now time.Time) (ThesisBudget, map[string]controls.Hold) {
	b := ThesisBudget{}
	ps, _ := controls.Read(ctx, pool)
	b.Paused = ps["portfolio"].Paused
	b.Halted = ps[controls.All].Paused || killOn(ctx, pool)
	var holds map[string]controls.Hold
	l, err := controls.LoadLedger(ctx, pool, now)
	if err == nil {
		a := l.Stages["portfolio"]
		b.Has, b.BudgetUSD, b.LeftUSD = a.Has, a.BudgetUSD, a.LeftUSD
		holds = l.Holds()
		if l.AtCap {
			holds["thesis_build"] = controls.Hold{Sentence: "Today's AI budget is spent, so it waits until " + controls.ResetWords(l.ResetsAt) + "."}
		}
	}
	switch {
	case b.Halted:
		b.Sentence = "Nothing new starts while the kill switch or Pause everything is on, so it waits in the queue until you resume."
	case b.Paused:
		b.Sentence = "Portfolio jobs are paused, so it waits in the queue until you resume them in Controls."
	case holds["thesis_build"].Sentence != "":
		b.Sentence = holds["thesis_build"].Sentence
	case b.Has:
		b.Sentence = fmt.Sprintf("Paid from the Portfolio jobs budget, which has %s of its %s left today.", controls.Money(b.LeftUSD), controls.Money(b.BudgetUSD))
	default:
		b.Sentence = "Paid from today's AI budget."
	}
	return b, holds
}

// SubjectThesis reads one asset's whole thesis state.
func SubjectThesis(ctx context.Context, pool *pgxpool.Pool, sid string, now time.Time) (*ThesisView, error) {
	v := ThesisView{SubjectID: sid, Others: []ThesisVersion{}, Versions: []ThesisVersion{}}
	var status string
	var held []string
	err := pool.QueryRow(ctx, `select s.kind, s.status, coalesce((select array_agg(p.portfolio_id::text) from portfolio_positions p
				where p.subject_id = s.id and p.status = 'open'), '{}'),
			exists (select 1 from watchlist_items w where w.subject_id = s.id),
			exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'),
			exists (select 1 from reports r where r.subject_id = s.id)
		from subjects s where s.id = $1`, sid).Scan(&v.Kind, &status, &held, &v.Listed, &v.InBook, &v.Researched)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v.Listed = v.Listed || status == "watchlist" || status == "promoted" || status == "position"

	// Every version, newest first; the book's scope before the watchlist's.
	rows, err := pool.Query(ctx, `select `+thesisVersionCols+` from thesis t left join portfolios p on p.id = t.portfolio_id
		where t.subject_id = $1 order by t.created_at desc, t.version desc`, sid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		tv, err := scanVersion(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		v.Versions = append(v.Versions, tv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// The standing version: the active or broken one of a book that holds
	// the asset first, else the newest (ONDS, 13 Oct 2026: a book version
	// from August, for a book that no longer held it, led over the version
	// built from that day's research). The proposed one: the newest.
	var standing []ThesisVersion
	for _, tv := range v.Versions {
		switch tv.Status {
		case "active", "broken":
			standing = append(standing, tv)
		case "proposed":
			if v.Proposed == nil {
				p := tv
				v.Proposed = &p
			}
		}
	}
	heldIn := map[string]bool{}
	for _, p := range held {
		heldIn[p] = true
	}
	inHeld := func(t ThesisVersion) bool { return t.PortfolioID != nil && heldIn[*t.PortfolioID] }
	sort.SliceStable(standing, func(i, j int) bool { return inHeld(standing[i]) && !inHeld(standing[j]) })
	stale, err := staleIndex(ctx, pool, []string{sid}, now)
	if err != nil {
		return nil, err
	}
	for i := range standing {
		standing[i].Stale = stale[standing[i].ID]
	}
	if len(standing) > 0 {
		c := standing[0]
		v.Current = &c
		for _, o := range standing[1:] {
			o.Body = ""
			v.Others = append(v.Others, o)
		}
	}
	for i := range v.Versions {
		v.Versions[i].Body = ""
	}
	for i := range v.Versions {
		v.Versions[i].Stale = stale[v.Versions[i].ID]
	}
	f := thesisFacts{Kind: v.Kind, Listed: v.Listed, InBook: v.InBook, Researched: v.Researched, Proposed: v.Proposed != nil, Versions: len(v.Versions)}
	if v.Current != nil {
		if v.Current.Predicates, err = loadPredicates(ctx, pool, v.Current.ID); err != nil {
			return nil, err
		}
		f.Current = v.Current.Status
		f.Stale = v.Current.Stale != nil
		for _, p := range v.Current.Predicates {
			switch p.State {
			case "tripping":
				f.Tripping++
			case "breached":
				f.Breached++
			}
		}
	}
	if v.Proposed != nil {
		if v.Proposed.Predicates, err = loadPredicates(ctx, pool, v.Proposed.ID); err != nil {
			return nil, err
		}
	}

	// The newest build, with the reason its run recorded when it failed.
	var b ThesisBuild
	var errText *string
	var result []byte
	err = pool.QueryRow(ctx, `select j.id::text, j.status, j.created_at, j.started_at, j.finished_at, j.error,
			(select r.report->'result' from runs r where r.job_id = j.id order by r.started_at desc nulls last limit 1)
		from jobs j where j.kind = 'thesis_build' and j.subject_id = $1 order by j.created_at desc limit 1`, sid).
		Scan(&b.JobID, &b.Status, &b.CreatedAt, &b.StartedAt, &b.FinishedAt, &errText, &result)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	budget, holds := thesisBudget(ctx, pool, now)
	if err == nil {
		if errText != nil {
			b.Error = *errText
		}
		if b.Status == "failed" {
			var res struct {
				Offences []string `json:"offences"`
			}
			_ = json.Unmarshal(result, &res)
			b.Offences = res.Offences
			b.Reason = buildFailWords(b.Error, b.Offences)
		}
		if b.Status == "queued" {
			switch {
			case budget.Halted, budget.Paused:
				b.Held = budget.Sentence
			case holds["thesis_build"].Sentence != "":
				b.Held = holds["thesis_build"].Sentence
			}
		}
		v.Build = &b
		f.Build = b.Status
	}

	v.State = deriveThesisState(f)
	trade, err := SubjectLock(ctx, pool, sid)
	if err != nil {
		return nil, err
	}
	if trade != nil {
		v.Trade = trade
		v.State = lockOverride(v.State, trade)
		for _, tv := range standing {
			if tv.PortfolioID == nil && tv.ID != trade.ThesisID {
				r := tv
				if r.Predicates, err = loadPredicates(ctx, pool, r.ID); err != nil {
					return nil, err
				}
				v.Research = &r
				break
			}
		}
		v.ResearchDiffers = v.Research != nil
		locked := func(t *ThesisVersion) {
			if t != nil && t.ID == trade.ThesisID && t.Stale != nil {
				t.Stale.Sentence = LockedStaleSentence(t.Stale.Short)
			}
		}
		locked(v.Current)
		for i := range v.Others {
			locked(&v.Others[i])
		}
	}
	v.Word = ThesisWord(v.State)
	if trade != nil && trade.State == LockBroken {
		v.Word = LockWord(LockBroken)
	}
	v.NextCheckAt = NextMonitorCheck(ctx, pool, now)
	v.ChecksPaused = budget.Paused || budget.Halted
	v.Estimate = thesisEstimate(ctx, pool)
	v.Budget = budget
	building := f.Build == "queued" || f.Build == "running"
	switch v.State {
	case ThesisBuilding:
		v.Why = "The thesis is being written."
	case ThesisFailed:
		v.Why = "Mandate could not write a thesis this time. It will try again after the next research."
	case ThesisUnlisted:
		v.Why = "Not on any list: add it to a list to get a thesis."
	case ThesisNotApplicable:
		if v.Kind == "theme" {
			v.Why = "A theme's thesis lives on its theme page."
		} else {
			v.Why = "Currencies and cash get no thesis."
		}
	case ThesisNone:
		v.Why = "No thesis yet. A thesis is written after a deep dive on this coin."
		if len(v.Versions) > 0 {
			last := v.Versions[0]
			reason := last.Status
			if last.SupersedeReason != nil && *last.SupersedeReason != "" {
				reason = *last.SupersedeReason
			}
			v.Why = fmt.Sprintf("No thesis stands now: version %d was closed (%s).", last.Version, reason)
		}
	}
	// A build can be queued for a listed or held asset with nothing standing
	// and nothing building; a standing thesis is rebuilt by the research
	// trigger, not from here.
	// An out of date version offers Build again for its own scope, unless a
	// proposed version already waits there or a build is on its way.
	scopeKey := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	proposedIn := map[string]bool{}
	for _, tv := range v.Versions {
		if tv.Status == "proposed" {
			proposedIn[scopeKey(tv.PortfolioID)] = true
		}
	}
	rebuildable := func(t *ThesisVersion) {
		if t.Stale == nil {
			return
		}
		if proposedIn[scopeKey(t.PortfolioID)] {
			t.Stale.Sentence = "Out of date: " + t.Stale.Short + "; a newer version waits for you to accept it."
			return
		}
		t.CanRebuild = !building
	}
	if v.Current != nil {
		rebuildable(v.Current)
	}
	for i := range v.Others {
		rebuildable(&v.Others[i])
	}
	if !building && v.Current == nil && v.Proposed == nil && (v.State == ThesisNone || v.State == ThesisFailed) {
		v.CanBuild = true
		v.BuildLabel = "Build the thesis"
		if v.State == ThesisFailed {
			v.BuildLabel = "Build again"
		}
	}
	v.VerdictLine = verdictFor(ctx, pool, sid, &v, len(held) > 0)
	return &v, nil
}

// lockOverride is a held asset's thesis state when its trade is locked:
// the lock decides broken and tripping (a research version tripping does
// not), a proposal or an out of date version still shows.
func lockOverride(state string, l *TradeLock) string {
	if l == nil {
		return state
	}
	switch {
	case l.State == LockBroken:
		return ThesisBroken
	case state == ThesisProposed:
		return ThesisProposed
	case l.State == LockFailing || l.State == LockTripping:
		return ThesisTripping
	case state == ThesisOutOfDate:
		return ThesisOutOfDate
	}
	return ThesisActive
}

// LockedStaleSentence is the out of date line for a version a trade has
// locked: newer research never rewrites the trade's thesis.
func LockedStaleSentence(short string) string {
	return "Out of date: " + short + ". The trade keeps its locked conditions; Build again only proposes a version to compare with them."
}

// ThesisStateRow is one asset's line in GET /api/thesis/states.
type ThesisStateRow struct {
	SubjectID  string    `json:"subject_id"`
	Name       string    `json:"name"`
	State      string    `json:"state"`
	Word       string    `json:"word"`
	ThesisID   string    `json:"thesis_id,omitempty"`
	ProposedID string    `json:"proposed_id,omitempty"`
	At         time.Time `json:"at"`
	// Reason: a failed build's plain reason. BuildFailed: the newest build
	// failed, also when an older version still stands (a failed rebuild).
	Reason      string `json:"reason,omitempty"`
	BuildFailed bool   `json:"build_failed,omitempty"`
	// Stale: a standing version (the leading one, else another scope's) is
	// out of date; StaleShort says why ("the 13 Oct research disagrees
	// (overvalued vs hold)"), StaleScope for which scope and StaleVersion
	// which version. StaleWaiting: a proposed successor already waits.
	Stale        bool   `json:"stale,omitempty"`
	StaleShort   string `json:"stale_short,omitempty"`
	StaleScope   string `json:"stale_scope,omitempty"`
	StaleVersion int    `json:"stale_version,omitempty"`
	StaleWaiting bool   `json:"stale_waiting,omitempty"`
	// Locked: a book holds the asset with a locked trade thesis, so newer
	// research never asks for a rebuild of the trade's thesis.
	Locked bool `json:"locked,omitempty"`
}

// ThesisStates lists the state of every asset with a thesis or a build job.
func ThesisStates(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]ThesisStateRow, error) {
	rows, err := pool.Query(ctx, `with subj as (
			select subject_id from thesis union select subject_id from jobs where kind = 'thesis_build' and subject_id is not null
		), cur as (
			select distinct on (t.subject_id) t.subject_id, t.id::text as id, t.status, t.created_at,
				(select count(*) from thesis_predicate p where p.thesis_id = t.id and p.state = 'tripping')::int as tripping,
				(select count(*) from thesis_predicate p where p.thesis_id = t.id and p.state = 'breached')::int as breached
			from thesis t where t.status in ('active', 'broken')
			order by t.subject_id, exists (select 1 from portfolio_positions p where p.subject_id = t.subject_id
				and p.portfolio_id = t.portfolio_id and p.status = 'open') desc, t.created_at desc
		), prop as (
			select distinct on (subject_id) subject_id, id::text as id, created_at from thesis where status = 'proposed'
			order by subject_id, created_at desc
		), job as (
			select distinct on (j.subject_id) j.subject_id, j.status, j.created_at, coalesce(j.finished_at, j.created_at) as at, coalesce(j.error, '') as error,
				(select r.report->'result'->'offences' from runs r where r.job_id = j.id order by r.started_at desc nulls last limit 1) as offences
			from jobs j where j.kind = 'thesis_build' and j.subject_id is not null order by j.subject_id, j.created_at desc
		)
		select s.id::text, coalesce(s.symbol, s.name, s.identifier, ''), s.kind,
			exists (select 1 from watchlist_items w where w.subject_id = s.id) or s.status in ('watchlist', 'promoted', 'position'),
			exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'),
			coalesce(cur.id, ''), coalesce(cur.status, ''), coalesce(cur.tripping, 0), coalesce(cur.breached, 0), cur.created_at,
			coalesce(prop.id, ''), prop.created_at,
			coalesce(job.status, ''), job.at, coalesce(job.error, ''), job.offences
		from subj join subjects s on s.id = subj.subject_id
		left join cur on cur.subject_id = s.id left join prop on prop.subject_id = s.id left join job on job.subject_id = s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type line struct {
		r                    ThesisStateRow
		f                    thesisFacts
		curAt, propAt, jobAt *time.Time
		jobErr               string
		offences             []byte
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.r.SubjectID, &l.r.Name, &l.f.Kind, &l.f.Listed, &l.f.InBook, &l.r.ThesisID, &l.f.Current, &l.f.Tripping, &l.f.Breached, &l.curAt,
			&l.r.ProposedID, &l.propAt, &l.f.Build, &l.jobAt, &l.jobErr, &l.offences); err != nil {
			return nil, err
		}
		l.f.Proposed = l.r.ProposedID != ""
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Which standing versions are out of date, and the scope each is for.
	sids := make([]string, 0, len(lines))
	for _, l := range lines {
		sids = append(sids, l.r.SubjectID)
	}
	stale, err := staleIndex(ctx, pool, sids, now)
	if err != nil {
		return nil, err
	}
	type standing struct {
		id, scope string
		version   int
		pid       string
	}
	bySubject := map[string][]standing{}
	proposedIn := map[string]bool{}
	if len(stale) > 0 {
		srows, err := pool.Query(ctx, `select t.subject_id::text, t.id::text, t.version, coalesce(t.portfolio_id::text, ''), coalesce(p.name, ''), t.status
			from thesis t left join portfolios p on p.id = t.portfolio_id
			where t.subject_id = any($1::uuid[]) and t.status in ('active', 'broken', 'proposed') order by t.created_at desc`, sids)
		if err != nil {
			return nil, err
		}
		for srows.Next() {
			var sid, status, book string
			var x standing
			if err := srows.Scan(&sid, &x.id, &x.version, &x.pid, &book, &status); err != nil {
				srows.Close()
				return nil, err
			}
			if status == "proposed" {
				proposedIn[sid+"|"+x.pid] = true
				continue
			}
			x.scope = "your watchlists"
			if x.pid != "" {
				x.scope = "the book"
				if book != "" {
					x.scope = book
				}
			}
			bySubject[sid] = append(bySubject[sid], x)
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return nil, err
		}
	}

	locks := map[string]*TradeLock{}
	if ls, err := loadLocks(ctx, pool, `l.released_at is null`); err == nil {
		for _, l := range ls {
			if locks[l.SubjectID] == nil || l.State == LockBroken {
				locks[l.SubjectID] = l
			}
		}
	} else {
		return nil, err
	}
	out := []ThesisStateRow{}
	for _, l := range lines {
		r, f, curAt, propAt, jobAt, jobErr, offences := l.r, l.f, l.curAt, l.propAt, l.jobAt, l.jobErr, l.offences
		f.Stale = r.ThesisID != "" && stale[r.ThesisID] != nil
		// the leading version first, then any other standing one
		cands := bySubject[r.SubjectID]
		sort.SliceStable(cands, func(a, b int) bool { return cands[a].id == r.ThesisID && cands[b].id != r.ThesisID })
		for _, c := range cands {
			if st := stale[c.id]; st != nil {
				r.Stale, r.StaleShort, r.StaleScope, r.StaleVersion = true, st.Short, c.scope, c.version
				r.StaleWaiting = proposedIn[r.SubjectID+"|"+c.pid]
				break
			}
		}
		r.State = deriveThesisState(f)
		if r.State == ThesisNotApplicable {
			continue
		}
		r.State = lockOverride(r.State, locks[r.SubjectID])
		r.Locked = locks[r.SubjectID] != nil
		r.Word = ThesisWord(r.State)
		switch {
		case r.State == ThesisProposed && propAt != nil:
			r.At = *propAt
		case curAt != nil && (r.State == ThesisActive || r.State == ThesisTripping || r.State == ThesisBroken || r.State == ThesisOutOfDate):
			r.At = *curAt
		case jobAt != nil:
			r.At = *jobAt
		}
		if f.Build == "failed" {
			r.BuildFailed = true
			var off []string
			_ = json.Unmarshal(offences, &off)
			r.Reason = buildFailWords(jobErr, off)
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// RejectThesis closes a proposed version the operator does not want; the
// active version, if any, stays.
func RejectThesis(ctx context.Context, tx pgx.Tx, id, reason string) error {
	var status string
	if err := tx.QueryRow(ctx, `select status from thesis where id = $1 for update`, id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "proposed" {
		return fmt.Errorf("thesis is %s; only a proposed thesis can be rejected", status)
	}
	why := "rejected by you"
	if r := strings.TrimSpace(reason); r != "" {
		why += ": " + r
	}
	if _, err := tx.Exec(ctx, `update thesis set status = 'closed', superseded_at = now(), supersede_reason = $2 where id = $1`, id, why); err != nil {
		return err
	}
	d, _ := json.Marshal(map[string]any{"reason": why})
	_, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'rejected', $2)`, id, d)
	return err
}

func (a *api) rejectThesis(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	_ = decode(r, &in)
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error { return RejectThesis(r.Context(), tx, r.PathValue("id"), in.Reason) })
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			fail(w, err)
			return
		}
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thesis_id": r.PathValue("id"), "status": "closed"})
}

func (a *api) subjectThesis(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	if !uuidRe.MatchString(sid) {
		writeErr(w, http.StatusNotFound, "not found: no such asset")
		return
	}
	v, err := SubjectThesis(r.Context(), a.pool, sid, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) thesisStates(w http.ResponseWriter, r *http.Request) {
	out, err := ThesisStates(r.Context(), a.pool, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
