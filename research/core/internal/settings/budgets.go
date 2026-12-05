package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Budgets is the budgets row. Money is decimal on the wire as a string.
type Budgets struct {
	DailyUSD          *decimal.Decimal `json:"daily_usd"`
	MonthlyUSD        *decimal.Decimal `json:"monthly_usd"`
	PerSessionUSD     *decimal.Decimal `json:"per_session_usd"`
	PerBundleUSD      *decimal.Decimal `json:"per_bundle_usd"`
	TierDeepShare     decimal.Decimal  `json:"tier_deep_share"`
	TierStandardShare decimal.Decimal  `json:"tier_standard_share"`
	AtCap             string           `json:"at_cap"`
	WarnPercents      []int            `json:"warn_percents"`
}

// Defaults for fields no process has filled yet (they match the compose
// file's environment as of 11 Oct 2026). The per session figure was 2 USD
// until the 9 Oct 2026 spend review; 0.50 applies to new installs only, an
// existing row is the operator's to change.
var (
	DefaultDaily      = decimal.NewFromInt(20)
	DefaultPerSession = decimal.RequireFromString("0.50")
	DefaultPerBundle  = decimal.NewFromInt(6)
)

// BootstrapBudgets makes sure the row exists and fills the daily cap from
// the core's own MANDATE_RESEARCH_DAILY_BUDGET_USD the first time; the worker fills
// the per session and per bundle figures from its environment the same way.
func BootstrapBudgets(ctx context.Context, pool *pgxpool.Pool) error {
	daily := DefaultDaily
	if v, err := decimal.NewFromString(strings.TrimSpace(os.Getenv("MANDATE_RESEARCH_DAILY_BUDGET_USD"))); err == nil && v.IsPositive() {
		daily = v
	}
	_, err := pool.Exec(ctx, `insert into budgets (id, daily_usd) values (1, $1) on conflict (id) do update
		set daily_usd = coalesce(budgets.daily_usd, excluded.daily_usd)`, daily)
	return err
}

// GetBudgets reads the row with defaults filled in for display.
func GetBudgets(ctx context.Context, q knobs.Querier) (Budgets, error) {
	var b Budgets
	err := q.QueryRow(ctx, `select daily_usd, monthly_usd, per_session_usd, per_bundle_usd, tier_deep_share, tier_standard_share,
		at_cap, warn_percents from budgets where id = 1`).Scan(&b.DailyUSD, &b.MonthlyUSD, &b.PerSessionUSD, &b.PerBundleUSD,
		&b.TierDeepShare, &b.TierStandardShare, &b.AtCap, &b.WarnPercents)
	if err == pgx.ErrNoRows {
		b = Budgets{TierDeepShare: decimal.NewFromFloat(0.5), TierStandardShare: decimal.NewFromFloat(0.2), AtCap: "wait", WarnPercents: []int{50, 80, 100}}
		err = nil
	}
	if b.DailyUSD == nil {
		d := DefaultDaily
		b.DailyUSD = &d
	}
	if b.PerSessionUSD == nil {
		d := DefaultPerSession
		b.PerSessionUSD = &d
	}
	if b.PerBundleUSD == nil {
		d := DefaultPerBundle
		b.PerBundleUSD = &d
	}
	if b.WarnPercents == nil {
		b.WarnPercents = []int{}
	}
	return b, err
}

// BudgetsInput is a PUT body: every field optional, only the given ones
// change. clear_monthly removes the monthly cap.
type BudgetsInput struct {
	DailyUSD          *decimal.Decimal `json:"daily_usd"`
	MonthlyUSD        *decimal.Decimal `json:"monthly_usd"`
	ClearMonthly      bool             `json:"clear_monthly"`
	PerSessionUSD     *decimal.Decimal `json:"per_session_usd"`
	PerBundleUSD      *decimal.Decimal `json:"per_bundle_usd"`
	TierDeepShare     *decimal.Decimal `json:"tier_deep_share"`
	TierStandardShare *decimal.Decimal `json:"tier_standard_share"`
	AtCap             *string          `json:"at_cap"`
	WarnPercents      []int            `json:"warn_percents"`
}

var maxBudget = decimal.NewFromInt(10000)

