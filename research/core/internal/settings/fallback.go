package settings

// Moving to another AI service when one reaches its cap: with room left in
// the daily cap, a service at its own cap hands the step to the next
// service whose cap has not been reached, so work does not wait on one
// service while another still has budget.
//
// Two layers, in this order, the same as the worker (worker/worker/fallback.py;
// a test keeps the tables equal and both read
// controls/testdata/fallback_cases.json):
//
//  1. The step's own list: one model from each AI service, in the
//     operator's order, each row on or off (Entry.Off).
//  2. The automatic fallback (setting ai_fallback, on by default): every
//     service the list does not name (a row turned off names it, as
//     excluded) that can do the step (Cannot), with its model of the step's
//     tier (TierModels); by the policy's preference (the order services
//     first appear in it), then price, cheapest first.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// RowsQuerier reads rows (a pool, a transaction).
type RowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// FallbackKnob is the setting that turns the automatic layer on or off.
const FallbackKnob = "ai_fallback"

// FallbackOn reads the setting; on unless the operator turned it off.
func FallbackOn(ctx context.Context, q knobs.Querier) bool {
	raw, ok := knobs.Raw(ctx, q, FallbackKnob)
	return !ok || string(raw) != "false"
}

// ProviderOrder is the console's order of the services.
var ProviderOrder = []string{"deepseek", "google", "anthropic"}

// TierModels is each service's model for a tier. Gemini 3.8 Flash is
// Google's cheapest and newest priced model, so it stands for every tier.
var TierModels = map[string]map[string]string{
	"deepseek":  {"cheap": "deepseek-flash", "standard": "deepseek-v4-pro", "deep": "deepseek-v4-pro"},
	"google":    {"cheap": "gemini-3.8-flash", "standard": "gemini-3.8-flash", "deep": "gemini-3.8-flash"},
	"anthropic": {"cheap": "claude-haiku-5-5", "standard": "claude-sonnet-5-5", "deep": "claude-opus-5-5"},
}

// ModelTier is a model's own cost class, the tier gate a fallback row is
// judged by.
var ModelTier = map[string]string{
	"deepseek-flash": "cheap", "deepseek-v4-flash": "cheap", "deepseek-v4-pro": "standard",
	"gemini-3.8-flash": "cheap", "gemini-3.5-flash": "standard",
	"claude-haiku-5-5": "cheap", "claude-sonnet-5-5": "standard", "claude-opus-5-5": "deep",
}

// StepNeeds is what a step needs from the model and the client that runs it.
var StepNeeds = map[string][]string{
	"agent_research":  {"tools", "json", "long_context"},
	"contrarian":      {"tools", "json", "long_context"},
	"classify":        {"json"},
	"extract":         {"json"},
	"compile":         {"json", "long_output"},
	"grounded_search": {"web_search"},
}

// ServiceCan is what each service can do through Mandate's own
// clients: the native tool loop (DeepSeek, and Gemini through its OpenAI
// compatible endpoint), the Claude Agent SDK (Anthropic), the single shot
// (all three, JSON mode) and grounded search (Gemini only).
var ServiceCan = map[string][]string{
	"deepseek":  {"tools", "json", "long_context", "long_output", "thinking"},
	"google":    {"tools", "json", "long_context", "long_output", "web_search"},
	"anthropic": {"tools", "json", "long_context", "long_output", "thinking"},
}

var lacks = map[string]string{
	"tools":        "cannot use tools here",
	"json":         "cannot answer in JSON here",
	"long_context": "cannot hold a long research context",
	"long_output":  "cannot write a long report",
	"web_search":   "has no grounded web search here (only Gemini does)",
}

// Cannot says why a service cannot do a step here, or "" when it can.
func Cannot(task, provider string) string {
	can := ServiceCan[provider]
	if info, ok := taskInfo(task); ok && len(info.Runners) > 0 && !contains(info.Runners, provider) {
		for _, n := range StepNeeds[task] {
			if !contains(can, n) {
				return lacks[n]
			}
		}
		return "has no runner for this step yet"
	}
	for _, n := range StepNeeds[task] {
		if !contains(can, n) {
			return lacks[n]
		}
	}
	return ""
}

