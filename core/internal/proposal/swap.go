package proposal

import (
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/squads"
)

// BuildSwapMessage compiles a swap's instructions into the vault message:
// v0, the vault as fee payer and only signer, every account a given lookup
// table holds taken from it (signers and program ids stay static, as the
// runtime requires). The tables are the chain's, in the route's order.
func BuildSwapMessage(vault wallet.PublicKey, ixs []wallet.Instruction, tables []wallet.LookupTable, blockhash wallet.Hash) (*wallet.Message, error) {
	if vault.IsZero() || len(ixs) == 0 {
		return nil, errors.New("proposal: nothing to compile")
	}
	for _, ix := range ixs {
		for _, a := range ix.Accounts {
			if a.IsSigner && a.PubKey != vault {
				return nil, fmt.Errorf("proposal: the swap needs a signature from %s, not only the vault", a.PubKey)
			}
		}
	}
	tx, err := wallet.Compile(vault, ixs, blockhash, tables)
	if err != nil {
		return nil, err
	}
	return &tx.Message, nil
}

// SplitFiling is a filing in two transactions: create carries the vault
// transaction, propose the proposal for the same index.
type SplitFiling struct {
	Create, Propose   *wallet.Transaction
	TransactionIndex  uint64
	SquadsTransaction wallet.PublicKey
	SquadsProposal    wallet.PublicKey
	CreateSize        int
	ProposeSize       int
}

// FilingSize is the one-transaction filing's size in bytes, whether or not
// it fits (BuildFiling refuses one over MaxTransactionSize).
func FilingSize(s FilingSpec) (int, error) {
	create, propose, err := filingInstructions(s)
	if err != nil {
		return 0, err
	}
	tx, err := wallet.Compile(s.Agent, append(create, propose), s.Blockhash, nil)
	if err != nil {
		return 0, err
	}
	return len(tx.Serialize()), nil
}

// BuildSplitFiling builds the two transactions of a split filing; each must
// fit a packet.
func BuildSplitFiling(s FilingSpec) (*SplitFiling, error) {
	create, propose, err := filingInstructions(s)
	if err != nil {
		return nil, err
	}
	t1, err := wallet.Compile(s.Agent, create, s.Blockhash, nil)
	if err != nil {
		return nil, err
	}
	t2, err := wallet.Compile(s.Agent, []wallet.Instruction{propose}, s.Blockhash, nil)
	if err != nil {
		return nil, err
	}
	out := &SplitFiling{Create: t1, Propose: t2, TransactionIndex: s.TransactionIndex,
		CreateSize: len(t1.Serialize()), ProposeSize: len(t2.Serialize())}
	if out.CreateSize > MaxTransactionSize {
		return nil, fmt.Errorf("proposal: the vault transaction alone is %d bytes, over the %d byte limit", out.CreateSize, MaxTransactionSize)
	}
	out.SquadsTransaction, _, _ = squads.TransactionAddress(s.Multisig, s.TransactionIndex)
	out.SquadsProposal, _, _ = squads.ProposalAddress(s.Multisig, s.TransactionIndex)
	return out, nil
}

// filingInstructions are the create instructions (compute budget, if any,
// then vault_transaction_create) and proposal_create.
func filingInstructions(s FilingSpec) ([]wallet.Instruction, wallet.Instruction, error) {
	if s.Inner == nil || s.Agent.IsZero() || s.Multisig.IsZero() || s.TransactionIndex == 0 {
		return nil, wallet.Instruction{}, errors.New("proposal: incomplete filing spec")
	}
	vault, _, err := squads.VaultAddress(s.Multisig, s.VaultIndex)
	if err != nil {
		return nil, wallet.Instruction{}, err
	}
	if s.Inner.FeePayer() != vault {
		return nil, wallet.Instruction{}, fmt.Errorf("proposal: inner message is paid by %s, not vault %d", s.Inner.FeePayer(), s.VaultIndex)
	}
	msg, err := squads.FromWallet(s.Inner)
	if err != nil {
		return nil, wallet.Instruction{}, err
	}
	compact, err := msg.Encode()
	if err != nil {
		return nil, wallet.Instruction{}, err
	}
	var ixs []wallet.Instruction
	if s.ComputeUnitLimit > 0 {
		ixs = append(ixs, wallet.SetComputeUnitLimit(s.ComputeUnitLimit))
	}
	if s.ComputeUnitPrice > 0 {
		ixs = append(ixs, wallet.SetComputeUnitPrice(s.ComputeUnitPrice))
	}
	memo := ""
	if s.Memo != nil {
		memo = *s.Memo
	}
	vtc, _, err := wallet.SquadsVaultTransactionCreate(s.Multisig, s.Agent, s.Agent, s.TransactionIndex, s.VaultIndex, 0, compact, memo)
	if err != nil {
		return nil, wallet.Instruction{}, err
	}
	pc, _, err := wallet.SquadsProposalCreate(s.Multisig, s.Agent, s.Agent, s.TransactionIndex, false)
	if err != nil {
		return nil, wallet.Instruction{}, err
	}
	return append(ixs, vtc), pc, nil
}

// SignSplitFiling signs both transactions of a split filing only if the
// outer check passes on the exact pair about to be signed and the signer is
// the agent the filing names.
func SignSplitFiling(create, propose *wallet.Transaction, inner *wallet.Message, spec FilingSpec, maxComputeUnitPrice uint64, s Signer) (*wallet.Transaction, *wallet.Transaction, guard.Result, error) {
	if create == nil || propose == nil || s == nil {
		return nil, nil, guard.Result{}, errors.New("proposal: nothing to sign")
	}
	if s.PublicKey() != spec.Agent {
		return nil, nil, guard.Result{}, ErrSignerNotAgent
	}
	t1, err := wallet.DecodeTransaction(create.Serialize())
	if err != nil {
		return nil, nil, guard.Result{}, err
	}
	t2, err := wallet.DecodeTransaction(propose.Serialize())
	if err != nil {
		return nil, nil, guard.Result{}, err
	}
	r := guard.CheckOuterSplit(t1, t2, inner, spec.GuardFiling(maxComputeUnitPrice))
	if !r.OK {
		return nil, nil, r, fmt.Errorf("proposal: outer check refused: %s", r.Reason)
	}
	for _, tx := range []*wallet.Transaction{t1, t2} {
		if _, err := s.SignTransaction(tx); err != nil {
			return nil, nil, r, err
		}
		if err := wallet.Verify(tx); err != nil {
			return nil, nil, r, err
		}
	}
	return t1, t2, r, nil
}
