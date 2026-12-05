package portfolio

// The daily portfolio review (operator, 14 Oct 2026: "there should be an
// Mandate workflow that research my position in general build a case and
// thesis, then recommend similar assets from research and watchlist of
// recommendations to add to paper trading from mid to high cap, probably
// make it a daily job so as to ensure up to date").
//
// Once a day, after the nightly fact packs (21:00 UTC) and the thesis
// monitor (21:30), at schedule_portfolio_review (22:00 UTC by default) and
// only while portfolio_review_enabled is on, the core walks every open
// position of every book:
//
//  1. It reads what changed, in code and for free: the price against the
//     day before and against the thesis's targets, each condition's state,
//     new SEC filings for a stock, the fact pack's moves, how old the
//     research is. Each position gets one cheap AI note (job kind
//     position_note, the Portfolio jobs stage) that puts those facts in two
//     sentences.
//  2. It escalates a position to a full deep dive only when it needs one
//     (Escalate): no research yet, a material filing since the research (a
//     10-Q, a 10-K or an 8-K with results), a large move on the day, or
//     research older than portfolio_review_research_days. At most
//     portfolio_review_daily_dives deep dives a day, each only while the
//     Deep research budget has room for one; the rest wait in
//     portfolio_escalations for the following days, oldest first. A broken,
//     tripping or out of date thesis never escalates (operator, 15 Oct
//     2026: one locked thesis per trade, broken means exit): a held asset's
//     trade keeps its locked thesis (locks.go), a broken one raises the exit
//     prompt instead, and an out of date one is re-checked against the
//     data each night, never rebuilt. After a deep dive the worker builds
//     a thesis from it (worker/worker/pipeline.py
//     queue_thesis_after_research), and for a locked trade that is only a
//     proposal to compare with the lock.
//  3. It ranks similar assets in code (review_ideas.go) into Mandate's
//     list Portfolio ideas, with one cheap call a day (job kind idea_lines)
//     for the top portfolio_ideas_daily lines. Nothing is ever added to the
//     paper book.
//
// Every sentence is a research note: what changed and what would be worth
// a look, never buy or sell advice. The kill switch, Pause everything and
// a Portfolio jobs pause skip the pass.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/figures"
	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// The review's default slot, after the fact packs (21:00) and the monitor
// (21:30), and its loop name in loop_runs.
const (
	ReviewHour, ReviewMinute = 22, 0
	ReviewLoopName           = "portfolio.review"
	ReviewKnob               = "portfolio_review_enabled"
	// TriggerReview is the trigger a review's deep dive carries.
	TriggerReview = "portfolio_review"
)

// Escalation reasons, most urgent first.
const (
	EscNoResearch   = "no_research"
	EscBroken       = "thesis_broken"
	EscTripping     = "thesis_tripping"
	EscOutOfDate    = "thesis_out_of_date"
	EscFiling       = "material_filing"
	EscLargeMove    = "large_move"
	EscResearchOld  = "research_old"
	reviewNoteLimit = 25 // the most positions a review notes (a book that large gets the largest)
)

// EscalationWord says a reason in a few words.
func EscalationWord(reason string) string {
	switch reason {
	case EscNoResearch:
		return "no research yet"
	case EscBroken:
		return "the thesis is broken"
	case EscTripping:
		return "a thesis condition is at risk"
	case EscOutOfDate:
		return "the thesis is out of date"
	case EscFiling:
		return "a material filing since the research"
	case EscLargeMove:
		return "a large move"
	case EscResearchOld:
		return "the research is old"
	}
	return reason
}

// ReviewKnobs are the review's settings, read at the start of each pass.
type ReviewKnobs struct {
	ResearchDays  int     `json:"research_days"`
	MovePct       float64 `json:"move_pct"`
	DailyDives    int     `json:"daily_dives"`
	IdeasDaily    int     `json:"ideas_daily"`
	MinStockMcap  float64 `json:"min_stock_mcap_usd"`
	MinCryptoMcap float64 `json:"min_crypto_mcap_usd"`
}

// ReadReviewKnobs reads them.
func ReadReviewKnobs(ctx context.Context, q knobs.Querier) ReviewKnobs {
	return ReviewKnobs{
		ResearchDays: knobs.Int(ctx, q, "portfolio_review_research_days"), MovePct: knobs.Float(ctx, q, "portfolio_review_move_pct"),
		DailyDives: knobs.Int(ctx, q, "portfolio_review_daily_dives"), IdeasDaily: knobs.Int(ctx, q, "portfolio_ideas_daily"),
		MinStockMcap: knobs.Float(ctx, q, "portfolio_ideas_min_stock_mcap_usd"), MinCryptoMcap: knobs.Float(ctx, q, "portfolio_ideas_min_crypto_mcap_usd"),
	}
}

// FilingRef is one SEC filing the review saw.
type FilingRef struct {
	Form     string    `json:"form"`
	Filed    time.Time `json:"filed"`
	Items    string    `json:"items,omitempty"`
	Material bool      `json:"material"`
}

