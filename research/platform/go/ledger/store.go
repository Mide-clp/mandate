package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func decArg(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return d.StringFixed(8)
}

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

const rowColumns = `id, run_id::text, bundle_id::text, subject_id::text, job_id::text, kind, provider, model, called_at, turn, request_id,
	usage_raw, uncached_input, cache_write_5m, cache_write_1h, cache_read, output, thoughts, web_searches, rate_tier, price_table_version,
	cost_uncached_input::text, cost_cache_write::text, cost_cache_read::text, cost_output::text, cost_tools::text, cost_usd::text, unpriced_reason, estimated_usd::text`

func scanRow(rows pgx.Rows) (Row, error) {
	var r Row
	var ws *int64
	var cu, cw, cr, co, ct, cs, est *string
	err := rows.Scan(&r.ID, &r.RunID, &r.BundleID, &r.SubjectID, &r.JobID, &r.Kind, &r.Provider, &r.Model, &r.CalledAt, &r.Turn, &r.RequestID,
		&r.UsageRaw, &r.UncachedInput, &r.CacheWrite5m, &r.CacheWrite1h, &r.CacheRead, &r.Output, &r.Thoughts, &ws, &r.RateTier, &r.PriceTableVersion,
		&cu, &cw, &cr, &co, &ct, &cs, &r.UnpricedReason, &est)
	if err != nil {
		return r, err
	}
	r.WebSearches = ws
	r.CostUncachedInput = parseDec(cu)
	r.CostCacheWrite = parseDec(cw)
	r.CostCacheRead = parseDec(cr)
	r.CostOutput = parseDec(co)
	r.CostTools = parseDec(ct)
	r.CostUSD = parseDec(cs)
	r.EstimatedUSD = parseDec(est)
	return r, nil
}

func parseDec(s *string) *decimal.Decimal {
	if s == nil {
		return nil
	}
	d, err := decimal.NewFromString(*s)
	if err != nil {
		return nil
	}
	return &d
}

func mustDec(s *string) decimal.Decimal {
	if d := parseDec(s); d != nil {
		return *d
	}
	return decimal.Zero
}

// DBTX is a pool or a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Insert writes one row and returns its id.
func Insert(ctx context.Context, pool DBTX, r *Row) error {
	var ws any
	if r.WebSearches != nil {
		ws = int32(*r.WebSearches)
	}
	return pool.QueryRow(ctx, `insert into cost_ledger (run_id, bundle_id, subject_id, job_id, kind, provider, model, called_at, turn, request_id,
		usage_raw, uncached_input, cache_write_5m, cache_write_1h, cache_read, output, thoughts, web_searches, rate_tier, price_table_version,
		cost_uncached_input, cost_cache_write, cost_cache_read, cost_output, cost_tools, cost_usd, unpriced_reason, estimated_usd)
		values ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
		$21::numeric, $22::numeric, $23::numeric, $24::numeric, $25::numeric, $26::numeric, $27, $28::numeric) returning id`,
		r.RunID, r.BundleID, r.SubjectID, r.JobID, r.Kind, r.Provider, r.Model, r.CalledAt, r.Turn, r.RequestID,
		r.UsageRaw, r.UncachedInput, r.CacheWrite5m, r.CacheWrite1h, r.CacheRead, r.Output, r.Thoughts, ws, r.RateTier, r.PriceTableVersion,
		decArg(r.CostUncachedInput), decArg(r.CostCacheWrite), decArg(r.CostCacheRead), decArg(r.CostOutput), decArg(r.CostTools), decArg(r.CostUSD), r.UnpricedReason,
		estimateArg(r),
	).Scan(&r.ID)
}

// estimateArg is the estimate to store: only on an unpriced row.
func estimateArg(r *Row) any {
	if r.CostUSD != nil {
		return nil
	}
	return decArg(r.EstimatedUSD)
}

