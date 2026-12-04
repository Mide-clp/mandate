// Package sample plays the sample team's story (internal/story,
// fixtures/sample/story.json) into the database through the normal paths,
// once, on a fresh database: the team, its treasury and rules are seeded;
// the hourly checks run on the story's balances at the story's times; the
// recorded investigation is replayed with the steps it never reached
// added in the same format; the fix is stored as the proposal station
// stores one (no chain is asked: nothing is signed or sent); the
// signatures and the carrying out are read through the station's own poll
// from a stand-in for Squads; and the check after the fix runs on the
// balances the swap leaves. Then every time written while playing is moved
// to the story's moment (store.Restamp), so each row carries the time it
// happened in the story.
//
// A second start finds the story's mark on the team and does nothing. A
// demo team without the mark (an older database, or a play that stopped
// half way) is removed and played again.
package sample

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/filing"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/synth"
)

// MarkKey is the team setting that says the story was played.
const MarkKey = "sample_story"

// LabelsKey is the team setting naming each member (store.MemberLabels).
const LabelsKey = store.MemberLabelsKey

// NotSent stands where a transaction signature would be: the sample team's
// fix was never sent anywhere.
const NotSent = "sample:not-sent"

// Mark is the MarkKey setting.
type Mark struct {
	Version int    `json:"version"`
	Played  bool   `json:"played"`
	Day     string `json:"day"`
}

// Player plays the story. Server must have had Handler called.
type Player struct {
	Story   *story.Story
	Store   *store.Store
	Runner  *check.Runner
	Server  *api.Server
	Station *station.Station
	// Base is the folder Story.Fixtures is relative to ("" is the working
	// folder).
	Base string

	team    store.Team
	since   time.Time
	anchors []store.Anchor
	// pending are hourly checks still to run, on the balances before.
	pending []time.Time
	before  []synth.ChainBalance
}

// checksBefore runs the hourly checks due before t.
func (p *Player) checksBefore(ctx context.Context, t time.Time) error {
	for len(p.pending) > 0 && p.pending[0].Before(t) {
		at := p.pending[0]
		p.pending = p.pending[1:]
		if err := p.check(ctx, at, p.before, "scheduled"); err != nil {
			return err
		}
	}
	return nil
}

func (p *Player) fixtures() string {
	if p.Base == "" {
		return p.Story.Fixtures
	}
	return p.Base + "/" + p.Story.Fixtures
}

// Played reports whether the team carries the story's mark.
func Played(ctx context.Context, st *store.Store, teamID int64) bool {
	var m Mark
	if _, _, err := st.Setting(ctx, teamID, MarkKey, &m); err != nil {
		return false
	}
	return m.Played
}

// anchor says that what is written from now on happens at the story time.
func (p *Player) anchor(ctx context.Context, at time.Time) error {
	wall, err := p.Store.Clock(ctx)
	if err != nil {
		return err
	}
	p.anchors = append(p.anchors, store.Anchor{Wall: wall, Story: at.UTC()})
	return nil
}