// CondRef is one thesis condition as the review saw it.
type CondRef struct {
	Claim   string `json:"claim"`
	State   string `json:"state"`
	NewTrip bool   `json:"new_trip,omitempty"` // first tripped in the last day and a half
	// Figures is what it compared, in a few words ("read $347.5M on 16 Oct
	// 22:11, 13.1% below the floor"); Faulty why a faulty locked condition
	// is not counted (migration 0046).
	Figures string `json:"figures,omitempty"`
	Faulty  string `json:"faulty,omitempty"`
}

// condFigures is a condition's reading in a few words for the review.
func condFigures(r figures.Reading) string {
	if r.Kind == "soft" {
		if r.Verdict == "" {
			return ""
		}
		return "the judge said " + r.Verdict
	}
	if r.Words.Latest == "" {
		return ""
	}
	out := r.MetricLabel + " read " + r.Words.Latest
	if r.Words.Gap != "" {
		out += ", " + r.Words.Gap
	}
	return out
}

// PositionFacts is everything the review reads about one position, in
// code. It is stored on the review item and is all the note's AI call sees.
type PositionFacts struct {
	SubjectID   string      `json:"subject_id"`
	PortfolioID string      `json:"portfolio_id"`
	Book        string      `json:"book"`
	Ticker      string      `json:"ticker"`
	Name        string      `json:"name,omitempty"`
	Kind        string      `json:"kind"`
	Qty         float64     `json:"qty"`
	AvgCost     *float64    `json:"avg_cost"`
	Price       *float64    `json:"price"`
	PriceAt     *time.Time  `json:"price_at,omitempty"`
	PrevPrice   *float64    `json:"prev_price"`
	MovePct     *float64    `json:"move_pct"`    // against the newest price at least 20 hours older
	GainPct     *float64    `json:"gain_pct"`    // against the average cost
	LastReport  *time.Time  `json:"last_report"` // the newest deep dive's report
	ReportCall  string      `json:"report_call,omitempty"`
	ResearchAge *int        `json:"research_age_days"`
	ThesisState string      `json:"thesis_state"`
	ThesisWord  string      `json:"thesis_word"`
	ThesisID    string      `json:"thesis_id,omitempty"`
	ThesisAt    *time.Time  `json:"thesis_at,omitempty"`
	Stance      string      `json:"stance,omitempty"`
	Stale       string      `json:"stale,omitempty"`
	TargetLow   *float64    `json:"target_low,omitempty"`
	TargetMid   *float64    `json:"target_mid,omitempty"`
	TargetHigh  *float64    `json:"target_high,omitempty"`
	Conditions  []CondRef   `json:"conditions"`
	Filings     []FilingRef `json:"filings"`      // filed in the last 3 days
	FilingSince *FilingRef  `json:"filing_since"` // the newest material filing after the research, when there is one
	FactsMoved  []string    `json:"facts_moved"`
	OpenDive    bool        `json:"open_dive"`
	// Locked: the trade has a locked thesis (locks.go); the state and the
	// conditions above are then the lock's. LockedAt is when it locked;
	// BrokenBy the fatal conditions that broke it.
	Locked   bool       `json:"locked,omitempty"`
	LockedAt *time.Time `json:"locked_at,omitempty"`
	BrokenBy []string   `json:"broken_by,omitempty"`
}

func (f PositionFacts) counts() (holding, tripping, breached int) {
	for _, c := range f.Conditions {
		switch c.State {
		case "tripping":
			tripping++
		case "breached":
			breached++
		case "faulty":
			// not counted
		default:
			holding++
		}
	}
	return
}

// Escalate decides whether a position needs a full deep dive and why: the
// most urgent reason, with a short detail, or "" when the cheap note is
// enough. A currency or cash never escalates; neither does a position with
// a deep dive already on its way.
func Escalate(f PositionFacts, k ReviewKnobs) (string, string) {
	if !Researchable(f.Kind) || f.OpenDive {
		return "", ""
	}
	if f.LastReport == nil {
		return EscNoResearch, "no deep dive on file"
	}
	// A broken, tripping or out of date thesis is not a reason to research
	// again: the trade keeps its locked thesis, a broken one prompts the
	// exit, and an out of date one is re-checked against the data.
	switch {
	case f.FilingSince != nil:
		return EscFiling, filingRefWord(*f.FilingSince)
	case f.MovePct != nil && k.MovePct > 0 && math.Abs(*f.MovePct) >= k.MovePct:
		return EscLargeMove, fmt.Sprintf("%+.1f%% on the day", *f.MovePct)
	case f.ResearchAge != nil && k.ResearchDays > 0 && *f.ResearchAge > k.ResearchDays:
		return EscResearchOld, fmt.Sprintf("%d days old", *f.ResearchAge)
	}
	return "", ""
}

// ReviewStatus is a position's word on the review: attention (something
// failed or moved hard), watch (worth a look) or steady.
func ReviewStatus(f PositionFacts, reason string) string {
	_, tripping, breached := f.counts()
	switch {
	case reason == EscBroken, reason == EscFiling, reason == EscLargeMove, f.ThesisState == ThesisBroken, breached > 0:
		return "attention"
	case reason == EscTripping, reason == EscNoResearch, reason == EscOutOfDate, reason == EscResearchOld, tripping > 0:
		return "watch"
	}
	switch f.ThesisState {
	case ThesisProposed, ThesisFailed, ThesisOutOfDate, ThesisTripping:
		return "watch"
	}
	return "steady"
}

