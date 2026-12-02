package squads

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// VaultTransactionCreateArgs is vault_transaction_create's argument.
type VaultTransactionCreateArgs struct {
	VaultIndex       uint8
	EphemeralSigners uint8
	// TransactionMessage is the compact message bytes (Message.Encode).
	TransactionMessage []byte
	Memo               *string
}

// EncodeVaultTransactionCreate writes the instruction data: discriminator,
// vault_index u8, ephemeral_signers u8, transaction_message Vec<u8> (u32
// length), memo Option<String>.
func EncodeVaultTransactionCreate(a VaultTransactionCreateArgs) []byte {
	out := append([]byte(nil), VaultTransactionCreateDiscriminator[:]...)
	out = append(out, a.VaultIndex, a.EphemeralSigners)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(a.TransactionMessage)))
	out = append(out, a.TransactionMessage...)
	if a.Memo == nil {
		out = append(out, 0)
	} else {
		out = append(out, 1)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(*a.Memo)))
		out = append(out, *a.Memo...)
	}
	return out
}

// DecodeVaultTransactionCreate reads the instruction data. Trailing bytes
// are refused.
func DecodeVaultTransactionCreate(data []byte) (*VaultTransactionCreateArgs, error) {
	r := &rd{b: data}
	if err := r.disc(VaultTransactionCreateDiscriminator); err != nil {
		return nil, err
	}
	a := &VaultTransactionCreateArgs{}
	var err error
	if a.VaultIndex, err = r.u8(); err != nil {
		return nil, err
	}
	if a.EphemeralSigners, err = r.u8(); err != nil {
		return nil, err
	}
	n, err := r.vecLen(1)
	if err != nil {
		return nil, err
	}
	if a.TransactionMessage, err = r.bytesN(n); err != nil {
		return nil, err
	}
	tag, err := r.u8()
	if err != nil {
		return nil, err
	}
	switch tag {
	case 0:
	case 1:
		n, err := r.vecLen(1)
		if err != nil {
			return nil, err
		}
		b, err := r.take(n)
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(b) {
			return nil, errors.New("squads: memo is not UTF-8")
		}
		s := string(b)
		a.Memo = &s
	default:
		return nil, fmt.Errorf("squads: memo option tag %d", tag)
	}
	if r.at != len(data) {
		return nil, fmt.Errorf("squads: %d trailing bytes after vault_transaction_create", len(data)-r.at)
	}
	return a, nil
}

// ProposalCreateArgs is proposal_create's argument.
type ProposalCreateArgs struct {
	TransactionIndex uint64
	Draft            bool
}

// EncodeProposalCreate writes the instruction data.
func EncodeProposalCreate(a ProposalCreateArgs) []byte {
	out := append([]byte(nil), ProposalCreateDiscriminator[:]...)
	out = binary.LittleEndian.AppendUint64(out, a.TransactionIndex)
	if a.Draft {
		return append(out, 1)
	}
	return append(out, 0)
}

// DecodeProposalCreate reads the instruction data.
func DecodeProposalCreate(data []byte) (*ProposalCreateArgs, error) {
	r := &rd{b: data}
	if err := r.disc(ProposalCreateDiscriminator); err != nil {
		return nil, err
	}
	idx, err := r.u64()
	if err != nil {
		return nil, err
	}
	d, err := r.u8()
	if err != nil {
		return nil, err
	}
	if d > 1 {
		return nil, fmt.Errorf("squads: draft flag %d", d)
	}
	if r.at != len(data) {
		return nil, fmt.Errorf("squads: %d trailing bytes after proposal_create", len(data)-r.at)
	}
	return &ProposalCreateArgs{TransactionIndex: idx, Draft: d == 1}, nil
}

// VaultTransactionCreate builds the instruction. Accounts, in the IDL's
// order: multisig (writable), transaction PDA (writable), creator (signer),
// rent payer (writable signer), System program.
func VaultTransactionCreate(multisig wallet.PublicKey, index uint64, creator, rentPayer wallet.PublicKey, a VaultTransactionCreateArgs) (wallet.Instruction, error) {
	tx, _, err := TransactionAddress(multisig, index)
	if err != nil {
		return wallet.Instruction{}, err
	}
	return wallet.Instruction{ProgramID: ProgramID, Data: EncodeVaultTransactionCreate(a), Accounts: []wallet.AccountMeta{
		{PubKey: multisig, IsWritable: true},
		{PubKey: tx, IsWritable: true},
		{PubKey: creator, IsSigner: true},
		{PubKey: rentPayer, IsSigner: true, IsWritable: true},
		{PubKey: wallet.SystemProgram},
	}}, nil
}

// ProposalCreate builds the instruction. Accounts: multisig, proposal PDA
// (writable), creator (signer), rent payer (writable signer), System
// program.
func ProposalCreate(multisig wallet.PublicKey, index uint64, creator, rentPayer wallet.PublicKey, draft bool) (wallet.Instruction, error) {
	p, _, err := ProposalAddress(multisig, index)
	if err != nil {
		return wallet.Instruction{}, err
	}
	return wallet.Instruction{ProgramID: ProgramID, Data: EncodeProposalCreate(ProposalCreateArgs{TransactionIndex: index, Draft: draft}),
		Accounts: []wallet.AccountMeta{
			{PubKey: multisig},
			{PubKey: p, IsWritable: true},
			{PubKey: creator, IsSigner: true},
			{PubKey: rentPayer, IsSigner: true, IsWritable: true},
			{PubKey: wallet.SystemProgram},
		}}, nil
}

// InstructionName names a Squads instruction from its discriminator, for
// refusal sentences; "" when unknown.
func InstructionName(data []byte) string {
	if len(data) < 8 {
		return ""
	}
	switch [8]byte(data[:8]) {
	case VaultTransactionCreateDiscriminator:
		return "vault_transaction_create"
	case ProposalCreateDiscriminator:
		return "proposal_create"
	case ProposalApproveDiscriminator:
		return "proposal_approve"
	case VaultTransactionExecuteDiscriminator:
		return "vault_transaction_execute"
	}
	return ""
}
