package sale

import (
	"errors"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/jupiter/jupitertest"
)

// The inspector on synthetic transactions: a recorded Jupiter route for a
// synthetic address nobody owns (jupitertest.Vault, the user it was
// recorded for), compiled the way Prepare compiles it, then changed one way
// at a time. Every key below is synthetic.

var stranger = wallet.MustKey("WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB")

type fixture struct {
	who    wallet.PublicKey
	q      *jupiter.Quote
	sw     *jupiter.Swap
	list   []wallet.LookupTable
	tabs   map[wallet.PublicKey][]wallet.PublicKey
	expect Expect
}

func newFixture(t *testing.T, stem string) fixture {
	t.Helper()
	q, sw := jupitertest.Parsed(t, stem)
	list, tabs := jupitertest.Tables(sw)
	who := jupitertest.Vault()
	src, _ := wallet.AssociatedTokenAddress(who, jupitertest.JUP, wallet.TokenProgram)
	dst, _ := wallet.AssociatedTokenAddress(who, USDC, wallet.TokenProgram)
	return fixture{who: who, q: q, sw: sw, list: list, tabs: tabs, expect: Expect{Wallet: who, InputMint: jupitertest.JUP, OutputMint: USDC,
		InputProgram: wallet.TokenProgram, OutputProgram: wallet.TokenProgram, InAmount: q.InAmount, MinOut: q.OtherAmountThreshold,
		Tables: tabs, Owned: []wallet.PublicKey{src, dst}, MaxComputeUnitPrice: MaxComputeUnitPrice}}
}

// build compiles the sale with extra instructions before and after it.
func (f fixture) build(t *testing.T, payer wallet.PublicKey, price uint64, pre, post []wallet.Instruction) *wallet.Transaction {
	t.Helper()
	ixs := append([]wallet.Instruction{wallet.SetComputeUnitLimit(300_000), wallet.SetComputeUnitPrice(price)}, pre...)
	ixs = append(append(ixs, f.sw.Instructions()...), post...)
	tx, err := wallet.Compile(payer, ixs, wallet.Hash{1}, f.list)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func reason(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Reason
	}
	if err != nil {
		return "other: " + err.Error()
	}
	return ""
}

func TestInspectPassesThePreparedSale(t *testing.T) {
	for _, stem := range []string{jupitertest.JupDirect, jupitertest.JupMA40} {
		f := newFixture(t, stem)
		tx := f.build(t, f.who, DefaultComputeUnitPrice, nil, nil)
		if err := Inspect(tx, f.expect); err != nil {
			t.Fatalf("%s: the prepared sale was refused: %v", stem, err)
		}
		// and once it has been through the wire format
		back, err := wallet.DecodeTransaction(tx.Serialize())
		if err != nil {
			t.Fatal(err)
		}
		if err := Inspect(back, f.expect); err != nil {
			t.Fatalf("%s: refused after decoding: %v", stem, err)
		}
	}
}

