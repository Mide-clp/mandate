// Package check runs one policy check for one team: read the multisig and
// its vault from Solana, price every holding from two CoinGecko sources,
// store every number as a fact, value the vault, compute each clause's
// measure, apply the monitor's three rules and open a breach for a clause
// marked "act" that breached (F2, F3, F4, F22, F37). No AI runs here.
package check

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/messages"
	"github.com/mide-clp/mandate/internal/monitor"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/safety"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/valuation"
)

// WSOL is the wrapped SOL mint CoinGecko prices native SOL under.
const WSOL = "So11111111111111111111111111111111111111112"

// DefaultStables are the stablecoins assumed before a team names its own
// (USDC and USDT on Solana).
var DefaultStables = []string{"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"}

// HistoryDays is how much daily price history a check reads (30-day change).
const HistoryDays = 30

// Runner runs checks.
type Runner struct {
	Store *store.Store
	Chain chainread.Reader
	CG    *cg.Client
	// AgentFor returns the team's agent public key ("" when none yet).
	AgentFor func(ctx context.Context, teamID int64) string
	// Window is the monitor's counting window (the check interval).
	Window    time.Duration
	Tolerance float64
	// BreachBudgetUSD is the AI budget an investigation starts with.
	BreachBudgetUSD float64
	Now             func() time.Time
}

// Outcome is what one check did.
type Outcome struct {
	CheckID  int64           `json:"check_id"`
	Status   string          `json:"status"`
	Reason   string          `json:"reason,omitempty"`
	TotalUSD *float64        `json:"total_usd"`
	Lines    []LineOutcome   `json:"lines"`
	Breaches []int64         `json:"breaches"`
	Vault    valuation.Vault `json:"-"`
}

