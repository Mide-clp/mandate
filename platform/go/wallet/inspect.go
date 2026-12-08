package wallet

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

// InspectError is a refusal from the inspector.
// Reason is a short code that does not change (live_attempts.inspector_reason).
// Detail tells what the inspector found.
type InspectError struct {
	Reason string
	Detail string
}

func (e *InspectError) Error() string { return "inspector: " + e.Reason + ": " + e.Detail }

func refuse(reason, f string, a ...any) error {
	return &InspectError{Reason: reason, Detail: fmt.Sprintf(f, a...)}
}

// Refusal codes.
const (
	RefuseFeePayer      = "fee_payer"
	RefuseSigners       = "extra_signer"
	RefuseProgram       = "program"
	RefuseInstruction   = "instruction"
	RefuseTransferOut   = "transfer_out"
	RefuseAuthority     = "authority"
	RefuseDelegate      = "delegate"
	RefuseClose         = "close_destination"
	RefuseComputeBudget = "compute_budget"
	RefuseLookup        = "lookup"
	RefuseSweep         = "sweep"
	RefuseTip           = "tip"
	RefuseMemo          = "memo"
	RefuseSquads        = "squads"
)

// Inspect runs before each signature.
// It decodes the message and resolves its lookup tables.
// Program ids can only be static keys, so the inspector always knows the programs.
// It refuses the transaction unless all of these rules are true:
//
//   - The fee payer is the wallet, and it is the only required signer.
//   - The program of each top-level instruction is one of these:
//     Compute Budget, System, SPL Token, Token-2022, Associated Token Account or the fixed Jupiter program.
//     Each program can do only what a swap for the wallet needs.
//   - No instruction sets an authority, approves a delegate or burns.
//   - No instruction moves SOL or tokens to an account that the wallet does not own.
//     The only exception is the sweep to the fixed address, with Policy.AllowSweep.
//   - An SPL Memo is allowed only with Policy.MaxMemoBytes, and only up to that size.
//     Only the signers of the transaction can sign the memo.
//   - The Squads v4 program is allowed only with Policy.Squads.
//     It can then only make a proposal for the named vault of the named multisig.
//     With AllowApprove, it can also approve the proposal.
//
// Jupiter's own instruction is allowed in full.
// Its inner transfers are the swap.
// The simulation then checks the swap against the wallet balances.
func Inspect(tx *Transaction, tables map[PublicKey][]PublicKey, p Policy) error {
	m := &tx.Message
	if len(m.AccountKeys) == 0 || m.FeePayer() != p.Wallet {
		return refuse(RefuseFeePayer, "the fee payer is %s, not the wallet", m.FeePayer())
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse(RefuseSigners, "%d required signers; the wallet must be the only one", m.Header.NumRequiredSignatures)
	}
	ixs, err := m.Decompile(tables)
	if err != nil {
		return refuse(RefuseLookup, "%v", err)
	}
	selfATA := func(mint PublicKey) map[PublicKey]bool {
		out := map[PublicKey]bool{}
		for _, prog := range []PublicKey{TokenProgram, Token2022Program} {
			if a, err := AssociatedTokenAddress(p.Wallet, mint, prog); err == nil {
				out[a] = true
			}
		}
		return out
	}
	wsolATA := selfATA(WrappedSOL)
	tips := 0
	for i, ix := range ixs {
		var err error
		switch ix.ProgramID {
		case ComputeBudgetProgram:
			err = inspectComputeBudget(ix, p)
		case SystemProgram:
			err = inspectSystem(ix, p, wsolATA, &tips)
		case TokenProgram, Token2022Program:
			err = inspectToken(ix, p, selfATA)
		case AssociatedTokenProg:
			err = inspectATA(ix, p)
		case MemoProgram:
			err = inspectMemo(ix, p, m)
		case SquadsV4Program:
			err = inspectSquads(ix, p)
		case p.Jupiter:
			if p.Jupiter.IsZero() {
				err = refuse(RefuseProgram, "no Jupiter program is pinned")
			}
		default:
			err = refuse(RefuseProgram, "program %s is not allowed", ix.ProgramID)
		}
		if err != nil {
			if ie, ok := err.(*InspectError); ok {
				ie.Detail = fmt.Sprintf("instruction %d: %s", i, ie.Detail)
			}
			return err
		}
	}
	return nil
}

