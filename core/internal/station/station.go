// Package station moves a breach through the investigation: it opens a run
// with four sessions (market, token, challenger, memo) for each open breach,
// sizes the plans in code first, holds the run for approval or for budget
// when the team's settings say so, and judges the memo the worker sends
// back: plans named must be the sized ones, every figure must cite a fact
// (one retry, then Held), and the score is computed by code. When the memo
// proposes a plan the breach stops at the station "sized"; filing it is
// the proposal path's job (ReadyToFile).
package station

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/approval"
	"github.com/mide-clp/mandate/internal/budgetsteps"
	"github.com/mide-clp/mandate/internal/journal"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/memo"
	"github.com/mide-clp/mandate/internal/messages"
	"github.com/mide-clp/mandate/internal/models"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/sizing"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/sure"
)

// DefaultMaxProposalUSD caps one proposal when the team has not set
// max_proposal_usd.
const DefaultMaxProposalUSD = 50_000.0

// StaleAfter is how long a running run may go without a heartbeat before
// the worker may claim it again (resume).
const StaleAfter = 10 * time.Minute

// Station runs the investigation steps the core owns.
type Station struct {
	Store *store.Store
	Now   func() time.Time
}

func (st *Station) now() time.Time {
	if st.Now != nil {
		return st.Now().UTC()
	}
	return time.Now().UTC()
}

// Caps are the per-role limits a new run's sessions get. The model ids are
// the worker's (its model policy file); the core keeps the caps.
func Caps() map[string]store.SessionCaps {
	out := map[string]store.SessionCaps{}
	for _, j := range models.Default() {
		out[j.Job] = store.SessionCaps{MaxTurns: j.MaxTurns, WallSeconds: j.WallSeconds, BudgetUSD: j.BudgetUSD}
	}
	return out
}

func roleCaps() []float64 {
	var out []float64
	c := Caps()
	for _, r := range store.Roles {
		out = append(out, c[r].BudgetUSD)
	}
	return out
}

func i64(v int64) *int64 { return &v }

// Tick opens a run for every open breach that has none, and lets runs that
// waited for budget go when the budget allows. It returns the runs opened.
func (st *Station) Tick(ctx context.Context) ([]int64, error) {
	bs, err := st.Store.BreachesToStart(ctx)
	if err != nil {
		return nil, err
	}
	var opened []int64
	for _, b := range bs {
		if halted, _ := st.Store.Halted(ctx, b.TeamID, "investigate"); halted {
			continue
		}
		id, err := st.Open(ctx, b)
		if errors.Is(err, store.ErrRunOpen) {
			continue // a concurrent tick opened it
		}
		if err != nil {
			return opened, fmt.Errorf("breach %d: %w", b.BreachID, err)
		}
		opened = append(opened, id)
	}
	waiting, err := st.Store.WaitingRuns(ctx, "budget")
	if err != nil {
		return opened, err
	}
	for _, r := range waiting {
		if ok, _ := st.budgetAllows(ctx, r.TeamID); ok {
			name := "it"
			if line, err := st.Store.LineByID(ctx, r.TeamID, r.LineID); err == nil {
				name = reading.Quoted(line.Metric)
			}
			if err := st.Store.SetRunStatus(ctx, r.TeamID, r.ID, "queued", ""); err != nil {
				return opened, err
			}
			_, _ = st.Store.Emit(ctx, r.TeamID, "run_changed", fmt.Sprintf("run:%d", r.ID), fmt.Sprintf("Mandate starts looking into %s: the daily AI budget allows it.", name))
		}
	}
	return opened, nil
}

func (st *Station) estimate(ctx context.Context, teamID int64) (approval.Estimate, error) {
	recent, err := st.Store.RecentRunCosts(ctx, teamID, 10)
	if err != nil {
		return approval.Estimate{}, err
	}
	return approval.Quote(recent, roleCaps()), nil
}

