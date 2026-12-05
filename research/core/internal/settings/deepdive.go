package settings

// What one deep dive is expected to cost, for the Watchlists "Research this
// coin" confirm: the research case, the contrarian and the report, each on
// the model the policy would use. When nothing is usable now (every AI
// service off, say) each job is priced on the first model in its list,
// which is what runs once a service is back on, and Waiting says the job
// will sit in the queue. Sized on last week's sessions, like the Settings
// page; Sized is false when nothing ran last week to size a part.

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// DeepDiveTasks are the jobs one deep dive runs.
var DeepDiveTasks = []string{"agent_research", "contrarian", "compile"}

// DeepDiveQuote is the expected cost of one deep dive and the state it
// would run in.
type DeepDiveQuote struct {
	USD        *decimal.Decimal `json:"usd"`         // nil when no part could be sized
	Partial    bool             `json:"partial"`     // some parts could not be sized
	Model      string           `json:"model"`       // the research model, in display words
	Provider   string           `json:"provider"`    // its service
	Waiting    bool             `json:"waiting"`     // nothing usable now; it waits in the queue
	AllOff     bool             `json:"all_off"`     // every AI service is off
	Sentence   string           `json:"sentence"`    // the policy's own words for the research job
	CapUSD     *decimal.Decimal `json:"cap_usd"`     // the per deep dive cap (budgets.per_bundle_usd)
	DailyUSD   *decimal.Decimal `json:"daily_usd"`   // today's budget
	SpentToday decimal.Decimal  `json:"spent_today"` // spent under the budget day so far
	KillSwitch bool             `json:"kill_switch"` // the kill switch is on: nothing runs
	SizedOn    int              `json:"sized_on"`    // research sessions it was sized on
}

// DeepDiveCost prices one deep dive now: every researcher the operator
// chose (research_roles, four by default), the contrarian and the report.
func DeepDiveCost(ctx context.Context, pool *pgxpool.Pool) (DeepDiveQuote, error) {
	return DeepDiveCostFor(ctx, pool, "")
}

// EquityResearchers is how many researchers a stock deep dive runs (business,
// fundamentals, ownership, news; worker/worker/agents.py EQUITY_RESEARCHERS).
// The operator's research_roles choice names crypto roles, so it does not
// apply to stocks.
const EquityResearchers = 4

// DeepDiveCostFor prices one deep dive of a subject kind: a stock runs the
// four equity researchers, anything else the crypto researchers the
// operator chose; both then the contrarian and the report, on the same
// models (the same policy tasks), so the figure is sized the same way.
func DeepDiveCostFor(ctx context.Context, pool *pgxpool.Pool, kind string) (DeepDiveQuote, error) {
	roles := len(knobs.Strings(ctx, pool, "research_roles"))
	if roles == 0 {
		roles = 4
	}
	if kind == "stock" {
		roles = EquityResearchers
	}
	return StepCost(ctx, pool, []StepPart{{Task: "agent_research", Sessions: roles}, {Task: "contrarian", Sessions: 1}, {Task: "compile", Sessions: 1}})
}

// StepPart is one kind of AI session a step runs, and how many of it.
type StepPart struct {
	Task     string // a policy task: agent_research, contrarian, compile, classify
	Sessions int
}

// StepCost prices any set of sessions now, the way DeepDiveCost prices a
// deep dive: each on the model the policy would use (or the first in its
// list when nothing is usable), at last week's average session size. The
// first part names the model, the policy's sentence and the sessions it was
// sized on; a step with no parts (the safety checks, which are code) has no
// figure and only reports the state it would run in.
func StepCost(ctx context.Context, pool *pgxpool.Pool, parts []StepPart) (DeepDiveQuote, error) {
	var q DeepDiveQuote
	v, err := Active(ctx, pool)
	if err != nil {
		return q, err
	}
	st, err := LoadState(ctx, pool)
	if err != nil {
		return q, err
	}
	b, err := GetBudgets(ctx, pool)
	if err != nil {
		return q, err
	}
	spend, err := SpendNow(ctx, pool)
	if err != nil {
		return q, err
	}
	q.CapUSD, q.DailyUSD, q.SpentToday = b.PerBundleUSD, b.DailyUSD, spend.Today
	q.AllOff = AllOff(ctx, pool)
	_ = pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)`).Scan(&q.KillSwitch)
	prices, _ := CurrentPrices(ctx, pool)
	resolved := map[string]Resolved{}
	for _, r := range Resolve(ctx, pool, v.Policy, st) {
		resolved[r.Task] = r
	}
	entries := map[string][]Entry{}
	for _, t := range v.Policy {
		entries[t.Task] = t.Entries
	}
	total := decimal.Zero
	sized := 0
	for i, part := range parts {
		if part.Sessions <= 0 {
			continue
		}
		r := resolved[part.Task]
		var e *Entry
		if r.Chosen != nil {
			e = r.Chosen
		} else {
			q.Waiting = true
			if es := entries[part.Task]; len(es) > 0 {
				e = &es[0]
			}
		}
		if i == 0 {
			q.Sentence = r.Sentence
			if e != nil {
				q.Model, q.Provider = displayModel(ctx, pool, e.Provider, e.Model), e.Provider
			}
		}
		if e == nil {
			q.Partial = true
			continue
		}
		cost, n, ok := sessionCost(ctx, pool, part.Task, *e, prices)
		if !ok {
			q.Partial = true
			continue
		}
		if i == 0 {
			q.SizedOn = n
		}
		total = total.Add(cost.Mul(decimal.NewFromInt(int64(part.Sessions))))
		sized++
	}
	if sized > 0 {
		t := total.Round(4)
		q.USD = &t
	}
	if q.AllOff {
		q.Waiting = true
		q.Sentence = NoAI
	}
	return q, nil
}
