package themes

// The daily theme review's reads and its one write: GET /api/themes/review
// (a day's review, each theme's stage, what changed, its note and rebuild),
// GET /api/themes/review/settings (the switch, the time, the cap and what a
// day costs) and POST /api/themes/review/run (run it now). The switch and
// the knobs are ordinary settings (PUT /api/settings/knobs/{key}).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

func registerReviewRoutes(mux *http.ServeMux, a *handler) {
	mux.HandleFunc("GET /api/themes/review", a.review)
	mux.HandleFunc("GET /api/themes/review/settings", a.reviewSettings)
	mux.HandleFunc("POST /api/themes/review/run", a.write(a.runReview))
}

// ReviewItemView is one theme on a day's review.
type ReviewItemView struct {
	ThemeID   string          `json:"theme_id"`
	Slug      string          `json:"slug"`
	Name      string          `json:"name"`
	Market    string          `json:"market"`
	Status    string          `json:"status"`
	Stage     string          `json:"stage"`
	StageWord string          `json:"stage_word"`
	PrevStage *string         `json:"prev_stage"`
	Changes   []Change        `json:"changes"`
	Line      string          `json:"line"`
	Note      *string         `json:"note"`
	NoteAt    *time.Time      `json:"note_at"`
	NoteState string          `json:"note_state"` // none, queued, written, failed
	Rebuild   *string         `json:"rebuild"`
	Facts     json.RawMessage `json:"facts"`
}

// ReviewView is GET /api/themes/review.
type ReviewView struct {
	Review *ReviewRunView   `json:"review"`
	Items  []ReviewItemView `json:"items"`
}

// ReviewRunView is one day's review row.
type ReviewRunView struct {
	ID       string          `json:"id"`
	Day      string          `json:"day"`
	Trigger  string          `json:"trigger"`
	Status   string          `json:"status"`
	Started  time.Time       `json:"started_at"`
	Finished *time.Time      `json:"finished_at"`
	Themes   int             `json:"themes"`
	Changed  int             `json:"changed"`
	Notes    int             `json:"notes"`
	Rebuilds int             `json:"rebuilds"`
	Line     *string         `json:"line"`
	Summary  json.RawMessage `json:"summary"`
}

// ReadReview reads a day's review ("" the newest).
func ReadReview(ctx context.Context, q DB, day string) (ReviewView, error) {
	v := ReviewView{Items: []ReviewItemView{}}
	var r ReviewRunView
	var d time.Time
	where, args := `true`, []any{}
	if day != "" {
		where, args = `day = $1::date`, []any{day}
	}
	err := q.QueryRow(ctx, `select id::text, day, trigger, status, started_at, finished_at, themes, changed, notes, rebuilds, line, summary
		from theme_reviews where `+where+` order by day desc limit 1`, args...).
		Scan(&r.ID, &d, &r.Trigger, &r.Status, &r.Started, &r.Finished, &r.Themes, &r.Changed, &r.Notes, &r.Rebuilds, &r.Line, &r.Summary)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	r.Day = d.Format("2006-01-02")
	v.Review = &r
	rows, err := q.Query(ctx, `select i.theme_id::text, t.slug, t.name, t.market, t.status, i.stage, i.prev_stage, i.changes, i.line, i.note, i.note_at,
			coalesce(j.status, ''), i.rebuild, i.facts
		from theme_review_items i join themes t on t.id = i.theme_id left join jobs j on j.id = i.note_job_id
		where i.review_id = $1 order by jsonb_array_length(i.changes) desc, t.name`, r.ID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ReviewItemView
		var chg []byte
		var job string
		if err := rows.Scan(&it.ThemeID, &it.Slug, &it.Name, &it.Market, &it.Status, &it.Stage, &it.PrevStage, &chg, &it.Line, &it.Note, &it.NoteAt,
			&job, &it.Rebuild, &it.Facts); err != nil {
			return v, err
		}
		_ = json.Unmarshal(chg, &it.Changes)
		if it.Changes == nil {
			it.Changes = []Change{}
		}
		it.StageWord = StageWordOf(it.Stage)
		it.NoteState = noteState(it.Note, job)
		v.Items = append(v.Items, it)
	}
	return v, rows.Err()
}

