package portfolio

// The daily portfolio review's reads and its one write: GET
// /api/portfolio/review (a day's review: each position's status, what
// changed, thesis state, the note and the suggested look; the escalations
// queued and waiting; the ideas added; what it cost today), GET
// /api/portfolio/review/settings (the switch, the time, the knobs and what a
// day is expected to cost), and POST /api/portfolio/review/run (run it now,
// the operator's own ask). The switch and the knobs are ordinary settings
// (PUT /api/settings/knobs/{key}).

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// Token sizes a cheap call is priced at until enough of them ran to size
// on: a position note reads its facts and writes two sentences; the idea
// lines read the day's ideas and write one line each.
const (
	NoteInTokens, NoteOutTokens   = 2500, 300
	LinesInTokens, LinesOutTokens = 3500, 900
)

// CallQuote is what one cheap call is expected to cost.
type CallQuote struct {
	USD     *float64 `json:"usd"`
	Model   string   `json:"model,omitempty"`
	Sized   bool     `json:"sized"` // the median of recent runs, not a token estimate
	Samples int      `json:"samples"`
}

// callQuote prices one call of a job kind: the median of its runs in the
// last 30 days when at least three ran, else the token sizes above on the
// model the policy would pick for task now (or its first, when none is
// usable).
func callQuote(ctx context.Context, pool *pgxpool.Pool, kind, task string, in, out int) CallQuote {
	var q CallQuote
	var med *float64
	_ = pool.QueryRow(ctx, `select count(*)::int, percentile_cont(0.5) within group (order by r.cost_usd)::float8
		from runs r join jobs j on j.id = r.job_id
		where j.kind = $1 and r.status = 'done' and r.cost_usd is not null and r.cost_usd > 0 and r.started_at > now() - interval '30 days'`, kind).Scan(&q.Samples, &med)
	v, err := settings.Active(ctx, pool)
	var entry *settings.Entry
	if err == nil && v != nil {
		if st, err := settings.LoadState(ctx, pool); err == nil {
			for _, r := range settings.Resolve(ctx, pool, v.Policy, st) {
				if r.Task == task && r.Chosen != nil {
					e := *r.Chosen
					entry = &e
				}
			}
		}
		if entry == nil {
			for _, t := range v.Policy {
				if t.Task == task && len(t.Entries) > 0 {
					e := t.Entries[0]
					entry = &e
				}
			}
		}
	}
	if entry != nil {
		q.Model = settings.ModelName(entry.Provider, entry.Model, "")
	}
	if q.Samples >= 3 && med != nil && *med > 0 {
		q.USD, q.Sized = med, true
		return q
	}
	if entry == nil {
		return q
	}
	prices, _ := settings.CurrentPrices(ctx, pool)
	p, ok := prices[entry.Provider+"/"+entry.Model]
	if !ok || p.Input == nil || p.Output == nil {
		return q
	}
	m := decimal.NewFromInt(1_000_000)
	c := decimal.NewFromInt(int64(in)).Mul(*p.Input).Div(m).Add(decimal.NewFromInt(int64(out)).Mul(*p.Output).Div(m))
	f, _ := c.Float64()
	q.USD = &f
	return q
}

// ReviewEstimate is what a day of the review is expected to cost.
type ReviewEstimate struct {
	Positions int       `json:"positions"`
	Note      CallQuote `json:"note"`
	Lines     CallQuote `json:"lines"`
	NotesUSD  *float64  `json:"notes_usd"`
	DailyUSD  *float64  `json:"daily_usd"` // notes and lines, the Portfolio jobs budget
	// DeepDiveUSD is one escalated deep dive (Deep research's budget);
	// MaxDivesUSD the day's most at portfolio_review_daily_dives.
	DeepDiveUSD *float64 `json:"deep_dive_usd"`
	MaxDivesUSD *float64 `json:"max_dives_usd"`
	// BudgetUSD is the Portfolio jobs budget; Share the daily estimate's
	// part of it; Within whether it fits.
	BudgetUSD *float64 `json:"budget_usd"`
	Share     *float64 `json:"share"`
	Within    bool     `json:"within"`
	Sentence  string   `json:"sentence"`
}