func (st *Station) budgetAllows(ctx context.Context, teamID int64) (bool, string) {
	var daily float64
	if _, _, err := st.Store.Setting(ctx, teamID, "daily_ai_usd", &daily); err != nil {
		return false, "The daily AI budget could not be read."
	}
	spent, err := st.Store.SpentTodayUSD(ctx, teamID)
	if err != nil {
		return false, "The AI spending so far this day could not be read."
	}
	e, err := st.estimate(ctx, teamID)
	if err != nil {
		return false, "The cost of looking into it could not be estimated."
	}
	res := budgetsteps.Reserve(spent, budgetsteps.Limits{DailyUSD: daily}, budgetsteps.Request{Call: budgetsteps.CallInvestigation,
		Trigger: budgetsteps.Wake, ProjectedUSD: e.USD})
	return res.Allowed, res.Reason
}

// Open starts the investigation of one breach: plans first, then the gate
// and the budget decide whether the run is queued or waits.
func (st *Station) Open(ctx context.Context, b store.BreachToStart) (int64, error) {
	s := st.Store
	line, err := s.LineByID(ctx, b.TeamID, b.LineID)
	if err != nil {
		return 0, err
	}
	pol, err := s.PolicyOfLine(ctx, b.TeamID, b.LineID)
	if err != nil {
		return 0, err
	}
	var in measures.Inputs
	var sizedFrom int64
	if b.CheckID != nil {
		if err := s.CheckInputs(ctx, b.TeamID, *b.CheckID, &in); err == nil {
			sizedFrom = *b.CheckID
		}
	}
	if sizedFrom == 0 {
		if sizedFrom, err = s.LatestInputs(ctx, b.TeamID, &in); err != nil && !errors.Is(err, store.ErrNotFound) {
			return 0, err
		}
	}
	e, err := st.estimate(ctx, b.TeamID)
	if err != nil {
		return 0, err
	}
	var set approval.Setting
	if _, _, err := s.Setting(ctx, b.TeamID, "approval", &set); err != nil {
		return 0, err
	}
	status, waitingFor := "queued", ""
	needs, why := approval.Needs(e, set)
	budgetOK, budgetWhy := st.budgetAllows(ctx, b.TeamID)
	switch {
	case needs:
		status, waitingFor = "waiting", "you"
	case !budgetOK:
		status, waitingFor = "waiting", "budget"
	}
	runID, err := s.CreateRun(ctx, store.NewRun{TeamID: b.TeamID, TreasuryID: b.TreasuryID, BreachID: b.BreachID, LineID: b.LineID,
		CheckID: b.CheckID, SizedFrom: sizedFrom, Status: status, WaitingFor: waitingFor, ModelPolicyVersion: 1, Caps: Caps()})
	if err != nil {
		return 0, err
	}
	var maxUSD float64
	if _, _, err := s.Setting(ctx, b.TeamID, "max_proposal_usd", &maxUSD); err != nil || maxUSD <= 0 {
		maxUSD = DefaultMaxProposalUSD
	}
	res := Size(line, pol, in, sizing.Caps{MaxUSD: maxUSD})
	var rows []store.PlanRow
	for _, p := range res.Plans {
		rows = append(rows, PlanRowOf(p))
	}
	if _, err := s.SavePlans(ctx, b.TeamID, runID, b.BreachID, rows); err != nil {
		return 0, err
	}
	ref := journal.Ref{RunID: runID, Line: line.Number, Name: reading.RuleName(line.Metric)}
	switch waitingFor {
	case "you":
		if err := s.OpenGate(ctx, b.TeamID, b.BreachID, runID, e.USD, set.USD, e.Basis); err != nil {
			return 0, err
		}
		if err := st.decide(ctx, b.TeamID, &b.BreachID, journal.WaitedForYouOf(ref, e.USD, set.USD)); err != nil {
			return 0, err
		}
		sentence := fmt.Sprintf("Looking into %s waits for you. %s", reading.Quoted(line.Metric), why)
		_, _ = s.Emit(ctx, b.TeamID, "run_changed", fmt.Sprintf("run:%d", runID), sentence)
		st.message(ctx, b.TeamID, runID, "waiting", sentence)
	case "budget":
		_, _ = s.Emit(ctx, b.TeamID, "run_changed", fmt.Sprintf("run:%d", runID), fmt.Sprintf("Looking into %s waits until the daily AI budget allows it. %s", reading.Quoted(line.Metric), budgetWhy))
	default:
		_, _ = s.Emit(ctx, b.TeamID, "run_changed", fmt.Sprintf("run:%d", runID), fmt.Sprintf("Mandate looks into %s next. %s", reading.Quoted(line.Metric), res.Sentence))
	}
	return runID, nil
}

