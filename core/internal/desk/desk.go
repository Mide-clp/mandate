// Package desk is the coin desk's read side: GET /api/coin/{q} (one coin's
// page, all four tabs), GET /api/changed (what changed at the last daily
// check across the coins with notes) and GET /api/search (the lookup's list).
//
// One coin page, two stores. A note written by the thesis engine
// (internal/thesis) carries its conditions' weights, persistence and every
// check in thesis_event; a note written before it carries its conditions
// and their daily readings in analyst_reading. Both are read here into one
// shape, and nothing either store does not hold is filled in: a field with
// no data stays empty and the page says so.
//
// Every sentence that tells a change of state is composed here, in code,
// from the stored checks. Nothing on this side calls an AI model, and no
// read costs a CoinGecko call beyond what the coin page itself spends
// (internal/coinpage, on its own daily allowance).
package desk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
)

// States of a coin page.
const (
	StateReady     = "ready"      // a note
	StateWriting   = "writing"    // no note yet, one is being written
	StateLimit     = "limit"      // no note, and no new note until 00:00 UTC
	StateThin      = "thin"       // too few facts to write a note
	StateNone      = "none"       // no note yet
	StateStopped   = "stopped"    // no note, and the last try at one did not finish
	StateDead      = "dead"       // fails the market or listing rule: not researched
	StateNotFound  = "not_found"  // no Solana coin by that name or address
	StateNotSolana = "not_solana" // a coin, not on Solana
)

// Condition states as the page prints them.
const (
	Holds   = "holds"   // Within limit
	Out     = "out"     // Outside its limit
	Broken  = "broken"  // Broken
	Unknown = "unknown" // Could not check
)

// LimitLine is the one neutral line a page prints at a limit.
const LimitLine = "Mandate has reached today's limit for new notes. More at 00:00 UTC."

// Num is a number with its words.
type Num struct {
	Value   float64 `json:"value"`
	Display string  `json:"display"`
	// AsOf is when the figure was read (a coin's price only).
	AsOf *time.Time `json:"as_of,omitempty"`
}

// Gap is a coin's change against its benchmark, in points.
type Gap struct {
	Points    float64 `json:"points"`
	Words     string  `json:"words"`
	Benchmark string  `json:"benchmark"`
}

// Claim is one sentence of a case with the fact numbers it cites.
type Claim struct {
	Text  string `json:"text"`
	Facts []int  `json:"facts"`
}

// Result is a call's 7-day result.
type Result struct {
	Right  bool      `json:"right"`
	Came   string    `json:"came"`
	Points float64   `json:"points"`
	Words  string    `json:"words"` // "JUP ended the week 6.4% ahead of SOL"
	At     time.Time `json:"at"`
}

// Call is the note's call.
type Call struct {
	Benchmark        string     `json:"benchmark"`
	Said             string     `json:"said"`
	SaidWords        string     `json:"said_words"`
	Confidence       int        `json:"confidence"`
	ConfidenceBefore *int       `json:"confidence_before"`
	BandPoints       float64    `json:"band_points"`
	DueAt            *time.Time `json:"due_at"`
	Result           *Result    `json:"result"`
	Stands           bool       `json:"stands"`
	OffSince         *time.Time `json:"off_since"`
}

// Note is the note on the page.
type Note struct {
	ID          int64      `json:"id"`
	Version     int        `json:"version"`
	Engine      bool       `json:"engine"` // written by the thesis engine
	WrittenAt   *time.Time `json:"written_at"`
	Headline    string     `json:"headline"`
	Call        *Call      `json:"call"`
	CaseFor     []Claim    `json:"case_for"`
	CaseAgainst []Claim    `json:"case_against"`
	WhatChanged []string   `json:"what_changed"`
}

// TrendPoint is one daily number of a fact.
type TrendPoint struct {
	At    time.Time `json:"at"`
	Value float64   `json:"value"`
}

