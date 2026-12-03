package guard

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// RefuseRouteMismatch: the swap instruction sells another amount or token,
// pays somewhere else, or accepts less than the quote's minimum.
const RefuseRouteMismatch = "route_mismatch"

// Swap is the plan the vault message must carry when the fix is a swap:
// one Jupiter exact-in route selling InAmount of InputMint for at least
// MinOut of OutputMint, both in the vault's own token accounts.
type Swap struct {
	Vault                       wallet.PublicKey
	InputMint, OutputMint       wallet.PublicKey
	InputProgram, OutputProgram wallet.PublicKey // SPL Token or Token-2022 (wrapped SOL: SPL Token)
	InDecimals, OutDecimals     uint8
	InAmount                    uint64 // raw units sold
	MinOut                      uint64 // the quote's otherAmountThreshold, raw units
	InSymbol, OutSymbol         string
	// Tables are the message's lookup tables as read from the chain.
	Tables map[wallet.PublicKey][]wallet.PublicKey
}

// Validate refuses a swap plan the checks cannot judge.
func (s Swap) Validate() error {
	tok := func(p wallet.PublicKey) bool { return p == wallet.TokenProgram || p == wallet.Token2022Program }
	switch {
	case s.Vault.IsZero():
		return errors.New("guard: no vault")
	case s.InputMint.IsZero() || s.OutputMint.IsZero() || s.InputMint == s.OutputMint:
		return errors.New("guard: the swap needs two different mints")
	case s.InAmount == 0 || s.MinOut == 0:
		return errors.New("guard: zero amount")
	case !tok(s.InputProgram) || !tok(s.OutputProgram):
		return errors.New("guard: token program is neither SPL Token nor Token-2022")
	}
	return nil
}

// InputAccount and OutputAccount are the vault's own token accounts.
func (s Swap) InputAccount() (wallet.PublicKey, error) {
	return wallet.AssociatedTokenAddress(s.Vault, s.InputMint, s.InputProgram)
}

func (s Swap) OutputAccount() (wallet.PublicKey, error) {
	return wallet.AssociatedTokenAddress(s.Vault, s.OutputMint, s.OutputProgram)
}

func sym(s, mint string) string {
	if s != "" {
		return s
	}
	return "tokens of " + mint
}

// SellWords is "50,000 JUP"; MinWords is "11,223.23 USDC".
func (s Swap) SellWords() string {
	return FormatAmount(s.InAmount, s.InDecimals) + " " + sym(s.InSymbol, s.InputMint.String())
}

func (s Swap) MinWords() string {
	return wholeTokens(TokenAmount(s.MinOut, s.OutDecimals)) + " " + sym(s.OutSymbol, s.OutputMint.String())
}

// Jupiter v6 instructions the vault may run: the two exact-in routes.
var (
	jupSharedAccountsRoute = anchorDisc("shared_accounts_route")
	jupRoute               = anchorDisc("route")
)

func anchorDisc(name string) [8]byte {
	h := sha256.Sum256([]byte("global:" + name))
	var d [8]byte
	copy(d[:], h[:8])
	return d
}

// JupiterRoute is what the swap instruction says, read from its data and
// accounts.
type JupiterRoute struct {
	Variant         string // "shared_accounts_route" or "route"
	InAmount        uint64
	QuotedOut       uint64
	SlippageBps     uint16
	PlatformFeeBps  uint8
	MinOut          uint64 // QuotedOut less slippage, rounded down: what the program enforces
	Authority       wallet.PublicKey
	Source          wallet.PublicKey
	Destination     wallet.PublicKey
	SourceMint      wallet.PublicKey // zero for "route", which does not name it
	DestinationMint wallet.PublicKey
	PlatformFee     wallet.PublicKey // the program id when there is none
}

