package settings

import (
	"bytes"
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
	"github.com/mide-clp/mandate/research/platform/go/ledger"
)

// Entry is one line of a job's ordered list.
type Entry struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Tier     string `json:"tier"`
	// Off: the operator turned this row off for this step; it is never
	// used and its service stays out of the step's automatic fallback.
	Off bool `json:"off,omitempty"`
	// Auto: a row the automatic fallback adds after the step's own list
	// (fallback.go); never saved.
	Auto bool `json:"auto,omitempty"`
}

// Task is one job and its list, in the operator's order.
type Task struct {
	Task    string  `json:"task"`
	Entries []Entry `json:"entries"`
}

// Policy keeps the job order the page shows.
type Policy []Task

// TaskInfo describes a job in plain words and what a model needs to do it.
type TaskInfo struct {
	Task    string   `json:"task"`
	Label   string   `json:"label"`
	Help    string   `json:"help"`
	Runners []string `json:"runners"`
	Needs   []string `json:"needs"` // capabilities: tools, web_search
	Kinds   []string `json:"-"`     // cost_ledger kinds that size it
}

// Tasks mirrors worker/worker/models.py RUNNERS: which services have a
// runner for each job today.
var Tasks = []TaskInfo{
	{Task: "agent_research", Label: "Research", Help: "The researcher who reads the project's sources and builds the case.",
		Runners: []string{"anthropic", "deepseek", "google"}, Needs: []string{"tools"}, Kinds: []string{"project"}},
	{Task: "agent_research_light", Label: "Research, light", Help: "The researchers who read the community, the story and the on-chain facts, on the cheapest model.",
		Runners: []string{"anthropic", "deepseek", "google"}, Needs: []string{"tools"}, Kinds: []string{"social", "narrative", "onchain"}},
	{Task: "contrarian", Label: "Contrarian", Help: "Attacks the case and looks for what is wrong with it.",
		Runners: []string{"anthropic", "deepseek", "google"}, Needs: []string{"tools"}, Kinds: []string{"contrarian"}},
	{Task: "classify", Label: "Classify", Help: "The Scout's quick first look at a new find.",
		Runners: []string{"anthropic", "deepseek", "google"}, Kinds: []string{"scout"}},
	{Task: "extract", Label: "Extract", Help: "Pulls numbers and facts out of pages for fact packs.",
		Runners: []string{"anthropic", "deepseek", "google"}, Kinds: []string{"other"}},
	{Task: "grounded_search", Label: "Web search", Help: "Searches the web with sources for the thesis checks.",
		Runners: []string{"google"}, Needs: []string{"web_search"}, Kinds: []string{"other"}},
	{Task: "compile", Label: "Compile", Help: "Synthesis: writes the final report from the case.",
		Runners: []string{"anthropic", "deepseek", "google"}, Kinds: []string{"synthesis"}},
}

// Tiers in order of cost.
var Tiers = []string{"cheap", "standard", "deep"}

func taskInfo(task string) (TaskInfo, bool) {
	for _, t := range Tasks {
		if t.Task == task {
			return t, true
		}
	}
	return TaskInfo{}, false
}

// ParsePolicy reads either the array form ([{task, entries}]) or the object
// form the earlier editor saved ({task: [entries]}), keeping key order.
func ParsePolicy(raw []byte) (Policy, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, refuse("The policy is empty.")
	}
	var out Policy
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, refuse("The policy must be a list of jobs, each with its ordered entries.")
		}
	} else {
		dec := json.NewDecoder(bytes.NewReader(raw))
		tok, err := dec.Token()
		if d, ok := tok.(json.Delim); err != nil || !ok || d != '{' {
			return nil, refuse("The policy must be a list of jobs, each with its ordered entries.")
		}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, refuse("The policy could not be read.")
			}
			key, _ := kt.(string)
			var es []Entry
			if err := dec.Decode(&es); err != nil {
				return nil, refuse("The list for " + key + " could not be read.")
			}
			out = append(out, Task{Task: key, Entries: es})
		}
	}
	for i := range out {
		out[i].Task = strings.TrimSpace(out[i].Task)
		if out[i].Entries == nil {
			out[i].Entries = []Entry{}
		}
		for j := range out[i].Entries {
			e := &out[i].Entries[j]
			e.Auto = false // the fallback's rows are never saved
			e.Provider = strings.ToLower(strings.TrimSpace(e.Provider))
			e.Model = strings.TrimSpace(e.Model)
			e.Tier = strings.ToLower(strings.TrimSpace(e.Tier))
			if e.Tier == "" {
				e.Tier = "standard"
			}
		}
	}
	return out, nil
}

