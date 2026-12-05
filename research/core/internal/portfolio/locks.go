package portfolio

// One locked thesis per trade, broken means exit (operator, 15 Oct 2026:
// "the whole premises is to have a consistency thesis, that when
// invalidated we close shop on the trade"; "prompt me to close, don't close
// yourself"). Migration 0043.
//
// When a paper position opens (its quantity goes from zero to above zero),
// the asset's current thesis is locked as the trade's thesis: the book's
// active version, else the research one, with its conditions frozen into
// trade_thesis_predicates. The nightly monitor (worker/worker/thesis/
// monitor.py) checks those frozen conditions, not the thesis rows. A fatal
// one failing on two checks in a row breaks the trade, and the minute sweep
// (notify/watch) raises a needs_you exit prompt that stays until the
// position closes or the operator dismisses it with a reason. Nothing
// closes on its own.
//
// While the position is open nothing automatic replaces the lock. A new
// version for a locked trade is written as proposed (worker store), and it
// is compared here against the lock: one that only adds or tightens
// conditions is offered as stricter conditions, and accepting it re-locks
// with the union; one that drops or loosens any condition is information
// only. The operator may still re-lock on purpose with a reason. When the
// position closes the lock is released and kept as history.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/figures"
)

// FatalBreakChecks is how many checks in a row a fatal locked condition
// must fail before the trade counts as broken: one bad data point does not
// end a trade.
const FatalBreakChecks = 2

// Lock states, most urgent first.
const (
	LockBroken    = "broken"    // a fatal condition failed on two checks in a row
	LockFailing   = "failing"   // a structural or watch condition failed
	LockTripping  = "tripping"  // a condition is tripping
	LockHolding   = "holding"   // every checked condition holds
	LockUnchecked = "unchecked" // locked, not checked yet
)

// LockPredicate is one frozen condition of a lock with its own live state.
type LockPredicate struct {
	ID          string     `json:"predicate_id"`
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	Claim       string     `json:"claim"`
	BreachMeans string     `json:"breach_means"`
	State       string     `json:"state"`
	TripCount   int        `json:"trip_count"`
	Required    int        `json:"required"`
	FirstTripAt *time.Time `json:"first_trip_at"`
	LastChecked *time.Time `json:"last_checked_at"`
	LastValue   *string    `json:"last_value"`
	LastReason  string     `json:"last_reason,omitempty"`
	BrokenAt    *time.Time `json:"broken_at"`
	Metric      string     `json:"metric"`
	Op          string     `json:"op"`
	Threshold   *float64   `json:"threshold"`
	Unit        string     `json:"unit"`
	StateLine   string     `json:"state_line"`
	SourceID    *string    `json:"source_thesis_id"`
	// Name is the condition's id in words ("Revenue floor").
	Name string `json:"name"`
	// Reading is what the condition compared: what it measures, the rule,
	// the latest reading and when, the reading at lock, the gap and the
	// streak, as numbers and as words (figures.Reading).
	Reading figures.Reading `json:"reading"`
	// FaultyReason says why a faulty condition (state faulty) could never
	// have been a fair test; it never counts toward breaking the trade.
	FaultyReason string     `json:"faulty_reason,omitempty"`
	FaultyAt     *time.Time `json:"faulty_at"`
	spec         []byte
	faultChecked *time.Time
}

// TradeLock is one lock with its conditions.
type TradeLock struct {
	ID                string          `json:"id"`
	PortfolioID       string          `json:"portfolio_id"`
	SubjectID         string          `json:"subject_id"`
	ThesisID          string          `json:"thesis_id"`
	Version           int             `json:"thesis_version"`
	Scope             string          `json:"thesis_scope"`
	Stance            string          `json:"stance"`
	Headline          string          `json:"headline"`
	LockedAt          time.Time       `json:"locked_at"`
	LockReason        string          `json:"lock_reason"`
	RelockReason      *string         `json:"relock_reason"`
	ReleasedAt        *time.Time      `json:"released_at"`
	ReleaseReason     *string         `json:"release_reason"`
	ExitDismissedAt   *time.Time      `json:"exit_dismissed_at"`
	ExitDismissReason *string         `json:"exit_dismiss_reason"`
	State             string          `json:"state"`
	Word              string          `json:"word"`
	Label             string          `json:"label"`
	Conditions        []LockPredicate `json:"conditions"`
	// Broken are the fatal conditions that broke the trade; ExitPrompt says
	// the exit prompt is open (broken and not dismissed since it broke).
	Broken     []LockPredicate `json:"broken"`
	ExitPrompt bool            `json:"exit_prompt"`
	// Faulty are the conditions marked faulty: shown with their reason and
	// figures, never counted, each one the operator may drop from the lock.
	Faulty []LockPredicate `json:"faulty"`
}

// LockLabel is how a lock is named on screen: "Trade thesis, locked 14 Oct".
func LockLabel(at time.Time) string {
	return "Position thesis, locked " + at.UTC().Format("2 Jan")
}

// LockWord is a lock state in a few words.
func LockWord(state string) string {
	switch state {
	case LockBroken:
		return "Position thesis broken: close the position"
	case LockFailing:
		return "A locked condition failed"
	case LockTripping:
		return "A locked condition is at risk"
	case LockHolding:
		return "Position thesis intact"
	}
	return "Locked, not checked yet"
}

