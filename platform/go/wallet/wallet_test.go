package wallet

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// buildReply is the part of a Jupiter /swap/v2/build reply the tests read
// (meme/fixtures/live, recorded keyless on 8 Nov 2026 for a throwaway
// taker whose private half was discarded).
type buildReply struct {
	Taker string `json:"taker"`
	Reply struct {
		ComputeBudget []jIx               `json:"computeBudgetInstructions"`
		Setup         []jIx               `json:"setupInstructions"`
		Swap          jIx                 `json:"swapInstruction"`
		Cleanup       *jIx                `json:"cleanupInstruction"`
		Other         []jIx               `json:"otherInstructions"`
		Tables        map[string][]string `json:"addressesByLookupTableAddress"`
		Blockhash     struct {
			Blockhash []byte `json:"-"`
			Raw       []int  `json:"blockhash"`
		} `json:"blockhashWithMetadata"`
	} `json:"reply"`
}

type jIx struct {
	ProgramID string `json:"programId"`
	Accounts  []struct {
		Pubkey     string `json:"pubkey"`
		IsSigner   bool   `json:"isSigner"`
		IsWritable bool   `json:"isWritable"`
	} `json:"accounts"`
	Data string `json:"data"`
}

func (j jIx) ix(t *testing.T) Instruction {
	t.Helper()
	d, err := base64.StdEncoding.DecodeString(j.Data)
	if err != nil {
		t.Fatal(err)
	}
	ix := Instruction{ProgramID: MustKey(j.ProgramID), Data: d}
	for _, a := range j.Accounts {
		ix.Accounts = append(ix.Accounts, AccountMeta{PubKey: MustKey(a.Pubkey), IsSigner: a.IsSigner, IsWritable: a.IsWritable})
	}
	return ix
}

func loadBuild(t *testing.T, name string) (PublicKey, []Instruction, []LookupTable, map[PublicKey][]PublicKey, Hash) {
	t.Helper()
	b := readFixture(t, name)
	var r buildReply
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	var ixs []Instruction
	ixs = append(ixs, SetComputeUnitLimit(400_000))
	for _, j := range r.Reply.ComputeBudget {
		ixs = append(ixs, j.ix(t))
	}
	for _, j := range r.Reply.Setup {
		ixs = append(ixs, j.ix(t))
	}
	ixs = append(ixs, r.Reply.Swap.ix(t))
	if r.Reply.Cleanup != nil {
		ixs = append(ixs, r.Reply.Cleanup.ix(t))
	}
	for _, j := range r.Reply.Other {
		ixs = append(ixs, j.ix(t))
	}
	var tables []LookupTable
	m := map[PublicKey][]PublicKey{}
	for k, addrs := range r.Reply.Tables {
		lt := LookupTable{Key: MustKey(k)}
		for _, a := range addrs {
			lt.Addresses = append(lt.Addresses, MustKey(a))
		}
		tables = append(tables, lt)
		m[lt.Key] = lt.Addresses
	}
	var h Hash
	for i, v := range r.Reply.Blockhash.Raw {
		h[i] = byte(v)
	}
	return MustKey(r.Taker), ixs, tables, m, h
}

func TestBase58(t *testing.T) {
	for _, s := range []string{"11111111111111111111111111111111", "JUP6LkbZbjS1jKKwapdHNy74zcZ3tLUZoi5QNyVTaV4",
		"So11111111111111111111111111111111111111112", "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"} {
		k, err := ParsePublicKey(s)
		if err != nil || k.String() != s {
			t.Errorf("%s: %v %s", s, err, k)
		}
	}
	if !SystemProgram.IsZero() {
		t.Error("the system program is the zero key")
	}
	if _, err := ParsePublicKey("0OIl"); err == nil {
		t.Error("invalid characters accepted")
	}
	b := []byte{0, 0, 1, 2, 255}
	d, _ := Base58Decode(Base58Encode(b))
	if !bytes.Equal(b, d) {
		t.Errorf("round trip %v", d)
	}
}

