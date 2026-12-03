// Package proposal builds what the agent files: the vault message (one
// transfer from the vault to the named account) and the Squads filing
// that wraps it (vault_transaction_create and proposal_create), both in Go
// from the program's published layout. This is option (a) of spike S5's
// fallback: the signing path does not depend on the proposer sidecar,
// which is kept for status reads and as a cross-check.
package proposal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/squads"
)

// MaxTransactionSize is Solana's packet limit for a wire transaction.
const MaxTransactionSize = 1232

// MessageOptions adds optional parts to the vault message. Compute budget
// inside a vault message runs by CPI at execution; leave it zero unless a
// test calls for it.
type MessageOptions struct {
	ComputeUnitLimit uint32
	ComputeUnitPrice uint64
	// Blockhash is carried in the wire form only (the Squads form has no
	// blockhash; simulation replaces it).
	Blockhash wallet.Hash
}

// TransferInstructions are the instructions that carry the plan.
func TransferInstructions(t guard.Transfer) ([]wallet.Instruction, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	if t.Native {
		ix := wallet.SystemTransfer(t.Vault, t.Destination, t.Amount)
		return []wallet.Instruction{ix}, nil
	}
	src, err := t.SourceAccount()
	if err != nil {
		return nil, err
	}
	dst, err := t.DestAccount()
	if err != nil {
		return nil, err
	}
	var ixs []wallet.Instruction
	if t.CreateDestinationAccount {
		create, ata, err := wallet.CreateATAIdempotent(t.Vault, t.Destination, t.Mint, t.TokenProgram)
		if err != nil {
			return nil, err
		}
		if ata != dst {
			return nil, errors.New("proposal: the destination account is not its associated token account, so it cannot be created")
		}
		ixs = append(ixs, create)
	}
	ixs = append(ixs, wallet.TransferChecked(t.TokenProgram, src, t.Mint, dst, t.Vault, t.Amount, t.Decimals))
	return ixs, nil
}

// BuildTransferMessage compiles the vault message: legacy wire form, the
// vault as fee payer and only signer. Store Serialize() as
// proposal.inner_message.
func BuildTransferMessage(t guard.Transfer, o MessageOptions) (*wallet.Message, error) {
	ixs, err := TransferInstructions(t)
	if err != nil {
		return nil, err
	}
	var pre []wallet.Instruction
	if o.ComputeUnitLimit > 0 {
		pre = append(pre, wallet.SetComputeUnitLimit(o.ComputeUnitLimit))
	}
	if o.ComputeUnitPrice > 0 {
		pre = append(pre, wallet.SetComputeUnitPrice(o.ComputeUnitPrice))
	}
	tx, err := wallet.Compile(t.Vault, append(pre, ixs...), o.Blockhash, nil)
	if err != nil {
		return nil, err
	}
	return &tx.Message, nil
}

// InnerHash is sha256 of the wire message, hex (proposal.inner_hash).
func InnerHash(m *wallet.Message) string {
	h := sha256.Sum256(m.Serialize())
	return hex.EncodeToString(h[:])
}

// FilingSpec is what BuildFiling needs.
type FilingSpec struct {
	Multisig   wallet.PublicKey
	VaultIndex uint8
	// TransactionIndex is the multisig's transaction_index plus one, read
	// from the chain just before building.
	TransactionIndex uint64
	Agent            wallet.PublicKey
	Inner            *wallet.Message
	Blockhash        wallet.Hash
	ComputeUnitLimit uint32
	ComputeUnitPrice uint64
	Memo             *string
}

// Filing is the unsigned filing transaction and the accounts it creates.
type Filing struct {
	Tx                *wallet.Transaction
	TransactionIndex  uint64
	Vault             wallet.PublicKey
	SquadsTransaction wallet.PublicKey
	SquadsProposal    wallet.PublicKey
	Size              int
}

// BuildFiling builds the transaction the agent signs: optional compute
// budget, vault_transaction_create carrying the inner message in Squads'
// compact form, and proposal_create (not a draft) for the same index. The
// agent is fee payer, creator and rent payer. Nothing here can build an
// approve or an execute.
func BuildFiling(s FilingSpec) (*Filing, error) {
	if s.Inner == nil || s.Agent.IsZero() || s.Multisig.IsZero() || s.TransactionIndex == 0 {
		return nil, errors.New("proposal: incomplete filing spec")
	}
	vault, _, err := squads.VaultAddress(s.Multisig, s.VaultIndex)
	if err != nil {
		return nil, err
	}
	if s.Inner.FeePayer() != vault {
		return nil, fmt.Errorf("proposal: inner message is paid by %s, not vault %d (%s)", s.Inner.FeePayer(), s.VaultIndex, vault)
	}
	msg, err := squads.FromWallet(s.Inner)
	if err != nil {
		return nil, err
	}
	compact, err := msg.Encode()
	if err != nil {
		return nil, err
	}
	var ixs []wallet.Instruction
	if s.ComputeUnitLimit > 0 {
		ixs = append(ixs, wallet.SetComputeUnitLimit(s.ComputeUnitLimit))
	}
	if s.ComputeUnitPrice > 0 {
		ixs = append(ixs, wallet.SetComputeUnitPrice(s.ComputeUnitPrice))
	}
	// The two instructions come from the platform's W2 builders; the squads
	// package's own builders are pinned byte for byte to them in tests.
	memo := ""
	if s.Memo != nil {
		if *s.Memo == "" {
			return nil, errors.New("proposal: an empty memo cannot be told from none")
		}
		memo = *s.Memo
	}
	vtc, _, err := wallet.SquadsVaultTransactionCreate(s.Multisig, s.Agent, s.Agent, s.TransactionIndex, s.VaultIndex, 0, compact, memo)
	if err != nil {
		return nil, err
	}
	pc, _, err := wallet.SquadsProposalCreate(s.Multisig, s.Agent, s.Agent, s.TransactionIndex, false)
	if err != nil {
		return nil, err
	}
	tx, err := wallet.Compile(s.Agent, append(ixs, vtc, pc), s.Blockhash, nil)
	if err != nil {
		return nil, err
	}
	size := len(tx.Serialize())
	if size > MaxTransactionSize {
		return nil, fmt.Errorf("proposal: filing is %d bytes, over the %d byte limit", size, MaxTransactionSize)
	}
	ta, _, _ := squads.TransactionAddress(s.Multisig, s.TransactionIndex)
	pa, _, _ := squads.ProposalAddress(s.Multisig, s.TransactionIndex)
	return &Filing{Tx: tx, TransactionIndex: s.TransactionIndex, Vault: vault, SquadsTransaction: ta, SquadsProposal: pa, Size: size}, nil
}

// GuardFiling is the outer check's expectation for this spec.
func (s FilingSpec) GuardFiling(maxComputeUnitPrice uint64) guard.Filing {
	memo := 0
	if s.Memo != nil {
		memo = len(*s.Memo)
	}
	return guard.Filing{Multisig: s.Multisig, VaultIndex: s.VaultIndex, TransactionIndex: s.TransactionIndex, Agent: s.Agent,
		MaxComputeUnitPrice: maxComputeUnitPrice, MaxMemoBytes: memo}
}
