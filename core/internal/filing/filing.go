// Package filing is the proposal station (F9, F10, F23): for each plan an
// investigation chose, it builds the fix (a Jupiter swap from the vault,
// found by the route ladder in swap.go, or else the transfer from the vault
// to the team's trading account), asks the proposer sidecar for the Squads
// filing, runs
// the four checks on what came back (inner inspection, simulation, price
// against the plan's CoinGecko price fact, outer inspection with the
// propose-only rule), and only when all four pass signs it with the team's
// agent key (opened from its sealed row at that moment) and sends it. Then
// it polls the proposal's Squads state until the signers approve and
// execute it, reject or cancel it, or it expires; an executed proposal
// triggers a post-execution check (the clause is checked again).
//
// The agent proposes and nothing else: it never approves, executes or
// cancels in Squads. Cancel in Mandate means stop tracking.
package filing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/proposal"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// Environment and settings the station reads.
const (
	ProposeEnv         = "MANDATE_PROPOSE"      // "on" files; anything else stores not_filed
	ProposerURLEnv     = "MANDATE_PROPOSER_URL" // the sidecar
	DefaultProposerURL = "http://proposer:7070"

	// SettingTradingAccount is the team setting naming the wallet the
	// vault's tokens are moved to (cut 1: the swap is left to the signers).
	SettingTradingAccount = "trading_account"
	// SettingExpiryHours overrides DefaultExpiryHours for a team.
	SettingExpiryHours = "expiry_hours"
	DefaultExpiryHours = 72
	// DefaultMaxProposals is used when max_proposals_per_day cannot be read.
	DefaultMaxProposals = 2

	// FilingOff is the not-filed reason when MANDATE_PROPOSE is not on.
	FilingOff = "Proposing is switched off in Controls."
)

// ErrNotOpen is returned by Cancel and Recheck for a proposal Mandate no
// longer tracks.
var ErrNotOpen = errors.New("filing: the proposal is not open")

// Chain is what the station needs from the RPC; *wallet.Client (from
// vault.NewClient) satisfies it.
type Chain interface {
	vault.Caller
	guard.Simulator
	tableReader
	statuser
	SendTransaction(ctx context.Context, tx []byte) (wallet.Signature, error)
}

// Proposer is the sidecar; *proposal.Proposer satisfies it.
type Proposer interface {
	Build(ctx context.Context, multisig wallet.PublicKey, vaultIndex uint8, creator wallet.PublicKey, inner *wallet.Message) (*proposal.BuildReply, error)
	BuildSplit(ctx context.Context, multisig wallet.PublicKey, vaultIndex uint8, creator wallet.PublicKey, inner *wallet.Message) (*proposal.BuildReply, error)
	Status(ctx context.Context, multisig wallet.PublicKey, index uint64) (*proposal.StatusReply, error)
}

// Filer is the station's configuration.
type Filer struct {
	Store    *store.Store
	Proposer Proposer
	// On reports whether filing is on (MANDATE_PROPOSE=on and not replay),
	// read at each use. nil is off.
	On func() bool
	// Chain opens the RPC client, read at each use (the URL is never logged).
	Chain func() (Chain, error)
	// SealKey derives the key that opens the sealed agent keys.
	SealKey func() (keystore.Key, error)
	// PostCheck runs the post-execution check for a team (check.Runner.Run
	// with trigger "post_execution").
	PostCheck func(ctx context.Context, team store.Team) error
	Now       func() time.Time
	// Jupiter routes swap fixes; nil files every fix as a transfer.
	Jupiter *jupiter.Client
	// MaxTxSize overrides the 1,232 byte packet limit the ladder fits
	// filings to (tests only); 0 is the limit.
	MaxTxSize int
	// ConfirmWait bounds the wait for a split filing's first transaction
	// to land before the second is sent; 0 is 60 s.
	ConfirmWait time.Duration
}

// Outcome is what happened to one plan or one tracked proposal.
type Outcome struct {
	TeamID     int64  `json:"team_id"`
	BreachID   int64  `json:"breach_id"`
	ProposalID int64  `json:"proposal_id"` // 0 when nothing was stored
	Status     string `json:"status"`      // proposal status, or "skipped" / "waiting"
	Sentence   string `json:"sentence"`
}

func (f *Filer) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

func (f *Filer) on() bool { return f.On != nil && f.On() }

// Tick files every ready plan and polls every tracked proposal. Errors on
// one item do not stop the others; the first is returned.
func (f *Filer) Tick(ctx context.Context) ([]Outcome, error) {
	filed, err1 := f.FileReady(ctx, 0)
	polled, err2 := f.Poll(ctx, 0)
	return append(filed, polled...), errors.Join(err1, err2)
}

