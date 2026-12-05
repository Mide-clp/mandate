package filing

// Swap proposals (F10 after spike S3): the fix sells the over-weight token
// for USDC through a Jupiter route, inside the Squads vault transaction.
// The route ladder, in order, each rung tried only when the one before
// found no route or did not fit one 1,232 byte transaction:
//
//  1. max_accounts_40: a route of at most 40 accounts;
//  2. max_accounts_30: at most 30 (fewer hops, a little less out);
//  3. direct_routes: one pool only;
//  4. two_transactions: the smallest route found above, filed as two
//     transactions (create the vault transaction, then propose it);
//  5. transfer: no route fits, so the tokens move to the trading account
//     for the signers to sell (the transfer proposal from before S3).
//
// The core asks Jupiter, reads the route's lookup tables from the chain
// (never from Jupiter), compiles the vault message itself and measures the
// filing with the same encoder the outer check compares against. The
// proposer only wraps the message; its answer is checked byte for byte.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// Team settings for swaps.
const (
	// SettingSlippageBps is the slippage asked of Jupiter, in basis points.
	SettingSlippageBps = "swap_slippage_bps"
	DefaultSlippageBps = 50
	// SettingMaxPriceGap is the policy's tolerance for the swap price
	// check, in percent: the route's minimum received may be at most this
	// far below CoinGecko's value of what is sold (F9 check 3).
	SettingMaxPriceGap = "max_price_gap_pct"
	DefaultMaxPriceGap = 1.5
)

// The ladder's rungs, as stored in proposal_fix.rung.
const (
	RungMaxAccounts40 = "max_accounts_40"
	RungMaxAccounts30 = "max_accounts_30"
	RungDirect        = "direct_routes"
	RungSplit         = "two_transactions"
	RungTransfer      = "transfer"
)

// USDC is the default token bought.
var USDC = wallet.MustKey("EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v")

// dollarStables are bought tokens whose price may be taken as $1 when no
// CoinGecko fact for them is stored (said in the check's sentence).
var dollarStables = map[wallet.PublicKey]bool{
	USDC: true,
	wallet.MustKey("Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"): true, // USDT
}

// LadderStep is one rung tried, as stored in proposal_fix.ladder.
type LadderStep struct {
	Rung        string   `json:"rung"`
	Used        bool     `json:"used"`
	Why         string   `json:"why"`
	Bytes       int      `json:"bytes,omitempty"`
	Hops        int      `json:"hops,omitempty"`
	MinReceived *float64 `json:"min_received,omitempty"`
}

// swapPlan is what the ladder routes.
type swapPlan struct {
	multisig, vault, agent  wallet.PublicKey
	vaultIndex              uint8
	index                   uint64
	sell, buy               wallet.PublicKey
	sellProgram, buyProgram wallet.PublicKey
	sellDecimals            uint8
	buyDecimals             uint8
	amount                  uint64
	slippageBps             int
}

// swapRoute is the route the ladder chose.
type swapRoute struct {
	rung, why string
	quote     *jupiter.Quote
	inner     *wallet.Message
	tables    map[wallet.PublicKey][]wallet.PublicKey
	split     bool
	bytes     int
}

// tableReader reads lookup tables; *wallet.Client satisfies it.
type tableReader interface {
	GetAddressLookupTable(ctx context.Context, key wallet.PublicKey) ([]wallet.PublicKey, error)
}

func (f *Filer) sizeLimit() int {
	if f.MaxTxSize > 0 {
		return f.MaxTxSize
	}
	return proposal.MaxTransactionSize
}

func tokens(raw uint64, decimals uint8) *float64 {
	v := guard.TokenAmount(raw, decimals)
	return &v
}

func routeWhy(err error) string {
	var re *jupiter.RouteError
	switch {
	case errors.As(err, &re):
		return "Jupiter found no pools to sell through: " + strings.TrimSuffix(re.Message, ".") + "."
	case errors.Is(err, jupiter.ErrUnavailable):
		return "Jupiter did not answer."
	}
	return "Jupiter's answer could not be read."
}

// candidate is a route found on a rung that did not fit one transaction.
type candidate struct {
	rung  string
	quote *jupiter.Quote
	inner *wallet.Message
	tabs  map[wallet.PublicKey][]wallet.PublicKey
	bytes int
}