func noteState(note *string, job string) string {
	switch {
	case note != nil && *note != "":
		return "written"
	case job == "queued" || job == "running":
		return "queued"
	case job == "failed" || job == "cancelled" || job == "parked":
		return "failed"
	case job == "done":
		return "skipped"
	}
	return "none"
}

// ThemeReviewRef is a theme's newest review reading, for its card and chip.
type ThemeReviewRef struct {
	Day       string   `json:"day"`
	Stage     string   `json:"stage"`
	StageWord string   `json:"stage_word"`
	PrevStage *string  `json:"prev_stage"`
	Line      string   `json:"line"`
	Changes   []Change `json:"changes"`
	Note      *string  `json:"note"`
	Rebuild   *string  `json:"rebuild"`
	Today     bool     `json:"today"`
}

// LatestReview is a theme's newest review item, or nil before the first.
func LatestReview(ctx context.Context, q DB, themeID string, now time.Time) *ThemeReviewRef {
	var r ThemeReviewRef
	var d time.Time
	var chg []byte
	if err := q.QueryRow(ctx, `select r.day, i.stage, i.prev_stage, i.line, i.changes, i.note, i.rebuild from theme_review_items i join theme_reviews r on r.id = i.review_id
		where i.theme_id = $1 order by r.day desc limit 1`, themeID).Scan(&d, &r.Stage, &r.PrevStage, &r.Line, &chg, &r.Note, &r.Rebuild); err != nil {
		return nil
	}
	r.Day, r.StageWord = d.Format("2006-01-02"), StageWordOf(r.Stage)
	_ = json.Unmarshal(chg, &r.Changes)
	if r.Changes == nil {
		r.Changes = []Change{}
	}
	r.Today = Day(d).Equal(Day(now))
	return &r
}

// StageFromStatus is a theme's stage before its first review: from its
// status and the row's numbers.
func StageFromStatus(status string, basket30, breadth *float64) string {
	f := ThemeFacts{Status: status, Basket30: basket30, Breadth: breadth}
	return StageOf(f)
}

// ReviewSettings is GET /api/themes/review/settings.
type ReviewSettings struct {
	Enabled   bool       `json:"enabled"`
	At        string     `json:"at"`
	AtWords   string     `json:"at_words"`
	NextRunAt time.Time  `json:"next_run_at"`
	After     string     `json:"after"`
	AICap     int        `json:"ai_cap"`
	Rebuilds  int        `json:"rebuilds_per_day"`
	LastRunAt *time.Time `json:"last_run_at"`
	Paused    bool       `json:"paused"` // Themes off or paused, the kill switch or Pause everything
	Estimate  struct {
		Note      portfolio.CallQuote `json:"note"`
		DailyUSD  *float64            `json:"daily_usd"` // the most a day of notes costs (the cap times one note)
		BudgetUSD *float64            `json:"budget_usd"`
		SpentUSD  *float64            `json:"spent_usd"`
		Within    bool                `json:"within"`
		Sentence  string              `json:"sentence"`
		Rebuild   string              `json:"rebuild"`
	} `json:"estimate"`
	Rules []string `json:"rules"`
}