// message writes the team's in-app message for a run's change of state
// (F31). A failed write never stops the run: the
// decision row and the event already carry the sentence.
func (st *Station) message(ctx context.Context, teamID, runID int64, state, sentence string) {
	_, _ = st.Store.FireMessage(ctx, teamID, messages.Investigation, fmt.Sprintf("run:%d", runID), state, sentence, st.now())
}

// endSentence gives a headline a closing full stop.
func endSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}

func (st *Station) decide(ctx context.Context, teamID int64, breachID *int64, e journal.Entry) error {
	d := store.DecisionIn{BreachID: breachID, Kind: string(e.Kind), Sentence: e.Sentence, Detail: e.Detail}
	if e.RunID != 0 {
		d.RunID = i64(e.RunID)
	}
	if e.ProposalID != 0 {
		d.ProposalID = i64(e.ProposalID)
	}
	return st.Store.AddDecision(ctx, teamID, d)
}

// Approve applies a decision on a run's approval gate.
func (st *Station) Approve(ctx context.Context, teamID, runID int64, approve bool, by string) error {
	s := st.Store
	run, err := s.Run(ctx, teamID, runID)
	if err != nil {
		return err
	}
	g, err := s.Gate(ctx, teamID, runID)
	if err != nil {
		return err
	}
	if g == nil || run.Status != "waiting" {
		return approval.ErrNotOpen
	}
	d := approval.Skip
	if approve {
		d = approval.Approve
	}
	e := approval.Estimate{USD: g.EstimateUSD}
	out, err := approval.Decide(d, g.Status, e, by, st.now())
	if err != nil {
		return err
	}
	if err := s.DecideGate(ctx, teamID, g.ID, out.Status, by); err != nil {
		return err
	}
	line, _ := s.LineByID(ctx, teamID, run.LineID)
	ref := journal.Ref{RunID: runID, Line: line.Number, Name: reading.RuleName(line.Metric)}
	sentence := out.Sentence
	if approve {
		if err := s.SetRunStatus(ctx, teamID, runID, "queued", ""); err != nil {
			return err
		}
		e := journal.ApprovedSpendOf(ref, g.EstimateUSD, by)
		sentence = e.Sentence
		_ = st.decide(ctx, teamID, run.BreachID, e)
	} else {
		if err := s.SetRunStatus(ctx, teamID, runID, "done", ""); err != nil {
			return err
		}
		if run.BreachID != nil {
			_ = s.SetBreachStation(ctx, teamID, *run.BreachID, "breached", "done", "skipped")
		}
		e := journal.SkippedOf(ref, by)
		sentence = e.Sentence
		_ = st.decide(ctx, teamID, run.BreachID, e)
	}
	_, _ = s.Emit(ctx, teamID, "run_changed", fmt.Sprintf("run:%d", runID), sentence)
	return nil
}

