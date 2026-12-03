package guard

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/jupiter/jupitertest"
	"github.com/mide-clp/mandate/internal/squads"
)

// swapFixture is a recorded Jupiter route compiled for the synthetic vault
// with made-up lookup table contents.
type swapFixture struct {
	quote  *jupiter.Quote
	sw     *jupiter.Swap
	list   []wallet.LookupTable
	tables map[wallet.PublicKey][]wallet.PublicKey
	inner  *wallet.Message
	plan   Swap
}

func newSwapFixture(t *testing.T, stem string, edit func(ixs []wallet.Instruction) []wallet.Instruction) swapFixture {
	t.Helper()
	q, sw := jupitertest.Parsed(t, stem)
	list, tables := jupitertest.Tables(sw)
	ixs := sw.Instructions()
	if edit != nil {
		ixs = edit(ixs)
	}
	vault := jupitertest.Vault()
	tx, err := wallet.Compile(vault, ixs, wallet.Hash{}, list)
	if err != nil {
		t.Fatal(err)
	}
	in := wallet.MustKey(q.InputMint)
	inDec := uint8(6)
	sym := "JUP"
	if in == wallet.WrappedSOL {
		inDec, sym = 9, "SOL"
	}
	return swapFixture{quote: q, sw: sw, list: list, tables: tables, inner: &tx.Message, plan: Swap{Vault: vault, InputMint: in,
		OutputMint: jupitertest.USDC, InputProgram: wallet.TokenProgram, OutputProgram: wallet.TokenProgram, InDecimals: inDec, OutDecimals: 6,
		InAmount: q.InAmount, MinOut: q.OtherAmountThreshold, InSymbol: sym, OutSymbol: "USDC", Tables: tables}}
}

// swapIndex is the Jupiter instruction's position.
func swapIndex(ixs []wallet.Instruction) int {
	for i, ix := range ixs {
		if ix.ProgramID == wallet.JupiterV6 {
			return i
		}
	}
	return -1
}

func TestInnerSwapPasses(t *testing.T) {
	for _, stem := range []string{jupitertest.JupMA40, jupitertest.JupMA30, jupitertest.JupDirect, jupitertest.JupMA64, jupitertest.SolMA40} {
		f := newSwapFixture(t, stem, nil)
		if len(f.inner.Lookups) == 0 {
			t.Fatalf("%s: the message uses no lookup table", stem)
		}
		r := CheckInnerSwap(f.inner, f.plan)
		if !r.OK {
			t.Fatalf("%s: %+v", stem, r)
		}
		if !strings.HasPrefix(r.Sentence, "The transaction sells ") || !strings.Contains(r.Sentence, "for at least") {
			t.Fatal(r.Sentence)
		}
	}
	f := newSwapFixture(t, jupitertest.JupMA40, nil)
	if got := CheckInnerSwap(f.inner, f.plan).Sentence; got != "The transaction sells 50,000 JUP through Jupiter for at least 11,223 USDC, paid into the treasury's own account, and does nothing else." {
		t.Fatal(got)
	}
}

