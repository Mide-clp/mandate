package callrecord

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/rate"

	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/notes"
)

// Filters of the notes list.
const (
	FilterAll    = "all"
	FilterRight  = "right"
	FilterWrong  = "wrong"
	FilterBroken = "broken"
)

// Fingerprint states, as the coin page has them.
const (
	FPOnSolana = coinpage.FPOnSolana
	FPWaiting  = coinpage.FPWaiting
	FPNone     = coinpage.FPNone
)

// Counts are the Record's counts, each worked out from the rows.
type Counts struct {
	Notes          int `json:"notes"`
	Conditions     int `json:"conditions"`       // under the daily check
	BrokenThisWeek int `json:"broken_this_week"` // conditions that broke in the last 7 days and are still broken
	Graded         int `json:"graded"`           // calls with a 7-day result
	Right          int `json:"right"`
	Wrong          int `json:"wrong"`
}

// DayCount is the notes written on one UTC day.
type DayCount struct {
	Day   string `json:"day"` // 2026-12-05
	Notes int    `json:"notes"`
}

// CallRow is a note's call.
type CallRow struct {
	Benchmark  string `json:"benchmark"`
	Said       string `json:"said"`
	SaidWords  string `json:"said_words"`
	Confidence int    `json:"confidence"`
}

// CondSummary is where a note's conditions stand at their last check.
type CondSummary struct {
	Total     int        `json:"total"`
	Within    int        `json:"within"`
	Close     int        `json:"close"` // outside its limit on some checks (a note the thesis engine wrote)
	Broken    int        `json:"broken"`
	Unknown   int        `json:"unknown"`
	LastBroke *time.Time `json:"last_broke_at"`
}

// PriceOut is one coin's two prices behind a result, from one stored
// answer (ResponseHash): ThenUSD nearest the note's writing and USD
// nearest 7 days later, each with its JSON path. StartUSD is the price the
// note itself stated when it was written (0: none); the result does not
// use it.
type PriceOut struct {
	USD          float64    `json:"usd"`
	At           time.Time  `json:"at"`
	JSONPath     string     `json:"json_path"`
	ThenUSD      *float64   `json:"then_usd"`
	ThenAt       *time.Time `json:"then_at"`
	ThenJSONPath *string    `json:"then_json_path"`
	StartUSD     float64    `json:"start_usd"`
	ResponseHash string     `json:"response_hash"`
}

// Result7 is a call's 7-day result.
type Result7 struct {
	Right     bool    `json:"right"`
	Came      string  `json:"came"` // ahead, behind or within
	GapPoints float64 `json:"gap_points"`
	Words     string  `json:"words"` // "6.2 points ahead of SOL"
	// Source is the one history both ends came from (coingecko_market or
	// onchain_ohlcv); SourceWords says it for the page.
	Source      string    `json:"source"`
	SourceWords string    `json:"source_words"`
	TargetAt    time.Time `json:"target_at"`
	GradedAt    time.Time `json:"graded_at"`
	Token       PriceOut  `json:"token"`
	Bench       PriceOut  `json:"benchmark"`
}

// FP is where a note's fingerprint is. It is never dated before it landed.
type FP struct {
	State     string     `json:"state"` // on_solana, waiting or none
	Signature string     `json:"signature,omitempty"`
	At        *time.Time `json:"at"`
}

// Row is one note on the Record.
type Row struct {
	ID         int64           `json:"id"`
	Coin       notes.Token     `json:"coin"`
	CoinPath   string          `json:"coin_path"`
	WrittenAt  time.Time       `json:"written_at"`
	Call       *CallRow        `json:"call"`
	Since      *coinpage.Since `json:"since"`
	Conditions CondSummary     `json:"conditions"`
	Result     *Result7        `json:"after_7_days"`
	CheckOn    string          `json:"checked_on"`        // the day the call is checked, 2026-12-12
	Waiting    string          `json:"waiting,omitempty"` // due and not checked yet: why
	Fp         FP              `json:"fingerprint"`
}

