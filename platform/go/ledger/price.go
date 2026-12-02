package ledger

import (
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"
)

// Row is one cost_ledger row: the provider's usage object, its buckets and
// the figures priced from them. A nil bucket is one the provider did not
// report; a nil cost is unpriced, with the reason set.
type Row struct {
	ID        int64     `json:"id,omitempty"`
	RunID     *string   `json:"run_id"`
	BundleID  *string   `json:"bundle_id"`
	SubjectID *string   `json:"subject_id"`
	JobID     *string   `json:"job_id"`
	Kind      string    `json:"kind"`
	Provider  string    `json:"provider"`
	Model     string    `json:"model"`
	CalledAt  time.Time `json:"called_at"`
	Turn      int       `json:"turn"`
	RequestID *string   `json:"request_id"`
	DayUTC    string    `json:"day_utc,omitempty"`

	UsageRaw json.RawMessage `json:"usage_raw"`

	UncachedInput *int64 `json:"uncached_input"`
	CacheWrite5m  *int64 `json:"cache_write_5m"`
	CacheWrite1h  *int64 `json:"cache_write_1h"`
	CacheRead     *int64 `json:"cache_read"`
	Output        *int64 `json:"output"`
	Thoughts      *int64 `json:"thoughts"`
	WebSearches   *int64 `json:"web_searches"`

	RateTier          *string `json:"rate_tier"`
	PriceTableVersion *string `json:"price_table_version"`

	CostUncachedInput *decimal.Decimal `json:"-"`
	CostCacheWrite    *decimal.Decimal `json:"-"`
	CostCacheRead     *decimal.Decimal `json:"-"`
	CostOutput        *decimal.Decimal `json:"-"`
	CostTools         *decimal.Decimal `json:"-"`
	CostUSD           *decimal.Decimal `json:"-"`
	UnpricedReason    *string          `json:"unpriced_reason"`
	// EstimatedUSD rides on an unpriced row only (cost_usd stays null and
	// the reason stays): what the budget counts for a call the table could
	// not price, or a backfilled run's old figure.
	EstimatedUSD *decimal.Decimal `json:"-"`
}

// Unpriced reasons, the check constraint's values.
const (
	NoUsage         = "no_usage"
	NoPriceRow      = "no_price_row"
	UnknownProvider = "unknown_provider"
	SDKEstimateOnly = "sdk_estimate_only"
	// LegacyRunCost marks a row backfilled from a run's own cost figure
	// (a run that failed or timed out before rows were written per call).
	LegacyRunCost = "legacy_run_cost"
	// NoResult marks a session that ended with no usage (a time limit, a crash).
	NoResult = "no_result"
)

const million = 1_000_000

var decMillion = decimal.NewFromInt(million)

// Money prints an amount with eight fractional digits, the only form a
// JSON body carries so nothing is lost in float.
func Money(d decimal.Decimal) string { return d.StringFixed(8) }

// MoneyPtr prints a nullable amount.
func MoneyPtr(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := Money(*d)
	return &s
}

func i64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func ptrI(v int64) *int64                     { return &v }
func ptrS(s string) *string                   { return &s }
func ptrD(d decimal.Decimal) *decimal.Decimal { return &d }

// num reads an integer field from a usage object; absent or non-numeric is
// (0, false), which the bucket table turns into null, never 0.
func num(m map[string]any, keys ...string) (int64, bool) {
	cur := any(m)
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0, false
		}
		cur, ok = mm[k]
		if !ok || cur == nil {
			return 0, false
		}
	}
	switch v := cur.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case json.Number:
		i, err := v.Int64()
		if err != nil {
			f, err2 := v.Float64()
			if err2 != nil {
				return 0, false
			}
			return int64(f), true
		}
		return i, true
	}
	return 0, false
}

func optNum(m map[string]any, keys ...string) *int64 {
	if v, ok := num(m, keys...); ok {
		return ptrI(v)
	}
	return nil
}

