package wallet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// The discriminators match the generated instructions of the Squads v4 SDK.
// Source: sdk/multisig/src/generated/instructions.
func TestSquadsDiscriminators(t *testing.T) {
	for name, want := range map[string][8]byte{
		"vault_transaction_create":  {48, 250, 78, 168, 208, 226, 218, 211},
		"proposal_create":           {220, 60, 73, 224, 30, 108, 79, 159},
		"proposal_approve":          {144, 37, 164, 136, 188, 216, 42, 248},
		"vault_transaction_execute": {194, 8, 161, 87, 153, 164, 25, 171},
	} {
		if got := anchorDiscriminator(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

type squadsFixture struct {
	w, multisig, vault, recipient PublicKey
	pol                           Policy
}

func newSquadsFixture(t *testing.T) squadsFixture {
	t.Helper()
	keys := make([]PublicKey, 3)
	for i := range keys {
		sg, err := newTestSigner()
		if err != nil {
			t.Fatal(err)
		}
		keys[i] = sg.PublicKey()
	}
	vault, err := SquadsVaultAddress(keys[1], 0)
	if err != nil {
		t.Fatal(err)
	}
	return squadsFixture{w: keys[0], multisig: keys[1], vault: vault, recipient: keys[2],
		pol: Policy{Wallet: keys[0], Jupiter: JupiterV6, Squads: &SquadsPolicy{Multisig: keys[1], VaultIndex: 0}}}
}

func (f squadsFixture) message(t *testing.T, vault PublicKey) []byte {
	t.Helper()
	msg, err := SquadsTransactionMessage(vault, []Instruction{SystemTransfer(vault, f.recipient, 1_000)})
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func TestSquadsAddressesAndBuilders(t *testing.T) {
	f := newSquadsFixture(t)
	v1, _ := SquadsVaultAddress(f.multisig, 1)
	if f.vault == v1 || OnCurve(f.vault) || OnCurve(v1) {
		t.Fatal("vault PDAs must differ per index and be off curve")
	}
	msg := f.message(t, f.vault)
	// num_signers 1 (the vault, writable), num_writable_non_signers 1 (the recipient).
	// 3 keys (vault, recipient, System), 1 instruction.
	if !bytes.Equal(msg[:4], []byte{1, 1, 1, 3}) || !bytes.Equal(msg[4:36], f.vault[:]) {
		t.Fatalf("message header %v", msg[:4])
	}
	if want := 4 + 3*32 + 1 + (1 + 1 + 2 + 2 + 12) + 1; len(msg) != want {
		t.Fatalf("message %d bytes, want %d", len(msg), want)
	}

	create, txAcct, err := SquadsVaultTransactionCreate(f.multisig, f.w, f.w, 7, 0, 0, msg, "")
	if err != nil {
		t.Fatal(err)
	}
	wantTx, _ := SquadsTransactionAddress(f.multisig, 7)
	if txAcct != wantTx || create.Accounts[1].PubKey != wantTx {
		t.Fatal("transaction PDA")
	}
	wantMetas := []AccountMeta{{PubKey: f.multisig, IsWritable: true}, {PubKey: wantTx, IsWritable: true},
		{PubKey: f.w, IsSigner: true}, {PubKey: f.w, IsSigner: true, IsWritable: true}, {PubKey: SystemProgram}}
	for i, m := range wantMetas {
		if create.Accounts[i] != m {
			t.Fatalf("vault_transaction_create account %d: %+v want %+v", i, create.Accounts[i], m)
		}
	}
	d := create.Data
	if !bytes.Equal(d[:8], squadsVaultTransactionCreate[:]) || d[8] != 0 || d[9] != 0 ||
		binary.LittleEndian.Uint32(d[10:14]) != uint32(len(msg)) || !bytes.Equal(d[14:14+len(msg)], msg) || d[len(d)-1] != 0 {
		t.Fatalf("vault_transaction_create data %x", d)
	}

	prop, propAcct, err := SquadsProposalCreate(f.multisig, f.w, f.w, 7, false)
	if err != nil {
		t.Fatal(err)
	}
	wantProp, _ := SquadsProposalAddress(f.multisig, 7)
	if propAcct != wantProp || prop.Accounts[1] != (AccountMeta{PubKey: wantProp, IsWritable: true}) || prop.Accounts[0].IsWritable {
		t.Fatalf("proposal_create accounts %+v", prop.Accounts)
	}
	if len(prop.Data) != 17 || binary.LittleEndian.Uint64(prop.Data[8:16]) != 7 || prop.Data[16] != 0 {
		t.Fatalf("proposal_create data %x", prop.Data)
	}

	appr, err := SquadsProposalApprove(f.multisig, f.w, 7, "ok")
	if err != nil {
		t.Fatal(err)
	}
	if appr.Accounts[1] != (AccountMeta{PubKey: f.w, IsSigner: true, IsWritable: true}) || appr.Accounts[2].PubKey != wantProp {
		t.Fatalf("proposal_approve accounts %+v", appr.Accounts)
	}
	if !bytes.Equal(appr.Data[8:], []byte{1, 2, 0, 0, 0, 'o', 'k'}) {
		t.Fatalf("proposal_approve data %x", appr.Data)
	}
}

func TestInspectorSquads(t *testing.T) {
	f := newSquadsFixture(t)
	w := f.w
	build := func(ixs ...Instruction) *Transaction {
		tx, err := Compile(w, ixs, Hash{1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	must := func(ix Instruction, _ PublicKey, err error) Instruction {
		if err != nil {
			t.Fatal(err)
		}
		return ix
	}
	msg := f.message(t, f.vault)
	create := must(SquadsVaultTransactionCreate(f.multisig, w, w, 3, 0, 0, msg, "rebalance"))
	prop := must(SquadsProposalCreate(f.multisig, w, w, 3, false))
	appr, _ := SquadsProposalApprove(f.multisig, w, 3, "")

	if err := Inspect(build(SetComputeUnitLimit(200_000), create, prop), nil, f.pol); err != nil {
		t.Fatalf("filing a proposal: %v", err)
	}
	withApprove := f.pol
	withApprove.Squads = &SquadsPolicy{Multisig: f.multisig, AllowApprove: true}
	if err := Inspect(build(create, prop, appr), nil, withApprove); err != nil {
		t.Fatalf("filing and approving: %v", err)
	}

	other, _ := newTestSigner()
	otherMS := other.PublicKey()
	vault1, _ := SquadsVaultAddress(f.multisig, 1)
	withData := func(ix Instruction, d []byte) Instruction { ix.Data = d; return ix }
	disc := func(name string) []byte { d := anchorDiscriminator(name); return d[:] }
	// A creator that is not the wallet.
	// It is also not a signer, so the transaction keeps one signer.
	foreignCreator := create
	foreignCreator.Accounts = append([]AccountMeta(nil), create.Accounts...)
	foreignCreator.Accounts[2] = AccountMeta{PubKey: f.recipient}
	wrongProp := prop
	wrongProp.Accounts = append([]AccountMeta(nil), prop.Accounts...)
	wrongProp.Accounts[1].PubKey, _ = SquadsProposalAddress(f.multisig, 4)

	cases := []struct {
		name   string
		ix     Instruction
		pol    func(Policy) Policy
		reason string
	}{
		{"no Squads policy", create, func(p Policy) Policy { p.Squads = nil; return p }, RefuseProgram},
		{"another multisig", must(SquadsVaultTransactionCreate(otherMS, w, w, 3, 0, 0, msg, "")), nil, RefuseSquads},
		{"another multisig's proposal", must(SquadsProposalCreate(otherMS, w, w, 3, false)), nil, RefuseSquads},
		{"another vault index", must(SquadsVaultTransactionCreate(f.multisig, w, w, 3, 1, 0, f.message(t, vault1), "")), nil, RefuseSquads},
		{"a message not paid by the vault", must(SquadsVaultTransactionCreate(f.multisig, w, w, 3, 0, 0, f.message(t, vault1), "")), nil, RefuseSquads},
		{"a creator that is not the wallet", foreignCreator, nil, RefuseSquads},
		{"a proposal account for another index", wrongProp, nil, RefuseSquads},
		{"an approval without AllowApprove", appr, nil, RefuseSquads},
		{"vault_transaction_execute", withData(appr, disc("vault_transaction_execute")), nil, RefuseSquads},
		{"a config change", withData(appr, append(disc("multisig_add_member"), make([]byte, 40)...)), nil, RefuseSquads},
		{"proposal_reject", withData(appr, append(disc("proposal_reject"), 0)), nil, RefuseSquads},
		{"an unknown instruction", withData(appr, []byte{1, 2, 3, 4, 5, 6, 7, 8}), nil, RefuseSquads},
		{"trailing bytes", withData(prop, append(append([]byte(nil), prop.Data...), 0)), nil, RefuseSquads},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := f.pol
			if c.pol != nil {
				p = c.pol(p)
			}
			err := Inspect(build(c.ix), nil, p)
			var ie *InspectError
			if !errors.As(err, &ie) || ie.Reason != c.reason {
				t.Fatalf("got %v, want refusal %s", err, c.reason)
			}
		})
	}
}
