package standing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mide-clp/mandate/internal/calibration"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/practice"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/sizing"
	"github.com/mide-clp/mandate/internal/store"
)

// HistoryDays is how much daily price history the cases are found in.
const HistoryDays = 365

// CaseCaps are the sizing caps a practice plan is sized under.
var CaseCaps = sizing.Caps{MaxPoolShare: 0.02, MaxVolumeShare: 0.10, MaxUSD: 250_000, MinUSD: 100}

// FeeRate is the pool fee a practice plan assumes.
const FeeRate = 0.003

// BuildCases finds past moments in a year of daily prices where the team's
// clauses on the measures Mandate can test on past days would have broken, and stores a case
// for each (nothing dated after the moment in its input). It returns how
// many cases the team now has.
func (s *Service) BuildCases(ctx context.Context, team store.Team) (int, error) {
	var in measures.Inputs
	checkID, err := s.Store.LatestInputs(ctx, team.ID, &in)
	if errors.Is(err, store.ErrNotFound) {
		return 0, ErrNoVault
	}
	if err != nil {
		return 0, err
	}
	sc := store.Scope{TeamID: team.ID, CheckID: checkID}
	stable := map[string]bool{}
	for _, m := range in.StableMints {
		stable[m] = true
	}
	var lines []practice.Line
	if p, err := s.Store.ActivePolicy(ctx, team.ID); err == nil {
		for _, l := range p.Lines {
			for _, m := range practice.Metrics {
				if l.Metric == m {
					lines = append(lines, practice.Line{Metric: l.Metric, Op: l.Op, Threshold: l.Threshold, Unit: l.Unit, Sentence: l.Sentence})
				}
			}
		}
	}
	if len(lines) == 0 {
		for _, m := range practice.Metrics {
			if x, ok := reading.Lookup(m); ok {
				lines = append(lines, practice.Line{Metric: m, Op: x.DefaultOp, Threshold: x.DefaultThreshold, Unit: x.Unit})
			}
		}
	}
	var mints []string
	for _, h := range in.Holdings {
		mints = append(mints, h.Mint)
	}
	sort.Strings(mints)
	meta, err := s.CG.TokensMulti(ctx, mints)
	if err != nil {
		return 0, fmt.Errorf("could not read token names from CoinGecko: %w", err)
	}
	var tokens []practice.Token
	stableMint := ""
	bestStable := -1.0
	for _, h := range in.Holdings {
		t := practice.Token{Mint: h.Mint, Symbol: h.Symbol, Amount: h.Amount, Stable: stable[h.Mint], FeeRate: FeeRate}
		if h.PriceUSD != nil {
			t.PriceUSD = *h.PriceUSD
		}
		if p := largestPool(in, h.Mint); p != nil {
			t.PoolAddress, t.PoolDepthUSD, t.Volume24hUSD = p.Address, p.ReserveUSD, p.Volume24hUSD
		}
		if t.Stable {
			if h.ValueUSD != nil && *h.ValueUSD > bestStable {
				bestStable, stableMint = *h.ValueUSD, h.Mint
			}
		} else if id := meta[h.Mint].CoinID; id != "" {
			pts, err := s.CG.MarketChart(ctx, id, h.Mint, h.Symbol, HistoryDays)
			if err != nil {
				return 0, fmt.Errorf("could not read %s's price history: %w", h.Symbol, err)
			}
			for _, pt := range pts {
				if pt.Price.Value == nil {
					continue
				}
				fid, err := s.Store.AddDraft(ctx, sc, pt.Price)
				if err != nil {
					return 0, err
				}
				t.History = append(t.History, practice.Point{At: pt.At, PriceUSD: *pt.Price.Value, FactID: fid})
			}
		}
		tokens = append(tokens, t)
	}
	if stableMint == "" {
		return 0, errors.New("the treasury holds no stablecoin, so there is nothing to practise on")
	}
	cases := practice.Build(practice.Inputs{Tokens: tokens, Lines: lines, StableMint: stableMint, Caps: CaseCaps, Now: in.Now})
	for _, c := range cases {
		lb, _ := json.Marshal(c.Input.Line)
		ib, _ := json.Marshal(c.Input)
		ob, _ := json.Marshal(c.Outcomes)
		sb, _ := json.Marshal(c.Score)
		var ids []int64
		for _, f := range c.Input.Facts {
			if f.ID != 0 {
				ids = append(ids, f.ID)
			}
		}
		if _, err := s.Store.PutCase(ctx, team.ID, store.CaseRow{Mint: c.Input.Mint, Symbol: c.Input.Symbol, Title: c.Input.Title, Moment: c.Input.Moment,
			Line: lb, FactIDs: ids, Input: ib, Outcomes: ob, Score: sb, Limits: c.Input.Limits, HiddenAfterDays: c.Input.HiddenAfterDays}); err != nil {
			return 0, err
		}
	}
	all, err := s.Store.Cases(ctx, team.ID)
	return len(all), err
}