// Buckets splits a usage object by provider. Google is told apart between
// the native usageMetadata shape and the OpenAI-compatible shape inside the
// google branch only: the provider is never sniffed from field names.
func Buckets(provider string, usage map[string]any, r *Row) {
	switch provider {
	case "anthropic":
		r.UncachedInput = optNum(usage, "input_tokens")
		if v, ok := num(usage, "cache_creation", "ephemeral_5m_input_tokens"); ok {
			r.CacheWrite5m = ptrI(v)
		} else {
			r.CacheWrite5m = optNum(usage, "cache_creation_input_tokens")
		}
		r.CacheWrite1h = optNum(usage, "cache_creation", "ephemeral_1h_input_tokens")
		r.CacheRead = optNum(usage, "cache_read_input_tokens")
		r.Output = optNum(usage, "output_tokens")
		r.Thoughts = nil
		r.WebSearches = optNum(usage, "server_tool_use", "web_search_requests")
	case "deepseek":
		if v, ok := num(usage, "prompt_cache_miss_tokens"); ok {
			r.UncachedInput = ptrI(v)
		} else if p, ok := num(usage, "prompt_tokens"); ok {
			hit, _ := num(usage, "prompt_cache_hit_tokens")
			r.UncachedInput = ptrI(p - hit)
		}
		r.CacheRead = optNum(usage, "prompt_cache_hit_tokens")
		r.Output = optNum(usage, "completion_tokens")
	case "google":
		if _, native := usage["promptTokenCount"]; native {
			p, _ := num(usage, "promptTokenCount")
			cached, hasCached := num(usage, "cachedContentTokenCount")
			r.UncachedInput = ptrI(p - cached)
			if hasCached {
				r.CacheRead = ptrI(cached)
			}
			cand, _ := num(usage, "candidatesTokenCount")
			th, hasTh := num(usage, "thoughtsTokenCount")
			r.Output = ptrI(cand + th)
			if hasTh {
				r.Thoughts = ptrI(th)
			}
		} else {
			p, _ := num(usage, "prompt_tokens")
			cached, hasCached := num(usage, "prompt_tokens_details", "cached_tokens")
			r.UncachedInput = ptrI(p - cached)
			if hasCached {
				r.CacheRead = ptrI(cached)
			}
			r.Output = optNum(usage, "completion_tokens")
			r.Thoughts = optNum(usage, "completion_tokens_details", "reasoning_tokens")
		}
	}
}

// DeepSeekTier applies the peak rule: Monday to Friday, UTC hour in 01:00
// to 03:59 or 06:00 to 09:59, and the UTC date not a listed holiday.
func DeepSeekTier(calledAt time.Time, table *Table) string {
	t := calledAt.UTC()
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return "off_peak"
	}
	if table.IsDeepSeekHoliday(t.Format("2006-01-02")) {
		return "off_peak"
	}
	h := t.Hour()
	if (h >= 1 && h <= 3) || (h >= 6 && h <= 9) {
		return "peak"
	}
	return "off_peak"
}

// RateTier picks the tier of a call from its buckets and start time.
func RateTier(provider string, mp *ModelPrice, r *Row, calledAt time.Time, table *Table, usage map[string]any) string {
	switch provider {
	case "anthropic":
		if _, ok := mp.Tiers["long"]; ok {
			if i64(r.UncachedInput)+i64(r.CacheWrite5m)+i64(r.CacheWrite1h)+i64(r.CacheRead) > 100_000 {
				return "long"
			}
		}
		return "standard"
	case "deepseek":
		return DeepSeekTier(calledAt, table)
	case "google":
		if _, ok := mp.Tiers["gt_200k"]; ok {
			p, has := num(usage, "promptTokenCount")
			if !has {
				p, _ = num(usage, "prompt_tokens")
			}
			if p > 200_000 {
				return "gt_200k"
			}
		}
		return "le_200k"
	}
	return "standard"
}

func perMillion(tokens *int64, price *decimal.Decimal) *decimal.Decimal {
	if tokens == nil || price == nil {
		return nil
	}
	v := decimal.NewFromInt(*tokens).Mul(*price).Div(decMillion)
	return &v
}

func addTo(sum decimal.Decimal, parts ...*decimal.Decimal) decimal.Decimal {
	for _, p := range parts {
		if p != nil {
			sum = sum.Add(*p)
		}
	}
	return sum
}