// Size computes the plans for a breached clause from a check's measure
// inputs: sell the largest holding that is not a stablecoin into the
// first stablecoin the policy names, through that token's deepest pool.
func Size(line store.Line, pol store.Policy, in measures.Inputs, caps sizing.Caps) sizing.Result {
	stable := map[string]bool{}
	for _, m := range pol.StableMints {
		stable[m] = true
	}
	var total, stables float64
	var sell, buy *measures.Holding
	for i := range in.Holdings {
		h := &in.Holdings[i]
		if h.ValueUSD == nil {
			continue
		}
		total += *h.ValueUSD
		if stable[h.Mint] {
			stables += *h.ValueUSD
			if buy == nil {
				buy = h
			}
			continue
		}
		if sell == nil || *h.ValueUSD > *sell.ValueUSD {
			sell = h
		}
	}
	if subject := pickSubject(line, in); subject != nil {
		sell = subject
	}
	asset := func(h *measures.Holding) sizing.Asset {
		if h == nil {
			return sizing.Asset{}
		}
		a := sizing.Asset{Mint: h.Mint, Symbol: h.Symbol, FactIDs: h.FactIDs}
		if h.PriceUSD != nil {
			a.PriceUSD = *h.PriceUSD
		}
		if h.ValueUSD != nil {
			a.ValueUSD = *h.ValueUSD
		}
		return a
	}
	var pool sizing.Pool
	if sell != nil {
		var best *measures.Pool
		for i := range in.Pools {
			p := &in.Pools[i]
			if p.Mint == sell.Mint && (best == nil || p.ReserveUSD > best.ReserveUSD) {
				best = p
			}
		}
		if best != nil {
			pool = sizing.Pool{Address: best.Address, DepthUSD: best.ReserveUSD, Volume24hUSD: best.Volume24hUSD, FeeRate: 0.0025, FactIDs: best.FactIDs}
		}
	}
	burn := 0.0
	if in.MonthlyBurnUSD != nil {
		burn = *in.MonthlyBurnUSD
	}
	return sizing.Size(sizing.Input{Metric: line.Metric, Op: line.Op, Threshold: line.Threshold, Sell: asset(sell), Buy: asset(buy),
		TotalUSD: total, StableUSD: stables, MonthlyBurnUSD: burn, Pool: pool, Caps: caps})
}

// pickSubject is the holding a per-token clause names (params.mint).
func pickSubject(line store.Line, in measures.Inputs) *measures.Holding {
	m, _ := line.Params["mint"].(string)
	if m == "" {
		return nil
	}
	for i := range in.Holdings {
		if in.Holdings[i].Mint == m {
			return &in.Holdings[i]
		}
	}
	return nil
}

// PlanRowOf turns a sized plan into its stored row.
func PlanRowOf(p sizing.Plan) store.PlanRow {
	r := store.PlanRow{Label: p.Label, Kind: p.Kind, SellMint: p.SellMint, SellSymbol: p.SellSymbol, BuyMint: p.BuyMint, BuySymbol: p.BuySymbol,
		SellAmount: p.SellAmount, SellUSD: p.SellUSD, ExpectedOut: p.ExpectedOut, ExpectedOutUSD: p.ExpectedOutUSD, Pool: p.Pool,
		PoolShare: p.PoolShare, VolumeShare: p.VolumeShare, PriceImpactPct: p.PriceImpactPct, Step: p.Step, Steps: p.Steps,
		RestoresLine: p.RestoresLine, ReadingAfter: p.ReadingAfter, WithinCaps: p.WithinCaps, FactIDs: p.FactIDs, Sentence: p.Sentence}
	if p.RefusedReason != "" {
		rr := p.RefusedReason
		r.RefusedReason = &rr
	}
	return r
}

// MemoIn is the memo the worker sends.
type MemoIn struct {
	Decision        string           `json:"decision"`
	Headline        string           `json:"headline"`
	Paragraphs      []memo.Paragraph `json:"paragraphs"`
	PlanID          *int64           `json:"plan_id"`
	CouldNotSupport []string         `json:"could_not_support"`
	Gaps            []string         `json:"gaps"`
}

// MemoOut is the core's answer to a memo.
type MemoOut struct {
	OK          bool             `json:"ok"`
	Retry       bool             `json:"retry,omitempty"`
	Status      string           `json:"status"`
	NumberCheck memo.Check       `json:"number_check"`
	Unsourced   []memo.Unsourced `json:"unsourced,omitempty"`
	Problems    []string         `json:"problems,omitempty"`
	Score       *sure.Result     `json:"score,omitempty"`
}

// ErrNotRunning is a memo for a run that is not running.
var ErrNotRunning = errors.New("this investigation is not running")

