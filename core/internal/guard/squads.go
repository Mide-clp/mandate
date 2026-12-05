package guard

import (
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/squads"
)

// Filing is what the outer transaction must file.
type Filing struct {
	Multisig   wallet.PublicKey
	VaultIndex uint8
	// TransactionIndex is the index the filing must create: the
	// multisig's transaction_index plus one, read just before building.
	TransactionIndex uint64
	// Agent is the agent key: fee payer, creator, rent payer and the only
	// signer.
	Agent wallet.PublicKey
	// MaxComputeUnitPrice caps SetComputeUnitPrice; 0 is no cap.
	MaxComputeUnitPrice uint64
	// MaxMemoBytes caps the vault transaction's memo; 0 allows no memo.
	MaxMemoBytes int
}

// CheckOuter inspects the transaction the agent would sign (check 4; the
// in-repo stand-in for platform change W2). It decodes the Squads
// vault_transaction_create instruction, compares its embedded message
// with the inspected inner message field by field, and allows beside it
// only proposal_create for the same index and compute budget.
func CheckOuter(tx *wallet.Transaction, inner *wallet.Message, f Filing) Result {
	return checkOuter(tx, inner, f, true, true)
}

// CheckOuterSplit inspects a filing made of two transactions (the route
// ladder's fourth rung, when create and propose do not fit one packet):
// create only creates the vault transaction carrying exactly the inspected
// message, propose only creates the proposal for the same index. Each is
// checked by the same rules as CheckOuter, the propose-only rule included.
func CheckOuterSplit(create, propose *wallet.Transaction, inner *wallet.Message, f Filing) Result {
	r1 := checkOuter(create, inner, f, true, false)
	if !r1.OK {
		r1.Detail["transaction"] = "create"
		return r1
	}
	r2 := checkOuter(propose, inner, f, false, true)
	if !r2.OK {
		r2.Detail["transaction"] = "propose"
		return r2
	}
	d := r1.Detail
	d["split"] = true
	return pass(StepOuter, fmt.Sprintf("The agent signs two transactions, one creating Squads proposal %d and one proposing it. Together they propose exactly the checked transaction and do nothing else.", f.TransactionIndex), d)
}