func TestInnerSwapRefusals(t *testing.T) {
	other := newKey(t)
	cases := []struct {
		name, reason string
		stem         string
		edit         func([]wallet.Instruction) []wallet.Instruction
		plan         func(*Swap)
	}{
		{name: "unlisted program", reason: RefuseProgram, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			return append(ixs, wallet.Instruction{ProgramID: wallet.MemoProgram, Data: []byte("hi")})
		}},
		{name: "compute budget", reason: RefuseProgram, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			return append([]wallet.Instruction{wallet.SetComputeUnitLimit(400_000)}, ixs...)
		}},
		{name: "squads inside the vault", reason: RefuseProgram, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			pc, _ := squads.ProposalCreate(jupitertest.Multisig, 9, jupitertest.Vault(), jupitertest.Vault(), false)
			return append(ixs, pc)
		}},
		{name: "token sent away", reason: RefuseTransferOut, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			src, _ := wallet.AssociatedTokenAddress(jupitertest.Vault(), jupitertest.USDC, wallet.TokenProgram)
			dst, _ := wallet.AssociatedTokenAddress(other, jupitertest.USDC, wallet.TokenProgram)
			return append(ixs, wallet.TransferChecked(wallet.TokenProgram, src, jupitertest.USDC, dst, jupitertest.Vault(), 1, 6))
		}},
		{name: "authority change", reason: RefuseAuthority, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			src, _ := wallet.AssociatedTokenAddress(jupitertest.Vault(), jupitertest.USDC, wallet.TokenProgram)
			data := append([]byte{6, 2, 1}, other[:]...)
			return append(ixs, wallet.Instruction{ProgramID: wallet.TokenProgram, Data: data,
				Accounts: []wallet.AccountMeta{{PubKey: src, IsWritable: true}, {PubKey: jupitertest.Vault(), IsSigner: true}}})
		}},
		{name: "SOL moved in a token swap", reason: RefuseTransferOut, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			return append(ixs, wallet.SystemTransfer(jupitertest.Vault(), other, 1))
		}},
		{name: "two routes", reason: RefuseInstruction, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			return append(ixs, ixs[swapIndex(ixs)])
		}},
		{name: "route pays elsewhere", reason: RefuseTransferOut, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			i := swapIndex(ixs)
			ix := ixs[i]
			ix.Accounts = append([]wallet.AccountMeta{}, ix.Accounts...)
			dst, _ := wallet.AssociatedTokenAddress(other, jupitertest.USDC, wallet.TokenProgram)
			ix.Accounts[6].PubKey = dst
			ixs[i] = ix
			return ixs
		}},
		{name: "route sells more", reason: RefuseRouteMismatch, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			i := swapIndex(ixs)
			ix := ixs[i]
			ix.Data = append([]byte{}, ix.Data...)
			at := len(ix.Data) - 19
			binary.LittleEndian.PutUint64(ix.Data[at:], binary.LittleEndian.Uint64(ix.Data[at:])*2)
			ixs[i] = ix
			return ixs
		}},
		{name: "route accepts less", reason: RefuseRouteMismatch, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			i := swapIndex(ixs)
			ix := ixs[i]
			ix.Data = append([]byte{}, ix.Data...)
			binary.LittleEndian.PutUint16(ix.Data[len(ix.Data)-3:], 900) // 9% slippage
			ixs[i] = ix
			return ixs
		}},
		{name: "platform fee", reason: RefuseTransferOut, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			i := swapIndex(ixs)
			ix := ixs[i]
			ix.Data = append([]byte{}, ix.Data...)
			ix.Data[len(ix.Data)-1] = 20
			ixs[i] = ix
			return ixs
		}},
		{name: "not a route", reason: RefuseInstruction, edit: func(ixs []wallet.Instruction) []wallet.Instruction {
			i := swapIndex(ixs)
			ix := ixs[i]
			ix.Data = append([]byte{}, ix.Data...)
			d := anchorDisc("exact_out_route")
			copy(ix.Data, d[:])
			ixs[i] = ix
			return ixs
		}},
		{name: "plan sells another amount", reason: RefuseRouteMismatch, plan: func(s *Swap) { s.InAmount = s.InAmount - 1 }},
		{name: "plan buys another token", reason: RefuseRouteMismatch, plan: func(s *Swap) { s.OutputMint = wallet.WrappedSOL }},
		{name: "not paid by the vault", reason: RefuseFeePayer, plan: func(s *Swap) { s.Vault = other }},
		{name: "table not read from the chain", reason: RefuseInstruction, plan: func(s *Swap) { s.Tables = map[wallet.PublicKey][]wallet.PublicKey{} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stem := c.stem
			if stem == "" {
				stem = jupitertest.JupMA40
			}
			f := newSwapFixture(t, stem, c.edit)
			if c.plan != nil {
				c.plan(&f.plan)
			}
			r := CheckInnerSwap(f.inner, f.plan)
			wantRefusal(t, r, StepInner, c.reason)
			t.Logf("%s: %s", c.reason, r.Sentence)
		})
	}

	// A second signer beside the vault.
	f := newSwapFixture(t, jupitertest.JupMA40, func(ixs []wallet.Instruction) []wallet.Instruction {
		return append(ixs, wallet.Instruction{ProgramID: wallet.TokenProgram, Data: []byte{17},
			Accounts: []wallet.AccountMeta{{PubKey: other, IsSigner: true, IsWritable: true}}})
	})
	wantRefusal(t, CheckInnerSwap(f.inner, f.plan), StepInner, RefuseSigners)
}