// StartCaseRun asks the agent to answer every case (building them first
// when there are none). It needs the AI key.
func (s *Service) StartCaseRun(ctx context.Context, team store.Team) (int64, error) {
	if !s.aiOn() {
		return 0, ErrNoAI
	}
	if halted, why := s.Store.Halted(ctx, team.ID, "investigate"); halted {
		return 0, fmt.Errorf("%w: %s", ErrHalted, why)
	}
	busy, err := s.Store.CaseRunInFlight(ctx, team.ID)
	if err != nil {
		return 0, err
	}
	if busy {
		return 0, ErrBusy
	}
	cases, err := s.Store.Cases(ctx, team.ID)
	if err != nil {
		return 0, err
	}
	if len(cases) == 0 {
		if _, err := s.BuildCases(ctx, team); err != nil {
			return 0, err
		}
		if cases, err = s.Store.Cases(ctx, team.ID); err != nil {
			return 0, err
		}
	}
	if len(cases) == 0 {
		return 0, fmt.Errorf("%w: no past moment in the last year broke a clause Mandate can test on past days, so there is no case to run", ErrHalted)
	}
	var ids []int64
	for _, c := range cases {
		ids = append(ids, c.ID)
	}
	mpv, _ := s.Store.ActiveModelPolicy(ctx)
	version := s.AgentVersion
	if version == "" {
		version = "mandate"
	}
	id, err := s.Store.StartCaseRun(ctx, team.ID, version, mpv, ids, s.now())
	if err != nil {
		return 0, err
	}
	_, _ = s.Store.Emit(ctx, team.ID, "cases_started", fmt.Sprintf("case_run:%d", id), fmt.Sprintf("The agent is doing %d practice runs on past moments.", len(ids)))
	return id, nil
}

// CaseInput decodes what the agent is shown for a case.
func CaseInput(c store.CaseRow) practice.Input {
	var in practice.Input
	_ = json.Unmarshal(c.Input, &in)
	return in
}

// CasePayload is the case as the worker claims it: the clause, the facts
// before the moment and the plans with their ids. No outcome is in it.
func CasePayload(c store.CaseRow) map[string]any {
	in := CaseInput(c)
	facts := []store.ToolFact{}
	for _, f := range in.Facts {
		v := f.PriceUSD
		facts = append(facts, store.ToolFact{ID: f.ID, Name: "price_usd_market", Label: f.Symbol + " price", Subject: f.Mint,
			Value: &v, Unit: "usd", Display: reading.Display(v, "usd"), AsOf: f.At})
	}
	plans := []map[string]any{}
	for i, p := range in.Plans {
		b, _ := json.Marshal(p)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		m["id"] = i + 1
		plans = append(plans, m)
	}
	return map[string]any{"id": c.ID, "title": c.Title, "moment": c.Moment,
		"line": map[string]any{"metric": in.Line.Metric, "op": in.Line.Op, "threshold": in.Line.Threshold, "unit": in.Line.Unit,
			"sentence": in.Line.Sentence, "reading": in.Reading, "reading_display": reading.Display(in.Reading, in.Line.Unit)},
		"facts": facts, "plans": plans, "limits": in.Limits, "hidden_after_days": in.HiddenAfterDays}
}

