package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// NoAI is what the page, the API and every waiting job say when every AI
// service is turned off.
const NoAI = "No AI service is on: AI jobs wait in the queue and nothing is spent until you turn one back on."

// AllOff reports whether every AI service is turned off.
func AllOff(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) bool {
	var on int
	if err := q.QueryRow(ctx, `select count(*) from provider_settings where enabled`).Scan(&on); err != nil {
		return false
	}
	return on == 0
}

// Providers are the AI services the worker has runners for.
var Providers = []string{"anthropic", "deepseek", "google"}

func knownProvider(p string) bool {
	for _, x := range Providers {
		if x == p {
			return true
		}
	}
	return false
}

// ProviderSettings is one provider_settings row.
type ProviderSettings struct {
	Provider       string           `json:"provider"`
	Enabled        bool             `json:"enabled"`
	DailyCapUSD    *decimal.Decimal `json:"daily_cap_usd"`
	MonthlyCapUSD  *decimal.Decimal `json:"monthly_cap_usd"`
	MaxConcurrent  *int             `json:"max_concurrent"`
	PreferredModel *string          `json:"preferred_model"`
	Note           *string          `json:"note"`
}

// ProviderView is a service card: its settings, why it is usable or
// paused, its key's presence (never the key), credit left where the
// service says, and spend against its own caps.
type ProviderView struct {
	ProviderSettings
	Name             string           `json:"name"`
	Usable           bool             `json:"usable"`
	State            string           `json:"state"` // usable, off, cooldown, over_cap, no_key
	Why              string           `json:"why"`
	CooldownUntil    *time.Time       `json:"cooldown_until"`
	Key              string           `json:"key"` // present, missing, unknown
	KeyReportedBy    string           `json:"key_reported_by"`
	LastSuccess      *time.Time       `json:"last_success"`
	LastError        *string          `json:"last_error"`
	LastErrorAt      *time.Time       `json:"last_error_at"`
	SpentToday       decimal.Decimal  `json:"spent_today"`
	SpentMonth       decimal.Decimal  `json:"spent_month"`
	Credit           json.RawMessage  `json:"credit"`
	CreditAt         *time.Time       `json:"credit_at"`
	CatalogCheckedAt *time.Time       `json:"catalog_checked_at"`
	CatalogOKAt      *time.Time       `json:"catalog_ok_at"`
	CatalogError     *string          `json:"catalog_error"`
	Models           int              `json:"models"`
	CapLeft          *decimal.Decimal `json:"cap_left"`
}

const selectProvider = `select provider, enabled, daily_cap_usd, monthly_cap_usd, max_concurrent, preferred_model, note from provider_settings`

func scanProvider(row pgx.Row) (ProviderSettings, error) {
	var p ProviderSettings
	err := row.Scan(&p.Provider, &p.Enabled, &p.DailyCapUSD, &p.MonthlyCapUSD, &p.MaxConcurrent, &p.PreferredModel, &p.Note)
	return p, err
}

// ProviderViews builds every card.
func ProviderViews(ctx context.Context, pool *pgxpool.Pool) ([]ProviderView, error) {
	spend, err := SpendNow(ctx, pool)
	if err != nil {
		return nil, err
	}
	// a service's own cap counts what the worker counts: the priced cost,
	// else the estimate an unpriced row carries (live.spend), so the cards,
	// the resolved chains and Controls agree on who is at its cap
	counted := countedBy(ctx, pool)
	out := []ProviderView{}
	for _, name := range Providers {
		p, err := scanProvider(pool.QueryRow(ctx, selectProvider+` where provider = $1`, name))
		if err == pgx.ErrNoRows {
			p = ProviderSettings{Provider: name, Enabled: true}
		} else if err != nil {
			return nil, err
		}
		v := ProviderView{ProviderSettings: p, Name: providerLabel(name), SpentToday: spend.TodayBy[name], SpentMonth: spend.MonthBy[name]}
		var credit []byte
		_ = pool.QueryRow(ctx, `select credit, credit_at, catalog_checked_at, catalog_ok_at, catalog_error from provider_settings where provider = $1`, name).
			Scan(&credit, &v.CreditAt, &v.CatalogCheckedAt, &v.CatalogOKAt, &v.CatalogError)
		if len(credit) > 0 {
			v.Credit = credit
		}
		_ = pool.QueryRow(ctx, `select count(*) from model_catalog where provider = $1 and (listed or source = 'manual')`, name).Scan(&v.Models)
		var available bool = true
		_ = pool.QueryRow(ctx, `select available, cooldown_until from provider_status where provider = $1`, name).Scan(&available, &v.CooldownUntil)
		cooling := !available && (v.CooldownUntil == nil || v.CooldownUntil.After(time.Now()))
		v.Key, v.KeyReportedBy = keyPresence(ctx, pool, name)
		_ = pool.QueryRow(ctx, `select max(called_at) from cost_ledger where provider = $1 and cost_usd is not null`, name).Scan(&v.LastSuccess)
		_ = pool.QueryRow(ctx, `select left(error, 200), finished_at from runs where provider = $1 and status = 'failed' and error is not null
			order by finished_at desc nulls last limit 1`, name).Scan(&v.LastError, &v.LastErrorAt)
		if p.DailyCapUSD != nil {
			left := p.DailyCapUSD.Sub(v.SpentToday)
			v.CapLeft = &left
		}
		switch {
		case !p.Enabled:
			v.State, v.Why = "off", "Turned off by you. Nothing is sent to it; jobs use the next service in each list."
		case v.Key == "missing":
			v.State, v.Why = "no_key", "No key: add it to the keys folder as "+name+"_api_key."
		case cooling:
			v.State, v.Why = "cooldown", "Paused after an error from the service."
			if v.CooldownUntil != nil {
				v.Why = "Paused after an error from the service; tries again at " + v.CooldownUntil.UTC().Format("15:04") + " UTC."
			}
		case p.DailyCapUSD != nil && !counted[0][name].LessThan(*p.DailyCapUSD):
			v.State, v.Why = "over_cap", "Spent its own daily cap; it rests until tomorrow."
		case p.MonthlyCapUSD != nil && !counted[1][name].LessThan(*p.MonthlyCapUSD):
			v.State, v.Why = "over_cap", "Spent its own monthly cap; it rests until next month."
		default:
			v.State, v.Usable, v.Why = "usable", true, "Usable now."
		}
		out = append(out, v)
	}
	return out, nil
}

