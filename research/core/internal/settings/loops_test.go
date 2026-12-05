package settings

import (
	"context"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/alerts"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

type countSender struct{ texts []string }

func (c *countSender) Send(_ context.Context, text string) alerts.Delivery {
	c.texts = append(c.texts, text)
	return alerts.Delivery{Channel: "test", OK: true}
}

func setKnob(t *testing.T, a *API, key string, v any) {
	t.Helper()
	b, _ := jsonMarshal(v)
	if _, _, err := PutKnob(context.Background(), a.Pool, key, b, Change{Actor: "test"}); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
}

func TestHousekeepingRulesRunAndHonourSettings(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	_, a := newClient(t, pool)
	for _, q := range []string{`delete from alerts where dedupe_key like 'budget:%' or dedupe_key like 'paused:%'`,
		`insert into cost_ledger (kind, provider, model, called_at, usage_raw, cost_usd) values ('scout', 'anthropic', 'claude-haiku-5-5', now(), '{"hk":1}', 0.6)`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// Other packages' tests also spend today in a shared test database (and estimates count), so the budget is
	// set from today's real total: spend lands at two thirds of it, past the 50% warning and short of 100%.
	sp, err := SpendNow(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update budgets set daily_usd = $1, warn_percents = '{50,100}' where id = 1`, sp.Today.Mul(decimal.NewFromFloat(1.5)).Round(8)); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `delete from cost_ledger where usage_raw = '{"hk":1}'`)
	s := &countSender{}
	setKnob(t, a, "alerts_channel", "telegram")
	setKnob(t, a, "alert_events", []string{"budget_threshold"})
	if err := BudgetWarnings(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	if len(s.texts) != 1 || !strings.Contains(s.texts[0], "50%") {
		t.Fatalf("one warning at 50%%: %v", s.texts)
	}
	_ = BudgetWarnings(ctx, pool, s) // a second pass repeats nothing
	if len(s.texts) != 1 {
		t.Fatalf("repeated: %v", s.texts)
	}
	// console only: recorded, not sent
	setKnob(t, a, "alerts_channel", "console")
	_, _ = pool.Exec(ctx, `update budgets set daily_usd = 0.5 where id = 1`)
	_ = BudgetWarnings(ctx, pool, s)
	var held string
	_ = pool.QueryRow(ctx, `select delivery->>'held' from alerts where dedupe_key like 'budget:day:%:100'`).Scan(&held)
	if len(s.texts) != 1 || held != "console" {
		t.Fatalf("console only: sent %v held %q", s.texts, held)
	}
	setKnob(t, a, "alerts_channel", nil)
	setKnob(t, a, "alert_events", nil)

	// quiet hours across midnight
	setKnob(t, a, "quiet_hours_start", "22:00")
	setKnob(t, a, "quiet_hours_end", "07:00")
	if !alerts.InQuiet(ctx, pool, time.Date(2026, 10, 11, 23, 30, 0, 0, time.UTC)) || alerts.InQuiet(ctx, pool, time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("quiet hours")
	}
	setKnob(t, a, "quiet_hours_start", nil)
	setKnob(t, a, "quiet_hours_end", nil)

	// the rules that drop or delete do nothing until set, and their SQL runs
	for _, f := range []func() (int, error){func() (int, error) { return DropBelowScore(ctx, pool) }} {
		if n, err := f(); err != nil || n != 0 {
			t.Fatalf("off by default: %d %v", n, err)
		}
	}
	setKnob(t, a, "drop_below_score", 5)
	setKnob(t, a, "keep_session_logs_days", 3650)
	setKnob(t, a, "keep_evidence_days", 3650)
	setKnob(t, a, "keep_snapshots_days", 3650)
	if _, err := DropBelowScore(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := Retention(ctx, pool, "/nonexistent-workspace"); err != nil {
		t.Fatal(err)
	}
	if err := PausedAlerts(ctx, pool, s); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"drop_below_score", "keep_session_logs_days", "keep_evidence_days", "keep_snapshots_days"} {
		setKnob(t, a, k, nil)
	}
	if knobs.Int(ctx, pool, "drop_below_score") != 0 {
		t.Fatal("clearing a knob returns its default")
	}
}
