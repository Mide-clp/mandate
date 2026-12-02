package ledger

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// TestStatusWords walks the five rules in order with the default tolerances.
func TestStatusWords(t *testing.T) {
	tol := DefaultTolerances()
	now := time.Date(2026, 10, 9, 14, 30, 0, 0, time.UTC)
	old := now.Add(-time.Hour)
	fresh := now.Add(-time.Minute)
	report := func(amount string, asOf time.Time, method, currency string) *Report {
		return &Report{Reported: dec(amount), AsOf: asOf, Method: method, Currency: currency}
	}
	cases := []struct {
		name string
		p    Pair
		want string
	}{
		{"unpriced wins over everything", Pair{Provider: "anthropic", Metered: dec("1"), UnversionedRows: 3, DistinctModels: 1, Method: MethodCostReport, Report: report("1", now, MethodCostReport, "USD"), NewestRow: &old}, StatusUnpriced},
		{"manual without a report", Pair{Provider: "anthropic", Metered: dec("1"), DistinctModels: 1, Method: MethodManual, NewestRow: &old}, StatusNoReport},
		{"google manual without a report", Pair{Provider: "google", Metered: dec("1"), DistinctModels: 1, Method: MethodManual}, StatusNoReport},
		{"only a CNY report", Pair{Provider: "deepseek", Metered: dec("1"), DistinctModels: 1, Method: MethodBalance, OnlyForeign: true, NewestRow: &old}, StatusNoReport},
		{"automatic without a report yet", Pair{Provider: "anthropic", Metered: dec("1"), DistinctModels: 1, Method: MethodCostReport, NewestRow: &old}, StatusPending},
		{"automatic, newest row younger than the window", Pair{Provider: "deepseek", Metered: dec("1"), DistinctModels: 1, Method: MethodBalance, Report: report("1", now, MethodBalance, "USD"), NewestRow: &fresh}, StatusPending},
		{"automatic, report older than newest row plus window", Pair{Provider: "deepseek", Metered: dec("1"), DistinctModels: 1, Method: MethodBalance, Report: report("1", old.Add(2*time.Minute), MethodBalance, "USD"), NewestRow: &old}, StatusPending},
		{"matched inside one model's cent", Pair{Provider: "anthropic", Metered: dec("4.92"), DistinctModels: 1, Method: MethodCostReport, Report: report("4.915", now, MethodCostReport, "USD"), NewestRow: &old}, StatusMatched},
		{"matched with three models", Pair{Provider: "anthropic", Metered: dec("4.92"), DistinctModels: 3, Method: MethodCostReport, Report: report("4.895", now, MethodCostReport, "USD"), NewestRow: &old}, StatusMatched},
		{"off by with one model", Pair{Provider: "anthropic", Metered: dec("4.92"), DistinctModels: 1, Method: MethodCostReport, Report: report("4.87", now, MethodCostReport, "USD"), NewestRow: &old}, "Off by $0.050"},
		{"manual with a pasted report compares", Pair{Provider: "google", Metered: dec("0.55"), DistinctModels: 1, Method: MethodManual, Report: report("4.98", now, MethodManual, "USD")}, "Off by $4.43"},
		{"deepseek tolerance adds the biggest call", Pair{Provider: "deepseek", Metered: dec("0.0275"), DistinctModels: 1, MaxCall: dec("0.0275"), Method: MethodBalance, Report: report("0.06", now, MethodBalance, "USD"), NewestRow: &old}, StatusMatched},
	}
	for _, c := range cases {
		c.p.Now = now
		if c.p.Day == "" {
			c.p.Day = "2026-10-09"
		}
		got := Status(c.p, tol)
		if got.Status != c.want {
			t.Errorf("%s: want %q, got %q", c.name, c.want, got.Status)
		}
	}
}

func TestToleranceAndInbox(t *testing.T) {
	tol := DefaultTolerances()
	now := time.Now()
	old := now.Add(-time.Hour)
	p := Pair{Provider: "deepseek", Metered: dec("1.00"), DistinctModels: 2, MaxCall: dec("0.30"), Method: MethodBalance, Now: now, NewestRow: &old}
	if got := Tolerance(p, tol); !got.Equal(dec("0.32")) {
		t.Fatalf("want 0.32, got %s", got)
	}
	p.Provider = "anthropic"
	if got := Tolerance(p, tol); !got.Equal(dec("0.02")) {
		t.Fatalf("want 0.02, got %s", got)
	}
	// inbox: abs(delta) > max(0.50, 5% of reported)
	p.Report = &Report{Reported: dec("4.98"), AsOf: now, Method: MethodCostReport, Currency: "USD"}
	p.Metered = dec("0.55")
	p.Method = MethodCostReport
	o := Status(p, tol)
	if o.Status != "Off by $4.43" || !o.Inbox {
		t.Fatalf("want an inbox row for the 0.55 case, got %s inbox=%v", o.Status, o.Inbox)
	}
	if len(o.Causes) == 0 {
		t.Fatal("an Off by row lists its causes")
	}
	p.Metered = dec("4.60")
	o = Status(p, tol)
	if o.Status != "Off by $0.380" || o.Inbox {
		t.Fatalf("0.38 is over tolerance but under the inbox floor: %s inbox=%v", o.Status, o.Inbox)
	}
	p.Report.Reported = dec("40.00")
	p.Metered = dec("38.00")
	o = Status(p, tol)
	if o.Status[:6] != "Off by" || o.Inbox {
		t.Fatalf("2.00 is under 5 percent of 40: %s inbox=%v", o.Status, o.Inbox)
	}
}

func TestMethodNotesNeverSayAutomaticForManual(t *testing.T) {
	now := time.Date(2026, 10, 9, 14, 20, 0, 0, time.UTC)
	cases := map[string]string{
		MethodNote(MethodCostReport, &now, "anthropic"): "cost_report, as of 14:20 UTC, typically 5 min behind",
		MethodNote(MethodBalance, &now, "deepseek"):     "balance-derived, sampled 14:20 UTC",
		MethodNote(MethodManual, &now, "google"):        "manual, pasted 14:20 UTC",
		MethodNote(MethodManual, nil, "google"):         "harness estimate only, paste the AI Studio figure",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("want %q, got %q", want, got)
		}
	}
	if Automatic(MethodManual) {
		t.Fatal("manual is never automatic")
	}
}