// keyPresence: the worker reports the keys it can read at the start of
// every job (connection_status key_<provider>); the core's own mount counts
// too. It never reads or returns the key itself.
func keyPresence(ctx context.Context, pool *pgxpool.Pool, provider string) (string, string) {
	var present *bool
	var by string
	err := pool.QueryRow(ctx, `select present, reported_by from connection_status where name = $1`, "key_"+provider).Scan(&present, &by)
	if err == nil && present != nil {
		if *present {
			return "present", by
		}
		if !KeyMounted(provider) {
			return "missing", by
		}
	}
	if KeyMounted(provider) {
		return "present", "core"
	}
	return "unknown", ""
}

// KeyEnv names each provider's key variable.
var KeyEnv = map[string]string{"anthropic": "ANTHROPIC_API_KEY", "deepseek": "DEEPSEEK_API_KEY", "google": "GEMINI_API_KEY"}

// KeyMounted reports whether the core can read a non-empty key.
func KeyMounted(provider string) bool {
	return readKey(provider) != ""
}

// readKey reads a provider key from its secret file (or variable). Only
// the list clients use the value.
func readKey(provider string) string {
	env := KeyEnv[provider]
	if env == "" {
		return ""
	}
	if v := strings.TrimSpace(os.Getenv(env)); v != "" {
		return v
	}
	if f := strings.TrimSpace(os.Getenv(env + "_FILE")); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			return string(bytes.TrimSpace(b))
		}
	}
	return ""
}

// ProviderInput is a PUT body; only given fields change. A cap set to null
// with clear_daily_cap or clear_monthly_cap removes it.
type ProviderInput struct {
	Enabled         *bool            `json:"enabled"`
	DailyCapUSD     *decimal.Decimal `json:"daily_cap_usd"`
	ClearDailyCap   bool             `json:"clear_daily_cap"`
	MonthlyCapUSD   *decimal.Decimal `json:"monthly_cap_usd"`
	ClearMonthlyCap bool             `json:"clear_monthly_cap"`
	MaxConcurrent   *int             `json:"max_concurrent"`
	ClearConcurrent bool             `json:"clear_max_concurrent"`
	PreferredModel  *string          `json:"preferred_model"`
	Note            *string          `json:"note"`
}