func TestSimulationSwap(t *testing.T) {
	f := newSwapFixture(t, jupitertest.JupMA40, nil)
	dst, _ := f.plan.OutputAccount()
	keys, _, _ := f.inner.ResolveKeys(f.tables)
	idx := -1
	for i, k := range keys {
		if k == dst {
			idx = i
		}
	}
	bal := func(pre, post string) *wallet.SimResult {
		return &wallet.SimResult{Err: json.RawMessage("null"), UnitsConsumed: 90000,
			PreTokenBalances:  []wallet.TokenBalance{{AccountIndex: idx, Mint: jupitertest.USDC.String(), Amount: pre}},
			PostTokenBalances: []wallet.TokenBalance{{AccountIndex: idx, Mint: jupitertest.USDC.String(), Amount: post}}}
	}
	enough := "11300000000"
	s := &fakeSim{results: []*wallet.SimResult{bal("0", enough)}}
	if r := CheckSimulationSwap(context.Background(), s, f.inner, f.plan, newKey(t)); !r.OK || r.Detail["received"] != uint64(11_300_000_000) {
		t.Fatal(r)
	}
	if s.seen[0].Message.Version != 0 || len(s.seen[0].Message.Lookups) == 0 {
		t.Fatal("the simulated message lost its lookup tables")
	}
	// Less than the minimum in simulation.
	s = &fakeSim{results: []*wallet.SimResult{bal("0", "1")}}
	wantRefusal(t, CheckSimulationSwap(context.Background(), s, f.inner, f.plan, newKey(t)), StepSimulation, RefuseSimulationFailed)
	// Empty vault: the agent pays the simulated fee, tables kept.
	agent := newKey(t)
	s = &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage(`"AccountNotFound"`)}, {Err: json.RawMessage("null")}}}
	r := CheckSimulationSwap(context.Background(), s, f.inner, f.plan, agent)
	if !r.OK || r.Detail["mode"] != SimAgentPays || s.seen[1].Message.FeePayer() != agent || len(s.seen[1].Message.Lookups) == 0 {
		t.Fatal(r)
	}
	// Failure.
	s = &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage(`{"InstructionError":[2,{"Custom":6001}]}`)}}}
	wantRefusal(t, CheckSimulationSwap(context.Background(), s, f.inner, f.plan, agent), StepSimulation, RefuseSimulationFailed)
}