// Fact is one numbered fact.
type Fact struct {
	N            int          `json:"n"`
	ID           int64        `json:"id"` // the stored fact, for its source panel (0: a reading with no stored fact)
	Key          string       `json:"key"`
	Group        string       `json:"group"` // news, market, social, holders, liquidity, safety
	Label        string       `json:"label"`
	Display      string       `json:"display"`
	Sub          string       `json:"sub,omitempty"`
	Source       string       `json:"source"`
	Where        string       `json:"where,omitempty"`
	AsOf         *time.Time   `json:"as_of"`
	ResponseHash string       `json:"response_hash,omitempty"`
	Used         []string     `json:"used"` // for, against, cond:N
	Trend        []TrendPoint `json:"trend"`
	measure      string
	value        *float64
	text         string
}

// Level is one check tile.
type Level struct {
	Level  string `json:"level"` // ok, watch, risk, unknown
	Reason string `json:"reason"`
}

// Missing is one fact Mandate could not check.
type Missing struct {
	Group  string `json:"group"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

// News is one article the note's research read. It has no number: no claim
// may cite it.
type News struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Publisher string `json:"publisher,omitempty"`
	Published string `json:"published,omitempty"`
}

// Check is one daily check of a condition.
type Check struct {
	At      time.Time `json:"at"`
	Value   *float64  `json:"value"`
	Display string    `json:"display"`
	State   string    `json:"state"`
	Streak  int       `json:"streak"`
	Reason  string    `json:"reason,omitempty"`
}

// Condition is one thing that would prove the note wrong.
type Condition struct {
	N             int        `json:"n"`
	ID            int64      `json:"id,omitempty"` // the note's condition
	Text          string     `json:"text"`
	Limit         *float64   `json:"limit"`
	LimitText     string     `json:"limit_text"`
	Kind          string     `json:"kind"`     // counted or event
	Severity      string     `json:"severity"` // fatal, structural, watch, or "" (an earlier note gave none)
	Weight        string     `json:"weight"`
	BreachMeans   string     `json:"breach_means"`
	ValueAtFreeze *float64   `json:"value_at_freeze"`
	AtFreeze      string     `json:"at_freeze"`
	Persistence   int        `json:"persistence"`
	Fact          *int       `json:"fact"`
	State         string     `json:"state"`
	Streak        int        `json:"streak"`
	TripCount     int        `json:"trip_count"`
	Now           string     `json:"now"`
	ChangedAt     *time.Time `json:"changed_at"`
	FirstTripAt   *time.Time `json:"first_trip_at"`
	BrokenAt      *time.Time `json:"broken_at"`
	Sources       []string   `json:"sources"`
	Checks        []Check    `json:"checks"`
	unit          string
	factIDs       []int64
}

// Event is one change of state, in words.
type Event struct {
	At        time.Time `json:"at"`
	Condition int       `json:"condition"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	State     string    `json:"state"`
	Head      string    `json:"head"`
	Text      string    `json:"text"`
}

// Change is one row of "Changed since yesterday".
type Change struct {
	Coin      string    `json:"coin"`
	CoinID    string    `json:"coin_id"`
	State     string    `json:"state"`
	Head      string    `json:"head"`
	Text      string    `json:"text"`
	Condition int       `json:"condition"`
	Href      string    `json:"href"`
	At        time.Time `json:"at"`
}

// Version is one note on the coin, for Past calls.
type Version struct {
	Version          int        `json:"version"`
	NoteID           int64      `json:"note_id"`
	WrittenAt        *time.Time `json:"written_at"`
	Said             string     `json:"said"`
	SaidWords        string     `json:"said_words"`
	Confidence       int        `json:"confidence"`
	ConfidenceBefore *int       `json:"confidence_before"`
	Result           *Result    `json:"result"`
	DueAt            *time.Time `json:"due_at"`
	WhatChanged      []string   `json:"what_changed"`
	Current          bool       `json:"current"`
}