// FileReady takes every plan waiting to be filed (station.ReadyToFile);
// teamID 0 means every team.
func (f *Filer) FileReady(ctx context.Context, teamID int64) ([]Outcome, error) {
	plans, err := station.ReadyToFile(ctx, f.Store, teamID)
	if err != nil {
		return nil, err
	}
	var out []Outcome
	var errs []error
	for _, rp := range plans {
		if teamID == 0 && f.Store.IsFrozen(rp.TeamID) {
			continue // the sample team's fix is its story's (internal/sample)
		}
		o, err := f.File(ctx, rp)
		if err != nil {
			errs = append(errs, fmt.Errorf("breach %d: %w", rp.BreachID, err))
			continue
		}
		out = append(out, o)
	}
	return out, errors.Join(errs...)
}

// draft is the proposal's words, written before anything is filed.
type draft struct {
	team      store.Team
	treasury  store.Treasury
	breach    store.BreachRow
	title     string
	reason    string
	ifIgnored string
	evidence  []int64
	expires   time.Time
	// fix is what the fix does, stored beside the proposal.
	fix store.ProposalFix
	// transferTitle is the title when the fix ends as a transfer.
	transferTitle string
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func addID(ids []int64, id int64) []int64 {
	for _, x := range ids {
		if x == id {
			return ids
		}
	}
	return append(ids, id)
}

func (f *Filer) draft(ctx context.Context, rp station.ReadyPlan) (*draft, error) {
	d := &draft{}
	var err error
	if d.team, err = f.Store.Team(ctx, rp.TeamID); err != nil {
		return nil, err
	}
	if d.treasury, err = f.Store.TreasuryOf(ctx, rp.TeamID); err != nil {
		return nil, err
	}
	if d.breach, err = f.Store.Breach(ctx, rp.TeamID, rp.BreachID); err != nil {
		return nil, err
	}
	line, err := f.Store.LineByID(ctx, rp.TeamID, rp.LineID)
	if err != nil {
		return nil, err
	}
	p := rp.Plan
	sym := p.SellSymbol
	if sym == "" {
		sym = "tokens"
	}
	amount := guard.FormatAmount(uint64(math.Round(p.SellAmount*1e6)), 6)
	d.title = clip(fmt.Sprintf("Move %s %s from the vault to the trading account (plan %s)", amount, sym, p.Label), 200)
	d.transferTitle = d.title
	reason := p.Sentence
	if strings.TrimSpace(reason) == "" {
		reason = fmt.Sprintf("Investigation %d chose plan %s to bring §%d back inside its limit.", rp.RunID, p.Label, line.Number)
	}
	d.reason = clip(reason, 600)
	d.ifIgnored = fmt.Sprintf("If nobody acts, §%d stays breached and Mandate keeps checking it every hour.", line.Number)
	d.evidence = append([]int64{}, p.FactIDs...)
	if fact, err := f.Store.PriceFact(ctx, rp.TeamID, p.SellMint, p.FactIDs); err == nil {
		d.evidence = addID(d.evidence, fact.ID)
	}
	if len(d.evidence) == 0 {
		return nil, errors.New("filing: the plan cites no facts, so no proposal can be written for it")
	}
	hours := DefaultExpiryHours
	if _, _, err := f.Store.Setting(ctx, rp.TeamID, SettingExpiryHours, &hours); err != nil || hours <= 0 {
		hours = DefaultExpiryHours
	}
	d.expires = f.now().Add(time.Duration(hours) * time.Hour)
	return d, nil
}

func i64p(v int64) *int64 { return &v }

func (d *draft) in(rp station.ReadyPlan, status, notFiled string) store.ProposalIn {
	return store.ProposalIn{RunID: i64p(rp.RunID), PlanID: i64p(rp.Plan.ID), BreachID: i64p(rp.BreachID), TreasuryID: d.treasury.ID,
		Status: status, NotFiledReason: notFiled, Title: d.title, Reason: d.reason, IfIgnored: d.ifIgnored, Evidence: d.evidence,
		ExpiresAt: d.expires}
}

// notFiled stores a proposal that was not filed, with its reason, and ends
// the breach's path there (exit not_filed).
func (f *Filer) notFiled(ctx context.Context, rp station.ReadyPlan, d *draft, in store.ProposalIn, reason string, results []guard.Result, priceFact ...int64) (Outcome, error) {
	if in.Status == "" {
		in.Status = "not_filed"
	}
	in.NotFiledReason = reason
	id, err := f.Store.InsertProposal(ctx, rp.TeamID, in)
	if err != nil {
		return Outcome{}, err
	}
	if d.fix.Kind != "" && d.fix.RungReason == "" && d.fix.Rung == "" {
		d.fix.RungReason = "Mandate did not look for a swap. " + reason
	}
	if err := f.saveFix(ctx, rp.TeamID, id, d); err != nil {
		return Outcome{}, err
	}
	if err := f.saveResults(ctx, rp.TeamID, id, results, priceFact...); err != nil {
		return Outcome{}, err
	}
	kind := "not_filed"
	if in.Status == "guard_failed" {
		kind = "guard_failed"
	}
	if err := f.Store.AddProposalEvent(ctx, rp.TeamID, id, kind, "system", map[string]any{"reason": reason}); err != nil {
		return Outcome{}, err
	}
	sentence := "The fix was not proposed. " + reason
	if err := f.Store.AddDecision(ctx, rp.TeamID, store.DecisionIn{BreachID: i64p(rp.BreachID), RunID: i64p(rp.RunID), ProposalID: &id,
		Kind: "not_filed", Sentence: sentence, Detail: map[string]any{"status": in.Status}}); err != nil {
		return Outcome{}, err
	}
	_, _ = f.Store.Emit(ctx, rp.TeamID, "proposal", fmt.Sprintf("proposal:%d", id), sentence)
	if err := f.Store.SetBreachStation(ctx, rp.TeamID, rp.BreachID, d.breach.Station, "done", "not_filed"); err != nil {
		return Outcome{}, err
	}
	return Outcome{TeamID: rp.TeamID, BreachID: rp.BreachID, ProposalID: id, Status: in.Status, Sentence: sentence}, nil
}

func (f *Filer) saveFix(ctx context.Context, teamID, proposalID int64, d *draft) error {
	if d.fix.Kind == "" {
		return nil
	}
	if len(d.fix.Ladder) == 0 {
		d.fix.Ladder = ladderJSON(nil)
	}
	return f.Store.SetProposalFix(ctx, teamID, proposalID, d.fix)
}

func (f *Filer) saveResults(ctx context.Context, teamID, proposalID int64, rs []guard.Result, priceFacts ...int64) error {
	for _, r := range rs {
		var facts []int64
		if r.Step == guard.StepPrice {
			for _, id := range priceFacts {
				if id > 0 {
					facts = append(facts, id)
				}
			}
		}
		if err := f.Store.AddGuardResult(ctx, teamID, proposalID, store.GuardResultIn{Step: r.Step, OK: r.OK, Reason: r.Reason,
			Sentence: r.Sentence, Detail: r.Detail, FactIDs: facts}); err != nil {
			return err
		}
	}
	return nil
}

func failing(rs []guard.Result) string {
	for _, r := range rs {
		if !r.OK {
			return r.Sentence
		}
	}
	return "Not every check ran."
}

// File takes one ready plan. A pause or the daily limit files nothing and
// stores nothing (the plan waits); everything else ends in a stored
// proposal. An error means nothing was stored and the plan is tried again.
func (f *Filer) File(ctx context.Context, rp station.ReadyPlan) (Outcome, error) {
	skip := func(status, s string) (Outcome, error) {
		return Outcome{TeamID: rp.TeamID, BreachID: rp.BreachID, Status: status, Sentence: s}, nil
	}
	if halted, why := f.Store.Halted(ctx, rp.TeamID, "propose"); halted {
		return skip("skipped", why+" Nothing was proposed.")
	}
	max := DefaultMaxProposals
	if _, _, err := f.Store.Setting(ctx, rp.TeamID, "max_proposals_per_day", &max); err != nil {
		max = DefaultMaxProposals
	}
	sent, err := f.Store.ProposalsSentToday(ctx, rp.TeamID)
	if err != nil {
		return Outcome{}, err
	}
	if sent >= max {
		return skip("waiting", fmt.Sprintf("Today's limit of %d proposals is reached; the plan waits until tomorrow.", max))
	}
	d, err := f.draft(ctx, rp)
	if err != nil {
		return Outcome{}, err
	}
	d.fix = f.plannedFix(rp.Plan)
	if d.fix.Kind == "swap" {
		d.title = swapTitle(rp.Plan.SellAmount, rp.Plan.SellSymbol, d.fix.BuySymbol, nil)
	}
	if !f.on() {
		return f.notFiled(ctx, rp, d, d.in(rp, "not_filed", ""), FilingOff, nil)
	}
	p := rp.Plan

	// The agent key, the vault and the trading account (needed only when
	// the fix ends as a transfer).
	keyRow, err := f.Store.AgentKey(ctx, rp.TeamID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && keyRow.Pubkey == "") {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "This team has no agent key, so Mandate has nothing to sign the fix with.", nil)
	}
	if err != nil {
		return Outcome{}, err
	}
	agent, err := wallet.ParsePublicKey(keyRow.Pubkey)
	if err != nil {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The team's agent key is not a valid address.", nil)
	}
	var trading string
	if _, _, err := f.Store.Setting(ctx, rp.TeamID, SettingTradingAccount, &trading); err != nil && !errors.Is(err, store.ErrNotFound) {
		return Outcome{}, err
	}
	multisig, err := wallet.ParsePublicKey(d.treasury.Multisig)
	if err != nil {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The team's multisig is not a valid address.", nil)
	}
	if d.treasury.VaultIndex < 0 || d.treasury.VaultIndex > 255 {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The team's vault index is out of range.", nil)
	}
	vaultIndex := uint8(d.treasury.VaultIndex)
	vaultKey, _, err := squads.VaultAddress(multisig, vaultIndex)
	if err != nil {
		return Outcome{}, err
	}

	// The chain: the multisig (the next transaction index, the agent's
	// membership) and the mint.
	chain, err := f.Chain()
	if err != nil {
		return Outcome{}, err
	}
	tr, err := vault.ReadTreasury(ctx, chain, multisig, vaultIndex, agent)
	if err != nil {
		return Outcome{}, err
	}
	switch tr.Status {
	case "ok":
	case "not_found":
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The multisig was not found on chain.", nil)
	case "agent_not_member":
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The agent's key is not a member of the multisig with the Propose permission, so it cannot file.", nil)
	default:
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The multisig could not be read as Squads v4.", nil)
	}
	mint, err := wallet.ParsePublicKey(p.SellMint)
	if err != nil {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The plan's token is not a valid mint address.", nil)
	}
	native := mint == wallet.WrappedSOL
	decimals, program := uint8(9), wallet.TokenProgram
	if !native {
		m, err := vault.ReadMint(ctx, chain, mint)
		if err != nil {
			return Outcome{}, err
		}
		if !m.Exists || !m.Initialized {
			return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The plan's token mint was not found on chain.", nil)
		}
		decimals = m.Decimals
		if m.Program == "token-2022" {
			program = wallet.Token2022Program
		}
	}
	raw := p.SellAmount * math.Pow10(int(decimals))
	if !(raw >= 1) || raw > math.MaxUint64/2 {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The plan's amount cannot be expressed in the token's units.", nil)
	}
	amount := uint64(math.Round(raw))
	index := tr.TransactionIndex + 1

	// A swap first, down the route ladder; with no route that fits, the
	// transfer below (rung five), with the ladder recorded on the fix.
	if d.fix.Kind == "swap" {
		out, done, err := f.fileSwap(ctx, rp, d, chain, keyRow, swapPlan{multisig: multisig, vault: vaultKey, agent: agent, vaultIndex: vaultIndex,
			index: index, sell: mint, sellProgram: program, sellDecimals: decimals, amount: amount})
		if done || err != nil {
			return out, err
		}
		d.title = d.transferTitle
	}

	dest, err := wallet.ParsePublicKey(strings.TrimSpace(trading))
	if err != nil {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "No trading account is set for this team, so the tokens have nowhere to go.", nil)
	}
	if dest == vaultKey || dest == multisig {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The trading account is the vault itself, so there is nothing to move.", nil)
	}
	t := guard.Transfer{Vault: vaultKey, Destination: dest, Symbol: p.SellSymbol, DestinationLabel: "the trading account",
		Decimals: decimals, Amount: amount}
	if native {
		t.Native = true
	} else {
		t.Mint, t.TokenProgram, t.CreateDestinationAccount = mint, program, true
	}
	inner, err := proposal.BuildTransferMessage(t, proposal.MessageOptions{})
	if err != nil {
		return f.notFiled(ctx, rp, d, d.in(rp, "", ""), "The transfer could not be built: "+err.Error(), nil)
	}
	spec := proposal.FilingSpec{Multisig: multisig, VaultIndex: vaultIndex, TransactionIndex: index, Agent: agent, Inner: inner}

	// The proposer's filing is untrusted: the four checks run on it.
	reply, err := f.Proposer.Build(ctx, multisig, vaultIndex, agent, inner)
	if err != nil {
		return Outcome{}, err
	}
	outer, derr := reply.Transaction()
	price := guard.PriceInput{Amount: t.Amount, Decimals: t.Decimals, Symbol: p.SellSymbol, SellUSD: p.SellUSD, PriceSource: "CoinGecko"}
	var priceFact int64
	if fact, err := f.Store.PriceFact(ctx, rp.TeamID, p.SellMint, p.FactIDs); err == nil && fact.Value != nil {
		price.PriceUSD, price.FactIDs, priceFact = *fact.Value, []int64{fact.ID}, fact.ID
	}
	results := guard.Run(ctx, guard.Input{Transfer: t, Inner: inner, Outer: outer, Filing: spec.GuardFiling(0), Price: price, Sim: chain})
	if derr != nil && len(results) == 4 {
		results[3] = guard.Result{Step: guard.StepOuter, Reason: guard.RefuseMessageMismatch,
			Sentence: "The fix to propose could not be read as a Solana transaction.", Detail: map[string]any{}}
	}
	in := d.draftedIn(rp, inner, multisig, index)
	if !guard.AllOK(results) {
		in.Status = "guard_failed"
		return f.notFiled(ctx, rp, d, in, failing(results), results, priceFact)
	}
	return f.fileChecked(ctx, rp, d, in, results, []int64{priceFact}, keyRow, agent, index, func(signer proposal.Signer) (filedTx, error) {
		signed, _, err := proposal.SignFiling(&proposal.Filing{Tx: outer}, inner, spec, 0, signer)
		if err != nil {
			return filedTx{}, errors.New("Mandate could not sign the fix to propose it.")
		}
		sig, err := chain.SendTransaction(ctx, signed.Serialize())
		if err != nil {
			return filedTx{}, errors.New("Solana did not accept the proposed fix.")
		}
		return filedTx{outer: signed.Serialize(), sig: sig}, nil
	})
}