// Play plays the story unless the team already carries its mark, and
// returns the sample team.
func (p *Player) Play(ctx context.Context) (store.Team, error) {
	s := p.Story
	sc, err := seed.Load(p.fixtures())
	if err != nil {
		return store.Team{}, err
	}
	if t, err := p.Store.TeamByMultisig(ctx, sc.Multisig); err == nil {
		if Played(ctx, p.Store, t.ID) {
			return t, nil
		}
		// An older demo team, or a play that stopped: start again.
		if err := p.Store.DeleteTeam(ctx, t.ID); err != nil {
			return store.Team{}, fmt.Errorf("removing the unfinished sample team: %w", err)
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Team{}, err
	}
	if err := p.checkChain(sc); err != nil {
		return store.Team{}, err
	}

	if p.since, err = p.Store.Clock(ctx); err != nil {
		return store.Team{}, err
	}
	p.anchors = []store.Anchor{{Wall: p.since, Story: s.Team.RulesInForceSince}}
	sc.Team, sc.MonthlyBurnUSD = s.Team.Name, s.Treasury.MonthlySpendUSD
	team, err := seed.Demo(ctx, p.Store, sc)
	if err != nil {
		return team, err
	}
	p.team = team
	if p.Store.AgentPub(ctx, team.ID) == "" && sc.Agent != "" {
		if err := p.Store.PutAgentKey(ctx, store.AgentKeyRow{TeamID: team.ID, Pubkey: sc.Agent, KeyID: "synthetic", Source: "demo"}); err != nil {
			return team, err
		}
	}
	labels := map[string]store.MemberLabel{}
	for _, m := range s.Members {
		labels[m.Address] = store.MemberLabel{Name: m.Name, Role: m.Role}
	}
	if err := p.Store.SetSetting(ctx, team.ID, LabelsKey, labels, "sample"); err != nil {
		return team, err
	}
	if s.Team.ExpiryHours > 0 {
		if err := p.Store.SetSetting(ctx, team.ID, filing.SettingExpiryHours, s.Team.ExpiryHours, "sample"); err != nil {
			return team, err
		}
	}

	// The week before: hourly checks on the treasury as it was before some
	// tokens came in, so every rule has 7 days of readings.
	before := held(s.Treasury.Holdings, nil)
	if w := s.WeekBefore; w != nil {
		out := map[string]float64{}
		for sym, n := range w.CameIn {
			out[sym] = -n
		}
		week := held(s.Treasury.Holdings, out)
		for _, at := range s.WeekChecks() {
			if err := p.check(ctx, at, week, "scheduled"); err != nil {
				return team, err
			}
		}
	}
	// Found: the hourly checks until the rule is broken.
	for _, at := range s.Checks[:3] {
		if err := p.check(ctx, at, before, "scheduled"); err != nil {
			return team, err
		}
	}
	// Looked into: the recorded investigation and the steps it never reached.
	if err := p.lookInto(ctx); err != nil {
		return team, err
	}
	// Fix waiting: the fix, its safety checks and the agent proposing it.
	prop, plan, err := p.propose(ctx)
	if err != nil {
		return team, err
	}
	// Signed, carried out, and the check after it; the hourly checks go on
	// while the fix waits.
	p.pending, p.before = append([]time.Time{}, s.Checks[3:]...), before
	if err := p.sign(ctx, prop, plan); err != nil {
		return team, err
	}
	if err := p.Store.SetSetting(ctx, team.ID, MarkKey, Mark{Version: s.Version, Played: true, Day: s.Team.RecordedOn}, "sample"); err != nil {
		return team, err
	}
	if err := p.Store.Restamp(ctx, team.ID, p.since, s.Day(), p.anchors); err != nil {
		return team, err
	}
	return team, nil
}

// checkChain confirms the story's members and signatures match the
// recorded multisig the checks read.
func (p *Player) checkChain(sc seed.Scenario) error {
	b, err := os.ReadFile(p.fixtures() + "/chain.json")
	if err != nil {
		return err
	}
	var c synth.Chain
	if err := json.Unmarshal(b, &c); err != nil {
		return err
	}
	return Agrees(p.Story, &c)
}

// Agrees reports where the story and the recorded multisig differ.
func Agrees(s *story.Story, c *synth.Chain) error {
	var errs []error
	if c.Threshold != s.SignaturesNeeded {
		errs = append(errs, fmt.Errorf("the story needs %d signatures, the multisig %d", s.SignaturesNeeded, c.Threshold))
	}
	people := 0
	for _, m := range c.Members {
		if m.Permissions&2 == 0 {
			continue // the agent: it can only propose
		}
		people++
		if _, ok := s.MemberByAddress(m.Address); !ok {
			errs = append(errs, fmt.Errorf("member %s of the multisig is not in the story", m.Address))
		}
	}
	if people != len(s.Members) {
		errs = append(errs, fmt.Errorf("the story has %d members, the multisig %d who can sign", len(s.Members), people))
	}
	return errors.Join(errs...)
}

// held turns whole-token holdings into the chain's balances, with change
// (whole tokens by symbol) added.
func held(hs []story.Holding, change map[string]float64) []synth.ChainBalance {
	out := make([]synth.ChainBalance, 0, len(hs))
	for _, h := range hs {
		amt := h.Amount + change[h.Symbol]
		raw := int64(math.Round(amt * math.Pow10(h.Decimals)))
		out = append(out, synth.ChainBalance{Mint: h.Mint, Raw: strconv.FormatInt(raw, 10), Decimals: h.Decimals, Native: h.Native})
	}
	return out
}

// runner is the check runner reading the given balances at the given time.
func (p *Player) runner(at time.Time, bal []synth.ChainBalance) *check.Runner {
	r := *p.Runner
	now := func() time.Time { return at.UTC() }
	r.Now = now
	r.Chain = &chainread.Replay{Dir: p.fixtures(), Now: now, Held: bal}
	return &r
}

func (p *Player) check(ctx context.Context, at time.Time, bal []synth.ChainBalance, trigger string) error {
	if err := p.anchor(ctx, at); err != nil {
		return err
	}
	if _, err := p.runner(at, bal).Run(ctx, p.team, trigger); err != nil {
		return fmt.Errorf("the check at %s: %w", at.UTC().Format("15:04"), err)
	}
	return nil
}

// fill puts the rule's name, as Mandate writes it, into a story text.
func (p *Player) fill(text string) string {
	return strings.ReplaceAll(text, "{rule}", reading.Quoted(p.metric()))
}

func (p *Player) metric() string {
	for _, l := range seed.StarterPolicy() {
		if l.LineID == p.Story.Problem.Rule {
			return l.Metric
		}
	}
	return ""
}

// lookInto opens the run and plays the recording with the added steps.
func (p *Player) lookInto(ctx context.Context) error {
	s := p.Story
	if err := p.anchor(ctx, s.Checks[2].Add(5*time.Second)); err != nil {
		return err
	}
	if _, err := p.Station.Tick(ctx); err != nil {
		return err
	}
	path := s.RecordingPath(p.Base)
	first, err := firstClaim(path)
	if err != nil {
		return err
	}
	shift := s.LookingInto.StartsAt.Sub(first)
	// A time the recording wrote inside a request moves with it; one from
	// before the run (the check a figure was read at) is the check that
	// broke the rule.
	asOf := func(t time.Time) time.Time {
		if t.Before(first) {
			return s.Checks[2]
		}
		return t.Add(shift)
	}
	play := api.Play{Skip: map[int]bool{}, After: map[int][]api.Exchange{}, AsOf: asOf}
	for _, n := range s.LookingInto.Skip {
		play.Skip[n] = true
	}
	for k, list := range s.LookingInto.Add {
		n, err := strconv.Atoi(k)
		if err != nil {
			return fmt.Errorf("story: looking_into.add key %q is not a line number", k)
		}
		for _, raw := range list {
			var ex api.Exchange
			// The rule's name is put in as JSON, quotes escaped.
			name, _ := json.Marshal(reading.Quoted(p.metric()))
			filled := strings.ReplaceAll(string(raw), "{rule}", string(name[1:len(name)-1]))
			if err := json.Unmarshal([]byte(filled), &ex); err != nil {
				return fmt.Errorf("story: an added exchange after line %d: %w", n, err)
			}
			play.After[n] = append(play.After[n], ex)
		}
	}
	var anchorErr error
	play.Before = func(at time.Time) {
		if err := p.anchor(ctx, at.Add(shift)); err != nil && anchorErr == nil {
			anchorErr = err
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := p.Server.PlayStory(ctx, f, play)
	if err != nil {
		return fmt.Errorf("looking into the problem stopped after %d exchanges: %w", n, err)
	}
	if n == 0 {
		return errors.New("the recorded investigation found no problem to look into")
	}
	return anchorErr
}

// firstClaim is when the recording claims its run.
func firstClaim(path string) (time.Time, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		var ex api.Exchange
		if json.Unmarshal([]byte(line), &ex) == nil && ex.Path == "/internal/runs/claim" {
			return ex.At, nil
		}
	}
	return time.Time{}, errors.New("the recording claims no run")
}

// chosen is the problem's run and the plan its note chose.
func (p *Player) chosen(ctx context.Context) (store.RunRow, store.PlanRow, error) {
	runs, err := p.Store.Runs(ctx, p.team.ID, 1)
	if err != nil || len(runs) == 0 {
		return store.RunRow{}, store.PlanRow{}, fmt.Errorf("no investigation was stored: %v", err)
	}
	run, err := p.Store.Run(ctx, p.team.ID, runs[0].ID)
	if err != nil {
		return run, store.PlanRow{}, err
	}
	if run.Status != "done" || run.ChosenPlanID == nil || run.BreachID == nil {
		return run, store.PlanRow{}, fmt.Errorf("the investigation ended %s without a chosen fix", run.Status)
	}
	plan, err := p.Store.Plan(ctx, p.team.ID, *run.ChosenPlanID)
	if err != nil {
		return run, plan, err
	}
	if plan.Label != p.Story.Fix.Plan {
		return run, plan, fmt.Errorf("the note chose sale %s, the story sale %s", plan.Label, p.Story.Fix.Plan)
	}
	return run, plan, nil
}

// Words are the figures the story's texts name, read from what was stored.
func words(s *story.Story, plan store.PlanRow, share, limit, min float64) *strings.Replacer {
	return strings.NewReplacer(
		"{share}", reading.Display(share, "share"), "{limit}", reading.Value(limit, "share"),
		"{sell}", fmt.Sprintf("%s %s", reading.Display(math.Floor(plan.SellAmount), "tokens"), plan.SellSymbol),
		"{min}", fmt.Sprintf("%s %s", reading.Display(math.Floor(min), "tokens"), s.Fix.BuySymbol))
}

// route is the swap the sample fix stands for, from the plan the code
// sized: it gives out the plan's expected amount, and its minimum is that
// less the slippage the team's policy allows. The price check is the
// station's own (guard.CheckSwapPrice) on CoinGecko's stored prices.
type route struct {
	expected, min float64
	slippageBps   int
	price         guard.Result
	priceFacts    []int64
}

func (p *Player) route(ctx context.Context, plan store.PlanRow) (route, error) {
	s, st, team := p.Story, p.Store, p.team
	r := route{expected: plan.ExpectedOut, slippageBps: filing.DefaultSlippageBps}
	if _, _, err := st.Setting(ctx, team.ID, filing.SettingSlippageBps, &r.slippageBps); err != nil || r.slippageBps <= 0 || r.slippageBps > 1000 {
		r.slippageBps = filing.DefaultSlippageBps
	}
	if r.expected <= 0 {
		return r, fmt.Errorf("sale %s has no expected amount", plan.Label)
	}
	r.min = story.MinReceived(r.expected, r.slippageBps)
	sellH, ok1 := s.Holding(plan.SellSymbol)
	buyH, ok2 := s.Holding(s.Fix.BuySymbol)
	if !ok1 || !ok2 {
		return r, fmt.Errorf("the treasury does not hold %s and %s", plan.SellSymbol, s.Fix.BuySymbol)
	}
	raw := func(v float64, dec int) uint64 { return uint64(math.Floor(v * math.Pow10(dec))) }
	in := guard.SwapPriceInput{SellAmount: raw(plan.SellAmount, sellH.Decimals), SellDecimals: uint8(sellH.Decimals), SellSymbol: plan.SellSymbol,
		MinOut: raw(r.min, buyH.Decimals), BuyDecimals: uint8(buyH.Decimals), BuySymbol: s.Fix.BuySymbol, PriceSource: "CoinGecko",
		MaxGap: filing.DefaultMaxPriceGap / 100}
	if f, err := st.PriceFact(ctx, team.ID, plan.SellMint, plan.FactIDs); err == nil && f.Value != nil {
		in.SellPriceUSD = *f.Value
		r.priceFacts = append(r.priceFacts, f.ID)
	}
	if f, err := st.PriceFact(ctx, team.ID, s.Fix.BuyMint, plan.FactIDs); err == nil && f.Value != nil {
		in.BuyPriceUSD = *f.Value
		r.priceFacts = append(r.priceFacts, f.ID)
	} else {
		in.BuyPriceUSD, in.BuyPriceAssumed = 1, true // the story buys a dollar stablecoin
	}
	in.FactIDs = r.priceFacts
	gap := filing.DefaultMaxPriceGap
	if _, _, err := st.Setting(ctx, team.ID, filing.SettingMaxPriceGap, &gap); err == nil && gap > 0 && gap < 50 {
		in.MaxGap = gap / 100
	}
	r.price = guard.CheckSwapPrice(in)
	if !r.price.OK {
		return r, fmt.Errorf("the sample fix fails the price check: %s", r.price.Sentence)
	}
	return r, nil
}

// propose stores the fix as the proposal station would after a route was
// found and the four safety checks passed: drafted, checked, proposed.
func (p *Player) propose(ctx context.Context) (store.ProposalRow, store.PlanRow, error) {
	s, st, team := p.Story, p.Store, p.team
	run, plan, err := p.chosen(ctx)
	if err != nil {
		return store.ProposalRow{}, plan, err
	}
	if math.Abs(plan.SellAmount-s.Fix.SellAmount) >= 1 {
		return store.ProposalRow{}, plan, fmt.Errorf("the code sized a sale of %.0f %s, the story %.0f: update fix.sell_amount",
			math.Floor(plan.SellAmount), plan.SellSymbol, s.Fix.SellAmount)
	}
	tr, err := st.TreasuryOf(ctx, team.ID)
	if err != nil {
		return store.ProposalRow{}, plan, err
	}
	line, err := st.LineByID(ctx, team.ID, run.LineID)
	if err != nil {
		return store.ProposalRow{}, plan, err
	}
	share := 0.0
	if line.LastValue != nil {
		share = *line.LastValue
	}
	rt, err := p.route(ctx, plan)
	if err != nil {
		return store.ProposalRow{}, plan, err
	}
	min := rt.min
	w := words(s, plan, share, line.Threshold, min)
	evidence := append(append([]int64{}, plan.FactIDs...), rt.priceFacts...)
	idx := s.Fix.TransactionIndex
	expiry := s.Team.ExpiryHours
	if expiry <= 0 {
		expiry = filing.DefaultExpiryHours
	}

	if err := p.anchor(ctx, s.Fix.BuiltAt); err != nil {
		return store.ProposalRow{}, plan, err
	}
	id, err := st.InsertProposal(ctx, team.ID, store.ProposalIn{RunID: &run.ID, PlanID: &plan.ID, BreachID: run.BreachID, TreasuryID: tr.ID,
		Status: "drafted", Title: filing.SwapTitle(plan.SellAmount, plan.SellSymbol, s.Fix.BuySymbol, &min),
		Reason: w.Replace(p.fill(s.Fix.Reason)), IfIgnored: p.fill(s.Fix.IfNobodySigns), Evidence: evidence,
		TransactionIndex: &idx, ExpiresAt: s.Fix.ProposedAt.Add(time.Duration(expiry) * time.Hour)})
	if err != nil {
		return store.ProposalRow{}, plan, err
	}
	sell, expected := plan.SellAmount, plan.ExpectedOut
	used := "A route was found with at most 40 accounts, so the swap fits one transaction."
	ladder, _ := json.Marshal([]filing.LadderStep{{Rung: "max_accounts_40", Used: true, Why: used, Hops: len(s.Fix.AMMs), MinReceived: &min}})
	route, _ := json.Marshal(map[string]any{"hops": len(s.Fix.AMMs), "amms": s.Fix.AMMs, "price_impact_pct": plan.PriceImpactPct,
		"slippage_bps": rt.slippageBps, "out": rt.expected, "min_received": min, "split": false, "sample": true})
	price, _ := json.Marshal(map[string]any{"ok": rt.price.OK, "sentence": rt.price.Sentence, "figures": rt.price.Detail})
	if err := st.SetProposalFix(ctx, team.ID, id, store.ProposalFix{Kind: "swap", SellMint: plan.SellMint, SellSymbol: plan.SellSymbol,
		SellAmount: &sell, BuyMint: s.Fix.BuyMint, BuySymbol: s.Fix.BuySymbol, MinReceived: &min, ExpectedOut: &expected,
		Rung: "max_accounts_40", RungReason: used, Ladder: ladder, Price: price, Route: route}); err != nil {
		return store.ProposalRow{}, plan, err
	}

	if err := p.anchor(ctx, s.Fix.CheckedAt); err != nil {
		return store.ProposalRow{}, plan, err
	}
	for _, c := range s.Fix.Checks {
		in := store.GuardResultIn{Step: c.Step, OK: true, Sentence: w.Replace(c.Sentence), Detail: map[string]any{"sample": true}}
		if c.Step == guard.StepPrice {
			// the price check is the station's own, on the stored prices
			in = store.GuardResultIn{Step: c.Step, OK: rt.price.OK, Sentence: rt.price.Sentence, Detail: rt.price.Detail, FactIDs: rt.priceFacts}
		}
		if err := st.AddGuardResult(ctx, team.ID, id, in); err != nil {
			return store.ProposalRow{}, plan, err
		}
	}
	_ = st.AddProposalEvent(ctx, team.ID, id, "checked", "system", map[string]any{"passed": len(s.Fix.Checks)})
	if err := st.SetBreachStation(ctx, team.ID, *run.BreachID, "guarded", "", ""); err != nil {
		return store.ProposalRow{}, plan, err
	}

	if err := p.anchor(ctx, s.Fix.ProposedAt); err != nil {
		return store.ProposalRow{}, plan, err
	}
	if err := st.SetProposalFiled(ctx, team.ID, id, store.ProposalFiled{Signature: NotSent, At: s.Fix.ProposedAt}); err != nil {
		return store.ProposalRow{}, plan, err
	}
	_ = st.AddProposalEvent(ctx, team.ID, id, "filed", "agent", map[string]any{"transaction_index": idx, "sample": true})
	sentence := fmt.Sprintf("The agent proposed the fix in Squads as transaction %d. It waits for the signers.", idx)
	if err := st.AddDecision(ctx, team.ID, store.DecisionIn{BreachID: run.BreachID, RunID: &run.ID, ProposalID: &id, Kind: "proposed",
		Sentence: sentence, Detail: map[string]any{"transaction_index": idx}}); err != nil {
		return store.ProposalRow{}, plan, err
	}
	_, _ = st.Emit(ctx, team.ID, "proposal", fmt.Sprintf("proposal:%d", id), sentence)
	if err := st.SetBreachStation(ctx, team.ID, *run.BreachID, "proposed", "", ""); err != nil {
		return store.ProposalRow{}, plan, err
	}
	prop, err := st.Proposal(ctx, team.ID, id)
	return prop, plan, err
}

// squads stands in for the proposer sidecar's status read: it answers
// what the story says Squads held at the time asked.
type squads struct{ reply proposal.StatusReply }

func (q *squads) Build(context.Context, wallet.PublicKey, uint8, wallet.PublicKey, *wallet.Message) (*proposal.BuildReply, error) {
	return nil, errors.New("the sample team never builds a filing")
}

func (q *squads) BuildSplit(context.Context, wallet.PublicKey, uint8, wallet.PublicKey, *wallet.Message) (*proposal.BuildReply, error) {
	return nil, errors.New("the sample team never builds a filing")
}

func (q *squads) Status(context.Context, wallet.PublicKey, uint64) (*proposal.StatusReply, error) {
	r := q.reply
	return &r, nil
}

// sign reads each signature, then the carrying out, through the proposal
// station's own poll; the poll runs the check after the fix on the
// balances the swap left.
func (p *Player) sign(ctx context.Context, prop store.ProposalRow, plan store.PlanRow) error {
	s := p.Story
	q := &squads{}
	var at time.Time
	after := held(s.Treasury.Holdings, map[string]float64{plan.SellSymbol: -plan.SellAmount, s.Fix.BuySymbol: story.Received(plan.ExpectedOut)})
	f := &filing.Filer{Store: p.Store, Proposer: q, Now: func() time.Time { return at },
		PostCheck: func(ctx context.Context, team store.Team) error {
			at = s.CheckAfter
			if err := p.anchor(ctx, s.CheckAfter); err != nil {
				return err
			}
			_, err := p.runner(s.CheckAfter, after).Run(ctx, team, "post_execution")
			return err
		}}
	var approved []string
	for i, g := range s.Signatures {
		approved = append(approved, g.Member)
		status := "active"
		if i+1 >= s.SignaturesNeeded {
			status = "approved"
		}
		q.reply = proposal.StatusReply{Status: status, Approvals: i + 1, Approved: append([]string{}, approved...)}
		at = g.At
		if err := p.checksBefore(ctx, at); err != nil {
			return err
		}
		if err := p.anchor(ctx, at); err != nil {
			return err
		}
		if _, err := f.PollOne(ctx, prop); err != nil {
			return fmt.Errorf("signature %d: %w", i+1, err)
		}
		if prop, _ = p.Store.Proposal(ctx, prop.TeamID, prop.ID); prop.ID == 0 {
			return errors.New("the proposal went missing")
		}
	}
	sig, by := NotSent, s.CarriedOut.By
	q.reply = proposal.StatusReply{Status: "executed", Approvals: len(approved), Approved: approved, ExecutedSignature: &sig, ExecutedBy: &by}
	at = s.CarriedOut.At
	if err := p.checksBefore(ctx, at); err != nil {
		return err
	}
	if len(p.pending) > 0 {
		return fmt.Errorf("story: the check at %s comes after the fix was carried out", p.pending[0].UTC().Format("15:04"))
	}
	if err := p.anchor(ctx, at); err != nil {
		return err
	}
	if _, err := f.PollOne(ctx, prop); err != nil {
		return fmt.Errorf("carrying out: %w", err)
	}
	return nil
}
