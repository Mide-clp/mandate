package sale

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/guard"
)

// Refusal codes: why Mandate would not show a transaction to sign.
const (
	RefuseSigned        = "already_signed"   // the transaction carries a signature
	RefuseFeePayer      = "fee_payer"        // paid for by someone other than the wallet
	RefuseSigners       = "extra_signer"     // needs a signature beside the wallet's
	RefuseLookup        = "lookup"           // a lookup table Mandate did not read from Solana
	RefuseProgram       = "program"          // a program a sale does not need
	RefuseComputeBudget = "compute_budget"   // a fee setting over the cap, or twice
	RefuseNoSwap        = "no_swap"          // no Jupiter swap, or more than one
	RefuseRoute         = "route_mismatch"   // another amount, token or minimum than prepared
	RefuseTransferOut   = "transfer_out"     // money to an account the wallet does not own
	RefuseWritable      = "writable_account" // another of the wallet's accounts can be changed
	RefuseAuthority     = "authority"        // control of an account handed to someone else
)

// Refusal is the inspector's no, with a sentence for the page.
type Refusal struct {
	Reason   string `json:"reason"`
	Sentence string `json:"sentence"`
	Detail   string `json:"detail,omitempty"`
}

func (r *Refusal) Error() string { return "sale inspector: " + r.Reason + ": " + r.Detail }

func refuse(reason, sentence, f string, a ...any) error {
	return &Refusal{Reason: reason, Sentence: sentence, Detail: fmt.Sprintf(f, a...)}
}

// Expect is the sale the transaction must be, and nothing more.
type Expect struct {
	Wallet                      wallet.PublicKey
	InputMint, OutputMint       wallet.PublicKey
	InputProgram, OutputProgram wallet.PublicKey
	InAmount                    uint64 // raw units sold
	MinOut                      uint64 // the quote's least accepted, raw units
	// Tables are the lookup tables as Mandate read them from Solana.
	Tables map[wallet.PublicKey][]wallet.PublicKey
	// Owned are the wallet's token accounts as read from Solana.
	Owned []wallet.PublicKey
	// MaxComputeUnitPrice caps the priority fee (microlamports a unit).
	MaxComputeUnitPrice uint64
}

