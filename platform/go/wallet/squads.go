package wallet

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

// Squads v4: the builders and the inspector policy for a vault transaction proposal to a multisig.
// Account layouts, argument encodings and seeds follow Squads-Protocol/v4.
// Source: programs/squads_multisig_program, Anchor 0.29, and its IDL.

// Squads v4 PDA seeds (state/seeds.rs).
var (
	squadsSeedPrefix      = []byte("multisig")
	squadsSeedVault       = []byte("vault")
	squadsSeedTransaction = []byte("transaction")
	squadsSeedProposal    = []byte("proposal")
)

// anchorDiscriminator gives the first eight data bytes of an Anchor instruction: sha256("global:<name>")[:8].
func anchorDiscriminator(name string) [8]byte {
	h := sha256.Sum256([]byte("global:" + name))
	var d [8]byte
	copy(d[:], h[:8])
	return d
}

var (
	squadsVaultTransactionCreate = anchorDiscriminator("vault_transaction_create")
	squadsProposalCreate         = anchorDiscriminator("proposal_create")
	squadsProposalApprove        = anchorDiscriminator("proposal_approve")
)

// squadsNames gives the name of each Squads v4 instruction from its discriminator.
// Thus a refusal can name the instruction.
var squadsNames = func() map[[8]byte]string {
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
		out[anchorDiscriminator(n)] = n
	}
	return out
}()

// SquadsVaultAddress is the vault PDA of the multisig for the vault index.
func SquadsVaultAddress(multisig PublicKey, vaultIndex uint8) (PublicKey, error) {
	k, _, err := FindProgramAddress([][]byte{squadsSeedPrefix, multisig[:], squadsSeedVault, {vaultIndex}}, SquadsV4Program)
	return k, err
}

// SquadsTransactionAddress is the transaction PDA of the multisig for the transaction index.
func SquadsTransactionAddress(multisig PublicKey, transactionIndex uint64) (PublicKey, error) {
	var ix [8]byte
	binary.LittleEndian.PutUint64(ix[:], transactionIndex)
	k, _, err := FindProgramAddress([][]byte{squadsSeedPrefix, multisig[:], squadsSeedTransaction, ix[:]}, SquadsV4Program)
	return k, err
}

// SquadsProposalAddress is the proposal PDA for the transaction index of the multisig.
func SquadsProposalAddress(multisig PublicKey, transactionIndex uint64) (PublicKey, error) {
	var ix [8]byte
	binary.LittleEndian.PutUint64(ix[:], transactionIndex)
	k, _, err := FindProgramAddress([][]byte{squadsSeedPrefix, multisig[:], squadsSeedTransaction, ix[:], squadsSeedProposal}, SquadsV4Program)
	return k, err
}

// SquadsTransactionMessage encodes the instructions for the vault as a Squads TransactionMessage.
// The format has u8 counts, u8 key and instruction lengths, u16 data lengths and no lookup tables.
// The vault is the first key.
// The vault is the only signer that the caller does not supply.
func SquadsTransactionMessage(vault PublicKey, ixs []Instruction) ([]byte, error) {
	tx, err := Compile(vault, ixs, Hash{}, nil)
	if err != nil {
		return nil, err
	}
	m := tx.Message
	h := m.Header
	if len(m.AccountKeys) > 255 || len(m.Instructions) > 255 {
		return nil, errors.New("squads message: more than 255 keys or instructions")
	}
	out := []byte{h.NumRequiredSignatures, h.NumRequiredSignatures - h.NumReadonlySignedAccounts,
		byte(len(m.AccountKeys) - int(h.NumRequiredSignatures) - int(h.NumReadonlyUnsignedAccounts)),
		byte(len(m.AccountKeys))}
	for _, k := range m.AccountKeys {
		out = append(out, k[:]...)
	}
	out = append(out, byte(len(m.Instructions)))
	for i, c := range m.Instructions {
		if len(c.Accounts) > 255 || len(c.Data) > 0xffff {
			return nil, fmt.Errorf("squads message: instruction %d too large", i)
		}
		out = append(out, c.ProgramIDIndex, byte(len(c.Accounts)))
		out = append(out, c.Accounts...)
		out = binary.LittleEndian.AppendUint16(out, uint16(len(c.Data)))
		out = append(out, c.Data...)
	}
	return append(out, 0), nil // no address table lookups
}

