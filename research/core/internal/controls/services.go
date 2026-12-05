package controls

// AI service caps beside the stage budgets (13 Oct 2026). Each AI service
// has its own switch and its own daily (and monthly) cap in provider_settings,
// set on the AI services page. A stage can have room left in its own budget
// while every service its jobs may use is capped or off: on 13 Oct Deep
// research showed "$1.96 of $2.65 today" while DeepSeek had spent $2.09 of
// its own $2.00 across every stage and Anthropic was off, so six signed-off
// deep dives sat in the queue and the operator thought Mandate had died.
//
// This file says so in plain words. For each job kind it walks each step's
// chain (KindTasks): the step's own rows, then, with the setting
// ai_fallback on, the automatic fallback's other services
// (settings/fallback.go, 13 Oct 2026). A kind is held only when a step has
// no service left with room (every one capped or turned off): only the
// operator's settings or the reset can free it. A kind that runs on
// another service than its step's first is a move, said as "DeepSeek
// reached its cap; deep dives now run on Gemini 3.8 Flash". A service in a
// cooldown, with no key or at its most sessions at once is not counted
// here; those waits are short and have their own words.
//
// The worker makes the same computation before every claim
// (worker/worker/services.py) and leaves those kinds queued, like a paused
// stage, until a cap or a switch changes or the day turns.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/settings"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// KindTasks are the model policy tasks a job of each kind must resolve
// before it spends anything (worker/worker/services.py KIND_TASKS; a test
// keeps them equal). A deep dive resolves its researchers, the devil's
// advocate and the final review before any money is spent; the portfolio
// jobs' fact packs and thesis checks call AI only for some steps, so they
// are not held.
var KindTasks = map[string][]string{
	"scout":           {"classify"},
	"research":        {"agent_research", "contrarian", "compile"},
	"research_single": {"agent_research"},
	"synthesis":       {"compile"},
	"thesis_build":    {"compile"},
	"book_review":     {"compile"},
	"theme_draft":     {"classify"},
	"theme_note":      {"classify"},
	"theme_upside":    {"classify"},
	"lead_plan":       {"compile"},
	"asset_ask":       {"compile"},
	"position_note":   {"classify"},
	"idea_lines":      {"classify"},
}

// Service is one AI service's switch and own caps against its spend, as
// the worker counts spend: each ledger row's priced cost, else the
// estimate an unpriced row carries.
type Service struct {
	ID            string          `json:"provider"`
	Name          string          `json:"name"`
	Enabled       bool            `json:"enabled"`
	DailyCapUSD   *float64        `json:"daily_cap_usd"`
	MonthlyCapUSD *float64        `json:"monthly_cap_usd"`
	SpentToday    float64         `json:"spent_today_usd"`
	SpentMonth    float64         `json:"spent_month_usd"`
	Credit        json.RawMessage `json:"credit,omitempty"`
	CreditAt      *time.Time      `json:"credit_at,omitempty"`
	// CreditText: "$4.12 credit left", when the service reports one.
	CreditText string `json:"credit_text,omitempty"`
	// State: on, off, daily_cap or monthly_cap.
	State string `json:"state"`
	// Spent: "$2.09 of its own $2.00 today", or "$0.41 today, no cap of its own".
	Spent string `json:"spent"`
	// Month: "$9.10 of its own $50.00 this month", only with a monthly cap.
	Month string `json:"month,omitempty"`
	// Line: "Over its own $2.00 daily cap until 00:00 UTC (1:00 pm NZ)",
	// "Taking jobs, $0.80 of its own cap left today".
	Line string `json:"line"`
	// Used: today's spend against the daily cap, 0 to 1, for the meter;
	// null with no daily cap.
	Used *float64 `json:"used"`
}

// OverDaily is true once today's spend reached the daily cap (the worker's
// live.ProviderLive.over_cap rule).
func (s Service) OverDaily() bool { return s.DailyCapUSD != nil && s.SpentToday >= *s.DailyCapUSD }