// Apply merges an input over a row and validates the result.
func (b Budgets) Apply(in BudgetsInput) (Budgets, error) {
	if in.DailyUSD != nil {
		b.DailyUSD = in.DailyUSD
	}
	if in.MonthlyUSD != nil {
		b.MonthlyUSD = in.MonthlyUSD
	}
	if in.ClearMonthly {
		b.MonthlyUSD = nil
	}
	if in.PerSessionUSD != nil {
		b.PerSessionUSD = in.PerSessionUSD
	}
	if in.PerBundleUSD != nil {
		b.PerBundleUSD = in.PerBundleUSD
	}
	if in.TierDeepShare != nil {
		b.TierDeepShare = *in.TierDeepShare
	}
	if in.TierStandardShare != nil {
		b.TierStandardShare = *in.TierStandardShare
	}
	if in.AtCap != nil {
		b.AtCap = *in.AtCap
	}
	if in.WarnPercents != nil {
		b.WarnPercents = in.WarnPercents
	}
	return b, b.Validate()
}

// Validate refuses what would stop or unleash Mandate by accident.
func (b Budgets) Validate() error {
	one := decimal.NewFromInt(1)
	switch {
	case b.DailyUSD == nil || !b.DailyUSD.IsPositive():
		return refuse("The daily budget must be more than $0. To stop everything, use the stop switch instead.")
	case b.DailyUSD.GreaterThan(maxBudget):
		return refuse("The daily budget can be at most $10,000.")
	case b.MonthlyUSD != nil && !b.MonthlyUSD.IsPositive():
		return refuse("The monthly budget must be more than $0, or turned off.")
	case b.MonthlyUSD != nil && b.MonthlyUSD.LessThan(*b.DailyUSD):
		return refuse("The monthly budget cannot be smaller than one day's budget.")
	case b.PerSessionUSD == nil || !b.PerSessionUSD.IsPositive():
		return refuse("The budget per AI session must be more than $0.")
	case b.PerSessionUSD.GreaterThan(*b.DailyUSD):
		return refuse("One AI session cannot be allowed more than the whole day's budget.")
	case b.PerBundleUSD == nil || !b.PerBundleUSD.IsPositive():
		return refuse("The budget per research case must be more than $0.")
	case b.PerBundleUSD.GreaterThan(*b.DailyUSD):
		return refuse("One research case cannot be allowed more than the whole day's budget.")
	case b.TierDeepShare.IsNegative() || b.TierDeepShare.GreaterThan(one) || b.TierStandardShare.IsNegative() || b.TierStandardShare.GreaterThan(one):
		return refuse("The tier gates are shares of the day's budget, from 0% to 100%.")
	case b.TierDeepShare.LessThan(b.TierStandardShare):
		return refuse("The expensive tier should need at least as much budget left as the standard tier.")
	case b.AtCap != "wait" && b.AtCap != "stop":
		return refuse("At the cap Mandate either waits for tomorrow or stops and tells you.")
	}
	if len(b.WarnPercents) > 6 {
		return refuse("Pick at most six warning points.")
	}
	seen := map[int]bool{}
	for _, p := range b.WarnPercents {
		if p < 1 || p > 100 {
			return refuse("Warning points are percentages from 1 to 100.")
		}
		if seen[p] {
			return refuse(fmt.Sprintf("The warning at %d%% is listed twice.", p))
		}
		seen[p] = true
	}
	return nil
}