// LineOutcome is one clause's reading.
type LineOutcome struct {
	Number   int      `json:"number"`
	Metric   string   `json:"metric"`
	State    string   `json:"state"`
	Value    *float64 `json:"value"`
	Sentence string   `json:"sentence"`
	// TripCount and Needed: how many checks in a row it has been outside
	// its limit, of how many it takes to be broken.
	TripCount int `json:"trip_count"`
	Needed    int `json:"needed"`
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

// Run runs one check for team. trigger is scheduled, manual, boot,
// post_execution or price_move.
func (r *Runner) Run(ctx context.Context, team store.Team, trigger string) (Outcome, error) {
	s := r.Store
	tr, err := s.EnsureTreasury(ctx, team)
	if err != nil {
		return Outcome{}, err
	}
	pol, perr := s.ActivePolicy(ctx, team.ID)
	var polID *int64
	if perr == nil {
		polID = &pol.ID
	} else if !errors.Is(perr, store.ErrNotFound) {
		return Outcome{}, perr
	}
	if halted, why := s.Halted(ctx, team.ID, "watch"); halted {
		status := "skipped_paused"
		if strings.Contains(why, "stopped") {
			status = "skipped_killed"
		}
		id, err := s.StartCheck(ctx, team.ID, tr.ID, polID, trigger, status, r.now())
		return Outcome{CheckID: id, Status: status, Reason: why}, err
	}
	checkID, err := s.StartCheck(ctx, team.ID, tr.ID, polID, trigger, "running", r.now())
	if err != nil {
		return Outcome{}, err
	}
	out, err := r.run(ctx, team, tr, pol, perr == nil, checkID)
	out.CheckID = checkID
	if err != nil {
		out.Status = "failed"
		_ = s.FinishCheck(ctx, checkID, "failed", nil, err.Error(), r.now())
		_, _ = s.EmitAt(ctx, team.ID, "check_failed", fmt.Sprintf("check:%d", checkID), "The check could not finish: "+err.Error(), r.now())
		return out, err
	}
	return out, nil
}

func (r *Runner) run(ctx context.Context, team store.Team, tr store.Treasury, pol store.Policy, hasPolicy bool, checkID int64) (Outcome, error) {
	s := r.Store
	sc := store.Scope{TeamID: team.ID, CheckID: checkID}
	now := r.now()
	recorded := r.Chain.Recorded()
	saveRaw := func(rs []chainread.Raw) string {
		var last string
		for _, x := range rs {
			if err := s.SaveRaw(ctx, "solana_rpc", "solana:"+x.Method, x.Method, x.Hash, x.Body, x.At, recorded); err == nil {
				last = x.Hash
			}
		}
		return last
	}

	// 1. The multisig (F2): members, threshold, the agent's row.
	agent := ""
	if r.AgentFor != nil {
		agent = r.AgentFor(ctx, team.ID)
	}
	t, err := r.Chain.Treasury(ctx, team.Multisig, uint8(team.VaultIndex), agent)
	if err != nil {
		return Outcome{}, fmt.Errorf("could not read the multisig: %w", err)
	}
	saveRaw(t.Raw)
	members := map[string][]string{}
	for _, m := range t.Members {
		members[m.Address] = m.Permissions
	}
	if err := s.UpdateTreasury(ctx, team.ID, store.TreasuryRead{Vault: t.Vault, Threshold: t.Threshold, Members: t.Members,
		AgentMember: t.AgentMember, AgentPermissions: t.AgentPermissions, Status: t.Status, ReadAt: now}); err != nil {
		return Outcome{}, err
	}
	if t.Status == "ok" || t.Status == "agent_not_member" {
		if err := s.SetMembers(ctx, team.ID, members); err != nil {
			return Outcome{}, err
		}
	}
	if t.Status == "not_found" {
		return Outcome{}, errors.New("your Squads was not found on Solana")
	}

	// 2. The vault's balances.
	bals, err := r.Chain.Balances(ctx, t.Vault)
	if err != nil {
		return Outcome{}, fmt.Errorf("could not read the vault's balances: %w", err)
	}
	balHash := saveRaw(bals.Raw)
	stables := pol.StableMints
	if !hasPolicy {
		stables = DefaultStables
	}
	g := Gather{Store: s, CG: r.CG, Chain: r.Chain, Tolerance: r.Tolerance, Safety: true, History: true}
	pr, err := g.Price(ctx, sc, bals, balHash, stables, t.Vault, now)
	if err != nil {
		return Outcome{}, err
	}
	v := pr.Vault
	status := "ok"
	if pr.Partial {
		status = "partial"
	}
	snapID, err := s.SaveSnapshot(ctx, team.ID, tr.ID, bals.Slot, now, v.TotalUSD, pr.TotalFact, v.TotalNote, status, pr.Holdings)
	if err != nil {
		return Outcome{}, err
	}

	// 5. What the measures need beyond holdings: safety, pools, history.
	in := measures.Inputs{Holdings: pr.Measures, StableMints: stables, Now: now, History: map[string][]measures.PricePoint{}, Safety: pr.Safety}
	if hasPolicy && pol.MonthlyBurnUSD > 0 {
		b := pol.MonthlyBurnUSD
		in.MonthlyBurnUSD = &b
		id, err := s.AddDerived(ctx, sc, store.Derived{Name: "monthly_burn_usd", Label: "Monthly spending (set by your team)", Subject: "policy",
			SubjectLabel: "Your rules", Unit: "usd", Value: &b, Source: "declared", Formula: "set by your team", At: now})
		if err != nil {
			return Outcome{}, err
		}
		in.BurnFactID = id
	}
	g.Markets(ctx, sc, pr, &in)

	if err := s.SaveCheckInputs(ctx, checkID, in); err != nil {
		return Outcome{}, err
	}
	if !hasPolicy {
		if err := s.FinishCheck(ctx, checkID, "done", &snapID, "", r.now()); err != nil {
			return Outcome{}, err
		}
		_, _ = s.EmitAt(ctx, team.ID, "check_done", fmt.Sprintf("check:%d", checkID), "Read the treasury. There are no rules yet.", now)
		return Outcome{Status: "done", Reason: "There are no rules yet, so only the treasury was read.", TotalUSD: v.TotalUSD, Vault: v}, nil
	}

	// 6. Each clause: measure, monitor, reading, breach.
	out := Outcome{Status: "done", TotalUSD: v.TotalUSD, Vault: v, Breaches: []int64{}}
	window := r.Window
	if window <= 0 {
		window = time.Hour
	}
	for _, l := range pol.Lines {
		res := measures.Compute(l.Metric, measures.Params(l.Params), in)
		ids := res.FactIDs
		if res.Value != nil {
			id, err := s.AddDerived(ctx, sc, store.Derived{Name: l.Metric, Label: metricLabel(l.Metric), Subject: res.Subject, SubjectLabel: res.Subject,
				Unit: res.Unit, Value: res.Value, Formula: res.Formula, Worked: res.Worked, Parents: res.FactIDs, At: now})
			if err != nil {
				return out, err
			}
			ids = append([]int64{id}, ids...)
		}
		prev := monitor.State{State: l.State, TripCount: l.TripCount, FirstTripAt: l.FirstTripAt, LastCountedAt: l.LastCountedAt}
		ev := monitor.Evaluate(monitor.Rule{Metric: l.Metric, Op: l.Op, Threshold: l.Threshold, Unit: l.Unit, Required: l.ConsecutiveChecks, MinHours: l.MinHours},
			prev, monitor.Observation{Value: res.Value, Reason: res.Reason, Subject: res.Subject, FactIDs: ids}, now, window)
		var evs []store.LineEvent
		for _, e := range ev.Events {
			evs = append(evs, store.LineEvent{Kind: e.Kind, Detail: e.Detail})
		}
		if _, err := s.SaveReading(ctx, team.ID, checkID, store.LineUpdate{LineID: l.ID, State: ev.State.State, TripCount: ev.State.TripCount,
			FirstTripAt: ev.State.FirstTripAt, LastCountedAt: ev.State.LastCountedAt, Value: res.Value, Unit: res.Unit, Reason: ev.Reason,
			Compared: ev.Compared, Counted: ev.Counted, FactIDs: ids, Sentence: ev.Sentence, Events: evs, At: now}); err != nil {
			return out, err
		}
		out.Lines = append(out.Lines, LineOutcome{Number: l.Number, Metric: l.Metric, State: ev.State.State, Value: res.Value, Sentence: ev.Sentence,
			TripCount: ev.State.TripCount, Needed: max(l.ConsecutiveChecks, 1)})
		// F31: every reading is observed; only a change to breached writes a
		// message, so a clause that stays breached sends one.
		if _, err := s.FireMessage(ctx, team.ID, messages.ClauseState, lineRef(l), ev.State.State,
			fmt.Sprintf("%s: %s", capFirst(reading.Quoted(l.Metric)), ev.Sentence), now); err != nil {
			return out, err
		}
		for _, e := range ev.Events {
			_, _ = s.EmitAt(ctx, team.ID, "line_"+e.Kind, fmt.Sprintf("line:%d", l.ID), ev.Sentence, now)
		}
		if ev.State.State == monitor.Holding && l.State != monitor.Holding {
			if id, err := s.CloseRecovered(ctx, team.ID, l.ID, now); err != nil {
				return out, err
			} else if id != 0 {
				_, _ = s.EmitAt(ctx, team.ID, "breach_closed", fmt.Sprintf("breach:%d", id),
					fmt.Sprintf("%s is back within its limit, so the problem is closed.", capFirst(reading.Quoted(l.Metric))), now)
			}
		}
		if ev.State.State == monitor.Breached && l.Severity == "act" {
			id, isNew, err := s.OpenBreach(ctx, team.ID, tr.ID, l.ID, checkID, r.BreachBudgetUSD)
			if err != nil {
				return out, err
			}
			if isNew {
				out.Breaches = append(out.Breaches, id)
				_, _ = s.EmitAt(ctx, team.ID, "breach_opened", fmt.Sprintf("breach:%d", id),
					brokenSentence(l), now)
			}
		}
	}
	if err := s.FinishCheck(ctx, checkID, "done", &snapID, "", r.now()); err != nil {
		return out, err
	}
	_, _ = s.EmitAt(ctx, team.ID, "check_done", fmt.Sprintf("check:%d", checkID), summary(out.Lines), now)
	return out, nil
}

// lineRef names a clause for messages: its stable line id, so a new policy
// version does not make a lasting breach send again.
func lineRef(l store.Line) string {
	if l.LineID != "" {
		return "line:" + l.LineID
	}
	return fmt.Sprintf("line:%d", l.ID)
}

func metricLabel(k string) string {
	if m, ok := measures.Find(k); ok {
		return m.Label
	}
	return k
}

// summary is the check's line on the timeline: "Checked your 5 rules. All
// are within their limits." / "Checked your 5 rules: 4 are within their
// limits, 1 is outside its limit (check 1 of 3)."
func summary(ls []LineOutcome) string {
	if len(ls) == 0 {
		return "Read the treasury. There are no rules yet."
	}
	count := map[string]int{}
	var trip LineOutcome
	for _, l := range ls {
		count[l.State]++
		if l.State == monitor.Tripping {
			trip = l
		}
	}
	if count[monitor.Holding] == len(ls) {
		if len(ls) == 1 {
			return "Checked your rule. It is within its limit."
		}
		return fmt.Sprintf("Checked your %d rules. All are within their limits.", len(ls))
	}
	var parts []string
	if n := count[monitor.Holding]; n == 1 {
		parts = append(parts, "1 is within its limit")
	} else if n > 1 {
		parts = append(parts, fmt.Sprintf("%d are within their limits", n))
	}
	if n := count[monitor.Tripping]; n == 1 {
		p := "1 is outside its limit"
		if trip.Needed > 1 && trip.TripCount > 0 {
			p += fmt.Sprintf(" (check %d of %d)", trip.TripCount, trip.Needed)
		}
		parts = append(parts, p)
	} else if n > 1 {
		parts = append(parts, fmt.Sprintf("%d are outside their limits", n))
	}
	if n := count[monitor.Breached]; n == 1 {
		parts = append(parts, "1 is broken")
	} else if n > 1 {
		parts = append(parts, fmt.Sprintf("%d are broken", n))
	}
	if n := count[monitor.Unevaluable]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d could not be checked", n))
	}
	if len(ls) == 1 {
		return "Checked your rule: " + strings.Join(parts, ", ") + "."
	}
	return fmt.Sprintf("Checked your %d rules: ", len(ls)) + strings.Join(parts, ", ") + "."
}