// Coin is GET /api/coin/{q}.
type Coin struct {
	State     string `json:"state"`
	Q         string `json:"q"`
	ID        string `json:"id"`
	Symbol    string `json:"symbol"`
	Name      string `json:"name"`
	Mint      string `json:"mint"`
	Line      string `json:"line,omitempty"` // the one neutral line at a limit
	Price     *Num   `json:"price"`
	VsBench7d *Gap   `json:"vs_bench_7d"`
	// SoFar is how the coin has done against the note's benchmark since
	// the note was written: Points (ahead is positive) after Day whole
	// days (0 on the day it was written, at most the call's 7).
	SoFar   *SoFar           `json:"so_far,omitempty"`
	Note    *Note            `json:"note"`
	Facts   []Fact           `json:"facts"`
	FactsAt *time.Time       `json:"facts_at"`
	Checks  map[string]Level `json:"checks"`
	XSearch *string          `json:"x_search"`
	News    []News           `json:"news"`
	// NewsReadAt is when Mandate last read the news on the coin on its own
	// schedule (null: not read yet).
	NewsReadAt  *time.Time  `json:"news_read_at"`
	Missing     []Missing   `json:"missing"`
	Conditions  []Condition `json:"conditions"`
	Events      []Event     `json:"events"`
	Changed     []Change    `json:"changed"`
	Versions    []Version   `json:"versions"`
	LastCheckAt *time.Time  `json:"last_check_at"`
	DailyChecks int         `json:"daily_checks"`
	RecordSince *time.Time  `json:"record_since"`
	CheckHour   int         `json:"check_hour"`
	// CheckedDaily says whether the note's conditions are in the daily
	// check now: its call is still running, or someone still has the coin
	// (notes.DB.InDailyCheck). False: they were last read at LastCheckAt
	// and no next check is promised.
	CheckedDaily bool `json:"checked_daily"`
	// ResearchAt is when the coin's research, shared by everyone who opens
	// it, was last written; NextUpdateAt is when Mandate next reads its
	// conditions again on its own schedule. Opening the page changes
	// neither.
	ResearchAt   *time.Time `json:"research_at"`
	NextUpdateAt *time.Time `json:"next_update_at"`
	WritingSince *time.Time `json:"writing_since,omitempty"`
	FactsBase    string     `json:"facts_base"`
	// Researchable is false for a coin that fails the holdings rules'
	// listing or market rule (state dead); Rule says which (market or
	// delisted), with its two numbers and the thresholds.
	Researchable bool                `json:"researchable"`
	Rule         string              `json:"rule,omitempty"`
	Trades24h    *int                `json:"trades_24h,omitempty"`
	PoolUSD      *float64            `json:"pool_usd,omitempty"`
	Rules        *holdingrules.Rules `json:"rules,omitempty"`

	// The research engine's report on the coin (internal/research), each
	// part only when the report holds it: the three ways the period could
	// go, the risks, what it could not find out, the deep dive it came
	// from, and the questions asked about the coin. Researching is true
	// while a deep dive on it is queued or running.
	Ways          []research.Way  `json:"ways,omitempty"`
	Risks         []research.Risk `json:"risks,omitempty"`
	OpenQuestions []string        `json:"open_questions,omitempty"`
	Dive          *research.Dive  `json:"dive,omitempty"`
	Asks          *[]research.Ask `json:"asks,omitempty"` // [] once the engine's list is read
	Researching   bool            `json:"researching,omitempty"`
	// ResearchedAgain is set when the coin was researched again because a
	// condition of its note broke: when, and one line on what came of it.
	ResearchedAgain *research.Again `json:"researched_again,omitempty"`
	// Research is the coin's ids in the research engine, once it is there:
	// its full research is /research/coin/{subject_id}, its newest deep
	// dive /research/deep-dive/{bundle_id}.
	Research *research.IDs `json:"research,omitempty"`
}