// RunRows lists a run's rows in call order.
func RunRows(ctx context.Context, pool *pgxpool.Pool, runID string) ([]Row, error) {
	rows, err := pool.Query(ctx, `select `+rowColumns+` from cost_ledger where run_id = $1 order by called_at, turn, id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RefreshRunCache writes runs.cost_usd from the run's ledger rows: SQL sum
// skips nulls, so the cache is null only when every row is unpriced.
func RefreshRunCache(ctx context.Context, pool DBTX, runID string) error {
	_, err := pool.Exec(ctx, `update runs set cost_usd = (select sum(cost_usd) from cost_ledger where run_id = $1::uuid) where id = $1::uuid`, runID)
	return err
}

// RefreshBundleCache does the same for run_bundles.cost_usd.
func RefreshBundleCache(ctx context.Context, pool DBTX, bundleID string) error {
	_, err := pool.Exec(ctx, `update run_bundles set cost_usd = (select sum(cost_usd) from cost_ledger where bundle_id = $1::uuid) where id = $1::uuid`, bundleID)
	return err
}

// DailyBudget is the budgets row (migration 0016), the one the worker
// stops at; before that row exists, the legacy settings row, then
// MANDATE_RESEARCH_DAILY_BUDGET_USD.
func DailyBudget(ctx context.Context, pool *pgxpool.Pool) decimal.Decimal {
	var daily *decimal.Decimal
	if err := pool.QueryRow(ctx, `select daily_usd from budgets where id = 1`).Scan(&daily); err == nil && daily != nil && daily.IsPositive() {
		return *daily
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `select value from settings where key = 'daily_budget_usd'`).Scan(&raw); err == nil {
		var v float64
		if json.Unmarshal(raw, &v) == nil && v > 0 {
			return decimal.NewFromFloat(v)
		}
	}
	if v, err := decimal.NewFromString(strings.TrimSpace(os.Getenv("MANDATE_RESEARCH_DAILY_BUDGET_USD"))); err == nil && v.IsPositive() {
		return v
	}
	return decimal.NewFromInt(20)
}

// LoadTolerances reads the Tune group, falling back to the defaults.
func LoadTolerances(ctx context.Context, pool *pgxpool.Pool) Tolerances {
	t := DefaultTolerances()
	var raw []byte
	if err := pool.QueryRow(ctx, `select value from settings where key = 'reconciliation_tolerances'`).Scan(&raw); err != nil {
		return t
	}
	var v struct {
		PerModelCents *float64 `json:"per_model_cents"`
		PendingMin    *float64 `json:"pending_window_min"`
		InboxFloor    *float64 `json:"inbox_floor"`
		InboxPercent  *float64 `json:"inbox_percent"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return t
	}
	if v.PerModelCents != nil {
		t.PerModelCents = decimal.NewFromFloat(*v.PerModelCents)
	}
	if v.PendingMin != nil {
		t.PendingWindow = time.Duration(*v.PendingMin * float64(time.Minute))
	}
	if v.InboxFloor != nil {
		t.InboxFloor = decimal.NewFromFloat(*v.InboxFloor)
	}
	if v.InboxPercent != nil {
		t.InboxPercent = decimal.NewFromFloat(*v.InboxPercent)
	}
	return t
}

// Home is the body of GET /api/money/home.
type Home struct {
	SpentToday         string `json:"spent_today"`
	BudgetToday        string `json:"budget_today"`
	UnpricedCallsToday int    `json:"unpriced_calls_today"`
	// EstimatedToday is the part of SpentToday that is estimated: unpriced
	// calls counted at their estimate (the budget counts them too).
	EstimatedToday string   `json:"estimated_today"`
	CallsToday     int      `json:"calls_today"`
	Estimated      bool     `json:"estimated"`
	ReportedToday  *string  `json:"reported_today"`
	ReportedCovers []string `json:"reported_covers"`
	CheckedAt      *string  `json:"checked_at"`
	Delta          *string  `json:"delta"`
	DayUTC         string   `json:"day_utc"`
	// App is whose spend SpentToday counts (research by default), and
	// ByApp is today's spend of every app, labelled, never one unlabelled
	// sum. The reported comparison (Delta) is always against every app's
	// metered spend: a provider bills the platform's one key.
	App   string            `json:"app"`
	ByApp map[string]string `json:"by_app"`
}

// Today is the UTC date.
func Today(now time.Time) string { return now.UTC().Format("2006-01-02") }