// checkOuter is CheckOuter for a transaction that must create the vault
// transaction (wantCreate), the proposal (wantPropose), or both.
func checkOuter(tx *wallet.Transaction, inner *wallet.Message, f Filing, wantCreate, wantPropose bool) Result {
	refuse := func(reason, sentence string, d map[string]any) Result { return fail(StepOuter, reason, sentence, d) }
	if tx == nil || inner == nil {
		return refuse(RefuseInstruction, "There is no transaction for the agent to sign.", nil)
	}
	m := &tx.Message
	if m.FeePayer() != f.Agent || f.Agent.IsZero() {
		return refuse(RefuseFeePayer, "What the agent signs is not paid for by the agent's key.",
			map[string]any{"fee_payer": m.FeePayer().String(), "agent": f.Agent.String()})
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse(RefuseSigners, "What the agent signs needs a signature from someone other than the agent's key.",
			map[string]any{"required_signers": m.Header.NumRequiredSignatures})
	}
	if len(m.Lookups) > 0 {
		return refuse(RefuseInstruction, "What the agent signs loads accounts from a lookup table; it needs none.", map[string]any{"lookups": len(m.Lookups)})
	}
	ixs, err := m.Decompile(nil)
	if err != nil {
		return refuse(RefuseInstruction, "What the agent signs could not be read.", map[string]any{"error": err.Error()})
	}
	want, err := squads.FromWallet(inner)
	if err != nil {
		return refuse(RefuseMessageMismatch, "The checked Squads transaction could not be put in Squads form.", map[string]any{"error": err.Error()})
	}
	wantTx, _, err := squads.TransactionAddress(f.Multisig, f.TransactionIndex)
	if err != nil {
		return refuse(RefuseInstruction, "The Squads transaction's address could not be worked out.", map[string]any{"error": err.Error()})
	}
	wantProp, _, err := squads.ProposalAddress(f.Multisig, f.TransactionIndex)
	if err != nil {
		return refuse(RefuseInstruction, "The proposal's address could not be worked out.", map[string]any{"error": err.Error()})
	}
	vtc, pc, limits, prices := -1, -1, 0, 0
	var memo *string
	for i, ix := range ixs {
		at := func(d map[string]any) map[string]any {
			if d == nil {
				d = map[string]any{}
			}
			d["instruction"] = i
			return d
		}
		switch ix.ProgramID {
		case wallet.ComputeBudgetProgram:
			if r, ok := checkComputeBudget(ix, f.MaxComputeUnitPrice, &limits, &prices); !ok {
				return refuse(RefuseInstruction, r, at(nil))
			}
		case squads.ProgramID:
			switch name := squads.InstructionName(ix.Data); name {
			case "vault_transaction_create":
				if !wantCreate {
					return refuse(RefuseInstruction, "The proposal's transaction also creates a Squads transaction.", at(nil))
				}
				if vtc >= 0 || pc >= 0 {
					return refuse(RefuseInstruction, "What the agent signs creates more than one Squads transaction, or creates it after the proposal.", at(nil))
				}
				vtc = i
				if r := checkSquadsAccounts(ix, f, wantTx, "Squads transaction", true); r != nil {
					return *r
				}
				args, err := squads.DecodeVaultTransactionCreate(ix.Data)
				if err != nil {
					return refuse(RefuseMessageMismatch, "The Squads transaction in what the agent signs could not be read.", at(map[string]any{"error": err.Error()}))
				}
				if args.VaultIndex != f.VaultIndex {
					return refuse(RefuseMessageMismatch, fmt.Sprintf("What the agent signs would spend from treasury %d, not treasury %d.", args.VaultIndex, f.VaultIndex),
						at(map[string]any{"vault_index": args.VaultIndex, "want_vault_index": f.VaultIndex}))
				}
				if args.EphemeralSigners != 0 {
					return refuse(RefuseSigners, "What the agent signs asks for extra signing accounts that a transfer does not need.",
						at(map[string]any{"ephemeral_signers": args.EphemeralSigners}))
				}
				if args.Memo != nil && len(*args.Memo) > f.MaxMemoBytes {
					return refuse(RefuseInstruction, "What the agent signs carries a note longer than allowed.", at(map[string]any{"memo_bytes": len(*args.Memo)}))
				}
				memo = args.Memo
				got, err := squads.DecodeMessage(args.TransactionMessage)
				if err != nil {
					return refuse(RefuseMessageMismatch, "The Squads transaction in what the agent signs could not be read.", at(map[string]any{"error": err.Error()}))
				}
				if diff := squads.Diff(want, got); diff != nil {
					return refuse(RefuseMessageMismatch, "What the agent signs carries a different transaction from the one that was checked.",
						at(map[string]any{"field": diff.Field, "want": diff.Want, "got": diff.Got}))
				}
			case "proposal_create":
				if !wantPropose {
					return refuse(RefuseInstruction, "The step that creates the Squads transaction also proposes it; proposing is a separate step.", at(nil))
				}
				if pc >= 0 || (wantCreate && vtc < 0) {
					return refuse(RefuseInstruction, "What the agent signs creates more than one proposal, or creates it before the Squads transaction.", at(nil))
				}
				pc = i
				args, err := squads.DecodeProposalCreate(ix.Data)
				if err != nil {
					return refuse(RefuseInstruction, "The proposal in what the agent signs could not be read.", at(map[string]any{"error": err.Error()}))
				}
				if args.TransactionIndex != f.TransactionIndex {
					return refuse(RefuseIndexMismatch, fmt.Sprintf("The proposal is for transaction %d, but the Squads transaction is %d.", args.TransactionIndex, f.TransactionIndex),
						at(map[string]any{"proposal_index": args.TransactionIndex, "want_index": f.TransactionIndex}))
				}
				if args.Draft {
					return refuse(RefuseInstruction, "The proposal would be proposed as a draft, which signers do not see as open.", at(nil))
				}
				if r := checkSquadsAccounts(ix, f, wantProp, "proposal", false); r != nil {
					return *r
				}
			default:
				// Whatever the chain lets the key do (a team may give it
				// Vote or Execute), Mandate's own rule is that the agent only
				// proposes: no vote, approval, rejection, cancellation,
				// execution, config change, batch or spending-limit use.
				if name == "" {
					name = "an unknown instruction"
				}
				return refuse(RefuseAgentMayOnlyPropose, fmt.Sprintf("What the agent signs calls Squads %s. Mandate's agent only proposes; it never signs, carries out or changes your Squads.", name),
					at(map[string]any{"squads_instruction": name}))
			}
		default:
			return refuse(RefuseProgram, fmt.Sprintf("What the agent signs calls program %s; only Squads and the compute budget are allowed.", ix.ProgramID),
				at(map[string]any{"program": ix.ProgramID.String()}))
		}
	}
	if (wantCreate && vtc < 0) || (wantPropose && pc < 0) {
		return refuse(RefuseInstruction, "What the agent signs must create one Squads transaction and one proposal.", map[string]any{"vault_transaction": vtc >= 0, "proposal": pc >= 0})
	}
	// Second gate: the platform's inspector (W2) with no approve allowed.
	// It is looser than the checks above (it does not compare the message),
	// so it can only add a refusal, never lift one.
	if err := wallet.Inspect(tx, nil, wallet.Policy{Wallet: f.Agent, MaxComputeUnitPrice: f.MaxComputeUnitPrice,
		Squads: &wallet.SquadsPolicy{Multisig: f.Multisig, VaultIndex: f.VaultIndex}}); err != nil {
		d := map[string]any{"platform_inspector": err.Error()}
		var ie *wallet.InspectError
		if errors.As(err, &ie) {
			d["platform_reason"] = ie.Reason
		}
		return refuse(RefuseInstruction, "The platform's transaction inspector refused what the agent signs.", d)
	}
	d := map[string]any{"transaction_index": f.TransactionIndex, "squads_transaction": wantTx.String(), "squads_proposal": wantProp.String(),
		"multisig": f.Multisig.String(), "vault_index": f.VaultIndex, "instructions": len(ixs)}
	if memo != nil {
		d["memo"] = *memo
	}
	return pass(StepOuter, fmt.Sprintf("The transaction the agent signs proposes exactly the checked transaction as Squads proposal %d, and does nothing else.", f.TransactionIndex), d)
}

