// Package guard holds the four checks the core runs before the agent key
// signs a Squads filing (F9). Each returns a Result with a stable refusal
// code and a plain sentence. The proposal is a transfer from the vault to
// one named account (cut 1), so the checks are written for exactly that:
//
//  1. inner inspection: the vault message moves one token (or SOL) from
//     the vault's own account to the configured destination, with only
//     compute budget beside it;
//  2. simulation of that message;
//  3. the transfer's USD value against the plan's, within 1.5%;
//  4. outer inspection (squads.go): the transaction the agent signs only
//     creates a vault transaction carrying exactly the inspected message,
//     and a proposal for the same index.
package guard

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Steps, as stored in guard_result.step.
const (
	StepInner      = "inner_inspection"
	StepSimulation = "simulation"
	StepPrice      = "price_check"
	StepOuter      = "outer_inspection"
)

// Refusal codes, as stored in guard_result.reason.
const (
	RefuseProgram          = "program"
	RefuseInstruction      = "instruction"
	RefuseTransferOut      = "transfer_out"
	RefuseAuthority        = "authority"
	RefuseSigners          = "signers"
	RefuseFeePayer         = "fee_payer"
	RefuseSimulationFailed = "simulation_failed"
	RefusePriceGap         = "price_gap"
	RefuseMessageMismatch  = "message_mismatch"
	RefuseIndexMismatch    = "index_mismatch"
	// RefuseAgentMayOnlyPropose: the agent's transaction calls a Squads
	// instruction other than vault_transaction_create and proposal_create.
	RefuseAgentMayOnlyPropose = "agent_may_only_propose"
)

// Result is one check's outcome. Reason is "" when OK.
type Result struct {
	Step     string         `json:"step"`
	OK       bool           `json:"ok"`
	Reason   string         `json:"reason"`
	Sentence string         `json:"sentence"`
	Detail   map[string]any `json:"detail"`
}

func pass(step, sentence string, detail map[string]any) Result {
	if detail == nil {
		detail = map[string]any{}
	}
	return Result{Step: step, OK: true, Sentence: sentence, Detail: detail}
}

func fail(step, reason, sentence string, detail map[string]any) Result {
	if detail == nil {
		detail = map[string]any{}
	}
	return Result{Step: step, OK: false, Reason: reason, Sentence: sentence, Detail: detail}
}

// Transfer is the plan the vault message must carry: one transfer of a
// token (or SOL) from the vault to the named account.
type Transfer struct {
	// Vault is the Squads vault PDA: the fee payer and the only signer of
	// the inner message.
	Vault wallet.PublicKey
	// Native is a SOL transfer by the System program; Mint, TokenProgram,
	// Source and DestinationAccount are then unused.
	Native       bool
	Mint         wallet.PublicKey
	TokenProgram wallet.PublicKey // SPL Token or Token-2022
	Decimals     uint8
	Amount       uint64 // raw units (lamports for SOL)
	// Source is the vault's token account; zero means the vault's
	// associated token account for Mint.
	Source wallet.PublicKey
	// Destination is the named account's owner (the trading wallet).
	Destination wallet.PublicKey
	// DestinationAccount is its token account; zero means its associated
	// token account for Mint.
	DestinationAccount wallet.PublicKey
	// CreateDestinationAccount allows one idempotent associated token
	// account create, paid by the vault, for exactly DestinationAccount.
	CreateDestinationAccount bool
	// MaxComputeUnitPrice caps SetComputeUnitPrice; 0 is no cap.
	MaxComputeUnitPrice uint64
	// Words for sentences.
	Symbol           string // "ORBT"
	DestinationLabel string // "the trading account"
}

// Validate refuses a plan the checks cannot judge.
func (t Transfer) Validate() error {
	switch {
	case t.Vault.IsZero():
		return errors.New("guard: no vault")
	case t.Destination.IsZero():
		return errors.New("guard: no destination")
	case t.Amount == 0:
		return errors.New("guard: zero amount")
	case !t.Native && t.Mint.IsZero():
		return errors.New("guard: no mint")
	case !t.Native && t.TokenProgram != wallet.TokenProgram && t.TokenProgram != wallet.Token2022Program:
		return errors.New("guard: token program is neither SPL Token nor Token-2022")
	case t.Destination == t.Vault:
		return errors.New("guard: destination is the treasury")
	}
	return nil
}

// SourceAccount is the vault's token account the transfer debits.
func (t Transfer) SourceAccount() (wallet.PublicKey, error) {
	if !t.Source.IsZero() {
		return t.Source, nil
	}
	return wallet.AssociatedTokenAddress(t.Vault, t.Mint, t.TokenProgram)
}