// draftedIn is the proposal row for a built fix, before the checks' verdict.
func (d *draft) draftedIn(rp station.ReadyPlan, inner *wallet.Message, multisig wallet.PublicKey, index uint64) store.ProposalIn {
	ta, _, _ := squads.TransactionAddress(multisig, index)
	pa, _, _ := squads.ProposalAddress(multisig, index)
	in := d.in(rp, "drafted", "")
	in.InnerMessage, in.InnerHash = inner.Serialize(), proposal.InnerHash(inner)
	in.TransactionIndex = i64p(int64(index))
	in.SquadsTransaction, in.SquadsProposal = ta.String(), pa.String()
	return in
}

// filedTx is what signing and sending a filing produced.
type filedTx struct {
	outer []byte
	sig   wallet.Signature
	extra map[string]any // the filed event's extra detail
}

// fileChecked stores a proposal whose four checks all passed, then signs
// it with the team's key and sends it (send does both, for one transaction
// or a split pair).
func (f *Filer) fileChecked(ctx context.Context, rp station.ReadyPlan, d *draft, in store.ProposalIn, results []guard.Result, priceFacts []int64,
	keyRow store.AgentKeyRow, agent wallet.PublicKey, index uint64, send func(proposal.Signer) (filedTx, error)) (Outcome, error) {
	id, err := f.Store.InsertProposal(ctx, rp.TeamID, in)
	if err != nil {
		return Outcome{}, err
	}
	if err := f.saveFix(ctx, rp.TeamID, id, d); err != nil {
		return Outcome{}, err
	}
	if err := f.saveResults(ctx, rp.TeamID, id, results, priceFacts...); err != nil {
		return Outcome{}, err
	}
	_ = f.Store.AddProposalEvent(ctx, rp.TeamID, id, "checked", "system", map[string]any{"passed": 4})
	if err := f.Store.SetBreachStation(ctx, rp.TeamID, rp.BreachID, "guarded", "", ""); err != nil {
		return Outcome{}, err
	}
	fail := func(reason string) (Outcome, error) {
		if err := f.Store.SetProposalStatus(ctx, rp.TeamID, id, "failed", reason, []string{"drafted"}); err != nil {
			return Outcome{}, err
		}
		_ = f.Store.AddProposalEvent(ctx, rp.TeamID, id, "failed", "system", map[string]any{"reason": reason})
		sentence := "The fix passed its safety checks but was not proposed. " + reason
		_, _ = f.Store.Emit(ctx, rp.TeamID, "proposal", fmt.Sprintf("proposal:%d", id), sentence)
		if err := f.Store.SetBreachStation(ctx, rp.TeamID, rp.BreachID, "guarded", "failed", "failed"); err != nil {
			return Outcome{}, err
		}
		return Outcome{TeamID: rp.TeamID, BreachID: rp.BreachID, ProposalID: id, Status: "failed", Sentence: sentence}, nil
	}
	signer, err := f.openSigner(keyRow, agent)
	if err != nil {
		return fail(err.Error())
	}
	s, err := send(signer)
	if err != nil {
		return fail(err.Error())
	}
	if err := f.Store.SetProposalFiled(ctx, rp.TeamID, id, store.ProposalFiled{OuterTx: s.outer, Signature: s.sig.String(), At: f.now()}); err != nil {
		return Outcome{}, err
	}
	detail := map[string]any{"signature": s.sig.String(), "transaction_index": index}
	for k, v := range s.extra {
		detail[k] = v
	}
	_ = f.Store.AddProposalEvent(ctx, rp.TeamID, id, "filed", "agent", detail)
	sentence := fmt.Sprintf("The agent proposed the fix in Squads as transaction %d. It waits for the signers.", index)
	if err := f.Store.AddDecision(ctx, rp.TeamID, store.DecisionIn{BreachID: i64p(rp.BreachID), RunID: i64p(rp.RunID), ProposalID: &id,
		Kind: "proposed", Sentence: sentence, Detail: map[string]any{"transaction_index": index}}); err != nil {
		return Outcome{}, err
	}
	_, _ = f.Store.Emit(ctx, rp.TeamID, "proposal", fmt.Sprintf("proposal:%d", id), sentence)
	if err := f.Store.SetBreachStation(ctx, rp.TeamID, rp.BreachID, "proposed", "", ""); err != nil {
		return Outcome{}, err
	}
	return Outcome{TeamID: rp.TeamID, BreachID: rp.BreachID, ProposalID: id, Status: "filed", Sentence: sentence}, nil
}