// Object is the {task: [entries]} form the worker's load_policy reads.
func (p Policy) Object() map[string][]Entry {
	m := map[string][]Entry{}
	for _, t := range p {
		m[t.Task] = t.Entries
	}
	return m
}

// Problem is one reason a policy cannot be saved.
type Problem struct {
	Task    string `json:"task"`
	Index   int    `json:"index"` // -1 for the whole job
	Message string `json:"message"`
}

// Validate lists every problem: unknown jobs, empty lists, services with
// no runner for the job, models the service does not list, retired or
// unpriced models, models that cannot do the job, unknown tiers and
// duplicates.
func Validate(ctx context.Context, q knobs.Querier, p Policy) ([]Problem, error) {
	probs := []Problem{}
	seenTask := map[string]bool{}
	for _, t := range p {
		info, ok := taskInfo(t.Task)
		if !ok {
			probs = append(probs, Problem{t.Task, -1, fmt.Sprintf("There is no job called %q.", t.Task)})
			continue
		}
		if seenTask[t.Task] {
			probs = append(probs, Problem{t.Task, -1, info.Label + " is listed twice."})
			continue
		}
		seenTask[t.Task] = true
		if len(t.Entries) == 0 {
			probs = append(probs, Problem{t.Task, -1, info.Label + " needs at least one AI to do it, or its jobs would wait forever."})
			continue
		}
		on := 0
		for _, e := range t.Entries {
			if !e.Off {
				on++
			}
		}
		if on == 0 {
			probs = append(probs, Problem{t.Task, -1, info.Label + " needs at least one AI turned on, or its jobs would wait forever."})
			continue
		}
		if len(t.Entries) > 12 {
			probs = append(probs, Problem{t.Task, -1, info.Label + " can list at most 12 entries."})
		}
		seen := map[string]bool{}
		for i, e := range t.Entries {
			where := fmt.Sprintf("%s, entry %d: ", info.Label, i+1)
			if !knownProvider(e.Provider) {
				probs = append(probs, Problem{t.Task, i, where + "there is no AI service called " + e.Provider + "."})
				continue
			}
			if !contains(info.Runners, e.Provider) {
				probs = append(probs, Problem{t.Task, i, where + providerLabel(e.Provider) + " cannot do " + strings.ToLower(info.Label) + " yet (no runner for it)."})
				continue
			}
			if !contains(Tiers, e.Tier) {
				probs = append(probs, Problem{t.Task, i, where + "the tier must be cheap, standard or deep."})
				continue
			}
			k := e.Provider + "/" + e.Model + "/" + e.Tier
			if seen[k] {
				probs = append(probs, Problem{t.Task, i, where + e.Model + " at the " + e.Tier + " tier is already in this list."})
				continue
			}
			seen[k] = true
			if err := modelUsable(ctx, q, e.Provider, e.Model); err != nil {
				if !IsRefusal(err) {
					return nil, err
				}
				probs = append(probs, Problem{t.Task, i, where + err.Error()})
				continue
			}
			if miss := missingCaps(ctx, q, e.Provider, e.Model, info.Needs); miss != "" {
				probs = append(probs, Problem{t.Task, i, where + e.Model + " cannot " + miss + ", which " + strings.ToLower(info.Label) + " needs."})
			}
		}
	}
	return probs, nil
}

// missingCaps names the first needed capability the catalog says a model
// lacks. A manual row (no capabilities known) passes.
func missingCaps(ctx context.Context, q knobs.Querier, provider, model string, needs []string) string {
	if len(needs) == 0 {
		return ""
	}
	var raw []byte
	if err := q.QueryRow(ctx, `select capabilities from model_catalog where provider = $1 and model = $2`, provider, model).Scan(&raw); err != nil {
		return ""
	}
	caps := map[string]any{}
	_ = json.Unmarshal(raw, &caps)
	if len(caps) == 0 {
		return ""
	}
	for _, n := range needs {
		if v, ok := caps[n].(bool); ok && !v {
			return map[string]string{"tools": "use tools", "web_search": "search the web"}[n]
		}
	}
	return ""
}