// Memo judges one memo for a run.
func (st *Station) Memo(ctx context.Context, teamID, runID int64, m MemoIn) (MemoOut, error) {
	s := st.Store
	run, err := s.Run(ctx, teamID, runID)
	if err != nil {
		return MemoOut{}, err
	}
	if run.Status != "running" {
		return MemoOut{}, ErrNotRunning
	}
	if m.Paragraphs == nil {
		m.Paragraphs = []memo.Paragraph{}
	}
	plans, err := s.Plans(ctx, teamID, runID)
	if err != nil {
		return MemoOut{}, err
	}
	var refs []memo.PlanRef
	for _, p := range plans {
		refs = append(refs, memo.PlanRef{ID: p.ID, WithinCaps: p.WithinCaps})
	}
	probs := memo.Validate(memo.Memo{Decision: m.Decision, Headline: m.Headline, Paragraphs: m.Paragraphs, PlanID: m.PlanID}, refs)

	allowed, err := s.RunFactIDs(ctx, teamID, runID)
	if err != nil {
		return MemoOut{}, err
	}
	var ids []int64
	for id := range allowed {
		ids = append(ids, id)
	}
	frs, err := s.FactRefs(ctx, teamID, ids)
	if err != nil {
		return MemoOut{}, err
	}
	facts := map[int64]memo.Fact{}
	for id, f := range frs {
		facts[id] = memo.Fact{Value: f.Value, Unit: f.Unit, Display: f.Display}
	}
	line, err := s.LineByID(ctx, teamID, run.LineID)
	if err != nil {
		return MemoOut{}, err
	}
	known := Known(line, plans)
	nc := memo.CheckNumbers(m.Paragraphs, facts, known)
	if nc.Unsourced == nil {
		nc.Unsourced = []memo.Unsourced{}
	}
	ref := journal.Ref{RunID: runID, Line: line.Number, Name: reading.RuleName(line.Metric)}
	if len(probs) > 0 || !nc.OK {
		if run.MemoAttempts == 0 {
			if err := s.SaveMemo(ctx, teamID, runID, store.MemoResult{Status: "running", Memo: m, NumberCheck: nc}); err != nil {
				return MemoOut{}, err
			}
			return MemoOut{OK: false, Retry: true, Status: "running", NumberCheck: nc, Unsourced: nc.Unsourced, Problems: probs}, nil
		}
		why := strings.Join(probs, " ")
		if err := s.SaveMemo(ctx, teamID, runID, store.MemoResult{Status: "held", Decision: m.Decision, Memo: m, NumberCheck: nc, Error: why}); err != nil {
			return MemoOut{}, err
		}
		if run.BreachID != nil {
			_ = s.SetBreachStation(ctx, teamID, *run.BreachID, "breached", "done", "held")
		}
		var texts []string
		for _, u := range nc.Unsourced {
			texts = append(texts, u.Text)
		}
		texts = append(texts, probs...)
		_ = st.decide(ctx, teamID, run.BreachID, journal.HeldOf(ref, texts))
		sentence := fmt.Sprintf("The agent stopped looking into %s: twice its note used numbers it could not trace to a source. Nothing was proposed.", reading.Quoted(line.Metric))
		_, _ = s.Emit(ctx, teamID, "run_changed", fmt.Sprintf("run:%d", runID), sentence)
		st.message(ctx, teamID, runID, "held", sentence)
		return MemoOut{OK: false, Status: "held", NumberCheck: nc, Unsourced: nc.Unsourced, Problems: probs}, nil
	}

	score, err := st.score(ctx, teamID, runID)
	if err != nil {
		return MemoOut{}, err
	}
	var chosen *int64
	if m.Decision == memo.Propose {
		chosen = m.PlanID
	}
	if err := s.SaveMemo(ctx, teamID, runID, store.MemoResult{Status: "done", Decision: m.Decision, Memo: m, NumberCheck: nc, Score: score, ChosenPlanID: chosen}); err != nil {
		return MemoOut{}, err
	}
	if err := s.CreateGrades(ctx, teamID, runID, st.now()); err != nil { // F29: graded 7 and 30 days on
		return MemoOut{}, err
	}
	run, _ = s.Run(ctx, teamID, runID)
	_ = st.decide(ctx, teamID, run.BreachID, journal.InvestigatedOf(ref, run.CostUSD, m.Decision))
	if run.BreachID != nil {
		switch m.Decision {
		case memo.Propose:
			_ = s.SetBreachStation(ctx, teamID, *run.BreachID, "sized", "", "")
			_, _ = s.Emit(ctx, teamID, "station_changed", fmt.Sprintf("run:%d", runID), fmt.Sprintf("The agent chose a fix for %s. Mandate runs the safety checks before proposing it.", reading.Quoted(line.Metric)))
			st.message(ctx, teamID, runID, "proposed", fmt.Sprintf("The agent looked into %s and chose a fix: %s Mandate runs the safety checks before proposing it.", reading.Quoted(line.Metric), endSentence(m.Headline)))
		case memo.Decline:
			_ = s.SetBreachStation(ctx, teamID, *run.BreachID, "investigated", "done", "declined")
			_ = st.decide(ctx, teamID, run.BreachID, journal.DeclinedOf(ref, m.Headline))
			sentence := fmt.Sprintf("The agent looked into %s and decided to propose nothing: %s", reading.Quoted(line.Metric), endSentence(m.Headline))
			_, _ = s.Emit(ctx, teamID, "run_changed", fmt.Sprintf("run:%d", runID), sentence)
			st.message(ctx, teamID, runID, "declined", sentence)
		case memo.Escalate:
			_ = s.SetBreachStation(ctx, teamID, *run.BreachID, "investigated", "done", "escalated")
			_ = st.decide(ctx, teamID, run.BreachID, journal.EscalatedOf(ref, m.Headline))
			sentence := fmt.Sprintf("The agent looked into %s and asks the signers to decide, without a fix: %s", reading.Quoted(line.Metric), endSentence(m.Headline))
			_, _ = s.Emit(ctx, teamID, "run_changed", fmt.Sprintf("run:%d", runID), sentence)
			st.message(ctx, teamID, runID, "escalated", sentence)
		}
	}
	return MemoOut{OK: true, Status: "done", NumberCheck: nc, Score: &score}, nil
}