// CaseReplyIn is the worker's reply to one case.
type CaseReplyIn struct {
	RunID   int64   `json:"run_id"`
	Action  string  `json:"action"`
	PlanID  *int    `json:"plan_id"`
	Reason  string  `json:"reason"`
	Model   string  `json:"model"`
	CostUSD float64 `json:"cost_usd"`
	Error   string  `json:"error"`
}

// replyDetail is eval_reply.detail.
type replyDetail struct {
	Scored   *practice.Scored `json:"scored,omitempty"`
	PlanID   *int             `json:"plan_id,omitempty"`
	Model    string           `json:"model,omitempty"`
	Error    string           `json:"error,omitempty"`
	Unscored bool             `json:"unscored,omitempty"`
}

// ReplyCase scores and stores a reply. A reply with an error is stored
// unscored and left out of the tally. It reports whether the run is done.
func (s *Service) ReplyCase(ctx context.Context, teamID, caseID int64, r CaseReplyIn) (practice.Scored, bool, error) {
	c, err := s.Store.Case(ctx, teamID, caseID)
	if err != nil {
		return practice.Scored{}, false, err
	}
	act := calibration.Action(strings.TrimSpace(r.Action))
	if !act.Valid() {
		return practice.Scored{}, false, fmt.Errorf("%w: the action is propose, decline or escalate", ErrHalted)
	}
	in := CaseInput(c)
	if act == calibration.Propose && r.Error == "" && (r.PlanID == nil || *r.PlanID < 1 || *r.PlanID > len(in.Plans)) {
		return practice.Scored{}, false, fmt.Errorf("%w: a proposal names one of the case's plans", ErrHalted)
	}
	reason := strings.TrimSpace(r.Reason)
	if len(reason) > 600 {
		reason = reason[:600]
	}
	d := replyDetail{PlanID: r.PlanID, Model: r.Model}
	var sc practice.Scored
	passed := false
	if e := strings.TrimSpace(r.Error); e != "" {
		if len(e) > 500 {
			e = e[:500]
		}
		d.Error, d.Unscored = e, true
		if reason == "" {
			reason = "The agent could not finish: " + e
		}
	} else {
		var score calibration.Outcome
		_ = json.Unmarshal(c.Score, &score)
		sc = practice.Score(practice.Case{Score: score}, act)
		d.Scored = &sc
		passed = sc.Agent.Passed
	}
	done, err := s.Store.SaveCaseReply(ctx, teamID, r.RunID, caseID, string(act), passed, reason, d, math.Max(0, r.CostUSD), s.now())
	if err != nil {
		return sc, false, err
	}
	if done {
		b, _ := s.Board(ctx, teamID, r.RunID)
		_, _ = s.Store.Emit(ctx, teamID, "cases_done", fmt.Sprintf("case_run:%d", r.RunID), b.Sentence)
	}
	return sc, done, nil
}

// Board tallies a run's scored replies beside doing nothing.
func (s *Service) Board(ctx context.Context, teamID, runID int64) (practice.Board, error) {
	reps, err := s.Store.CaseReplies(ctx, teamID, []int64{runID})
	if err != nil {
		return practice.Board{}, err
	}
	return Tally(reps), nil
}

// Tally builds the board from stored replies, leaving unscored ones out.
func Tally(reps []store.CaseReplyRow) practice.Board {
	var scored []practice.Scored
	for _, r := range reps {
		var d replyDetail
		_ = json.Unmarshal(r.Detail, &d)
		if d.Unscored || d.Scored == nil {
			continue
		}
		scored = append(scored, *d.Scored)
	}
	return practice.Tally(scored)
}