// ModelFor is a service's model for a tier.
func ModelFor(provider, tier string) string {
	if m := TierModels[provider][tier]; m != "" {
		return m
	}
	return TierModels[provider]["cheap"]
}

// Mix weighs uncached input, cache reads and output per million tokens for
// a blended price: the last week's research turns on 13 Oct 2026 (7.3M
// uncached, 32.6M cached, 3.9M out, about 2 : 8 : 1). The worker uses the
// same weights (fallback.MIX).
var Mix = [3]float64{2, 8, 1}

// Blend is a model's price at the Mix from its headline rates.
func Blend(input, cacheRead, output *float64) (float64, bool) {
	if input == nil || output == nil {
		return 0, false
	}
	cr := *input
	if cacheRead != nil {
		cr = *cacheRead
	}
	return (Mix[0]**input + Mix[1]*cr + Mix[2]**output) / (Mix[0] + Mix[1] + Mix[2]), true
}

// BlendedPrices is every priced model's blended price, keyed
// provider/model, from model_prices' headline rates in force.
func BlendedPrices(ctx context.Context, q RowsQuerier) map[string]float64 {
	out := map[string]float64{}
	rows, err := q.Query(ctx, `select distinct on (provider, model) provider, model, input_per_m::float8, cache_read_per_m::float8, output_per_m::float8
		from model_prices where effective_from <= now() order by provider, model, effective_from desc, id desc`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p, m string
		var in, cr, o *float64
		if rows.Scan(&p, &m, &in, &cr, &o) != nil {
			continue
		}
		if b, ok := Blend(in, cr, o); ok {
			out[p+"/"+m] = b
		}
	}
	return out
}

// Preference is the services in the order they first appear in the
// policy (rows turned on).
func Preference(p Policy) []string {
	var seen []string
	for _, t := range p {
		for _, e := range t.Entries {
			if !e.Off && !contains(seen, e.Provider) {
				seen = append(seen, e.Provider)
			}
		}
	}
	return seen
}

func roleTier(es []Entry) string {
	for _, e := range es {
		if !e.Off {
			if contains(Tiers, e.Tier) {
				return e.Tier
			}
			return "standard"
		}
	}
	return "cheap"
}

func entriesOf(p Policy, task string) []Entry {
	for _, t := range p {
		if t.Task == task {
			return t.Entries
		}
	}
	return nil
}

// AutoEntries is the automatic fallback's rows for a step (Auto set).
func AutoEntries(task string, p Policy, prices map[string]float64) []Entry {
	es := entriesOf(p, task)
	named := map[string]bool{}
	for _, e := range es {
		named[e.Provider] = true
	}
	tier := roleTier(es)
	rank := map[string]int{}
	for i, s := range Preference(p) {
		rank[s] = i
	}
	var out []Entry
	for _, s := range ProviderOrder {
		if named[s] || Cannot(task, s) != "" {
			continue
		}
		m := ModelFor(s, tier)
		t := ModelTier[m]
		if t == "" {
			t = tier
		}
		out = append(out, Entry{Provider: s, Model: m, Tier: t, Auto: true})
	}
	price := func(e Entry) float64 {
		if v, ok := prices[e.Provider+"/"+e.Model]; ok {
			return v
		}
		return 1e18
	}
	pos := func(s string) int {
		for i, x := range ProviderOrder {
			if x == s {
				return i
			}
		}
		return 99
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, ok := rank[out[i].Provider]
		if !ok {
			ri = len(rank)
		}
		rj, ok := rank[out[j].Provider]
		if !ok {
			rj = len(rank)
		}
		if ri != rj {
			return ri < rj
		}
		if pi, pj := price(out[i]), price(out[j]); pi != pj {
			return pi < pj
		}
		return pos(out[i].Provider) < pos(out[j].Provider)
	})
	return out
}