// Dot is one checked call on the Record's plot.
type Dot struct {
	ID    int64   `json:"id"`
	Coin  string  `json:"coin"`
	E7    float64 `json:"e7"`
	Right bool    `json:"right"`
}

// Out is GET /api/record.
type Out struct {
	Sentence       string     `json:"sentence"`
	Sub            string     `json:"sub"`
	RecordingSince *time.Time `json:"recording_since"` // the first note's written_at; null before the first note
	Counts         Counts     `json:"counts"`
	Rate           rate.Share `json:"rate"` // a rate only from 30 calls with a 7-day result
	RateState      string     `json:"rate_state"`
	NextCheckOn    string     `json:"next_check_on,omitempty"`
	// FirstResultsOn is the day the first note is 7 days old (2026-12-12),
	// while no call has a 7-day result; empty after, and with no note.
	FirstResultsOn string     `json:"first_results_on,omitempty"`
	FirstNotesAt   *time.Time `json:"first_notes_at,omitempty"` // before the first note: when the first batch is written
	// Before the first note, once its time has passed: how many notes are
	// being written, and whether the first ones failed (none being written).
	FirstWriting int  `json:"first_writing,omitempty"`
	FirstFailed  bool `json:"first_failed,omitempty"`
	// FirstLine, when the first notes failed and none is being written: when
	// they are expected ("on their way" while today's turned-away notes wait
	// for their one retry; else the next batch's time), or empty when no
	// time can honestly be given.
	FirstLine  string         `json:"first_line,omitempty"`
	ByDay      []DayCount     `json:"written_by_day"`
	ThirtyDays string         `json:"thirty_days"`
	Filter     string         `json:"filter"`
	Filters    map[string]int `json:"filters"`
	Notes      []Row          `json:"notes"`
	FactsBase  string         `json:"facts_base"`
	DataBy     string         `json:"data_by"`
	// Plot is every checked call as one dot, oldest first: E7 is how far
	// the coin ended from its benchmark after 7 days, in points (ahead is
	// positive), and Right whether the call was right.
	Plot []Dot `json:"plot"`
	// Wallet is the short form of the wallet the Record is scoped to: only
	// the notes on its researched coins. Empty: every note.
	Wallet string `json:"wallet,omitempty"`
}

// Record builds the Record.
type Record struct {
	Pool *pgxpool.Pool
	// Tracker gives "since then, against SOL"; nil leaves it out.
	Tracker *Tracker
	// FirstBatch is when the first notes are written (the empty state).
	FirstBatch func() time.Time
	// Batches are the start times of every batch day (the next one is when
	// notes are expected after the first ones failed); nil: none.
	Batches func() []time.Time
	Now     func() time.Time
}

func (r *Record) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

// dayWords is "5 Dec"; monthWords "5 December".
func dayWords(t time.Time) string   { return t.UTC().Format("2 Jan") }
func monthWords(t time.Time) string { return t.UTC().Format("2 January") }

// GapWords says a gap in points against a coin.
func GapWords(points float64, bench string) string { return coinpage.SinceWords(points, bench) }

// Build is the Record with the notes that match f.
func (r *Record) Build(ctx context.Context, f string) (Out, error) {
	return r.build(ctx, f, nil)
}

// ForWallet is the Record on the researched coins of a wallet's latest
// holdings read only. A wallet Mandate has not read has no notes.
func (r *Record) ForWallet(ctx context.Context, f, address string) (Out, error) {
	_, at, hs, _, err := notes.DB{Pool: r.Pool}.Holdings(ctx, notes.WalletHash(address))
	if err != nil {
		return Out{}, err
	}
	mints := []string{}
	for _, h := range hs {
		if h.Judged {
			mints = append(mints, h.Mint)
		}
	}
	out, err := r.build(ctx, f, mints)
	if err != nil {
		return out, err
	}
	out.Wallet = notes.ShortAddress(address)
	if out.Counts.Notes == 0 {
		out.FirstNotesAt, out.FirstWriting, out.FirstFailed, out.FirstLine = nil, 0, false, ""
		out.ThirtyDays = ""
		out.Sentence = "Mandate has no note on this wallet's coins yet."
		out.Sub = "Every note it writes on them is kept here, right or wrong."
		if at == nil {
			out.Sentence = "Mandate has not read this wallet."
			out.Sub = "Open the wallet to see its coins. The Record then keeps every note Mandate writes on them."
		}
	}
	return out, nil
}