// DecodeJupiterRoute reads a Jupiter v6 exact-in route instruction. The
// data ends with in_amount u64, quoted_out_amount u64, slippage_bps u16 and
// platform_fee_bps u8 (programs/jupiter IDL, both route forms).
func DecodeJupiterRoute(ix wallet.Instruction) (*JupiterRoute, error) {
	if len(ix.Data) < 8+1+19 {
		return nil, errors.New("short Jupiter instruction")
	}
	var d [8]byte
	copy(d[:], ix.Data[:8])
	r := &JupiterRoute{}
	a := func(i int) wallet.PublicKey {
		if i < len(ix.Accounts) {
			return ix.Accounts[i].PubKey
		}
		return wallet.PublicKey{}
	}
	switch d {
	case jupSharedAccountsRoute:
		// token_program, program_authority, user_transfer_authority,
		// source_token_account, program_source, program_destination,
		// destination_token_account, source_mint, destination_mint,
		// platform_fee_account, token_2022_program, event_authority, program.
		if len(ix.Accounts) < 13 {
			return nil, errors.New("the shared-accounts route has too few accounts")
		}
		r.Variant = "shared_accounts_route"
		r.Authority, r.Source, r.Destination, r.SourceMint, r.DestinationMint, r.PlatformFee = a(2), a(3), a(6), a(7), a(8), a(9)
		if !ix.Accounts[2].IsSigner {
			return nil, errors.New("the route's authority is not a signer")
		}
	case jupRoute:
		// token_program, user_transfer_authority, user_source,
		// user_destination, destination_token_account (optional),
		// destination_mint, platform_fee_account, event_authority, program.
		if len(ix.Accounts) < 9 {
			return nil, errors.New("the route has too few accounts")
		}
		r.Variant = "route"
		r.Authority, r.Source, r.Destination, r.DestinationMint, r.PlatformFee = a(1), a(2), a(3), a(5), a(6)
		if dst := a(4); dst != ix.ProgramID && dst != r.Destination {
			return nil, errors.New("the route pays a destination account other than the user's")
		}
		if !ix.Accounts[1].IsSigner {
			return nil, errors.New("the route's authority is not a signer")
		}
	default:
		return nil, errors.New("not an exact-in Jupiter route")
	}
	t := ix.Data[len(ix.Data)-19:]
	r.InAmount = binary.LittleEndian.Uint64(t[0:8])
	r.QuotedOut = binary.LittleEndian.Uint64(t[8:16])
	r.SlippageBps = binary.LittleEndian.Uint16(t[16:18])
	r.PlatformFeeBps = t[18]
	if r.SlippageBps > 10000 {
		return nil, errors.New("slippage over 100%")
	}
	hi, lo := bits.Mul64(r.QuotedOut, uint64(10000-r.SlippageBps))
	r.MinOut, _ = bits.Div64(hi, lo, 10000)
	return r, nil
}