// openSigner opens the team's sealed key now; it is dropped after use.
func (f *Filer) openSigner(row store.AgentKeyRow, agent wallet.PublicKey) (proposal.Signer, error) {
	if f.SealKey == nil {
		return nil, errors.New("The key that opens agent keys is not configured.")
	}
	k, err := f.SealKey()
	if err != nil {
		return nil, errors.New("The key that opens agent keys could not be read.")
	}
	ak, err := keystore.OpenAgent(k, keystore.Sealed{KeyID: row.KeyID, Bytes: row.Sealed})
	if err != nil {
		return nil, errors.New("The team's agent key could not be opened.")
	}
	s, err := AgentSigner(ak)
	if err != nil {
		return nil, err
	}
	if s.PublicKey() != agent {
		return nil, errors.New("The opened agent key does not match the team's agent address.")
	}
	return s, nil
}

// Poll reads the Squads state of every tracked proposal (teamID 0: every
// team's).
func (f *Filer) Poll(ctx context.Context, teamID int64) ([]Outcome, error) {
	ps, err := f.Store.TrackedProposals(ctx, teamID)
	if err != nil {
		return nil, err
	}
	var out []Outcome
	var errs []error
	for _, p := range ps {
		if teamID == 0 && f.Store.IsFrozen(p.TeamID) {
			continue
		}
		o, err := f.PollOne(ctx, p)
		if err != nil {
			errs = append(errs, fmt.Errorf("proposal %d: %w", p.ID, err))
			continue
		}
		out = append(out, o)
	}
	return out, errors.Join(errs...)
}