func filingRefWord(f FilingRef) string {
	form := f.Form
	if strings.HasPrefix(strings.ToUpper(form), "8-K") && strings.Contains(f.Items, "2.02") {
		form += " with results"
	}
	return fmt.Sprintf("%s filed %s", form, f.Filed.UTC().Format("2 Jan"))
}

func usdWord(v float64) string {
	switch {
	case math.Abs(v) >= 1000:
		return fmt.Sprintf("$%s", commas(v))
	case math.Abs(v) >= 1:
		return fmt.Sprintf("$%.2f", v)
	}
	return fmt.Sprintf("$%.4g", v)
}

func commas(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(v))
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// ChangeLines are what changed, in plain sentences computed in code: the
// price on the day and against the thesis's targets, the conditions, new
// filings and the fact pack's moves.
func ChangeLines(f PositionFacts) []string {
	var out []string
	if f.Price != nil {
		line := "Price " + usdWord(*f.Price)
		if f.MovePct != nil {
			dir := "up"
			if *f.MovePct < 0 {
				dir = "down"
			}
			line += fmt.Sprintf(", %s %.1f%% on the day", dir, math.Abs(*f.MovePct))
		}
		if f.TargetMid != nil && *f.TargetMid > 0 {
			gap := (*f.TargetMid / *f.Price - 1) * 100
			switch {
			case f.TargetHigh != nil && *f.Price > *f.TargetHigh:
				line += fmt.Sprintf("; above the thesis's high target of %s", usdWord(*f.TargetHigh))
			case f.TargetLow != nil && *f.Price < *f.TargetLow:
				line += fmt.Sprintf("; below the thesis's low target of %s", usdWord(*f.TargetLow))
			case gap >= 0:
				line += fmt.Sprintf("; %.0f%% below the thesis's mid target of %s", gap, usdWord(*f.TargetMid))
			default:
				line += fmt.Sprintf("; %.0f%% above the thesis's mid target of %s", -gap, usdWord(*f.TargetMid))
			}
		}
		out = append(out, line+".")
	}
	faulty := 0
	for _, c := range f.Conditions {
		if c.State == "faulty" {
			faulty++
		}
	}
	if n := len(f.Conditions) - faulty; n > 0 {
		holding, tripping, breached := f.counts()
		line := fmt.Sprintf("%d of %d thesis conditions hold", holding, n)
		if f.Locked {
			line = fmt.Sprintf("%d of %d locked conditions hold", holding, n)
		}
		var named []string
		for _, c := range f.Conditions {
			if c.State == "tripping" || c.State == "breached" {
				w := "is at risk"
				if c.State == "breached" {
					w = "failed"
				}
				if c.NewTrip {
					w += " since yesterday"
				}
				if c.Figures != "" {
					w += " (" + c.Figures + ")"
				}
				named = append(named, fmt.Sprintf("\"%s\" %s", strings.TrimSuffix(c.Claim, "."), w))
			}
		}
		if tripping+breached > 0 && len(named) > 0 {
			line += "; " + strings.Join(firstN(named, 2), "; ")
		}
		out = append(out, line+".")
	}
	for _, c := range f.Conditions {
		if c.State != "faulty" {
			continue
		}
		line := fmt.Sprintf("\"%s\": faulty condition, not counted", strings.TrimSuffix(c.Claim, "."))
		if c.Faulty != "" {
			line += " (" + c.Faulty + ")"
		}
		if c.Figures != "" {
			line += "; " + c.Figures
		}
		out = append(out, line+".")
	}
	if f.ThesisState == ThesisOutOfDate && f.Stale != "" {
		out = append(out, "The thesis is out of date: "+f.Stale+".")
	}
	for _, fl := range f.Filings {
		out = append(out, "New SEC filing: the "+filingRefWord(fl)+".")
	}
	if len(f.FactsMoved) > 0 {
		out = append(out, "The data snapshot moved on "+joinWords(firstN(f.FactsMoved, 4))+".")
	}
	if f.LastReport == nil && Researchable(f.Kind) {
		out = append(out, "No deep dive on file yet.")
	} else if f.ResearchAge != nil {
		out = append(out, fmt.Sprintf("The newest research is %s old.", daysWord(*f.ResearchAge)))
	}
	return out
}

func daysWord(d int) string {
	if d == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", d)
}