// The associated token account Jupiter's build reply creates for the
// taker's wSOL is the one the derivation gives.
func TestAssociatedTokenAddress(t *testing.T) {
	taker, ixs, _, _, _ := loadBuild(t, "jupiter_build_buy.json")
	var want PublicKey
	for _, ix := range ixs {
		if ix.ProgramID == AssociatedTokenProg && ix.Accounts[3].PubKey == WrappedSOL {
			want = ix.Accounts[1].PubKey
		}
	}
	got, err := AssociatedTokenAddress(taker, WrappedSOL, TokenProgram)
	if err != nil || got != want || want.IsZero() {
		t.Fatalf("ATA %s, Jupiter %s (%v)", got, want, err)
	}
}

func TestCompileDecodeSignVerify(t *testing.T) {
	for _, name := range []string{"jupiter_build_buy.json", "jupiter_build_sell.json"} {
		t.Run(name, func(t *testing.T) {
			_, ixs, tables, m, h := loadBuild(t, name)
			sg, err := newTestSigner()
			if err != nil {
				t.Fatal(err)
			}
			// Compile for the fixture's taker and check the round trip,
			// then sign a transfer with the ephemeral key.
			payer := MustKey(mustTaker(t, name))
			tx, err := Compile(payer, ixs, h, tables)
			if err != nil {
				t.Fatal(err)
			}
			wire := tx.Serialize()
			if len(wire) > 1232 {
				t.Errorf("transaction %d bytes, over the 1232 byte packet", len(wire))
			}
			back, err := DecodeTransaction(wire)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(back.Serialize(), wire) {
				t.Fatal("serialize round trip differs")
			}
			got, err := back.Message.Decompile(m)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(ixs) {
				t.Fatalf("%d instructions back, %d in", len(got), len(ixs))
			}
			for i := range ixs {
				if got[i].ProgramID != ixs[i].ProgramID || !bytes.Equal(got[i].Data, ixs[i].Data) || len(got[i].Accounts) != len(ixs[i].Accounts) {
					t.Fatalf("instruction %d differs", i)
				}
				for j := range ixs[i].Accounts {
					a, b := got[i].Accounts[j], ixs[i].Accounts[j]
					if a.PubKey != b.PubKey || (b.IsWritable && !a.IsWritable) || (b.IsSigner && !a.IsSigner) {
						t.Fatalf("instruction %d account %d: %+v want %+v", i, j, a, b)
					}
				}
			}
			// A self transfer signed by the ephemeral key verifies.
			stx, err := Compile(sg.PublicKey(), []Instruction{SystemTransfer(sg.PublicKey(), sg.PublicKey(), 1)}, h, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sg.SignTransaction(stx); err != nil {
				t.Fatal(err)
			}
			if err := Verify(stx); err != nil {
				t.Fatal(err)
			}
			if _, err := sg.SignTransaction(tx); err == nil {
				t.Fatal("signed a transaction it is not a signer of")
			}
		})
	}
}

func mustTaker(t *testing.T, name string) string {
	b := readFixture(t, name)
	var r struct {
		Taker string `json:"taker"`
	}
	_ = json.Unmarshal(b, &r)
	return r.Taker
}

func TestParseTxMeta(t *testing.T) {
	b := readFixture(t, "rpc_get_transaction_swap.json")
	var env struct {
		Reply struct {
			Result json.RawMessage `json:"result"`
		} `json:"reply"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	m, err := ParseTxMeta(env.Reply.Result)
	if err != nil {
		t.Fatal(err)
	}
	if m.Fee == 0 || m.Failed() || len(m.PreBalances) != len(m.AccountKeys) || len(m.PostTokenBalances) == 0 {
		t.Fatalf("meta: fee %d failed %v keys %d balances %d tokens %d", m.Fee, m.Failed(), len(m.AccountKeys), len(m.PreBalances), len(m.PostTokenBalances))
	}
	if n, _ := ParseTxMeta(json.RawMessage("null")); n != nil {
		t.Fatal("null is not found")
	}
	// The decoded message and the inner instructions (a Jupiter swap runs
	// its venues as CPIs).
	if m.Message == nil || len(m.Message.Instructions) == 0 || m.Message.Header.NumRequiredSignatures == 0 {
		t.Fatalf("message not decoded: %+v", m.Message)
	}
	if len(m.Inner) == 0 {
		t.Fatal("no inner instructions read")
	}
	for _, ix := range m.Inner {
		if ix.ProgramIDIndex < 0 || ix.ProgramIDIndex >= len(m.AccountKeys) {
			t.Fatalf("inner program index %d of %d keys", ix.ProgramIDIndex, len(m.AccountKeys))
		}
	}
}

func TestGetSignaturesForAddress(t *testing.T) {
	var gotParams []any
	c := NewCallerClient(func(_ context.Context, method string, params any, out any) error {
		if method != "getSignaturesForAddress" {
			t.Fatalf("method %s", method)
		}
		gotParams = params.([]any)
		return json.Unmarshal([]byte(`[{"signature":"sigB","slot":20,"err":null,"blockTime":1762700000,"confirmationStatus":"finalized"},
			{"signature":"sigA","slot":10,"err":{"InstructionError":[0,"Custom"]},"blockTime":null,"confirmationStatus":"confirmed"}]`), out)
	})
	var addr PublicKey
	addr[0] = 7
	got, err := c.GetSignaturesForAddress(context.Background(), addr, "sigZ", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Signature != "sigB" || got[0].BlockTime == nil || got[1].BlockTime != nil || len(got[1].Err) == 0 {
		t.Fatalf("parsed %+v", got)
	}
	opts := gotParams[1].(map[string]any)
	if gotParams[0] != addr.String() || opts["until"] != "sigZ" || opts["limit"] != 100 || opts["before"] != nil {
		t.Fatalf("params %+v", gotParams)
	}
}

// policyFor is the inspector's policy for the fixtures' taker.
func policyFor(w PublicKey) Policy {
	return Policy{Wallet: w, Jupiter: JupiterV6, MaxComputeUnitPrice: 5_000_000}
}

func TestInspectorAcceptsJupiterBuilds(t *testing.T) {
	for _, name := range []string{"jupiter_build_buy.json", "jupiter_build_sell.json"} {
		taker, ixs, tables, m, h := loadBuild(t, name)
		tx, err := Compile(taker, ixs, h, tables)
		if err != nil {
			t.Fatal(err)
		}
		if err := Inspect(tx, m, policyFor(taker)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestInspectorRefuses (MW.C3): every refusal of the brief 5.3, each with
// a transaction built in the test.
func TestInspectorRefuses(t *testing.T) {
	sg, _ := newTestSigner()
	w := sg.PublicKey()
	other, _ := newTestSigner()
	stranger := other.PublicKey()
	sweep, _ := newTestSigner()
	pinned := sweep.PublicKey()
	mint := MustKey("DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263")
	selfATA, _ := AssociatedTokenAddress(w, mint, TokenProgram)
	strangerATA, _ := AssociatedTokenAddress(stranger, mint, TokenProgram)
	pinnedATA, _ := AssociatedTokenAddress(pinned, mint, TokenProgram)
	wsolATA, _ := AssociatedTokenAddress(w, WrappedSOL, TokenProgram)
	var h Hash
	h[0] = 7
	pol := policyFor(w)
	pol.SweepTo = &pinned
	tok := func(code byte, accts ...PublicKey) Instruction {
		ix := Instruction{ProgramID: TokenProgram, Data: []byte{code, 1, 0, 0, 0, 0, 0, 0, 0, 6}}
		for i, a := range accts {
			ix.Accounts = append(ix.Accounts, AccountMeta{PubKey: a, IsWritable: i < 2, IsSigner: a == w})
		}
		return ix
	}
	createIx, _, _ := CreateATAIdempotent(w, stranger, mint, TokenProgram)
	createSys := Instruction{ProgramID: SystemProgram, Data: make([]byte, 52), Accounts: []AccountMeta{
		{PubKey: w, IsSigner: true, IsWritable: true}, {PubKey: stranger, IsSigner: true, IsWritable: true}}}
	cases := []struct {
		name   string
		payer  PublicKey
		ixs    []Instruction
		pol    func(Policy) Policy
		reason string
	}{
		{"fee payer is not the wallet", stranger, []Instruction{SystemTransfer(stranger, wsolATA, 1)}, nil, RefuseFeePayer},
		{"a second signer", w, []Instruction{SystemTransfer(w, wsolATA, 1), SystemTransfer(stranger, w, 1)}, nil, RefuseSigners},
		{"an unknown program", w, []Instruction{{ProgramID: MustKey("6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P"), Data: []byte{1}}}, nil, RefuseProgram},
		{"a SOL transfer out", w, []Instruction{SystemTransfer(w, stranger, 1)}, nil, RefuseTransferOut},
		{"a system create account", w, []Instruction{createSys}, nil, RefuseSigners},
		{"an unchecked token transfer", w, []Instruction{tok(tokTransfer, selfATA, strangerATA, w)}, nil, RefuseTransferOut},
		{"a checked token transfer out", w, []Instruction{tok(tokTransferChecked, selfATA, mint, strangerATA, w)}, nil, RefuseTransferOut},
		{"a delegate approval", w, []Instruction{tok(tokApprove, selfATA, stranger, w)}, nil, RefuseDelegate},
		{"a checked delegate approval", w, []Instruction{tok(tokApproveChecked, selfATA, mint, stranger, w)}, nil, RefuseDelegate},
		{"an authority change", w, []Instruction{tok(tokSetAuthority, selfATA, w)}, nil, RefuseAuthority},
		{"a close to another account", w, []Instruction{CloseAccount(TokenProgram, selfATA, stranger, w)}, nil, RefuseClose},
		{"a burn", w, []Instruction{tok(tokBurn, selfATA, mint, w)}, nil, RefuseInstruction},
		{"an associated account for another owner", w, []Instruction{createIx}, nil, RefuseTransferOut},
		{"a compute price over the cap", w, []Instruction{SetComputeUnitPrice(50_000_000)}, nil, RefuseComputeBudget},
		{"a sweep transfer outside the sweep command", w, []Instruction{SystemTransfer(w, pinned, 1)}, nil, RefuseSweep},
		{"a token sweep outside the sweep command", w, []Instruction{TransferChecked(TokenProgram, selfATA, mint, pinnedATA, w, 1, 6)}, nil, RefuseSweep},
		{"a sweep to an address that is not pinned", w, []Instruction{SystemTransfer(w, stranger, 1)},
			func(p Policy) Policy { p.AllowSweep = true; return p }, RefuseTransferOut},
		{"a sweep with no pinned address", w, []Instruction{SystemTransfer(w, pinned, 1)},
			func(p Policy) Policy { p.AllowSweep, p.SweepTo = true, nil; return p }, RefuseTransferOut},
		{"no Jupiter program pinned", w, []Instruction{{ProgramID: JupiterV6, Data: []byte{1}}},
			func(p Policy) Policy { p.Jupiter = PublicKey{}; return p }, RefuseProgram},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tx, err := Compile(c.payer, c.ixs, h, nil)
			if err != nil {
				t.Fatal(err)
			}
			p := pol
			if c.pol != nil {
				p = c.pol(p)
			}
			err = Inspect(tx, nil, p)
			var ie *InspectError
			if !errors.As(err, &ie) || ie.Reason != c.reason {
				t.Fatalf("got %v, want refusal %s", err, c.reason)
			}
		})
	}
	// A lookup table the inspector was not given is refused.
	tbl := LookupTable{Key: stranger, Addresses: []PublicKey{strangerATA}}
	tx, err := Compile(w, []Instruction{{ProgramID: JupiterV6, Accounts: []AccountMeta{{PubKey: strangerATA}}, Data: []byte{1}}}, h, []LookupTable{tbl})
	if err != nil {
		t.Fatal(err)
	}
	var ie *InspectError
	if err := Inspect(tx, nil, pol); !errors.As(err, &ie) || ie.Reason != RefuseLookup {
		t.Fatalf("missing lookup table: %v", err)
	}
	// The sweep itself passes with AllowSweep.
	ixs, err := PlanTokenSweep(w, pinned, []TokenAccount{{Account: selfATA, Mint: mint, Program: TokenProgram, Raw: 5, Decimals: 6}})
	if err != nil {
		t.Fatal(err)
	}
	solIx, _, err := PlanSOLSweep(w, pinned, 1_000_000)
	if err != nil {
		t.Fatal(err)
	}
	sw := pol
	sw.AllowSweep = true
	for _, set := range [][]Instruction{ixs, {solIx}} {
		tx, err := Compile(w, set, h, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Inspect(tx, nil, sw); err != nil {
			t.Fatalf("sweep refused: %v", err)
		}
	}
	if _, err := PlanTokenSweep(w, w, nil); err == nil {
		t.Fatal("a sweep to the wallet itself")
	}
}

func TestCap(t *testing.T) {
	c := Cap{MaxExposureSOL: 0.25, ReserveSOL: 0.05}
	if c.Over(0.30) || !c.Over(0.3001) {
		t.Fatal("cap ceiling")
	}
}

// testSigner signs in the tests only (a _test file is never linked into a
// binary); the real signer is package hotkey.
type testSigner struct {
	priv ed25519.PrivateKey
	pub  PublicKey
}

func newTestSigner() (*testSigner, error) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	s := &testSigner{priv: priv}
	copy(s.pub[:], priv[32:])
	return s, nil
}

func (s *testSigner) PublicKey() PublicKey { return s.pub }

func (s *testSigner) SignTransaction(tx *Transaction) (Signature, error) {
	i := tx.Message.SignerIndex(s.pub)
	if i < 0 {
		return Signature{}, errors.New("sign: not a required signer")
	}
	for len(tx.Signatures) < int(tx.Message.Header.NumRequiredSignatures) {
		tx.Signatures = append(tx.Signatures, Signature{})
	}
	var sig Signature
	copy(sig[:], ed25519.Sign(s.priv, tx.Message.Serialize()))
	tx.Signatures[i] = sig
	return sig, nil
}

// TestInspectorTips (D39): one tip of at most the cap to a pinned tip
// account passes; a second tip, a tip over the cap, a tip with no pinned
// accounts and a transfer to any other account are refused.
func TestInspectorTips(t *testing.T) {
	sg, _ := newTestSigner()
	w := sg.PublicKey()
	tipAcct := MustKey("4ACfpUFoaSD9bfPdeu6DBt89gB6ENTeHBXCAi87NhDEE")
	other, _ := newTestSigner()
	p := Policy{Wallet: w, Jupiter: JupiterV6, TipAccounts: []PublicKey{tipAcct}, MaxTipLamports: 100_000}
	build := func(ixs ...Instruction) *Transaction {
		tx, err := Compile(w, ixs, Hash{1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	if err := Inspect(build(SystemTransfer(w, tipAcct, 5_000)), nil, p); err != nil {
		t.Fatalf("a capped tip: %v", err)
	}
	for name, c := range map[string]struct {
		tx     *Transaction
		policy Policy
		reason string
	}{
		"over the cap":      {build(SystemTransfer(w, tipAcct, 100_001)), p, RefuseTip},
		"a second tip":      {build(SystemTransfer(w, tipAcct, 5_000), SystemTransfer(w, tipAcct, 5_000)), p, RefuseTip},
		"no pinned account": {build(SystemTransfer(w, tipAcct, 5_000)), Policy{Wallet: w, Jupiter: JupiterV6}, RefuseTransferOut},
		"another account":   {build(SystemTransfer(w, other.PublicKey(), 5_000)), p, RefuseTransferOut},
	} {
		err := Inspect(c.tx, nil, c.policy)
		var ie *InspectError
		if !errors.As(err, &ie) || ie.Reason != c.reason {
			t.Errorf("%s: %v, want %s", name, err, c.reason)
		}
	}
}

// TestParseSimResultBalances: a current RPC's simulation carries the fee,
// the lamports and the token balances before and after.
func TestParseSimResultBalances(t *testing.T) {
	raw := json.RawMessage(`{"err":null,"logs":[],"unitsConsumed":450,"fee":15000,"preBalances":[50100000,1],"postBalances":[50078000,1],
		"preTokenBalances":[],"postTokenBalances":[{"accountIndex":1,"mint":"M","owner":"O","programId":"P","uiTokenAmount":{"amount":"7","decimals":6}}],
		"loadedAddresses":{"writable":["4ACfpUFoaSD9bfPdeu6DBt89gB6ENTeHBXCAi87NhDEE"],"readonly":[]}}`)
	s, err := ParseSimResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !s.OK() || !s.HasBalances() || *s.Fee != 15000 || s.PostBalances[0] != 50078000 || len(s.PostTokenBalances) != 1 ||
		s.PostTokenBalances[0].Amount != "7" || len(s.LoadedWritable) != 1 {
		t.Fatalf("%+v", s)
	}
	old, _ := ParseSimResult(json.RawMessage(`{"err":null,"logs":[],"unitsConsumed":1}`))
	if old.HasBalances() {
		t.Fatal("an older reply has no balances")
	}
}

// readFixture reads a recorded vendor reply from the directory named by
// LONGTAIL_WALLET_FIXTURES (default testdata). Recorded transactions carry
// real addresses and are never committed, so the test skips without them.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	dir := os.Getenv("LONGTAIL_WALLET_FIXTURES")
	if dir == "" {
		dir = "testdata"
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Skipf("recorded fixture %s not present (never committed)", name)
	}
	return b
}

// TestInspectorMemo: a memo within MaxMemoBytes signed by the wallet
// passes; one over the cap, any memo with no cap, and a memo naming an
// account that did not sign are refused.
func TestInspectorMemo(t *testing.T) {
	sg, _ := newTestSigner()
	w := sg.PublicKey()
	other, _ := newTestSigner()
	p := Policy{Wallet: w, Jupiter: JupiterV6, MaxMemoBytes: 32}
	build := func(ixs ...Instruction) *Transaction {
		tx, err := Compile(w, ixs, Hash{1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	ix := Memo(w, []byte("steward proposal 7"))
	if ix.ProgramID != MemoProgram || len(ix.Accounts) != 1 || !ix.Accounts[0].IsSigner || ix.Accounts[0].IsWritable {
		t.Fatalf("memo instruction %+v", ix)
	}
	for name, tx := range map[string]*Transaction{
		"within the cap": build(ix),
		"at the cap":     build(Memo(w, bytes.Repeat([]byte("a"), 32))),
		"unsigned memo":  build(Instruction{ProgramID: MemoProgram, Data: []byte("no signer")}),
	} {
		if err := Inspect(tx, nil, p); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	noCap := p
	noCap.MaxMemoBytes = 0
	nonSigner := Instruction{ProgramID: MemoProgram, Data: []byte("hi"), Accounts: []AccountMeta{{PubKey: other.PublicKey()}}}
	for name, c := range map[string]struct {
		tx     *Transaction
		policy Policy
		reason string
	}{
		"over the cap":       {build(Memo(w, bytes.Repeat([]byte("a"), 33))), p, RefuseMemo},
		"no cap":             {build(ix), noCap, RefuseMemo},
		"a non-signer":       {build(nonSigner), p, RefuseMemo},
		"not UTF-8":          {build(Memo(w, []byte{0xff, 0xfe})), p, RefuseMemo},
		"another key signed": {build(Memo(other.PublicKey(), []byte("hi"))), p, RefuseSigners},
	} {
		err := Inspect(c.tx, nil, c.policy)
		var ie *InspectError
		if !errors.As(err, &ie) || ie.Reason != c.reason {
			t.Errorf("%s: %v, want %s", name, err, c.reason)
		}
	}
}