// DestAccount is the token account the transfer credits.
func (t Transfer) DestAccount() (wallet.PublicKey, error) {
	if !t.DestinationAccount.IsZero() {
		return t.DestinationAccount, nil
	}
	return wallet.AssociatedTokenAddress(t.Destination, t.Mint, t.TokenProgram)
}

func (t Transfer) symbol() string {
	if t.Native {
		return "SOL"
	}
	if t.Symbol != "" {
		return t.Symbol
	}
	return "tokens of " + t.Mint.String()
}

func (t Transfer) destLabel() string {
	if t.DestinationLabel != "" {
		return t.DestinationLabel
	}
	return t.Destination.String()
}

func (t Transfer) decimals() uint8 {
	if t.Native {
		return 9
	}
	return t.Decimals
}

// Words is "41,000 ORBT".
func (t Transfer) Words() string {
	return FormatAmount(t.Amount, t.decimals()) + " " + t.symbol()
}

// FormatAmount writes raw units as a decimal with thousands separators and
// no trailing zeros: 41000000000000 at 9 decimals is "41,000".
func FormatAmount(raw uint64, decimals uint8) string {
	s := new(big.Int).SetUint64(raw).String()
	d := int(decimals)
	if len(s) <= d {
		s = strings.Repeat("0", d-len(s)+1) + s
	}
	whole, frac := s[:len(s)-d], strings.TrimRight(s[len(s)-d:], "0")
	out := groupThousands(whole)
	if frac != "" {
		out += "." + frac
	}
	return out
}

func groupThousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// FormatUSD writes whole dollars from $1,000 up and cents below; prices
// under a dollar keep four significant digits.
func FormatUSD(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "an unknown amount"
	}
	neg := v < 0
	v = math.Abs(v)
	var s string
	switch {
	case v >= 1000:
		s = "$" + groupThousands(fmt.Sprintf("%.0f", math.Round(v)))
	case v >= 1 || v == 0:
		s = fmt.Sprintf("$%.2f", v)
	default:
		s = "$" + strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.*f", 4-int(math.Floor(math.Log10(v)))-1, v), "0"), ".")
	}
	if neg {
		return "-" + s
	}
	return s
}

// Simulator is the RPC method the simulation step needs; *wallet.Client
// satisfies it.
type Simulator interface {
	SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error)
}

// Input carries everything Run needs.
type Input struct {
	Transfer Transfer
	Inner    *wallet.Message     // the vault message (wire form, vault as payer)
	Outer    *wallet.Transaction // the unsigned filing the agent would sign
	Filing   Filing
	Price    PriceInput
	Sim      Simulator

	// Swap, when set, makes this a swap fix: checks 1 to 3 judge the
	// Jupiter route (CheckInnerSwap, CheckSimulationSwap, CheckSwapPrice)
	// and Transfer and Price are unused.
	Swap      *Swap
	SwapPrice SwapPriceInput
	// Propose, when set, is the second transaction of a split filing:
	// Outer then only creates the vault transaction and Propose only
	// creates its proposal (CheckOuterSplit).
	Propose *wallet.Transaction
}

// Run runs the four checks in order and stops after the first refusal: a
// later check is not run against a transaction an earlier one refused.
func Run(ctx context.Context, in Input) []Result {
	var out []Result
	steps := []func() Result{
		func() Result { return CheckInner(in.Inner, in.Transfer) },
		func() Result { return CheckSimulation(ctx, in.Sim, in.Inner, in.Transfer, in.Filing.Agent) },
		func() Result { return CheckPrice(in.Price) },
		func() Result { return CheckOuter(in.Outer, in.Inner, in.Filing) },
	}
	if in.Swap != nil {
		steps[0] = func() Result { return CheckInnerSwap(in.Inner, *in.Swap) }
		steps[1] = func() Result { return CheckSimulationSwap(ctx, in.Sim, in.Inner, *in.Swap, in.Filing.Agent) }
		steps[2] = func() Result { return CheckSwapPrice(in.SwapPrice) }
	}
	if in.Propose != nil {
		steps[3] = func() Result { return CheckOuterSplit(in.Outer, in.Propose, in.Inner, in.Filing) }
	}
	for _, s := range steps {
		r := s()
		out = append(out, r)
		if !r.OK {
			break
		}
	}
	return out
}

// AllOK reports whether every result passed and all four ran.
func AllOK(rs []Result) bool {
	if len(rs) != 4 {
		return false
	}
	for _, r := range rs {
		if !r.OK {
			return false
		}
	}
	return true
}