// build is the Record with the notes that match f, on the coins mints
// (nil: every coin).
func (r *Record) build(ctx context.Context, f string, mints []string) (Out, error) {
	now := r.now()
	switch f {
	case FilterRight, FilterWrong, FilterBroken:
	default:
		f = FilterAll
	}
	out := Out{Filter: f, Filters: map[string]int{}, ByDay: []DayCount{}, Notes: []Row{}, Plot: []Dot{}, FactsBase: "/api/record/",
		DataBy: "Powered by CoinGecko API"}
	rows, raw, err := r.notes(ctx, mints)
	if err != nil {
		return out, err
	}
	if err := r.conditions(ctx, rows, now); err != nil {
		return out, err
	}
	if err := r.results(ctx, rows, now); err != nil {
		return out, err
	}
	if r.Tracker != nil {
		r.Tracker.Fill(ctx, rows, raw)
	}
	var c Counts
	days := map[string]int{}
	var next time.Time
	for _, x := range rows {
		c.Notes++
		c.Conditions += x.Conditions.Total
		days[x.WrittenAt.Format("2006-01-02")]++
		if x.Result != nil {
			c.Graded++
			if x.Result.Right {
				c.Right++
			} else {
				c.Wrong++
			}
		} else if d := x.WrittenAt.Add(Horizon); d.After(now) && (next.IsZero() || d.Before(next)) {
			next = d
		}
	}
	c.BrokenThisWeek, err = r.brokenThisWeek(ctx, now, mints)
	if err != nil {
		return out, err
	}
	out.Counts = c
	for d, n := range days {
		out.ByDay = append(out.ByDay, DayCount{Day: d, Notes: n})
	}
	sort.Slice(out.ByDay, func(i, j int) bool { return out.ByDay[i].Day < out.ByDay[j].Day })
	if len(rows) > 0 {
		first := rows[len(rows)-1].WrittenAt
		out.RecordingSince = &first
		out.ThirtyDays = fmt.Sprintf("No 30-day results yet. The first notes were written on %s, so none can be 30 days old before %s.",
			first.Format("2 January 2006"), first.AddDate(0, 0, 30).Format("2 January 2006"))
		if !now.Before(first.AddDate(0, 0, 30)) {
			out.ThirtyDays = "Mandate checks each call at 7 days only. It gives no 30-day results."
		}
	} else {
		out.ThirtyDays = "No 30-day results yet. No note has been written."
		if r.FirstBatch != nil {
			t := r.FirstBatch().UTC()
			out.FirstNotesAt = &t
		}
		if err := r.Pool.QueryRow(ctx, `select count(*) filter (where status = 'writing'), count(*) filter (where status = 'failed') > 0
			from mandate.analyst_note`).Scan(&out.FirstWriting, &out.FirstFailed); err != nil {
			return out, err
		}
		if out.FirstFailed && out.FirstWriting == 0 && (out.FirstNotesAt == nil || !out.FirstNotesAt.After(now)) {
			pending, err := notes.DB{Pool: r.Pool}.RetryPending(ctx, now)
			if err != nil {
				return out, err
			}
			out.FirstLine = r.firstLine(pending, now)
		}
	}
	if !next.IsZero() {
		out.NextCheckOn = next.Format("2006-01-02")
	}
	if c.Graded == 0 && len(rows) > 0 {
		out.FirstResultsOn = rows[len(rows)-1].WrittenAt.Add(Horizon).Format("2006-01-02")
	}
	out.Rate = rate.New(c.Right, c.Graded)
	out.RateState = out.Rate.State()
	out.Sentence, out.Sub = sentences(out, now)
	for _, x := range rows {
		if match(x, FilterRight) {
			out.Filters[FilterRight]++
		}
		if match(x, FilterWrong) {
			out.Filters[FilterWrong]++
		}
		if match(x, FilterBroken) {
			out.Filters[FilterBroken]++
		}
		if match(x, f) {
			out.Notes = append(out.Notes, *x)
		}
	}
	out.Filters[FilterAll] = len(rows)
	for i := len(rows) - 1; i >= 0; i-- { // rows are newest first
		if x := rows[i]; x.Result != nil {
			coin := x.Coin.Symbol
			if coin == "" {
				coin = notes.ShortAddress(x.Coin.Mint)
			}
			out.Plot = append(out.Plot, Dot{ID: x.ID, Coin: coin, E7: x.Result.GapPoints, Right: x.Result.Right})
		}
	}
	return out, nil
}