// borshOptString appends a Borsh Option<String>. "" is None.
func borshOptString(out []byte, s string) []byte {
	if s == "" {
		return append(out, 0)
	}
	out = append(out, 1)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(s)))
	return append(out, s...)
}

// SquadsVaultTransactionCreate makes a vault transaction for the vault at vaultIndex.
// message comes from SquadsTransactionMessage.
// transactionIndex must be the current transaction index of the multisig plus one.
// It returns the transaction PDA. memo "" means no memo.
func SquadsVaultTransactionCreate(multisig, creator, rentPayer PublicKey, transactionIndex uint64, vaultIndex, ephemeralSigners uint8, message []byte, memo string) (Instruction, PublicKey, error) {
	txAcct, err := SquadsTransactionAddress(multisig, transactionIndex)
	if err != nil {
		return Instruction{}, PublicKey{}, err
	}
	d := append([]byte(nil), squadsVaultTransactionCreate[:]...)
	d = append(d, vaultIndex, ephemeralSigners)
	d = binary.LittleEndian.AppendUint32(d, uint32(len(message)))
	d = append(d, message...)
	d = borshOptString(d, memo)
	return Instruction{ProgramID: SquadsV4Program, Data: d, Accounts: []AccountMeta{
		{PubKey: multisig, IsWritable: true}, {PubKey: txAcct, IsWritable: true}, {PubKey: creator, IsSigner: true},
		{PubKey: rentPayer, IsSigner: true, IsWritable: true}, {PubKey: SystemProgram}}}, txAcct, nil
}

// SquadsProposalCreate opens the proposal for the transaction at transactionIndex.
// If draft is set, the proposal is a draft.
// It returns the proposal PDA.
func SquadsProposalCreate(multisig, creator, rentPayer PublicKey, transactionIndex uint64, draft bool) (Instruction, PublicKey, error) {
	prop, err := SquadsProposalAddress(multisig, transactionIndex)
	if err != nil {
		return Instruction{}, PublicKey{}, err
	}
	d := append([]byte(nil), squadsProposalCreate[:]...)
	d = binary.LittleEndian.AppendUint64(d, transactionIndex)
	if draft {
		d = append(d, 1)
	} else {
		d = append(d, 0)
	}
	return Instruction{ProgramID: SquadsV4Program, Data: d, Accounts: []AccountMeta{
		{PubKey: multisig}, {PubKey: prop, IsWritable: true}, {PubKey: creator, IsSigner: true},
		{PubKey: rentPayer, IsSigner: true, IsWritable: true}, {PubKey: SystemProgram}}}, prop, nil
}

// SquadsProposalApprove is the approval by member of the proposal at transactionIndex.
// memo "" means no memo.
func SquadsProposalApprove(multisig, member PublicKey, transactionIndex uint64, memo string) (Instruction, error) {
	prop, err := SquadsProposalAddress(multisig, transactionIndex)
	if err != nil {
		return Instruction{}, err
	}
	d := borshOptString(append([]byte(nil), squadsProposalApprove[:]...), memo)
	return Instruction{ProgramID: SquadsV4Program, Data: d, Accounts: []AccountMeta{
		{PubKey: multisig}, {PubKey: member, IsSigner: true, IsWritable: true}, {PubKey: prop, IsWritable: true}}}, nil
}