// ReadReviewSettings reads the switch, the time, the cap and the estimate.
func ReadReviewSettings(ctx context.Context, pool *pgxpool.Pool, now time.Time) (*ReviewSettings, error) {
	s := ReviewSettings{Enabled: knobs.Bool(ctx, pool, ReviewKnob), AICap: knobs.Int(ctx, pool, ReviewAICapKnob), Rebuilds: RebuildsPerDay}
	hh, mm, loc := knobs.SlotOf(pool, "schedule_theme_review", ReviewHour, ReviewMinute)(ctx)
	s.At = fmt.Sprintf("%02d:%02d", hh, mm)
	s.AtWords = portfolio.ClockWords(ctx, pool, hh, mm, loc, now)
	s.NextRunAt = loops.PrevSlotIn(now, hh, mm, loc).AddDate(0, 0, 1).UTC()
	mh, mmm, mloc := knobs.SlotOf(pool, "schedule_monitor", portfolio.MonitorHour, portfolio.MonitorMinute)(ctx)
	sh, sm, sloc := knobs.SlotOf(pool, "schedule_themes", ScanHour, ScanMinute)(ctx)
	s.After = fmt.Sprintf("After the theme scan at %s and the thesis checks at %s.", portfolio.ClockWords(ctx, pool, sh, sm, sloc, now),
		portfolio.ClockWords(ctx, pool, mh, mmm, mloc, now))
	_ = pool.QueryRow(ctx, `select max(started_at) from theme_reviews`).Scan(&s.LastRunAt)
	s.Paused = controls.Stopped(ctx, pool, "themes") || killSwitch(ctx, pool)
	e := &s.Estimate
	e.Note = portfolio.CallQuoteOf(ctx, pool, "theme_note", "classify", NoteInTokens, NoteOutTokens)
	if e.Note.USD != nil {
		d := math.Round(*e.Note.USD*float64(max(s.AICap, 0))*10000) / 10000
		e.DailyUSD = &d
	}
	if l, err := controls.LoadLedger(ctx, pool, now); err == nil {
		if a, ok := l.Stages["themes"]; ok && a.Has {
			b, sp := a.BudgetUSD, a.SpentUSD
			e.BudgetUSD, e.SpentUSD = &b, &sp
		}
	}
	switch {
	case s.AICap == 0:
		e.Within, e.Sentence = true, "No notes: the cap is 0, so the review is code only and costs nothing."
	case e.DailyUSD == nil:
		e.Within, e.Sentence = true, "Not sized yet: no AI service price is known for the cheap step."
	case e.BudgetUSD != nil && *e.BudgetUSD > 0:
		e.Within = *e.DailyUSD <= *e.BudgetUSD
		w := "within"
		if !e.Within {
			w = "more than"
		}
		e.Sentence = fmt.Sprintf("At most %s a day for %s, %s the Themes budget of %s it shares with the theme drafts.",
			controls.Money(*e.DailyUSD), plural(s.AICap, "note", "notes"), w, controls.Money(*e.BudgetUSD))
	default:
		e.Within = true
		e.Sentence = fmt.Sprintf("At most %s a day for %s, from today's AI budget.", controls.Money(*e.DailyUSD), plural(s.AICap, "note", "notes"))
	}
	e.Rebuild = fmt.Sprintf("At most %d thesis rebuild a day, as a proposal you accept or reject; it is a thesis build, paid from the Portfolio jobs budget.", RebuildsPerDay)
	s.Rules = []string{
		"A note when a theme changed enough: its stage, its leader, 3 members in or out, breadth by 20 points, strength by 15, a broken condition.",
		"A rebuild when a theme turns Fading, its leader changes, or a condition can hardly fail or is faulty.",
		"Stages: Emerging (a proposal), Building, Leading (ahead of its benchmark with more than half its members up), Fading (weakening or rolling over for 5 days), Ended.",
	}
	return &s, nil
}

func (a *handler) review(w http.ResponseWriter, r *http.Request) {
	day := r.URL.Query().Get("day")
	if day != "" {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			writeErr(w, http.StatusBadRequest, "A day is written 2026-10-20.")
			return
		}
	}
	v, err := ReadReview(r.Context(), a.pool, day)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *handler) reviewSettings(w http.ResponseWriter, r *http.Request) {
	s, err := ReadReviewSettings(r.Context(), a.pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *handler) runReview(w http.ResponseWriter, r *http.Request) {
	res, err := RunReview(r.Context(), a.pool, "you", a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