// Version is one model_policy_versions row.
type Version struct {
	ID        int64     `json:"id"`
	Policy    Policy    `json:"policy"`
	Active    bool      `json:"active"`
	Note      *string   `json:"note"`
	Author    string    `json:"author"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"created_at"`
}

func scanVersion(row pgx.Row) (*Version, error) {
	var v Version
	var raw []byte
	if err := row.Scan(&v.ID, &raw, &v.Active, &v.Note, &v.Author, &v.Source, &v.CreatedAt); err != nil {
		return nil, err
	}
	p, err := ParsePolicy(raw)
	if err != nil {
		return nil, err
	}
	v.Policy = p
	return &v, nil
}

const selectVersion = `select id, policy, active, note, author, source, created_at from model_policy_versions`

// Active is the policy in force.
func Active(ctx context.Context, q knobs.Querier) (*Version, error) {
	return scanVersion(q.QueryRow(ctx, selectVersion+` where active`))
}

// Versions lists the newest versions.
func Versions(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Version, error) {
	rows, err := pool.Query(ctx, selectVersion+` order by id desc limit $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// PolicyRefusal carries every problem beside the first one's sentence.
type PolicyRefusal struct {
	Refusal
	Problems []Problem
}

// SavePolicy validates and makes a new active version.
func SavePolicy(ctx context.Context, pool *pgxpool.Pool, p Policy, source, note string, c Change) (int64, *Version, error) {
	probs, err := Validate(ctx, pool, p)
	if err != nil {
		return 0, nil, err
	}
	if len(probs) > 0 {
		msg := probs[0].Message
		if len(probs) > 1 {
			msg += fmt.Sprintf(" (and %d more)", len(probs)-1)
		}
		return 0, nil, &PolicyRefusal{Refusal{msg}, probs}
	}
	b, _ := json.Marshal(p)
	var id int64
	var v *Version
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		cur, err := Active(ctx, tx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx, `update model_policy_versions set active = false where active`); err != nil {
			return err
		}
		var newID int64
		if err := tx.QueryRow(ctx, `insert into model_policy_versions (policy, active, note, author, source)
			values ($1, true, nullif($2, ''), $3, $4) returning id`, b, note, c.actor(), source).Scan(&newID); err != nil {
			return err
		}
		v, err = scanVersion(tx.QueryRow(ctx, selectVersion+` where id = $1`, newID))
		if err != nil {
			return err
		}
		var old any
		if cur != nil {
			old = map[string]any{"version": cur.ID, "policy": cur.Policy}
		}
		id, err = audit(ctx, tx, AreaPolicy, "model_policy", old, map[string]any{"version": v.ID, "policy": v.Policy}, c)
		return err
	})
	return id, v, err
}

func restorePolicy(ctx context.Context, pool *pgxpool.Pool, raw json.RawMessage, c Change) (int64, error) {
	var old struct {
		Version int64           `json:"version"`
		Policy  json.RawMessage `json:"policy"`
	}
	if string(raw) == "null" || json.Unmarshal(raw, &old) != nil {
		return 0, refuse("There is no earlier policy to go back to.")
	}
	p, err := ParsePolicy(old.Policy)
	if err != nil {
		return 0, err
	}
	id, _, err := SavePolicy(ctx, pool, p, "revert", fmt.Sprintf("back to version %d", old.Version), c)
	return id, err
}

// SeedPolicy is the version the migration copied in: the file as shipped.
func SeedPolicy(ctx context.Context, pool *pgxpool.Pool) (*Version, error) {
	return scanVersion(pool.QueryRow(ctx, selectVersion+` where source in ('file', 'settings') order by id limit 1`))
}

// --- Resolution: what runs now, and why each other entry is skipped ---

// State is the live inputs to resolution.
type State struct {
	Providers map[string]ProviderView
	ShareLeft float64
	TierShare map[string]float64
	Running   map[string]int
}

// LoadState reads the live state once.
func LoadState(ctx context.Context, pool *pgxpool.Pool) (*State, error) {
	views, err := ProviderViews(ctx, pool)
	if err != nil {
		return nil, err
	}
	b, err := GetBudgets(ctx, pool)
	if err != nil {
		return nil, err
	}
	spend, err := SpendNow(ctx, pool)
	if err != nil {
		return nil, err
	}
	s := &State{Providers: map[string]ProviderView{}, Running: map[string]int{}}
	for _, v := range views {
		s.Providers[v.Provider] = v
	}
	if b.DailyUSD != nil && b.DailyUSD.IsPositive() {
		s.ShareLeft, _ = b.DailyUSD.Sub(spend.Today).Div(*b.DailyUSD).Float64()
	}
	deep, _ := b.TierDeepShare.Float64()
	std, _ := b.TierStandardShare.Float64()
	s.TierShare = map[string]float64{"deep": deep, "standard": std, "cheap": 0}
	rows, err := pool.Query(ctx, `select provider, count(*) from runs where status = 'running' and provider is not null group by provider`)
	if err == nil {
		for rows.Next() {
			var p string
			var n int
			if rows.Scan(&p, &n) == nil {
				s.Running[p] = n
			}
		}
		rows.Close()
	}
	return s, nil
}

// Skip is one entry passed over, and why, in plain words.
type Skip struct {
	Entry  Entry  `json:"entry"`
	Reason string `json:"reason"`
	Code   string `json:"code"`
}

// Resolved is one job's answer.
type Resolved struct {
	Task     string    `json:"task"`
	Label    string    `json:"label"`
	Chosen   *Entry    `json:"chosen"`
	Index    int       `json:"index"`
	Skipped  []Skip    `json:"skipped"`
	Sentence string    `json:"sentence"`
	Estimate *Estimate `json:"estimate"`
	Waiting  bool      `json:"waiting"`
	// Chain is the effective chain: the step's own rows, then the
	// automatic fallback's (Auto), each with its state now; Index points
	// into it.
	Chain []Link `json:"chain"`
	// Cannot names each service that cannot do this step, and why
	// ("has no grounded web search here (only Gemini does)").
	Cannot map[string]string `json:"cannot"`
}

// Link is one row of a step's effective chain, with its state now: runs
// (the row the worker takes), ready (a backup), or why it is passed over.
type Link struct {
	Entry
	Name   string `json:"name"`   // "Gemini 3.8 Flash"
	State  string `json:"state"`  // runs, ready, off, row_off, over_cap, cooldown, no_key, busy, no_price, tier, cannot, no_runner
	Reason string `json:"reason"` // the plain words for a passed over row
}

// Resolve walks each job's list the way the worker does (worker/worker/
// models.py resolve), adding the database skip reasons: service turned off
// and service over its own cap.
func Resolve(ctx context.Context, pool *pgxpool.Pool, p Policy, st *State) []Resolved {
	prices, _ := CurrentPrices(ctx, pool)
	blended := BlendedPrices(ctx, pool)
	fallback := FallbackOn(ctx, pool)
	out := []Resolved{}
	for _, t := range p {
		info, _ := taskInfo(t.Task)
		label := info.Label
		if label == "" {
			label = t.Task
		}
		r := Resolved{Task: t.Task, Label: label, Index: -1, Skipped: []Skip{}, Chain: []Link{}, Cannot: map[string]string{}}
		for _, s := range ProviderOrder {
			if why := Cannot(t.Task, s); why != "" {
				r.Cannot[s] = why
			}
		}
		for i, e := range Chain(t.Task, p, fallback, blended) {
			l := Link{Entry: e, Name: displayModel(ctx, pool, e.Provider, e.Model)}
			code, why := skipReason(t.Task, e, st, prices)
			if code != "" || r.Chosen != nil {
				if code == "" {
					code, why = "ready", ""
				} else {
					r.Skipped = append(r.Skipped, Skip{Entry: e, Reason: why, Code: code})
				}
				l.State, l.Reason = code, why
				r.Chain = append(r.Chain, l)
				continue
			}
			c := e
			r.Chosen, r.Index = &c, i
			l.State = "runs"
			r.Chain = append(r.Chain, l)
		}
		if r.Chosen != nil {
			r.Estimate = EstimateFor(ctx, pool, t.Task, *r.Chosen, prices)
			r.Sentence = fmt.Sprintf("%s runs on %s now", label, displayModel(ctx, pool, r.Chosen.Provider, r.Chosen.Model))
			if r.Chosen.Auto {
				r.Sentence += ", added by the automatic fallback"
			}
			if r.Estimate != nil && r.Estimate.USD != "" {
				r.Sentence += "; about " + r.Estimate.USD + " " + r.Estimate.Per + " at last week's sizes"
			}
			r.Sentence += "."
		} else {
			r.Waiting = true
			r.Sentence = label + " has nothing usable right now, so its jobs wait and retry."
			if allOff(st) {
				r.Sentence = label + ": " + NoAI
			}
		}
		out = append(out, r)
	}
	return out
}

func allOff(st *State) bool {
	if len(st.Providers) == 0 {
		return false
	}
	for _, p := range st.Providers {
		if p.Enabled {
			return false
		}
	}
	return true
}

func skipReason(task string, e Entry, st *State, prices map[string]PriceRow) (string, string) {
	info, _ := taskInfo(task)
	if e.Off {
		return "row_off", "turned off for this step by you"
	}
	if len(info.Runners) > 0 && !contains(info.Runners, e.Provider) {
		return "no_runner", "no runner for this job on " + providerLabel(e.Provider) + " yet"
	}
	pv, ok := st.Providers[e.Provider]
	if !ok {
		return "unknown", "unknown AI service"
	}
	switch pv.State {
	case "off":
		return "off", "turned off by you"
	case "no_key":
		return "no_key", "no key mounted"
	case "cooldown":
		return "cooldown", "paused after an error"
	case "over_cap":
		return "over_cap", "service over its own cap"
	}
	if pv.MaxConcurrent != nil && st.Running[e.Provider] >= *pv.MaxConcurrent {
		return "busy", fmt.Sprintf("already running %d sessions, its most at once", *pv.MaxConcurrent)
	}
	if _, ok := prices[e.Provider+"/"+e.Model]; !ok {
		return "no_price", "no price yet"
	}
	if need := st.TierShare[e.Tier]; st.ShareLeft < need {
		return "tier", fmt.Sprintf("the %s tier needs more than %.0f%% of today's budget left", e.Tier, need*100)
	}
	return "", ""
}

func displayModel(ctx context.Context, q knobs.Querier, provider, model string) string {
	var name *string
	_ = q.QueryRow(ctx, `select display_name from model_catalog where provider = $1 and model = $2`, provider, model).Scan(&name)
	display := ""
	if name != nil {
		display = *name
	}
	return ModelName(provider, model, display)
}

// ModelName is a model as people say it, the same way the console names
// models (console money/words.ts modelName): the catalogue's display name
// when it is a real name, with an id's hyphens made spaces
// ("DeepSeek-V4-Pro" is "DeepSeek V4 Pro"), else the id itself made readable
// ("deepseek-v4-pro" is "DeepSeek V4 Pro", "claude-haiku-5-5" is "Claude
// Haiku 5.5", "gemini-3.8-flash" is "Gemini 3.8 Flash"). Never the raw id.
func ModelName(provider, model, display string) string {
	display = strings.TrimSpace(display)
	if display != "" && !strings.EqualFold(display, model) {
		if !strings.Contains(display, " ") {
			display = strings.ReplaceAll(display, "-", " ")
		}
		return display
	}
	if model == "" {
		return providerLabel(provider)
	}
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}
	parts := strings.Split(strings.ToLower(model), "-")
	digits := func(s string) bool {
		if s == "" {
			return false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	out := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		switch {
		case p == "":
			continue
		case digits(p) && i+1 < len(parts) && digits(parts[i+1]):
			out = append(out, p+"."+parts[i+1])
			i++
		case p == "deepseek":
			out = append(out, "DeepSeek")
		case len(p) > 1 && p[0] == 'v' && p[1] >= '0' && p[1] <= '9':
			out = append(out, strings.ToUpper(p))
		default:
			out = append(out, strings.ToUpper(p[:1])+p[1:])
		}
	}
	return strings.Join(out, " ")
}

// Estimate is what one job costs at last week's sizes.
type Estimate struct {
	USD      string `json:"usd"`
	Per      string `json:"per"`
	Sessions int    `json:"sessions_sized_on"`
}

// EstimateFor prices last week's average session of the job's kinds with
// the entry's headline rates. nil when nothing ran last week to size it.
func EstimateFor(ctx context.Context, pool *pgxpool.Pool, task string, e Entry, prices map[string]PriceRow) *Estimate {
	cost, per, n, ok := estimateCost(ctx, pool, task, e, prices)
	if !ok {
		return nil
	}
	return &Estimate{USD: usd(cost), Per: per, Sessions: n}
}

// estimateCost is EstimateFor's figure as a decimal, for sums (a deep dive
// is its research case, the contrarian and the report).
func estimateCost(ctx context.Context, pool *pgxpool.Pool, task string, e Entry, prices map[string]PriceRow) (decimal.Decimal, string, int, bool) {
	cost, n, ok := sessionCost(ctx, pool, task, e, prices)
	if !ok {
		return decimal.Zero, "", 0, false
	}
	per := "a session"
	if task == "agent_research" || task == "agent_research_light" {
		roles := 2 // two researchers on each research task
		cost = cost.Mul(decimal.NewFromInt(int64(roles)))
		per = "a case"
	} else if task == "compile" {
		per = "a report"
	}
	return cost, per, n, true
}

// sessionCost prices last week's average session of the task's kinds (one
// researcher, one contrarian, one report) at the entry's rates, and says how
// many sessions it was sized on.
func sessionCost(ctx context.Context, pool *pgxpool.Pool, task string, e Entry, prices map[string]PriceRow) (decimal.Decimal, int, bool) {
	info, ok := taskInfo(task)
	if !ok || len(info.Kinds) == 0 {
		return decimal.Zero, 0, false
	}
	price, ok := prices[e.Provider+"/"+e.Model]
	if !ok {
		return decimal.Zero, 0, false
	}
	var in, cr, out, cw *float64
	var n int
	err := pool.QueryRow(ctx, `select avg(ui)::float8, avg(cr)::float8, avg(o)::float8, avg(cw)::float8, count(*)::int from (
			select coalesce(run_id::text, id::text) as k, sum(coalesce(uncached_input, 0)) as ui, sum(coalesce(cache_read, 0)) as cr,
			       sum(coalesce(output, 0) + coalesce(thoughts, 0)) as o, sum(coalesce(cache_write_5m, 0) + coalesce(cache_write_1h, 0)) as cw
			from cost_ledger where kind = any($1) and called_at > now() - interval '7 days' group by 1) s`, info.Kinds).Scan(&in, &cr, &out, &cw, &n)
	if err != nil || n == 0 || in == nil {
		return decimal.Zero, 0, false
	}
	m := decimal.NewFromInt(1_000_000)
	cost := decimal.Zero
	add := func(tokens *float64, rate *decimal.Decimal) {
		if tokens != nil && rate != nil {
			cost = cost.Add(decimal.NewFromFloat(*tokens).Mul(*rate).Div(m))
		}
	}
	add(in, price.Input)
	add(cr, price.CacheRead)
	add(out, price.Output)
	add(cw, price.CacheWrite)
	return cost, n, true
}

// usd is an estimate as the policy page says it: "$1.27", "$0.004",
// "$0.0003" (ledger.EstimateUSD), never "under $0.01".
func usd(d decimal.Decimal) string { return ledger.EstimateUSD(d) }

// --- Bulk actions and presets: proposals, never saved here ---

// candidate is a model that could do a job, with a rough cost rank.
type candidate struct {
	Entry
	cost float64
}

func candidates(ctx context.Context, pool *pgxpool.Pool, task string) ([]candidate, error) {
	info, _ := taskInfo(task)
	prices, err := CurrentPrices(ctx, pool)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `select provider, model, capabilities from model_catalog
		where (listed or source = 'manual') and lifecycle <> 'retired' order by provider, model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []candidate{}
	for rows.Next() {
		var p, m string
		var capsRaw []byte
		if err := rows.Scan(&p, &m, &capsRaw); err != nil {
			return nil, err
		}
		if !contains(info.Runners, p) {
			continue
		}
		pr, ok := prices[p+"/"+m]
		if !ok || pr.Input == nil || pr.Output == nil {
			continue
		}
		caps := map[string]any{}
		_ = json.Unmarshal(capsRaw, &caps)
		fit := true
		for _, n := range info.Needs {
			if v, ok := caps[n].(bool); ok && !v {
				fit = false
			}
		}
		if t, ok := caps["text"].(bool); ok && !t {
			fit = false
		}
		if !fit {
			continue
		}
		in, _ := pr.Input.Float64()
		o, _ := pr.Output.Float64()
		out = append(out, candidate{Entry: Entry{Provider: p, Model: m}, cost: in*3 + o})
	}
	return out, rows.Err()
}

// SwitchModel replaces every entry on one model with another.
func SwitchModel(p Policy, fromProvider, fromModel, toProvider, toModel string) Policy {
	out := make(Policy, 0, len(p))
	for _, t := range p {
		nt := Task{Task: t.Task, Entries: []Entry{}}
		seen := map[string]bool{}
		for _, e := range t.Entries {
			if e.Provider == fromProvider && e.Model == fromModel {
				e.Provider, e.Model = toProvider, toModel
			}
			k := e.Provider + "/" + e.Model + "/" + e.Tier
			if seen[k] {
				continue
			}
			seen[k] = true
			nt.Entries = append(nt.Entries, e)
		}
		out = append(out, nt)
	}
	return out
}

// Cheapest puts the cheapest model that can do each job first and keeps
// the rest of the list after it.
func Cheapest(ctx context.Context, pool *pgxpool.Pool, p Policy) (Policy, error) {
	out := make(Policy, 0, len(p))
	for _, t := range p {
		cs, err := candidates(ctx, pool, t.Task)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].cost < cs[j].cost })
		nt := Task{Task: t.Task, Entries: []Entry{}}
		if len(cs) > 0 {
			nt.Entries = append(nt.Entries, Entry{Provider: cs[0].Provider, Model: cs[0].Model, Tier: "cheap"})
		}
		for _, e := range t.Entries {
			if len(cs) > 0 && e.Provider == cs[0].Provider && e.Model == cs[0].Model {
				continue
			}
			nt.Entries = append(nt.Entries, e)
		}
		out = append(out, nt)
	}
	return out, nil
}