// PutProvider validates and writes one service's settings.
func PutProvider(ctx context.Context, pool *pgxpool.Pool, name string, in ProviderInput, c Change) (int64, ProviderSettings, error) {
	if !knownProvider(name) {
		return 0, ProviderSettings{}, refuse("There is no AI service called " + name + ".")
	}
	var id int64
	var next ProviderSettings
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into provider_settings (provider) values ($1) on conflict do nothing`, name); err != nil {
			return err
		}
		cur, err := scanProvider(tx.QueryRow(ctx, selectProvider+` where provider = $1 for update`, name))
		if err != nil {
			return err
		}
		next = cur
		if in.Enabled != nil {
			next.Enabled = *in.Enabled
		}
		if in.DailyCapUSD != nil {
			next.DailyCapUSD = in.DailyCapUSD
		}
		if in.ClearDailyCap {
			next.DailyCapUSD = nil
		}
		if in.MonthlyCapUSD != nil {
			next.MonthlyCapUSD = in.MonthlyCapUSD
		}
		if in.ClearMonthlyCap {
			next.MonthlyCapUSD = nil
		}
		if in.MaxConcurrent != nil {
			next.MaxConcurrent = in.MaxConcurrent
		}
		if in.ClearConcurrent {
			next.MaxConcurrent = nil
		}
		if in.PreferredModel != nil {
			pm := strings.TrimSpace(*in.PreferredModel)
			if pm == "" {
				next.PreferredModel = nil
			} else {
				next.PreferredModel = &pm
			}
		}
		if in.Note != nil {
			n := strings.TrimSpace(*in.Note)
			next.Note = &n
			if n == "" {
				next.Note = nil
			}
		}
		if err := validateProvider(ctx, tx, next); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update provider_settings set enabled = $2, daily_cap_usd = $3, monthly_cap_usd = $4,
			max_concurrent = $5, preferred_model = $6, note = $7, updated_at = now() where provider = $1`,
			name, next.Enabled, next.DailyCapUSD, next.MonthlyCapUSD, next.MaxConcurrent, next.PreferredModel, next.Note); err != nil {
			return err
		}
		id, err = audit(ctx, tx, AreaProvider, name, cur, next, c)
		return err
	})
	return id, next, err
}

func validateProvider(ctx context.Context, tx pgx.Tx, p ProviderSettings) error {
	name := providerLabel(p.Provider)
	// Every service may be off at once. AI jobs then wait in the queue with
	// NoAI as their reason.
	if p.DailyCapUSD != nil && (!p.DailyCapUSD.IsPositive() || p.DailyCapUSD.GreaterThan(maxBudget)) {
		return refuse(name + "'s daily cap must be more than $0 and at most $10,000. To stop using it, turn it off instead.")
	}
	if p.MonthlyCapUSD != nil && (!p.MonthlyCapUSD.IsPositive() || p.MonthlyCapUSD.GreaterThan(maxBudget.Mul(decimal.NewFromInt(31)))) {
		return refuse(name + "'s monthly cap must be more than $0.")
	}
	if p.MonthlyCapUSD != nil && p.DailyCapUSD != nil && p.MonthlyCapUSD.LessThan(*p.DailyCapUSD) {
		return refuse(name + "'s monthly cap cannot be smaller than its daily cap.")
	}
	if p.MaxConcurrent != nil && (*p.MaxConcurrent < 1 || *p.MaxConcurrent > 16) {
		return refuse(name + " can run 1 to 16 sessions at once.")
	}
	if p.PreferredModel != nil {
		if err := modelUsable(ctx, tx, p.Provider, *p.PreferredModel); err != nil {
			return err
		}
	}
	return nil
}

// restoreProvider writes a whole old row back (revert).
func restoreProvider(ctx context.Context, pool *pgxpool.Pool, name string, raw json.RawMessage, c Change) (int64, error) {
	var old ProviderSettings
	if err := json.Unmarshal(raw, &old); err != nil {
		return 0, refuse("that change cannot be read back")
	}
	pm := ""
	if old.PreferredModel != nil {
		pm = *old.PreferredModel
	}
	note := ""
	if old.Note != nil {
		note = *old.Note
	}
	in := ProviderInput{Enabled: &old.Enabled, DailyCapUSD: old.DailyCapUSD, ClearDailyCap: old.DailyCapUSD == nil,
		MonthlyCapUSD: old.MonthlyCapUSD, ClearMonthlyCap: old.MonthlyCapUSD == nil, MaxConcurrent: old.MaxConcurrent,
		ClearConcurrent: old.MaxConcurrent == nil, PreferredModel: &pm, Note: &note}
	id, _, err := PutProvider(ctx, pool, name, in, c)
	return id, err
}

// countedBy is today's and this month's spend per service as the caps
// count it: the priced cost, else the estimate.
func countedBy(ctx context.Context, pool *pgxpool.Pool) [2]map[string]decimal.Decimal {
	out := [2]map[string]decimal.Decimal{{}, {}}
	day, tz := DayClause(ctx, pool)
	month, _ := MonthClause(ctx, pool)
	for i, where := range []string{day, month} {
		rows, err := pool.Query(ctx, `select provider, coalesce(sum(coalesce(cost_usd, estimated_usd)), 0) from cost_ledger where `+where+` group by provider`, tz)
		if err != nil {
			continue
		}
		for rows.Next() {
			var p string
			var v decimal.Decimal
			if rows.Scan(&p, &v) == nil {
				out[i][p] = v
			}
		}
		rows.Close()
	}
	return out
}
