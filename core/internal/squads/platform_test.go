package squads

import (
	"bytes"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// The platform (v0.2, W2) builds the same two instructions. These tests
// pin our encoding to it so the two cannot drift.
func TestMatchesPlatformW2(t *testing.T) {
	ms, agent, vaultIdx := k(1), k(2), uint8(0)
	vault, _, _ := VaultAddress(ms, vaultIdx)
	pv, err := wallet.SquadsVaultAddress(ms, vaultIdx)
	if err != nil || pv != vault {
		t.Fatal("vault PDA differs from the platform's", err)
	}
	for _, idx := range []uint64{1, 7, 1 << 40} {
		a, _, _ := TransactionAddress(ms, idx)
		b, _ := wallet.SquadsTransactionAddress(ms, idx)
		c, _, _ := ProposalAddress(ms, idx)
		d, _ := wallet.SquadsProposalAddress(ms, idx)
		if a != b || c != d {
			t.Fatalf("PDAs differ at %d", idx)
		}
	}
	ix := wallet.TransferChecked(wallet.TokenProgram, k(3), k(4), k(5), vault, 41_000, 6)
	tx, _ := wallet.Compile(vault, []wallet.Instruction{ix}, wallet.Hash{}, nil)
	m, err := FromWallet(&tx.Message)
	if err != nil {
		t.Fatal(err)
	}
	ours, _ := m.Encode()
	theirs, err := wallet.SquadsTransactionMessage(vault, []wallet.Instruction{ix})
	if err != nil || !bytes.Equal(ours, theirs) {
		t.Fatalf("message differs from the platform's:\n%x\n%x", ours, theirs)
	}
	ov, _ := VaultTransactionCreate(ms, 7, agent, agent, VaultTransactionCreateArgs{VaultIndex: vaultIdx, TransactionMessage: ours})
	pvIx, _, _ := wallet.SquadsVaultTransactionCreate(ms, agent, agent, 7, vaultIdx, 0, theirs, "")
	op, _ := ProposalCreate(ms, 7, agent, agent, false)
	pp, _, _ := wallet.SquadsProposalCreate(ms, agent, agent, 7, false)
	for name, pair := range map[string][2]wallet.Instruction{"vault_transaction_create": {ov, pvIx}, "proposal_create": {op, pp}} {
		a, b := pair[0], pair[1]
		if a.ProgramID != b.ProgramID || !bytes.Equal(a.Data, b.Data) || len(a.Accounts) != len(b.Accounts) {
			t.Fatalf("%s differs from the platform's", name)
		}
		for i := range a.Accounts {
			if a.Accounts[i] != b.Accounts[i] {
				t.Fatalf("%s account %d differs", name, i)
			}
		}
	}
	if len(instructionNames) != 36 {
		t.Fatalf("%d names", len(instructionNames))
	}
	if InstructionName(ProposalApproveDiscriminator[:]) != "proposal_approve" || InstructionName([]byte{1, 2, 3, 4, 5, 6, 7, 8}) != "" {
		t.Fatal("names")
	}
}