func firstN(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func joinWords(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// ActionLine is what would be worth doing, as a research note: never buy,
// sell, add or trim wording. queued says the escalation's deep dive was
// queued today; waiting that it waits for the following days.
func ActionLine(f PositionFacts, reason string, queued, waiting bool) string {
	// A broken trade thesis comes first: the answer is the exit, not more
	// research.
	switch f.ThesisState {
	case ThesisBroken:
		line := "The thesis is broken"
		if f.Locked {
			line = "The trade thesis is broken"
		}
		if len(f.BrokenBy) > 0 {
			line += ": " + strings.TrimSuffix(f.BrokenBy[0], ".") + " failed two checks in a row"
		}
		return line + ". Close the position from the book when you choose; nothing closes on its own."
	}
	if reason != "" {
		why := EscalationWord(reason)
		rebuilt := "the case and thesis are rebuilt from its report."
		if f.Locked {
			rebuilt = "its thesis comes back as a proposal to compare with the locked one."
		}
		switch {
		case f.OpenDive:
			return "A deep dive is already on its way; its report and thesis will answer this."
		case queued:
			return "Deep dive queued (" + why + "); " + rebuilt
		case waiting:
			return "Deep dive wanted (" + why + "); it waits for room in a following day's research."
		}
		return "Worth a fresh deep dive: " + why + "."
	}
	if f.Locked {
		switch f.ThesisState {
		case ThesisTripping:
			_, _, breached := f.counts()
			if breached > 0 {
				return "A locked condition failed; only a fatal one breaks the trade. The trade keeps its locked conditions."
			}
			return "A locked condition is at risk; a fatal one counts as broken after two checks in a row. The trade keeps its locked conditions."
		case ThesisOutOfDate:
			return "Newer research disagrees with the thesis; the trade keeps its locked conditions, and the nightly check re-reads them against the data."
		}
	}
	if f.OpenDive {
		return "A deep dive is already on its way; its report and thesis will answer this."
	}
	switch f.ThesisState {
	case ThesisProposed:
		return "A new thesis version waits for you to accept or reject on the asset page."
	case ThesisFailed:
		return "The last thesis build failed; build it again from the book or the asset page."
	case ThesisNone:
		if Researchable(f.Kind) {
			return "No thesis yet; build one from the book to monitor its conditions."
		}
	}
	if !Researchable(f.Kind) {
		return "Nothing to research for a currency or cash."
	}
	return "Nothing new to look into; the thesis and its conditions stand."
}

// ---- reading the facts ----

// reviewPosition is one open position the pass reads.
type reviewPosition struct {
	SubjectID, PortfolioID, Book, Ticker, Name, Kind string
	Qty                                              float64
	AvgCost                                          *float64
}

func reviewPositions(ctx context.Context, pool *pgxpool.Pool) ([]reviewPosition, error) {
	rows, err := pool.Query(ctx, `select p.subject_id::text, p.portfolio_id::text, b.name, coalesce(s.symbol, s.name, s.identifier, ''),
			coalesce(s.name, ''), s.kind, p.qty::float8, p.avg_cost::float8
		from portfolio_positions p join subjects s on s.id = p.subject_id join portfolios b on b.id = p.portfolio_id
		where p.status = 'open' and p.qty > 0 and s.kind not in ('fx', 'cash')
		order by p.invested desc, s.symbol limit $1`, reviewNoteLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []reviewPosition
	for rows.Next() {
		var p reviewPosition
		if err := rows.Scan(&p.SubjectID, &p.PortfolioID, &p.Book, &p.Ticker, &p.Name, &p.Kind, &p.Qty, &p.AvgCost); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// readFacts reads one position's facts (filings already fetched).
func readFacts(ctx context.Context, pool *pgxpool.Pool, p reviewPosition, filings []staleFiling, now time.Time) (PositionFacts, error) {
	f := PositionFacts{SubjectID: p.SubjectID, PortfolioID: p.PortfolioID, Book: p.Book, Ticker: p.Ticker, Name: p.Name, Kind: p.Kind,
		Qty: p.Qty, AvgCost: p.AvgCost, Conditions: []CondRef{}, Filings: []FilingRef{}, FactsMoved: []string{}}
	var at *time.Time
	_ = pool.QueryRow(ctx, `select price_usd, ts from price_history where subject_id = $1 order by ts desc limit 1`, p.SubjectID).Scan(&f.Price, &at)
	if at != nil {
		f.PriceAt = at
		_ = pool.QueryRow(ctx, `select price_usd from price_history where subject_id = $1 and ts <= $2 order by ts desc limit 1`,
			p.SubjectID, at.Add(-20*time.Hour)).Scan(&f.PrevPrice)
	}
	if f.Price != nil && f.PrevPrice != nil && *f.PrevPrice > 0 {
		m := (*f.Price / *f.PrevPrice - 1) * 100
		f.MovePct = &m
	}
	if f.Price != nil && p.AvgCost != nil && *p.AvgCost > 0 {
		g := (*f.Price / *p.AvgCost - 1) * 100
		f.GainPct = &g
	}
	var call *string
	_ = pool.QueryRow(ctx, `select created_at, coalesce(nullif(value_word, ''), direction) from reports where subject_id = $1 order by created_at desc limit 1`,
		p.SubjectID).Scan(&f.LastReport, &call)
	if call != nil {
		f.ReportCall = *call
	}
	if f.LastReport != nil {
		d := int(now.Sub(*f.LastReport).Hours() / 24)
		f.ResearchAge = &d
	}
	open, err := OpenDeepDive(ctx, pool, p.SubjectID)
	if err != nil {
		return f, err
	}
	f.OpenDive = open != nil
	v, err := SubjectThesis(ctx, pool, p.SubjectID, now)
	if err != nil {
		return f, err
	}
	f.ThesisState, f.ThesisWord = v.State, v.Word
	if c := v.Current; c != nil {
		f.ThesisID, f.Stance = c.ID, c.Stance
		at := c.CreatedAt
		f.ThesisAt = &at
		if c.Stale != nil {
			f.Stale = c.Stale.Short
		}
		var raw []byte
		_ = pool.QueryRow(ctx, `select valuation from thesis where id = $1`, c.ID).Scan(&raw)
		var sv staleVersion
		valuationOf(raw, &sv)
		f.TargetLow, f.TargetMid, f.TargetHigh = sv.TargetLow, sv.TargetMid, sv.TargetHi
		for _, pr := range c.Predicates {
			cr := CondRef{Claim: pr.Claim, State: pr.State, Figures: condFigures(pr.Reading)}
			if pr.FirstTripAt != nil && now.Sub(*pr.FirstTripAt) < 36*time.Hour {
				cr.NewTrip = true
			}
			f.Conditions = append(f.Conditions, cr)
		}
	}
	// A locked trade: its state and conditions are the lock's.
	if l, err := OpenLock(ctx, pool, p.PortfolioID, p.SubjectID); err != nil {
		return f, err
	} else if l != nil {
		at := l.LockedAt
		f.Locked, f.LockedAt, f.Conditions = true, &at, []CondRef{}
		for _, pr := range l.Conditions {
			st := pr.State
			if st == "broken" {
				st = "breached"
			}
			cr := CondRef{Claim: pr.Claim, State: st, Figures: condFigures(pr.Reading), Faulty: pr.FaultyReason}
			if pr.FirstTripAt != nil && now.Sub(*pr.FirstTripAt) < 36*time.Hour {
				cr.NewTrip = true
			}
			f.Conditions = append(f.Conditions, cr)
		}
		for _, pr := range l.Broken {
			f.BrokenBy = append(f.BrokenBy, pr.Claim)
		}
		switch {
		case l.State == LockBroken:
			f.ThesisState = ThesisBroken
		case l.State == LockFailing || l.State == LockTripping:
			f.ThesisState = ThesisTripping
		case f.ThesisState == ThesisOutOfDate || f.ThesisState == ThesisProposed:
		default:
			f.ThesisState = ThesisActive
		}
		f.ThesisWord = ThesisWord(f.ThesisState)
		if f.ThesisState == ThesisBroken {
			f.ThesisWord = LockWord(LockBroken)
		}
	}
	for _, fl := range filings {
		ref := FilingRef{Form: fl.Form, Filed: fl.Filed, Items: fl.Items, Material: material(fl)}
		if !fl.Filed.IsZero() && now.Sub(fl.Filed) < 3*24*time.Hour {
			f.Filings = append(f.Filings, ref)
		}
		if ref.Material && f.LastReport != nil && fl.Filed.After(f.LastReport.UTC().Truncate(24*time.Hour)) {
			if f.FilingSince == nil || fl.Filed.After(f.FilingSince.Filed) {
				r := ref
				f.FilingSince = &r
			}
		}
	}
	rows, err := pool.Query(ctx, `select diff from fact_pack_runs where subject_id = $1 and changed and built_at > $2
		and exists (select 1 from fact_pack_runs q where q.subject_id = $1 and q.built_at < fact_pack_runs.built_at)
		order by built_at desc limit 3`, p.SubjectID, now.Add(-30*time.Hour))
	if err == nil {
		seen := map[string]bool{}
		for rows.Next() {
			var raw []byte
			if rows.Scan(&raw) != nil {
				continue
			}
			var diff map[string]any
			if json.Unmarshal(raw, &diff) != nil {
				continue
			}
			keys := make([]string, 0, len(diff))
			for k := range diff {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if !seen[k] {
					seen[k] = true
					f.FactsMoved = append(f.FactsMoved, strings.ReplaceAll(k, "_", " "))
				}
			}
		}
		rows.Close()
	}
	return f, nil
}

// fetchFilings reads every stock position's EDGAR filings at once, within a
// few seconds (FilingsSource; tests replace it).
func fetchFilings(ctx context.Context, pool *pgxpool.Pool, ps []reviewPosition) map[string][]staleFiling {
	out := map[string][]staleFiling{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	ectx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for _, p := range ps {
		if p.Kind != "stock" || seen[p.SubjectID] {
			continue
		}
		seen[p.SubjectID] = true
		wg.Add(1)
		go func(sid string) {
			defer wg.Done()
			fs := FilingsSource(ectx, pool, sid)
			mu.Lock()
			out[sid] = fs
			mu.Unlock()
		}(p.SubjectID)
	}
	wg.Wait()
	return out
}

// ---- the pass ----

// ReviewResult is what one pass did.
type ReviewResult struct {
	ReviewID  string         `json:"review_id"`
	Day       string         `json:"day"`
	Positions int            `json:"positions"`
	Notes     int            `json:"notes"`
	Escalated int            `json:"escalated"` // deep dives queued today by this pass
	Waiting   int            `json:"waiting"`   // escalations left for the following days
	Ideas     int            `json:"ideas"`     // new ideas added to Portfolio ideas
	Held      string         `json:"held,omitempty"`
	Line      string         `json:"line"`
	Skipped   string         `json:"skipped,omitempty"`
	Statuses  map[string]int `json:"statuses"`
}

// ErrReviewOff is a pass asked for while the review is switched off.
var ErrReviewOff = errors.New("the daily portfolio review is off; turn it on in its settings first")

// RunReview runs one pass now. trigger is schedule or you.
func RunReview(ctx context.Context, pool *pgxpool.Pool, trigger string, now time.Time) (*ReviewResult, error) {
	now = now.UTC()
	day := now.Format("2006-01-02")
	if killOn(ctx, pool) || controls.Halted(ctx, pool) {
		return &ReviewResult{Day: day, Skipped: "the kill switch or Pause everything is on"}, ErrKillSwitch
	}
	if controls.IsPaused(ctx, pool, "portfolio") {
		return &ReviewResult{Day: day, Skipped: "Portfolio jobs are paused"}, conflict("Portfolio jobs are paused; resume them in Controls first.")
	}
	k := ReadReviewKnobs(ctx, pool)
	var rid string
	if err := pool.QueryRow(ctx, `insert into portfolio_reviews (day, trigger) values ($1, $2)
		on conflict (day) do update set started_at = now(), finished_at = null, status = 'running', trigger = excluded.trigger, error = null
		returning id::text`, day, trigger).Scan(&rid); err != nil {
		return nil, err
	}
	// closed positions that never got their retro (position_retros was
	// empty on 22 Oct 2026); code only, no AI
	if n, err := QueueMissingRetros(ctx, pool); err != nil {
		logf("review: missing retros: %v", err)
	} else if n > 0 {
		logf("review: queued %d missing position retro(s)", n)
	}
	res, err := runReview(ctx, pool, rid, k, now)
	if err != nil {
		_, _ = pool.Exec(ctx, `update portfolio_reviews set status = 'failed', finished_at = now(), error = $2 where id = $1`, rid, err.Error())
		return nil, err
	}
	res.ReviewID, res.Day = rid, day
	sum, _ := json.Marshal(res)
	if _, err := pool.Exec(ctx, `update portfolio_reviews set status = 'done', finished_at = now(), positions = $2, escalated = $3, deferred = $4,
		ideas = $5, line = $6, summary = $7 where id = $1`, rid, res.Positions, res.Escalated, res.Waiting, res.Ideas, res.Line, sum); err != nil {
		return nil, err
	}
	actor := events.ActorScheduler
	if trigger == "you" {
		actor = events.ActorYou
	}
	events.EmitAs(ctx, pool, actor, events.Finished, "portfolio.review", "portfolio_review", rid, map[string]any{
		"line": res.Line, "day": day, "positions": res.Positions, "escalated": res.Escalated, "waiting": res.Waiting, "ideas": res.Ideas})
	// the alert: always on the console's list, sent only while alert_events
	// has portfolio_review (off by default); once a day
	if err := alerts.Raise(ctx, pool, ReviewSender(pool), "portfolio_review", "portfolio_review:"+day, "watch",
		"Daily portfolio review, "+now.Format("2 Jan"), res.Line); err != nil {
		logf("review: alert: %v", err)
	}
	return res, nil
}

// ReviewSender delivers the review's alert on the operator's channel; tests
// replace it.
var ReviewSender = func(pool *pgxpool.Pool) alerts.Sender {
	return &alerts.ChannelSender{Pool: pool, N: alerts.NewNotifier()}
}

func runReview(ctx context.Context, pool *pgxpool.Pool, rid string, k ReviewKnobs, now time.Time) (*ReviewResult, error) {
	res := &ReviewResult{Statuses: map[string]int{"steady": 0, "watch": 0, "attention": 0}}
	ps, err := reviewPositions(ctx, pool)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, `delete from portfolio_review_items where review_id = $1`, rid); err != nil {
		return nil, err
	}
	filings := fetchFilings(ctx, pool, ps)
	type item struct {
		id     string
		facts  PositionFacts
		reason string
		detail string
	}
	var items []item
	for _, p := range ps {
		f, err := readFacts(ctx, pool, p, filings[p.SubjectID], now)
		if err != nil {
			return nil, err
		}
		reason, detail := Escalate(f, k)
		items = append(items, item{facts: f, reason: reason, detail: detail})
		if reason != "" {
			// one open escalation per asset: the newest reason is kept on a pending one
			if _, err := pool.Exec(ctx, `insert into portfolio_escalations (subject_id, review_id, reason, detail) values ($1, $2, $3, $4)
				on conflict (subject_id) where status in ('pending', 'queued') do update set
					reason = case when portfolio_escalations.status = 'pending' then excluded.reason else portfolio_escalations.reason end,
					detail = case when portfolio_escalations.status = 'pending' then excluded.detail else portfolio_escalations.detail end,
					review_id = excluded.review_id`,
				p.SubjectID, rid, reason, detail); err != nil {
				return nil, err
			}
		}
	}
	queued, waiting, held, err := ProcessEscalations(ctx, pool, k.DailyDives, now)
	if err != nil {
		return nil, err
	}
	res.Escalated, res.Waiting, res.Held = len(queued), waiting, held
	queuedSet := map[string]bool{}
	for _, s := range queued {
		queuedSet[s] = true
	}
	var pending map[string]bool
	pending, err = pendingSet(ctx, pool)
	if err != nil {
		return nil, err
	}
	for i := range items {
		it := &items[i]
		f := it.facts
		if queuedSet[f.SubjectID] {
			f.OpenDive = false // queued by this pass: the action says so
		}
		status := ReviewStatus(f, it.reason)
		res.Statuses[status]++
		action := ActionLine(f, it.reason, queuedSet[f.SubjectID], pending[f.SubjectID])
		changes := ChangeLines(f)
		raw, _ := json.Marshal(f)
		var esc any
		if it.reason != "" {
			esc = it.reason
		}
		if err := pool.QueryRow(ctx, `insert into portfolio_review_items (review_id, subject_id, portfolio_id, status, thesis_state, facts, changes, action, escalation)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text`,
			rid, f.SubjectID, f.PortfolioID, status, f.ThesisState, raw, changes, action, esc).Scan(&it.id); err != nil {
			return nil, err
		}
		if err := queueNote(ctx, pool, rid, it.id, f.SubjectID); err != nil {
			return nil, err
		}
		res.Notes++
	}
	res.Positions = len(items)
	ideas, err := RefreshIdeas(ctx, pool, rid, k, now)
	if err != nil {
		return nil, err
	}
	res.Ideas = len(ideas)
	if len(ideas) > 0 {
		if err := queueIdeaLines(ctx, pool, rid, ideas); err != nil {
			return nil, err
		}
	}
	res.Line = reviewLine(res)
	return res, nil
}

// reviewLine is the tape's sentence for a pass.
func reviewLine(r *ReviewResult) string {
	if r.Positions == 0 {
		return "Daily portfolio review: no open positions to review."
	}
	var parts []string
	for _, s := range []struct{ k, w string }{{"steady", "steady"}, {"watch", "to watch"}, {"attention", "needing attention"}} {
		if n := r.Statuses[s.k]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, s.w))
		}
	}
	line := fmt.Sprintf("Daily portfolio review: %d position%s (%s)", r.Positions, plural(r.Positions), strings.Join(parts, ", "))
	switch {
	case r.Escalated > 0:
		line += fmt.Sprintf("; %d deep dive%s queued", r.Escalated, plural(r.Escalated))
	default:
		line += "; no deep dive queued"
	}
	if r.Waiting > 0 {
		line += fmt.Sprintf(", %d waiting for the following days", r.Waiting)
	}
	if r.Ideas > 0 {
		line += fmt.Sprintf("; %d new idea%s in Portfolio ideas", r.Ideas, plural(r.Ideas))
	}
	return line + "."
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// queueNote queues the position's note, or points a note still waiting in
// the queue (from a day the worker did not reach it) at today's item, so a
// position never has two notes queued.
func queueNote(ctx context.Context, pool *pgxpool.Pool, rid, itemID, sid string) error {
	b, _ := json.Marshal(map[string]any{"review_id": rid, "review_item_id": itemID, "subject_id": sid, "reason": "daily review"})
	var jid string
	err := pool.QueryRow(ctx, `update jobs set subject = $2 where id = (select id from jobs where kind = 'position_note' and subject_id = $1
		and status = 'queued' order by created_at limit 1) returning id::text`, sid, b).Scan(&jid)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id) values ('position_note', $1, 1, $2) returning id::text`, b, sid).Scan(&jid)
	}
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `update portfolio_review_items set note_job_id = $2 where id = $1`, itemID, jid)
	return err
}

func pendingSet(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `select subject_id::text from portfolio_escalations where status = 'pending'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			out[s] = true
		}
	}
	return out, rows.Err()
}