// findRoute walks the ladder's first four rungs; nil means none fits and
// the caller files the transfer (rung five). Every rung tried is in steps.
func (f *Filer) findRoute(ctx context.Context, chain tableReader, sp swapPlan) (*swapRoute, []LadderStep) {
	limit := f.sizeLimit()
	var steps []LadderStep
	var cands []candidate
	rungs := []struct {
		rung   string
		max    int
		direct bool
	}{{RungMaxAccounts40, 40, false}, {RungMaxAccounts30, 30, false}, {RungDirect, 40, true}}
	spec := func(inner *wallet.Message) proposal.FilingSpec {
		return proposal.FilingSpec{Multisig: sp.multisig, VaultIndex: sp.vaultIndex, TransactionIndex: sp.index, Agent: sp.agent, Inner: inner}
	}
	for _, r := range rungs {
		st := LadderStep{Rung: r.rung}
		q, err := f.Jupiter.Quote(ctx, jupiter.QuoteRequest{InputMint: sp.sell, OutputMint: sp.buy, Amount: sp.amount,
			SlippageBps: sp.slippageBps, MaxAccounts: r.max, OnlyDirectRoutes: r.direct})
		if err != nil {
			st.Why = routeWhy(err)
			steps = append(steps, st)
			continue
		}
		st.Hops, st.MinReceived = q.Hops, tokens(q.OtherAmountThreshold, sp.buyDecimals)
		sw, err := f.Jupiter.SwapInstructions(ctx, q, sp.vault)
		if err != nil {
			st.Why = routeWhy(err)
			steps = append(steps, st)
			continue
		}
		tabs := map[wallet.PublicKey][]wallet.PublicKey{}
		var list []wallet.LookupTable
		for _, t := range sw.Tables {
			addrs, err := chain.GetAddressLookupTable(ctx, t)
			if err != nil {
				break
			}
			tabs[t] = addrs
			list = append(list, wallet.LookupTable{Key: t, Addresses: addrs})
		}
		if len(list) != len(sw.Tables) {
			st.Why = "A lookup table the swap needs could not be read from Solana."
			steps = append(steps, st)
			continue
		}
		inner, err := proposal.BuildSwapMessage(sp.vault, sw.Instructions(), list, wallet.Hash{})
		if err != nil {
			st.Why = "The swap could not be built for the treasury: " + err.Error() + "."
			steps = append(steps, st)
			continue
		}
		size, err := proposal.FilingSize(spec(inner))
		if err != nil {
			st.Why = "The swap could not be put in a Squads transaction: " + err.Error() + "."
			steps = append(steps, st)
			continue
		}
		st.Bytes = size
		if size <= limit {
			st.Used = true
			st.Why = fmt.Sprintf("A swap through %d pools fits: the fix is %s bytes of %s.", q.Hops, group(size), group(limit))
			steps = append(steps, st)
			return &swapRoute{rung: r.rung, why: st.Why, quote: q, inner: inner, tables: tabs, bytes: size}, steps
		}
		st.Why = fmt.Sprintf("A swap through %d pools was found, but the fix would be %s bytes, over the %s byte limit.", q.Hops, group(size), group(limit))
		steps = append(steps, st)
		cands = append(cands, candidate{rung: r.rung, quote: q, inner: inner, tabs: tabs, bytes: size})
	}

	// Rung four: the smallest route found, create and propose apart.
	st := LadderStep{Rung: RungSplit}
	if len(cands) == 0 {
		st.Why = "No swap was found to split."
		return nil, append(steps, st)
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if c.bytes < best.bytes {
			best = c
		}
	}
	st.Hops, st.MinReceived = best.quote.Hops, tokens(best.quote.OtherAmountThreshold, sp.buyDecimals)
	sf, err := proposal.BuildSplitFiling(spec(best.inner))
	if err == nil && sf.CreateSize > limit {
		err = fmt.Errorf("the vault transaction alone is %s bytes", group(sf.CreateSize))
	}
	if err != nil {
		st.Why = fmt.Sprintf("The smallest swap (%s) does not fit even on its own: %s.", best.rung, strings.TrimPrefix(err.Error(), "proposal: "))
		return nil, append(steps, st)
	}
	st.Used, st.Bytes = true, sf.CreateSize
	st.Why = fmt.Sprintf("The %s swap is proposed in two transactions: creating it takes %s bytes and proposing it %s.", best.rung,
		group(sf.CreateSize), group(sf.ProposeSize))
	return &swapRoute{rung: RungSplit, why: st.Why, quote: best.quote, inner: best.inner, tables: best.tabs, split: true, bytes: sf.CreateSize},
		append(steps, st)
}