func lockPredicateLine(p LockPredicate) string {
	if p.LastChecked == nil && p.State == "holding" {
		return "Not checked yet"
	}
	switch p.State {
	case "holding":
		return "Intact"
	case "tripping":
		return fmt.Sprintf("At risk, %d of %d checks", p.TripCount, max(p.Required, 1))
	case "broken":
		if p.Severity == "fatal" {
			return fmt.Sprintf("Broken: failed %d checks in a row", max(p.TripCount, p.Required))
		}
		return "Failed"
	case "unevaluable":
		why := p.LastReason
		if why == "" {
			why = "the figure could not be read"
		}
		return "Cannot check: " + why
	case "faulty":
		return "Faulty condition, not counted"
	}
	return p.State
}

// lockState derives a lock's state from its conditions.
func lockState(ps []LockPredicate) string {
	state, checked := LockUnchecked, false
	rank := map[string]int{LockBroken: 0, LockFailing: 1, LockTripping: 2, LockHolding: 3, LockUnchecked: 4}
	worse := func(s string) {
		if rank[s] < rank[state] {
			state = s
		}
	}
	for _, p := range ps {
		if p.LastChecked != nil {
			checked = true
		}
		switch {
		case p.State == "broken" && p.Severity == "fatal":
			worse(LockBroken)
		case p.State == "broken":
			worse(LockFailing)
		case p.State == "tripping":
			worse(LockTripping)
		}
	}
	if state == LockUnchecked && checked {
		state = LockHolding
	}
	return state
}

const lockCols = `l.id::text, l.portfolio_id::text, l.subject_id::text, l.thesis_id::text, l.thesis_version, l.thesis_scope, l.stance, l.headline,
	l.locked_at, l.lock_reason, l.relock_reason, l.released_at, l.release_reason, l.exit_dismissed_at, l.exit_dismiss_reason`

func scanLock(row pgx.Row) (*TradeLock, error) {
	var l TradeLock
	err := row.Scan(&l.ID, &l.PortfolioID, &l.SubjectID, &l.ThesisID, &l.Version, &l.Scope, &l.Stance, &l.Headline, &l.LockedAt, &l.LockReason,
		&l.RelockReason, &l.ReleasedAt, &l.ReleaseReason, &l.ExitDismissedAt, &l.ExitDismissReason)
	if err != nil {
		return nil, err
	}
	l.Label = LockLabel(l.LockedAt)
	l.Conditions, l.Broken, l.Faulty = []LockPredicate{}, []LockPredicate{}, []LockPredicate{}
	return &l, nil
}

const lockPredCols = `p.lock_id::text, p.predicate_id, p.kind, p.severity, p.claim, coalesce(p.spec->>'breach_means', ''), p.state, p.trip_count,
	coalesce((p.spec->'persistence'->>'consecutive_checks')::int, 3), p.first_trip_at, p.last_checked_at, p.last_value, coalesce(p.last_reason, ''),
	p.broken_at, coalesce(p.spec->>'metric', ''), coalesce(p.spec->>'op', ''),
	case when jsonb_typeof(p.spec->'threshold') = 'number' then (p.spec->>'threshold')::float8 end, coalesce(p.spec->>'unit', ''),
	p.source_thesis_id::text, p.spec, coalesce(p.faulty_reason, ''), p.faulty_at, p.fault_checked_at`

func scanLockPred(rows pgx.Rows) (string, LockPredicate, error) {
	var lid string
	var p LockPredicate
	err := rows.Scan(&lid, &p.ID, &p.Kind, &p.Severity, &p.Claim, &p.BreachMeans, &p.State, &p.TripCount, &p.Required, &p.FirstTripAt, &p.LastChecked,
		&p.LastValue, &p.LastReason, &p.BrokenAt, &p.Metric, &p.Op, &p.Threshold, &p.Unit, &p.SourceID, &p.spec, &p.FaultyReason, &p.FaultyAt, &p.faultChecked)
	if p.Severity == "fatal" {
		p.Required = FatalBreakChecks
	}
	if p.Kind == "soft" {
		p.Unit = "event"
	}
	p.StateLine = lockPredicateLine(p)
	p.Name = figures.Name(p.ID)
	p.Reading = figures.Build(figures.Input{ID: p.ID, Kind: p.Kind, Claim: p.Claim, Spec: p.spec, State: p.State, LastValue: p.LastValue,
		LastChecked: p.LastChecked, LastReason: p.LastReason, TripCount: p.TripCount, Needed: p.Required, AtWord: "at lock"})
	return lid, p, err
}

// finishLock fills a lock's derived fields from its conditions.
func finishLock(l *TradeLock) {
	sort.SliceStable(l.Conditions, func(i, j int) bool { return sevRank(l.Conditions[i].Severity) < sevRank(l.Conditions[j].Severity) })
	var last time.Time
	for _, p := range l.Conditions {
		if p.State == "broken" && p.Severity == "fatal" {
			l.Broken = append(l.Broken, p)
			if p.BrokenAt != nil && p.BrokenAt.After(last) {
				last = *p.BrokenAt
			}
		}
		if p.State == "faulty" {
			l.Faulty = append(l.Faulty, p)
		}
	}
	l.State = lockState(l.Conditions)
	l.Word = LockWord(l.State)
	l.ExitPrompt = l.State == LockBroken && l.ReleasedAt == nil && (l.ExitDismissedAt == nil || l.ExitDismissedAt.Before(last))
}

func sevRank(s string) int {
	switch s {
	case "fatal":
		return 0
	case "structural":
		return 1
	}
	return 2
}