// preferredReports returns the chosen report per provider for one day:
// cost_report over balance_drift over manual, USD first; OnlyForeign is
// set when the provider's only reports are in another currency.
func preferredReports(ctx context.Context, pool *pgxpool.Pool, from, to string) (map[string]map[string]*Report, map[string]map[string]bool, error) {
	rows, err := pool.Query(ctx, `select provider, day_utc::text, reported::text, currency, method, as_of, source
		from provider_reports where day_utc between $1::date and $2::date and model is null
		order by provider, day_utc, case method when 'cost_report' then 0 when 'balance_drift' then 1 else 2 end`, from, to)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	reports := map[string]map[string]*Report{}
	foreign := map[string]map[string]bool{}
	for rows.Next() {
		var provider, day, reported, currency, method string
		var asOf time.Time
		var source []byte
		if err := rows.Scan(&provider, &day, &reported, &currency, &method, &asOf, &source); err != nil {
			return nil, nil, err
		}
		if reports[provider] == nil {
			reports[provider] = map[string]*Report{}
			foreign[provider] = map[string]bool{}
		}
		if currency != "USD" {
			if reports[provider][day] == nil {
				foreign[provider][day] = true
			}
			continue
		}
		if reports[provider][day] != nil {
			continue
		}
		var src map[string]any
		_ = json.Unmarshal(source, &src)
		d, _ := decimal.NewFromString(reported)
		reports[provider][day] = &Report{Reported: d, Currency: currency, Method: method, AsOf: asOf, Source: src}
		foreign[provider][day] = false
	}
	return reports, foreign, rows.Err()
}

// HomeNumbers computes the two Home lines from the ledger and the reports,
// for the research app's spend.
func HomeNumbers(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Home, error) {
	return HomeNumbersApp(ctx, pool, now, AppResearch)
}

// Apps a money read may ask for (events.ParseApp gives the same values).
const (
	AppResearch = "research"
	AppAll      = "all"
)