// ReviewSettings is GET /api/portfolio/review/settings.
type ReviewSettings struct {
	Enabled   bool           `json:"enabled"`
	At        string         `json:"at"`       // "22:00"
	AtWords   string         `json:"at_words"` // "22:00 UTC (11:00 am NZ)"
	TimeZone  string         `json:"time_zone"`
	NextRunAt time.Time      `json:"next_run_at"`
	After     string         `json:"after"`
	Knobs     ReviewKnobs    `json:"knobs"`
	Estimate  ReviewEstimate `json:"estimate"`
	Portfolio ThesisBudget   `json:"portfolio_budget"`
	Research  ResearchBudget `json:"research_budget"`
	AlertOn   bool           `json:"alert_on"`
	LastRunAt *time.Time     `json:"last_run_at"`
	Paused    bool           `json:"paused"` // Portfolio jobs paused, the kill switch or Pause everything
}

func clockWords(ctx context.Context, q knobs.Querier, hh, mm int, loc *time.Location, now time.Time) string {
	at := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, loc)
	w := at.Format("15:04") + " " + loc.String()
	if loc.String() == "UTC" || loc.String() == "Local" {
		w = at.Format("15:04") + " UTC"
	}
	tz := knobs.Location(ctx, q)
	if tz.String() != loc.String() {
		w += " (" + strings.ToLower(at.In(tz).Format("3:04 pm")) + " " + tzShort(tz) + ")"
	}
	return w
}

func tzShort(loc *time.Location) string {
	switch loc.String() {
	case "Pacific/Auckland":
		return "NZ"
	case "Europe/Bucharest":
		return "Romania"
	}
	n := loc.String()
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	return strings.ReplaceAll(n, "_", " ")
}

// ReadReviewSettings reads the switch, the time, the knobs and the estimate.
func ReadReviewSettings(ctx context.Context, pool *pgxpool.Pool, now time.Time) (*ReviewSettings, error) {
	s := ReviewSettings{Enabled: knobs.Bool(ctx, pool, ReviewKnob), Knobs: ReadReviewKnobs(ctx, pool)}
	hh, mm, loc := knobs.SlotOf(pool, "schedule_portfolio_review", ReviewHour, ReviewMinute)(ctx)
	s.At = fmt.Sprintf("%02d:%02d", hh, mm)
	s.AtWords = clockWords(ctx, pool, hh, mm, loc, now)
	s.TimeZone = knobs.Location(ctx, pool).String()
	s.NextRunAt = loops.PrevSlotIn(now, hh, mm, loc).AddDate(0, 0, 1).UTC()
	fh, fm, floc := knobs.SlotOf(pool, "schedule_fact_packs", FactsHour, FactsMinute)(ctx)
	mh, mmm, mloc := knobs.SlotOf(pool, "schedule_monitor", MonitorHour, MonitorMinute)(ctx)
	s.After = fmt.Sprintf("After the data snapshots at %s and the thesis checks at %s.", clockWords(ctx, pool, fh, fm, floc, now), clockWords(ctx, pool, mh, mmm, mloc, now))
	for _, e := range knobs.Strings(ctx, pool, "alert_events") {
		if e == "portfolio_review" {
			s.AlertOn = true
		}
	}
	_ = pool.QueryRow(ctx, `select max(started_at) from portfolio_reviews`).Scan(&s.LastRunAt)
	tb, _ := thesisBudget(ctx, pool, now)
	s.Portfolio = tb
	s.Paused = tb.Paused || tb.Halted
	var positions int
	_ = pool.QueryRow(ctx, `select count(*) from (select 1 from portfolio_positions p join subjects s on s.id = p.subject_id
		where p.status = 'open' and p.qty > 0 and s.kind not in ('fx', 'cash') limit $1) x`, reviewNoteLimit).Scan(&positions)
	e := ReviewEstimate{Positions: positions}
	e.Note = callQuote(ctx, pool, "position_note", "classify", NoteInTokens, NoteOutTokens)
	e.Lines = callQuote(ctx, pool, "idea_lines", "classify", LinesInTokens, LinesOutTokens)
	if e.Note.USD != nil {
		n := *e.Note.USD * float64(positions)
		e.NotesUSD = &n
		d := n
		if s.Knobs.IdeasDaily > 0 && e.Lines.USD != nil {
			d += *e.Lines.USD
		}
		d = math.Round(d*10000) / 10000
		e.DailyUSD = &d
	}
	if q, err := settings.DeepDiveCostFor(ctx, pool, "stock"); err == nil && q.USD != nil {
		f, _ := q.USD.Float64()
		e.DeepDiveUSD = &f
		m := f * float64(max(s.Knobs.DailyDives, 0))
		e.MaxDivesUSD = &m
		dd := decimal.NewFromFloat(f)
		s.Research = ReadResearchBudget(ctx, pool, &dd)
	} else {
		s.Research = ReadResearchBudget(ctx, pool, nil)
	}
	if tb.Has {
		b := tb.BudgetUSD
		e.BudgetUSD = &b
	}
	switch {
	case e.DailyUSD == nil:
		e.Within = true
		e.Sentence = "Not sized yet: no AI service price is known for the cheap step."
	case e.BudgetUSD != nil && *e.BudgetUSD > 0:
		sh := *e.DailyUSD / *e.BudgetUSD
		e.Share = &sh
		e.Within = *e.DailyUSD <= *e.BudgetUSD
		w := "well within"
		if !e.Within {
			w = "more than"
		} else if sh > 0.5 {
			w = "within"
		}
		e.Sentence = fmt.Sprintf("About %s a day with %d position%s, %s the Portfolio jobs budget of %s.", controls.Money(*e.DailyUSD), positions, plural(positions), w, controls.Money(*e.BudgetUSD))
	default:
		e.Within = true
		e.Sentence = fmt.Sprintf("About %s a day with %d position%s, from today's AI budget.", controls.Money(*e.DailyUSD), positions, plural(positions))
	}
	s.Estimate = e
	return &s, nil
}

