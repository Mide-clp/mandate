package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// requiredTiers are the rate tiers the ledger picks between for each
// service: a price must name all of them so no call is ever unpriced.
var requiredTiers = map[string][]string{
	"anthropic": {"standard"},
	"deepseek":  {"peak", "off_peak"},
	"google":    {"le_200k"},
}

var optionalTiers = map[string][]string{
	"anthropic": {"long"},
	"google":    {"gt_200k"},
}

// HeadlineTier is the tier the flat columns show.
func HeadlineTier(provider string) string {
	if t := requiredTiers[provider]; len(t) > 0 {
		return t[0]
	}
	return "standard"
}

// Rates are one tier's prices, USD per million tokens.
type Rates struct {
	UncachedInput *decimal.Decimal `json:"uncached_input"`
	CacheWrite5m  *decimal.Decimal `json:"cache_write_5m,omitempty"`
	CacheWrite1h  *decimal.Decimal `json:"cache_write_1h,omitempty"`
	CacheRead     *decimal.Decimal `json:"cache_read"`
	Output        *decimal.Decimal `json:"output"`
}

// PriceRow is one model_prices version.
type PriceRow struct {
	ID            int64            `json:"id"`
	Provider      string           `json:"provider"`
	Model         string           `json:"model"`
	Tier          string           `json:"tier"`
	Input         *decimal.Decimal `json:"input_per_m"`
	Output        *decimal.Decimal `json:"output_per_m"`
	CacheWrite    *decimal.Decimal `json:"cache_write_per_m"`
	CacheRead     *decimal.Decimal `json:"cache_read_per_m"`
	WebSearch     *decimal.Decimal `json:"web_search_per_1000"`
	Tiers         map[string]Rates `json:"tiers"`
	EffectiveFrom time.Time        `json:"effective_from"`
	Note          *string          `json:"note"`
	Author        string           `json:"author"`
}

const selectPrice = `select id, provider, model, tier, input_per_m, output_per_m, cache_write_per_m, cache_read_per_m,
	web_search_per_1000, tiers, effective_from, note, author from model_prices`

func scanPrice(row pgx.Row) (PriceRow, error) {
	var p PriceRow
	var tiers []byte
	err := row.Scan(&p.ID, &p.Provider, &p.Model, &p.Tier, &p.Input, &p.Output, &p.CacheWrite, &p.CacheRead, &p.WebSearch,
		&tiers, &p.EffectiveFrom, &p.Note, &p.Author)
	if err == nil {
		_ = json.Unmarshal(tiers, &p.Tiers)
	}
	return p, err
}

