// Package costs is the arithmetic behind what the agent costs (F27) and the
// daily limits (F13): today's spend by role against one daily AI budget,
// optional per-role shares of it, what the budget holds back, and the cap on
// proposals filed per day. Every AI call is priced when it is made and
// written to ai_cost; this package only sums rows the caller passes. The
// budget day runs from 00:00 to 24:00 UTC.
//
// Ported from the harness's core/internal/controls/budgets.go (commit
// 6053522e, pick H33): SpendToday (line 117), Compute (193) and Holds. Changes:
// no database reads; one daily budget with a per-role share replaces the
// per-stage budgets of the nine research stages; the deep-dive headroom and
// asks rules are cut; the reset is UTC midnight instead of the budget_day
// knob. Figures are priced at call time and are not checked against the
// provider's bill.
package costs

import (
	"fmt"
	"math"
	"time"

	"github.com/mide-clp/mandate/internal/reading"
)

// Roles in display order: the four investigation roles and the question
// answerer.
var Roles = []string{"market", "token", "challenger", "memo", "ask"}

// Row is one ai_cost row.
type Row struct {
	Role  string
	USD   float64
	At    time.Time
	RunID int64
}

// Spend is one day's AI spend split by role.
type Spend struct {
	Total  float64            `json:"total"`
	ByRole map[string]float64 `json:"by_role"`
	Calls  map[string]int     `json:"calls"`
}

