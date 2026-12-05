package portfolio

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// One locked thesis per trade (migration 0043) against a throwaway
// Postgres (MANDATE_RESEARCH_TEST_DSN). Every asset and thesis is synthetic.

// thesisWith writes a thesis with hard conditions given as
// "id:metric:op:threshold:severity".
func thesisWith(t *testing.T, f *fixture, pid *string, status, stance string, version int, age time.Duration, conds ...string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := f.pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body, created_at)
		values ($1, $2, $3, $4, $5, 12, $6, 'A synthetic body.', now() - $7::interval) returning id::text`,
		f.sid, pid, version, status, stance, fmt.Sprintf("[Coin A] synthetic claim v%d", version), fmt.Sprintf("%d seconds", int(age.Seconds()))).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, c := range conds {
		p := strings.Split(c, ":")
		spec := fmt.Sprintf(`{"id": %q, "metric": %q, "op": %q, "threshold": %s, "persistence": {"consecutive_checks": 3}}`, p[0], p[1], p[2], p[3])
		rexec(t, f.pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values ($1, $2, 'hard', $3, $4, $5, 'holding')`,
			id, p[0], "[Coin A] "+p[0]+" holds", spec, p[4])
	}
	return id
}

func openLock(t *testing.T, f *fixture) *TradeLock {
	t.Helper()
	l, err := OpenLock(context.Background(), f.pool, f.pid, f.sid)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestLockOnOpenAndReleaseOnClose(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	thesisWith(t, f, nil, "active", "avoid", 1, time.Hour, "r1:price.spot:lt:1:fatal")
	book := thesisWith(t, f, &f.pid, "active", "hold", 3, 2*time.Hour, "p1:price.spot:lt:10:fatal", "p2:tech.rsi_14:gt:80:structural")

	res, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if res.LockID == "" {
		t.Fatal("opening the position locked nothing")
	}
	l := openLock(t, f)
	// the book's version wins over the newer research one
	if l == nil || l.ThesisID != book || l.Version != 3 || l.Scope != "book" || l.LockReason != "opened" || len(l.Conditions) != 2 {
		t.Fatalf("lock: %+v", l)
	}
	if l.Label != "Position thesis, locked "+l.LockedAt.UTC().Format("2 Jan") || l.State != LockUnchecked {
		t.Fatalf("label or state: %q %q", l.Label, l.State)
	}
	// adding more keeps the same lock
	if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(1), Price: 21, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	if again := openLock(t, f); again.ID != l.ID {
		t.Fatal("an add replaced the lock")
	}
	// the holdings carry it
	hs, err := Holdings(ctx, f.pool, f.pid)
	if err != nil || len(hs) != 1 || hs[0].TradeThesis == nil || hs[0].TradeThesis.ID != l.ID {
		t.Fatalf("holdings: %v %+v", err, hs)
	}
	// closing releases it, kept as history
	if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyTotal: f64(0), Price: 22, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	if openLock(t, f) != nil {
		t.Fatal("the lock outlived the position")
	}
	var released *time.Time
	var why string
	if err := f.pool.QueryRow(ctx, `select released_at, release_reason from trade_theses where id = $1`, l.ID).Scan(&released, &why); err != nil || released == nil || why != "position closed" {
		t.Fatalf("release: %v %v %q", err, released, why)
	}
	var events int
	_ = f.pool.QueryRow(ctx, `select count(*) from thesis_event where thesis_id = $1 and kind in ('locked', 'released')`, book).Scan(&events)
	if events != 2 {
		t.Fatalf("thesis_event lock history: %d", events)
	}
}

func TestLockTakesTheResearchThesisWithoutABookOne(t *testing.T) {
	f := newFixture(t)
	research := thesisWith(t, f, nil, "active", "hold", 1, time.Hour, "r1:price.spot:lt:1:fatal")
	if _, err := InsertLog(context.Background(), f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	// the ledger adopts the research version into the book as it opens, and
	// that is the version locked
	if l := openLock(t, f); l == nil || l.ThesisID != research || len(l.Conditions) != 1 {
		t.Fatalf("lock: %+v", l)
	}
}

func TestNoThesisNoLock(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	res, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"})
	if err != nil || res.LockID != "" {
		t.Fatalf("%v %q", err, res.LockID)
	}
	v, err := TradeThesis(ctx, f.pool, f.pid, f.sid)
	if err != nil || v.Lock != nil || v.None != "No thesis locked" || v.CanLock != nil {
		t.Fatalf("%v %+v", err, v)
	}
	// a thesis built later is not locked on its own; the operator locks it
	th := thesisWith(t, f, &f.pid, "active", "hold", 1, 0, "p1:price.spot:lt:10:fatal")
	v, _ = TradeThesis(ctx, f.pool, f.pid, f.sid)
	if v.CanLock == nil || v.CanLock.ThesisID != th {
		t.Fatalf("can lock: %+v", v.CanLock)
	}
	if _, err := LockNow(ctx, f.pool, f.pid, f.sid, ""); err != nil {
		t.Fatal(err)
	}
	if l := openLock(t, f); l == nil || l.LockReason != "by_you" || l.ThesisID != th {
		t.Fatalf("lock: %+v", l)
	}
	if _, err := LockNow(ctx, f.pool, f.pid, f.sid, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("a second lock: %v", err)
	}
}

func TestBackfillLocksTheNewestActiveThesis(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// [Coin A]: a research avoid (older) and a book hold (newer): the book's
	thesisWith(t, f, nil, "active", "avoid", 1, 30*time.Hour, "r1:price.spot:lt:1:fatal")
	book := thesisWith(t, f, &f.pid, "active", "hold", 3, 2*time.Hour, "p1:price.spot:lt:10:fatal", "p2:tech.rsi_14:gt:80:structural")
	rexec(t, f.pool, `update thesis_predicate set state = 'tripping', trip_count = 1 where thesis_id = $1 and predicate_id = 'p2'`, book)
	rexec(t, f.pool, `insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values ($1, $2, 5, 50, 'open')`, f.pid, f.sid)
	// [Coin B]: only a newer research version, in the same book
	var other, research string
	if err := f.pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, $1, $1, 'position') returning id::text`,
		"BKB"+fmt.Sprint(time.Now().UnixNano())).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `insert into thesis (subject_id, version, status, stance, horizon_months, headline, body) values ($1, 1, 'active', 'hold', 12, '[Coin B] claim', 'Body.') returning id::text`, other).Scan(&research); err != nil {
		t.Fatal(err)
	}
	rexec(t, f.pool, `insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values ($1, $2, 5, 50, 'open')`, f.pid, other)
	// [Coin C]: open, no thesis: no lock
	var bare string
	if err := f.pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ('coin', $1, $1, $1, 'position') returning id::text`,
		"BKC"+fmt.Sprint(time.Now().UnixNano())).Scan(&bare); err != nil {
		t.Fatal(err)
	}
	rexec(t, f.pool, `insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values ($1, $2, 5, 50, 'open')`, f.pid, bare)

	var n int
	if err := f.pool.QueryRow(ctx, `select trade_thesis_backfill()`).Scan(&n); err != nil || n < 2 {
		t.Fatalf("backfill: %v %d", err, n)
	}
	locks, err := BookLocks(ctx, f.pool, f.pid)
	if err != nil {
		t.Fatal(err)
	}
	a, b := locks[f.sid], locks[other]
	if a == nil || a.ThesisID != book || a.Version != 3 || a.LockReason != "backfill" || len(a.Conditions) != 2 {
		t.Fatalf("[Coin A]: %+v", a)
	}
	if a.State != LockTripping {
		t.Fatalf("the live state was not copied: %s", a.State)
	}
	if b == nil || b.ThesisID != research || b.Scope != "research" {
		t.Fatalf("[Coin B]: %+v", b)
	}
	if locks[bare] != nil {
		t.Fatal("a position with no thesis got a lock")
	}
	// re-runnable: nothing more to lock in this book
	_ = f.pool.QueryRow(ctx, `select trade_thesis_backfill()`).Scan(&n)
	if again, _ := BookLocks(ctx, f.pool, f.pid); len(again) != 2 || again[f.sid].ID != a.ID {
		t.Fatalf("second run changed the locks: %+v", again)
	}
	rexec(t, f.pool, `update portfolio_positions set status = 'closed' where portfolio_id = $1`, f.pid)
}