// Known are the numbers a memo may quote without a fact: the clause's
// limit and the figures code computed for the plans.
func Known(line store.Line, plans []store.PlanRow) []memo.Known {
	k := []memo.Known{{Value: line.Threshold, Unit: line.Unit}, {Value: float64(line.ConsecutiveChecks), Unit: "count"},
		{Value: sizing.DefaultMaxPoolShare, Unit: "share"}, {Value: sizing.DefaultMaxVolumeShare, Unit: "share"}}
	for _, p := range plans {
		k = append(k, memo.Known{Value: p.SellAmount, Unit: "tokens"}, memo.Known{Value: p.SellUSD, Unit: "usd"},
			memo.Known{Value: p.ExpectedOut, Unit: "tokens"}, memo.Known{Value: p.ExpectedOutUSD, Unit: "usd"},
			memo.Known{Value: p.PoolShare, Unit: "share"}, memo.Known{Value: p.VolumeShare, Unit: "share"},
			memo.Known{Value: p.PriceImpactPct / 100, Unit: "share"}, memo.Known{Value: float64(p.Steps), Unit: "count"})
		if p.ReadingAfter != nil {
			k = append(k, memo.Known{Value: *p.ReadingAfter, Unit: line.Unit})
		}
	}
	return k
}

func (st *Station) score(ctx context.Context, teamID, runID int64) (sure.Result, error) {
	cs, err := st.Store.Claims(ctx, teamID, runID)
	if err != nil {
		return sure.Result{}, err
	}
	as, err := st.Store.Attacks(ctx, teamID, runID)
	if err != nil {
		return sure.Result{}, err
	}
	verdict := map[int64]string{}
	for _, a := range as {
		// the strongest verdict on a claim counts
		if a.Verdict == "refuted" || verdict[a.ClaimID] == "" || (a.Verdict == "weakened" && verdict[a.ClaimID] == "unverifiable") {
			verdict[a.ClaimID] = a.Verdict
		}
	}
	var in []sure.Claim
	for _, c := range cs {
		in = append(in, sure.Claim{Kind: c.Kind, Supports: c.Supports, Kept: c.Status == "kept", Verdict: verdict[c.ID]})
	}
	return sure.Score(in), nil
}