func group(n int) string { return guard.FormatAmount(uint64(n), 0) }

// fewTokens writes a whole-token amount for a title: whole from 1,000 up,
// else up to two decimals, rounded down (a minimum is never overstated).
func fewTokens(v float64) string {
	if v >= 1000 {
		return guard.FormatAmount(uint64(math.Floor(v)), 0)
	}
	return guard.FormatAmount(uint64(math.Floor(v*100)), 2)
}

// swapTitle is "Sell 3,790,000 ORBT for at least 153,960 USDC", or "Sell
// 3,790,000 ORBT for USDC" before a route is known.
func swapTitle(sellAmount float64, sellSym, buySym string, minReceived *float64) string {
	if sellSym == "" {
		sellSym = "tokens"
	}
	if buySym == "" {
		buySym = "USDC"
	}
	sell := fewTokens(sellAmount)
	if minReceived == nil {
		return clip(fmt.Sprintf("Sell %s %s for %s", sell, sellSym, buySym), 200)
	}
	return clip(fmt.Sprintf("Sell %s %s for at least %s %s", sell, sellSym, fewTokens(*minReceived), buySym), 200)
}

// plannedFix is the fix before any route is asked for: a swap when the
// plan is one and Jupiter is configured, else a transfer.
func (f *Filer) plannedFix(p store.PlanRow) store.ProposalFix {
	fix := store.ProposalFix{Kind: "transfer", SellMint: p.SellMint, SellSymbol: p.SellSymbol, BuyMint: p.BuyMint, BuySymbol: p.BuySymbol}
	if p.SellAmount > 0 {
		v := p.SellAmount
		fix.SellAmount = &v
	}
	if p.ExpectedOut > 0 {
		v := p.ExpectedOut
		fix.ExpectedOut = &v
	}
	if f.Jupiter != nil && (p.Kind == "swap" || p.Kind == "") {
		fix.Kind = "swap"
		if fix.BuyMint == "" {
			fix.BuyMint, fix.BuySymbol = USDC.String(), "USDC"
		}
		if fix.BuyMint == fix.SellMint {
			fix.Kind = "transfer"
		}
	}
	return fix
}

func ladderJSON(steps []LadderStep) json.RawMessage {
	if steps == nil {
		steps = []LadderStep{}
	}
	b, _ := json.Marshal(steps)
	return b
}

// statuser reads signature statuses; *wallet.Client satisfies it.
type statuser interface {
	GetSignatureStatuses(ctx context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error)
}

