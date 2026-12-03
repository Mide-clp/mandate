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
	"sort"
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

type priced struct {
	meta    cg.TokenMeta
	bal     chainread.Balance
	amtFact int64
	aFact   int64
	bFact   int64
	a, b    *float64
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
	var mints []string
	byMint := map[string]*priced{}
	for _, b := range bals.Items {
		if b.Raw == 0 {
			continue
		}
		m := b.Mint
		if b.Native || m == "" {
			m = WSOL
		}
		if _, dup := byMint[m]; dup {
			byMint[m].bal.Raw += b.Raw
			continue
		}
		byMint[m] = &priced{bal: b}
		mints = append(mints, m)
	}
	sort.Strings(mints)

	// 3. Names, decimals and coin ids; then both prices.
	labels := map[string]string{}
	if len(mints) > 0 {
		meta, err := r.CG.TokensMulti(ctx, mints)
		if err != nil {
			return Outcome{}, fmt.Errorf("could not read token names from CoinGecko: %w", err)
		}
		for _, m := range mints {
			p := byMint[m]
			p.meta = meta[m]
			if p.meta.Symbol == "" {
				p.meta.Symbol = short(m)
			}
			labels[m] = strings.ToUpper(p.meta.Symbol)
		}
	}
	for _, m := range mints {
		p := byMint[m]
		amt := valuation.Amount(p.bal.Raw, p.bal.Decimals)
		id, err := s.AddChain(ctx, sc, store.ChainFact{Name: "balance", Label: labels[m] + " balance", Subject: m, SubjectLabel: labels[m],
			Unit: "tokens", Value: &amt, Slot: bals.Slot, At: bals.ReadAt, ResponseHash: balHash, JSONPath: "balances[" + m + "]"})
		if err != nil {
			return Outcome{}, err
		}
		p.amtFact = id
	}
	if len(mints) > 0 {
		a, errA := r.CG.OnchainTokenPrice(ctx, mints, labels)
		b, errB := r.CG.SimpleTokenPrice(ctx, mints, labels)
		if errA != nil && errB != nil {
			return Outcome{}, fmt.Errorf("could not price the vault: %w", errA)
		}
		for _, m := range mints {
			p := byMint[m]
			if d, ok := a[m]; ok && d.Value != nil {
				if p.aFact, err = s.AddDraft(ctx, sc, d); err != nil {
					return Outcome{}, err
				}
				p.a = d.Value
			}
			if d, ok := b[m]; ok && d.Value != nil {
				if p.bFact, err = s.AddDraft(ctx, sc, d); err != nil {
					return Outcome{}, err
				}
				p.b = d.Value
			}
		}
	}

	// 4. Value the vault (F3).
	var ins []valuation.Input
	for _, m := range mints {
		p := byMint[m]
		in := valuation.Input{Mint: m, Symbol: labels[m], Raw: p.bal.Raw, Decimals: p.bal.Decimals, AmountFactID: p.amtFact}
		if p.a != nil {
			in.A = &valuation.Price{USD: *p.a, FactID: p.aFact}
		}
		if p.b != nil {
			in.B = &valuation.Price{USD: *p.b, FactID: p.bFact}
		}
		ins = append(ins, in)
	}
	tol := r.Tolerance
	if tol <= 0 {
		tol = valuation.DefaultTolerance
	}
	v := valuation.Value(ins, tol)
	stables := pol.StableMints
	if !hasPolicy {
		stables = DefaultStables
	}
	stable := map[string]bool{}
	for _, m := range stables {
		stable[m] = true
	}
	safetyOf := map[string]safety.Result{}
	var safeties []safety.Result
	for _, m := range mints {
		sr := r.safety(ctx, sc, m, labels[m], byMint[m].bal.Native)
		safetyOf[m] = sr
		safeties = append(safeties, sr)
	}
	var hs []store.SnapshotHolding
	var mh []measures.Holding
	partial := false
	for _, h := range v.Holdings {
		p := byMint[h.Mint]
		var valFact int64
		if h.ValueUSD != nil {
			valFact, err = s.AddDerived(ctx, sc, store.Derived{Name: "value_usd", Label: h.Symbol + " value", Subject: h.Mint, SubjectLabel: h.Symbol,
				Unit: "usd", Value: h.ValueUSD, Formula: "balance × price", Worked: fmt.Sprintf("%s × %s", reading.Display(h.Amount, "tokens"), money(h.PriceUSD)),
				Parents: h.FactIDs, At: now})
			if err != nil {
				return Outcome{}, err
			}
		} else {
			partial = true
		}
		if h.Flag != "ok" {
			partial = partial || h.Flag == "unpriced"
		}
		ids := h.FactIDs
		if valFact != 0 {
			ids = append([]int64{valFact}, ids...)
		}
		hs = append(hs, store.SnapshotHolding{Mint: h.Mint, Symbol: h.Symbol, Name: p.meta.Name, Amount: h.Amount, Decimals: h.Decimals,
			Stable: stable[h.Mint], PriceAFact: p.aFact, PriceBFact: p.bFact, AmountFact: p.amtFact, ValueFact: valFact,
			PriceUSD: h.PriceUSD, ValueUSD: h.ValueUSD, Share: h.Share, Flag: h.Flag, GapPct: h.GapPct, FlagSentence: h.FlagSentence,
			Safety: safetyView(safetyOf[h.Mint])})
		mh = append(mh, measures.Holding{Mint: h.Mint, Symbol: h.Symbol, Amount: h.Amount, PriceUSD: h.PriceUSD, ValueUSD: h.ValueUSD,
			Flag: h.Flag, Native: h.Mint == WSOL && p.bal.Native, FactIDs: ids})
	}
	var totalFact int64
	if v.TotalUSD != nil {
		if totalFact, err = s.AddDerived(ctx, sc, store.Derived{Name: "total_usd", Label: "Treasury total", Subject: t.Vault, SubjectLabel: "Treasury",
			Unit: "usd", Value: v.TotalUSD, Formula: v.Formula, Worked: v.Worked, Parents: v.FactIDs, At: now}); err != nil {
			return Outcome{}, err
		}
	}
	status := "ok"
	if partial {
		status = "partial"
	}
	snapID, err := s.SaveSnapshot(ctx, team.ID, tr.ID, bals.Slot, now, v.TotalUSD, totalFact, v.TotalNote, status, hs)
	if err != nil {
		return Outcome{}, err
	}

	// 5. What the measures need beyond holdings: safety, pools, history.
	in := measures.Inputs{Holdings: mh, StableMints: stables, Now: now, History: map[string][]measures.PricePoint{}, Safety: safeties}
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
	for _, m := range mints {
		p := byMint[m]
		if !stable[m] {
			pools, err := r.CG.TokenPools(ctx, m, labels[m])
			if err == nil {
				for _, pl := range pools {
					rid, _ := s.AddDraft(ctx, sc, pl.Reserve)
					vid, _ := s.AddDraft(ctx, sc, pl.Volume24h)
					mp := measures.Pool{Address: pl.Address, Mint: m, FactIDs: []int64{rid, vid}}
					if pl.Reserve.Value != nil {
						mp.ReserveUSD = *pl.Reserve.Value
					}
					if pl.Volume24h.Value != nil {
						mp.Volume24hUSD = *pl.Volume24h.Value
					}
					in.Pools = append(in.Pools, mp)
				}
			}
		}
		if !stable[m] && p.meta.CoinID != "" {
			pts, err := r.CG.MarketChart(ctx, p.meta.CoinID, m, labels[m], HistoryDays)
			if err == nil {
				for i, pt := range pts {
					if pt.Price.Value == nil {
						continue
					}
					var id int64
					if i == 0 || i == len(pts)-1 { // store the two ends the change is worked from
						id, _ = s.AddDraft(ctx, sc, pt.Price)
					}
					in.History[m] = append(in.History[m], measures.PricePoint{At: pt.At, PriceUSD: *pt.Price.Value, FactID: id})
				}
			}
		}
	}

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
					fmt.Sprintf("%s holds again, so the problem is closed.", capFirst(reading.Quoted(l.Metric))), now)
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