func acct(ix Instruction, i int) (PublicKey, bool) {
	if i >= len(ix.Accounts) {
		return PublicKey{}, false
	}
	return ix.Accounts[i].PubKey, true
}

func inspectComputeBudget(ix Instruction, p Policy) error {
	if len(ix.Data) == 0 {
		return refuse(RefuseComputeBudget, "empty compute budget instruction")
	}
	switch ix.Data[0] {
	case 1, 2, 4: // RequestHeapFrame, SetComputeUnitLimit, SetLoadedAccountsDataSizeLimit
		return nil
	case 3: // SetComputeUnitPrice
		if len(ix.Data) < 9 {
			return refuse(RefuseComputeBudget, "short compute unit price")
		}
		price := binary.LittleEndian.Uint64(ix.Data[1:9])
		if p.MaxComputeUnitPrice > 0 && price > p.MaxComputeUnitPrice {
			return refuse(RefuseComputeBudget, "compute unit price %d over the cap %d", price, p.MaxComputeUnitPrice)
		}
		return nil
	}
	return refuse(RefuseComputeBudget, "compute budget instruction %d", ix.Data[0])
}

func inspectSystem(ix Instruction, p Policy, wsolATA map[PublicKey]bool, tips *int) error {
	if len(ix.Data) < 4 {
		return refuse(RefuseInstruction, "short system instruction")
	}
	kind := binary.LittleEndian.Uint32(ix.Data[:4])
	if kind != 2 { // Transfer
		return refuse(RefuseInstruction, "system instruction %d (only the wSOL wrap transfer is allowed)", kind)
	}
	from, _ := acct(ix, 0)
	to, ok := acct(ix, 1)
	if !ok || from != p.Wallet {
		return refuse(RefuseTransferOut, "a system transfer not from the wallet")
	}
	if wsolATA[to] || to == p.Wallet {
		return nil
	}
	if p.AllowSweep && p.SweepTo != nil && to == *p.SweepTo {
		return nil
	}
	if p.SweepTo != nil && to == *p.SweepTo {
		return refuse(RefuseSweep, "a transfer to the sweep address outside the sweep command")
	}
	for _, t := range p.TipAccounts {
		if to != t {
			continue
		}
		if len(ix.Data) < 12 {
			return refuse(RefuseTip, "short tip transfer")
		}
		amt := binary.LittleEndian.Uint64(ix.Data[4:12])
		*tips++
		switch {
		case *tips > 1:
			return refuse(RefuseTip, "a second tip transfer")
		case p.MaxTipLamports == 0 || amt > p.MaxTipLamports:
			return refuse(RefuseTip, "a tip of %d lamports over the cap %d", amt, p.MaxTipLamports)
		}
		return nil
	}
	return refuse(RefuseTransferOut, "a SOL transfer to %s, which the wallet does not own", to)
}

func inspectMemo(ix Instruction, p Policy, m *Message) error {
	if p.MaxMemoBytes <= 0 {
		return refuse(RefuseMemo, "memos are not allowed")
	}
	if len(ix.Data) > p.MaxMemoBytes {
		return refuse(RefuseMemo, "a memo of %d bytes over the cap %d", len(ix.Data), p.MaxMemoBytes)
	}
	if !utf8.Valid(ix.Data) {
		return refuse(RefuseMemo, "a memo that is not UTF-8")
	}
	for _, a := range ix.Accounts {
		if !a.IsSigner || m.SignerIndex(a.PubKey) < 0 {
			return refuse(RefuseMemo, "a memo account %s that is not a signer of the transaction", a.PubKey)
		}
	}
	return nil
}