// ReviewRow is one day's review.
type ReviewRow struct {
	ID         string     `json:"id"`
	Day        string     `json:"day"`
	Status     string     `json:"status"`
	Trigger    string     `json:"trigger"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Positions  int        `json:"positions"`
	Escalated  int        `json:"escalated"`
	Waiting    int        `json:"waiting"`
	Ideas      int        `json:"ideas"`
	Line       string     `json:"line"`
	Error      string     `json:"error,omitempty"`
}

// ReviewItemView is one position on a review.
type ReviewItemView struct {
	ID             string     `json:"id"`
	SubjectID      string     `json:"subject_id"`
	PortfolioID    string     `json:"portfolio_id"`
	Book           string     `json:"book"`
	Ticker         string     `json:"ticker"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	ThesisState    string     `json:"thesis_state"`
	ThesisWord     string     `json:"thesis_word"`
	Changes        []string   `json:"changes"`
	Action         string     `json:"action"`
	Escalation     string     `json:"escalation,omitempty"`
	EscalationWord string     `json:"escalation_word,omitempty"`
	Note           string     `json:"note,omitempty"`
	NoteAt         *time.Time `json:"note_at,omitempty"`
	// NoteState: written, queued (waiting for the worker), running, failed
	// (with why) or none.
	NoteState string   `json:"note_state"`
	NoteWhy   string   `json:"note_why,omitempty"`
	Price     *float64 `json:"price"`
	MovePct   *float64 `json:"move_pct"`
}

// EscalationView is one escalation.
type EscalationView struct {
	ID        string     `json:"id"`
	SubjectID string     `json:"subject_id"`
	Ticker    string     `json:"ticker"`
	Reason    string     `json:"reason"`
	Word      string     `json:"word"`
	Detail    string     `json:"detail,omitempty"`
	Status    string     `json:"status"`
	JobID     string     `json:"job_id,omitempty"`
	JobStatus string     `json:"job_status,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	QueuedAt  *time.Time `json:"queued_at,omitempty"`
}

// IdeaView is one idea on the review and the list.
type IdeaView struct {
	ID           string    `json:"id"`
	SubjectID    string    `json:"subject_id"`
	ItemID       string    `json:"item_id,omitempty"`
	Key          string    `json:"key"`
	Market       string    `json:"market"`
	Symbol       string    `json:"symbol"`
	Name         string    `json:"name,omitempty"`
	SourceID     string    `json:"source_subject_id"`
	SourceTicker string    `json:"source_ticker"`
	Sources      []string  `json:"sources"`
	Reason       string    `json:"reason"`
	WhyLine      string    `json:"why_line,omitempty"`
	Score        float64   `json:"score"`
	Rejected     bool      `json:"rejected"`
	CreatedAt    time.Time `json:"created_at"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}

// CostToday is what the review spent today, from the ledger.
type CostToday struct {
	NotesUSD     float64 `json:"notes_usd"`
	LinesUSD     float64 `json:"lines_usd"`
	DeepDivesUSD float64 `json:"deep_dives_usd"`
	DeepDives    int     `json:"deep_dives"`
	TotalUSD     float64 `json:"total_usd"`
}