// OverMonthly is the same for the monthly cap.
func (s Service) OverMonthly() bool {
	return s.MonthlyCapUSD != nil && s.SpentMonth >= *s.MonthlyCapUSD
}

// Blocked is true when the operator's settings keep the service from new
// work: off, or at one of its own caps.
func (s Service) Blocked() bool { return !s.Enabled || s.OverDaily() || s.OverMonthly() }

// ServiceName is a service as the console names it (events.ProviderName,
// console copy/providers.ts).
func ServiceName(id string) string {
	switch strings.ToLower(id) {
	case "anthropic":
		return "Anthropic"
	case "deepseek":
		return "DeepSeek"
	case "google", "gemini":
		return "Gemini"
	case "":
		return "an AI service"
	}
	return strings.ToUpper(id[:1]) + id[1:]
}

// Block is why a job kind cannot start now although its stage runs: every
// service its policy lists is capped or turned off.
type Block struct {
	Kind  string `json:"kind"`
	Stage string `json:"stage"`
	// Capped and Off are the service ids, in the policy's order.
	Capped []string `json:"capped"`
	Off    []string `json:"off"`
	// Monthly: every capped service is at its monthly cap, so the day
	// turning frees nothing.
	Monthly bool `json:"monthly,omitempty"`
	// Short: "DeepSeek's own $2.00 daily cap is reached and Anthropic is off".
	Short string `json:"short"`
	// Fix: "Raise DeepSeek's cap or turn Anthropic on".
	Fix string `json:"fix"`
	// Until: "00:00 UTC (1:00 pm NZ)" when a reset frees it, else empty.
	Until    string     `json:"until,omitempty"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	// Waiting is the Controls line: "Waiting: <short>. <fix>, or it starts
	// again at <until>."
	Waiting string `json:"waiting"`
	// Sentence is the queue's words: "Waiting for an AI service: DeepSeek
	// reached its own $2.00 cap for today and Anthropic is turned off. It
	// starts at 00:00 UTC (1:00 pm NZ) or when you raise the cap."
	Sentence string `json:"sentence"`
	// Pill names the cause briefly: "DeepSeek's cap is reached and
	// Anthropic is off".
	Pill string `json:"pill"`
}

// ServiceBoard is every service, every blocked kind and every kind that
// moved to another service now.
type ServiceBoard struct {
	Services []Service         `json:"services"`
	Blocks   map[string]Block  `json:"blocks"`
	Switches map[string]Switch `json:"switches"`
	// Fallback is the ai_fallback setting ("Move to another AI service
	// when one reaches its cap").
	Fallback bool `json:"fallback"`
	// Chains is each step's effective chain now, for Controls.
	Chains   []StepChain `json:"chains"`
	ResetsAt time.Time   `json:"resets_at"`
	Resets   string      `json:"resets"`
}

// StepChain is one step's chain as Controls shows it: "Research: DeepSeek
// Flash (at its cap), Claude Haiku 5.5 (off), Gemini 3.8 Flash (runs,
// added automatically)".
type StepChain struct {
	Task  string      `json:"task"`
	Label string      `json:"label"`
	Links []ChainLink `json:"links"`
	// Runs is the index of the link that runs now, -1 when none.
	Runs int `json:"runs"`
	// Sentence: "Research runs on Gemini 3.8 Flash: DeepSeek reached its
	// cap and Anthropic is off." or "Research waits: ...".
	Sentence string `json:"sentence"`
}

// ChainLink is one link of a step's chain with its state: runs, ready,
// daily_cap, monthly_cap, off (the service), row_off (this step's row),
// cannot (the service cannot do this step).
type ChainLink struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Name     string `json:"name"`
	Service  string `json:"service"`
	Auto     bool   `json:"auto"`
	State    string `json:"state"`
	Why      string `json:"why,omitempty"`
}

// Chains is each step's effective chain against the services now.
func Chains(p settings.Policy, svcs map[string]Service, opt PlanOptions) []StepChain {
	names := opt.Names
	if names == nil {
		names = func(provider, model string) string { return settings.ModelName(provider, model, "") }
	}
	out := []StepChain{}
	for _, t := range p {
		label := t.Task
		for _, info := range settings.Tasks {
			if info.Task == t.Task {
				label = info.Label
			}
		}
		sc := StepChain{Task: t.Task, Label: label, Links: []ChainLink{}, Runs: -1}
		var causes []string
		for _, e := range settings.Chain(t.Task, p, opt.Fallback, opt.Prices) {
			l := ChainLink{Provider: e.Provider, Model: e.Model, Name: names(e.Provider, e.Model), Service: ServiceName(e.Provider), Auto: e.Auto}
			s, known := svcs[e.Provider]
			switch {
			case e.Off:
				l.State, l.Why = "row_off", "turned off for this step by you"
			case settings.Cannot(t.Task, e.Provider) != "":
				l.State, l.Why = "cannot", settings.Cannot(t.Task, e.Provider)
			case known && !s.Enabled:
				l.State, l.Why = "off", "turned off by you"
				if sc.Runs < 0 {
					causes = append(causes, l.Service+" is off")
				}
			case known && s.OverDaily():
				l.State, l.Why = "daily_cap", "at its own "+Money(*s.DailyCapUSD)+" daily cap"
				if sc.Runs < 0 {
					causes = append(causes, l.Service+" reached its cap")
				}
			case known && s.OverMonthly():
				l.State, l.Why = "monthly_cap", "at its own "+Money(*s.MonthlyCapUSD)+" monthly cap"
				if sc.Runs < 0 {
					causes = append(causes, l.Service+" reached its cap")
				}
			case sc.Runs < 0:
				l.State, sc.Runs = "runs", len(sc.Links)
			default:
				l.State = "ready"
			}
			sc.Links = append(sc.Links, l)
		}
		causes = dedupe(causes)
		switch {
		case sc.Runs >= 0 && len(causes) > 0:
			sc.Sentence = label + " runs on " + sc.Links[sc.Runs].Name + ": " + andList(causes) + "."
		case sc.Runs >= 0:
			sc.Sentence = label + " runs on " + sc.Links[sc.Runs].Name + "."
		case len(causes) > 0:
			sc.Sentence = label + " waits: " + andList(causes) + "."
		default:
			sc.Sentence = label + " has no AI service that can do it."
		}
		out = append(out, sc)
	}
	return out
}

func dedupe(xs []string) []string {
	var out []string
	for _, x := range xs {
		if !has(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// KindNoun is what the words call jobs of a kind ("deep dives now run on
// Gemini 3.8 Flash"); worker/worker/services.py KIND_NOUNS says the same.
var KindNoun = map[string]string{
	"scout":           "scout checks",
	"research":        "deep dives",
	"research_single": "single researcher runs",
	"synthesis":       "final reviews",
	"thesis_build":    "thesis builds",
	"book_review":     "book reviews",
	"theme_draft":     "theme drafts",
	"theme_note":      "theme notes",
	"theme_upside":    "theme upside picks",
	"lead_plan":       "lead readings",
	"asset_ask":       "asset questions",
	"position_note":   "position notes",
	"idea_lines":      "idea lines",
}

// Switch is a kind that runs, but not on its step's first service: the
// services before the one that runs are at their own cap (Capped) or
// turned off (Off).
type Switch struct {
	Kind   string   `json:"kind"`
	Stage  string   `json:"stage"`
	Task   string   `json:"task"`
	Capped []string `json:"capped"`
	Off    []string `json:"off"`
	// To is the service and model that runs now; Auto when the automatic
	// fallback added it.
	To      string `json:"to"`
	ToModel string `json:"to_model"`
	ToName  string `json:"to_name"` // "Gemini 3.8 Flash"
	Auto    bool   `json:"auto"`
	// Ratio is what it costs against the step's first row at the
	// settings.Mix (1 when either has no price).
	Ratio float64 `json:"ratio"`
	// Sentence: "DeepSeek reached its cap and Anthropic is off; deep dives
	// now run on Gemini 3.8 Flash."
	Sentence string `json:"sentence"`
}

// PlanOptions are the inputs beside the policy and the services.
type PlanOptions struct {
	// Fallback is the ai_fallback setting.
	Fallback bool
	// Prices are blended prices keyed provider/model (settings.BlendedPrices).
	Prices map[string]float64
	// Names gives a model's display name; settings.ModelName with no
	// catalogue name when nil.
	Names func(provider, model string) string
}

func blockedSvc(svcs map[string]Service, id string) bool {
	s, ok := svcs[id]
	return ok && s.Blocked()
}

// Plan walks each kind's steps (KindTasks) along their chains (the step's
// own rows, then the automatic fallback's when on) against the services'
// switches and own caps: a kind is held (Block) only when one of its steps
// has no service left with room, and runs on another service than its
// step's first (Switch) when an earlier one is capped or off. A row turned
// off for a step, or a service that cannot do it, is passed over without
// counting; a service with no row is on with no cap (the worker's default);
// a step with nothing to walk is left alone (its jobs wait with the
// worker's own reason). The worker makes the same walk before every claim
// (worker/worker/services.py plan).
func Plan(p settings.Policy, svcs map[string]Service, resets, monthResets time.Time, opt PlanOptions) (map[string]Block, map[string]Switch) {
	names := opt.Names
	if names == nil {
		names = func(provider, model string) string { return settings.ModelName(provider, model, "") }
	}
	blocks, switches := map[string]Block{}, map[string]Switch{}
	for kind, tasks := range KindTasks {
		var capped, off []string
		seen := map[string]bool{}
		held := false
		var sw *Switch
		for _, task := range tasks {
			var links []settings.Entry
			for _, e := range settings.Chain(task, p, opt.Fallback, opt.Prices) {
				if e.Off || settings.Cannot(task, e.Provider) != "" {
					continue
				}
				links = append(links, e)
			}
			if len(links) == 0 {
				continue
			}
			runs := -1
			for i, e := range links {
				if !blockedSvc(svcs, e.Provider) {
					runs = i
					break
				}
			}
			if runs >= 0 {
				if links[runs].Provider != links[0].Provider && sw == nil {
					var sc, so []string
					for _, e := range links[:runs] {
						if svcs[e.Provider].Enabled {
							if !has(sc, e.Provider) {
								sc = append(sc, e.Provider)
							}
						} else if !has(so, e.Provider) {
							so = append(so, e.Provider)
						}
					}
					to := links[runs]
					sw = &Switch{Kind: kind, Task: task, Capped: sc, Off: so, To: to.Provider, ToModel: to.Model,
						ToName: names(to.Provider, to.Model), Auto: to.Auto, Ratio: settings.Ratio(links[0], to, opt.Prices)}
				}
				continue
			}
			held = true
			for _, e := range links {
				if seen[e.Provider] {
					continue
				}
				seen[e.Provider] = true
				if svcs[e.Provider].Enabled {
					capped = append(capped, e.Provider)
				} else {
					off = append(off, e.Provider)
				}
			}
		}
		st, _ := KindStage(kind)
		if held {
			b := Block{Kind: kind, Capped: capped, Off: off, Stage: st.Key}
			words(&b, svcs, resets, monthResets)
			blocks[kind] = b
			continue
		}
		if sw != nil {
			sw.Stage = st.Key
			if sw.Capped == nil {
				sw.Capped = []string{}
			}
			if sw.Off == nil {
				sw.Off = []string{}
			}
			sw.Sentence = SwitchSentence(*sw)
			switches[kind] = *sw
		}
	}
	return blocks, switches
}

// SwitchSentence is a move in words: "DeepSeek reached its cap and
// Anthropic is off; deep dives now run on Gemini 3.8 Flash."
func SwitchSentence(sw Switch) string {
	var causes []string
	for _, id := range sw.Capped {
		causes = append(causes, ServiceName(id)+" reached its cap")
	}
	for _, id := range sw.Off {
		causes = append(causes, ServiceName(id)+" is off")
	}
	noun := KindNoun[sw.Kind]
	if noun == "" {
		noun = sw.Kind
	}
	return andList(causes) + "; " + noun + " now run on " + sw.ToName + "."
}

// Blocks is Plan's held kinds with the step's own lists alone (no
// automatic fallback), the rule before 13 Oct's fallback; kept for its
// callers and tests.
func Blocks(p settings.Policy, svcs map[string]Service, resets, monthResets time.Time) map[string]Block {
	b, _ := Plan(p, svcs, resets, monthResets, PlanOptions{})
	return b
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// words fills a block's sentences.
func words(b *Block, svcs map[string]Service, resets, monthResets time.Time) {
	var capPhr, capPast, capNames []string
	daily := false
	for _, id := range b.Capped {
		s := svcs[id]
		n := ServiceName(id)
		capNames = append(capNames, n)
		if s.OverDaily() {
			daily = true
			capPhr = append(capPhr, n+"'s own "+Money(*s.DailyCapUSD)+" daily cap")
			capPast = append(capPast, n+" reached its own "+Money(*s.DailyCapUSD)+" cap for today")
		} else if s.MonthlyCapUSD != nil {
			capPhr = append(capPhr, n+"'s own "+Money(*s.MonthlyCapUSD)+" monthly cap")
			capPast = append(capPast, n+" reached its own "+Money(*s.MonthlyCapUSD)+" cap for this month")
		}
	}
	var offNames []string
	for _, id := range b.Off {
		offNames = append(offNames, ServiceName(id))
	}
	b.Monthly = len(b.Capped) > 0 && !daily
	switch {
	case daily:
		t := resets
		b.ResetsAt, b.Until = &t, ResetWords(resets)
	case b.Monthly:
		t := monthResets
		b.ResetsAt, b.Until = &t, MonthWords(monthResets)
	}

	var short, past, pill, fix []string
	if len(capPhr) > 0 {
		short = append(short, andList(capPhr)+" "+isAre(len(capPhr))+" reached")
		past = append(past, andList(capPast))
		if len(capNames) == 1 {
			pill = append(pill, capNames[0]+"'s cap is reached")
			fix = append(fix, "raise "+capNames[0]+"'s cap")
		} else {
			pill = append(pill, possessives(capNames)+" caps are reached")
			fix = append(fix, "raise "+possessives(capNames)+" caps")
		}
	}
	if len(offNames) > 0 {
		short = append(short, andList(offNames)+" "+isAre(len(offNames))+" off")
		past = append(past, andList(offNames)+" "+isAre(len(offNames))+" turned off")
		pill = append(pill, andList(offNames)+" "+isAre(len(offNames))+" off")
		fix = append(fix, "turn "+orList(offNames)+" on")
	}
	b.Short = strings.Join(short, " and ")
	b.Pill = strings.Join(pill, " and ")
	b.Fix = upperFirst(strings.Join(fix, " or "))
	b.Waiting = "Waiting: " + b.Short + ". " + b.Fix
	if b.Until != "" {
		b.Waiting += ", or it starts again at " + b.Until
	}
	b.Waiting += "."

	raise := "raise the cap"
	if len(b.Capped) > 1 {
		raise = "raise a cap"
	}
	b.Sentence = "Waiting for an AI service: " + strings.Join(past, " and ") + "."
	switch {
	case len(b.Capped) > 0 && len(b.Off) > 0:
		b.Sentence += " It starts at " + b.Until + ", or when you " + raise + " or turn " + orList(offNames) + " on."
	case len(b.Capped) > 0:
		b.Sentence += " It starts at " + b.Until + " or when you " + raise + "."
	default:
		b.Sentence += " It starts when you turn " + orList(offNames) + " on."
	}
}

func possessives(names []string) string {
	ps := make([]string, len(names))
	for i, n := range names {
		ps[i] = n + "'s"
	}
	return andList(ps)
}

func andList(xs []string) string { return joinList(xs, "and") }
func orList(xs []string) string  { return joinList(xs, "or") }

func joinList(xs []string, word string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " " + word + " " + xs[len(xs)-1]
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// MonthWords names the monthly reset: "00:00 UTC on 1 Nov".
func MonthWords(t time.Time) string {
	if t.IsZero() {
		return "the month turns"
	}
	return t.UTC().Format("15:04") + " UTC on " + t.UTC().Format("2 Jan")
}

// NextMonthReset is when the budget month turns after now: the first of
// next month at midnight UTC, or local midnight when budget_day is local.
func NextMonthReset(ctx context.Context, q Querier, now time.Time) time.Time {
	loc := time.UTC
	if knobs.String(ctx, q, "budget_day") == "local" {
		loc = knobs.Location(ctx, q)
	}
	t := now.In(loc)
	return time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc).UTC()
}

// describe fills a service's display fields.
func describe(s *Service, resets, monthResets time.Time) {
	s.Name = ServiceName(s.ID)
	if s.DailyCapUSD != nil {
		s.Spent = Money(s.SpentToday) + " of its own " + Money(*s.DailyCapUSD) + " today"
		u := 1.0
		if *s.DailyCapUSD > 0 {
			u = math.Min(1, math.Max(0, s.SpentToday / *s.DailyCapUSD))
		}
		s.Used = &u
	} else {
		s.Spent = Money(s.SpentToday) + " today, no daily cap of its own"
	}
	if s.MonthlyCapUSD != nil {
		s.Month = Money(s.SpentMonth) + " of its own " + Money(*s.MonthlyCapUSD) + " this month"
	}
	s.CreditText = creditWords(s.Credit)
	switch {
	case !s.Enabled:
		s.State, s.Line = "off", "Turned off by you, so no job sends it work"
	case s.OverDaily():
		s.State, s.Line = "daily_cap", "Over its own "+Money(*s.DailyCapUSD)+" daily cap until "+ResetWords(resets)
	case s.OverMonthly():
		s.State, s.Line = "monthly_cap", "Over its own "+Money(*s.MonthlyCapUSD)+" monthly cap until "+MonthWords(monthResets)
	default:
		s.State, s.Line = "on", "Taking jobs; only the daily cap and the stage budgets limit it"
		if s.DailyCapUSD != nil {
			s.Line = "Taking jobs, " + Money(math.Max(0, *s.DailyCapUSD-s.SpentToday)) + " of its own cap left today"
		}
	}
}

// creditWords reads the balance a service reports (provider_settings.credit):
// "$4.12 credit left", "12.50 CNY credit left", "No credit left".
func creditWords(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var c settings.Credit
	if json.Unmarshal(raw, &c) != nil {
		return ""
	}
	if len(c.Balances) == 0 {
		if !c.Available {
			return "No credit left"
		}
		return ""
	}
	b := c.Balances[0]
	v, err := strconv.ParseFloat(strings.TrimSpace(b.Total), 64)
	if err != nil {
		return ""
	}
	if !c.Available || v <= 0 {
		return "No credit left"
	}
	if strings.EqualFold(b.Currency, "USD") || b.Currency == "" {
		return Money(v) + " credit left"
	}
	return fmt.Sprintf("%.2f %s credit left", v, strings.ToUpper(b.Currency))
}

// LoadServices reads every service's switch, caps, credit and spend.
func LoadServices(ctx context.Context, q Querier, now time.Time) ([]Service, error) {
	day, tz := settings.DayClause(ctx, q)
	month, _ := settings.MonthClause(ctx, q)
	today, err := spendBy(ctx, q, day, tz)
	if err != nil {
		return nil, err
	}
	monthly, err := spendBy(ctx, q, month, tz)
	if err != nil {
		return nil, err
	}
	resets, monthResets := NextReset(ctx, q, now), NextMonthReset(ctx, q, now)
	out := []Service{}
	for _, id := range settings.Providers {
		s := Service{ID: id, Enabled: true, SpentToday: today[id], SpentMonth: monthly[id]}
		var credit []byte
		err := q.QueryRow(ctx, `select enabled, daily_cap_usd::float8, monthly_cap_usd::float8, credit, credit_at
			from provider_settings where provider = $1`, id).Scan(&s.Enabled, &s.DailyCapUSD, &s.MonthlyCapUSD, &credit, &s.CreditAt)
		if err != nil && !strings.Contains(err.Error(), "no rows") {
			return nil, err
		}
		if len(credit) > 0 {
			s.Credit = credit
		}
		if s.CreditAt != nil {
			u := s.CreditAt.UTC()
			s.CreditAt = &u
		}
		describe(&s, resets, monthResets)
		out = append(out, s)
	}
	return out, nil
}

func spendBy(ctx context.Context, q Querier, where, tz string) (map[string]float64, error) {
	out := map[string]float64{}
	rows, err := q.Query(ctx, `select coalesce(provider, ''), coalesce(sum(coalesce(cost_usd, estimated_usd, 0)), 0)::float8
		from cost_ledger where `+where+` group by 1`, tz)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var v float64
		if err := rows.Scan(&p, &v); err != nil {
			return out, err
		}
		out[p] += v
	}
	return out, rows.Err()
}

// LoadServiceBoard reads the services, the policy in force and the
// ai_fallback setting, and applies the rule. With no saved policy (the
// worker then reads its file) nothing is blocked here.
func LoadServiceBoard(ctx context.Context, q Querier, now time.Time) (ServiceBoard, error) {
	svcs, err := LoadServices(ctx, q, now)
	if err != nil {
		return ServiceBoard{Blocks: map[string]Block{}, Switches: map[string]Switch{}, Chains: []StepChain{}}, err
	}
	resets := NextReset(ctx, q, now)
	b := ServiceBoard{Services: svcs, Blocks: map[string]Block{}, Switches: map[string]Switch{}, Chains: []StepChain{},
		ResetsAt: resets, Resets: ResetWords(resets), Fallback: settings.FallbackOn(ctx, q)}
	v, err := settings.Active(ctx, q)
	if err != nil || v == nil {
		return b, nil
	}
	by := map[string]Service{}
	for _, s := range svcs {
		by[s.ID] = s
	}
	opt := PlanOptions{Fallback: b.Fallback, Prices: settings.BlendedPrices(ctx, q), Names: catalogNames(ctx, q)}
	b.Blocks, b.Switches = Plan(v.Policy, by, resets, NextMonthReset(ctx, q, now), opt)
	b.Chains = Chains(v.Policy, by, opt)
	return b, nil
}

// catalogNames names models as the console does: the catalogue's display
// name when it is a real one (settings.ModelName).
func catalogNames(ctx context.Context, q Querier) func(provider, model string) string {
	display := map[string]string{}
	if rows, err := q.Query(ctx, `select provider, model, coalesce(display_name, '') from model_catalog`); err == nil {
		for rows.Next() {
			var p, m, d string
			if rows.Scan(&p, &m, &d) == nil {
				display[p+"/"+m] = d
			}
		}
		rows.Close()
	}
	return func(provider, model string) string {
		return settings.ModelName(provider, model, display[provider+"/"+model])
	}
}

// StageSwitch is the move a stage's row shows: the first of its kinds that
// runs on another service than its step's first, in the stage's own order.
func (b ServiceBoard) StageSwitch(stage string) (Switch, bool) {
	st, ok := Find(stage)
	if !ok {
		return Switch{}, false
	}
	for _, k := range st.Kinds {
		if _, held := b.Blocks[k]; held {
			continue
		}
		if sw, ok := b.Switches[k]; ok {
			return sw, true
		}
	}
	return Switch{}, false
}

// StageBlock is the block a stage's row shows: the first of its kinds that
// is blocked, in the stage's own order, and every blocked kind.
func (b ServiceBoard) StageBlock(stage string) (Block, []string, bool) {
	st, ok := Find(stage)
	if !ok {
		return Block{}, nil, false
	}
	var first Block
	var kinds []string
	for _, k := range st.Kinds {
		if bl, ok := b.Blocks[k]; ok {
			if len(kinds) == 0 {
				first = bl
			}
			kinds = append(kinds, k)
		}
	}
	return first, kinds, len(kinds) > 0
}