// Research is the research engine as the coin page sees it
// (internal/research.Seam).
//
// Opening a coin never sends it to the engine: research in depth starts only
// when a signed-in wallet presses Research it now (Starter.StartDive).
type Research interface {
	// Report is the engine's research on a coin it was sent.
	Report(ctx context.Context, mint, sym string) (research.Report, bool)
}

// SoFar is the coin against its benchmark since the note.
type SoFar struct {
	Points    float64 `json:"points"`
	Words     string  `json:"words"`
	Benchmark string  `json:"benchmark"`
	Day       int     `json:"day"`
	Of        int     `json:"of"`
}

// Service builds coin desks.
type Service struct {
	Pool *pgxpool.Pool
	// Mine are the coins a request's person brought (the signed-in
	// wallet's, the wallet in view's); nil: none.
	Mine  func(r *http.Request) []string
	Coins *coinpage.Service
	// Limited says whether no new note may start before 00:00 UTC (the
	// notes' daily count or AI allowance is used). Nil: never.
	Limited func(context.Context) bool
	// CheckHour is the hour (UTC) the daily check starts.
	CheckHour int
	// Stopped says whether the coin's last try at a note ended with no note
	// (nil: never).
	Stopped func(ctx context.Context, mint string) bool
	// Renew starts the coin's next note once its call has ended, inside the
	// notes' limits, and says whether one was started (notes.Service.Renew).
	// Nil: opening a coin starts nothing.
	Renew func(ctx context.Context, mint string) bool
	// PriceNow reads a coin's price when it has no note, with the time it
	// was read (nil: no price).
	PriceNow func(ctx context.Context, mint string) (float64, time.Time, bool)
	// Market reads a coin's listing and market for the holdings rules
	// (ok false: it could not be read, and the coin is not judged dead).
	Market func(ctx context.Context, mint string) (holdingrules.Coin, bool)
	// Rules are the holdings rules; zero: those in force (holdingrules.Current).
	Rules holdingrules.Rules
	// Research is the research engine; nil: no research is sent or shown.
	Research Research
	Now      func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// knownName names a coin its page could not: CoinGecko's Solana list, the
// coin's own gathered facts, then any wallet's read that held it. Empty
// when none knows it.
func (s *Service) knownName(ctx context.Context, mint, name string) (string, string) {
	if sym, n := s.Named(ctx, mint); sym != "" {
		return sym, orName(name, n)
	}
	if s.Pool == nil {
		return "", name
	}
	var sym, n string
	if s.Pool.QueryRow(ctx, `select coalesce(nullif(pack->>'symbol', ''), symbol, ''), coalesce(nullif(pack->>'name', ''), name, '')
		from mandate.coin_research where mint = $1`, mint).Scan(&sym, &n) == nil && sym != "" {
		return sym, orName(name, n)
	}
	if s.Pool.QueryRow(ctx, `select symbol, name from mandate.analyst_holding where mint = $1 and symbol <> '' order by read_at desc limit 1`, mint).Scan(&sym, &n) == nil && sym != "" {
		return sym, orName(name, n)
	}
	return "", name
}

func orName(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ErrSource means a source could not be read while finding the coin.
var ErrSource = coinpage.ErrSource

// MinFacts is the fewest facts a note is written from; fewer is "thin".
const MinFacts = 3

func empty(c *Coin) {
	c.Facts, c.Missing, c.Conditions, c.Events, c.Changed, c.Versions, c.News = []Fact{}, []Missing{}, []Condition{}, []Event{}, []Change{}, []Version{}, []News{}
	c.Checks = map[string]Level{}
}

// Coin builds the desk for q (a ticker or a mint).
func (s *Service) Coin(ctx context.Context, q string) (Coin, error) {
	base, err := s.Coins.Page(ctx, q)
	out := Coin{Q: strings.TrimSpace(q), CheckHour: s.CheckHour}
	empty(&out)
	if err != nil {
		return out, err
	}
	out.ID, out.Mint, out.Symbol, out.Name, out.FactsBase = base.Mint, base.Mint, base.Symbol, base.Name, base.FactsBase
	if out.Symbol == "" && out.Mint != "" {
		out.Symbol, out.Name = s.knownName(ctx, out.Mint, out.Name)
	}
	sym := out.Symbol
	if sym == "" {
		sym = notes.ShortAddress(out.Mint)
	}
	switch base.State {
	case coinpage.StateNotFound:
		out.State = StateNotFound
		return out, nil
	case coinpage.StateNotSolana:
		out.State = StateNotSolana
		return out, nil
	}
	if base.Since != nil && base.Since.TokenNow > 0 {
		out.Price = &Num{Value: base.Since.TokenNow, Display: price(base.Since.TokenNow), AsOf: readAt(base.Since.At)}
	} else if s.PriceNow != nil && out.Mint != "" {
		if v, at, ok := s.PriceNow(ctx, out.Mint); ok && v > 0 {
			out.Price = &Num{Value: v, Display: price(v), AsOf: readAt(at)}
		}
	}
	out.VsBench7d = s.vsBench(ctx, out.Mint, base)
	out.RecordSince = s.recordSince(ctx, out.Mint)

	out.Researchable = true
	if base.State != coinpage.StateNote || base.Note == nil {
		out.State = StateNone
		if !base.Writing && s.dead(ctx, &out, sym) {
			return out, nil
		}
		switch {
		case base.Writing:
			out.State, out.WritingSince = StateWriting, base.WritingSince
		case s.Limited != nil && s.Limited(ctx):
			out.State, out.Line = StateLimit, LimitLine
		}
		s.measureFacts(ctx, &out, base)
		if out.State == StateNone && len(out.Facts) < MinFacts && base.MeasuresFrom != "" {
			out.State = StateThin
		}
		if out.State == StateNone && s.Stopped != nil && s.Stopped(ctx, out.Mint) {
			out.State = StateStopped
		}
		next := nextDaily(s.now(), s.CheckHour)
		out.NextUpdateAt = &next
		s.shared(ctx, &out)
		out.Checks = levels(sym, out.Facts, nil, nil)
		s.newsLevel(&out, sym)
		groupGaps(&out)
		s.research(ctx, &out, sym)
		return out, nil
	}

	out.State = StateReady
	// a new note being written while the latest one still shows
	if base.Writing {
		out.WritingSince = base.WritingSince
	}
	n := base.Note
	if base.Since != nil && n.WrittenAt != nil {
		d := int(s.now().Sub(*n.WrittenAt).Hours() / 24)
		d = max(0, min(d, notes.HorizonDays))
		out.SoFar = &SoFar{Points: base.Since.Points, Words: base.Since.Words, Benchmark: base.Since.Benchmark, Day: d, Of: notes.HorizonDays}
	}
	th, err := s.thesisOf(ctx, n.ID)
	if err != nil {
		return out, err
	}
	facts, byID, err := s.noteFacts(ctx, n, out.Mint)
	if err != nil {
		return out, err
	}
	out.Facts = facts
	conds, err := s.conditions(ctx, n, base.ConditionIDs, th, byID)
	if err != nil {
		return out, err
	}
	out.Conditions = conds
	note := &Note{ID: n.ID, Engine: th != nil, WrittenAt: n.WrittenAt, CaseFor: claims(n.CaseTokens, byID), CaseAgainst: claims(n.AgainstTokens, byID)}
	if th != nil {
		note.Headline = th.headline
	}
	markUsed(out.Facts, note, conds)
	s.trends(ctx, &out)
	out.Events = events(conds)
	out.LastCheckAt, out.DailyChecks = lastCheck(conds)
	out.Changed = changedOf(sym, out.Mint, out.Events, out.LastCheckAt, s.now())
	if note.Call, err = s.call(ctx, n, conds); err != nil {
		return out, err
	}
	if out.Versions, err = s.versions(ctx, out.Mint, sym, n.ID); err != nil {
		return out, err
	}
	for _, v := range out.Versions {
		if v.Current {
			note.Version, note.WhatChanged = v.Version, v.WhatChanged
		}
	}
	out.Note = note
	out.ResearchAt = n.WrittenAt
	// the next daily check, only for a note that is in it
	if out.CheckedDaily = (notes.DB{Pool: s.Pool}).InDailyCheck(ctx, out.Mint, n.WrittenAt, s.now()); out.CheckedDaily {
		next := nextDaily(s.now(), s.CheckHour)
		out.NextUpdateAt = &next
	}
	out.FactsAt = factsAt(out.Facts, th)
	if th != nil {
		out.News = th.news
	}
	s.shared(ctx, &out)
	out.Missing = s.missing(out.Facts, th)
	out.Checks = levels(sym, out.Facts, conds, th)
	s.newsLevel(&out, sym)
	groupGaps(&out)
	s.research(ctx, &out, sym)
	return out, nil
}

// research adds the engine's report to the page when there is one. It sends
// nothing: opening a coin starts no research.
func (s *Service) research(ctx context.Context, out *Coin, sym string) {
	if s.Research == nil || out.Mint == "" {
		return
	}
	r, ok := s.Research.Report(ctx, out.Mint, sym)
	if !ok {
		return
	}
	out.Researching, out.Ways, out.Risks, out.OpenQuestions, out.Dive = r.Researching, r.Ways, r.Risks, r.OpenQuestions, r.Dive
	out.ResearchedAgain = r.Again
	if r.SubjectID != "" {
		out.Research = &research.IDs{SubjectID: r.SubjectID, BundleID: r.BundleID}
	}
	if r.Asks != nil {
		a := r.Asks
		out.Asks = &a
	}
}

// dead applies the holdings rules' listing and market rules to a coin with
// no note (a coin entered on its own skips the value rule). A coin that
// fails is not researched: state dead, with the rule, its two numbers,
// the thresholds and one line.
func (s *Service) dead(ctx context.Context, out *Coin, sym string) bool {
	if s.Market == nil || out.Mint == "" {
		return false
	}
	c, ok := s.Market(ctx, out.Mint)
	if !ok {
		return false
	}
	r := s.Rules
	if r == (holdingrules.Rules{}) {
		r = holdingrules.Current()
	}
	v := r.Market(c)
	if v.Researched() {
		return false
	}
	out.State, out.Researchable, out.Rule, out.Trades24h, out.PoolUSD, out.Rules = StateDead, false, v.Code, c.Trades24h, c.PoolUSD, &r
	why := "it has no live market"
	if v.Code == holdingrules.Unlisted {
		why = "it is no longer listed"
	}
	out.Line = fmt.Sprintf("Mandate does not research %s: %s.", sym, why)
	return true
}

// recordSince is when Mandate wrote its first note on the coin.
func (s *Service) recordSince(ctx context.Context, mint string) *time.Time {
	var at *time.Time
	if err := s.Pool.QueryRow(ctx, `select min(written_at) from mandate.analyst_note where mint = $1 and status = 'ready'`, mint).Scan(&at); err != nil || at == nil {
		return nil
	}
	t := at.UTC()
	return &t
}

// vsBench is the coin's last 7 days against SOL, from the daily collection.
func (s *Service) vsBench(ctx context.Context, mint string, base coinpage.Page) *Gap {
	var v float64
	err := s.Pool.QueryRow(ctx, `select value from mandate.collect_reading where network = 'solana' and address = $1 and pool = ''
		and measure = 'price_vs_sol_7d' and value is not null order by day desc limit 1`, mint).Scan(&v)
	if err != nil {
		return nil
	}
	return &Gap{Points: v, Words: coinpage.SinceWords(v, notes.Benchmark), Benchmark: notes.Benchmark}
}

func price(v float64) string {
	switch {
	case v >= 1000:
		return "$" + commas(v)
	case v >= 1:
		return fmt.Sprintf("$%.2f", v)
	case v >= 0.01:
		return fmt.Sprintf("$%.4f", v)
	}
	return "$" + strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.10f", v), "0"), ".")
}

func commas(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String() + "." + frac
}

// lastCheck is the newest daily check across the conditions and how many
// days were checked.
func lastCheck(conds []Condition) (*time.Time, int) {
	var last *time.Time
	days := map[string]bool{}
	for _, c := range conds {
		for _, k := range c.Checks {
			days[k.At.Format("2006-01-02")] = true
			if last == nil || k.At.After(*last) {
				t := k.At
				last = &t
			}
		}
	}
	return last, len(days)
}

// call is the note's call with its result and whether it still stands.
func (s *Service) call(ctx context.Context, n *notes.NoteOut, conds []Condition) (*Call, error) {
	if n.Call == nil {
		return nil, nil
	}
	c := &Call{Benchmark: n.Call.Benchmark, Said: n.Call.Said, SaidWords: n.Call.SaidWords, Confidence: n.Call.Confidence, BandPoints: n.Call.BandPoints, Stands: true}
	if n.WrittenAt != nil {
		due := n.WrittenAt.UTC().Add(time.Duration(notes.HorizonDays) * 24 * time.Hour)
		c.DueAt = &due
	}
	for _, k := range conds {
		if k.Severity == "fatal" && k.State == Broken && k.BrokenAt != nil {
			if c.Stands || k.BrokenAt.Before(*c.OffSince) {
				t := *k.BrokenAt
				c.OffSince = &t
			}
			c.Stands = false
		}
	}
	r, err := s.result(ctx, n.ID, symOf(n.Token), c.Benchmark)
	if err != nil {
		return nil, err
	}
	c.Result = r
	return c, nil
}

func symOf(t notes.Token) string {
	if t.Symbol != "" {
		return strings.ToUpper(t.Symbol)
	}
	return notes.ShortAddress(t.Mint)
}

// result is a note's stored 7-day result, or nil.
func (s *Service) result(ctx context.Context, noteID int64, sym, bench string) (*Result, error) {
	var r Result
	err := s.Pool.QueryRow(ctx, `select is_right, came, gap_points::float8, graded_at from mandate.analyst_grade where note_id = $1`, noteID).
		Scan(&r.Right, &r.Came, &r.Points, &r.At)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if bench == "" {
		bench = notes.Benchmark
	}
	r.At = r.At.UTC()
	r.Words = fmt.Sprintf("%s ended the week %s", sym, coinpage.SinceWords(r.Points, bench))
	return &r, nil
}

// versions lists every note on the coin, oldest first, each with what
// changed from the one before it.
func (s *Service) versions(ctx context.Context, mint, sym string, current int64) ([]Version, error) {
	rows, err := s.Pool.Query(ctx, `select id, written_at, coalesce(call, 'null')
		from mandate.analyst_note where mint = $1 and status = 'ready' order by written_at, id limit 50`, mint)
	if err != nil {
		return nil, err
	}
	type raw struct {
		v    Version
		call []byte
	}
	var rs []raw
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.v.NoteID, &r.v.WrittenAt, &r.call); err != nil {
			rows.Close()
			return nil, err
		}
		rs = append(rs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []Version{}
	var prevKeys map[string]bool
	var prev *Version
	for i, r := range rs {
		v := r.v
		v.Version = i + 1
		v.Current = v.NoteID == current
		v.WhatChanged = []string{}
		var call notes.CanonicalCall
		if err := jsonUnmarshal(r.call, &call); err == nil {
			v.Said, v.Confidence = call.Said, call.Confidence
			v.SaidWords = notes.SaidWords(call.Said, call.Benchmark)
		}
		if v.WrittenAt != nil {
			due := v.WrittenAt.UTC().Add(time.Duration(notes.HorizonDays) * 24 * time.Hour)
			v.DueAt = &due
		}
		res, err := s.result(ctx, v.NoteID, sym, benchOf(r.call))
		if err != nil {
			return nil, err
		}
		v.Result = res
		keys, err := s.conditionKeys(ctx, v.NoteID)
		if err != nil {
			return nil, err
		}
		if prev != nil {
			v.WhatChanged = whatChanged(*prev, v, prevKeys, keys)
		}
		prevKeys = keys
		out = append(out, v)
		prev = &out[len(out)-1]
	}
	return out, nil
}

func benchOf(raw []byte) string {
	var call notes.CanonicalCall
	if jsonUnmarshal(raw, &call) == nil {
		return call.Benchmark
	}
	return ""
}

func (s *Service) conditionKeys(ctx context.Context, noteID int64) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `select measure, op from mandate.analyst_condition where note_id = $1`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var m, op string
		if err := rows.Scan(&m, &op); err != nil {
			return nil, err
		}
		out[m+" "+op] = true
	}
	return out, rows.Err()
}