// ReviewView is GET /api/portfolio/review.
type ReviewView struct {
	Review     *ReviewRow       `json:"review"`
	Items      []ReviewItemView `json:"items"`
	Queued     []EscalationView `json:"queued"`
	Waiting    []EscalationView `json:"waiting"`
	WaitingWhy string           `json:"waiting_why,omitempty"`
	Ideas      []IdeaView       `json:"ideas"`
	Cost       CostToday        `json:"cost_today"`
	Days       []string         `json:"days"`
	Settings   *ReviewSettings  `json:"settings"`
	// IdeasListID is the Portfolio ideas list ("" until the first idea).
	IdeasListID string `json:"ideas_list_id"`
}

var dayRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ReadReview reads a day's review (the newest when day is empty).
func ReadReview(ctx context.Context, pool *pgxpool.Pool, day string, now time.Time) (*ReviewView, error) {
	v := ReviewView{Items: []ReviewItemView{}, Queued: []EscalationView{}, Waiting: []EscalationView{}, Ideas: []IdeaView{}, Days: []string{}}
	var r ReviewRow
	var errText *string
	q := `select id::text, day::text, status, trigger, started_at, finished_at, positions, escalated, deferred, ideas, coalesce(line, ''), error
		from portfolio_reviews `
	var err error
	if day != "" {
		err = pool.QueryRow(ctx, q+`where day = $1::date`, day).Scan(&r.ID, &r.Day, &r.Status, &r.Trigger, &r.StartedAt, &r.FinishedAt,
			&r.Positions, &r.Escalated, &r.Waiting, &r.Ideas, &r.Line, &errText)
	} else {
		err = pool.QueryRow(ctx, q+`order by day desc limit 1`).Scan(&r.ID, &r.Day, &r.Status, &r.Trigger, &r.StartedAt, &r.FinishedAt,
			&r.Positions, &r.Escalated, &r.Waiting, &r.Ideas, &r.Line, &errText)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		if errText != nil {
			r.Error = *errText
		}
		v.Review = &r
	} else if day != "" {
		return nil, fmt.Errorf("%w: no review on %s", ErrNotFound, day)
	}
	if v.Review != nil {
		rows, err := pool.Query(ctx, `select i.id::text, i.subject_id::text, i.portfolio_id::text, b.name, coalesce(s.symbol, s.name, s.identifier, ''), s.kind,
				i.status, i.thesis_state, i.changes, coalesce(i.action, ''), coalesce(i.escalation, ''), coalesce(i.note, ''), i.note_at,
				coalesce(j.status, ''), coalesce(left(j.error, 200), ''), (i.facts->>'price')::float8, (i.facts->>'move_pct')::float8
			from portfolio_review_items i join subjects s on s.id = i.subject_id join portfolios b on b.id = i.portfolio_id
			left join jobs j on j.id = i.note_job_id
			where i.review_id = $1
			order by case i.status when 'attention' then 0 when 'watch' then 1 else 2 end, s.symbol`, r.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var it ReviewItemView
			var js, jerr string
			if err := rows.Scan(&it.ID, &it.SubjectID, &it.PortfolioID, &it.Book, &it.Ticker, &it.Kind, &it.Status, &it.ThesisState, &it.Changes,
				&it.Action, &it.Escalation, &it.Note, &it.NoteAt, &js, &jerr, &it.Price, &it.MovePct); err != nil {
				rows.Close()
				return nil, err
			}
			it.ThesisWord = ThesisWord(it.ThesisState)
			if it.ThesisState == ThesisNotApplicable {
				it.ThesisWord = "No thesis"
			}
			if it.Escalation != "" {
				it.EscalationWord = EscalationWord(it.Escalation)
			}
			switch {
			case it.Note != "":
				it.NoteState = "written"
			case js == "queued" || js == "running":
				it.NoteState = js
			case js == "failed" || js == "cancelled" || js == "parked":
				it.NoteState, it.NoteWhy = "failed", jerr
			case js == "done":
				it.NoteState = "none"
			default:
				it.NoteState = "none"
			}
			if it.Changes == nil {
				it.Changes = []string{}
			}
			v.Items = append(v.Items, it)
		}
		rows.Close()
	}
	// escalations: queued today, and every one still waiting
	dayStart := now.UTC().Truncate(24 * time.Hour)
	if v.Review != nil {
		if t, err := time.Parse("2006-01-02", v.Review.Day); err == nil {
			dayStart = t
		}
	}
	erows, err := pool.Query(ctx, `select e.id::text, e.subject_id::text, coalesce(s.symbol, s.name, s.identifier, ''), e.reason, coalesce(e.detail, ''), e.status,
			coalesce(e.job_id::text, ''), coalesce(j.status, ''), e.created_at, e.queued_at
		from portfolio_escalations e join subjects s on s.id = e.subject_id left join jobs j on j.id = e.job_id
		where e.status = 'pending' or (e.queued_at >= $1 and e.queued_at < $1 + interval '1 day')
		order by e.created_at, e.id`, dayStart)
	if err != nil {
		return nil, err
	}
	for erows.Next() {
		var e EscalationView
		if err := erows.Scan(&e.ID, &e.SubjectID, &e.Ticker, &e.Reason, &e.Detail, &e.Status, &e.JobID, &e.JobStatus, &e.CreatedAt, &e.QueuedAt); err != nil {
			erows.Close()
			return nil, err
		}
		e.Word = EscalationWord(e.Reason)
		if e.Status == "pending" {
			v.Waiting = append(v.Waiting, e)
		} else {
			v.Queued = append(v.Queued, e)
		}
	}
	erows.Close()
	if v.Review != nil {
		var sum struct {
			Held string `json:"held"`
		}
		_ = pool.QueryRow(ctx, `select summary from portfolio_reviews where id = $1`, v.Review.ID).Scan(&sum)
		if len(v.Waiting) > 0 {
			v.WaitingWhy = sum.Held
		}
		ideas, err := readIdeas(ctx, pool, `where p.review_id = $1`, v.Review.ID)
		if err != nil {
			return nil, err
		}
		v.Ideas = ideas
	}
	cost, err := reviewCost(ctx, pool, dayStart)
	if err != nil {
		return nil, err
	}
	v.Cost = cost
	drows, err := pool.Query(ctx, `select day::text from portfolio_reviews order by day desc limit 14`)
	if err == nil {
		for drows.Next() {
			var d string
			if drows.Scan(&d) == nil {
				v.Days = append(v.Days, d)
			}
		}
		drows.Close()
	}
	if v.Settings, err = ReadReviewSettings(ctx, pool, now); err != nil {
		return nil, err
	}
	_ = pool.QueryRow(ctx, `select id::text from watchlists where purpose = $1`, IdeasPurpose).Scan(&v.IdeasListID)
	return &v, nil
}