// CheckInnerSwap inspects the vault message of a swap fix (check 1). The
// allow-list is the Jupiter v6 program, SPL Token, Token-2022, Associated
// Token Account, and System for wrapping SOL into the vault's own account;
// anything else is refused. Beside the narrow rules here, the platform's
// inspector (wallet.Inspect, written for a wallet that swaps for itself)
// runs over every instruction with the vault as the wallet: no token or SOL
// may leave for an account the vault does not own, no authority change,
// no delegate, no close to anyone else.
func CheckInnerSwap(m *wallet.Message, s Swap) Result {
	refuse := func(reason, sentence string, d map[string]any) Result { return fail(StepInner, reason, sentence, d) }
	if m == nil {
		return refuse(RefuseInstruction, "There is no Squads transaction to check.", nil)
	}
	if err := s.Validate(); err != nil {
		return refuse(RefuseInstruction, "The plan is incomplete, so the swap cannot be checked.", map[string]any{"error": err.Error()})
	}
	if m.FeePayer() != s.Vault {
		return refuse(RefuseFeePayer, "The transaction is not paid for by the treasury.",
			map[string]any{"fee_payer": m.FeePayer().String(), "vault": s.Vault.String()})
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse(RefuseSigners, "The transaction needs a signature from someone other than the treasury.",
			map[string]any{"required_signers": m.Header.NumRequiredSignatures})
	}
	for _, l := range m.Lookups {
		if _, ok := s.Tables[l.Table]; !ok {
			return refuse(RefuseInstruction, "The transaction loads accounts from a lookup table that was not read from Solana.",
				map[string]any{"table": l.Table.String()})
		}
	}
	ixs, err := m.Decompile(s.Tables)
	if err != nil {
		return refuse(RefuseInstruction, "The transaction could not be read with its lookup tables.", map[string]any{"error": err.Error()})
	}
	src, err := s.InputAccount()
	var dst wallet.PublicKey
	if err == nil {
		dst, err = s.OutputAccount()
	}
	if err != nil {
		return refuse(RefuseInstruction, "The treasury's token accounts could not be worked out.", map[string]any{"error": err.Error()})
	}
	var route *JupiterRoute
	routes := 0
	for i, ix := range ixs {
		at := func(d map[string]any) map[string]any {
			if d == nil {
				d = map[string]any{}
			}
			d["instruction"], d["program"] = i, ix.ProgramID.String()
			return d
		}
		switch ix.ProgramID {
		case wallet.JupiterV6:
			if routes++; routes > 1 {
				return refuse(RefuseInstruction, "The transaction calls Jupiter more than once; a swap fix has one route.", at(nil))
			}
			r, err := DecodeJupiterRoute(ix)
			if err != nil {
				return refuse(RefuseInstruction, "The transaction calls Jupiter with something other than an exact-in route: "+err.Error()+".", at(nil))
			}
			route = r
			switch {
			case r.Authority != s.Vault:
				return refuse(RefuseRouteMismatch, "The route spends from an account the treasury does not sign for.", at(map[string]any{"authority": r.Authority.String()}))
			case !r.SourceMint.IsZero() && r.SourceMint != s.InputMint, r.DestinationMint != s.OutputMint:
				return refuse(RefuseRouteMismatch, "The route trades other tokens than the plan's.", at(map[string]any{"source_mint": r.SourceMint.String(),
					"destination_mint": r.DestinationMint.String()}))
			case r.Source != src:
				return refuse(RefuseRouteMismatch, "The route does not sell from the treasury's own account.", at(map[string]any{"source": r.Source.String(), "want_source": src.String()}))
			case r.Destination != dst:
				return refuse(RefuseTransferOut, fmt.Sprintf("The route pays %s to an account other than the treasury's own.", sym(s.OutSymbol, s.OutputMint.String())),
					at(map[string]any{"destination": r.Destination.String(), "want_destination": dst.String()}))
			case r.PlatformFeeBps != 0 || r.PlatformFee != wallet.JupiterV6:
				return refuse(RefuseTransferOut, "The route takes a platform fee, which Mandate never asks for.", at(map[string]any{"platform_fee_bps": r.PlatformFeeBps}))
			case r.InAmount != s.InAmount:
				return refuse(RefuseRouteMismatch, fmt.Sprintf("The route sells %s, not the planned %s.", FormatAmount(r.InAmount, s.InDecimals)+" "+sym(s.InSymbol, ""), s.SellWords()),
					at(map[string]any{"in_amount": r.InAmount, "want_in_amount": s.InAmount}))
			case r.MinOut+1 < s.MinOut:
				// The program enforces quoted less slippage, rounded down;
				// the quote's threshold rounds up, so one unit apart is the
				// same minimum.
				return refuse(RefuseRouteMismatch, fmt.Sprintf("The route accepts as little as %s, less than the quote's minimum of %s.",
					wholeTokens(TokenAmount(r.MinOut, s.OutDecimals))+" "+sym(s.OutSymbol, ""), s.MinWords()),
					at(map[string]any{"min_out_onchain": r.MinOut, "min_out_quote": s.MinOut}))
			}
		case wallet.TokenProgram, wallet.Token2022Program, wallet.AssociatedTokenProg:
		case wallet.SystemProgram:
			if s.InputMint != wallet.WrappedSOL && s.OutputMint != wallet.WrappedSOL {
				return refuse(RefuseTransferOut, "The transaction moves SOL, which a swap of two tokens does not need.", at(nil))
			}
		case wallet.ComputeBudgetProgram:
			return refuse(RefuseProgram, "The transaction carries a compute budget instruction, which does nothing inside a Squads transaction.", at(nil))
		default:
			return refuse(RefuseProgram, fmt.Sprintf("The transaction calls program %s, which a swap does not need.", ix.ProgramID), at(nil))
		}
	}
	if route == nil {
		return refuse(RefuseInstruction, "The transaction has no Jupiter route.", nil)
	}
	// Second gate: the platform's inspector with the vault as the wallet.
	// Looser than the rules above for Jupiter itself, stricter on every
	// setup and cleanup step; it can only add a refusal.
	if err := wallet.Inspect(&wallet.Transaction{Signatures: make([]wallet.Signature, 1), Message: *m}, s.Tables,
		wallet.Policy{Wallet: s.Vault, Jupiter: wallet.JupiterV6}); err != nil {
		d := map[string]any{"platform_inspector": err.Error()}
		reason, sentence := RefuseInstruction, "The transaction has a step a swap for the treasury does not need."
		var ie *wallet.InspectError
		if errors.As(err, &ie) {
			d["platform_reason"] = ie.Reason
			switch ie.Reason {
			case wallet.RefuseTransferOut, wallet.RefuseSweep, wallet.RefuseTip:
				reason, sentence = RefuseTransferOut, "The transaction would move SOL or tokens to an account the treasury does not own."
			case wallet.RefuseClose:
				reason, sentence = RefuseTransferOut, "The transaction would close a token account and send its rent away from the treasury."
			case wallet.RefuseAuthority:
				reason, sentence = RefuseAuthority, "The transaction would change who controls a token account."
			case wallet.RefuseDelegate:
				reason, sentence = RefuseAuthority, "The transaction would let someone else spend the treasury's tokens."
			case wallet.RefuseProgram:
				reason = RefuseProgram
			}
		}
		return refuse(reason, sentence, d)
	}
	d := map[string]any{"vault": s.Vault.String(), "input_mint": s.InputMint.String(), "output_mint": s.OutputMint.String(),
		"in_amount": s.InAmount, "min_out": s.MinOut, "min_out_onchain": route.MinOut, "quoted_out": route.QuotedOut,
		"slippage_bps": route.SlippageBps, "route": route.Variant, "instructions": len(ixs), "lookup_tables": len(m.Lookups),
		"source_account": src.String(), "destination_account": dst.String()}
	return pass(StepInner, fmt.Sprintf("The transaction sells %s through Jupiter for at least %s, paid into the treasury's own account, and does nothing else.",
		s.SellWords(), s.MinWords()), d)
}