// whatChanged says in three short lines what changed between two versions:
// the call, how sure, and the conditions kept, dropped and added.
func whatChanged(a, b Version, ak, bk map[string]bool) []string {
	var out []string
	switch {
	case a.Said == b.Said && b.SaidWords != "":
		out = append(out, fmt.Sprintf("The call is the same: %s.", lowerFirst(b.SaidWords)))
	case b.SaidWords != "" && a.SaidWords != "":
		out = append(out, fmt.Sprintf("The call changed: %s before, %s now.", lowerFirst(a.SaidWords), lowerFirst(b.SaidWords)))
	}
	if a.Confidence == b.Confidence {
		out = append(out, fmt.Sprintf("How sure: %d, the same as before.", b.Confidence))
	} else {
		out = append(out, fmt.Sprintf("How sure: %d before, %d now.", a.Confidence, b.Confidence))
	}
	var kept, dropped, added int
	for k := range ak {
		if bk[k] {
			kept++
		} else {
			dropped++
		}
	}
	for k := range bk {
		if !ak[k] {
			added++
		}
	}
	switch {
	case dropped == 0 && added == 0 && kept > 0:
		out = append(out, fmt.Sprintf("Conditions: all %d kept.", kept))
	default:
		var parts []string
		if kept > 0 {
			parts = append(parts, fmt.Sprintf("%d kept", kept))
		}
		if dropped > 0 {
			parts = append(parts, fmt.Sprintf("%d dropped", dropped))
		}
		if added > 0 {
			parts = append(parts, fmt.Sprintf("%d added", added))
		}
		if len(parts) > 0 {
			out = append(out, "Conditions: "+joinAnd(parts)+".")
		}
	}
	return out
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	// keep a ticker or a name that starts the sentence
	if len(s) > 1 && strings.ToUpper(s[:2]) == s[:2] {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// factsAt is when the facts were gathered: the pack's build, else the
// newest fact's time.
func factsAt(fs []Fact, th *thesisRow) *time.Time {
	if th != nil && th.packAt != nil {
		return th.packAt
	}
	var at *time.Time
	for _, f := range fs {
		if f.AsOf != nil && (at == nil || f.AsOf.After(*at)) {
			t := *f.AsOf
			at = &t
		}
	}
	return at
}

// sortChanges orders change rows worst first: broken, outside its limit,
// could not check, a fact that moved, back within its limit; then newest.
func sortChanges(cs []Change) {
	rank := map[string]int{Broken: 0, Out: 1, Unknown: 2, "fact": 3, Holds: 4}
	sort.SliceStable(cs, func(i, j int) bool {
		if rank[cs[i].State] != rank[cs[j].State] {
			return rank[cs[i].State] < rank[cs[j].State]
		}
		return cs[i].At.After(cs[j].At)
	})
}

// readAt is a read time for the page, nil when it is not known.
func readAt(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC().Truncate(time.Second)
	return &u
}

// nextDaily is the next daily check after now, at hour:00 UTC.
func nextDaily(now time.Time, hour int) time.Time {
	now = now.UTC()
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.Add(24 * time.Hour)
	}
	return t
}