func money(p *float64) string {
	if p == nil {
		return "no price"
	}
	return reading.Display(*p, "usd")
}

func short(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

func strp(s string) *string { return &s }

// safetyView is the Vault page's safety block for one holding.
func safetyView(r safety.Result) map[string]any {
	return map[string]any{"mint_authority": r.MintAuthority, "freeze_authority": r.FreezeAuthority,
		"top10_share": r.Top10Share, "level": r.Level, "sentence": r.Sentence, "fact_ids": r.FactIDs}
}

// capFirst capitalises a sentence's first letter ("this rule" opens a
// sentence as "This rule").
func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// brokenSentence is the timeline's line when a rule breaks: ""No token too
// big" is broken: outside its 40% limit on 3 checks in a row."
func brokenSentence(l store.Line) string {
	name := capFirst(reading.Quoted(l.Metric))
	n := max(l.ConsecutiveChecks, 1)
	unit := l.Unit
	if unit == "" {
		unit = reading.MetricUnit(l.Metric, "")
	}
	limit := reading.Value(l.Threshold, unit)
	noun := "limit"
	if reading.Floor(l.Op) {
		noun = "minimum"
	}
	var where string
	switch {
	case l.Metric == "authority_live" && l.Threshold == 0:
		where = "outside its limit of none allowed"
	case unit == "share" || unit == "percent" || unit == "usd":
		where = fmt.Sprintf("outside its %s %s", limit, noun)
	default:
		where = fmt.Sprintf("outside its %s of %s", noun, limit)
	}
	if n == 1 {
		return fmt.Sprintf("%s is broken: %s.", name, where)
	}
	return fmt.Sprintf("%s is broken: %s on %d checks in a row.", name, where, n)
}