func (f *fixture) lockedBook(t *testing.T) (*TradeLock, string) {
	t.Helper()
	book := thesisWith(t, f, &f.pid, "active", "hold", 1, time.Hour, "p1:price.spot:lt:10:fatal", "p2:tech.rsi_14:gt:80:structural")
	if _, err := InsertLog(context.Background(), f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	return openLock(t, f), book
}

func TestStricterProposalRelocksWithTheUnion(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	l, _ := f.lockedBook(t)
	rexec(t, f.pool, `update trade_thesis_predicates set state = 'tripping', trip_count = 1, trip_at = '["2026-10-14T21:30:00.000Z"]', last_checked_at = now()
		where lock_id = $1 and predicate_id = 'p2'`, l.ID)
	// v2: p1's bar raised (trips sooner), p2 the same, a new p3
	prop := thesisWith(t, f, &f.pid, "proposed", "hold", 2, 0, "q1:price.spot:lt:12:fatal", "q2:tech.rsi_14:gt:80:structural", "q3:price.pct_from_cost:lt:-30:fatal")
	v, err := TradeThesis(ctx, f.pool, f.pid, f.sid)
	if err != nil || v.Proposal == nil || v.Proposal.ThesisID != prop {
		t.Fatalf("%v %+v", err, v.Proposal)
	}
	if c := v.Proposal.Compare; c.Verdict != "stricter" || len(c.Added) != 1 || len(c.Tightened) != 1 || !v.Proposal.CanAccept || v.Proposal.Label != "Proposed stricter conditions" {
		t.Fatalf("compare: %+v", v.Proposal)
	}
	nid, err := TightenLock(ctx, f.pool, l.ID, prop)
	if err != nil {
		t.Fatal(err)
	}
	n := openLock(t, f)
	if n.ID != nid || n.ThesisID != prop || n.LockReason != "tightened" || len(n.Conditions) != 3 {
		t.Fatalf("new lock: %+v", n)
	}
	got := map[string]LockPredicate{}
	for _, c := range n.Conditions {
		got[c.ID] = c
	}
	if got["p1"].Threshold == nil || *got["p1"].Threshold != 12 || got["p1"].State != "holding" {
		t.Fatalf("tightened p1: %+v", got["p1"])
	}
	if got["p2"].State != "tripping" || got["p2"].TripCount != 1 {
		t.Fatalf("p2 lost its streak: %+v", got["p2"])
	}
	if _, ok := got["q3"]; !ok {
		t.Fatalf("q3 not added: %+v", got)
	}
	var status, replaced string
	_ = f.pool.QueryRow(ctx, `select status from thesis where id = $1`, prop).Scan(&status)
	_ = f.pool.QueryRow(ctx, `select coalesce(replaced_by::text, '') from trade_theses where id = $1`, l.ID).Scan(&replaced)
	if status != "active" || replaced != nid {
		t.Fatalf("proposal %s, replaced by %q", status, replaced)
	}
}

func TestLooserProposalCannotReplaceTheLock(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	l, book := f.lockedBook(t)
	// v2 drops p2 and lowers p1's bar (trips later): looser, information only
	prop := thesisWith(t, f, &f.pid, "proposed", "hold", 2, 0, "q1:price.spot:lt:8:fatal", "q3:price.pct_from_cost:lt:-30:fatal")
	v, _ := TradeThesis(ctx, f.pool, f.pid, f.sid)
	if v.Proposal == nil || v.Proposal.Compare.Verdict != "looser" || v.Proposal.CanAccept || len(v.Proposal.Compare.Dropped) != 1 || len(v.Proposal.Compare.Loosened) != 1 {
		t.Fatalf("compare: %+v", v.Proposal)
	}
	if _, err := TightenLock(ctx, f.pool, l.ID, prop); !errors.Is(err, ErrConflict) {
		t.Fatalf("a looser proposal replaced the lock: %v", err)
	}
	if openLock(t, f).ID != l.ID {
		t.Fatal("the lock moved")
	}
	// accepting it as the book's thesis still leaves the lock alone
	if err := pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error { return AcceptThesis(ctx, tx, prop) }); err != nil {
		t.Fatal(err)
	}
	if got := openLock(t, f); got.ID != l.ID || got.ThesisID != book {
		t.Fatalf("accepting the thesis moved the lock: %+v", got)
	}
	// re-lock on purpose needs a reason
	if _, err := Relock(ctx, f.pool, l.ID, prop, "  "); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("relock without a reason: %v", err)
	}
	nid, err := Relock(ctx, f.pool, l.ID, prop, "[a synthetic reason]")
	if err != nil {
		t.Fatal(err)
	}
	n := openLock(t, f)
	if n.ID != nid || n.ThesisID != prop || n.LockReason != "relocked" || n.RelockReason == nil || *n.RelockReason != "[a synthetic reason]" || len(n.Conditions) != 2 {
		t.Fatalf("relock: %+v", n)
	}
	var why string
	if err := f.pool.QueryRow(ctx, `select detail->>'reason' from thesis_event where thesis_id = $1 and kind = 'relocked'`, prop).Scan(&why); err != nil || why != "[a synthetic reason]" {
		t.Fatalf("relocked event: %v %q", err, why)
	}
}

