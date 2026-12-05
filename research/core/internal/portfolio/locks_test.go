package portfolio

import (
	"testing"
	"time"
)

func cond(id, kind, sev, spec string) CompCond {
	return CompCond{ID: id, Kind: kind, Severity: sev, Claim: "[Coin A] " + id, Spec: []byte(spec)}
}

// A proposal for a locked trade may only add or tighten conditions; one
// that drops or loosens any is looser, whatever else it adds.
func TestCompareConditions(t *testing.T) {
	locked := []CompCond{
		cond("p1", "hard", "fatal", `{"metric": "price.spot", "op": "lt", "threshold": 10}`),
		cond("p2", "hard", "structural", `{"metric": "tech.rsi_14", "op": "gt", "threshold": 80, "persistence": {"consecutive_checks": 3}}`),
		cond("s1", "soft", "fatal", `{"judge_rubric": "a dilution"}`),
	}
	same := []CompCond{locked[0], locked[1], locked[2]}
	for _, c := range []struct {
		name    string
		prop    []CompCond
		verdict string
	}{
		{"unchanged", same, "same"},
		{"renamed ids keep their match by metric", []CompCond{cond("x1", "hard", "fatal", `{"metric": "price.spot", "op": "lt", "threshold": 10}`), locked[1], locked[2]}, "same"},
		{"a higher floor trips sooner", []CompCond{cond("p1", "hard", "fatal", `{"metric": "price.spot", "op": "lt", "threshold": 11}`), locked[1], locked[2]}, "stricter"},
		{"a lower ceiling trips sooner", []CompCond{locked[0], cond("p2", "hard", "structural", `{"metric": "tech.rsi_14", "op": "gt", "threshold": 70, "persistence": {"consecutive_checks": 3}}`), locked[2]}, "stricter"},
		{"a raised severity", []CompCond{locked[0], cond("p2", "hard", "fatal", `{"metric": "tech.rsi_14", "op": "gt", "threshold": 80, "persistence": {"consecutive_checks": 3}}`), locked[2]}, "stricter"},
		{"fewer checks to fail", []CompCond{locked[0], cond("p2", "hard", "structural", `{"metric": "tech.rsi_14", "op": "gt", "threshold": 80, "persistence": {"consecutive_checks": 2}}`), locked[2]}, "stricter"},
		{"an added condition", append(append([]CompCond{}, same...), cond("p3", "hard", "watch", `{"metric": "price.pct_from_cost", "op": "lt", "threshold": -30}`)), "stricter"},
		{"a dropped condition", []CompCond{locked[0], locked[1]}, "looser"},
		{"a lower floor trips later", []CompCond{cond("p1", "hard", "fatal", `{"metric": "price.spot", "op": "lt", "threshold": 9}`), locked[1], locked[2]}, "looser"},
		{"a lowered severity", []CompCond{cond("p1", "hard", "structural", `{"metric": "price.spot", "op": "lt", "threshold": 10}`), locked[1], locked[2]}, "looser"},
		{"more checks to fail", []CompCond{locked[0], cond("p2", "hard", "structural", `{"metric": "tech.rsi_14", "op": "gt", "threshold": 80, "persistence": {"consecutive_checks": 5}}`), locked[2]}, "looser"},
		{"a rewritten soft condition counts as dropped", []CompCond{locked[0], locked[1], cond("s9", "soft", "fatal", `{"judge_rubric": "a dilution, reworded"}`)}, "looser"},
		{"adds one, drops one", []CompCond{locked[0], locked[2], cond("p3", "hard", "fatal", `{"metric": "price.pct_from_cost", "op": "lt", "threshold": -30}`)}, "looser"},
		{"an eq bar changed", []CompCond{locked[0], locked[1], locked[2], cond("p4", "hard", "watch", `{"metric": "tech.above_200w_ma", "op": "eq", "threshold": 1}`)}, "stricter"},
	} {
		if got := CompareConditions(locked, c.prop); got.Verdict != c.verdict {
			t.Errorf("%s: %s, want %s (%+v)", c.name, got.Verdict, c.verdict, got)
		}
	}
	eqLocked := []CompCond{cond("e", "hard", "watch", `{"metric": "tech.above_200w_ma", "op": "eq", "threshold": 1}`)}
	if got := CompareConditions(eqLocked, []CompCond{cond("e", "hard", "watch", `{"metric": "tech.above_200w_ma", "op": "eq", "threshold": 0}`)}); got.Verdict != "looser" {
		t.Errorf("a changed eq bar cannot be ordered, so it is looser: %s", got.Verdict)
	}
}

func TestLockState(t *testing.T) {
	now := mustTime()
	for _, c := range []struct {
		ps   []LockPredicate
		want string
	}{
		{[]LockPredicate{{Severity: "fatal", State: "holding"}}, LockUnchecked},
		{[]LockPredicate{{Severity: "fatal", State: "holding", LastChecked: &now}}, LockHolding},
		{[]LockPredicate{{Severity: "fatal", State: "holding", LastChecked: &now}, {Severity: "watch", State: "tripping", LastChecked: &now}}, LockTripping},
		{[]LockPredicate{{Severity: "structural", State: "broken", LastChecked: &now}, {Severity: "fatal", State: "tripping"}}, LockFailing},
		{[]LockPredicate{{Severity: "fatal", State: "broken", LastChecked: &now}, {Severity: "structural", State: "broken"}}, LockBroken},
	} {
		if got := lockState(c.ps); got != c.want {
			t.Errorf("%+v: %s, want %s", c.ps, got, c.want)
		}
	}
}

func mustTime() time.Time { return time.Date(2026, 10, 15, 21, 30, 0, 0, time.UTC) }
