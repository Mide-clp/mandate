// Package squads reads the Squads v4 multisig program's accounts (and
// encodes vault_transaction_create and proposal_create, kept for reading
// what a team's own proposals carry; Mandate holds no key and sends none). Layouts are taken from the program's source
// (github.com/Squads-Protocol/v4, programs/squads_multisig_program) and the
// IDL shipped in @sqds/multisig 2.1.4; nothing here builds an approve or an
// execute instruction, on purpose.
package squads

import (
	"crypto/sha256"
	"encoding/binary"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// ProgramID is the Squads v4 program on mainnet and devnet (declare_id! in
// programs/squads_multisig_program/src/lib.rs; also the SDK's PROGRAM_ID).
// It is the platform's pin, so the two can never drift.
var ProgramID = wallet.SquadsV4Program

// PDA seeds (programs/squads_multisig_program/src/state/seeds.rs).
var (
	seedPrefix      = []byte("multisig")
	seedMultisig    = []byte("multisig")
	seedVault       = []byte("vault")
	seedTransaction = []byte("transaction")
	seedProposal    = []byte("proposal")
)

// Permission bits of a member (state/multisig.rs, enum Permission).
const (
	PermInitiate uint8 = 1 << 0
	PermVote     uint8 = 1 << 1
	PermExecute  uint8 = 1 << 2
)

// PermissionNames lists a mask's permissions in the API's words.
func PermissionNames(mask uint8) []string {
	out := []string{}
	if mask&PermInitiate != 0 {
		out = append(out, "initiate")
	}
	if mask&PermVote != 0 {
		out = append(out, "vote")
	}
	if mask&PermExecute != 0 {
		out = append(out, "execute")
	}
	return out
}

// anchorDiscriminator is the first 8 bytes of sha256(namespace:name).
func anchorDiscriminator(namespace, name string) [8]byte {
	h := sha256.Sum256([]byte(namespace + ":" + name))
	var d [8]byte
	copy(d[:], h[:8])
	return d
}

// Account and instruction discriminators. Tests pin them to the SDK's
// generated constants.
var (
	MultisigDiscriminator               = anchorDiscriminator("account", "Multisig")
	ProposalDiscriminator               = anchorDiscriminator("account", "Proposal")
	VaultTransactionDiscriminator       = anchorDiscriminator("account", "VaultTransaction")
	VaultTransactionCreateDiscriminator = anchorDiscriminator("global", "vault_transaction_create")
	ProposalCreateDiscriminator         = anchorDiscriminator("global", "proposal_create")
	// Listed so the outer check can name them when refusing; never built.
	ProposalApproveDiscriminator         = anchorDiscriminator("global", "proposal_approve")
	VaultTransactionExecuteDiscriminator = anchorDiscriminator("global", "vault_transaction_execute")
)

// MultisigAddress is the multisig PDA for a create key.
func MultisigAddress(createKey wallet.PublicKey) (wallet.PublicKey, uint8, error) {
	return wallet.FindProgramAddress([][]byte{seedPrefix, seedMultisig, createKey[:]}, ProgramID)
}

// VaultAddress is the vault PDA: ["multisig", multisig, "vault", index u8].
func VaultAddress(multisig wallet.PublicKey, index uint8) (wallet.PublicKey, uint8, error) {
	return wallet.FindProgramAddress([][]byte{seedPrefix, multisig[:], seedVault, {index}}, ProgramID)
}

// TransactionAddress is the vault transaction PDA:
// ["multisig", multisig, "transaction", index u64 LE].
func TransactionAddress(multisig wallet.PublicKey, index uint64) (wallet.PublicKey, uint8, error) {
	var ix [8]byte
	binary.LittleEndian.PutUint64(ix[:], index)
	return wallet.FindProgramAddress([][]byte{seedPrefix, multisig[:], seedTransaction, ix[:]}, ProgramID)
}

// ProposalAddress is the proposal PDA:
// ["multisig", multisig, "transaction", index u64 LE, "proposal"].
func ProposalAddress(multisig wallet.PublicKey, index uint64) (wallet.PublicKey, uint8, error) {
	var ix [8]byte
	binary.LittleEndian.PutUint64(ix[:], index)
	return wallet.FindProgramAddress([][]byte{seedPrefix, multisig[:], seedTransaction, ix[:], seedProposal}, ProgramID)
}