// PutBudgets validates and writes, with an audit row of the whole before
// and after.
func PutBudgets(ctx context.Context, pool *pgxpool.Pool, in BudgetsInput, c Change) (int64, Budgets, error) {
	var id int64
	var next Budgets
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into budgets (id) values (1) on conflict (id) do nothing`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `select 1 from budgets where id = 1 for update`); err != nil {
			return err
		}
		cur, err := GetBudgets(ctx, tx)
		if err != nil {
			return err
		}
		next, err = cur.Apply(in)
		if err != nil {
			return err
		}
		sort.Ints(next.WarnPercents)
		if err := writeBudgets(ctx, tx, next); err != nil {
			return err
		}
		id, err = audit(ctx, tx, AreaBudgets, "budgets", cur, next, c)
		return err
	})
	return id, next, err
}

func writeBudgets(ctx context.Context, tx pgx.Tx, b Budgets) error {
	_, err := tx.Exec(ctx, `update budgets set daily_usd = $1, monthly_usd = $2, per_session_usd = $3, per_bundle_usd = $4,
		tier_deep_share = $5, tier_standard_share = $6, at_cap = $7, warn_percents = $8, updated_at = now() where id = 1`,
		b.DailyUSD, b.MonthlyUSD, b.PerSessionUSD, b.PerBundleUSD, b.TierDeepShare, b.TierStandardShare, b.AtCap, b.WarnPercents)
	return err
}

// restoreBudgets writes a whole old row back (revert).
func restoreBudgets(ctx context.Context, pool *pgxpool.Pool, raw json.RawMessage, c Change) (int64, error) {
	var old Budgets
	if err := json.Unmarshal(raw, &old); err != nil {
		return 0, refuse("that change cannot be read back")
	}
	in := BudgetsInput{DailyUSD: old.DailyUSD, MonthlyUSD: old.MonthlyUSD, ClearMonthly: old.MonthlyUSD == nil,
		PerSessionUSD: old.PerSessionUSD, PerBundleUSD: old.PerBundleUSD, TierDeepShare: &old.TierDeepShare,
		TierStandardShare: &old.TierStandardShare, AtCap: &old.AtCap, WarnPercents: old.WarnPercents}
	if in.WarnPercents == nil {
		in.WarnPercents = []int{}
	}
	id, _, err := PutBudgets(ctx, pool, in, c)
	return id, err
}

// DayClause is the SQL predicate on cost_ledger for "today" under the
// budget_day knob, with its one argument (the time zone).
func DayClause(ctx context.Context, q knobs.Querier) (string, string) {
	if knobs.String(ctx, q, "budget_day") == "local" {
		return `(called_at at time zone $1)::date = (now() at time zone $1)::date`, knobs.Location(ctx, q).String()
	}
	return `day_utc = (now() at time zone $1)::date`, "UTC"
}

// MonthClause is the same for this month.
func MonthClause(ctx context.Context, q knobs.Querier) (string, string) {
	if knobs.String(ctx, q, "budget_day") == "local" {
		return `date_trunc('month', called_at at time zone $1) = date_trunc('month', now() at time zone $1)`, knobs.Location(ctx, q).String()
	}
	return `date_trunc('month', day_utc::timestamp) = date_trunc('month', now() at time zone $1)`, "UTC"
}

// Spend is spend so far today and this month, total and per AI service.
type Spend struct {
	Today     decimal.Decimal            `json:"today"`
	Month     decimal.Decimal            `json:"month"`
	TodayBy   map[string]decimal.Decimal `json:"today_by_provider"`
	MonthBy   map[string]decimal.Decimal `json:"month_by_provider"`
	Unpriced  int                        `json:"unpriced_calls_today"`
	BudgetDay string                     `json:"budget_day"`
	TimeZone  string                     `json:"time_zone"`
}

// SpendNow reads the ledger under the budget_day knob.
func SpendNow(ctx context.Context, pool *pgxpool.Pool) (Spend, error) {
	s := Spend{TodayBy: map[string]decimal.Decimal{}, MonthBy: map[string]decimal.Decimal{}, BudgetDay: knobs.String(ctx, pool, "budget_day"),
		TimeZone: knobs.Location(ctx, pool).String()}
	day, tz := DayClause(ctx, pool)
	month, _ := MonthClause(ctx, pool)
	for _, part := range []struct {
		where string
		by    map[string]decimal.Decimal
		total *decimal.Decimal
	}{{day, s.TodayBy, &s.Today}, {month, s.MonthBy, &s.Month}} {
		rows, err := pool.Query(ctx, `select provider, coalesce(sum(cost_usd), 0) from cost_ledger where `+part.where+` group by provider`, tz)
		if err != nil {
			return s, err
		}
		for rows.Next() {
			var p string
			var v decimal.Decimal
			if err := rows.Scan(&p, &v); err != nil {
				rows.Close()
				return s, err
			}
			part.by[p] = v
			*part.total = part.total.Add(v)
		}
		rows.Close()
	}
	_ = pool.QueryRow(ctx, `select count(*) from cost_ledger where cost_usd is null and `+day, tz).Scan(&s.Unpriced)
	return s, nil
}