func match(x *Row, f string) bool {
	switch f {
	case FilterRight:
		return x.Result != nil && x.Result.Right
	case FilterWrong:
		return x.Result != nil && !x.Result.Right
	case FilterBroken:
		return x.Conditions.Broken > 0
	}
	return true
}

// firstLine says when the first notes are expected after the first ones
// failed: on their way while today's turned-away notes wait for their one
// retry (internal/notes retry.go), else at the next batch, else nothing.
func (r *Record) firstLine(retryPending bool, now time.Time) string {
	if retryPending {
		return "The first notes are on their way."
	}
	if r.Batches != nil {
		for _, b := range r.Batches() {
			if b.After(now) {
				return fmt.Sprintf("The first notes are expected at %s UTC on %s.", b.UTC().Format("15:04"), b.UTC().Format("2 Jan 2006"))
			}
		}
	}
	return ""
}

// sentences are the head of the page, in its three states.
func sentences(o Out, now time.Time) (string, string) {
	c := o.Counts
	nextWords := ""
	if o.NextCheckOn != "" {
		if t, err := time.Parse("2006-01-02", o.NextCheckOn); err == nil {
			nextWords = dayWords(t)
		}
	}
	switch {
	case c.Notes == 0:
		sub := "Each call is checked when it is 7 days old."
		if o.FirstNotesAt != nil {
			if o.FirstNotesAt.After(now) {
				sub = fmt.Sprintf("The first notes are written at %s UTC on %s. %s", o.FirstNotesAt.Format("15:04"), o.FirstNotesAt.Format("2 Jan 2006"), sub)
			} else if o.FirstWriting > 0 || !o.FirstFailed {
				sub = "The first notes are being written now. " + sub
			} else if o.FirstLine != "" {
				sub = o.FirstLine + " " + sub
			}
		}
		return "Mandate has not written a note yet.", sub
	case c.Graded == 0:
		s := fmt.Sprintf("Mandate has written %d %s since %s. None is a week old yet.", c.Notes, plural(c.Notes, "note", "notes"), monthWords(*o.RecordingSince))
		sub := "Every note is listed below, so a wrong call is as easy to find as a right one."
		if nextWords != "" {
			sub = fmt.Sprintf("The first calls are checked on %s, 7 days after they were written. %s", nextWords, sub)
		}
		return s, sub
	case o.Rate.Value == nil:
		s := fmt.Sprintf("%d of Mandate's calls %s a week old, and %d of them %s right.", c.Graded, plural(c.Graded, "is", "are"), c.Right, plural(c.Right, "was", "were"))
		sub := fmt.Sprintf("That is too few for a rate. A rate appears at %d calls.", o.Rate.Min)
		if nextWords != "" {
			sub += fmt.Sprintf(" The next calls are checked on %s.", nextWords)
		}
		return s, sub
	}
	s := fmt.Sprintf("Mandate was right on %d of its %d calls that are a week old.", c.Right, c.Graded)
	sub := fmt.Sprintf("That is %s, and the true rate is likely between %s and %s. One week of one market proves little, so the page keeps counting.",
		rate.Pct(*o.Rate.Value), rate.Pct(*o.Rate.Lo), rate.Pct(*o.Rate.Hi))
	return s, sub
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// notes loads every written note, newest first, with their raw calls.
func (r *Record) notes(ctx context.Context, mints []string) ([]*Row, map[int64]notes.CanonicalCall, error) {
	q, err := r.Pool.Query(ctx, `select id, mint, symbol, name, coin_id, written_at, call, sha256, fingerprint_state, fingerprint_signature, fingerprinted_at
		from mandate.analyst_note where status = 'ready' and written_at is not null and ($1::text[] is null or mint = any($1))
		order by written_at desc, id desc`, mints)
	if err != nil {
		return nil, nil, err
	}
	defer q.Close()
	var out []*Row
	calls := map[int64]notes.CanonicalCall{}
	for q.Next() {
		x := &Row{}
		var raw []byte
		var sha, sig *string
		var fpState string
		var fpAt *time.Time
		if err := q.Scan(&x.ID, &x.Coin.Mint, &x.Coin.Symbol, &x.Coin.Name, &x.Coin.CoinID, &x.WrittenAt, &raw, &sha, &fpState, &sig, &fpAt); err != nil {
			return nil, nil, err
		}
		x.WrittenAt = x.WrittenAt.UTC()
		x.CoinPath = "/coin/" + x.Coin.Mint
		x.CheckOn = x.WrittenAt.Add(Horizon).Format("2006-01-02")
		var call notes.CanonicalCall
		if len(raw) > 0 && json.Unmarshal(raw, &call) == nil && call.Said != "" {
			calls[x.ID] = call
			x.Call = &CallRow{Benchmark: call.Benchmark, Said: call.Said, SaidWords: notes.SaidWords(call.Said, call.Benchmark), Confidence: call.Confidence}
		}
		switch {
		case fpState == "landed" && sig != nil:
			x.Fp = FP{State: FPOnSolana, Signature: *sig, At: fpAt}
		case sha != nil && *sha != "":
			x.Fp = FP{State: FPWaiting}
		default:
			x.Fp = FP{State: FPNone}
		}
		out = append(out, x)
	}
	return out, calls, q.Err()
}

// conditions fills each note's conditions as they stand at their last
// check.
func (r *Record) conditions(ctx context.Context, rows []*Row, now time.Time) error {
	by := map[int64]*Row{}
	for _, x := range rows {
		by[x.ID] = x
	}
	// A note the thesis engine wrote keeps "close" for a condition outside
	// its limit on some checks; an earlier note kept it for one within its
	// limit and near it, which counts as within.
	engine := map[int64]bool{}
	eq, err := r.Pool.Query(ctx, `select note_id from mandate.thesis where note_id is not null`)
	if err != nil {
		return err
	}
	for eq.Next() {
		var id int64
		if err := eq.Scan(&id); err != nil {
			eq.Close()
			return err
		}
		engine[id] = true
	}
	eq.Close()
	q, err := r.Pool.Query(ctx, conditionsSQL)
	if err != nil {
		return err
	}
	defer q.Close()
	for q.Next() {
		var id int64
		var state string
		var changed *time.Time
		if err := q.Scan(&id, &state, &changed); err != nil {
			return err
		}
		x := by[id]
		if x == nil {
			continue
		}
		s := &x.Conditions
		s.Total++
		switch state {
		case notes.Holds:
			s.Within++
		case notes.Close:
			if engine[id] {
				s.Close++
			} else {
				s.Within++
			}
		case notes.Broken:
			s.Broken++
			if changed != nil && (s.LastBroke == nil || changed.After(*s.LastBroke)) {
				t := changed.UTC()
				s.LastBroke = &t
			}
		default:
			s.Unknown++
		}
	}
	return q.Err()
}

// conditionsSQL is every ready note's conditions with the state of their
// latest check and when that state began.
const conditionsSQL = `select c.note_id, coalesce(r.state, 'unknown'),
		(select min(x.read_at) from mandate.analyst_reading x where x.condition_id = c.id and x.state = r.state
			and x.read_at > coalesce((select max(y.read_at) from mandate.analyst_reading y where y.condition_id = c.id and y.state <> r.state), '-infinity'))
	from mandate.analyst_condition c
	join mandate.analyst_note n on n.id = c.note_id and n.status = 'ready' and n.written_at is not null
	left join lateral (select z.state from mandate.analyst_reading z where z.condition_id = c.id order by z.read_at desc, z.id desc limit 1) r on true`

// brokenThisWeek counts conditions still broken whose break began in the
// last 7 days.
func (r *Record) brokenThisWeek(ctx context.Context, now time.Time, mints []string) (int, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `select count(*) from (`+conditionsSQL+`) b(note_id, state, changed) where b.state = 'broken' and b.changed >= $1
		and ($2::text[] is null or b.note_id in (select id from mandate.analyst_note where mint = any($2)))`,
		now.Add(-7*24*time.Hour), mints).Scan(&n)
	return n, err
}