// HomeNumbersApp is HomeNumbers for one app's spend (research, meme or
// all), with every app's spend in ByApp.
func HomeNumbersApp(ctx context.Context, pool *pgxpool.Pool, now time.Time, app string) (Home, error) {
	day := Today(now)
	out := Home{DayUTC: day, ReportedCovers: []string{}, BudgetToday: Money(DailyBudget(ctx, pool)), App: app, ByApp: map[string]string{}}
	rows, err := pool.Query(ctx, `select provider, app, coalesce(sum(cost_usd), 0)::text, count(*), count(*) filter (where cost_usd is null),
		coalesce(sum(estimated_usd) filter (where cost_usd is null), 0)::text
		from cost_ledger where day_utc = $1::date group by provider, app order by provider, app`, day)
	if err != nil {
		return out, err
	}
	metered := map[string]decimal.Decimal{}
	byApp := map[string]decimal.Decimal{}
	total, estimated := decimal.Zero, decimal.Zero
	for rows.Next() {
		var provider, rowApp, sum, est string
		var calls, unpriced int
		if err := rows.Scan(&provider, &rowApp, &sum, &calls, &unpriced, &est); err != nil {
			rows.Close()
			return out, err
		}
		d, _ := decimal.NewFromString(sum)
		e, _ := decimal.NewFromString(est)
		metered[provider] = metered[provider].Add(d)
		byApp[rowApp] = byApp[rowApp].Add(d).Add(e)
		if app != AppAll && rowApp != app {
			continue
		}
		total = total.Add(d).Add(e)
		estimated = estimated.Add(e)
		out.CallsToday += calls
		out.UnpricedCallsToday += unpriced
	}
	rows.Close()
	for a, v := range byApp {
		out.ByApp[a] = Money(v)
	}
	out.SpentToday = Money(total)
	out.EstimatedToday = Money(estimated)
	if estimated.IsPositive() {
		out.Estimated = true
	}
	reports, _, err := preferredReports(ctx, pool, day, day)
	if err != nil {
		return out, err
	}
	reported := decimal.Zero
	covered := decimal.Zero
	var oldest *time.Time
	any := false
	for provider, byDay := range reports {
		rep := byDay[day]
		if rep == nil {
			continue
		}
		any = true
		out.ReportedCovers = append(out.ReportedCovers, provider)
		reported = reported.Add(rep.Reported)
		covered = covered.Add(metered[provider])
		if oldest == nil || rep.AsOf.Before(*oldest) {
			t := rep.AsOf
			oldest = &t
		}
	}
	sortStrings(out.ReportedCovers)
	for provider := range metered {
		if reports[provider] == nil || reports[provider][day] == nil {
			out.Estimated = true
		}
	}
	if any {
		s := Money(reported)
		out.ReportedToday = &s
		c := oldest.UTC().Format(time.RFC3339)
		out.CheckedAt = &c
		d := Money(covered.Sub(reported))
		out.Delta = &d
	} else if len(metered) > 0 {
		out.Estimated = true
	}
	return out, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Summary is the body of GET /api/money/summary, for the research app.
func Summary(ctx context.Context, pool *pgxpool.Pool, from, to string) (map[string]any, error) {
	return SummaryApp(ctx, pool, from, to, AppResearch)
}

// appWhere is the condition for one app's ledger rows; app is research,
// meme or all (checked by the route with events.ParseApp).
func appWhere(alias, app string) string {
	col := "app"
	if alias != "" {
		col = alias + ".app"
	}
	switch app {
	case AppAll:
		return "true"
	case "meme":
		return col + " = 'meme'"
	}
	return col + " = 'research'"
}

// SummaryApp is Summary for one app (research, meme or all).
func SummaryApp(ctx context.Context, pool *pgxpool.Pool, from, to, app string) (map[string]any, error) {
	var runs, subjects int
	var spent string
	var estimatedSum string
	if err := pool.QueryRow(ctx, `select count(distinct run_id), count(distinct subject_id), coalesce(sum(cost_usd), 0)::text,
		coalesce(sum(estimated_usd) filter (where cost_usd is null), 0)::text
		from cost_ledger where day_utc between $1::date and $2::date and `+appWhere("", app), from, to).Scan(&runs, &subjects, &spent, &estimatedSum); err != nil {
		return nil, err
	}
	total, _ := decimal.NewFromString(spent)
	est, _ := decimal.NewFromString(estimatedSum)
	// spent is priced rows only; estimated is the unpriced calls (and the
	// backfilled runs) counted at their estimate, shown beside it.
	out := map[string]any{"from": from, "to": to, "app": app, "runs": runs, "subjects": subjects, "spent": Money(total), "estimated": Money(est),
		"avg_cost_per_run": nil, "avg_per_subject": nil, "spent_this_bundle": nil}
	if runs > 0 {
		out["avg_cost_per_run"] = Money(total.Div(decimal.NewFromInt(int64(runs))))
	}
	if subjects > 0 {
		out["avg_per_subject"] = Money(total.Div(decimal.NewFromInt(int64(subjects))))
	}
	var bundleID *string
	var bundleCost *string
	var bundleRuns int
	err := pool.QueryRow(ctx, `select b.id::text, (select sum(cost_usd) from cost_ledger l where l.bundle_id = b.id)::text,
		(select count(distinct run_id) from cost_ledger l where l.bundle_id = b.id)
		from run_bundles b where b.finished_at is not null and (b.finished_at at time zone 'UTC')::date between $1::date and $2::date
		order by b.finished_at desc limit 1`, from, to).Scan(&bundleID, &bundleCost, &bundleRuns)
	if err == nil && bundleID != nil {
		var cost *string
		if d := parseDec(bundleCost); d != nil {
			s := Money(*d)
			cost = &s
		}
		out["spent_this_bundle"] = map[string]any{"bundle_id": *bundleID, "cost_usd": cost, "runs": bundleRuns}
	}
	return out, nil
}

var groupExpr = map[string]string{
	"day":      "l.day_utc::text",
	"kind":     "l.kind",
	"provider": "l.provider",
	"model":    "l.model",
	"subject":  "l.subject_id::text",
	"bundle":   "l.bundle_id::text",
	"run":      "l.run_id::text",
	"app":      "l.app",
}

// Grouped is the body of GET /api/money/ledger: one row per group with the
// cost, call and run counts and the token buckets. token_kind pivots each
// group into one row per bucket.
func Grouped(ctx context.Context, pool *pgxpool.Pool, from, to string, groupBy []string) ([]map[string]any, error) {
	return GroupedApp(ctx, pool, from, to, groupBy, AppResearch)
}

// GroupedApp is Grouped for one app (research, meme or all); group_by may
// also name app.
func GroupedApp(ctx context.Context, pool *pgxpool.Pool, from, to string, groupBy []string, app string) ([]map[string]any, error) {
	var keys, exprs []string
	tokenKind := false
	for _, g := range groupBy {
		g = strings.TrimSpace(g)
		if g == "token_kind" {
			tokenKind = true
			continue
		}
		if e, ok := groupExpr[g]; ok {
			keys = append(keys, g)
			exprs = append(exprs, e)
		} else if g != "" {
			return nil, fmt.Errorf("unknown group_by %q", g)
		}
	}
	sel := ""
	grp := ""
	if len(exprs) > 0 {
		sel = strings.Join(exprs, ", ") + ", "
		grp = "group by " + strings.Join(exprs, ", ") + " order by " + strings.Join(exprs, ", ")
	}
	q := `select ` + sel + `coalesce(sum(cost_usd), 0)::text, count(*), count(distinct run_id), count(*) filter (where cost_usd is null),
		sum(uncached_input), sum(cache_write_5m) + sum(cache_write_1h), sum(cache_read), sum(output), sum(thoughts), sum(web_searches),
		coalesce(sum(cost_uncached_input), 0)::text, coalesce(sum(cost_cache_write), 0)::text, coalesce(sum(cost_cache_read), 0)::text,
		coalesce(sum(cost_output), 0)::text, coalesce(sum(cost_tools), 0)::text,
		(select max(s.name) from subjects s where s.id = any(array_agg(l.subject_id))) as subject_name
		from cost_ledger l where l.day_utc between $1::date and $2::date and ` + appWhere("l", app) + ` ` + grp
	rows, err := pool.Query(ctx, q, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		strs := make([]*string, len(keys))
		ptrs := make([]any, 0, len(keys)+16)
		for i := range strs {
			ptrs = append(ptrs, &strs[i])
		}
		var sum string
		var calls, runs, unpriced int
		var tUn, tCw, tCr, tOut, tTh, tWs *int64
		var cUn, cCw, cCr, cOut, cTools string
		var subjectName *string
		ptrs = append(ptrs, &sum, &calls, &runs, &unpriced, &tUn, &tCw, &tCr, &tOut, &tTh, &tWs, &cUn, &cCw, &cCr, &cOut, &cTools, &subjectName)
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		base := map[string]any{}
		for i, k := range keys {
			base[k] = strs[i]
			if k == "subject" {
				base["subject_name"] = subjectName
			}
		}
		tokens := map[string]any{"uncached_input": tUn, "cache_write": tCw, "cache_read": tCr, "output": tOut, "thoughts": tTh, "web_searches": tWs}
		if !tokenKind {
			row := map[string]any{"cost_usd": fixed8(sum), "calls": calls, "runs": runs, "unpriced_calls": unpriced, "tokens": tokens}
			for k, v := range base {
				row[k] = v
			}
			out = append(out, row)
			continue
		}
		kinds := []struct {
			name   string
			tokens *int64
			cost   *string
		}{
			{"uncached_input", tUn, &cUn}, {"cache_write", tCw, &cCw}, {"cache_read", tCr, &cCr},
			{"output", tOut, &cOut}, {"thoughts", tTh, nil}, {"web_searches", tWs, &cTools},
		}
		for _, k := range kinds {
			row := map[string]any{"token_kind": k.name, "calls": calls, "runs": runs, "unpriced_calls": unpriced,
				"tokens": map[string]any{k.name: k.tokens}, "cost_usd": nil}
			if k.cost != nil {
				row["cost_usd"] = fixed8(*k.cost)
			}
			for kk, v := range base {
				row[kk] = v
			}
			out = append(out, row)
		}
	}
	return out, rows.Err()
}

func fixed8(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return Money(d)
}

// ReconRow is one row of GET /api/money/reconciliation.
type ReconRow struct {
	Provider        string   `json:"provider"`
	DayUTC          string   `json:"day_utc"`
	Metered         string   `json:"metered"`
	Reported        *string  `json:"reported"`
	Delta           *string  `json:"delta"`
	Status          string   `json:"status"`
	Method          string   `json:"method"`
	MethodNote      string   `json:"method_note"`
	AsOf            *string  `json:"as_of"`
	Currency        *string  `json:"currency"`
	Tolerance       string   `json:"tolerance"`
	Estimated       bool     `json:"estimated"`
	Causes          []string `json:"causes"`
	Calls           int      `json:"calls"`
	UnpricedCalls   int      `json:"unpriced_calls"`
	UnversionedRows int      `json:"unversioned_rows"`
	Inbox           bool     `json:"inbox"`
}

// Reconciliation computes one row per (provider, day_utc) in the window.
// methodFor names the method each provider uses now.
func Reconciliation(ctx context.Context, pool *pgxpool.Pool, from, to string, now time.Time, methodFor func(string) string) ([]ReconRow, error) {
	tol := LoadTolerances(ctx, pool)
	rows, err := pool.Query(ctx, `select provider, day_utc::text, coalesce(sum(cost_usd), 0)::text, count(*),
		count(*) filter (where cost_usd is null), count(*) filter (where price_table_version is null),
		count(distinct model), coalesce(max(cost_usd), 0)::text, max(called_at),
		bool_or(unpriced_reason = 'sdk_estimate_only'), bool_or(cache_write_5m is not null or cache_write_1h is not null), bool_or(thoughts is not null)
		from cost_ledger where day_utc between $1::date and $2::date group by provider, day_utc order by day_utc desc, provider`, from, to)
	if err != nil {
		return nil, err
	}
	pairs := []Pair{}
	seen := map[string]bool{}
	for rows.Next() {
		var p Pair
		var metered, maxCall string
		var newest *time.Time
		var sdk, cw, th *bool
		if err := rows.Scan(&p.Provider, &p.Day, &metered, &p.Calls, &p.UnpricedCalls, &p.UnversionedRows, &p.DistinctModels, &maxCall, &newest, &sdk, &cw, &th); err != nil {
			rows.Close()
			return nil, err
		}
		p.Metered, _ = decimal.NewFromString(metered)
		p.MaxCall, _ = decimal.NewFromString(maxCall)
		p.NewestRow = newest
		p.HasSDKEstimate = sdk != nil && *sdk
		p.HasCacheWrite = cw != nil && *cw
		p.HasThoughts = th != nil && *th
		pairs = append(pairs, p)
		seen[p.Provider+"|"+p.Day] = true
	}
	rows.Close()
	reports, foreign, err := preferredReports(ctx, pool, from, to)
	if err != nil {
		return nil, err
	}
	for provider, byDay := range reports {
		for day := range byDay {
			if !seen[provider+"|"+day] {
				pairs = append(pairs, Pair{Provider: provider, Day: day})
			}
		}
		for day, f := range foreign[provider] {
			if f && !seen[provider+"|"+day] {
				pairs = append(pairs, Pair{Provider: provider, Day: day})
				seen[provider+"|"+day] = true
			}
		}
	}
	out := make([]ReconRow, 0, len(pairs))
	for _, p := range pairs {
		p.Now = now
		p.Method = methodFor(p.Provider)
		if byDay := reports[p.Provider]; byDay != nil {
			p.Report = byDay[p.Day]
			p.OnlyForeign = p.Report == nil && foreign[p.Provider][p.Day]
		}
		o := Status(p, tol)
		row := ReconRow{Provider: p.Provider, DayUTC: p.Day, Metered: Money(p.Metered), Status: o.Status, Method: p.Method,
			Tolerance: Money(o.Tolerance), Estimated: o.Estimated, Causes: o.Causes, Calls: p.Calls, UnpricedCalls: p.UnpricedCalls,
			UnversionedRows: p.UnversionedRows, Inbox: o.Inbox}
		if row.Causes == nil {
			row.Causes = []string{}
		}
		var asOf *time.Time
		if p.Report != nil {
			t := p.Report.AsOf
			asOf = &t
			s := Money(p.Report.Reported)
			row.Reported = &s
			row.Currency = &p.Report.Currency
			row.Method = p.Report.Method
			a := t.UTC().Format(time.RFC3339)
			row.AsOf = &a
		} else if p.OnlyForeign {
			row.Currency = foreignCurrency(ctx, pool, p.Provider, p.Day)
		}
		if o.Delta != nil {
			d := Money(*o.Delta)
			row.Delta = &d
		}
		row.MethodNote = MethodNote(row.Method, asOf, p.Provider)
		out = append(out, row)
	}
	return out, nil
}

func foreignCurrency(ctx context.Context, pool *pgxpool.Pool, provider, day string) *string {
	var c string
	if err := pool.QueryRow(ctx, `select currency from provider_reports where provider = $1 and day_utc = $2::date and currency <> 'USD' order by as_of desc limit 1`, provider, day).Scan(&c); err != nil {
		return nil
	}
	return &c
}

// ManualReport stores the operator's pasted figure for a day.
func ManualReport(ctx context.Context, pool *pgxpool.Pool, provider, day string, reported decimal.Decimal, currency string) error {
	if currency == "" {
		currency = "USD"
	}
	_, err := pool.Exec(ctx, `insert into provider_reports (provider, day_utc, model, reported, currency, method, as_of, source)
		values ($1, $2::date, null, $3::numeric, $4, 'manual', now(), '{"by": "operator"}')
		on conflict (provider, day_utc, model, method) do update set reported = excluded.reported, currency = excluded.currency, as_of = now()`,
		provider, day, reported.StringFixed(8), currency)
	if err != nil {
		// model is null, so the unique index never fires: replace by hand
		_, _ = pool.Exec(ctx, `delete from provider_reports where provider = $1 and day_utc = $2::date and model is null and method = 'manual'`, provider, day)
		_, err = pool.Exec(ctx, `insert into provider_reports (provider, day_utc, model, reported, currency, method, as_of, source)
			values ($1, $2::date, null, $3::numeric, $4, 'manual', now(), '{"by": "operator"}')`, provider, day, reported.StringFixed(8), currency)
	}
	return err
}

// upsertReport replaces the provider-level row for (provider, day, method).
// model is null on these rows, which the unique constraint treats as
// distinct, so the replace is a delete and an insert in one transaction.
func upsertReport(ctx context.Context, pool *pgxpool.Pool, provider, day, method string, reported decimal.Decimal, currency string, asOf time.Time, source any) error {
	src, _ := json.Marshal(source)
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from provider_reports where provider = $1 and day_utc = $2::date and model is null and method = $3`, provider, day, method); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into provider_reports (provider, day_utc, model, reported, currency, method, as_of, source)
			values ($1, $2::date, null, $3::numeric, $4, $5, $6, $7)`, provider, day, reported.StringFixed(8), currency, method, asOf, src)
		return err
	})
}

