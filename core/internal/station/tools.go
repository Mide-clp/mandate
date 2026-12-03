package station

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/measures"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
)

// ToolNames are the tools the analysts may call (docs/API.md). The worker no
// longer offers coin_insights (the key does not reach that endpoint, spike S4);
// the route stays so the recorded investigation, which called it once, replays.
var ToolNames = []string{"policy_reading", "vault_holdings", "price_history", "token_pools", "pool_trades", "token_info",
	"top_holders", "coin_insights", "market_context", "candidate_plans"}

// ToolFact is one fact as a tool returns it.
type ToolFact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Label     string    `json:"label"`
	Subject   string    `json:"subject"`
	Value     *float64  `json:"value"`
	TextValue *string   `json:"text_value"`
	Unit      string    `json:"unit"`
	Display   string    `json:"display"`
	AsOf      time.Time `json:"as_of"`
}

// ToolAnswer is a tool's reply.
type ToolAnswer struct {
	Facts   []ToolFact           `json:"facts"`
	Sources []store.ResponseMeta `json:"sources"`
	Text    string               `json:"text"`
	Plans   []store.PlanRow      `json:"plans,omitempty"`
}

// ToolRefused is a call the core will not answer, with the sentence why.
type ToolRefused struct{ Msg string }

func (e *ToolRefused) Error() string { return e.Msg }

// Tools answers the analysts' tool calls for one team.
type Tools struct {
	Store *store.Store
	CG    *cg.Client
}

// Scope is who a tool call is for: a run, or a vault review.
type Scope struct {
	TeamID   int64
	RunID    *int64
	ReviewID *int64
}

type answer struct {
	t      *Tools
	ctx    context.Context
	sc     Scope
	out    ToolAnswer
	hashes map[string]bool
	lines  []string
}

func (a *answer) draft(d cg.Draft) {
	if d.Value == nil && d.Text == nil {
		return
	}
	sc := store.Scope{TeamID: a.sc.TeamID}
	if a.sc.RunID != nil {
		sc.RunID = *a.sc.RunID
	}
	id, err := a.t.Store.AddDraft(a.ctx, sc, d)
	if err != nil {
		return
	}
	disp := ""
	if d.Value != nil {
		disp = reading.Display(*d.Value, d.Unit)
	} else {
		disp = *d.Text
	}
	a.out.Facts = append(a.out.Facts, ToolFact{ID: id, Name: d.Name, Label: d.Label, Subject: d.Subject, Value: d.Value, TextValue: d.Text,
		Unit: d.Unit, Display: disp, AsOf: d.AsOf})
	if d.ResponseHash != "" {
		a.hashes[d.ResponseHash] = true
	}
}

func (a *answer) stored(ids ...int64) {
	for _, id := range ids {
		f, err := a.t.Store.GetFact(a.ctx, a.sc.TeamID, id)
		if err != nil {
			continue
		}
		a.out.Facts = append(a.out.Facts, ToolFact{ID: f.ID, Name: f.Name, Label: f.Label, Subject: f.Subject, Value: f.Value,
			TextValue: f.TextValue, Unit: f.Unit, Display: f.Display, AsOf: f.AsOf})
		if f.ResponseHash != nil {
			a.hashes[*f.ResponseHash] = true
		}
	}
}

func (a *answer) say(format string, args ...any) {
	a.lines = append(a.lines, fmt.Sprintf(format, args...))
}