// Presets are Thrifty, Balanced and Best quality.
var Presets = []Option{
	{Value: "thrifty", Label: "Thrifty"}, {Value: "balanced", Label: "Balanced"}, {Value: "best", Label: "Best quality"},
}

// Option is a value and its label.
type Option = knobs.Option

// Preset builds one preset over the jobs of the current policy.
// Thrifty: the cheapest three models from different services, cheap tier.
// Balanced: the policy as shipped (worker/config/models.yaml).
// Best quality: the dearest three from different services, deep tier
// first, then standard, then cheap, so the budget gates step down.
func Preset(ctx context.Context, pool *pgxpool.Pool, name string, current Policy) (Policy, error) {
	switch name {
	case "balanced":
		v, err := SeedPolicy(ctx, pool)
		if err != nil {
			return nil, refuse("The shipped policy is not in the database.")
		}
		return v.Policy, nil
	case "thrifty", "best":
	default:
		return nil, refuse("There is no preset called " + name + ".")
	}
	out := Policy{}
	for _, info := range Tasks {
		cs, err := candidates(ctx, pool, info.Task)
		if err != nil {
			return nil, err
		}
		if name == "thrifty" {
			sort.SliceStable(cs, func(i, j int) bool { return cs[i].cost < cs[j].cost })
		} else {
			sort.SliceStable(cs, func(i, j int) bool { return cs[i].cost > cs[j].cost })
		}
		t := Task{Task: info.Task, Entries: []Entry{}}
		used := map[string]bool{}
		for _, c := range cs {
			if used[c.Provider] {
				continue
			}
			used[c.Provider] = true
			tier := "cheap"
			if name == "best" {
				tier = []string{"deep", "standard", "cheap"}[min(len(t.Entries), 2)]
			}
			t.Entries = append(t.Entries, Entry{Provider: c.Provider, Model: c.Model, Tier: tier})
			if len(t.Entries) == 3 {
				break
			}
		}
		if len(t.Entries) == 0 {
			for _, ct := range current {
				if ct.Task == info.Task {
					t.Entries = ct.Entries
				}
			}
		}
		out = append(out, t)
	}
	return out, nil
}