// PriceUnpriced is the Tune action: every row with a null version gets the
// table's version, and a cost where the table now has the model. Returns
// the number of rows visited and the number newly priced.
func PriceUnpriced(ctx context.Context, pool *pgxpool.Pool, table *Table) (int, int, error) {
	rows, err := pool.Query(ctx, `select `+rowColumns+` from cost_ledger where price_table_version is null order by id`)
	if err != nil {
		return 0, 0, err
	}
	var list []Row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			rows.Close()
			return 0, 0, err
		}
		list = append(list, r)
	}
	rows.Close()
	priced := 0
	touchedRuns := map[string]bool{}
	touchedBundles := map[string]bool{}
	for i := range list {
		r := &list[i]
		Reprice(r, table)
		if r.CostUSD != nil {
			priced++
			if r.RunID != nil {
				touchedRuns[*r.RunID] = true
			}
			if r.BundleID != nil {
				touchedBundles[*r.BundleID] = true
			}
		}
		var ws any
		if r.WebSearches != nil {
			ws = int32(*r.WebSearches)
		}
		if _, err := pool.Exec(ctx, `update cost_ledger set uncached_input = $2, cache_write_5m = $3, cache_write_1h = $4, cache_read = $5, output = $6,
			thoughts = $7, web_searches = $8, rate_tier = $9, price_table_version = $10, cost_uncached_input = $11::numeric, cost_cache_write = $12::numeric,
			cost_cache_read = $13::numeric, cost_output = $14::numeric, cost_tools = $15::numeric, cost_usd = $16::numeric, unpriced_reason = $17,
			estimated_usd = case when $16::numeric is null then estimated_usd end where id = $1`,
			r.ID, r.UncachedInput, r.CacheWrite5m, r.CacheWrite1h, r.CacheRead, r.Output, r.Thoughts, ws, r.RateTier, r.PriceTableVersion,
			decArg(r.CostUncachedInput), decArg(r.CostCacheWrite), decArg(r.CostCacheRead), decArg(r.CostOutput), decArg(r.CostTools), decArg(r.CostUSD), r.UnpricedReason); err != nil {
			return len(list), priced, err
		}
	}
	for id := range touchedRuns {
		_ = RefreshRunCache(ctx, pool, id)
	}
	for id := range touchedBundles {
		_ = RefreshBundleCache(ctx, pool, id)
	}
	return len(list), priced, nil
}