func (a *answer) finish() ToolAnswer {
	var hs []string
	for h := range a.hashes {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	a.out.Sources, _ = a.t.Store.ResponseMetas(a.ctx, hs)
	if a.out.Facts == nil {
		a.out.Facts = []ToolFact{}
	}
	a.out.Text = strings.Join(a.lines, "\n")
	return a.out
}

type vaultView struct {
	snap   store.SnapshotView
	inputs measures.Inputs
	label  map[string]string
}

func (t *Tools) vault(ctx context.Context, teamID int64) (vaultView, error) {
	var v vaultView
	snap, err := t.Store.LatestSnapshot(ctx, teamID)
	if err != nil {
		return v, &ToolRefused{"The vault has not been read yet."}
	}
	v.snap = snap
	_, _ = t.Store.LatestInputs(ctx, teamID, &v.inputs)
	v.label = map[string]string{}
	for _, h := range snap.Holdings {
		v.label[h.Mint] = h.Symbol
	}
	return v, nil
}

func argString(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return strings.TrimSpace(s)
}

// Call answers one tool call. A refusal is a *ToolRefused.
func (t *Tools) Call(ctx context.Context, sc Scope, name string, args map[string]any) (ToolAnswer, error) {
	if args == nil {
		args = map[string]any{}
	}
	a := &answer{t: t, ctx: ctx, sc: sc, hashes: map[string]bool{}}
	v, err := t.vault(ctx, sc.TeamID)
	if err != nil && name != "candidate_plans" && name != "policy_reading" {
		return ToolAnswer{}, err
	}
	mint := argString(args, "mint")
	needMint := func() (string, error) {
		if mint == "" {
			return "", &ToolRefused{"Name the token's mint address."}
		}
		if _, ok := v.label[mint]; !ok {
			return "", &ToolRefused{"That token is not in the team's vault; the tools only read the vault's own tokens."}
		}
		return v.label[mint], nil
	}
	coinID := func(m string) (string, error) {
		meta, err := t.CG.TokensMulti(ctx, []string{m})
		if err != nil {
			return "", err
		}
		if meta[m].CoinID == "" {
			return "", &ToolRefused{"CoinGecko lists no coin for this token, so it has no price history or notes."}
		}
		return meta[m].CoinID, nil
	}
	switch name {
	case "policy_reading":
		if sc.RunID == nil {
			return ToolAnswer{}, &ToolRefused{"policy_reading belongs to an investigation."}
		}
		run, err := t.Store.Run(ctx, sc.TeamID, *sc.RunID)
		if err != nil {
			return ToolAnswer{}, err
		}
		line, err := t.Store.LineByID(ctx, sc.TeamID, run.LineID)
		if err != nil {
			return ToolAnswer{}, err
		}
		a.say("§%d %s (%s, needs %d checks in a row).", line.Number, clauseOf(line), line.State, line.ConsecutiveChecks)
		rds, err := t.Store.LineReadings(ctx, sc.TeamID, line.ID, 5)
		if err != nil {
			return ToolAnswer{}, err
		}
		for _, r := range rds {
			a.say("%s: %s", r.At.UTC().Format("2 Jan 15:04 UTC"), r.Sentence)
			if len(r.FactIDs) > 0 {
				a.stored(r.FactIDs[0])
			}
		}
		if len(rds) > 0 {
			a.stored(rds[0].FactIDs...)
		}
	case "vault_holdings":
		if v.snap.TotalFactID != nil {
			a.stored(*v.snap.TotalFactID)
		}
		for _, h := range v.snap.Holdings {
			var ids []int64
			for _, p := range []*int64{h.ValueFact, h.PriceAFact, h.PriceBFact} {
				if p != nil {
					ids = append(ids, *p)
				}
			}
			a.stored(ids...)
			share := "unpriced"
			if h.Share != nil {
				share = reading.Display(*h.Share, "share")
			}
			a.say("%s: %s tokens, %s of the vault, flag %s.", h.Symbol, reading.Display(h.Amount, "tokens"), share, h.Flag)
		}
	case "price_history":
		label, err := needMint()
		if err != nil {
			return ToolAnswer{}, err
		}
		id, err := coinID(mint)
		if err != nil {
			return ToolAnswer{}, err
		}
		days := 30
		if d, ok := args["days"].(float64); ok && d > 30 {
			days = 365
		}
		pts, err := t.CG.MarketChart(ctx, id, mint, label, days)
		if err != nil {
			return ToolAnswer{}, err
		}
		if len(pts) == 0 {
			return ToolAnswer{}, &ToolRefused{"CoinGecko returned no prices for this token."}
		}
		last := pts[len(pts)-1]
		a.draft(last.Price)
		for _, back := range []int{7, 30} {
			if len(pts) > back {
				p := pts[len(pts)-1-back]
				a.draft(p.Price)
				if p.Price.Value != nil && last.Price.Value != nil && *p.Price.Value > 0 {
					ch := *last.Price.Value / *p.Price.Value - 1
					a.derived(fmt.Sprintf("price_change_%dd", back), fmt.Sprintf("%s %d-day change", label, back), mint, label, "share", ch,
						"latest close ÷ close then − 1", fmt.Sprintf("%s ÷ %s − 1", reading.Display(*last.Price.Value, "usd"), reading.Display(*p.Price.Value, "usd")),
						last.At)
				}
			}
		}
		a.say("%s: %d daily closes.", label, len(pts))
	case "token_pools":
		label, err := needMint()
		if err != nil {
			return ToolAnswer{}, err
		}
		pools, err := t.CG.TokenPools(ctx, mint, label)
		if err != nil {
			return ToolAnswer{}, err
		}
		for i, p := range pools {
			if i >= 5 {
				break
			}
			a.draft(p.Reserve)
			a.draft(p.Volume24h)
			a.say("Pool %s (%s).", p.Address, p.Name)
		}
	case "pool_trades":
		pool := argString(args, "pool")
		if !t.poolOfVault(ctx, v, pool) {
			return ToolAnswer{}, &ToolRefused{"That pool does not trade a token in the team's vault."}
		}
		trades, err := t.CG.PoolTrades(ctx, pool, "pool "+short(pool))
		if err != nil {
			return ToolAnswer{}, err
		}
		buys, sells := 0, 0
		for i, tr := range trades {
			if tr.Kind == "buy" {
				buys++
			} else {
				sells++
			}
			if i < 10 {
				a.draft(tr.USD)
			}
		}
		a.say("%d recent trades: %d buys, %d sells.", len(trades), buys, sells)
	case "token_info":
		label, err := needMint()
		if err != nil {
			return ToolAnswer{}, err
		}
		info, err := t.CG.TokenInfo(ctx, mint, label)
		if err != nil {
			return ToolAnswer{}, err
		}
		for _, d := range info.Drafts {
			a.draft(d)
		}
		a.say("%s: mint authority %s, freeze authority %s.", label, info.MintAuthority, info.FreezeAuthority)
	case "top_holders":
		label, err := needMint()
		if err != nil {
			return ToolAnswer{}, err
		}
		hs, err := t.CG.TopHolders(ctx, mint, label)
		if err != nil {
			return ToolAnswer{}, err
		}
		for i, h := range hs {
			if i >= 10 {
				break
			}
			a.draft(h.Share)
		}
		a.say("%s: %d largest holders read.", label, min(len(hs), 10))
	case "coin_insights":
		label, err := needMint()
		if err != nil {
			return ToolAnswer{}, err
		}
		id, err := coinID(mint)
		if err != nil {
			return ToolAnswer{}, err
		}
		ins, err := t.CG.Insights(ctx, id, label)
		if err != nil {
			return ToolAnswer{}, err
		}
		for i, n := range ins {
			if i >= 5 {
				break
			}
			a.draft(n.Text)
		}
		a.say("%s: %d dated notes.", label, len(ins))
	case "market_context":
		if mint != "" {
			if _, err := needMint(); err != nil {
				return ToolAnswer{}, err
			}
		}
		g, l, err := t.CG.GainersLosers(ctx)
		if err == nil {
			for i, m := range g {
				if i < 3 {
					a.draft(m.Change)
				}
			}
			for i, m := range l {
				if i < 3 {
					a.draft(m.Change)
				}
			}
		}
		cats, err2 := t.CG.Categories(ctx)
		if err2 == nil {
			for i, c := range cats {
				if i < 5 {
					a.draft(c.Change)
				}
			}
		}
		if err != nil && err2 != nil {
			return ToolAnswer{}, err
		}
		a.say("Top movers and sector changes over 24 hours.")
	case "candidate_plans":
		if sc.RunID == nil {
			return ToolAnswer{}, &ToolRefused{"candidate_plans belongs to an investigation."}
		}
		ps, err := t.Store.Plans(ctx, sc.TeamID, *sc.RunID)
		if err != nil {
			return ToolAnswer{}, err
		}
		a.out.Plans = ps
		for _, p := range ps {
			a.stored(p.FactIDs...)
			state := "within the caps"
			if !p.WithinCaps {
				state = "outside the caps"
			}
			a.say("Plan %s (plan_id %d), %s: %s", p.Label, p.ID, state, p.Sentence)
		}
		if len(ps) == 0 {
			a.say("No plan fits: code found no trade within the caps.")
		}
	default:
		return ToolAnswer{}, &ToolRefused{fmt.Sprintf("There is no tool called %q.", name)}
	}
	return a.finish(), nil
}

func (a *answer) derived(name, label, subject, subjectLabel, unit string, v float64, formula, worked string, at time.Time) {
	sc := store.Scope{TeamID: a.sc.TeamID}
	if a.sc.RunID != nil {
		sc.RunID = *a.sc.RunID
	}
	id, err := a.t.Store.AddDerived(a.ctx, sc, store.Derived{Name: name, Label: label, Subject: subject, SubjectLabel: subjectLabel,
		Unit: unit, Value: &v, Formula: formula, Worked: worked, At: at})
	if err != nil {
		return
	}
	a.out.Facts = append(a.out.Facts, ToolFact{ID: id, Name: name, Label: label, Subject: subject, Value: &v, Unit: unit,
		Display: reading.Display(v, unit), AsOf: at})
}

func (t *Tools) poolOfVault(ctx context.Context, v vaultView, pool string) bool {
	if pool == "" {
		return false
	}
	for _, p := range v.inputs.Pools {
		if p.Address == pool {
			return true
		}
	}
	for m := range v.label {
		ps, err := t.CG.TokenPools(ctx, m, v.label[m])
		if err != nil {
			continue
		}
		for _, p := range ps {
			if p.Address == pool {
				return true
			}
		}
	}
	return false
}

func clauseOf(l store.Line) string {
	if strings.TrimSpace(l.Sentence) != "" {
		return l.Sentence
	}
	return reading.Clause(l.Metric, l.Op, l.Threshold, l.Unit)
}

func short(a string) string {
	if len(a) <= 8 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
}

// IsRefused reports whether err is a tool refusal.
func IsRefused(err error) bool {
	var r *ToolRefused
	return errors.As(err, &r)
}