// PriceCall builds a ledger row for one provider response. The provider is
// the one the policy chose; the model is the exact string sent. Empty usage,
// an unknown provider or a model without a price row give a row with a nil
// cost and the reason. The price table version is written only when the
// row was priced; "Price unpriced rows" stamps the rest later.
func PriceCall(provider, model string, usage map[string]any, calledAt time.Time, table *Table) Row {
	r := Row{Provider: provider, Model: model, CalledAt: calledAt.UTC(), Turn: 1}
	raw, _ := json.Marshal(usage)
	if usage == nil {
		raw = []byte("{}")
	}
	r.UsageRaw = raw
	if provider != "anthropic" && provider != "deepseek" && provider != "google" {
		r.UnpricedReason = ptrS(UnknownProvider)
		return r
	}
	if len(usage) == 0 {
		r.UnpricedReason = ptrS(NoUsage)
		return r
	}
	Buckets(provider, usage, &r)
	mp := table.FindAt(provider, model, r.CalledAt)
	if mp == nil {
		r.UnpricedReason = ptrS(NoPriceRow)
		return r
	}
	Price(&r, mp, table)
	return r
}

// Price fills the cost columns of a bucketed row from a price row.
func Price(r *Row, mp *ModelPrice, table *Table) {
	var usage map[string]any
	_ = json.Unmarshal(r.UsageRaw, &usage)
	tier := RateTier(r.Provider, mp, r, r.CalledAt, table, usage)
	rates, ok := mp.Tiers[tier]
	if !ok {
		r.UnpricedReason = ptrS(NoPriceRow)
		return
	}
	r.RateTier = ptrS(tier)
	r.PriceTableVersion = ptrS(table.Version)
	r.CostUncachedInput = perMillion(r.UncachedInput, rates.UncachedInput)
	w5 := perMillion(r.CacheWrite5m, rates.CacheWrite5m)
	w1 := perMillion(r.CacheWrite1h, rates.CacheWrite1h)
	if w5 != nil || w1 != nil {
		r.CostCacheWrite = ptrD(addTo(decimal.Zero, w5, w1))
	}
	r.CostCacheRead = perMillion(r.CacheRead, rates.CacheRead)
	r.CostOutput = perMillion(r.Output, rates.Output)
	if r.WebSearches != nil && mp.WebSearchUSDPer1000 != nil {
		v := decimal.NewFromInt(*r.WebSearches).Mul(*mp.WebSearchUSDPer1000).Div(decimal.NewFromInt(1000))
		r.CostTools = &v
	}
	total := addTo(decimal.Zero, r.CostUncachedInput, r.CostCacheWrite, r.CostCacheRead, r.CostOutput, r.CostTools)
	r.CostUSD = &total
	r.UnpricedReason = nil
}

// Reprice is the "Price unpriced rows" step for one row: the current
// version is stamped on every row with a null version, and the cost filled
// where the table now has the model. A no_usage, unknown_provider or
// sdk_estimate_only row keeps its reason and its null cost.
func Reprice(r *Row, table *Table) {
	if r.PriceTableVersion != nil {
		return
	}
	r.PriceTableVersion = ptrS(table.Version)
	if r.UnpricedReason == nil || *r.UnpricedReason != NoPriceRow {
		return
	}
	mp := table.FindAt(r.Provider, r.Model, r.CalledAt)
	if mp == nil {
		return
	}
	var usage map[string]any
	_ = json.Unmarshal(r.UsageRaw, &usage)
	Buckets(r.Provider, usage, r)
	Price(r, mp, table)
}

// JSON is the row as the endpoints print it: every bucket, the costs as
// eight-digit strings and the price table version.
func (r Row) JSON() map[string]any {
	return map[string]any{
		"id": r.ID, "run_id": r.RunID, "bundle_id": r.BundleID, "subject_id": r.SubjectID, "job_id": r.JobID,
		"kind": r.Kind, "provider": r.Provider, "model": r.Model, "called_at": r.CalledAt.UTC(), "turn": r.Turn,
		"request_id": r.RequestID, "day_utc": r.CalledAt.UTC().Format("2006-01-02"),
		"usage_raw":      r.UsageRaw,
		"uncached_input": r.UncachedInput, "cache_write_5m": r.CacheWrite5m, "cache_write_1h": r.CacheWrite1h,
		"cache_read": r.CacheRead, "output": r.Output, "thoughts": r.Thoughts, "web_searches": r.WebSearches,
		"rate_tier": r.RateTier, "price_table_version": r.PriceTableVersion,
		"cost_uncached_input": MoneyPtr(r.CostUncachedInput), "cost_cache_write": MoneyPtr(r.CostCacheWrite),
		"cost_cache_read": MoneyPtr(r.CostCacheRead), "cost_output": MoneyPtr(r.CostOutput), "cost_tools": MoneyPtr(r.CostTools),
		"cost_usd": MoneyPtr(r.CostUSD), "unpriced_reason": r.UnpricedReason,
	}
}