// providerOfModel names the provider of a historical run from its model
// id, for the backfill only: those runs predate runs.provider for scouts.
func providerOfModel(model string) string {
	switch {
	case strings.HasPrefix(model, "claude-"):
		return "anthropic"
	case strings.HasPrefix(model, "deepseek-"):
		return "deepseek"
	case strings.HasPrefix(model, "gemini-"):
		return "google"
	}
	return ""
}

func kindOfRun(role, promptVersion string) string {
	// the roles registry knows every deep dive role's ledger kind (a stock's
	// devil's advocate bills as contrarian)
	if k := RoleKind(role); k != "" {
		return k
	}
	if strings.HasPrefix(promptVersion, "scout") {
		return "scout"
	}
	return "other"
}

// Backfill writes one ledger row per existing run that stored a usage
// object, priced with the table at the tier of the run's start, and one
// sdk_estimate_only row per Anthropic SDK run with the old estimate kept in
// usage_raw. It runs once, guarded by the ledger_backfill setting.
func Backfill(ctx context.Context, pool *pgxpool.Pool, table *Table) (int, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `select value from settings where key = 'ledger_backfill'`).Scan(&raw); err != nil {
		return 0, nil
	}
	if strings.Trim(string(raw), `"`) != "pending" {
		return 0, nil
	}
	rows, err := pool.Query(ctx, `select r.id::text, r.job_id::text, r.bundle_id::text, r.subject_id::text, r.model, coalesce(r.provider, ''), coalesce(r.role, ''),
		r.prompt_version, r.started_at, r.cost_usd::text, r.turns, r.report->'usage', coalesce(r.loop, '')
		from runs r where (r.report ? 'usage' or r.loop = 'claude_sdk') and r.model not like 'code:%'
		and not exists (select 1 from cost_ledger l where l.run_id = r.id) order by r.started_at`)
	if err != nil {
		return 0, err
	}
	type src struct {
		id, job, bundle, subject, model, provider, role, pv, loop string
		started                                                   time.Time
		cost                                                      *string
		turns                                                     *int
		usage                                                     []byte
	}
	var srcs []src
	for rows.Next() {
		var s src
		var job, bundle, subject *string
		if err := rows.Scan(&s.id, &job, &bundle, &subject, &s.model, &s.provider, &s.role, &s.pv, &s.started, &s.cost, &s.turns, &s.usage, &s.loop); err != nil {
			rows.Close()
			return 0, err
		}
		s.job, s.bundle, s.subject = deref(job), deref(bundle), deref(subject)
		srcs = append(srcs, s)
	}
	rows.Close()
	n := 0
	for _, s := range srcs {
		provider := s.provider
		if provider == "" {
			provider = providerOfModel(s.model)
		}
		if provider == "" {
			continue
		}
		var r Row
		if len(s.usage) > 0 && string(s.usage) != "null" {
			var usage map[string]any
			_ = json.Unmarshal(s.usage, &usage)
			r = PriceCall(provider, s.model, usage, s.started, table)
		} else if s.loop == "claude_sdk" {
			r = Row{Provider: provider, Model: s.model, CalledAt: s.started.UTC(), Turn: 1, UnpricedReason: ptrS(SDKEstimateOnly)}
			raw := map[string]any{"sdk_total_cost_usd": nil, "turns": s.turns, "note": "backfilled: the SDK's local list-price estimate, usage not captured"}
			if s.cost != nil {
				raw["sdk_total_cost_usd"] = *s.cost
			}
			r.UsageRaw, _ = json.Marshal(raw)
		} else {
			continue
		}
		if s.turns != nil && *s.turns > 0 {
			r.Turn = *s.turns
		}
		r.Kind = kindOfRun(s.role, s.pv)
		r.RunID = ptrS(s.id)
		r.JobID = nilIfEmpty(s.job)
		r.BundleID = nilIfEmpty(s.bundle)
		r.SubjectID = nilIfEmpty(s.subject)
		if err := Insert(ctx, pool, &r); err != nil {
			return n, fmt.Errorf("run %s: %w", s.id, err)
		}
		if err := RefreshRunCache(ctx, pool, s.id); err != nil {
			return n, err
		}
		if s.bundle != "" {
			_ = RefreshBundleCache(ctx, pool, s.bundle)
		}
		n++
	}
	_, err = pool.Exec(ctx, `update settings set value = to_jsonb($1::text), updated_at = now() where key = 'ledger_backfill'`,
		"done "+time.Now().UTC().Format(time.RFC3339)+" rows="+strconv.Itoa(n))
	return n, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// RoleKind maps a run's role to its ledger kind. The research app registers
// its roles registry here at start (core/internal/roles); an unregistered
// role, or no registry, falls through to the prompt version rule.
var RoleKind = func(role string) string { return "" }

// KindOfRun is the ledger kind of a run with this role and prompt version.
func KindOfRun(role, promptVersion string) string { return kindOfRun(role, promptVersion) }