// CheckSimulationSwap simulates the swap as the vault would run it (check
// 2). The RPC resolves the lookup tables itself. When it returns token
// balances, the vault's output account must gain at least the minimum.
func CheckSimulationSwap(ctx context.Context, sim Simulator, m *wallet.Message, s Swap, agent wallet.PublicKey) Result {
	refuse := func(sentence string, d map[string]any) Result {
		return fail(StepSimulation, RefuseSimulationFailed, sentence, d)
	}
	if sim == nil {
		return refuse("Mandate has no connection to Solana set up, so the transaction could not be test-run.", nil)
	}
	if m == nil {
		return refuse("There is no Squads transaction to test.", nil)
	}
	mode := SimVaultPays
	msg := *m
	res, err := simulateMsg(ctx, sim, &msg)
	if err == nil && !res.OK() && isFeeError(res) && !agent.IsZero() {
		if ixs, derr := m.Decompile(s.Tables); derr == nil {
			var tables []wallet.LookupTable
			for _, l := range m.Lookups {
				tables = append(tables, wallet.LookupTable{Key: l.Table, Addresses: s.Tables[l.Table]})
			}
			if tx, derr := wallet.Compile(agent, ixs, m.RecentBlockhash, tables); derr == nil {
				mode, msg = SimAgentPays, tx.Message
				res, err = simulateMsg(ctx, sim, &msg)
			}
		}
	}
	d := map[string]any{"mode": mode}
	if err != nil {
		d["error"] = err.Error()
		return refuse("The test run could not be done: Solana did not answer.", d)
	}
	d["units_consumed"], d["context_slot"], d["logs_tail"] = res.UnitsConsumed, res.ContextSlot, tail(res.Logs, 8)
	if !res.OK() {
		d["err"] = string(res.Err)
		return refuse("The swap fails in a test run, so it would fail for the signers too.", d)
	}
	got, known, why := swapGain(res, &msg, s)
	d["balances_returned"] = known
	if known {
		d["received"] = got
		if got < s.MinOut {
			d["want_at_least"] = s.MinOut
			return refuse(fmt.Sprintf("In the test run the treasury receives %s, less than the minimum of %s.",
				wholeTokens(TokenAmount(got, s.OutDecimals))+" "+sym(s.OutSymbol, ""), s.MinWords()), d)
		}
	} else {
		d["balances_note"] = why
	}
	who := "the treasury paying the fee"
	if mode == SimAgentPays {
		who = "the agent's key paying the fee in the test run, because the treasury holds no SOL"
	}
	return pass(StepSimulation, fmt.Sprintf("The swap succeeds in a test run, with %s.", who), d)
}