// DayStart is the start of the UTC day holding t.
func DayStart(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// SpendOn sums the rows of the UTC day holding day.
func SpendOn(rows []Row, day time.Time) Spend {
	sp := Spend{ByRole: map[string]float64{}, Calls: map[string]int{}}
	from := DayStart(day)
	to := from.Add(24 * time.Hour)
	for _, r := range rows {
		at := r.At.UTC()
		if at.Before(from) || !at.Before(to) || math.IsNaN(r.USD) {
			continue
		}
		sp.Total += r.USD
		sp.ByRole[r.Role] += r.USD
		sp.Calls[r.Role]++
	}
	return sp
}

// SpendToday sums today's rows.
func SpendToday(rows []Row, now time.Time) Spend { return SpendOn(rows, now) }

// MonthToDate sums the rows of the UTC month holding now, up to now.
func MonthToDate(rows []Row, now time.Time) float64 {
	n := now.UTC()
	from := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
	sum := 0.0
	for _, r := range rows {
		if at := r.At.UTC(); !at.Before(from) && !at.After(n) {
			sum += r.USD
		}
	}
	return sum
}

// AveragePerRun is the mean cost of the investigations that have rows; ok is
// false when there are none.
func AveragePerRun(rows []Row) (avg float64, runs int, ok bool) {
	by := map[int64]float64{}
	for _, r := range rows {
		if r.RunID != 0 {
			by[r.RunID] += r.USD
		}
	}
	if len(by) == 0 {
		return 0, 0, false
	}
	sum := 0.0
	for _, v := range by {
		sum += v
	}
	return sum / float64(len(by)), len(by), true
}

// Budget is the daily AI budget and an optional share of it per role
// (fractions; a role with no share has only the daily cap).
type Budget struct {
	DailyUSD  float64            `json:"daily_usd"`
	RoleShare map[string]float64 `json:"role_share"`
}

// Allowance is one role's share against its spend today.
type Allowance struct {
	Role      string  `json:"role"`
	Has       bool    `json:"has_share"`
	BudgetUSD float64 `json:"budget_usd"`
	SpentUSD  float64 `json:"spent_usd"`
	LeftUSD   float64 `json:"left_usd"`
	AtBudget  bool    `json:"at_budget"`
}

// Ledger is the day's money as the claim rules see it.
type Ledger struct {
	DailyUSD float64              `json:"daily_usd"`
	Spend    Spend                `json:"spend"`
	Roles    map[string]Allowance `json:"roles"`
	LeftUSD  float64              `json:"left_usd"`
	AtCap    bool                 `json:"at_cap"`
	ResetsAt time.Time            `json:"resets_at"`
}

// Compute applies the budget to a day's spend.
func Compute(b Budget, sp Spend, now time.Time) Ledger {
	l := Ledger{DailyUSD: b.DailyUSD, Spend: sp, Roles: map[string]Allowance{}, ResetsAt: DayStart(now).Add(24 * time.Hour)}
	for _, role := range Roles {
		a := Allowance{Role: role, SpentUSD: sp.ByRole[role]}
		if share, ok := b.RoleShare[role]; ok && share > 0 && b.DailyUSD > 0 {
			a.Has, a.BudgetUSD = true, share*b.DailyUSD
			a.LeftUSD = math.Max(0, a.BudgetUSD-a.SpentUSD)
			a.AtBudget = a.SpentUSD >= a.BudgetUSD-1e-9
		}
		l.Roles[role] = a
	}
	l.LeftUSD = math.Max(0, b.DailyUSD-sp.Total)
	l.AtCap = b.DailyUSD > 0 && sp.Total >= b.DailyUSD-1e-9
	return l
}

// Hold is why a role does not start now.
type Hold struct {
	Role     string `json:"role"`
	Reason   string `json:"reason"`
	Sentence string `json:"sentence"`
}

func until(t time.Time) string { return reading.When(t) }

// Holds lists the roles the budget holds back now: every role when the daily
// budget is spent, else each role at its own share.
func (l Ledger) Holds() map[string]Hold {
	out := map[string]Hold{}
	if l.AtCap {
		reason := fmt.Sprintf("The daily AI budget of %s is spent", reading.Cost(l.DailyUSD))
		for _, r := range Roles {
			out[r] = Hold{Role: r, Reason: reason, Sentence: reason + ", so new work waits until " + until(l.ResetsAt) + " UTC."}
		}
		return out
	}
	for _, r := range Roles {
		a := l.Roles[r]
		if a.Has && a.AtBudget {
			reason := fmt.Sprintf("%s reached its %s share of the daily AI budget", RoleLabel(r), reading.Cost(a.BudgetUSD))
			out[r] = Hold{Role: r, Reason: reason, Sentence: reason + ", so it waits until " + until(l.ResetsAt) + " UTC."}
		}
	}
	return out
}

// CanStart says whether an investigation estimated at estimateUSD may start
// with what is left today.
func (l Ledger) CanStart(estimateUSD float64) (bool, string) {
	if l.DailyUSD <= 0 {
		return true, ""
	}
	if l.AtCap || estimateUSD > l.LeftUSD+1e-9 {
		return false, fmt.Sprintf("Looking into it is estimated at %s and the daily AI budget has %s left, so it waits until %s UTC.",
			reading.Cost(estimateUSD), reading.Cost(l.LeftUSD), until(l.ResetsAt))
	}
	return true, ""
}

// ProposalCap checks the cap on proposals filed per UTC day. ok is false
// when filing one more would pass the cap; the sentence names the cap.
func ProposalCap(filedToday, maxPerDay int) (bool, string) {
	if maxPerDay <= 0 {
		return false, "Your limit on fixes a day is zero, so no fix can be proposed."
	}
	word := "fixes"
	if maxPerDay == 1 {
		word = "fix"
	}
	if filedToday >= maxPerDay {
		return false, fmt.Sprintf("%d fixes were proposed since 00:00 UTC, your limit of %d %s a day, so this one is not proposed.", filedToday, maxPerDay, word)
	}
	return true, fmt.Sprintf("%d of %d %s a day proposed since 00:00 UTC.", filedToday, maxPerDay, word)
}

// RoleLabel names a part of the agent as the app shows it ("Market checker").
func RoleLabel(role string) string {
	switch role {
	case "market":
		return "Market checker"
	case "token":
		return "Token checker"
	case "challenger":
		return "Doubter"
	case "memo":
		return "Note writer"
	case "ask":
		return "Questions to the agent"
	}
	return role
}