// loadLocks reads locks (where is SQL over trade_theses l) with their
// conditions.
func loadLocks(ctx context.Context, q pgxQuerier, where string, args ...any) ([]*TradeLock, error) {
	rows, err := q.Query(ctx, `select `+lockCols+` from trade_theses l where `+where+` order by l.locked_at desc`, args...)
	if err != nil {
		return nil, err
	}
	var out []*TradeLock
	byID := map[string]*TradeLock{}
	for rows.Next() {
		l, err := scanLock(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
		byID[l.ID] = l
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(out))
	for _, l := range out {
		ids = append(ids, l.ID)
	}
	prows, err := q.Query(ctx, `select `+lockPredCols+` from trade_thesis_predicates p where p.lock_id = any($1::uuid[]) order by p.id`, ids)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		lid, p, err := scanLockPred(prows)
		if err != nil {
			return nil, err
		}
		if l := byID[lid]; l != nil {
			l.Conditions = append(l.Conditions, p)
		}
	}
	if err := prows.Err(); err != nil {
		return nil, err
	}
	for _, l := range out {
		finishLock(l)
	}
	return out, nil
}

// pgxQuerier is what a pool and a transaction both offer.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// OpenLock is the open lock of one position, or nil.
func OpenLock(ctx context.Context, q pgxQuerier, pid, sid string) (*TradeLock, error) {
	ls, err := loadLocks(ctx, q, `l.portfolio_id = $1 and l.subject_id = $2 and l.released_at is null`, pid, sid)
	if err != nil || len(ls) == 0 {
		return nil, err
	}
	return ls[0], nil
}

// BookLocks is every open lock of a book, by subject.
func BookLocks(ctx context.Context, q pgxQuerier, pid string) (map[string]*TradeLock, error) {
	ls, err := loadLocks(ctx, q, `l.portfolio_id = $1 and l.released_at is null`, pid)
	if err != nil {
		return nil, err
	}
	out := map[string]*TradeLock{}
	for _, l := range ls {
		out[l.SubjectID] = l
	}
	return out, nil
}

// SubjectLock is the open lock of an asset in any book (the largest
// position's when several hold it), or nil.
func SubjectLock(ctx context.Context, q pgxQuerier, sid string) (*TradeLock, error) {
	ls, err := loadLocks(ctx, q, `l.subject_id = $1 and l.released_at is null`, sid)
	if err != nil || len(ls) == 0 {
		return nil, err
	}
	if len(ls) > 1 {
		var pid string
		_ = q.QueryRow(ctx, `select portfolio_id::text from portfolio_positions where subject_id = $1 and status = 'open' order by invested desc limit 1`, sid).Scan(&pid)
		for _, l := range ls {
			if l.PortfolioID == pid {
				return l, nil
			}
		}
	}
	return ls[0], nil
}

// lockCandidate is the thesis a position would lock now: the book's active
// version for this portfolio, else the research (watchlist) one.
func lockCandidate(ctx context.Context, q pgxQuerier, pid, sid string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `select id::text from thesis where subject_id = $1 and status = 'active'
		and (portfolio_id = $2 or portfolio_id is null)
		order by (portfolio_id is not null) desc, created_at desc, version desc limit 1`, sid, pid).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// carried is a condition's live state taken into a new lock.
type carried struct {
	State       string
	TripCount   int
	TripAt      []byte
	FirstTripAt *time.Time
	LastChecked *time.Time
	LastValue   *string
	LastReason  *string
	BrokenAt    *time.Time
	// a faulty condition stays faulty in the new lock
	FaultyReason *string
	FaultyAt     *time.Time
	FaultChecked *time.Time
}

// lockPred is one condition to write into a lock.
type lockPred struct {
	ID, Kind, Claim, Severity string
	Spec                      []byte
	Source                    *string
	Carry                     *carried
}