// checkSquadsAccounts checks a create instruction's five accounts:
// multisig, the PDA for the index, the agent as creator and rent payer,
// and the System program.
func checkSquadsAccounts(ix wallet.Instruction, f Filing, wantPDA wallet.PublicKey, what string, multisigWritable bool) *Result {
	r := func(reason, sentence string, d map[string]any) *Result {
		x := fail(StepOuter, reason, sentence, d)
		return &x
	}
	if len(ix.Accounts) != 5 {
		return r(RefuseInstruction, fmt.Sprintf("The %s instruction has %d accounts, not 5.", what, len(ix.Accounts)), nil)
	}
	if a := ix.Accounts[0].PubKey; a != f.Multisig {
		return r(RefuseInstruction, fmt.Sprintf("The %s is in another Squads.", what), map[string]any{"multisig": a.String(), "want_multisig": f.Multisig.String()})
	}
	if a := ix.Accounts[1].PubKey; a != wantPDA {
		d := map[string]any{"account": a.String(), "want_account": wantPDA.String()}
		// Name the index it does belong to when it is a nearby one.
		for delta := uint64(1); delta <= 8; delta++ {
			for _, idx := range []uint64{f.TransactionIndex + delta, f.TransactionIndex - delta} {
				var pda wallet.PublicKey
				if what == "proposal" {
					pda, _, _ = squads.ProposalAddress(f.Multisig, idx)
				} else {
					pda, _, _ = squads.TransactionAddress(f.Multisig, idx)
				}
				if pda == a {
					d["index"] = idx
					return r(RefuseIndexMismatch, fmt.Sprintf("The %s is for transaction %d, not %d.", what, idx, f.TransactionIndex), d)
				}
			}
		}
		return r(RefuseIndexMismatch, fmt.Sprintf("The %s account is not the one for transaction %d.", what, f.TransactionIndex), d)
	}
	if a := ix.Accounts[2].PubKey; a != f.Agent || !ix.Accounts[2].IsSigner {
		return r(RefuseSigners, fmt.Sprintf("The %s is not created by the agent's key.", what), map[string]any{"creator": a.String()})
	}
	if a := ix.Accounts[3].PubKey; a != f.Agent {
		return r(RefuseFeePayer, fmt.Sprintf("The %s's rent is not paid by the agent's key.", what), map[string]any{"rent_payer": a.String()})
	}
	if ix.Accounts[4].PubKey != wallet.SystemProgram {
		return r(RefuseInstruction, fmt.Sprintf("The %s instruction does not name the System program.", what), nil)
	}
	if multisigWritable && !ix.Accounts[0].IsWritable {
		return r(RefuseInstruction, "The Squads transaction instruction does not mark your Squads writable.", nil)
	}
	return nil
}