var tracked = []string{"filed", "approved"}

// PollOne reads one proposal's Squads state and moves it and its breach:
// approved → signed; executed → executed, then the post-execution check
// and checked_again; rejected or cancelled in Squads → closed; past its
// expiry while still waiting for votes → expired.
func (f *Filer) PollOne(ctx context.Context, p store.ProposalRow) (Outcome, error) {
	out := Outcome{TeamID: p.TeamID, ProposalID: p.ID, Status: p.Status}
	if p.BreachID != nil {
		out.BreachID = *p.BreachID
	}
	if p.TransactionIndex == nil || *p.TransactionIndex <= 0 {
		return out, errors.New("filing: a tracked proposal has no transaction index")
	}
	team, err := f.Store.Team(ctx, p.TeamID)
	if err != nil {
		return out, err
	}
	tr, err := f.Store.TreasuryOf(ctx, p.TeamID)
	if err != nil {
		return out, err
	}
	multisig, err := wallet.ParsePublicKey(tr.Multisig)
	if err != nil {
		return out, err
	}
	expired := !f.now().Before(p.ExpiresAt)
	st, err := f.Proposer.Status(ctx, multisig, uint64(*p.TransactionIndex))
	if err != nil {
		if expired && p.Status == "filed" {
			return f.expire(ctx, p, out, 0, 0)
		}
		return out, err
	}
	breach := func(station, status, exit string) error {
		if p.BreachID == nil {
			return nil
		}
		return f.Store.SetBreachStation(ctx, p.TeamID, *p.BreachID, station, status, exit)
	}
	emit := func(s string) {
		out.Sentence = s
		_, _ = f.Store.Emit(ctx, p.TeamID, "proposal", fmt.Sprintf("proposal:%d", p.ID), s)
	}
	if err := f.signatures(ctx, p, tr.Signers(), tr.Threshold, st.Approved); err != nil {
		return out, err
	}
	counts := store.ProposalChain{Approvals: st.Approvals, Rejections: st.Rejections}
	switch st.Status {
	case "approved":
		if p.Status == "approved" {
			_, err := f.Store.SetProposalChain(ctx, p.TeamID, p.ID, counts, tracked)
			return out, err
		}
		counts.Status = "approved"
		ok, err := f.Store.SetProposalChain(ctx, p.TeamID, p.ID, counts, []string{"filed"})
		if err != nil || !ok {
			return out, err
		}
		out.Status = "approved"
		_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "approved", "signer", map[string]any{"approvals": st.Approvals})
		emit(Approvals(st.Approvals, tr.Signers(), tr.Threshold, true) + " " + CarryOut)
		return out, breach("signed", "", "")
	case "executed":
		counts.Status, counts.ExecutedSignature = "executed", st.ExecutedSignature
		ok, err := f.Store.SetProposalChain(ctx, p.TeamID, p.ID, counts, tracked)
		if err != nil || !ok {
			return out, err
		}
		out.Status = "executed"
		detail := map[string]any{"approvals": st.Approvals}
		if st.ExecutedBy != nil {
			detail["by"] = *st.ExecutedBy
		}
		if st.ExecutedSignature != nil {
			detail["signature"] = *st.ExecutedSignature
		}
		_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "executed", "signer", detail)
		emit("A signer carried out the fix in Squads.")
		if err := breach("executed", "", ""); err != nil {
			return out, err
		}
		return out, f.checkAgain(ctx, team, p, &out)
	case "rejected", "cancelled":
		counts.Status = st.Status
		ok, err := f.Store.SetProposalChain(ctx, p.TeamID, p.ID, counts, tracked)
		if err != nil || !ok {
			return out, err
		}
		out.Status = st.Status
		_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, st.Status, "signer", map[string]any{"rejections": st.Rejections})
		emit(fmt.Sprintf("Proposal %d was %s by the signers in Squads.", p.ID, st.Status))
		return out, breach(stationOf(p.Status), "rejected", "rejected")
	}
	if expired && p.Status == "filed" {
		return f.expire(ctx, p, out, st.Approvals, st.Rejections)
	}
	_, err = f.Store.SetProposalChain(ctx, p.TeamID, p.ID, counts, tracked)
	return out, err
}

