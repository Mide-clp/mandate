package controls

// A daily AI budget per stage (migration 0033). Each stage that spends on AI
// has its own daily allowance, a settings row budget_<stage> holding
// {usd, by, at, note} with its history in settings_audit (area
// "stage_budget"). The worker enforces the rules before every claim
// (worker/worker/budgets.py, the same arithmetic as Compute here); the core
// shows them in Controls, the queue and the tape.
//
// The rules:
//
//  1. A stage whose spend today reached its own budget starts nothing more
//     today, like a paused stage; the other stages keep flowing.
//  2. The daily cap stays the ceiling. It counts each stage's spend only up
//     to that stage's own budget, so a stage that ran over (a deep dive that
//     was already running may finish) never uses another stage's allowance;
//     spend outside the stages counts in full.
//  3. A new deep dive starts only while the research budget has what one
//     usually costs left (never more than the whole budget); a single
//     researcher or a final review needs one session's cap left.
//  4. Stage budgets summing above the daily cap are allowed: Controls warns,
//     and the daily cap wins.
//  5. At a stage's budget, at_cap "wait" waits for the next budget day;
//     "stop" pauses the stage (pause_<stage>, by Mandate) and says so.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // Pacific/Auckland for the reset time, whatever the image ships

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Budget is one stage's daily allowance as stored.
type Budget struct {
	USD  float64    `json:"usd"`
	By   string     `json:"by,omitempty"`
	At   *time.Time `json:"at,omitempty"`
	Note string     `json:"note,omitempty"`
}

// BudgetSetting is the settings key of a stage's daily budget.
func BudgetSetting(stage string) string { return "budget_" + stage }

// Budgeted is true for a stage that spends on AI and so has a budget of its
// own (scout, research, portfolio; a future themes stage the same way).
func Budgeted(stage string) bool {
	s, ok := Find(stage)
	return ok && s.AI && len(s.Kinds) > 0
}

// BudgetKeys lists the budgeted stages in pipeline order.
func BudgetKeys() []string {
	var out []string
	for _, s := range Stages {
		if Budgeted(s.Key) {
			out = append(out, s.Key)
		}
	}
	return out
}

// ReadBudgets returns every budgeted stage's row; a stage with no row is
// missing from the map (it has no budget of its own, only the daily cap).
func ReadBudgets(ctx context.Context, q Querier) (map[string]Budget, error) {
	out := map[string]Budget{}
	rows, err := q.Query(ctx, `select key, value, updated_at from settings where key like 'budget\_%'`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw []byte
		var updated time.Time
		if err := rows.Scan(&key, &raw, &updated); err != nil {
			return out, err
		}
		stage := strings.TrimPrefix(key, "budget_")
		if !Budgeted(stage) {
			continue
		}
		var b Budget
		if json.Unmarshal(raw, &b) != nil || b.USD < 0 || math.IsNaN(b.USD) {
			continue
		}
		if b.At == nil {
			u := updated.UTC()
			b.At = &u
		}
		out[stage] = b
	}
	return out, rows.Err()
}

// Spend is today's AI spend split by stage: each ledger row counts its
// priced cost, else the estimate an unpriced row carries (the worker's
// rule), and belongs to the stage whose job kinds include its job's kind.
// Other is spend outside the stages (retro, workflow steps, no job).
type Spend struct {
	Total   float64
	ByStage map[string]float64
	Other   float64
}

// SpendToday reads the ledger for the budget day (the budget_day knob, as
// the daily cap).
func SpendToday(ctx context.Context, q Querier) (Spend, error) {
	sp := Spend{ByStage: map[string]float64{}}
	day, tz := settings.DayClause(ctx, q)
	rows, err := q.Query(ctx, `select coalesce(j.kind, ''), coalesce(sum(coalesce(l.cost_usd, l.estimated_usd, 0)), 0)::float8
		from cost_ledger l left join jobs j on j.id = l.job_id where `+qualify(day)+` group by 1`, tz)
	if err != nil {
		return sp, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var v float64
		if err := rows.Scan(&kind, &v); err != nil {
			return sp, err
		}
		sp.Total += v
		if st, ok := KindStage(kind); ok && Budgeted(st.Key) {
			sp.ByStage[st.Key] += v
		} else {
			sp.Other += v
		}
	}
	return sp, rows.Err()
}

// qualify points the day clause's ledger columns at the ledger alias.
func qualify(clause string) string {
	return strings.NewReplacer("day_utc", "l.day_utc", "called_at", "l.called_at").Replace(clause)
}