func inspectATA(ix Instruction, p Policy) error {
	if len(ix.Data) > 0 && ix.Data[0] != 0 && ix.Data[0] != 1 {
		return refuse(RefuseInstruction, "associated token instruction %d", ix.Data[0])
	}
	payer, _ := acct(ix, 0)
	owner, ok := acct(ix, 2)
	if !ok || payer != p.Wallet {
		return refuse(RefuseInstruction, "an associated token account not paid by the wallet")
	}
	if owner == p.Wallet {
		return nil
	}
	if p.AllowSweep && p.SweepTo != nil && owner == *p.SweepTo {
		return nil
	}
	return refuse(RefuseTransferOut, "an associated token account for %s, not the wallet", owner)
}

// SPL Token instruction numbers. Token-2022 uses the same numbers for these.
const (
	tokInitializeAccount  = 1
	tokTransfer           = 3
	tokApprove            = 4
	tokRevoke             = 5
	tokSetAuthority       = 6
	tokMintTo             = 7
	tokBurn               = 8
	tokCloseAccount       = 9
	tokTransferChecked    = 12
	tokApproveChecked     = 13
	tokBurnChecked        = 15
	tokInitializeAccount2 = 16
	tokSyncNative         = 17
	tokInitializeAccount3 = 18
)

func inspectToken(ix Instruction, p Policy, selfATA func(PublicKey) map[PublicKey]bool) error {
	if len(ix.Data) == 0 {
		return refuse(RefuseInstruction, "empty token instruction")
	}
	switch ix.Data[0] {
	case tokSyncNative, tokRevoke:
		return nil
	case tokInitializeAccount3, tokInitializeAccount2:
		if len(ix.Data) < 33 {
			return refuse(RefuseInstruction, "short initialize account")
		}
		var owner PublicKey
		copy(owner[:], ix.Data[1:33])
		if owner != p.Wallet {
			return refuse(RefuseTransferOut, "a token account initialised for %s", owner)
		}
		return nil
	case tokInitializeAccount:
		owner, ok := acct(ix, 2)
		if !ok || owner != p.Wallet {
			return refuse(RefuseTransferOut, "a token account initialised for another owner")
		}
		return nil
	case tokCloseAccount:
		dest, _ := acct(ix, 1)
		owner, ok := acct(ix, 2)
		if !ok || dest != p.Wallet || owner != p.Wallet {
			return refuse(RefuseClose, "a token account closed to %s", dest)
		}
		return nil
	case tokTransferChecked:
		mint, _ := acct(ix, 1)
		dest, _ := acct(ix, 2)
		auth, ok := acct(ix, 3)
		if !ok || auth != p.Wallet {
			return refuse(RefuseTransferOut, "a token transfer whose authority is not the wallet")
		}
		if selfATA(mint)[dest] {
			return nil
		}
		if p.SweepTo != nil {
			for _, prog := range []PublicKey{TokenProgram, Token2022Program} {
				if a, err := AssociatedTokenAddress(*p.SweepTo, mint, prog); err == nil && a == dest {
					if p.AllowSweep {
						return nil
					}
					return refuse(RefuseSweep, "a token transfer to the sweep address outside the sweep command")
				}
			}
		}
		return refuse(RefuseTransferOut, "a token transfer to %s, which the wallet does not own", dest)
	case tokTransfer:
		return refuse(RefuseTransferOut, "an unchecked token transfer (the destination's mint cannot be proven)")
	case tokApprove, tokApproveChecked:
		return refuse(RefuseDelegate, "a delegate approval")
	case tokSetAuthority:
		return refuse(RefuseAuthority, "an authority change")
	case tokBurn, tokBurnChecked:
		return refuse(RefuseInstruction, "a burn")
	case tokMintTo:
		return refuse(RefuseInstruction, "a mint")
	}
	return refuse(RefuseInstruction, "token instruction %d", ix.Data[0])
}