// CarryOut is who may carry out an approved fix: a member Squads gives the
// execute permission, which is not every signer.
const CarryOut = "A member who can carry out fixes in Squads can now do it."

// Approvals counts signers one way everywhere (copy deck, bug 1): "3 of
// your 5 signers approved. 3 were needed." done is the approved fix (past
// tense); otherwise the count so far. signers 0 (members not read) leaves
// out "of your N".
func Approvals(approvals, signers, threshold int, done bool) string {
	who := fmt.Sprintf("%d of your %d signers", approvals, signers)
	if signers <= 0 {
		who = fmt.Sprintf("%d %s", approvals, map[bool]string{true: "signer", false: "signers"}[approvals == 1])
	}
	if done {
		return fmt.Sprintf("%s approved. %d %s needed.", who, threshold, map[bool]string{true: "was", false: "were"}[threshold == 1])
	}
	verb := "have"
	if approvals == 1 {
		verb = "has"
	}
	return fmt.Sprintf("%s %s approved so far. %d %s needed.", who, verb, threshold, map[bool]string{true: "is", false: "are"}[threshold == 1])
}

// signatures records each signature Squads names that Mandate has not yet
// seen, as a "signed" event with the signer and which signature it is
// ("Signature 2 of 3"), at the time it was read. approved is the signers
// in the order Squads lists them; an empty list (an older sidecar) records
// nothing.
func (f *Filer) signatures(ctx context.Context, p store.ProposalRow, signers, threshold int, approved []string) error {
	if len(approved) == 0 {
		return nil
	}
	evs, err := f.Store.ProposalEvents(ctx, p.TeamID, p.ID)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range evs {
		var d struct {
			Member string `json:"member"`
		}
		if e.Kind == "signed" && json.Unmarshal(e.Detail, &d) == nil && d.Member != "" {
			seen[d.Member] = true
		}
	}
	for _, m := range approved {
		if seen[m] {
			continue
		}
		seen[m] = true
		n := len(seen)
		if err := f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "signed", "signer", map[string]any{"member": m, "n": n, "of": threshold}); err != nil {
			return err
		}
		_, _ = f.Store.Emit(ctx, p.TeamID, "proposal", fmt.Sprintf("proposal:%d", p.ID), Approvals(n, signers, threshold, false))
	}
	return nil
}