// Allowance is one stage's budget against its spend today.
type Allowance struct {
	Stage     string  `json:"stage"`
	Has       bool    `json:"has_budget"`
	BudgetUSD float64 `json:"budget_usd"`
	SpentUSD  float64 `json:"spent_usd"`
	LeftUSD   float64 `json:"left_usd"`
	AtBudget  bool    `json:"at_budget"`
}

// Ledger is the day's money as the claim rules see it.
type Ledger struct {
	DailyUSD float64
	Spend    Spend
	Stages   map[string]Allowance
	// Counted is what the daily cap counts: each stage's spend up to its own
	// budget, plus everything outside the stages.
	Counted float64
	// Sum is the stage budgets added up; Over is Sum above the daily cap.
	Sum  float64
	Over bool
	// AtCap: the daily cap is reached on Counted, so nothing starts.
	AtCap bool
	// DeepDiveUSD is what a new deep dive needs left (rule 3); SessionUSD
	// what a single researcher or a final review needs.
	DeepDiveUSD float64
	DeepDiveTyp bool // DeepDiveUSD is the median of recent deep dives
	// PerBundleUSD is the per case cap: no deep dive spends more, whatever
	// its model.
	PerBundleUSD float64
	// DeepDiveOn and DeepDiveScale: deep dives run on another, dearer
	// service than their step's first (a move after a cap, Switch), so one
	// costs DeepDiveScale times as much, at most the per case cap
	// (worker/worker/services.py fit).
	DeepDiveOn    string
	DeepDiveScale float64
	SessionUSD    float64
	// AskUSD is the most one question may cost without fresh web research
	// (the asks_cap_usd knob): a question waits while the Asks budget has
	// less than this left (rule 3, for the asks stage).
	AskUSD   float64
	ResetsAt time.Time
}

// Compute applies the rules to a day's numbers. It is the worker's
// arithmetic (worker/worker/budgets.py decide); a test keeps them equal.
func Compute(daily float64, budgets map[string]Budget, sp Spend) Ledger {
	l := Ledger{DailyUSD: daily, Spend: sp, Stages: map[string]Allowance{}, Counted: sp.Other}
	for _, k := range BudgetKeys() {
		a := Allowance{Stage: k, SpentUSD: sp.ByStage[k]}
		b, ok := budgets[k]
		if ok {
			a.Has, a.BudgetUSD = true, b.USD
			a.LeftUSD = math.Max(0, b.USD-a.SpentUSD)
			a.AtBudget = a.SpentUSD >= b.USD-1e-9
			l.Counted += math.Min(a.SpentUSD, b.USD)
			l.Sum += b.USD
		} else {
			l.Counted += a.SpentUSD
		}
		l.Stages[k] = a
	}
	l.Over = l.Sum > daily+1e-9
	l.AtCap = daily > 0 && l.Counted >= daily-1e-9
	return l
}

// Hold is why a job kind is not claimed now although its stage runs.
type Hold struct {
	Stage string `json:"stage"`
	Label string `json:"label"`
	// Reason is short ("Scouting reached its $0.10 for today"), Sentence the
	// whole line with the reset time.
	Reason   string `json:"reason"`
	Sentence string `json:"sentence"`
	// Headroom: the stage has budget left, but less than this kind needs.
	Headroom bool `json:"headroom"`
	// Until is when the budget day turns: "00:00 UTC (1:00 pm NZ)".
	Until string `json:"until"`
}