// CurrentPrice is the price in force for one model, or nil.
func CurrentPrice(ctx context.Context, q knobs.Querier, provider, model string) (*PriceRow, error) {
	p, err := scanPrice(q.QueryRow(ctx, selectPrice+` where provider = $1 and model = $2 and effective_from <= now()
		order by effective_from desc, id desc limit 1`, provider, model))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// CurrentPrices is every price in force, keyed provider/model.
func CurrentPrices(ctx context.Context, pool *pgxpool.Pool) (map[string]PriceRow, error) {
	rows, err := pool.Query(ctx, `select distinct on (provider, model) id, provider, model, tier, input_per_m, output_per_m,
		cache_write_per_m, cache_read_per_m, web_search_per_1000, tiers, effective_from, note, author
		from model_prices where effective_from <= now() order by provider, model, effective_from desc, id desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]PriceRow{}
	for rows.Next() {
		p, err := scanPrice(rows)
		if err != nil {
			return nil, err
		}
		out[p.Provider+"/"+p.Model] = p
	}
	return out, rows.Err()
}

// PriceHistory is every version of one model's price, newest first.
func PriceHistory(ctx context.Context, pool *pgxpool.Pool, provider, model string) ([]PriceRow, error) {
	rows, err := pool.Query(ctx, selectPrice+` where provider = $1 and model = $2 order by effective_from desc, id desc`, provider, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PriceRow{}
	for rows.Next() {
		p, err := scanPrice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PriceInput is a PUT body. Either tiers (every tier the service bills by)
// or the flat fields for a service with one tier.
type PriceInput struct {
	Tiers         map[string]Rates `json:"tiers"`
	Input         *decimal.Decimal `json:"input_per_m"`
	Output        *decimal.Decimal `json:"output_per_m"`
	CacheWrite    *decimal.Decimal `json:"cache_write_per_m"`
	CacheRead     *decimal.Decimal `json:"cache_read_per_m"`
	WebSearch     *decimal.Decimal `json:"web_search_per_1000"`
	EffectiveFrom *time.Time       `json:"effective_from"`
	Note          string           `json:"note"`
}

var maxRate = decimal.NewFromInt(1000)

// Normalise turns an input into the tiers map and validates it.
func (in PriceInput) Normalise(provider, model string) (map[string]Rates, error) {
	req, ok := requiredTiers[provider]
	if !ok {
		return nil, refuse("There is no AI service called " + provider + ".")
	}
	tiers := in.Tiers
	if len(tiers) == 0 {
		if len(req) > 1 {
			return nil, refuse(providerLabel(provider) + " charges different prices by time of day; give the " + strings.Join(req, " and ") + " prices.")
		}
		tiers = map[string]Rates{req[0]: {UncachedInput: in.Input, Output: in.Output, CacheRead: in.CacheRead, CacheWrite5m: in.CacheWrite}}
	}
	allowed := map[string]bool{}
	for _, t := range append(append([]string{}, req...), optionalTiers[provider]...) {
		allowed[t] = true
	}
	for name := range tiers {
		if !allowed[name] {
			return nil, refuse(fmt.Sprintf("%s does not bill by a tier called %q; its tiers are %s.", providerLabel(provider), name,
				strings.Join(append(append([]string{}, req...), optionalTiers[provider]...), ", ")))
		}
	}
	for _, name := range req {
		r, ok := tiers[name]
		if !ok {
			return nil, refuse(fmt.Sprintf("Give the %s price too; the ledger needs it to price every call.", strings.ReplaceAll(name, "_", " ")))
		}
		if err := checkRates(model, name, r); err != nil {
			return nil, err
		}
	}
	for name, r := range tiers {
		if err := checkRates(model, name, r); err != nil {
			return nil, err
		}
	}
	return tiers, nil
}

func checkRates(model, tier string, r Rates) error {
	label := model + " (" + strings.ReplaceAll(tier, "_", " ") + ")"
	if r.UncachedInput == nil || r.Output == nil || r.CacheRead == nil {
		return refuse(label + " needs an input, an output and a cache read price.")
	}
	for _, v := range []*decimal.Decimal{r.UncachedInput, r.Output, r.CacheRead, r.CacheWrite5m, r.CacheWrite1h} {
		if v == nil {
			continue
		}
		if v.IsNegative() {
			return refuse(label + ": a price cannot be negative.")
		}
		if v.GreaterThan(maxRate) {
			return refuse(label + ": a price above $1,000 per million tokens looks like a typo.")
		}
	}
	if r.UncachedInput.IsZero() && r.Output.IsZero() {
		return refuse(label + ": input and output cannot both be free; the ledger would record paid calls as $0.")
	}
	return nil
}

// PutPrice writes a new price version for a model in the catalog.
func PutPrice(ctx context.Context, pool *pgxpool.Pool, provider, model string, in PriceInput, c Change) (int64, *PriceRow, error) {
	tiers, err := in.Normalise(provider, model)
	if err != nil {
		return 0, nil, err
	}
	if in.WebSearch != nil && (in.WebSearch.IsNegative() || in.WebSearch.GreaterThan(maxRate)) {
		return 0, nil, refuse("The web search price must be $0 to $1,000 per thousand searches.")
	}
	// A price that starts now is stamped by the database's clock (null here, now() in the insert): the Docker VM's
	// clock can trail the host's, and a host timestamp would then not be in effect yet when the database is asked.
	var eff *time.Time
	if in.EffectiveFrom != nil {
		if in.EffectiveFrom.Before(time.Now().UTC().Add(-time.Minute)) {
			return 0, nil, refuse("A price can start now or later, not in the past: past calls keep the price they were charged.")
		}
		e := in.EffectiveFrom.UTC()
		eff = &e
	}
	head := HeadlineTier(provider)
	h := tiers[head]
	tb, _ := json.Marshal(tiers)
	var id int64
	var row PriceRow
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var inCatalog bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from model_catalog where provider = $1 and model = $2)`, provider, model).Scan(&inCatalog); err != nil {
			return err
		}
		if !inCatalog {
			return refuse(providerLabel(provider) + " does not list a model called " + model + ". Check for new models first.")
		}
		old, err := CurrentPrice(ctx, tx, provider, model)
		if err != nil {
			return err
		}
		web := in.WebSearch
		if web == nil && old != nil {
			web = old.WebSearch
		}
		var newID int64
		if err := tx.QueryRow(ctx, `insert into model_prices (provider, model, tier, input_per_m, output_per_m, cache_write_per_m,
			cache_read_per_m, web_search_per_1000, tiers, effective_from, note, author)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, coalesce($10::timestamptz, now()), nullif($11, ''), $12) returning id`,
			provider, model, head, h.UncachedInput, h.Output, h.CacheWrite5m, h.CacheRead, web, tb, eff, in.Note, c.actor()).Scan(&newID); err != nil {
			return err
		}
		row, err = scanPrice(tx.QueryRow(ctx, selectPrice+` where id = $1`, newID))
		if err != nil {
			return err
		}
		var oldV any
		if old != nil {
			oldV = old
		}
		id, err = audit(ctx, tx, AreaPrice, provider+"/"+model, oldV, row, c)
		return err
	})
	if err != nil {
		return 0, nil, err
	}
	return id, &row, nil
}