func stationOf(status string) string {
	if status == "approved" {
		return "signed"
	}
	return "proposed"
}

func (f *Filer) expire(ctx context.Context, p store.ProposalRow, out Outcome, approvals, rejections int) (Outcome, error) {
	ok, err := f.Store.SetProposalChain(ctx, p.TeamID, p.ID, store.ProposalChain{Status: "expired", Approvals: approvals, Rejections: rejections}, []string{"filed"})
	if err != nil || !ok {
		return out, err
	}
	out.Status = "expired"
	_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "expired", "system", map[string]any{"expires_at": p.ExpiresAt})
	out.Sentence = fmt.Sprintf("Proposal %d expired without enough votes; Mandate stopped tracking it.", p.ID)
	_, _ = f.Store.Emit(ctx, p.TeamID, "proposal", fmt.Sprintf("proposal:%d", p.ID), out.Sentence)
	if p.BreachID != nil {
		return out, f.Store.SetBreachStation(ctx, p.TeamID, *p.BreachID, "proposed", "done", "expired")
	}
	return out, nil
}

// checkAgain runs the post-execution check and moves the breach to
// checked_again.
func (f *Filer) checkAgain(ctx context.Context, team store.Team, p store.ProposalRow, out *Outcome) error {
	if f.PostCheck == nil {
		return errors.New("filing: no post-execution check is configured")
	}
	if err := f.PostCheck(ctx, team); err != nil {
		_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "check_failed", "system", map[string]any{})
		return fmt.Errorf("post-execution check: %w", err)
	}
	s := "The fix was carried out, so Mandate checked the rules again."
	_ = f.Store.SetProposalOutcome(ctx, p.TeamID, p.ID, map[string]any{"sentence": s, "checked_at": f.now()})
	_ = f.Store.AddProposalEvent(ctx, p.TeamID, p.ID, "checked_again", "system", map[string]any{})
	out.Sentence = s
	_, _ = f.Store.Emit(ctx, p.TeamID, "proposal", fmt.Sprintf("proposal:%d", p.ID), s)
	if p.BreachID != nil {
		return f.Store.SetBreachStation(ctx, p.TeamID, *p.BreachID, "checked_again", "done", "")
	}
	return nil
}