func simulateMsg(ctx context.Context, sim Simulator, m *wallet.Message) (*wallet.SimResult, error) {
	tx := &wallet.Transaction{Signatures: make([]wallet.Signature, m.Header.NumRequiredSignatures), Message: *m}
	return sim.SimulateTransaction(ctx, tx.Serialize(), wallet.SimOptions{SigVerify: false, ReplaceRecentBlockhash: true, Commitment: wallet.Confirmed})
}

func swapGain(r *wallet.SimResult, m *wallet.Message, s Swap) (uint64, bool, string) {
	if len(r.PostTokenBalances) == 0 {
		return 0, false, "the RPC returned no token balances"
	}
	dst, err := s.OutputAccount()
	if err != nil {
		return 0, false, err.Error()
	}
	keys, _, err := m.ResolveKeys(s.Tables)
	if err != nil {
		return 0, false, err.Error()
	}
	idx := -1
	for i, k := range keys {
		if k == dst {
			idx = i
		}
	}
	if idx < 0 {
		return 0, false, "the treasury's output account is not in the message"
	}
	amount := func(list []wallet.TokenBalance) uint64 {
		for _, b := range list {
			if b.AccountIndex == idx && b.Mint == s.OutputMint.String() {
				v, _ := strconv.ParseUint(b.Amount, 10, 64)
				return v
			}
		}
		return 0
	}
	return gain(amount(r.PostTokenBalances), amount(r.PreTokenBalances)), true, ""
}

// SwapPriceInput is what the swap price check compares: the route's
// minimum received against the CoinGecko value of what is sold.
type SwapPriceInput struct {
	SellAmount   uint64 // raw units sold
	SellDecimals uint8
	SellSymbol   string
	SellPriceUSD float64 // CoinGecko, per whole token
	MinOut       uint64  // raw units of the buy token
	BuyDecimals  uint8
	BuySymbol    string
	BuyPriceUSD  float64
	// BuyPriceAssumed: no CoinGecko fact for the buy token was stored, so
	// a dollar stablecoin's $1 is used; said in the sentence.
	BuyPriceAssumed bool
	PriceSource     string
	// MaxGap is the policy's tolerance as a fraction (0.015 for 1.5%); 0
	// uses DefaultMaxGap.
	MaxGap  float64
	FactIDs []int64
}