// writeLock inserts a lock on thesisID with the given conditions and
// returns its id. A lock with no conditions given copies the thesis's own.
func writeLock(ctx context.Context, tx pgx.Tx, pid, sid, thesisID, reason, why string, preds []lockPred) (string, error) {
	var version int
	var tpid *string
	var stance, headline string
	if err := tx.QueryRow(ctx, `select version, portfolio_id::text, stance, headline from thesis where id = $1 and subject_id = $2`, thesisID, sid).
		Scan(&version, &tpid, &stance, &headline); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("%w: no such thesis for this asset", ErrNotFound)
		}
		return "", err
	}
	scope := "research"
	if tpid != nil {
		scope = "book"
	}
	var relock any
	if strings.TrimSpace(why) != "" {
		relock = strings.TrimSpace(why)
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, stance, headline, lock_reason, relock_reason)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text`, pid, sid, thesisID, version, scope, stance, headline, reason, relock).Scan(&id); err != nil {
		return "", err
	}
	if preds == nil {
		if _, err := tx.Exec(ctx, `insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity)
			select $1, predicate_id, thesis_id, kind, claim, spec, severity from thesis_predicate where thesis_id = $2 order by id`, id, thesisID); err != nil {
			return "", err
		}
	}
	for _, p := range preds {
		c := p.Carry
		if c == nil {
			c = &carried{State: "holding"}
		}
		tripAt := c.TripAt
		if len(tripAt) == 0 {
			tripAt = []byte("[]")
		}
		if _, err := tx.Exec(ctx, `insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity, state, trip_count,
				trip_at, first_trip_at, last_checked_at, last_value, last_reason, broken_at, faulty_reason, faulty_at, fault_checked_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
			id, p.ID, p.Source, p.Kind, p.Claim, p.Spec, p.Severity, c.State, c.TripCount, tripAt, c.FirstTripAt, c.LastChecked, c.LastValue, c.LastReason, c.BrokenAt,
			c.FaultyReason, c.FaultyAt, c.FaultChecked); err != nil {
			return "", err
		}
	}
	// a condition that could never have been a fair test is marked faulty
	// as it is locked, so it can never break the trade
	if _, err := checkFaults(ctx, tx, `p.lock_id = $1::uuid`, id); err != nil {
		return "", err
	}
	d, _ := json.Marshal(map[string]any{"lock_id": id, "portfolio_id": pid, "reason": reason, "why": relock, "version": version, "scope": scope})
	if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'locked', $2)`, thesisID, d); err != nil {
		return "", err
	}
	return id, nil
}

// LockOnOpen locks the position's current thesis when it has no open lock.
// It returns the lock id, "" when there is no thesis to lock.
func LockOnOpen(ctx context.Context, tx pgx.Tx, pid, sid string) (string, error) {
	var open string
	err := tx.QueryRow(ctx, `select id::text from trade_theses where portfolio_id = $1 and subject_id = $2 and released_at is null`, pid, sid).Scan(&open)
	if err == nil {
		return open, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	tid, err := lockCandidate(ctx, tx, pid, sid)
	if err != nil || tid == "" {
		return "", err
	}
	return writeLock(ctx, tx, pid, sid, tid, "opened", "", nil)
}

// releaseLock releases the open lock of a position (kept as history).
func releaseLock(ctx context.Context, tx pgx.Tx, pid, sid, reason string, replacedBy *string) (string, error) {
	var id, tid string
	err := tx.QueryRow(ctx, `update trade_theses set released_at = now(), release_reason = $3, replaced_by = $4::uuid
		where portfolio_id = $1 and subject_id = $2 and released_at is null returning id::text, thesis_id::text`, pid, sid, reason, replacedBy).Scan(&id, &tid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	d, _ := json.Marshal(map[string]any{"lock_id": id, "portfolio_id": pid, "reason": reason})
	_, err = tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'released', $2)`, tid, d)
	return id, err
}

// syncLock keeps a position's lock in step with its quantity after a
// change that did not come through InsertLog (a struck line, a removal, an
// undo): closed releases the lock; open with none locks when the position
// was not open before.
func syncLock(ctx context.Context, tx pgx.Tx, pid, sid string, pos *Position, wasOpen bool) error {
	if pos == nil || pos.Status != "open" {
		_, err := releaseLock(ctx, tx, pid, sid, "position closed", nil)
		return err
	}
	if wasOpen {
		return nil
	}
	_, err := LockOnOpen(ctx, tx, pid, sid)
	return err
}

func positionOpen(ctx context.Context, tx pgx.Tx, pid, sid string) bool {
	var open bool
	_ = tx.QueryRow(ctx, `select exists (select 1 from portfolio_positions where portfolio_id = $1 and subject_id = $2 and status = 'open' and qty > 0)`, pid, sid).Scan(&open)
	return open
}

// ---- comparing a proposal with the lock ----

// specOf is the part of a condition the comparison reads.
type specOf struct {
	ID          string          `json:"id"`
	Metric      string          `json:"metric"`
	Op          string          `json:"op"`
	Threshold   *float64        `json:"-"`
	RawThresh   json.RawMessage `json:"threshold"`
	Params      json.RawMessage `json:"params"`
	Persistence struct {
		Checks *int `json:"consecutive_checks"`
	} `json:"persistence"`
}

// CompCond is one condition as the comparison sees it. Faulty is a locked
// condition marked faulty: a version without it, or with it changed, drops
// or loosens nothing that counted.
type CompCond struct {
	ID       string
	Kind     string
	Severity string
	Claim    string
	Spec     []byte
	Faulty   bool
}

func parseSpec(raw []byte) specOf {
	var s specOf
	_ = json.Unmarshal(raw, &s)
	var f float64
	if json.Unmarshal(s.RawThresh, &f) == nil {
		s.Threshold = &f
	}
	return s
}

// condKey matches a proposal's condition to a locked one: a hard condition
// by its metric, operator and parameters, a soft one by its id, else its
// claim.
func condKey(c CompCond) string {
	s := parseSpec(c.Spec)
	if c.Kind == "hard" && s.Metric != "" {
		p := strings.TrimSpace(string(s.Params))
		if p == "" || p == "null" || p == "{}" {
			p = ""
		}
		return "hard|" + s.Metric + "|" + s.Op + "|" + p
	}
	if c.ID != "" {
		return "soft|" + c.ID
	}
	return "soft|" + strings.ToLower(strings.TrimSpace(c.Claim))
}

// Comparison is what a proposed version does to a lock's conditions.
type Comparison struct {
	// Verdict: stricter (only adds or tightens), looser (drops or loosens
	// any), same (nothing changes).
	Verdict   string   `json:"verdict"`
	Added     []string `json:"added"`
	Tightened []string `json:"tightened"`
	Dropped   []string `json:"dropped"`
	Loosened  []string `json:"loosened"`
	matched   [][2]int // lock index, proposal index
	tight     map[int]bool
	added     []int
}

// tighter says whether the proposal's threshold trips sooner (1), later
// (-1) or the same (0) than the lock's for the operator: lt, lte and
// pct_change_lt trip when the value falls under the bar, so a higher bar is
// stricter; gt, gte and pct_change_gt the other way. eq and ne cannot be
// ordered, so any change there counts as looser.
func tighter(op string, lock, prop *float64) int {
	if lock == nil || prop == nil {
		if lock == nil && prop == nil {
			return 0
		}
		return -1
	}
	if math.Abs(*lock-*prop) < 1e-12 {
		return 0
	}
	switch op {
	case "lt", "lte", "pct_change_lt":
		if *prop > *lock {
			return 1
		}
		return -1
	case "gt", "gte", "pct_change_gt":
		if *prop < *lock {
			return 1
		}
		return -1
	}
	return -1
}