func TestDismissExitNeedsAReasonAndABrokenTrade(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	l, book := f.lockedBook(t)
	if err := DismissExit(ctx, f.pool, l.ID, "[reason]"); !errors.Is(err, ErrConflict) {
		t.Fatalf("dismissed a trade that is not broken: %v", err)
	}
	rexec(t, f.pool, `update trade_thesis_predicates set state = 'broken', trip_count = 2, broken_at = now(), last_checked_at = now(), last_value = '9.5'
		where lock_id = $1 and predicate_id = 'p1'`, l.ID)
	got := openLock(t, f)
	if got.State != LockBroken || !got.ExitPrompt || len(got.Broken) != 1 || got.Word != "Position thesis broken: close the position" {
		t.Fatalf("broken: %+v", got)
	}
	if err := DismissExit(ctx, f.pool, l.ID, ""); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("no reason: %v", err)
	}
	if err := DismissExit(ctx, f.pool, l.ID, "[paper trade, keeping it]"); err != nil {
		t.Fatal(err)
	}
	if got := openLock(t, f); got.ExitPrompt || got.ExitDismissReason == nil {
		t.Fatalf("still prompting: %+v", got)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from thesis_event where thesis_id = $1 and kind = 'exit_dismissed'`, book).Scan(&n)
	if n != 1 {
		t.Fatal("the dismissal was not recorded")
	}
}

func TestEntryWarning(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if w, err := EntryCheck(ctx, f.pool, f.pid, f.sid, ""); err != nil || w == nil || w.Kind != "no_thesis" || !strings.HasPrefix(w.Text, "No thesis to lock") {
		t.Fatalf("no thesis: %v %+v", err, w)
	}
	if w, _ := EntryCheck(ctx, f.pool, f.pid, "", "coin"); w == nil || w.Kind != "no_thesis" {
		t.Fatalf("an unseen asset: %+v", w)
	}
	if w, _ := EntryCheck(ctx, f.pool, f.pid, "", "fx"); w != nil {
		t.Fatalf("a currency warned: %+v", w)
	}
	th := thesisWith(t, f, nil, "active", "avoid", 1, time.Hour, "r1:price.spot:lt:1:fatal")
	w, err := EntryCheck(ctx, f.pool, f.pid, f.sid, "")
	if err != nil || w == nil || w.Kind != "avoid" || w.ThesisID != th || w.Text != "The research thesis says avoid: [Coin A] synthetic claim v1" {
		t.Fatalf("avoid: %v %+v", err, w)
	}
	// the add answers with the same warning, and still logs the change
	var out struct {
		Opened  bool          `json:"opened"`
		LockID  string        `json:"lock_id"`
		Warning *EntryWarning `json:"entry_warning"`
	}
	price := 20.0
	if code := f.call(t, "POST", "/api/portfolio/holdings", map[string]any{"portfolio_id": f.pid, "subject_id": f.sid, "qty_total": 5, "price_override": price}, &out); code != 201 {
		t.Fatalf("add: %d", code)
	}
	if !out.Opened || out.LockID == "" || out.Warning == nil || out.Warning.Kind != "avoid" {
		t.Fatalf("add answer: %+v", out)
	}
	// adding to the open, locked trade warns no more
	if w, _ := EntryCheck(ctx, f.pool, f.pid, f.sid, ""); w != nil {
		t.Fatalf("warned on an add to a locked trade: %+v", w)
	}
	var check struct {
		Warning *EntryWarning `json:"warning"`
	}
	if code := f.call(t, "GET", "/api/portfolio/entry-check?portfolioId="+f.pid+"&subject=NEVERSEEN1&asset_type=crypto", nil, &check); code != 200 || check.Warning == nil || check.Warning.Kind != "no_thesis" {
		t.Fatalf("entry-check: %d %+v", code, check.Warning)
	}
}

// A struck line that closes the position releases its lock; undoing it
// locks again.
func TestStrikeAndUndoKeepTheLockInStep(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.lockedBook(t)
	rows, _ := LogRows(ctx, f.pool, f.pid, f.sid)
	out, err := DeleteLogEntry(ctx, f.pool, rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if openLock(t, f) != nil {
		t.Fatal("striking the only buy left the lock open")
	}
	if _, err := Undo(ctx, f.pool, out["undo_token"].(string)); err != nil {
		t.Fatal(err)
	}
	if openLock(t, f) == nil {
		t.Fatal("undo did not lock again")
	}
}

// The daily review: a held asset's broken trade thesis is not escalated to
// a deep dive; it asks for the exit, and an older escalation for a tripping
// thesis is dropped.
func TestReviewPromptsTheExitInsteadOfResearch(t *testing.T) {
	b := newReviewBook(t)
	ctx := context.Background()
	sid := b.stocks["C"]
	var th string
	if err := b.pool.QueryRow(ctx, `insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
		values ($1, $2, 1, 'active', 'hold', 12, '[Coin C] claim', 'Body.') returning id::text`, sid, b.pid).Scan(&th); err != nil {
		t.Fatal(err)
	}
	rexec(t, b.pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values
		($1, 'p1', 'hard', 'Synthetic floor holds', '{"metric": "price.spot", "op": "lt", "threshold": 30}', 'fatal', 'holding'),
		($1, 'p2', 'hard', 'Synthetic trend holds', '{"metric": "tech.rsi_14", "op": "gt", "threshold": 90}', 'watch', 'holding')`, th)
	lid, err := LockNow(ctx, b.pool, b.pid, sid, th)
	if err != nil {
		t.Fatal(err)
	}
	rexec(t, b.pool, `update trade_thesis_predicates set state = 'broken', trip_count = 2, broken_at = now(), last_checked_at = now(), last_value = '29'
		where lock_id = $1 and predicate_id = 'p1'`, lid)
	rexec(t, b.pool, `insert into portfolio_escalations (subject_id, reason, detail) values ($1, 'thesis_tripping', '1 tripping, 0 failed')`, sid)
	if _, err := RunReview(ctx, b.pool, "schedule", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	var status, state, action string
	var esc *string
	if err := b.pool.QueryRow(ctx, `select status, thesis_state, action, escalation from portfolio_review_items where subject_id = $1 order by created_at desc limit 1`, sid).
		Scan(&status, &state, &action, &esc); err != nil {
		t.Fatal(err)
	}
	if esc != nil || status != "attention" || state != ThesisBroken || !strings.HasPrefix(action, "The trade thesis is broken: Synthetic floor holds failed two checks in a row.") {
		t.Fatalf("item: %s %s %q %v", status, state, action, esc)
	}
	var open int
	_ = b.pool.QueryRow(ctx, `select count(*) from portfolio_escalations where subject_id = $1 and status in ('pending', 'queued')`, sid).Scan(&open)
	if open != 0 {
		t.Fatal("a tripping thesis still asks for a deep dive")
	}
	for _, q := range b.jobs(t, "research") {
		if q == sid {
			t.Fatal("a deep dive was queued for the broken trade")
		}
	}
}