// Holds lists the job kinds the budgets hold now: every kind of a stage at
// its budget, and the research kinds that need more than is left.
func (l Ledger) Holds() map[string]Hold {
	out := map[string]Hold{}
	until := ResetWords(l.ResetsAt)
	for _, st := range Stages {
		a, ok := l.Stages[st.Key]
		if !ok || !a.Has {
			continue
		}
		if a.AtBudget {
			reason := fmt.Sprintf("%s reached its %s for today", st.Label, Money(a.BudgetUSD))
			for _, k := range st.Kinds {
				out[k] = Hold{Stage: st.Key, Label: st.Label, Until: until, Reason: reason, Sentence: reason + ", so it waits until " + until + "."}
			}
			continue
		}
		if st.Key == "asks" {
			// one question needs its cap left, of the stage or of the daily cap
			eff, left := a.LeftUSD, fmt.Sprintf("%s has %s of its %s left today", st.Label, Money(a.LeftUSD), Money(a.BudgetUSD))
			if room := math.Max(0, l.DailyUSD-l.Counted); l.DailyUSD > 0 && room < eff {
				eff, left = room, fmt.Sprintf("The daily cap has %s left today", Money(room))
			}
			if need := math.Min(l.AskUSD, a.BudgetUSD); need > 0 && eff < need-1e-9 {
				for _, k := range st.Kinds {
					out[k] = Hold{Stage: st.Key, Label: st.Label, Headroom: true, Until: until,
						Reason:   left + ", less than one question may cost",
						Sentence: fmt.Sprintf("%s, less than one question may cost (%s), so it waits until %s.", left, Money(need), until)}
				}
			}
			continue
		}
		if st.Key != "research" {
			continue
		}
		// what is left of the stage's budget, or of the daily cap when the
		// stage budgets add up to more and the cap has less room (rule 4)
		eff := a.LeftUSD
		left := fmt.Sprintf("%s has %s of its %s left today", st.Label, Money(a.LeftUSD), Money(a.BudgetUSD))
		if room := math.Max(0, l.DailyUSD-l.Counted); l.DailyUSD > 0 && room < eff {
			eff = room
			left = fmt.Sprintf("The daily cap has %s left today", Money(room))
		}
		// never more than the whole budget: with no history and a per case
		// cap above it, one deep dive a day starts on an untouched budget
		dd := math.Min(l.DeepDiveUSD, a.BudgetUSD)
		on := ""
		if l.DeepDiveScale > 1+1e-9 && l.DeepDiveUSD > 0 {
			scaled := l.DeepDiveUSD * l.DeepDiveScale
			if l.PerBundleUSD > 0 {
				scaled = math.Min(scaled, l.PerBundleUSD)
			}
			dd, on = math.Min(scaled, a.BudgetUSD), l.DeepDiveOn
		}
		if dd > 0 && eff < dd-1e-9 {
			need := "about " + Money(dd)
			if l.DeepDiveTyp && on == "" {
				need = "usually about " + Money(dd)
			}
			h := Hold{Stage: st.Key, Label: st.Label, Headroom: true, Until: until,
				Reason:   left + ", less than a deep dive needs",
				Sentence: fmt.Sprintf("%s, and a deep dive costs %s, so new deep dives wait until %s.", left, need, until)}
			if on != "" {
				h.Reason = left + ", less than a deep dive on " + on + " needs"
				h.Sentence = fmt.Sprintf("%s, and a deep dive on %s costs %s at its rates, so new deep dives wait until %s.", left, on, need, until)
			}
			out["research"] = h
		}
		if ss := math.Min(l.SessionUSD, a.BudgetUSD); ss > 0 && eff < ss-1e-9 {
			for _, k := range []string{"research_single", "synthesis"} {
				out[k] = Hold{Stage: st.Key, Label: st.Label, Headroom: true, Until: until,
					Reason:   left + ", less than one AI session may cost",
					Sentence: fmt.Sprintf("%s, less than one AI session may cost (%s), so it waits until %s.", left, Money(ss), until)}
			}
		}
	}
	return out
}

// Money is a figure in the controls words: two decimals, three only under a
// cent ("$0.10", "$1.70", "$0.004").
func Money(x float64) string {
	if x > 0 && x < 0.01 {
		return fmt.Sprintf("$%.3f", x)
	}
	return fmt.Sprintf("$%.2f", x)
}

var nz = func() *time.Location {
	if l, err := time.LoadLocation("Pacific/Auckland"); err == nil {
		return l
	}
	return time.FixedZone("NZ", 12*3600)
}()

// ResetWords names a reset time for the operator: "00:00 UTC (1:00 pm NZ)",
// New Zealand daylight saving included.
func ResetWords(t time.Time) string {
	if t.IsZero() {
		return "the budget day turns"
	}
	return t.UTC().Format("15:04") + " UTC (" + strings.ToLower(t.In(nz).Format("3:04 pm")) + " NZ)"
}

// NextReset is when the budget day turns after now: the next midnight UTC,
// or local midnight when budget_day is local.
func NextReset(ctx context.Context, q Querier, now time.Time) time.Time {
	loc := time.UTC
	if knobs.String(ctx, q, "budget_day") == "local" {
		loc = knobs.Location(ctx, q)
	}
	t := now.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc).UTC()
}