// readIdeas reads ideas with their list row and whether the operator
// rejected the asset.
func readIdeas(ctx context.Context, pool *pgxpool.Pool, where string, args ...any) ([]IdeaView, error) {
	rows, err := pool.Query(ctx, `select p.id::text, p.subject_id::text, coalesce(p.watchlist_item_id::text, ''), p.key, p.market,
			coalesce(s.symbol, s.identifier, ''), coalesce(s.name, ''), p.source_subject_id::text, coalesce(src.symbol, src.name, src.identifier, ''),
			p.sources, p.reason, coalesce(p.why_line, ''), p.score, s.status = 'dropped', p.created_at, p.last_seen_at
		from portfolio_ideas p join subjects s on s.id = p.subject_id join subjects src on src.id = p.source_subject_id `+where+`
		order by p.score desc, p.created_at desc`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IdeaView{}
	for rows.Next() {
		var i IdeaView
		if err := rows.Scan(&i.ID, &i.SubjectID, &i.ItemID, &i.Key, &i.Market, &i.Symbol, &i.Name, &i.SourceID, &i.SourceTicker,
			&i.Sources, &i.Reason, &i.WhyLine, &i.Score, &i.Rejected, &i.CreatedAt, &i.LastSeenAt); err != nil {
			return nil, err
		}
		if i.Sources == nil {
			i.Sources = []string{}
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// reviewCost is the day's spend of the review's own jobs: the notes and
// the lines (Portfolio jobs), and the deep dives it queued (Deep research).
func reviewCost(ctx context.Context, pool *pgxpool.Pool, day time.Time) (CostToday, error) {
	var c CostToday
	err := pool.QueryRow(ctx, `select
			coalesce(sum(case when j.kind = 'position_note' then coalesce(l.cost_usd, l.estimated_usd, 0) end), 0)::float8,
			coalesce(sum(case when j.kind = 'idea_lines' then coalesce(l.cost_usd, l.estimated_usd, 0) end), 0)::float8,
			coalesce(sum(case when j.kind = 'research' then coalesce(l.cost_usd, l.estimated_usd, 0) end), 0)::float8
		from cost_ledger l join jobs j on j.id = l.job_id
		where l.called_at >= $1 and l.called_at < $1 + interval '1 day'
		  and (j.kind in ('position_note', 'idea_lines') or (j.kind = 'research' and j.subject->>'trigger' = $2))`, day, TriggerReview).
		Scan(&c.NotesUSD, &c.LinesUSD, &c.DeepDivesUSD)
	if err != nil {
		return c, err
	}
	_ = pool.QueryRow(ctx, `select count(*) from jobs where kind = 'research' and subject->>'trigger' = $2 and created_at >= $1 and created_at < $1 + interval '1 day'`,
		day, TriggerReview).Scan(&c.DeepDives)
	c.TotalUSD = c.NotesUSD + c.LinesUSD + c.DeepDivesUSD
	return c, nil
}

// ItemIdea is a Portfolio ideas row's idea, on the list's card.
type ItemIdea struct {
	ID           string    `json:"id"`
	SourceID     string    `json:"source_subject_id"`
	SourceTicker string    `json:"source_ticker"`
	Sources      []string  `json:"sources"`
	Reason       string    `json:"reason"`
	WhyLine      string    `json:"why_line,omitempty"`
	Score        float64   `json:"score"`
	Market       string    `json:"market"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}

// WithIdeas fills each item's idea, for the Portfolio ideas list.
func WithIdeas(ctx context.Context, pool *pgxpool.Pool, items []WatchItem) []WatchItem {
	if len(items) == 0 {
		return items
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	rows, err := pool.Query(ctx, `select p.watchlist_item_id::text, p.id::text, p.source_subject_id::text, coalesce(src.symbol, src.name, src.identifier, ''),
			p.sources, p.reason, coalesce(p.why_line, ''), p.score, p.market, p.last_seen_at
		from portfolio_ideas p join subjects src on src.id = p.source_subject_id where p.watchlist_item_id = any($1::uuid[])`, ids)
	if err != nil {
		return items
	}
	defer rows.Close()
	by := map[string]*ItemIdea{}
	for rows.Next() {
		var item string
		var i ItemIdea
		if rows.Scan(&item, &i.ID, &i.SourceID, &i.SourceTicker, &i.Sources, &i.Reason, &i.WhyLine, &i.Score, &i.Market, &i.LastSeenAt) == nil {
			if i.Sources == nil {
				i.Sources = []string{}
			}
			ii := i
			by[item] = &ii
		}
	}
	for k := range items {
		items[k].Idea = by[items[k].ID]
	}
	return items
}

// ---- handlers ----

func (a *api) reviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/portfolio/review", a.getReview)
	mux.HandleFunc("GET /api/portfolio/review/settings", a.getReviewSettings)
	mux.HandleFunc("POST /api/portfolio/review/run", a.write(a.runReview))
}

func (a *api) getReview(w http.ResponseWriter, r *http.Request) {
	day := strings.TrimSpace(r.URL.Query().Get("day"))
	if day != "" && !dayRe.MatchString(day) {
		writeErr(w, http.StatusBadRequest, "day must be YYYY-MM-DD")
		return
	}
	v, err := ReadReview(r.Context(), a.pool, day, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) getReviewSettings(w http.ResponseWriter, r *http.Request) {
	s, err := ReadReviewSettings(r.Context(), a.pool, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *api) runReview(w http.ResponseWriter, r *http.Request) {
	res, err := RunReview(r.Context(), a.pool, "you", time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

// CallQuoteOf prices one cheap call of a job kind the way the review's
// estimate does (the daily theme review prices its notes with it).
func CallQuoteOf(ctx context.Context, pool *pgxpool.Pool, kind, task string, in, out int) CallQuote {
	return callQuote(ctx, pool, kind, task, in, out)
}

// ClockWords says a schedule slot as the settings cards do: "21:45 UTC
// (10:45 am NZ)".
func ClockWords(ctx context.Context, q knobs.Querier, hh, mm int, loc *time.Location, now time.Time) string {
	return clockWords(ctx, q, hh, mm, loc, now)
}