// The asset page (ONDS, 15 Oct 2026): a research avoid and a book hold both
// active; the trade locked the book's, which leads, and the research version
// is the research view under it. A research condition tripping does not make
// the held asset's thesis tripping.
func TestSubjectThesisLeadsWithTheTradeThesis(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	research := thesisWith(t, f, nil, "active", "avoid", 1, 30*time.Hour, "r1:price.spot:lt:1:fatal")
	rexec(t, f.pool, `update thesis_predicate set state = 'tripping', trip_count = 1 where thesis_id = $1`, research)
	book := thesisWith(t, f, &f.pid, "active", "hold", 3, 2*time.Hour, "p1:price.spot:lt:10:fatal")
	if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	v, err := SubjectThesis(ctx, f.pool, f.sid, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if v.Trade == nil || v.Trade.ThesisID != book || !strings.HasPrefix(v.Trade.Label, "Position thesis, locked ") {
		t.Fatalf("trade: %+v", v.Trade)
	}
	if v.Research == nil || v.Research.ID != research || !v.ResearchDiffers || len(v.Research.Predicates) != 1 {
		t.Fatalf("research view: %+v", v.Research)
	}
	if v.State != ThesisActive {
		t.Fatalf("a research condition tripping set the held asset's state: %s", v.State)
	}
	rows, err := ThesisStates(ctx, f.pool, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.SubjectID == f.sid && (!r.Locked || r.State != ThesisActive) {
			t.Fatalf("states row: %+v", r)
		}
	}
}