// waitLanded polls a signature until it lands, fails or the wait ends.
func (f *Filer) waitLanded(ctx context.Context, c statuser, sig wallet.Signature) error {
	wait := f.ConfirmWait
	if wait <= 0 {
		wait = 60 * time.Second
	}
	end := time.Now().Add(wait)
	for {
		st, err := c.GetSignatureStatuses(ctx, []wallet.Signature{sig})
		if err == nil && len(st) == 1 && st[0] != nil {
			if st[0].Failed() {
				return errors.New("The vault transaction landed with an error, so it was not proposed.")
			}
			if st[0].Landed() {
				return nil
			}
		}
		if time.Now().After(end) {
			return errors.New("The vault transaction did not land in time, so it was not proposed.")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// fileSwap routes and files a swap fix. done is false when no route fits
// (the ladder is recorded on d.fix, now a transfer, and the caller files
// the transfer); otherwise a proposal was stored, filed or refused.
func (f *Filer) fileSwap(ctx context.Context, rp station.ReadyPlan, d *draft, chain Chain, keyRow store.AgentKeyRow, sp swapPlan) (Outcome, bool, error) {
	p := rp.Plan
	buy, err := wallet.ParsePublicKey(d.fix.BuyMint)
	if err != nil {
		return f.notFiledDone(ctx, rp, d, "The plan's token to buy is not a valid mint address.")
	}
	sp.buy, sp.buyDecimals, sp.buyProgram = buy, 9, wallet.TokenProgram
	if buy != wallet.WrappedSOL {
		m, err := vault.ReadMint(ctx, chain, buy)
		if err != nil {
			return Outcome{}, true, err
		}
		if !m.Exists || !m.Initialized {
			return f.notFiledDone(ctx, rp, d, "The token to buy was not found on chain.")
		}
		sp.buyDecimals = m.Decimals
		if m.Program == "token-2022" {
			sp.buyProgram = wallet.Token2022Program
		}
	}
	sp.slippageBps = DefaultSlippageBps
	if _, _, err := f.Store.Setting(ctx, rp.TeamID, SettingSlippageBps, &sp.slippageBps); err != nil || sp.slippageBps <= 0 || sp.slippageBps > 1000 {
		sp.slippageBps = DefaultSlippageBps
	}

	route, steps := f.findRoute(ctx, chain, sp)
	if route == nil {
		why := "No swap fits in one Squads transaction, so the tokens move to the trading account for the signers to sell."
		steps = append(steps, LadderStep{Rung: RungTransfer, Used: true, Why: why})
		d.fix.Kind, d.fix.Rung, d.fix.RungReason, d.fix.Ladder, d.fix.MinReceived = "transfer", RungTransfer, why, ladderJSON(steps), nil
		return Outcome{}, false, nil
	}
	q := route.quote
	minTok := tokens(q.OtherAmountThreshold, sp.buyDecimals)
	d.fix.Rung, d.fix.RungReason, d.fix.Ladder, d.fix.MinReceived = route.rung, route.why, ladderJSON(steps), minTok
	d.fix.Route, _ = json.Marshal(map[string]any{"hops": q.Hops, "amms": q.Labels, "price_impact_pct": q.PriceImpactPct * 100,
		"slippage_bps": q.SlippageBps, "in_amount": q.InAmount, "out_amount": q.OutAmount, "other_amount_threshold": q.OtherAmountThreshold,
		"buy_decimals": sp.buyDecimals, "bytes": route.bytes, "split": route.split, "lookup_tables": len(route.tables)})
	d.title = swapTitle(p.SellAmount, p.SellSymbol, d.fix.BuySymbol, minTok)

	inner := route.inner
	spec := proposal.FilingSpec{Multisig: sp.multisig, VaultIndex: sp.vaultIndex, TransactionIndex: sp.index, Agent: sp.agent, Inner: inner}
	build := f.Proposer.Build
	if route.split {
		build = f.Proposer.BuildSplit
	}
	reply, err := build(ctx, sp.multisig, sp.vaultIndex, sp.agent, inner)
	if err != nil {
		return Outcome{}, true, err
	}
	outer, derr := reply.Transaction()
	var propose *wallet.Transaction
	if route.split && derr == nil {
		if propose, derr = reply.ProposeTransaction(); derr == nil && propose == nil {
			derr = errors.New("the proposer sent one transaction for a split filing")
		}
	}

	// The price check's inputs: CoinGecko's prices for both tokens, the
	// policy's tolerance.
	spi := guard.SwapPriceInput{SellAmount: sp.amount, SellDecimals: sp.sellDecimals, SellSymbol: p.SellSymbol, MinOut: q.OtherAmountThreshold,
		BuyDecimals: sp.buyDecimals, BuySymbol: d.fix.BuySymbol, PriceSource: "CoinGecko", MaxGap: DefaultMaxPriceGap / 100}
	var facts []int64
	if fact, err := f.Store.PriceFact(ctx, rp.TeamID, p.SellMint, p.FactIDs); err == nil && fact.Value != nil {
		spi.SellPriceUSD = *fact.Value
		facts = append(facts, fact.ID)
	}
	if fact, err := f.Store.PriceFact(ctx, rp.TeamID, d.fix.BuyMint, p.FactIDs); err == nil && fact.Value != nil {
		spi.BuyPriceUSD = *fact.Value
		facts = append(facts, fact.ID)
	} else if dollarStables[buy] {
		spi.BuyPriceUSD, spi.BuyPriceAssumed = 1, true
	}
	spi.FactIDs = facts
	gap := DefaultMaxPriceGap
	if _, _, err := f.Store.Setting(ctx, rp.TeamID, SettingMaxPriceGap, &gap); err == nil && gap > 0 && gap < 50 {
		spi.MaxGap = gap / 100
	}
	gs := guard.Swap{Vault: sp.vault, InputMint: sp.sell, OutputMint: buy, InputProgram: sp.sellProgram, OutputProgram: sp.buyProgram,
		InDecimals: sp.sellDecimals, OutDecimals: sp.buyDecimals, InAmount: sp.amount, MinOut: q.OtherAmountThreshold,
		InSymbol: p.SellSymbol, OutSymbol: d.fix.BuySymbol, Tables: route.tables}
	results := guard.Run(ctx, guard.Input{Swap: &gs, SwapPrice: spi, Inner: inner, Outer: outer, Propose: propose,
		Filing: spec.GuardFiling(0), Sim: chain})
	if derr != nil && len(results) == 4 {
		results[3] = guard.Result{Step: guard.StepOuter, Reason: guard.RefuseMessageMismatch,
			Sentence: "The fix to propose could not be read as Solana transactions.", Detail: map[string]any{}}
	}
	for _, r := range results {
		if r.Step == guard.StepPrice {
			d.fix.Price, _ = json.Marshal(map[string]any{"ok": r.OK, "sentence": r.Sentence, "figures": r.Detail})
		}
	}
	in := d.draftedIn(rp, inner, sp.multisig, sp.index)
	if !guard.AllOK(results) {
		in.Status = "guard_failed"
		out, err := f.notFiled(ctx, rp, d, in, failing(results), results, facts...)
		return out, true, err
	}
	out, err := f.fileChecked(ctx, rp, d, in, results, facts, keyRow, sp.agent, sp.index, func(signer proposal.Signer) (filedTx, error) {
		if !route.split {
			signed, _, err := proposal.SignFiling(&proposal.Filing{Tx: outer}, inner, spec, 0, signer)
			if err != nil {
				return filedTx{}, errors.New("Mandate could not sign the fix to propose it.")
			}
			sig, err := chain.SendTransaction(ctx, signed.Serialize())
			if err != nil {
				return filedTx{}, errors.New("Solana did not accept the proposed fix.")
			}
			return filedTx{outer: signed.Serialize(), sig: sig}, nil
		}
		t1, t2, _, err := proposal.SignSplitFiling(outer, propose, inner, spec, 0, signer)
		if err != nil {
			return filedTx{}, errors.New("Mandate could not sign the fix to propose it.")
		}
		sig1, err := chain.SendTransaction(ctx, t1.Serialize())
		if err != nil {
			return filedTx{}, errors.New("The chain did not take the vault transaction.")
		}
		if err := f.waitLanded(ctx, chain, sig1); err != nil {
			return filedTx{}, err
		}
		sig2, err := chain.SendTransaction(ctx, t2.Serialize())
		if err != nil {
			return filedTx{}, errors.New("The vault transaction was created, but the chain did not take its proposal.")
		}
		return filedTx{outer: t1.Serialize(), sig: sig1, extra: map[string]any{"split": true, "propose_signature": sig2.String()}}, nil
	})
	return out, true, err
}

func (f *Filer) notFiledDone(ctx context.Context, rp station.ReadyPlan, d *draft, reason string) (Outcome, bool, error) {
	out, err := f.notFiled(ctx, rp, d, d.in(rp, "", ""), reason, nil)
	return out, true, err
}

// SwapTitle is the title a swap fix is filed under, "Sell 3,790,000 ORBT
// for at least 153,960 USDC" (the sample team's story uses it too).
// FewTokens prints a token amount as the fix's title does: cut down, never
// rounded up ("19,315", "12.34"), so every screen says the same amount.
func FewTokens(v float64) string { return fewTokens(v) }

func SwapTitle(sellAmount float64, sellSym, buySym string, minReceived *float64) string {
	return swapTitle(sellAmount, sellSym, buySym, minReceived)
}