// CompareConditions compares a proposal's conditions with the locked ones.
func CompareConditions(locked, prop []CompCond) Comparison {
	c := Comparison{Added: []string{}, Tightened: []string{}, Dropped: []string{}, Loosened: []string{}, tight: map[int]bool{}}
	byKey := map[string]int{}
	for i, p := range prop {
		if _, ok := byKey[condKey(p)]; !ok {
			byKey[condKey(p)] = i
		}
	}
	used := map[int]bool{}
	for i, l := range locked {
		j, ok := byKey[condKey(l)]
		if !ok {
			if !l.Faulty {
				c.Dropped = append(c.Dropped, l.Claim)
			}
			continue
		}
		used[j] = true
		c.matched = append(c.matched, [2]int{i, j})
		p := prop[j]
		ls, ps := parseSpec(l.Spec), parseSpec(p.Spec)
		loose, tight := false, false
		switch d := sevRank(l.Severity) - sevRank(p.Severity); {
		case d < 0:
			loose = true
		case d > 0:
			tight = true
		}
		if l.Kind == "hard" {
			switch tighter(ls.Op, ls.Threshold, ps.Threshold) {
			case 1:
				tight = true
			case -1:
				loose = true
			}
			if l.Severity != "fatal" && ls.Persistence.Checks != nil && ps.Persistence.Checks != nil {
				if *ps.Persistence.Checks > *ls.Persistence.Checks {
					loose = true
				} else if *ps.Persistence.Checks < *ls.Persistence.Checks {
					tight = true
				}
			}
		}
		if l.Faulty {
			// a faulty condition never counted: any new bar is a fresh one
			loose = false
		}
		switch {
		case loose:
			c.Loosened = append(c.Loosened, l.Claim)
		case tight:
			c.Tightened = append(c.Tightened, p.Claim)
			c.tight[j] = true
		}
	}
	for j, p := range prop {
		if !used[j] {
			c.Added = append(c.Added, p.Claim)
			c.added = append(c.added, j)
		}
	}
	switch {
	case len(c.Dropped) > 0 || len(c.Loosened) > 0:
		c.Verdict = "looser"
	case len(c.Added) > 0 || len(c.Tightened) > 0:
		c.Verdict = "stricter"
	default:
		c.Verdict = "same"
	}
	return c
}

func lockConds(l *TradeLock) []CompCond {
	out := make([]CompCond, 0, len(l.Conditions))
	for _, p := range l.Conditions {
		out = append(out, CompCond{ID: p.ID, Kind: p.Kind, Severity: p.Severity, Claim: p.Claim, Spec: p.spec, Faulty: p.State == "faulty"})
	}
	return out
}