func TestInspectRefuses(t *testing.T) {
	f := newFixture(t, jupitertest.JupDirect)
	src, _ := wallet.AssociatedTokenAddress(f.who, jupitertest.JUP, wallet.TokenProgram)
	theirs, _ := wallet.AssociatedTokenAddress(stranger, jupitertest.JUP, wallet.TokenProgram)
	other, _ := wallet.AssociatedTokenAddress(f.who, wallet.MustKey("Tok1111111111111111111111111111111111111111"), wallet.TokenProgram)
	ok := func() *wallet.Transaction { return f.build(t, f.who, DefaultComputeUnitPrice, nil, nil) }

	cases := []struct {
		name   string
		tx     func() *wallet.Transaction
		expect func(Expect) Expect
		want   string
	}{
		{"already signed", func() *wallet.Transaction { tx := ok(); tx.Signatures[0][0] = 1; return tx }, nil, RefuseSigned},
		{"another fee payer", func() *wallet.Transaction { return f.build(t, stranger, DefaultComputeUnitPrice, nil, nil) }, nil, RefuseFeePayer},
		{"a second signer", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{wallet.Memo(stranger, []byte("hi"))})
		}, nil, RefuseSigners},
		{"SOL to a stranger", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{wallet.SystemTransfer(f.who, stranger, 1)})
		}, nil, RefuseProgram},
		{"a memo", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{wallet.Memo(f.who, []byte("hi"))})
		}, nil, RefuseProgram},
		{"tokens to a stranger", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{
				wallet.TransferChecked(wallet.TokenProgram, src, jupitertest.JUP, theirs, f.who, 1, 6)})
		}, nil, RefuseTransferOut},
		{"a delegate", func() *wallet.Transaction {
			approve := wallet.Instruction{ProgramID: wallet.TokenProgram, Data: []byte{4, 1, 0, 0, 0, 0, 0, 0, 0},
				Accounts: []wallet.AccountMeta{{PubKey: src, IsWritable: true}, {PubKey: stranger}, {PubKey: f.who, IsSigner: true}}}
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{approve})
		}, nil, RefuseAuthority},
		{"another of the wallet's accounts writable", func() *wallet.Transaction {
			revoke := wallet.Instruction{ProgramID: wallet.TokenProgram, Data: []byte{5},
				Accounts: []wallet.AccountMeta{{PubKey: other, IsWritable: true}, {PubKey: f.who, IsSigner: true}}}
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{revoke})
		}, func(e Expect) Expect { e.Owned = append(e.Owned, other); return e }, RefuseWritable},
		{"Jupiter twice", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, nil, []wallet.Instruction{f.sw.Swap})
		}, nil, RefuseNoSwap},
		{"no swap at all", func() *wallet.Transaction {
			tx, err := wallet.Compile(f.who, []wallet.Instruction{wallet.SetComputeUnitLimit(1)}, wallet.Hash{1}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return tx
		}, nil, RefuseNoSwap},
		{"a fee over the cap", func() *wallet.Transaction { return f.build(t, f.who, MaxComputeUnitPrice+1, nil, nil) }, nil, RefuseComputeBudget},
		{"the fee set twice", func() *wallet.Transaction {
			return f.build(t, f.who, DefaultComputeUnitPrice, []wallet.Instruction{wallet.SetComputeUnitPrice(1)}, nil)
		}, nil, RefuseComputeBudget},
		{"another amount", ok, func(e Expect) Expect { e.InAmount++; return e }, RefuseRoute},
		{"less than the minimum", ok, func(e Expect) Expect { e.MinOut += 10; return e }, RefuseRoute},
		{"another coin", ok, func(e Expect) Expect {
			e.InputMint = wallet.MustKey("Tok1111111111111111111111111111111111111111")
			return e
		}, RefuseRoute},
		{"paid to someone else's account", ok, func(e Expect) Expect { e.Wallet = stranger; return e }, RefuseFeePayer},
		{"a table Mandate did not read", ok, func(e Expect) Expect {
			e.Tables = map[wallet.PublicKey][]wallet.PublicKey{}
			return e
		}, RefuseLookup},
	}
	for _, c := range cases {
		e := f.expect
		if c.expect != nil {
			e = c.expect(e)
		}
		if got := reason(Inspect(c.tx(), e)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The swap paying a stranger's USDC account: the route's destination is
// rewritten in the instruction itself.
func TestInspectRefusesPayingAnother(t *testing.T) {
	f := newFixture(t, jupitertest.JupDirect)
	theirs, _ := wallet.AssociatedTokenAddress(stranger, USDC, wallet.TokenProgram)
	dst, _ := wallet.AssociatedTokenAddress(f.who, USDC, wallet.TokenProgram)
	sw := *f.sw
	sw.Swap.Accounts = append([]wallet.AccountMeta{}, f.sw.Swap.Accounts...)
	n := 0
	for i, a := range sw.Swap.Accounts {
		if a.PubKey == dst {
			sw.Swap.Accounts[i].PubKey = theirs
			n++
		}
	}
	if n == 0 {
		t.Fatal("the recorded swap has no USDC account of the wallet")
	}
	g := f
	g.sw = &sw
	if got := reason(Inspect(g.build(t, f.who, DefaultComputeUnitPrice, nil, nil), f.expect)); got != RefuseTransferOut {
		t.Fatalf("got %q", got)
	}
}