// CheckSwapPrice refuses a route whose minimum received is more than the
// tolerance below CoinGecko's value of the sell amount (check 3, swap). A
// minimum above CoinGecko's value passes: it is never worse for the vault.
func CheckSwapPrice(in SwapPriceInput) Result {
	maxGap := in.MaxGap
	if maxGap <= 0 {
		maxGap = DefaultMaxGap
	}
	src := in.PriceSource
	if src == "" {
		src = "CoinGecko"
	}
	sell, buy := sym(in.SellSymbol, "the sold token"), sym(in.BuySymbol, "the bought token")
	minTok := TokenAmount(in.MinOut, in.BuyDecimals)
	d := map[string]any{"sell_price_usd": in.SellPriceUSD, "buy_price_usd": in.BuyPriceUSD, "buy_price_assumed": in.BuyPriceAssumed,
		"min_received": in.MinOut, "min_received_tokens": minTok, "sell_amount": in.SellAmount, "sell_decimals": in.SellDecimals,
		"buy_decimals": in.BuyDecimals, "max_gap_pct": maxGap * 100, "price_source": src}
	if len(in.FactIDs) > 0 {
		d["fact_ids"] = in.FactIDs
	}
	bad := func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 }
	if bad(in.SellPriceUSD) {
		d["no_price"] = true
		return fail(StepPrice, RefusePriceGap, fmt.Sprintf("There is no %s price for %s, so the route's price cannot be checked.", src, sell), d)
	}
	if bad(in.BuyPriceUSD) {
		d["no_price"] = true
		return fail(StepPrice, RefusePriceGap, fmt.Sprintf("There is no %s price for %s, so the route's price cannot be checked.", src, buy), d)
	}
	if in.MinOut == 0 || in.SellAmount == 0 {
		return fail(StepPrice, RefusePriceGap, "The route has no amounts to check.", d)
	}
	sellWords := FormatAmount(in.SellAmount, in.SellDecimals) + " " + sell
	valueUSD := TokenAmount(in.SellAmount, in.SellDecimals) * in.SellPriceUSD
	implied := valueUSD / in.BuyPriceUSD
	shortfall := (implied - minTok) / implied
	d["value_usd"], d["implied_out_tokens"] = valueUSD, implied
	d["shortfall_pct"] = math.Round(shortfall*10000) / 100
	minWords := wholeTokens(minTok) + " " + buy
	assumed := ""
	if in.BuyPriceAssumed {
		assumed = fmt.Sprintf(", taking %s at $1", buy)
	}
	worth := fmt.Sprintf("%s's value of %s (%s at %s each%s)", src, sellWords, wholeTokens(implied)+" "+buy, FormatUSD(in.SellPriceUSD), assumed)
	limit := trimPct(maxGap * 100)
	switch {
	case shortfall > maxGap:
		return fail(StepPrice, RefusePriceGap, fmt.Sprintf("The route promises at least %s, %.1f%% below %s; the limit is %s%%.",
			minWords, shortfall*100, worth, limit), d)
	case shortfall <= 0:
		return pass(StepPrice, fmt.Sprintf("The route promises at least %s, no less than %s.", minWords, worth), d)
	}
	return pass(StepPrice, fmt.Sprintf("The route promises at least %s, %.1f%% below %s, within the %s%% limit.",
		minWords, shortfall*100, worth, limit), d)
}

// wholeTokens writes a token amount with grouping, whole from 1,000 up.
func wholeTokens(v float64) string {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return "an unknown amount of"
	case v >= 1000:
		return groupThousands(fmt.Sprintf("%.0f", math.Floor(v)))
	}
	return strconv.FormatFloat(math.Floor(v*100)/100, 'f', -1, 64)
}