// restorePrice writes an old price back as a new version.
func restorePrice(ctx context.Context, pool *pgxpool.Pool, key string, raw json.RawMessage, c Change) (int64, error) {
	provider, model, ok := strings.Cut(key, "/")
	if !ok {
		return 0, refuse("that change cannot be read back")
	}
	if string(raw) == "null" {
		return 0, refuse("This was the model's first price; there is no earlier price to go back to. Set a new one instead.")
	}
	var old PriceRow
	if err := json.Unmarshal(raw, &old); err != nil {
		return 0, refuse("that change cannot be read back")
	}
	id, _, err := PutPrice(ctx, pool, provider, model, PriceInput{Tiers: old.Tiers, WebSearch: old.WebSearch, Note: "restored"}, c)
	return id, err
}

// modelUsable refuses a model the catalog does not list or that has no
// price, in words the page prints.
func modelUsable(ctx context.Context, q knobs.Querier, provider, model string) error {
	var lifecycle, source string
	var listed bool
	err := q.QueryRow(ctx, `select lifecycle, source, listed from model_catalog where provider = $1 and model = $2`, provider, model).
		Scan(&lifecycle, &source, &listed)
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(providerLabel(provider) + " does not list a model called " + model + ".")
	}
	if err != nil {
		return err
	}
	if source == "api" && !listed {
		return refuse(providerLabel(provider) + " no longer lists " + model + ".")
	}
	if lifecycle == "retired" {
		return refuse(model + " has been retired by " + providerLabel(provider) + ".")
	}
	p, err := CurrentPrice(ctx, q, provider, model)
	if err != nil {
		return err
	}
	if p == nil {
		return refuse(model + " has no price yet. Add a price to use it, so the ledger never records a paid call as free.")
	}
	return nil
}

// sortedTiers lists a provider's tier names in billing order.
func sortedTiers(provider string, tiers map[string]Rates) []string {
	order := append(append([]string{}, requiredTiers[provider]...), optionalTiers[provider]...)
	rank := map[string]int{}
	for i, t := range order {
		rank[t] = i
	}
	names := make([]string, 0, len(tiers))
	for n := range tiers {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return rank[names[i]] < rank[names[j]] })
	return names
}