// ProcessEscalations settles the escalation queue: an escalation whose
// research has landed is done, one for a position no longer held (or a job
// that failed) is dropped, then the pending ones are queued as deep dives,
// oldest first, while today's cap (cap deep dives a day, counted from what
// the review queued since midnight UTC) and the Deep research budget have
// room and research can start at all. Returns the subjects queued now, how
// many still wait, and why the rest wait when something held them.
func ProcessEscalations(ctx context.Context, pool *pgxpool.Pool, cap int, now time.Time) ([]string, int, string, error) {
	// A held asset keeps its locked trade thesis: what a broken, tripping or
	// out of date thesis once asked for is not researched any more.
	if _, err := pool.Exec(ctx, `update portfolio_escalations set status = 'dropped', closed_at = now(), closed_why = 'a held asset keeps its locked trade thesis'
		where status = 'pending' and reason in ('thesis_broken', 'thesis_tripping', 'thesis_out_of_date')`); err != nil {
		return nil, 0, "", err
	}
	if _, err := pool.Exec(ctx, `update portfolio_escalations e set status = 'done', closed_at = now(), closed_why = 'research landed'
		where e.status in ('pending', 'queued') and exists (select 1 from reports r where r.subject_id = e.subject_id and r.created_at > e.created_at)`); err != nil {
		return nil, 0, "", err
	}
	if _, err := pool.Exec(ctx, `update portfolio_escalations e set status = 'dropped', closed_at = now(), closed_why = 'no longer held'
		where e.status = 'pending' and not exists (select 1 from portfolio_positions p where p.subject_id = e.subject_id and p.status = 'open' and p.qty > 0)`); err != nil {
		return nil, 0, "", err
	}
	if _, err := pool.Exec(ctx, `update portfolio_escalations e set status = 'dropped', closed_at = now(), closed_why = 'the deep dive ' || j.status
		from jobs j where e.status = 'queued' and j.id = e.job_id and j.status in ('failed', 'cancelled', 'parked')`); err != nil {
		return nil, 0, "", err
	}
	day := now.UTC().Truncate(24 * time.Hour)
	var used int
	if err := pool.QueryRow(ctx, `select count(*) from portfolio_escalations where queued_at >= $1 and job_id is not null and closed_why is distinct from 'already open'`, day).Scan(&used); err != nil {
		return nil, 0, "", err
	}
	left := cap - used
	held := ""
	var per *float64
	if q, err := settings.DeepDiveCostFor(ctx, pool, "stock"); err == nil && q.USD != nil {
		f, _ := q.USD.Float64()
		per = &f
	}
	fits := -1
	rb := ReadResearchBudget(ctx, pool, nil)
	if per != nil {
		d := decFromFloat(*per)
		rb = ReadResearchBudget(ctx, pool, &d)
		fits = rb.Fits
	}
	switch {
	case left <= 0:
		held = fmt.Sprintf("today's limit of %d deep dive%s is reached", cap, plural(cap))
	case rb.Halted:
		held = "the kill switch or Pause everything is on"
	case rb.Paused:
		held = "Deep research is paused"
	case rb.Spent:
		held = "today's Deep research budget is spent"
	case settings.AllOff(ctx, pool):
		held = "every AI service is off"
	case fits == 0:
		held = "the Deep research budget has no room for another deep dive today"
	}
	var queued []string
	if held == "" {
		rows, err := pool.Query(ctx, `select e.id::text, e.subject_id::text, e.reason from portfolio_escalations e where e.status = 'pending' order by e.created_at, e.id`)
		if err != nil {
			return nil, 0, "", err
		}
		type esc struct{ id, sid, reason string }
		var pend []esc
		for rows.Next() {
			var e esc
			if rows.Scan(&e.id, &e.sid, &e.reason) == nil {
				pend = append(pend, e)
			}
		}
		rows.Close()
		for _, e := range pend {
			if left <= 0 || fits == 0 {
				if left <= 0 {
					held = fmt.Sprintf("today's limit of %d deep dive%s is reached", cap, plural(cap))
				} else {
					held = "the Deep research budget has no room for another deep dive today"
				}
				break
			}
			open, err := OpenDeepDive(ctx, pool, e.sid)
			if err != nil {
				return nil, 0, "", err
			}
			if open != nil {
				if _, err := pool.Exec(ctx, `update portfolio_escalations set status = 'queued', queued_at = now(), job_id = $2, closed_why = 'already open' where id = $1`, e.id, open.ID); err != nil {
					return nil, 0, "", err
				}
				continue
			}
			var jid, name string
			err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id)
					select 'research', jsonb_build_object('kind', s.kind, 'chain', s.chain, 'identifier', s.identifier, 'name', s.name, 'url', s.url,
					       'trigger', $2::text, 'reason', $3::text), 2, s.id
					from subjects s where s.id = $1 returning id::text, (select coalesce(symbol, name, identifier, '') from subjects where id = $1)`,
					e.sid, TriggerReview, e.reason).Scan(&jid, &name); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `update portfolio_escalations set status = 'queued', queued_at = now(), job_id = $2 where id = $1`, e.id, jid)
				return err
			})
			if err != nil {
				return nil, 0, "", err
			}
			events.EmitAs(ctx, pool, events.ActorScheduler, "", "research.queued", "subject", e.sid, map[string]any{
				"subject": name, "job_id": jid, "trigger": TriggerReview, "reason": e.reason, "kind": DeepDiveKind})
			queued = append(queued, e.sid)
			left--
			if fits > 0 {
				fits--
			}
		}
	}
	var waiting int
	if err := pool.QueryRow(ctx, `select count(*) from portfolio_escalations where status = 'pending'`).Scan(&waiting); err != nil {
		return nil, 0, "", err
	}
	if waiting == 0 {
		held = ""
	}
	return queued, waiting, held, nil
}

func decFromFloat(f float64) decimal.Decimal { return decimal.NewFromFloat(f) }

// ---- the schedule ----

// ReviewPass is one scheduled pass: nothing while the switch is off, the
// kill switch or a pause is on.
func ReviewPass(ctx context.Context, pool *pgxpool.Pool) error {
	if !knobs.Bool(ctx, pool, ReviewKnob) {
		return nil
	}
	if killSwitchOn(ctx, pool) {
		logf("review: kill switch on, no review")
		return nil
	}
	res, err := RunReview(ctx, pool, "schedule", time.Now())
	if err != nil {
		if errors.Is(err, ErrKillSwitch) || errors.Is(err, ErrConflict) {
			logf("review: skipped: %v", err)
			return nil
		}
		logf("review: %v", err)
		return err
	}
	logf("review: %s", res.Line)
	return nil
}

// reviewLoop runs the pass daily at schedule_portfolio_review.
func reviewLoop(ctx context.Context, pool *pgxpool.Pool) {
	loops.DailyAt(ctx, pool, ReviewLoopName, knobs.SlotOf(pool, "schedule_portfolio_review", ReviewHour, ReviewMinute),
		func(ctx context.Context) (time.Time, bool) {
			var t *time.Time
			if err := pool.QueryRow(ctx, `select max(started_at) from portfolio_reviews where trigger = 'schedule'`).Scan(&t); err != nil || t == nil {
				return time.Time{}, false
			}
			return t.UTC(), true
		},
		func(ctx context.Context, _ time.Time) error { return ReviewPass(ctx, pool) })
}