// ReadyPlan is a plan a finished investigation chose, waiting to be checked
// and filed.
type ReadyPlan struct {
	TeamID   int64
	BreachID int64
	RunID    int64
	LineID   int64
	Plan     store.PlanRow
}

// ReadyToFile lists the plans whose investigation finished with "propose"
// and whose breach waits at the station "sized" with no proposal yet.
// teamID 0 lists every team's. The proposal path moves the breach on
// (station guarded, proposed) once it takes one.
func ReadyToFile(ctx context.Context, s *store.Store, teamID int64) ([]ReadyPlan, error) {
	rows, err := s.Pool.Query(ctx, `select r.team_id, r.breach_id, r.id, r.policy_line_id, r.chosen_plan_id
		from mandate.run r join mandate.breach b on b.id = r.breach_id and b.team_id = r.team_id
		where r.status = 'done' and r.decision = 'propose' and r.chosen_plan_id is not null
		and b.station = 'sized' and b.closed_at is null and ($1 = 0 or r.team_id = $1)
		and not exists (select 1 from mandate.proposal p where p.breach_id = b.id and p.team_id = r.team_id)
		order by r.finished_at, r.id`, teamID)
	if err != nil {
		return nil, err
	}
	type row struct{ team, breach, run, line, plan int64 }
	var rs []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.team, &x.breach, &x.run, &x.line, &x.plan); err != nil {
			rows.Close()
			return nil, err
		}
		rs = append(rs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []ReadyPlan{}
	for _, x := range rs {
		p, err := s.Plan(ctx, x.team, x.plan)
		if err != nil {
			return nil, err
		}
		out = append(out, ReadyPlan{TeamID: x.team, BreachID: x.breach, RunID: x.run, LineID: x.line, Plan: p})
	}
	return out, nil
}

// Signature is the run's signature-block sentence. The rule is named by its
// name, never by its number or the run's id.
func Signature(r store.RunRow, line store.Line) string {
	name := reading.Quoted(line.Metric)
	switch r.Status {
	case "queued":
		return "Next: Mandate looks into this problem. You do nothing yet."
	case "waiting":
		switch derefS(r.WaitingFor) {
		case "you":
			return fmt.Sprintf("Looking into %s waits for you to approve its cost.", name)
		case "budget":
			return fmt.Sprintf("Looking into %s waits until the daily AI budget allows it.", name)
		}
		return fmt.Sprintf("Looking into %s is waiting.", name)
	case "running":
		return fmt.Sprintf("Mandate is looking into %s. It checks the price, how easily the token can be sold and who holds it. No fix yet.", name)
	case "held":
		return fmt.Sprintf("The agent stopped looking into %s: twice its note used numbers it could not trace to a source. Nothing was proposed.", name)
	case "failed":
		return fmt.Sprintf("Looking into %s failed: %s", name, derefS(r.Error))
	}
	switch derefS(r.Decision) {
	case memo.Propose:
		return fmt.Sprintf("The agent looked into %s and chose a fix, at an AI cost of %s.", name, reading.Cost(r.CostUSD))
	case memo.Decline:
		return fmt.Sprintf("The agent looked into %s and decided to propose nothing, at an AI cost of %s. Nothing was proposed or signed.", name, reading.Cost(r.CostUSD))
	case memo.Escalate:
		return fmt.Sprintf("The agent looked into %s and asks the signers to decide, without a fix.", name)
	}
	return fmt.Sprintf("The agent finished looking into %s.", name)
}

func derefS(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