// Recheck polls an open proposal now, or runs the post-execution check
// again for an executed one.
func (f *Filer) Recheck(ctx context.Context, teamID, id int64) (Outcome, error) {
	p, err := f.Store.Proposal(ctx, teamID, id)
	if err != nil {
		return Outcome{}, err
	}
	switch p.Status {
	case "filed", "approved":
		return f.PollOne(ctx, p)
	case "executed":
		team, err := f.Store.Team(ctx, teamID)
		if err != nil {
			return Outcome{}, err
		}
		out := Outcome{TeamID: teamID, ProposalID: id, Status: p.Status}
		return out, f.checkAgain(ctx, team, p, &out)
	}
	return Outcome{}, ErrNotOpen
}

// Cancel stops tracking an open proposal and marks it cancelled in
// Mandate. Nothing is sent to Squads: the agent may only propose, so the
// proposal stays there until the signers act on it or it goes stale.
func (f *Filer) Cancel(ctx context.Context, teamID, id int64, by string) (Outcome, error) {
	p, err := f.Store.Proposal(ctx, teamID, id)
	if err != nil {
		return Outcome{}, err
	}
	if err := f.Store.SetProposalStatus(ctx, teamID, id, "cancelled", "", store.ProposalOpen); errors.Is(err, store.ErrNotFound) {
		return Outcome{}, ErrNotOpen
	} else if err != nil {
		return Outcome{}, err
	}
	_ = f.Store.AddProposalEvent(ctx, teamID, id, "cancelled", "operator", map[string]any{"by": by,
		"note": "Mandate stopped tracking it. Nothing was sent to Squads."})
	s := fmt.Sprintf("Proposal %d was cancelled in Mandate by %s. Nothing was sent to Squads; it stays there until the signers act on it.", id, by)
	_, _ = f.Store.Emit(ctx, teamID, "proposal", fmt.Sprintf("proposal:%d", id), s)
	out := Outcome{TeamID: teamID, ProposalID: id, Status: "cancelled", Sentence: s}
	if p.BreachID != nil {
		out.BreachID = *p.BreachID
		b, err := f.Store.Breach(ctx, teamID, *p.BreachID)
		if err != nil {
			return out, err
		}
		return out, f.Store.SetBreachStation(ctx, teamID, *p.BreachID, b.Station, "done", "skipped")
	}
	return out, nil
}
