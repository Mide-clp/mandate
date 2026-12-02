package squads

import (
	"bytes"
	"encoding/hex"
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
// getTransactionPda, getProposalPda, getMultisigPda, transactionMessageBeet,
// createVaultTransactionCreateInstruction, createProposalCreateInstruction)
// from the same placeholder keys.
const (
	sdkVault0 = "5AqyarvEEwCuy891CxFLuQjqH6H8i4hc3d4rpyTcXHci"
	sdkVault3 = "2uQUQ4yFpyzHwvjw8HCS1M8e5YaD5hS7XSzJHRAFa39J"
	sdkTx7    = "57dZyEaYKvfqpSaKKx9VGN1fGh1FpuC5xfdDncon6EQZ"
	sdkProp7  = "G52w84M9KPLzvT1ujaWfcJzvYnP7umnKDDqzJndoAuxD"
	sdkMS     = "6knrG2LBzZtB9HN4D5d79GW8BLW3B62GFfe1nWvmKGVf"
	sdkMsgHex = "01010205" + "03030303030303030303030303030303030303030303030303030303030303030404040404040404040404040404040404040404040404040404040404040404050505050505050505050505050505050505050505050505050505050505050506060606060606060606060606060606060606060606060606060606060606060707070707070707070707070707070707070707070707070707070707070707" +
		"01" + "04" + "04" + "01030200" + "0a00" + "0c010203040506070806" +
		"01" + "0808080808080808080808080808080808080808080808080808080808080808" + "0101" + "020203"
	sdkPCHex = "dc3c49e01e6c4f9f070000000000000000"
)

func TestProgramAndDiscriminators(t *testing.T) {
	if ProgramID.String() != "SQDS4ep65T869zMMBKyuUq6aD6EgTu8psMjkvj52pCf" {
		t.Fatal(ProgramID)
	}
	want := map[string][8]byte{
		"multisig": {224, 116, 121, 186, 68, 161, 79, 236},
		"proposal": {26, 94, 189, 187, 116, 136, 53, 33},
		"vault_tx": {168, 250, 162, 100, 81, 14, 162, 207},
		"vtc":      {48, 250, 78, 168, 208, 226, 218, 211},
		"pc":       {220, 60, 73, 224, 30, 108, 79, 159},
		"approve":  {144, 37, 164, 136, 188, 216, 42, 248},
		"execute":  {194, 8, 161, 87, 153, 164, 25, 171},
	}
	got := map[string][8]byte{
		"multisig": MultisigDiscriminator, "proposal": ProposalDiscriminator, "vault_tx": VaultTransactionDiscriminator,
		"vtc": VaultTransactionCreateDiscriminator, "pc": ProposalCreateDiscriminator,
		"approve": ProposalApproveDiscriminator, "execute": VaultTransactionExecuteDiscriminator,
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

func sampleMessage() *Message {
	return &Message{
		NumSigners: 1, NumWritableSigners: 1, NumWritableNonSigners: 2,
		AccountKeys:         []wallet.PublicKey{k(3), k(4), k(5), k(6), k(7)},
		Instructions:        []CompiledInstruction{{ProgramIDIndex: 4, AccountIndexes: []uint8{1, 3, 2, 0}, Data: []byte{12, 1, 2, 3, 4, 5, 6, 7, 8, 6}}},
		AddressTableLookups: []AddressTableLookup{{AccountKey: k(8), WritableIndexes: []uint8{1}, ReadonlyIndexes: []uint8{2, 3}}},
	}
}

func TestMessageCompactMatchesSDK(t *testing.T) {
	b, err := sampleMessage().Encode()
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(b) != sdkMsgHex {
		t.Fatalf("encode:\n got %x\nwant %s", b, sdkMsgHex)
	}
	want, _ := hex.DecodeString(sdkMsgHex)
	m, err := DecodeMessage(want)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(sampleMessage(), m); d != nil {
		t.Fatal(d)
	}
	if _, err := DecodeMessage(append(want, 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}
	for i := 0; i < len(want); i++ {
		if _, err := DecodeMessage(want[:i]); err == nil {
			t.Fatalf("truncated at %d accepted", i)
		}
	}
}

func TestInstructionDataMatchesSDK(t *testing.T) {
	msg, _ := sampleMessage().Encode()
	memo := "hi"
	data := EncodeVaultTransactionCreate(VaultTransactionCreateArgs{TransactionMessage: msg, Memo: &memo})
	wantHex := "30fa4ea8d0e2dad3" + "00" + "00" + "dd000000" + sdkMsgHex + "01" + "02000000" + "6869"
	if hex.EncodeToString(data) != wantHex {
		t.Fatalf("vtc:\n got %x\nwant %s", data, wantHex)
	}
	a, err := DecodeVaultTransactionCreate(data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Memo == nil || *a.Memo != "hi" || !bytes.Equal(a.TransactionMessage, msg) || a.VaultIndex != 0 {
		t.Fatalf("%+v", a)
	}
	if _, err := DecodeVaultTransactionCreate(append(data, 1)); err == nil {
		t.Fatal("trailing accepted")
	}
	pc := EncodeProposalCreate(ProposalCreateArgs{TransactionIndex: 7})
	if hex.EncodeToString(pc) != sdkPCHex {
		t.Fatalf("pc %x", pc)
	}
	pa, err := DecodeProposalCreate(pc)
	if err != nil || pa.TransactionIndex != 7 || pa.Draft {
		t.Fatal(pa, err)
	}
	if InstructionName(data) != "vault_transaction_create" || InstructionName(pc) != "proposal_create" {
		t.Fatal("names")
	}
}

func TestFromWalletKeepsOrder(t *testing.T) {
	vault, src, dst, mint := k(11), k(12), k(13), k(14)
	ix := wallet.TransferChecked(wallet.TokenProgram, src, mint, dst, vault, 41_000_000_000, 9)
	tx, err := wallet.Compile(vault, []wallet.Instruction{ix}, wallet.Hash{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := FromWallet(&tx.Message)
	if err != nil {
		t.Fatal(err)
	}
	if m.NumSigners != 1 || m.NumWritableSigners != 1 || m.NumWritableNonSigners != 2 || len(m.AccountKeys) != 5 {
		t.Fatalf("%+v", m)
	}
	if m.AccountKeys[0] != vault {
		t.Fatal("vault is not first")
	}
	if !bytes.Equal(m.Instructions[0].Data, ix.Data) {
		t.Fatal("data")
	}
	// A changed key is reported with its index.
	m2, _ := FromWallet(&tx.Message)
	m2.AccountKeys[2] = k(99)
	d := Diff(m, m2)
	if d == nil || d.Field != "account_keys[2]" {
		t.Fatalf("diff %v", d)
	}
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

func TestVaultTransactionDecode(t *testing.T) {
	m := sampleMessage()
	// Stored form: Borsh Vec lengths.
	body, err := m.encode(borshLens)
	if err != nil {
		t.Fatal(err)
	}
	var b []byte
	b = append(b, VaultTransactionDiscriminator[:]...)
	k1, k2 := k(1), k(2)
	b = append(b, k1[:]...)
	b = append(b, k2[:]...)
	b = append(b, 7, 0, 0, 0, 0, 0, 0, 0, 255, 0, 254, 0, 0, 0, 0)
	b = append(b, body...)
	v, err := DecodeVaultTransaction(b)
	if err != nil {
		t.Fatal(err)
	}
	if v.Index != 7 || v.Creator != k(2) || v.VaultBump != 254 {
		t.Fatalf("%+v", v)
	}
	if d := Diff(m, &v.Message); d != nil {
		t.Fatal(d)
	}
}

func TestValidate(t *testing.T) {
	m := sampleMessage()
	m.Instructions[0].AccountIndexes = []uint8{9}
	if err := m.Validate(); err == nil {
		t.Fatal("index 9 of 8 accounts (5 static, 3 looked up) accepted")
	}
	m.Instructions[0].AccountIndexes = []uint8{7}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
}