// Inspect refuses the transaction unless it is exactly the prepared sale:
//
//   - unsigned, paid for by the wallet, and the wallet the only signer;
//   - every lookup table one Mandate read from Solana itself;
//   - only Compute Budget (a unit limit and a price under the cap, once
//     each), Associated Token Account, SPL Token, Token-2022 and one
//     Jupiter v6 exact-in swap;
//   - the swap spends from the wallet's own account of the coin, pays the
//     wallet's own USDC account, sells exactly the prepared amount, accepts
//     no less than the quote's minimum and takes no platform fee;
//   - none of the wallet's other token accounts is writable;
//   - then the platform's inspector (wallet.Inspect) over every
//     instruction: no SOL or tokens to an account the wallet does not own,
//     no authority change, no delegate, no close to anyone else.
func Inspect(tx *wallet.Transaction, e Expect) error {
	if tx == nil {
		return refuse(RefuseNoSwap, "There is no transaction to check.", "nil transaction")
	}
	for _, s := range tx.Signatures {
		if !s.IsZero() {
			return refuse(RefuseSigned, "The transaction is already signed. Mandate only ever hands over an unsigned one.", "a signature is present")
		}
	}
	m := &tx.Message
	if len(m.AccountKeys) == 0 || m.FeePayer() != e.Wallet {
		return refuse(RefuseFeePayer, "The transaction is not paid for by this wallet.", "fee payer %s", m.FeePayer())
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse(RefuseSigners, "The transaction needs a signature from someone other than this wallet.",
			"%d required signers", m.Header.NumRequiredSignatures)
	}
	for _, l := range m.Lookups {
		if _, ok := e.Tables[l.Table]; !ok {
			return refuse(RefuseLookup, "The transaction loads accounts from a list Mandate did not check on Solana.", "table %s", l.Table)
		}
	}
	ixs, err := m.Decompile(e.Tables)
	if err != nil {
		return refuse(RefuseLookup, "The transaction could not be read with its lookup tables.", "%v", err)
	}
	src, err := wallet.AssociatedTokenAddress(e.Wallet, e.InputMint, e.InputProgram)
	if err != nil {
		return refuse(RefuseRoute, "This wallet's token accounts could not be worked out.", "%v", err)
	}
	dst, err := wallet.AssociatedTokenAddress(e.Wallet, e.OutputMint, e.OutputProgram)
	if err != nil {
		return refuse(RefuseRoute, "This wallet's token accounts could not be worked out.", "%v", err)
	}
	swaps, limits, prices := 0, 0, 0
	for i, ix := range ixs {
		switch ix.ProgramID {
		case wallet.ComputeBudgetProgram:
			if len(ix.Data) == 0 {
				return refuse(RefuseComputeBudget, "The transaction has a fee setting Mandate cannot read.", "instruction %d: empty", i)
			}
			switch ix.Data[0] {
			case 2:
				limits++
			case 3:
				prices++
				if len(ix.Data) < 9 {
					return refuse(RefuseComputeBudget, "The transaction has a fee setting Mandate cannot read.", "instruction %d: short price", i)
				}
				if p := binary.LittleEndian.Uint64(ix.Data[1:9]); e.MaxComputeUnitPrice > 0 && p > e.MaxComputeUnitPrice {
					return refuse(RefuseComputeBudget, "The transaction would pay a network fee over Mandate's cap.", "instruction %d: price %d over %d", i, p, e.MaxComputeUnitPrice)
				}
			default:
				return refuse(RefuseComputeBudget, "The transaction has a fee setting a sale does not need.", "instruction %d: compute budget %d", i, ix.Data[0])
			}
			if limits > 1 || prices > 1 {
				return refuse(RefuseComputeBudget, "The transaction sets its network fee twice.", "instruction %d", i)
			}
		case wallet.TokenProgram, wallet.Token2022Program, wallet.AssociatedTokenProg:
			// judged by the platform's inspector below
		case wallet.JupiterV6:
			if swaps++; swaps > 1 {
				return refuse(RefuseNoSwap, "The transaction calls Jupiter more than once. A sale calls it once.", "instruction %d", i)
			}
			r, err := guard.DecodeJupiterRoute(ix)
			if err != nil {
				return refuse(RefuseNoSwap, "The transaction calls Jupiter with something other than a plain sale.", "instruction %d: %v", i, err)
			}
			switch {
			case r.Authority != e.Wallet:
				return refuse(RefuseRoute, "The swap spends from an account this wallet does not sign for.", "authority %s", r.Authority)
			case (!r.SourceMint.IsZero() && r.SourceMint != e.InputMint) || r.DestinationMint != e.OutputMint:
				return refuse(RefuseRoute, "The swap trades other tokens than the prepared sale.", "mints %s to %s", r.SourceMint, r.DestinationMint)
			case r.Source != src:
				return refuse(RefuseRoute, "The swap does not sell from this wallet's own account of the coin.", "source %s", r.Source)
			case r.Destination != dst:
				return refuse(RefuseTransferOut, "The swap pays the USDC to an account other than this wallet's own.", "destination %s", r.Destination)
			case r.PlatformFeeBps != 0 || r.PlatformFee != wallet.JupiterV6:
				return refuse(RefuseTransferOut, "The swap takes a fee for someone else, which Mandate never asks for.", "platform fee %d bps", r.PlatformFeeBps)
			case r.InAmount != e.InAmount:
				return refuse(RefuseRoute, "The swap sells another amount than the prepared sale.", "in %d, prepared %d", r.InAmount, e.InAmount)
			case r.MinOut+1 < e.MinOut:
				// The program enforces quoted less slippage, rounded down;
				// the quote's minimum rounds up, so one unit apart is the same.
				return refuse(RefuseRoute, "The swap accepts less than the least the sale was prepared to accept.", "min %d, prepared %d", r.MinOut, e.MinOut)
			}
		default:
			return refuse(RefuseProgram, "The transaction calls a program a sale does not need.", "instruction %d: program %s", i, ix.ProgramID)
		}
	}
	if swaps == 0 {
		return refuse(RefuseNoSwap, "The transaction has no Jupiter swap.", "no swap")
	}
	// None of the wallet's other token accounts may be writable: a sale
	// touches the coin's account and the USDC account, nothing else.
	keys, loaded, err := m.ResolveKeys(e.Tables)
	if err != nil {
		return refuse(RefuseLookup, "The transaction could not be read with its lookup tables.", "%v", err)
	}
	owned := map[wallet.PublicKey]bool{}
	for _, k := range e.Owned {
		owned[k] = true
	}
	for i, k := range keys {
		if owned[k] && k != src && k != dst && m.IsWritable(i, loaded) {
			return refuse(RefuseWritable, "The transaction could change another of this wallet's token accounts.", "account %s", k)
		}
	}
	// Last, the platform's inspector, which can only add a refusal.
	if err := wallet.Inspect(tx, e.Tables, wallet.Policy{Wallet: e.Wallet, Jupiter: wallet.JupiterV6, MaxComputeUnitPrice: e.MaxComputeUnitPrice}); err != nil {
		reason, sentence := RefuseProgram, "The transaction has a step a sale does not need."
		var ie *wallet.InspectError
		if errors.As(err, &ie) {
			switch ie.Reason {
			case wallet.RefuseTransferOut, wallet.RefuseSweep, wallet.RefuseTip, wallet.RefuseClose:
				reason, sentence = RefuseTransferOut, "The transaction would move SOL or tokens to an account this wallet does not own."
			case wallet.RefuseAuthority, wallet.RefuseDelegate:
				reason, sentence = RefuseAuthority, "The transaction would let someone else control or spend this wallet's tokens."
			case wallet.RefuseFeePayer:
				reason, sentence = RefuseFeePayer, "The transaction is not paid for by this wallet."
			case wallet.RefuseSigners:
				reason, sentence = RefuseSigners, "The transaction needs a signature from someone other than this wallet."
			case wallet.RefuseComputeBudget:
				reason, sentence = RefuseComputeBudget, "The transaction has a fee setting a sale does not need."
			}
		}
		return &Refusal{Reason: reason, Sentence: sentence, Detail: err.Error()}
	}
	return nil
}