// inspectSquads allows vault_transaction_create and proposal_create for the multisig of the policy.
// With AllowApprove, it also allows proposal_approve.
// The wallet must be the creator, rent payer or member.
// A vault transaction must be for the vault of the policy.
// It refuses all other Squads instructions.
func inspectSquads(ix Instruction, p Policy) error {
	sp := p.Squads
	if sp == nil {
		return refuse(RefuseProgram, "no Squads multisig is pinned")
	}
	if len(ix.Data) < 8 {
		return refuse(RefuseSquads, "short Squads instruction")
	}
	var disc [8]byte
	copy(disc[:], ix.Data[:8])
	args := ix.Data[8:]
	accts := func(n int) error {
		if len(ix.Accounts) != n {
			return refuse(RefuseSquads, "%d accounts, want %d", len(ix.Accounts), n)
		}
		if ix.Accounts[0].PubKey != sp.Multisig {
			return refuse(RefuseSquads, "multisig %s, not the pinned %s", ix.Accounts[0].PubKey, sp.Multisig)
		}
		return nil
	}
	creates := func() error {
		if err := accts(5); err != nil {
			return err
		}
		if ix.Accounts[2].PubKey != p.Wallet || ix.Accounts[3].PubKey != p.Wallet {
			return refuse(RefuseSquads, "creator or rent payer is not the wallet")
		}
		if ix.Accounts[4].PubKey != SystemProgram {
			return refuse(RefuseSquads, "system program account is %s", ix.Accounts[4].PubKey)
		}
		return nil
	}
	switch disc {
	case squadsVaultTransactionCreate:
		if err := creates(); err != nil {
			return err
		}
		return inspectSquadsVaultTx(args, sp)
	case squadsProposalCreate:
		if err := creates(); err != nil {
			return err
		}
		if len(args) != 9 || args[8] > 1 {
			return refuse(RefuseSquads, "malformed proposal_create arguments")
		}
		idx := binary.LittleEndian.Uint64(args[:8])
		want, err := SquadsProposalAddress(sp.Multisig, idx)
		if err != nil || ix.Accounts[1].PubKey != want {
			return refuse(RefuseSquads, "proposal account %s is not the multisig's proposal %d", ix.Accounts[1].PubKey, idx)
		}
		return nil
	case squadsProposalApprove:
		if !sp.AllowApprove {
			return refuse(RefuseSquads, "proposal_approve is not allowed")
		}
		if err := accts(3); err != nil {
			return err
		}
		if ix.Accounts[1].PubKey != p.Wallet {
			return refuse(RefuseSquads, "the approving member is not the wallet")
		}
		if _, ok := borshReadOptString(args); !ok {
			return refuse(RefuseSquads, "malformed proposal_approve arguments")
		}
		return nil
	}
	if n, ok := squadsNames[disc]; ok {
		return refuse(RefuseSquads, "Squads instruction %s is not allowed", n)
	}
	return refuse(RefuseSquads, "unknown Squads instruction %x", disc)
}

// inspectSquadsVaultTx checks VaultTransactionCreateArgs.
// The vault index must be the vault index of the policy.
// The first key of the transaction message must be that vault.
// The first key is the payer and the first signer.
func inspectSquadsVaultTx(args []byte, sp *SquadsPolicy) error {
	if len(args) < 6 {
		return refuse(RefuseSquads, "short vault_transaction_create arguments")
	}
	vaultIndex := args[0]
	if vaultIndex != sp.VaultIndex {
		return refuse(RefuseSquads, "vault index %d, not the pinned %d", vaultIndex, sp.VaultIndex)
	}
	n := int(binary.LittleEndian.Uint32(args[2:6]))
	if n > len(args)-6 {
		return refuse(RefuseSquads, "transaction message length %d past the data", n)
	}
	msg := args[6 : 6+n]
	if _, ok := borshReadOptString(args[6+n:]); !ok {
		return refuse(RefuseSquads, "malformed vault_transaction_create memo")
	}
	if len(msg) < 4+32 || msg[0] == 0 || int(msg[3]) < 1 || len(msg) < 4+32*int(msg[3]) {
		return refuse(RefuseSquads, "a transaction message with no signer key")
	}
	vault, err := SquadsVaultAddress(sp.Multisig, sp.VaultIndex)
	if err != nil {
		return refuse(RefuseSquads, "vault: %v", err)
	}
	var first PublicKey
	copy(first[:], msg[4:36])
	if first != vault {
		return refuse(RefuseSquads, "the transaction message's first signer is %s, not the vault %s", first, vault)
	}
	return nil
}

// borshReadOptString reads a Borsh Option<String>. It must be at the end of the data.
func borshReadOptString(b []byte) (string, bool) {
	switch {
	case len(b) == 1 && b[0] == 0:
		return "", true
	case len(b) >= 5 && b[0] == 1:
		n := binary.LittleEndian.Uint32(b[1:5])
		if uint64(n) == uint64(len(b)-5) {
			return string(b[5:]), true
		}
	}
	return "", false
}