// results fills each note's 7-day result, or why a due note has none yet.
func (r *Record) results(ctx context.Context, rows []*Row, now time.Time) error {
	by := map[int64]*Row{}
	for _, x := range rows {
		by[x.ID] = x
	}
	q, err := r.Pool.Query(ctx, `select note_id, target_at, benchmark, came, is_right, gap_points::float8, token_start_usd::float8, bench_start_usd::float8,
		token_usd::float8, token_at, token_response_hash, token_json_path, bench_usd::float8, bench_at, bench_response_hash, bench_json_path, graded_at,
		coalesce(source, ''), token_then_usd::float8, token_then_at, token_then_json_path, bench_then_usd::float8, bench_then_at, bench_then_json_path
		from mandate.analyst_grade`)
	if err != nil {
		return err
	}
	defer q.Close()
	for q.Next() {
		var id int64
		var bench string
		g := &Result7{}
		if err := q.Scan(&id, &g.TargetAt, &bench, &g.Came, &g.Right, &g.GapPoints, &g.Token.StartUSD, &g.Bench.StartUSD,
			&g.Token.USD, &g.Token.At, &g.Token.ResponseHash, &g.Token.JSONPath, &g.Bench.USD, &g.Bench.At, &g.Bench.ResponseHash,
			&g.Bench.JSONPath, &g.GradedAt, &g.Source, &g.Token.ThenUSD, &g.Token.ThenAt, &g.Token.ThenJSONPath,
			&g.Bench.ThenUSD, &g.Bench.ThenAt, &g.Bench.ThenJSONPath); err != nil {
			return err
		}
		x := by[id]
		if x == nil {
			continue
		}
		g.TargetAt, g.Token.At, g.Bench.At, g.GradedAt = g.TargetAt.UTC(), g.Token.At.UTC(), g.Bench.At.UTC(), g.GradedAt.UTC()
		g.GapPoints = math.Round(g.GapPoints*100) / 100
		g.Words = GapWords(g.GapPoints, bench)
		if g.Source != "" {
			g.SourceWords = SourceWords(g.Source)
		}
		x.Result = g
	}
	if err := q.Err(); err != nil {
		return err
	}
	q.Close()
	// due, not checked yet
	for _, x := range rows {
		if x.Result == nil && !x.WrittenAt.Add(Horizon).After(now) {
			x.Waiting = "Mandate is waiting for CoinGecko's prices at 7 days. It checks again within a few hours."
		}
	}
	return nil
}