func TestSwapPrice(t *testing.T) {
	// The design's story: 3,790,000 ORBT at $0.0410 is $155,390; at least
	// 153,960 USDC is 0.9% below, within 1.5%.
	in := SwapPriceInput{SellAmount: 3_790_000_000_000, SellDecimals: 6, SellSymbol: "ORBT", SellPriceUSD: 0.041,
		MinOut: 153_960_000_000, BuyDecimals: 6, BuySymbol: "USDC", BuyPriceUSD: 1}
	r := CheckSwapPrice(in)
	if !r.OK {
		t.Fatal(r)
	}
	if r.Sentence != "The route promises at least 153,960 USDC, 0.9% below CoinGecko's value of 3,790,000 ORBT (155,390 USDC at $0.041 each), within the 1.5% limit." {
		t.Fatal(r.Sentence)
	}
	if r.Detail["shortfall_pct"] != 0.92 || r.Detail["max_gap_pct"] != 1.5 {
		t.Fatal(r.Detail)
	}
	// 2.5% below: refused with both figures.
	in.MinOut = 151_500_000_000
	r = CheckSwapPrice(in)
	wantRefusal(t, r, StepPrice, RefusePriceGap)
	if !strings.Contains(r.Sentence, "151,500 USDC, 2.5% below") || !strings.Contains(r.Sentence, "the limit is 1.5%") {
		t.Fatal(r.Sentence)
	}
	// The policy's own tolerance.
	in.MaxGap = 0.03
	if r := CheckSwapPrice(in); !r.OK || !strings.Contains(r.Sentence, "within the 3% limit") {
		t.Fatal(r)
	}
	// Above CoinGecko's value passes; an assumed $1 is said.
	in = SwapPriceInput{SellAmount: 50_000_000_000, SellDecimals: 6, SellSymbol: "JUP", SellPriceUSD: 0.2, MinOut: 11_223_227_112,
		BuyDecimals: 6, BuySymbol: "USDC", BuyPriceUSD: 1, BuyPriceAssumed: true}
	if r := CheckSwapPrice(in); !r.OK || !strings.Contains(r.Sentence, "no less than") || !strings.Contains(r.Sentence, "taking USDC at $1") {
		t.Fatal(r)
	}
	// No price, no check.
	in.SellPriceUSD = 0
	wantRefusal(t, CheckSwapPrice(in), StepPrice, RefusePriceGap)
	in.SellPriceUSD, in.BuyPriceUSD = 0.2, 0
	wantRefusal(t, CheckSwapPrice(in), StepPrice, RefusePriceGap)
}

