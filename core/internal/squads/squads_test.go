package squads

import (
	"errors"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// k is a placeholder key of 32 equal bytes; never a real address.
func k(b byte) wallet.PublicKey {
	var p wallet.PublicKey
	for i := range p {
		p[i] = b
	}
	return p
}

// Vectors below were produced by @sqds/multisig 2.1.4 (getVaultPda,
// getTransactionPda, getProposalPda, getMultisigPda) from the same placeholder keys.
const (
	sdkVault0 = "5AqyarvEEwCuy891CxFLuQjqH6H8i4hc3d4rpyTcXHci"
	sdkVault3 = "2uQUQ4yFpyzHwvjw8HCS1M8e5YaD5hS7XSzJHRAFa39J"
	sdkTx7    = "57dZyEaYKvfqpSaKKx9VGN1fGh1FpuC5xfdDncon6EQZ"
	sdkProp7  = "G52w84M9KPLzvT1ujaWfcJzvYnP7umnKDDqzJndoAuxD"
	sdkMS     = "6knrG2LBzZtB9HN4D5d79GW8BLW3B62GFfe1nWvmKGVf"
)

func TestProgramAndDiscriminators(t *testing.T) {
	if ProgramID.String() != "SQDS4ep65T869zMMBKyuUq6aD6EgTu8psMjkvj52pCf" {
		t.Fatal(ProgramID)
	}
	want := map[string][8]byte{
		"multisig": {224, 116, 121, 186, 68, 161, 79, 236},
		"proposal": {26, 94, 189, 187, 116, 136, 53, 33},
		"vault_tx": {168, 250, 162, 100, 81, 14, 162, 207},
	}
	got := map[string][8]byte{
		"multisig": MultisigDiscriminator, "proposal": ProposalDiscriminator, "vault_tx": VaultTransactionDiscriminator,
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s: got %v want %v", name, got[name], w)
		}
	}
}

func TestPDAsMatchSDK(t *testing.T) {
	ms := k(1)
	check := func(name string, got wallet.PublicKey, err error, want string) {
		t.Helper()
		if err != nil {
			t.Fatal(name, err)
		}
		if got.String() != want {
			t.Errorf("%s: got %s want %s", name, got, want)
		}
	}
	v0, _, err := VaultAddress(ms, 0)
	check("vault0", v0, err, sdkVault0)
	v3, _, err := VaultAddress(ms, 3)
	check("vault3", v3, err, sdkVault3)
	tx, _, err := TransactionAddress(ms, 7)
	check("tx7", tx, err, sdkTx7)
	p, _, err := ProposalAddress(ms, 7)
	check("prop7", p, err, sdkProp7)
	m, _, err := MultisigAddress(k(2))
	check("multisig", m, err, sdkMS)
}

func TestMultisigRoundTrip(t *testing.T) {
	rc := k(5)
	in := &Multisig{CreateKey: k(1), ConfigAuthority: wallet.PublicKey{}, Threshold: 2, TimeLock: 0, TransactionIndex: 6,
		StaleTransactionIndex: 2, RentCollector: &rc, Bump: 254,
		Members: []Member{{k(2), 7}, {k(3), 7}, {k(4), 7}, {k(6), PermInitiate}}}
	b := append(EncodeMultisig(in), make([]byte, 40)...) // spare room, as the program allocates
	out, err := DecodeMultisig(b)
	if err != nil {
		t.Fatal(err)
	}
	if out.Threshold != 2 || out.TransactionIndex != 6 || out.NextTransactionIndex() != 7 || *out.RentCollector != rc || len(out.Members) != 4 || out.Bump != 254 {
		t.Fatalf("%+v", out)
	}
	if mem, ok := out.Member(k(6)); !ok || !mem.Has(PermInitiate) || mem.Has(PermVote) {
		t.Fatal("agent member")
	}
	if out.Voters() != 3 {
		t.Fatal("voters")
	}
	if got := PermissionNames(7); len(got) != 3 || got[1] != "vote" {
		t.Fatal(got)
	}
	// No rent collector.
	in.RentCollector = nil
	if out, err := DecodeMultisig(EncodeMultisig(in)); err != nil || out.RentCollector != nil {
		t.Fatal(err)
	}
	bad := EncodeMultisig(in)
	bad[0] ^= 1
	if _, err := DecodeMultisig(bad); !errors.Is(err, ErrDiscriminator) {
		t.Fatal("discriminator", err)
	}
	// A member count that cannot fit is refused rather than allocated.
	huge := EncodeMultisig(&Multisig{})
	huge[len(huge)-4], huge[len(huge)-1] = 0xff, 0x7f
	if _, err := DecodeMultisig(huge); err == nil {
		t.Fatal("huge member vec accepted")
	}
}

func TestProposalRoundTrip(t *testing.T) {
	for _, st := range []ProposalStatus{StatusDraft, StatusActive, StatusRejected, StatusApproved, StatusExecuting, StatusExecuted, StatusCancelled} {
		in := &Proposal{Multisig: k(1), TransactionIndex: 9, Status: st, StatusTimestamp: 1_765_000_000, Bump: 250,
			Approved: []wallet.PublicKey{k(2), k(3)}, Rejected: []wallet.PublicKey{k(4)}}
		if st == StatusExecuting {
			in.StatusTimestamp = 0
		}
		out, err := DecodeProposal(EncodeProposal(in))
		if err != nil {
			t.Fatal(st, err)
		}
		if out.Status != st || len(out.Approved) != 2 || len(out.Rejected) != 1 || out.TransactionIndex != 9 || out.StatusTimestamp != in.StatusTimestamp {
			t.Fatalf("%v: %+v", st, out)
		}
	}
	b := EncodeProposal(&Proposal{Status: StatusActive})
	b[8+32+8] = 9
	if _, err := DecodeProposal(b); err == nil {
		t.Fatal("bad status accepted")
	}
}