func thesisConds(ctx context.Context, q pgxQuerier, thesisID string) ([]CompCond, error) {
	rows, err := q.Query(ctx, `select predicate_id, kind, severity, claim, spec from thesis_predicate where thesis_id = $1 order by id`, thesisID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CompCond{}
	for rows.Next() {
		var c CompCond
		if err := rows.Scan(&c.ID, &c.Kind, &c.Severity, &c.Claim, &c.Spec); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- the trade thesis as the console reads it ----

// LockProposal is a newer version compared with the lock.
type LockProposal struct {
	ThesisID  string     `json:"thesis_id"`
	Version   int        `json:"version"`
	Status    string     `json:"status"`
	Scope     string     `json:"scope"`
	Stance    string     `json:"stance"`
	Headline  string     `json:"headline"`
	CreatedAt time.Time  `json:"created_at"`
	Compare   Comparison `json:"compare"`
	// Label: "Proposed stricter conditions" (accept re-locks with the
	// union) or "A newer thesis, for information" (it cannot replace the
	// lock; Re-lock with this thesis, with a reason, can).
	Label     string `json:"label"`
	CanAccept bool   `json:"can_accept"`
}

// ThesisRef is a thesis in one line.
type ThesisRef struct {
	ThesisID  string    `json:"thesis_id"`
	Version   int       `json:"version"`
	Scope     string    `json:"scope"`
	Stance    string    `json:"stance"`
	Headline  string    `json:"headline"`
	CreatedAt time.Time `json:"created_at"`
	Status    string    `json:"status"`
}

// TradeThesisView is GET /api/portfolio/positions/{subject}/trade-thesis.
type TradeThesisView struct {
	SubjectID string     `json:"subject_id"`
	Ticker    string     `json:"ticker"`
	Open      bool       `json:"open"`
	Lock      *TradeLock `json:"lock"`
	// None says why nothing is locked ("No thesis locked").
	None string `json:"none,omitempty"`
	// CanLock is the thesis Lock this thesis would take when nothing is
	// locked yet.
	CanLock  *ThesisRef    `json:"can_lock"`
	Proposal *LockProposal `json:"proposal"`
	// Research is the research view when it differs from the lock.
	Research *ThesisRef   `json:"research"`
	History  []*TradeLock `json:"history"`
	// Close prefills the book's close flow: the full quantity at the
	// price now. The operator chooses and confirms; nothing closes here.
	Close *ClosePrefill `json:"close"`
}

// ClosePrefill is the close flow's starting values.
type ClosePrefill struct {
	Qty   float64  `json:"qty"`
	Price *float64 `json:"price"`
}

func thesisRef(ctx context.Context, q pgxQuerier, where string, args ...any) (*ThesisRef, error) {
	var r ThesisRef
	var tpid *string
	err := q.QueryRow(ctx, `select id::text, version, portfolio_id::text, stance, headline, created_at, status from thesis t where `+where, args...).
		Scan(&r.ThesisID, &r.Version, &tpid, &r.Stance, &r.Headline, &r.CreatedAt, &r.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Scope = "research"
	if tpid != nil {
		r.Scope = "book"
	}
	return &r, nil
}

// TradeThesis reads one position's trade thesis view.
func TradeThesis(ctx context.Context, pool *pgxpool.Pool, pid, sid string) (*TradeThesisView, error) {
	v := &TradeThesisView{SubjectID: sid, History: []*TradeLock{}}
	var kind string
	if err := pool.QueryRow(ctx, `select coalesce(symbol, name, identifier, ''), kind from subjects where id = $1`, sid).Scan(&v.Ticker, &kind); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var qty float64
	_ = pool.QueryRow(ctx, `select qty::float8 from portfolio_positions where portfolio_id = $1 and subject_id = $2 and status = 'open' and qty > 0`, pid, sid).Scan(&qty)
	v.Open = qty > Epsilon
	if v.Open {
		v.Close = &ClosePrefill{Qty: qty}
		var px float64
		if pool.QueryRow(ctx, `select price_usd::float8 from price_history where subject_id = $1 order by ts desc, id desc limit 1`, sid).Scan(&px) == nil && px > 0 {
			v.Close.Price = &px
		}
	}
	all, err := loadLocks(ctx, pool, `l.portfolio_id = $1 and l.subject_id = $2`, pid, sid)
	if err != nil {
		return nil, err
	}
	for _, l := range all {
		if l.ReleasedAt == nil && v.Lock == nil {
			v.Lock = l
			continue
		}
		v.History = append(v.History, l)
	}
	if v.Lock == nil {
		v.None = "No thesis locked"
		if v.Open && kind != "fx" && kind != "cash" {
			tid, err := lockCandidate(ctx, pool, pid, sid)
			if err != nil {
				return nil, err
			}
			if tid != "" {
				if v.CanLock, err = thesisRef(ctx, pool, `t.id = $1`, tid); err != nil {
					return nil, err
				}
			}
		}
		return v, nil
	}
	// The newest version written after the lock, for this book or the
	// research scope: a proposal in this book first.
	prop, err := thesisRef(ctx, pool, `t.subject_id = $1 and t.id <> $2::uuid and t.created_at > $3 and t.status in ('proposed', 'active')
		and (t.portfolio_id = $4 or t.portfolio_id is null)
		order by (t.status = 'proposed' and t.portfolio_id is not null) desc, t.created_at desc limit 1`, sid, v.Lock.ThesisID, v.Lock.LockedAt, pid)
	if err != nil {
		return nil, err
	}
	if prop != nil {
		conds, err := thesisConds(ctx, pool, prop.ThesisID)
		if err != nil {
			return nil, err
		}
		cmp := CompareConditions(lockConds(v.Lock), conds)
		lp := &LockProposal{ThesisID: prop.ThesisID, Version: prop.Version, Status: prop.Status, Scope: prop.Scope, Stance: prop.Stance,
			Headline: prop.Headline, CreatedAt: prop.CreatedAt, Compare: cmp}
		switch cmp.Verdict {
		case "stricter":
			lp.Label, lp.CanAccept = "Proposed stricter conditions", true
		case "same":
			lp.Label = "A newer thesis with the same conditions"
		default:
			lp.Label = "A newer thesis, for information: it drops or loosens locked conditions, so it cannot replace the lock"
		}
		v.Proposal = lp
	}
	// The research view: the standing research thesis, when it is not the
	// locked one.
	res, err := thesisRef(ctx, pool, `t.subject_id = $1 and t.portfolio_id is null and t.status in ('active', 'broken')
		order by t.created_at desc limit 1`, sid)
	if err != nil {
		return nil, err
	}
	if res != nil && res.ThesisID != v.Lock.ThesisID {
		v.Research = res
	}
	return v, nil
}

// ---- the operator's actions on a lock ----

// ErrReasonRequired is a re-lock or a dismissal without a reason.
var ErrReasonRequired = errors.New("a reason is required")

func lockByID(ctx context.Context, tx pgx.Tx, lockID string) (*TradeLock, error) {
	ls, err := loadLocks(ctx, tx, `l.id = $1::uuid`, lockID)
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, ErrNotFound
	}
	if ls[0].ReleasedAt != nil {
		return nil, conflictf("this lock was released; the position's current lock is the one to act on")
	}
	return ls[0], nil
}

func acceptIfProposed(ctx context.Context, tx pgx.Tx, thesisID string) error {
	var status string
	if err := tx.QueryRow(ctx, `select status from thesis where id = $1 for update`, thesisID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status == "proposed" {
		return AcceptThesis(ctx, tx, thesisID)
	}
	return nil
}

func carryOf(p LockPredicate, tripAt []byte) *carried {
	reason := p.LastReason
	var r *string
	if reason != "" {
		r = &reason
	}
	c := &carried{State: p.State, TripCount: p.TripCount, TripAt: tripAt, FirstTripAt: p.FirstTripAt, LastChecked: p.LastChecked,
		LastValue: p.LastValue, LastReason: r, BrokenAt: p.BrokenAt, FaultyAt: p.FaultyAt, FaultChecked: p.faultChecked}
	if p.FaultyReason != "" {
		fr := p.FaultyReason
		c.FaultyReason = &fr
	}
	return c
}

func tripAts(ctx context.Context, tx pgx.Tx, lockID string) map[string][]byte {
	out := map[string][]byte{}
	rows, err := tx.Query(ctx, `select predicate_id, trip_at from trade_thesis_predicates where lock_id = $1`, lockID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b []byte
		if rows.Scan(&id, &b) == nil {
			out[id] = b
		}
	}
	return out
}

// TightenLock accepts proposed stricter conditions: the proposal becomes
// the active version when it was proposed, and the trade re-locks on it
// with the union of the locked conditions (each keeping its live state,
// a tightened one taking the new bar with a fresh streak) and the added
// ones. Refused unless the proposal only adds or tightens.
func TightenLock(ctx context.Context, pool *pgxpool.Pool, lockID, thesisID string) (string, error) {
	var newID string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		l, err := lockByID(ctx, tx, lockID)
		if err != nil {
			return err
		}
		var sid string
		if err := tx.QueryRow(ctx, `select subject_id::text from thesis where id = $1`, thesisID).Scan(&sid); err != nil || sid != l.SubjectID {
			return fmt.Errorf("%w: no such thesis for this asset", ErrNotFound)
		}
		prop, err := thesisConds(ctx, tx, thesisID)
		if err != nil {
			return err
		}
		locked := lockConds(l)
		cmp := CompareConditions(locked, prop)
		if cmp.Verdict != "stricter" {
			return conflictf("this version drops or loosens locked conditions (or changes nothing), so it cannot replace the lock; re-lock with it on purpose, with a reason")
		}
		if err := acceptIfProposed(ctx, tx, thesisID); err != nil {
			return err
		}
		trips := tripAts(ctx, tx, l.ID)
		taken := map[string]bool{}
		var preds []lockPred
		tightIdx := map[int]int{} // lock index -> proposal index, for tightened ones
		for _, m := range cmp.matched {
			if cmp.tight[m[1]] {
				tightIdx[m[0]] = m[1]
			}
		}
		for i, lp := range l.Conditions {
			if j, ok := tightIdx[i]; ok {
				p := prop[j]
				src := thesisID
				preds = append(preds, lockPred{ID: lp.ID, Kind: p.Kind, Claim: p.Claim, Severity: p.Severity, Spec: p.Spec, Source: &src})
			} else {
				preds = append(preds, lockPred{ID: lp.ID, Kind: lp.Kind, Claim: lp.Claim, Severity: lp.Severity, Spec: lp.spec, Source: lp.SourceID,
					Carry: carryOf(lp, trips[lp.ID])})
			}
			taken[lp.ID] = true
		}
		for _, j := range cmp.added {
			p := prop[j]
			id := p.ID
			for n := 2; taken[id]; n++ {
				id = fmt.Sprintf("%s_%d", p.ID, n)
			}
			taken[id] = true
			src := thesisID
			preds = append(preds, lockPred{ID: id, Kind: p.Kind, Claim: p.Claim, Severity: p.Severity, Spec: p.Spec, Source: &src})
		}
		if _, err := releaseLock(ctx, tx, l.PortfolioID, l.SubjectID, "tightened", nil); err != nil {
			return err
		}
		if newID, err = writeLock(ctx, tx, l.PortfolioID, l.SubjectID, thesisID, "tightened", "", preds); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update trade_theses set replaced_by = $2 where id = $1`, l.ID, newID); err != nil {
			return err
		}
		d, _ := json.Marshal(map[string]any{"lock_id": newID, "from_lock": l.ID, "added": cmp.Added, "tightened": cmp.Tightened})
		_, err = tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'lock_tightened', $2)`, thesisID, d)
		return err
	})
	return newID, err
}

// Relock replaces a lock with another thesis on purpose: the operator's
// explicit choice, with a required reason recorded in thesis_event. A
// proposed version becomes the active one. Conditions that are the same in
// both keep their live state; the rest start fresh.
func Relock(ctx context.Context, pool *pgxpool.Pool, lockID, thesisID, reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", ErrReasonRequired
	}
	var newID string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		l, err := lockByID(ctx, tx, lockID)
		if err != nil {
			return err
		}
		var sid string
		if err := tx.QueryRow(ctx, `select subject_id::text from thesis where id = $1`, thesisID).Scan(&sid); err != nil || sid != l.SubjectID {
			return fmt.Errorf("%w: no such thesis for this asset", ErrNotFound)
		}
		if err := acceptIfProposed(ctx, tx, thesisID); err != nil {
			return err
		}
		prop, err := thesisConds(ctx, tx, thesisID)
		if err != nil {
			return err
		}
		trips := tripAts(ctx, tx, l.ID)
		same := map[string]LockPredicate{}
		for _, lp := range l.Conditions {
			same[condKey(CompCond{ID: lp.ID, Kind: lp.Kind, Claim: lp.Claim, Spec: lp.spec})+"|"+string(lp.spec)] = lp
		}
		preds := make([]lockPred, 0, len(prop))
		src := thesisID
		for _, p := range prop {
			lp := lockPred{ID: p.ID, Kind: p.Kind, Claim: p.Claim, Severity: p.Severity, Spec: p.Spec, Source: &src}
			if old, ok := same[condKey(p)+"|"+string(p.Spec)]; ok && old.Severity == p.Severity {
				lp.Carry = carryOf(old, trips[old.ID])
			}
			preds = append(preds, lp)
		}
		if _, err := releaseLock(ctx, tx, l.PortfolioID, l.SubjectID, "relocked by you", nil); err != nil {
			return err
		}
		if newID, err = writeLock(ctx, tx, l.PortfolioID, l.SubjectID, thesisID, "relocked", reason, preds); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update trade_theses set replaced_by = $2 where id = $1`, l.ID, newID); err != nil {
			return err
		}
		d, _ := json.Marshal(map[string]any{"lock_id": newID, "from_lock": l.ID, "from_thesis": l.ThesisID, "from_version": l.Version, "reason": reason})
		if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'relocked', $2)`, thesisID, d); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'relocked', $2)`, l.ThesisID, d)
		return err
	})
	return newID, err
}

// LockNow locks a thesis for an open position that has no lock yet (one
// opened before any thesis existed). The thesis is the asset's; a proposed
// one becomes active.
func LockNow(ctx context.Context, pool *pgxpool.Pool, pid, sid, thesisID string) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if !positionOpen(ctx, tx, pid, sid) {
			return conflictf("the position is not open, so there is no trade to lock a thesis for")
		}
		var open bool
		_ = tx.QueryRow(ctx, `select exists (select 1 from trade_theses where portfolio_id = $1 and subject_id = $2 and released_at is null)`, pid, sid).Scan(&open)
		if open {
			return conflictf("this trade already has a locked thesis; re-lock it with a reason instead")
		}
		if thesisID == "" {
			var err error
			if thesisID, err = lockCandidate(ctx, tx, pid, sid); err != nil {
				return err
			}
			if thesisID == "" {
				return conflictf("there is no thesis for this asset to lock")
			}
		}
		if err := acceptIfProposed(ctx, tx, thesisID); err != nil {
			return err
		}
		var err error
		id, err = writeLock(ctx, tx, pid, sid, thesisID, "by_you", "", nil)
		return err
	})
	return id, err
}

// DismissExit dismisses a broken trade's exit prompt with a reason: the
// lock records it, thesis_event keeps it, the notification is marked done.
// A condition that breaks later prompts again.
func DismissExit(ctx context.Context, pool *pgxpool.Pool, lockID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrReasonRequired
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		l, err := lockByID(ctx, tx, lockID)
		if err != nil {
			return err
		}
		if l.State != LockBroken {
			return conflictf("the trade thesis is not broken, so there is no exit prompt to dismiss")
		}
		if _, err := tx.Exec(ctx, `update trade_theses set exit_dismissed_at = now(), exit_dismiss_reason = $2 where id = $1`, l.ID, reason); err != nil {
			return err
		}
		d, _ := json.Marshal(map[string]any{"lock_id": l.ID, "reason": reason})
		if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'exit_dismissed', $2)`, l.ThesisID, d); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update notifications set acted_at = now(), read_at = coalesce(read_at, now()),
			payload = payload || jsonb_build_object('dismissed_reason', $2::text)
			where dedupe_key = $1 and acted_at is null and resolved_at is null`, ExitPromptKey(l.ID), reason)
		return err
	})
}

// ExitPromptKey is the dedupe key of a lock's exit prompt.
func ExitPromptKey(lockID string) string { return "exit_prompt:" + lockID }

// ---- the warning at entry ----

// EntryWarning is what the add confirm warns about before a position
// opens: the thesis it would lock says avoid (or exit), or there is none.
// A warning, never a block.
type EntryWarning struct {
	Kind     string `json:"kind"` // avoid, no_thesis
	Text     string `json:"text"`
	ThesisID string `json:"thesis_id,omitempty"`
	Version  int    `json:"version,omitempty"`
	Stance   string `json:"stance,omitempty"`
	Headline string `json:"headline,omitempty"`
	Scope    string `json:"scope,omitempty"`
}

// avoidStances are the stances that argue against holding.
var avoidStances = map[string]bool{"avoid": true, "exit": true, "sell": true, "reject": true}

// EntryCheck is the warning for opening a position in an asset, or nil.
// sid "" is an asset Mandate has never seen: it has no thesis.
func EntryCheck(ctx context.Context, q pgxQuerier, pid, sid, kind string) (*EntryWarning, error) {
	if sid != "" {
		if err := q.QueryRow(ctx, `select kind from subjects where id = $1`, sid).Scan(&kind); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrNotFound
			}
			return nil, err
		}
	}
	switch kind {
	case "fx", "cash", "theme":
		return nil, nil
	}
	if sid != "" {
		if open, _ := OpenLock(ctx, q, pid, sid); open != nil {
			return nil, nil // adding to a trade already locked
		}
	}
	none := &EntryWarning{Kind: "no_thesis", Text: "No thesis to lock: nothing will be checked for this trade until a thesis is locked."}
	if sid == "" {
		return none, nil
	}
	tid, err := lockCandidate(ctx, q, pid, sid)
	if err != nil {
		return nil, err
	}
	if tid == "" {
		return none, nil
	}
	r, err := thesisRef(ctx, q, `t.id = $1`, tid)
	if err != nil || r == nil {
		return nil, err
	}
	if !avoidStances[strings.ToLower(r.Stance)] {
		return nil, nil
	}
	who := "The research thesis"
	if r.Scope == "book" {
		who = "The book's thesis"
	}
	return &EntryWarning{Kind: "avoid", Text: fmt.Sprintf("%s says %s: %s", who, strings.ToLower(r.Stance), r.Headline), ThesisID: r.ThesisID,
		Version: r.Version, Stance: r.Stance, Headline: r.Headline, Scope: r.Scope}, nil
}
