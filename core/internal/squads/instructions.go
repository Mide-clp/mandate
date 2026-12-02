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

// instructionNames are every instruction in the Squads v4 IDL (2.1.0),
// keyed by discriminator, so a refusal can say which one it saw.
var instructionNames = func() map[[8]byte]string {
	out := map[[8]byte]string{}
	for _, n := range []string{
		"program_config_init", "program_config_set_authority", "program_config_set_multisig_creation_fee",
		"program_config_set_treasury", "multisig_create", "multisig_create_v2", "multisig_add_member",
		"multisig_remove_member", "multisig_set_time_lock", "multisig_change_threshold",
		"multisig_set_config_authority", "multisig_set_rent_collector", "multisig_add_spending_limit",
		"multisig_remove_spending_limit", "config_transaction_create", "config_transaction_execute",
		"vault_transaction_create", "transaction_buffer_create", "transaction_buffer_close",
		"transaction_buffer_extend", "vault_transaction_create_from_buffer", "vault_transaction_execute",
		"batch_create", "batch_add_transaction", "batch_execute_transaction", "proposal_create",
		"proposal_activate", "proposal_approve", "proposal_reject", "proposal_cancel", "proposal_cancel_v2",
		"spending_limit_use", "config_transaction_accounts_close", "vault_transaction_accounts_close",
		"vault_batch_transaction_account_close", "batch_accounts_close",
	} {
		out[anchorDiscriminator("global", n)] = n
	}
	return out
}()

// InstructionName names a Squads instruction from its discriminator; ""
// when the data is not a known Squads v4 instruction.
func InstructionName(data []byte) string {
	if len(data) < 8 {
		return ""
	}
	return instructionNames[[8]byte(data[:8])]
}