// Chain is a step's whole chain: its own rows, then (when on) the
// automatic fallback's.
func Chain(task string, p Policy, fallback bool, prices map[string]float64) []Entry {
	out := append([]Entry{}, entriesOf(p, task)...)
	if fallback {
		out = append(out, AutoEntries(task, p, prices)...)
	}
	return out
}

// Ratio is what b costs against a at the Mix; 1 when either has no price.
func Ratio(a, b Entry, prices map[string]float64) float64 {
	pa, okA := prices[a.Provider+"/"+a.Model]
	pb, okB := prices[b.Provider+"/"+b.Model]
	if !okA || !okB || pa <= 0 {
		return 1
	}
	return pb / pa
}

// FillThree is the policy with every step holding one model from each AI
// service that can do it: the operator's rows kept in their order (a
// second row of the same service is dropped), then each missing service's
// model of the step's tier, by the policy's preference and then price, as
// the automatic fallback orders them. The rows added are on.
func FillThree(p Policy, prices map[string]float64) Policy {
	out := make(Policy, 0, len(p))
	for _, t := range p {
		nt := Task{Task: t.Task, Entries: []Entry{}}
		seen := map[string]bool{}
		for _, e := range t.Entries {
			if seen[e.Provider] {
				continue
			}
			seen[e.Provider] = true
			nt.Entries = append(nt.Entries, e)
		}
		out = append(out, nt)
	}
	for i := range out {
		for _, e := range AutoEntries(out[i].Task, out, prices) {
			e.Auto = false
			out[i].Entries = append(out[i].Entries, e)
		}
	}
	return out
}

// FillMarker is the settings row that records the one time fill.
const FillMarker = "policy_filled_three"

// FillNote is the new version's note.
const FillNote = "One model from each AI service (DeepSeek, Gemini, Anthropic) for every step, your first choice kept first; " +
	"each added row is that service's model of the step's tier."

// FillThreePolicy makes, once, a new active policy version in which every
// step holds one model from each AI service that can do it (FillThree),
// through SavePolicy (validation, the audit row), never by editing a
// version in place. An added row whose model cannot be saved (no price,
// not listed) is left out. Returns the new version, or nil when nothing
// changed or it already ran.
func FillThreePolicy(ctx context.Context, pool *pgxpool.Pool) (*Version, error) {
	if _, done := knobs.Raw(ctx, pool, FillMarker); done {
		return nil, nil
	}
	mark := func() error {
		b, _ := json.Marshal(map[string]any{"at": time.Now().UTC(), "note": FillNote})
		_, err := pool.Exec(ctx, `insert into settings (key, value) values ($1, $2) on conflict (key) do nothing`, FillMarker, b)
		return err
	}
	cur, err := Active(ctx, pool)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, mark()
	}
	if err != nil {
		return nil, err
	}
	next := FillThree(cur.Policy, BlendedPrices(ctx, pool))
	// leave out added rows that would not save
	kept := map[string]int{}
	for _, t := range cur.Policy {
		seen := map[string]bool{}
		for _, e := range t.Entries {
			if !seen[e.Provider] {
				seen[e.Provider] = true
				kept[t.Task]++
			}
		}
	}
	for round := 0; round < 3; round++ {
		probs, err := Validate(ctx, pool, next)
		if err != nil {
			return nil, err
		}
		drop := map[string]map[int]bool{}
		for _, pr := range probs {
			if pr.Index >= kept[pr.Task] {
				if drop[pr.Task] == nil {
					drop[pr.Task] = map[int]bool{}
				}
				drop[pr.Task][pr.Index] = true
			}
		}
		if len(drop) == 0 {
			break
		}
		for i := range next {
			var es []Entry
			for j, e := range next[i].Entries {
				if !drop[next[i].Task][j] {
					es = append(es, e)
				}
			}
			next[i].Entries = es
		}
	}
	a, _ := json.Marshal(cur.Policy)
	b, _ := json.Marshal(next)
	if string(a) == string(b) {
		return nil, mark()
	}
	_, v, err := SavePolicy(ctx, pool, next, "mandate", FillNote, Change{Actor: "mandate", Reason: FillNote})
	if err != nil {
		return nil, err
	}
	return v, mark()
}