// S5 with lookup tables: the embedded message keeps the inner v0 message's
// lookups (Squads' compact form, table key plus indexes) and any change to
// them is refused.
func TestOuterWithLookupTables(t *testing.T) {
	f := newSwapFixture(t, jupitertest.JupMA40, nil)
	agent := newKey(t)
	ms := jupitertest.Multisig
	filing := Filing{Multisig: ms, TransactionIndex: 12, Agent: agent}
	build := func(m *squads.Message) *wallet.Transaction {
		b, err := m.Encode()
		if err != nil {
			t.Fatal(err)
		}
		vtc, _ := squads.VaultTransactionCreate(ms, 12, agent, agent, squads.VaultTransactionCreateArgs{TransactionMessage: b})
		pc, _ := squads.ProposalCreate(ms, 12, agent, agent, false)
		tx, err := wallet.Compile(agent, []wallet.Instruction{vtc, pc}, wallet.Hash{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	sm, err := squads.FromWallet(f.inner)
	if err != nil {
		t.Fatal(err)
	}
	if len(sm.AddressTableLookups) != len(f.inner.Lookups) || len(sm.AddressTableLookups) == 0 {
		t.Fatalf("lookups %d, want %d", len(sm.AddressTableLookups), len(f.inner.Lookups))
	}
	tx := build(sm)
	if r := CheckOuter(tx, f.inner, filing); !r.OK {
		t.Fatal(r)
	}
	t.Logf("one filing with a %d-table inner message: %d bytes", len(sm.AddressTableLookups), len(tx.Serialize()))

	for _, c := range []struct {
		name, field string
		edit        func(m *squads.Message)
	}{
		{"table key", "address_table_lookups[0].account_key", func(m *squads.Message) { m.AddressTableLookups[0].AccountKey = newKey(t) }},
		{"writable index", "address_table_lookups[0].writable_indexes", func(m *squads.Message) {
			l := &m.AddressTableLookups[0]
			l.WritableIndexes = append(append([]uint8{}, l.WritableIndexes...), 200)
		}},
		{"readonly index", "address_table_lookups.len", func(m *squads.Message) { m.AddressTableLookups = m.AddressTableLookups[1:] }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, _ := squads.FromWallet(f.inner)
			c.edit(m)
			r := CheckOuter(build(m), f.inner, filing)
			wantRefusal(t, r, StepOuter, RefuseMessageMismatch)
			if r.Detail["field"] != c.field {
				t.Fatalf("field %v, want %s", r.Detail["field"], c.field)
			}
		})
	}
}

func TestOuterSplit(t *testing.T) {
	f := newSwapFixture(t, jupitertest.JupMA64, nil)
	agent := newKey(t)
	ms := jupitertest.Multisig
	filing := Filing{Multisig: ms, TransactionIndex: 3, Agent: agent}
	sm, _ := squads.FromWallet(f.inner)
	b, _ := sm.Encode()
	vtc, _ := squads.VaultTransactionCreate(ms, 3, agent, agent, squads.VaultTransactionCreateArgs{TransactionMessage: b})
	pc, _ := squads.ProposalCreate(ms, 3, agent, agent, false)
	tx := func(ixs ...wallet.Instruction) *wallet.Transaction {
		t.Helper()
		x, err := wallet.Compile(agent, ixs, wallet.Hash{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if r := CheckOuterSplit(tx(vtc), tx(pc), f.inner, filing); !r.OK || r.Detail["split"] != true {
		t.Fatal(r)
	}
	// Each half is held to its job.
	wantRefusal(t, CheckOuterSplit(tx(vtc, pc), tx(pc), f.inner, filing), StepOuter, RefuseInstruction)
	wantRefusal(t, CheckOuterSplit(tx(vtc), tx(vtc), f.inner, filing), StepOuter, RefuseInstruction)
	approve, _ := wallet.SquadsProposalApprove(ms, agent, 3, "")
	r := CheckOuterSplit(tx(vtc), tx(pc, approve), f.inner, filing)
	wantRefusal(t, r, StepOuter, RefuseAgentMayOnlyPropose)
	if r.Detail["transaction"] != "propose" {
		t.Fatal(r.Detail)
	}
	pc4, _ := squads.ProposalCreate(ms, 4, agent, agent, false)
	wantRefusal(t, CheckOuterSplit(tx(vtc), tx(pc4), f.inner, filing), StepOuter, RefuseIndexMismatch)
	// And a one-transaction filing still needs both.
	wantRefusal(t, CheckOuter(tx(vtc), f.inner, filing), StepOuter, RefuseInstruction)
}

func TestRunSwap(t *testing.T) {
	f := newSwapFixture(t, jupitertest.JupMA40, nil)
	agent := newKey(t)
	ms := jupitertest.Multisig
	sm, _ := squads.FromWallet(f.inner)
	b, _ := sm.Encode()
	vtc, _ := squads.VaultTransactionCreate(ms, 3, agent, agent, squads.VaultTransactionCreateArgs{TransactionMessage: b})
	pc, _ := squads.ProposalCreate(ms, 3, agent, agent, false)
	outer, _ := wallet.Compile(agent, []wallet.Instruction{vtc, pc}, wallet.Hash{}, nil)
	price := SwapPriceInput{SellAmount: f.plan.InAmount, SellDecimals: 6, SellSymbol: "JUP", SellPriceUSD: 0.2256, MinOut: f.plan.MinOut,
		BuyDecimals: 6, BuySymbol: "USDC", BuyPriceUSD: 1}
	in := Input{Swap: &f.plan, SwapPrice: price, Inner: f.inner, Outer: outer, Filing: Filing{Multisig: ms, TransactionIndex: 3, Agent: agent},
		Sim: &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage("null")}}}}
	rs := Run(context.Background(), in)
	if !AllOK(rs) {
		t.Fatal(rs)
	}
	in.SwapPrice.SellPriceUSD = 0.24 // the route would be 6.5% short
	in.Sim = &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage("null")}}}
	rs = Run(context.Background(), in)
	if len(rs) != 3 || rs[2].OK || rs[2].Reason != RefusePriceGap {
		t.Fatal(rs)
	}
}