// DeepDiveNeed is what a new deep dive needs left of the research budget:
// what one usually costs (the median of the deep dives finished in the last
// 14 days, when at least five did; the sign-off quote's rule), else the per
// case cap. typical is true for the median.
func DeepDiveNeed(ctx context.Context, q Querier, perBundle float64) (usd float64, typical bool) {
	var n int
	var med *float64
	_ = q.QueryRow(ctx, `select count(*)::int, percentile_cont(0.5) within group (order by cost_usd)::float8
		from run_bundles where status = 'done' and cost_usd is not null and finished_at > now() - interval '14 days'`).Scan(&n, &med)
	if n >= 5 && med != nil && *med > 0 {
		return *med, true
	}
	return perBundle, false
}

// LoadLedger reads today's budgets and spend and applies the rules.
func LoadLedger(ctx context.Context, q Querier, now time.Time) (Ledger, error) {
	b, err := settings.GetBudgets(ctx, q)
	if err != nil {
		return Ledger{}, err
	}
	sb, err := ReadBudgets(ctx, q)
	if err != nil {
		return Ledger{}, err
	}
	sp, err := SpendToday(ctx, q)
	if err != nil {
		return Ledger{}, err
	}
	daily, _ := b.DailyUSD.Float64()
	l := Compute(daily, sb, sp)
	perBundle, _ := b.PerBundleUSD.Float64()
	l.SessionUSD, _ = b.PerSessionUSD.Float64()
	l.PerBundleUSD = perBundle
	l.DeepDiveUSD, l.DeepDiveTyp = DeepDiveNeed(ctx, q, perBundle)
	l.AskUSD = knobs.Float(ctx, q, "asks_cap_usd")
	l.ResetsAt = NextReset(ctx, q, now)
	if sb, err := LoadServiceBoard(ctx, q, now); err == nil {
		if sw, ok := sb.Switches["research"]; ok && sw.Ratio > 1 {
			l.DeepDiveOn, l.DeepDiveScale = sw.ToName, sw.Ratio
		}
	}
	return l, nil
}

// MaxStageBudget is the most one stage may be given a day.
const MaxStageBudget = 10000.0

// SetBudget writes a stage's daily budget with who, and audits it. changed
// is false when it already was that amount. A refusal (settings.IsRefusal)
// is a sentence for the page.
func SetBudget(ctx context.Context, pool *pgxpool.Pool, stage string, usd float64, by string) (Budget, bool, error) {
	st, ok := Find(stage)
	if !ok || stage == All {
		return Budget{}, false, fmt.Errorf("%w %q; the stages are %s", ErrUnknown, stage, strings.Join(Keys(), ", "))
	}
	if !Budgeted(stage) {
		return Budget{}, false, settings.Refuse(st.Label + " uses no AI, so it costs nothing and has no budget.")
	}
	switch {
	case math.IsNaN(usd) || math.IsInf(usd, 0) || usd < 0:
		return Budget{}, false, settings.Refuse("A stage's budget is a dollar amount of $0 or more. $0 stops it spending today.")
	case usd > MaxStageBudget:
		return Budget{}, false, settings.Refuse("A stage's budget can be at most $10,000 a day.")
	}
	usd = math.Round(usd*10000) / 10000
	if by == "" {
		by = "you"
	}
	now := time.Now().UTC()
	b := Budget{USD: usd, By: by, At: &now}
	changed := false
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var oldRaw []byte
		err := tx.QueryRow(ctx, `select value from settings where key = $1 for update`, BudgetSetting(stage)).Scan(&oldRaw)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var old Budget
		if len(oldRaw) > 0 && json.Unmarshal(oldRaw, &old) == nil && math.Abs(old.USD-usd) < 1e-9 {
			b = old
			return nil
		}
		raw, _ := json.Marshal(b)
		if _, err := tx.Exec(ctx, `insert into settings (key, value) values ($1, $2)
			on conflict (key) do update set value = excluded.value, updated_at = now()`, BudgetSetting(stage), raw); err != nil {
			return err
		}
		var oldV any
		if len(oldRaw) > 0 {
			oldV = json.RawMessage(oldRaw)
		}
		changed = true
		reason := "Controls: " + st.Label + " budget set to " + Money(usd) + " a day"
		if len(oldRaw) > 0 {
			reason = "Controls: " + st.Label + " budget from " + Money(old.USD) + " to " + Money(usd) + " a day"
		}
		return settings.AuditStageBudget(ctx, tx, BudgetSetting(stage), oldV, json.RawMessage(raw), settings.Change{Actor: by, Reason: reason})
	})
	return b, changed, err
}