// safety reads both sources for one token. Native SOL has no authorities.
func (r *Runner) safety(ctx context.Context, sc store.Scope, mint, symbol string, native bool) safety.Result {
	var chain safety.Chain
	if native {
		chain.OK = true
	} else if m, err := r.Chain.Mint(ctx, mint); err != nil {
		chain.Err = "Solana did not answer"
	} else if m.Exists {
		chain.OK = true
		if m.MintAuthority {
			chain.MintAuthority = strp("live")
		}
		if m.FreezeAuthority {
			chain.FreezeAuthority = strp("live")
		}
	}
	var g safety.CoinGecko
	info, err := r.CG.TokenInfo(ctx, mint, symbol)
	if err == nil && info.Found && info.MintAuthority != "unknown" && info.FreezeAuthority != "unknown" {
		g.Found = true
		if info.MintAuthority == "live" {
			g.MintAuthority = strp("live")
		}
		if info.FreezeAuthority == "live" {
			g.FreezeAuthority = strp("live")
		}
	}
	if err == nil && info.Top10Share != nil && info.Top10Share.Value != nil {
		v := *info.Top10Share.Value
		g.Top10Share = &v
		if id, err := r.Store.AddDraft(ctx, sc, *info.Top10Share); err == nil {
			g.FactIDs = append(g.FactIDs, id)
		}
	}
	return safety.Assess(mint, symbol, chain, g, 0)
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

// summary is the check's line on the timeline: "Checked your rules: 4
// hold, 1 is broken." / "Checked your rules: 4 hold, 1 is outside its
// limit (check 1 of 3)."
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
	var parts []string
	if n := count[monitor.Holding]; n > 0 {
		if n == 1 {
			parts = append(parts, "1 holds")
		} else {
			parts = append(parts, fmt.Sprintf("%d hold", n))
		}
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
	return "Checked your rules: " + strings.Join(parts, ", ") + "."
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
