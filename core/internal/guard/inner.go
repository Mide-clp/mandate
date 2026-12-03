package guard

import (
	"encoding/binary"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// SPL Token instruction numbers (the same in Token-2022 for these).
const (
	tokTransfer        = 3
	tokApprove         = 4
	tokSetAuthority    = 6
	tokCloseAccount    = 9
	tokTransferChecked = 12
	tokApproveChecked  = 13
)

// System program instruction numbers.
const (
	sysAssign         = 1
	sysTransfer       = 2
	sysAssignWithSeed = 10
)

// CheckInner inspects the vault message (check 1). The platform inspector
// (wallet.Inspect) is not used here: it is written for a desk wallet whose
// transfers may only go to itself, and would refuse the one transfer this
// proposal exists to make. This check is narrower: one transfer, from the
// vault's own account, to the configured destination, for the planned
// amount, plus compute budget (and, if allowed, creating the destination's
// token account).
func CheckInner(m *wallet.Message, t Transfer) Result {
	refuse := func(reason, sentence string, d map[string]any) Result { return fail(StepInner, reason, sentence, d) }
	if m == nil {
		return refuse(RefuseInstruction, "There is no Squads transaction to check.", nil)
	}
	if err := t.Validate(); err != nil {
		return refuse(RefuseInstruction, "The plan is incomplete, so the transaction cannot be checked.", map[string]any{"error": err.Error()})
	}
	if m.FeePayer() != t.Vault {
		return refuse(RefuseFeePayer, "The transaction is not paid for by the treasury.",
			map[string]any{"fee_payer": m.FeePayer().String(), "vault": t.Vault.String()})
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse(RefuseSigners, "The transaction needs a signature from someone other than the treasury.",
			map[string]any{"required_signers": m.Header.NumRequiredSignatures})
	}
	if len(m.Lookups) > 0 {
		return refuse(RefuseInstruction, "The transaction loads accounts from a lookup table; a transfer needs none.",
			map[string]any{"lookups": len(m.Lookups)})
	}
	ixs, err := m.Decompile(nil)
	if err != nil {
		return refuse(RefuseInstruction, "The transaction could not be read.", map[string]any{"error": err.Error()})
	}
	var src, dst wallet.PublicKey
	if !t.Native {
		if src, err = t.SourceAccount(); err == nil {
			dst, err = t.DestAccount()
		}
		if err != nil {
			return refuse(RefuseInstruction, "The treasury's or the destination's token account could not be worked out.", map[string]any{"error": err.Error()})
		}
	}
	transfers, limits, prices, creates := 0, 0, 0, 0
	for i, ix := range ixs {
		at := func(d map[string]any) map[string]any {
			if d == nil {
				d = map[string]any{}
			}
			d["instruction"] = i
			d["program"] = ix.ProgramID.String()
			return d
		}
		switch ix.ProgramID {
		case wallet.ComputeBudgetProgram:
			if r, ok := checkComputeBudget(ix, t.MaxComputeUnitPrice, &limits, &prices); !ok {
				return refuse(RefuseInstruction, r, at(nil))
			}
		case wallet.SystemProgram:
			if len(ix.Data) < 4 {
				return refuse(RefuseInstruction, "The transaction has a short System instruction.", at(nil))
			}
			switch kind := binary.LittleEndian.Uint32(ix.Data); kind {
			case sysAssign, sysAssignWithSeed:
				return refuse(RefuseAuthority, "The transaction would hand an account to another program.", at(map[string]any{"system_instruction": kind}))
			case sysTransfer:
				if !t.Native {
					return refuse(RefuseTransferOut, "The transaction also moves SOL, which the plan does not.", at(nil))
				}
				from, to := acct(ix, 0), acct(ix, 1)
				if len(ix.Data) != 12 || len(ix.Accounts) != 2 {
					return refuse(RefuseInstruction, "The SOL transfer is not in the expected form.", at(nil))
				}
				if from != t.Vault || to != t.Destination {
					return refuse(RefuseTransferOut, fmt.Sprintf("The transaction sends SOL to %s, not to %s.", to, t.destLabel()),
						at(map[string]any{"from": from.String(), "to": to.String(), "want_to": t.Destination.String()}))
				}
				if amt := binary.LittleEndian.Uint64(ix.Data[4:]); amt != t.Amount {
					return refuse(RefuseInstruction, fmt.Sprintf("The transaction moves %s SOL, not the planned %s.", FormatAmount(amt, 9), t.Words()),
						at(map[string]any{"amount": amt, "want_amount": t.Amount}))
				}
				transfers++
			default:
				return refuse(RefuseInstruction, fmt.Sprintf("The transaction calls System instruction %d, which a transfer does not need.", kind),
					at(map[string]any{"system_instruction": kind}))
			}
		case wallet.TokenProgram, wallet.Token2022Program:
			if t.Native || ix.ProgramID != t.TokenProgram {
				return refuse(RefuseProgram, "The transaction calls a token program the plan does not use.", at(nil))
			}
			if len(ix.Data) == 0 {
				return refuse(RefuseInstruction, "The transaction has an empty token instruction.", at(nil))
			}
			switch ix.Data[0] {
			case tokTransferChecked:
				if len(ix.Data) != 10 || len(ix.Accounts) != 4 {
					return refuse(RefuseInstruction, "The token transfer is not in the expected form.", at(nil))
				}
				s, mint, d, auth := acct(ix, 0), acct(ix, 1), acct(ix, 2), acct(ix, 3)
				if auth != t.Vault || s != src {
					return refuse(RefuseTransferOut, "The token transfer does not come from the treasury's own account.",
						at(map[string]any{"source": s.String(), "authority": auth.String(), "want_source": src.String()}))
				}
				if mint != t.Mint {
					return refuse(RefuseTransferOut, "The token transfer moves a different token from the one planned.",
						at(map[string]any{"mint": mint.String(), "want_mint": t.Mint.String()}))
				}
				if d != dst {
					return refuse(RefuseTransferOut, fmt.Sprintf("The transaction sends %s to %s, not to %s.", t.symbol(), d, t.destLabel()),
						at(map[string]any{"destination": d.String(), "want_destination": dst.String()}))
				}
				amt, dec := binary.LittleEndian.Uint64(ix.Data[1:9]), ix.Data[9]
				if amt != t.Amount || dec != t.Decimals {
					return refuse(RefuseInstruction, fmt.Sprintf("The transaction moves %s %s, not the planned %s.", FormatAmount(amt, dec), t.symbol(), t.Words()),
						at(map[string]any{"amount": amt, "decimals": dec, "want_amount": t.Amount, "want_decimals": t.Decimals}))
				}
				transfers++
			case tokSetAuthority:
				return refuse(RefuseAuthority, "The transaction changes who controls a token account or mint.", at(nil))
			case tokApprove, tokApproveChecked:
				return refuse(RefuseAuthority, "The transaction lets someone else spend the treasury's tokens.", at(nil))
			case tokTransfer:
				return refuse(RefuseTransferOut, "The transaction uses an unchecked token transfer, whose token cannot be proven.", at(nil))
			case tokCloseAccount:
				return refuse(RefuseTransferOut, "The transaction closes a token account and sends its rent away.", at(nil))
			default:
				return refuse(RefuseInstruction, fmt.Sprintf("The transaction calls token instruction %d, which a transfer does not need.", ix.Data[0]),
					at(map[string]any{"token_instruction": ix.Data[0]}))
			}
		case wallet.AssociatedTokenProg:
			if !t.CreateDestinationAccount || t.Native {
				return refuse(RefuseProgram, "The transaction creates a token account, which the plan does not allow.", at(nil))
			}
			if len(ix.Data) != 1 || ix.Data[0] != 1 || len(ix.Accounts) != 6 {
				return refuse(RefuseInstruction, "The token account creation is not the idempotent form.", at(nil))
			}
			payer, ata, owner, mint, sys, prog := acct(ix, 0), acct(ix, 1), acct(ix, 2), acct(ix, 3), acct(ix, 4), acct(ix, 5)
			if owner != t.Destination || ata != dst || mint != t.Mint || prog != t.TokenProgram || sys != wallet.SystemProgram {
				return refuse(RefuseTransferOut, fmt.Sprintf("The transaction creates a token account for %s, not for %s.", owner, t.destLabel()),
					at(map[string]any{"owner": owner.String(), "account": ata.String()}))
			}
			if payer != t.Vault {
				return refuse(RefuseInstruction, "The token account creation is not paid by the treasury.", at(nil))
			}
			if creates++; creates > 1 || transfers > 0 {
				return refuse(RefuseInstruction, "The token account creation is repeated or comes after the transfer.", at(nil))
			}
		default:
			return refuse(RefuseProgram, fmt.Sprintf("The transaction calls program %s, which a transfer does not need.", ix.ProgramID), at(nil))
		}
	}
	if transfers != 1 {
		return refuse(RefuseInstruction, fmt.Sprintf("The transaction has %d transfers; it must have exactly one.", transfers), map[string]any{"transfers": transfers})
	}
	d := map[string]any{"amount": t.Amount, "decimals": t.decimals(), "destination": t.Destination.String(), "vault": t.Vault.String(),
		"instructions": len(ixs)}
	if !t.Native {
		d["mint"], d["source_account"], d["destination_account"] = t.Mint.String(), src.String(), dst.String()
	}
	return pass(StepInner, fmt.Sprintf("The transaction moves %s from the treasury to %s and nothing else.", t.Words(), t.destLabel()), d)
}

func acct(ix wallet.Instruction, i int) wallet.PublicKey {
	if i >= len(ix.Accounts) {
		return wallet.PublicKey{}
	}
	return ix.Accounts[i].PubKey
}

// checkComputeBudget allows one SetComputeUnitLimit and one
// SetComputeUnitPrice (capped); it returns a sentence when refusing.
func checkComputeBudget(ix wallet.Instruction, maxPrice uint64, limits, prices *int) (string, bool) {
	if len(ix.Accounts) != 0 || len(ix.Data) == 0 {
		return "The transaction has a malformed compute budget instruction.", false
	}
	switch ix.Data[0] {
	case 2:
		if len(ix.Data) != 5 {
			return "The compute unit limit is malformed.", false
		}
		if *limits++; *limits > 1 {
			return "The transaction sets the compute unit limit twice.", false
		}
	case 3:
		if len(ix.Data) != 9 {
			return "The compute unit price is malformed.", false
		}
		if p := binary.LittleEndian.Uint64(ix.Data[1:]); maxPrice > 0 && p > maxPrice {
			return fmt.Sprintf("The compute unit price %d is over the cap of %d.", p, maxPrice), false
		}
		if *prices++; *prices > 1 {
			return "The transaction sets the compute unit price twice.", false
		}
	default:
		return fmt.Sprintf("The transaction uses compute budget instruction %d, which a transfer does not need.", ix.Data[0]), false
	}
	return "", true
}
