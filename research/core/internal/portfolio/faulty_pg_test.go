package portfolio

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Faulty locked conditions (migration 0046) against a throwaway Postgres.
// Every asset and thesis is synthetic.

// faultyThesis is a book thesis with a sound fatal floor and a faulty fatal
// one: a revenue claim measured by total value locked, already under its
// floor when written.
func faultyThesis(t *testing.T, f *fixture) string {
	t.Helper()
	th := thesisWith(t, f, &f.pid, "active", "hold", 1, time.Hour, "sound:price.spot:lt:10:fatal")
	rexec(t, f.pool, `insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state) values ($1, 'revenue_floor', 'hard',
		'30-day protocol revenue annualized stays above $400M',
		'{"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd", "value_at_freeze": 349670375.09, "persistence": {"consecutive_checks": 3}}',
		'fatal', 'holding')`, th)
	return th
}

func TestLockMarksAFaultyConditionAndNeverBreaksOnIt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	faultyThesis(t, f)
	if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	l := openLock(t, f)
	if l == nil || len(l.Faulty) != 1 || l.Faulty[0].ID != "revenue_floor" {
		t.Fatalf("lock: %+v", l)
	}
	p := l.Faulty[0]
	if p.State != "faulty" || p.FaultyReason != "The claim says revenue; it measures total value locked. Already below its floor when locked" ||
		p.StateLine != "Faulty condition, not counted" || p.Name != "Revenue floor" {
		t.Fatalf("faulty condition: %+v", p)
	}
	// the monitor reads it (its figures stay current), it never counts
	rexec(t, f.pool, `update trade_thesis_predicates set trip_count = 2, last_value = '347538328.2', last_checked_at = '2026-10-16T22:11:24Z'
		where lock_id = $1 and predicate_id = 'revenue_floor'`, l.ID)
	l = openLock(t, f)
	if l.State == LockBroken || l.ExitPrompt || len(l.Broken) != 0 {
		t.Fatalf("a faulty condition broke the trade: %s", l.State)
	}
	w := l.Faulty[0].Reading.Words
	if w.Measures != "Measures: total value locked" || w.Rule != "breaks below $400.0M" || w.Latest != "$347.5M on 16 Oct 22:11" ||
		w.AtLock != "$349.7M at lock" || w.Gap != "13.1% below the floor" || w.Streak != "2 of 2 checks below" {
		t.Fatalf("figures: %+v", w)
	}
	// the sound condition carries its own reading
	for _, c := range l.Conditions {
		if c.ID == "sound" && (c.Reading.MetricLabel != "the price" || c.Reading.OpWords != "breaks below" || c.Reading.Threshold == nil || *c.Reading.Threshold != 10) {
			t.Fatalf("sound reading: %+v", c.Reading)
		}
	}
	// the API view carries both
	v, err := TradeThesis(ctx, f.pool, f.pid, f.sid)
	if err != nil || v.Lock == nil || len(v.Lock.Faulty) != 1 {
		t.Fatalf("view: %v %+v", err, v)
	}
}

func TestDropAFaultyConditionRelocksWithoutIt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	th := faultyThesis(t, f)
	if _, err := InsertLog(ctx, f.pool, LogInput{PortfolioID: f.pid, SubjectID: f.sid, QtyDelta: f64(5), Price: 20, Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	l := openLock(t, f)
	// the sound one keeps its checks so far through the re-lock
	rexec(t, f.pool, `update trade_thesis_predicates set state = 'tripping', trip_count = 1, trip_at = '["2026-10-17T21:30:00.000Z"]', last_value = '9.5',
		last_checked_at = now() where lock_id = $1 and predicate_id = 'sound'`, l.ID)
	// only a faulty condition can be dropped
	if _, err := DropCondition(ctx, f.pool, l.ID, "sound", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("dropping a sound condition: %v", err)
	}
	if _, err := DropCondition(ctx, f.pool, l.ID, "nope", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dropping a missing condition: %v", err)
	}
	newID, err := DropCondition(ctx, f.pool, l.ID, "revenue_floor", "[a note]")
	if err != nil {
		t.Fatal(err)
	}
	n := openLock(t, f)
	if n == nil || n.ID != newID || n.ThesisID != th || n.LockReason != "relocked" || len(n.Conditions) != 1 || n.Conditions[0].ID != "sound" ||
		n.Conditions[0].State != "tripping" || n.Conditions[0].TripCount != 1 || len(n.Faulty) != 0 {
		t.Fatalf("new lock: %+v", n)
	}
	want := `Dropped the faulty condition "30-day protocol revenue annualized stays above $400M": The claim says revenue; it measures total value locked. Already below its floor when locked. [a note]`
	if n.RelockReason == nil || *n.RelockReason != want {
		t.Fatalf("reason: %v", n.RelockReason)
	}
	var released *time.Time
	var replaced *string
	if err := f.pool.QueryRow(ctx, `select released_at, replaced_by::text from trade_theses where id = $1`, l.ID).Scan(&released, &replaced); err != nil ||
		released == nil || replaced == nil || *replaced != newID {
		t.Fatalf("old lock: %v %v %v", err, released, replaced)
	}
	var detail string
	if err := f.pool.QueryRow(ctx, `select detail::text from thesis_event where thesis_id = $1 and kind = 'relocked' order by id desc limit 1`, th).Scan(&detail); err != nil ||
		!strings.Contains(detail, `"dropped"`) || !strings.Contains(detail, "revenue_floor") {
		t.Fatalf("history: %v %s", err, detail)
	}
	// the old lock is history: nothing more to drop there
	if _, err := DropCondition(ctx, f.pool, l.ID, "revenue_floor", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("a released lock: %v", err)
	}
}

// A proposal without a faulty locked condition drops nothing that counted,
// so stricter conditions can still be accepted.
func TestCompareIgnoresAFaultyLockedCondition(t *testing.T) {
	floor := CompCond{ID: "p1", Kind: "hard", Severity: "fatal", Claim: "Floor", Spec: []byte(`{"metric": "price.spot", "op": "lt", "threshold": 10}`)}
	faulty := CompCond{ID: "rev", Kind: "hard", Severity: "fatal", Claim: "Revenue", Spec: []byte(`{"metric": "chain.tvl", "op": "lt", "threshold": 400}`), Faulty: true}
	added := CompCond{ID: "p3", Kind: "hard", Severity: "watch", Claim: "New", Spec: []byte(`{"metric": "tech.rsi_14", "op": "lt", "threshold": 30}`)}
	if c := CompareConditions([]CompCond{floor, faulty}, []CompCond{floor, added}); c.Verdict != "stricter" || len(c.Dropped) != 0 {
		t.Fatalf("without the faulty one: %+v", c)
	}
	looser := faulty
	looser.Spec = []byte(`{"metric": "chain.tvl", "op": "lt", "threshold": 100}`)
	looser.Faulty = false
	if c := CompareConditions([]CompCond{floor, faulty}, []CompCond{floor, looser, added}); c.Verdict != "stricter" || len(c.Loosened) != 0 {
		t.Fatalf("a faulty one rewritten: %+v", c)
	}
	sound := faulty
	sound.Faulty = false
	if c := CompareConditions([]CompCond{floor, sound}, []CompCond{floor, added}); c.Verdict != "looser" {
		t.Fatalf("a sound one dropped: %+v", c)
	}
}
