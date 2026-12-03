package guard

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/squads"
)

// newKey is a fresh key made at test time; never a real address.
func newKey(t *testing.T) wallet.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var k wallet.PublicKey
	copy(k[:], pub)
	return k
}

type fixture struct {
	multisig, vault, agent, dest, mint wallet.PublicKey
	transfer                           Transfer
}

func newFixture(t *testing.T) fixture {
	f := fixture{multisig: newKey(t), agent: newKey(t), dest: newKey(t), mint: newKey(t)}
	v, _, err := squads.VaultAddress(f.multisig, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.vault = v
	f.transfer = Transfer{Vault: v, Mint: f.mint, TokenProgram: wallet.TokenProgram, Decimals: 9, Amount: 41_000_000_000_000,
		Destination: f.dest, Symbol: "ORBT", DestinationLabel: "the trading account"}
	return f
}

func (f fixture) transferIx(t *testing.T) wallet.Instruction {
	src, _ := f.transfer.SourceAccount()
	dst, _ := f.transfer.DestAccount()
	return wallet.TransferChecked(wallet.TokenProgram, src, f.mint, dst, f.vault, f.transfer.Amount, 9)
}

func compile(t *testing.T, payer wallet.PublicKey, ixs ...wallet.Instruction) *wallet.Message {
	t.Helper()
	tx, err := wallet.Compile(payer, ixs, wallet.Hash{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &tx.Message
}

func wantRefusal(t *testing.T, r Result, step, reason string) {
	t.Helper()
	if r.OK || r.Reason != reason || r.Step != step {
		t.Fatalf("got ok=%v reason=%q step=%q (%s) %v; want %s/%s", r.OK, r.Reason, r.Step, r.Sentence, r.Detail, step, reason)
	}
	if r.Sentence == "" {
		t.Fatal("refusal without a sentence")
	}
}

func TestInnerPasses(t *testing.T) {
	f := newFixture(t)
	r := CheckInner(compile(t, f.vault, f.transferIx(t)), f.transfer)
	if !r.OK {
		t.Fatal(r)
	}
	if r.Sentence != "The transaction moves 41,000 ORBT from the treasury to the trading account and nothing else." {
		t.Fatal(r.Sentence)
	}
	// With compute budget and the destination account created first.
	tr := f.transfer
	tr.CreateDestinationAccount = true
	create, _, _ := wallet.CreateATAIdempotent(f.vault, f.dest, f.mint, wallet.TokenProgram)
	m := compile(t, f.vault, wallet.SetComputeUnitLimit(50_000), wallet.SetComputeUnitPrice(1000), create, f.transferIx(t))
	if r := CheckInner(m, tr); !r.OK {
		t.Fatal(r)
	}
	// SOL.
	sol := Transfer{Vault: f.vault, Native: true, Amount: 1_500_000_000, Destination: f.dest, DestinationLabel: "the trading account"}
	r = CheckInner(compile(t, f.vault, wallet.SystemTransfer(f.vault, f.dest, sol.Amount)), sol)
	if !r.OK || !strings.Contains(r.Sentence, "1.5 SOL") {
		t.Fatal(r)
	}
}

func TestInnerRefusals(t *testing.T) {
	f := newFixture(t)
	other := newKey(t)
	src, _ := f.transfer.SourceAccount()
	dst, _ := f.transfer.DestAccount()
	wrongDst, _ := wallet.AssociatedTokenAddress(other, f.mint, wallet.TokenProgram)
	setAuth := wallet.Instruction{ProgramID: wallet.TokenProgram, Data: append([]byte{6, 2, 1}, other[:]...),
		Accounts: []wallet.AccountMeta{{PubKey: src, IsWritable: true}, {PubKey: f.vault, IsSigner: true}}}
	approve := wallet.Instruction{ProgramID: wallet.TokenProgram, Data: []byte{4, 1, 0, 0, 0, 0, 0, 0, 0},
		Accounts: []wallet.AccountMeta{{PubKey: src, IsWritable: true}, {PubKey: other}, {PubKey: f.vault, IsSigner: true}}}
	memo := wallet.Instruction{ProgramID: wallet.MustKey("MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr"), Data: []byte("hi")}
	assign := wallet.Instruction{ProgramID: wallet.SystemProgram, Data: append([]byte{1, 0, 0, 0}, other[:]...),
		Accounts: []wallet.AccountMeta{{PubKey: f.vault, IsSigner: true, IsWritable: true}}}
	cases := []struct {
		name   string
		msg    *wallet.Message
		reason string
	}{
		{"fee payer", compile(t, other, f.transferIx(t)), RefuseFeePayer},
		{"extra signer", compile(t, f.vault, f.transferIx(t), wallet.SystemTransfer(other, f.vault, 1)), RefuseSigners},
		{"unlisted program", compile(t, f.vault, memo, f.transferIx(t)), RefuseProgram},
		{"token-2022 when plan is SPL", compile(t, f.vault, wallet.TransferChecked(wallet.Token2022Program, src, f.mint, dst, f.vault, f.transfer.Amount, 9)), RefuseProgram},
		{"two transfers", compile(t, f.vault, f.transferIx(t), f.transferIx(t)), RefuseInstruction},
		{"no transfer", compile(t, f.vault, wallet.SetComputeUnitLimit(1)), RefuseInstruction},
		{"wrong amount", compile(t, f.vault, wallet.TransferChecked(wallet.TokenProgram, src, f.mint, dst, f.vault, 1, 9)), RefuseInstruction},
		{"heap frame", compile(t, f.vault, wallet.Instruction{ProgramID: wallet.ComputeBudgetProgram, Data: []byte{1, 0, 0, 1, 0}}, f.transferIx(t)), RefuseInstruction},
		{"elsewhere", compile(t, f.vault, wallet.TransferChecked(wallet.TokenProgram, src, f.mint, wrongDst, f.vault, f.transfer.Amount, 9)), RefuseTransferOut},
		{"other source", compile(t, f.vault, wallet.TransferChecked(wallet.TokenProgram, newKey(t), f.mint, dst, f.vault, f.transfer.Amount, 9)), RefuseTransferOut},
		{"other mint", compile(t, f.vault, wallet.TransferChecked(wallet.TokenProgram, src, newKey(t), dst, f.vault, f.transfer.Amount, 9)), RefuseTransferOut},
		{"sol too", compile(t, f.vault, f.transferIx(t), wallet.SystemTransfer(f.vault, other, 5)), RefuseTransferOut},
		{"close", compile(t, f.vault, f.transferIx(t), wallet.CloseAccount(wallet.TokenProgram, src, other, f.vault)), RefuseTransferOut},
		{"unchecked transfer", compile(t, f.vault, wallet.Instruction{ProgramID: wallet.TokenProgram, Data: []byte{3, 1, 0, 0, 0, 0, 0, 0, 0},
			Accounts: []wallet.AccountMeta{{PubKey: src, IsWritable: true}, {PubKey: dst, IsWritable: true}, {PubKey: f.vault, IsSigner: true}}}), RefuseTransferOut},
		{"set authority", compile(t, f.vault, f.transferIx(t), setAuth), RefuseAuthority},
		{"approve", compile(t, f.vault, approve, f.transferIx(t)), RefuseAuthority},
		{"assign", compile(t, f.vault, assign, f.transferIx(t)), RefuseAuthority},
		{"ata create not allowed", func() *wallet.Message {
			c, _, _ := wallet.CreateATAIdempotent(f.vault, f.dest, f.mint, wallet.TokenProgram)
			return compile(t, f.vault, c, f.transferIx(t))
		}(), RefuseProgram},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRefusal(t, CheckInner(c.msg, f.transfer), StepInner, c.reason) })
	}
	// An ATA create for someone else, when creation is allowed.
	tr := f.transfer
	tr.CreateDestinationAccount = true
	c, _, _ := wallet.CreateATAIdempotent(f.vault, other, f.mint, wallet.TokenProgram)
	wantRefusal(t, CheckInner(compile(t, f.vault, c, f.transferIx(t)), tr), StepInner, RefuseTransferOut)
	// SOL to the wrong place.
	sol := Transfer{Vault: f.vault, Native: true, Amount: 10, Destination: f.dest}
	wantRefusal(t, CheckInner(compile(t, f.vault, wallet.SystemTransfer(f.vault, other, 10)), sol), StepInner, RefuseTransferOut)
	// A compute unit price over the cap.
	tr = f.transfer
	tr.MaxComputeUnitPrice = 100
	wantRefusal(t, CheckInner(compile(t, f.vault, wallet.SetComputeUnitPrice(101), f.transferIx(t)), tr), StepInner, RefuseInstruction)
}

// fakeSim returns results in turn and records what it was asked.
type fakeSim struct {
	results []*wallet.SimResult
	err     error
	seen    []*wallet.Transaction
}

func (s *fakeSim) SimulateTransaction(_ context.Context, b []byte, o wallet.SimOptions) (*wallet.SimResult, error) {
	tx, err := wallet.DecodeTransaction(b)
	if err != nil {
		return nil, err
	}
	if o.SigVerify || !o.ReplaceRecentBlockhash {
		return nil, errors.New("want sigVerify off and the blockhash replaced")
	}
	s.seen = append(s.seen, tx)
	if s.err != nil {
		return nil, s.err
	}
	r := s.results[0]
	s.results = s.results[1:]
	return r, nil
}

func okSim(m *wallet.Message, dst wallet.PublicKey, mint wallet.PublicKey, pre, post string) *wallet.SimResult {
	idx := 0
	for i, k := range m.AccountKeys {
		if k == dst {
			idx = i
		}
	}
	fee := uint64(5000)
	return &wallet.SimResult{Err: json.RawMessage("null"), Logs: []string{"Program log: ok"}, UnitsConsumed: 6000, Fee: &fee,
		PreTokenBalances:  []wallet.TokenBalance{{AccountIndex: idx, Mint: mint.String(), Amount: pre}},
		PostTokenBalances: []wallet.TokenBalance{{AccountIndex: idx, Mint: mint.String(), Amount: post}}}
}

func TestSimulation(t *testing.T) {
	f := newFixture(t)
	m := compile(t, f.vault, f.transferIx(t))
	dst, _ := f.transfer.DestAccount()

	s := &fakeSim{results: []*wallet.SimResult{okSim(m, dst, f.mint, "5", "41000000000005")}}
	r := CheckSimulation(context.Background(), s, m, f.transfer, f.agent)
	if !r.OK || r.Detail["mode"] != SimVaultPays || s.seen[0].Message.FeePayer() != f.vault {
		t.Fatal(r)
	}

	// The vault holds no SOL: fall back to the agent paying the simulated fee.
	agentPaid := compile(t, f.agent, f.transferIx(t))
	s = &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage(`"AccountNotFound"`)}, okSim(agentPaid, dst, f.mint, "0", "41000000000000")}}
	r = CheckSimulation(context.Background(), s, m, f.transfer, f.agent)
	if !r.OK || r.Detail["mode"] != SimAgentPays || s.seen[1].Message.FeePayer() != f.agent {
		t.Fatal(r)
	}

	// Refusals.
	failed := &fakeSim{results: []*wallet.SimResult{{Err: json.RawMessage(`{"InstructionError":[0,{"Custom":1}]}`), Logs: []string{"insufficient funds"}}}}
	wantRefusal(t, CheckSimulation(context.Background(), failed, m, f.transfer, f.agent), StepSimulation, RefuseSimulationFailed)
	short := &fakeSim{results: []*wallet.SimResult{okSim(m, dst, f.mint, "0", "1")}}
	wantRefusal(t, CheckSimulation(context.Background(), short, m, f.transfer, f.agent), StepSimulation, RefuseSimulationFailed)
	down := &fakeSim{err: errors.New("connection refused")}
	wantRefusal(t, CheckSimulation(context.Background(), down, m, f.transfer, f.agent), StepSimulation, RefuseSimulationFailed)
	wantRefusal(t, CheckSimulation(context.Background(), nil, m, f.transfer, f.agent), StepSimulation, RefuseSimulationFailed)
}

func TestPrice(t *testing.T) {
	in := PriceInput{Amount: 41_000_000_000_000, Decimals: 9, Symbol: "ORBT", PriceUSD: 0.4803, SellUSD: 19_700}
	r := CheckPrice(in)
	if !r.OK {
		t.Fatal(r)
	}
	if r.Sentence != "At CoinGecko's price of $0.4803, 41,000 ORBT is worth $19,692, within 1.5% of the plan's $19,700." {
		t.Fatal(r.Sentence)
	}
	in.SellUSD = 20_400 // 3.5% away
	r = CheckPrice(in)
	wantRefusal(t, r, StepPrice, RefusePriceGap)
	if !strings.Contains(r.Sentence, "3.5% away") || !strings.Contains(r.Sentence, "limit is 1.5%") {
		t.Fatal(r.Sentence)
	}
	in.PriceUSD = 0
	wantRefusal(t, CheckPrice(in), StepPrice, RefusePriceGap)
	// Exactly at the edge passes.
	edge := PriceInput{Amount: 1_000_000, Decimals: 6, PriceUSD: 1.015, SellUSD: 1}
	if r := CheckPrice(edge); !r.OK {
		t.Fatal(r)
	}
}

// outerFor builds a filing in the expected shape, with hooks to tamper.
func outerFor(t *testing.T, f fixture, inner *wallet.Message, idx uint64, tamper func(*[]wallet.Instruction)) *wallet.Transaction {
	t.Helper()
	sm, err := squads.FromWallet(inner)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := sm.Encode()
	vtc, _ := squads.VaultTransactionCreate(f.multisig, idx, f.agent, f.agent, squads.VaultTransactionCreateArgs{TransactionMessage: b})
	pc, _ := squads.ProposalCreate(f.multisig, idx, f.agent, f.agent, false)
	ixs := []wallet.Instruction{wallet.SetComputeUnitPrice(1000), vtc, pc}
	if tamper != nil {
		tamper(&ixs)
	}
	tx, err := wallet.Compile(f.agent, ixs, wallet.Hash{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestOuter(t *testing.T) {
	f := newFixture(t)
	inner := compile(t, f.vault, f.transferIx(t))
	filing := Filing{Multisig: f.multisig, TransactionIndex: 7, Agent: f.agent}
	r := CheckOuter(outerFor(t, f, inner, 7, nil), inner, filing)
	if !r.OK {
		t.Fatal(r)
	}

	other := newKey(t)
	// One changed account inside the embedded message.
	changed := compile(t, f.vault, f.transferIx(t))
	changed.AccountKeys[2] = other
	r = CheckOuter(outerFor(t, f, changed, 7, nil), inner, filing)
	wantRefusal(t, r, StepOuter, RefuseMessageMismatch)
	if !strings.HasPrefix(r.Detail["field"].(string), "account_keys[") {
		t.Fatal(r.Detail)
	}
	// One changed data byte.
	changedData := compile(t, f.vault, f.transferIx(t))
	changedData.Instructions[0].Data = append([]byte{}, changedData.Instructions[0].Data...)
	changedData.Instructions[0].Data[1] ^= 1
	wantRefusal(t, CheckOuter(outerFor(t, f, changedData, 7, nil), inner, filing), StepOuter, RefuseMessageMismatch)

	cases := []struct {
		name   string
		tx     *wallet.Transaction
		reason string
	}{
		{"vault index", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			(*ixs)[1].Data[8] = 1
		}), RefuseMessageMismatch},
		{"proposal for another index", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			pc, _ := squads.ProposalCreate(f.multisig, 8, f.agent, f.agent, false)
			(*ixs)[2] = pc
		}), RefuseIndexMismatch},
		{"both for another index", outerFor(t, f, inner, 9, nil), RefuseIndexMismatch},
		{"unlisted program", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			*ixs = append(*ixs, wallet.SystemTransfer(f.agent, other, 1))
		}), RefuseProgram},
		{"no proposal", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) { *ixs = (*ixs)[:2] }), RefuseInstruction},
		{"draft", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			pc, _ := squads.ProposalCreate(f.multisig, 7, f.agent, f.agent, true)
			(*ixs)[2] = pc
		}), RefuseInstruction},
		{"other multisig", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			(*ixs)[2].Accounts[0].PubKey = other
		}), RefuseInstruction},
		{"second signer", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			(*ixs)[1].Accounts[3] = wallet.AccountMeta{PubKey: other, IsSigner: true, IsWritable: true}
		}), RefuseSigners},
		{"ephemeral signers", outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
			(*ixs)[1].Data[9] = 1
		}), RefuseSigners},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRefusal(t, CheckOuter(c.tx, inner, filing), StepOuter, c.reason) })
	}
	// Whatever the key's chain permissions, the agent may only propose:
	// every other Squads instruction, known or not, is refused by name.
	pa, _, _ := squads.ProposalAddress(f.multisig, 7)
	for _, name := range []string{"proposal_approve", "proposal_reject", "proposal_cancel", "proposal_cancel_v2", "proposal_activate",
		"vault_transaction_execute", "config_transaction_create", "config_transaction_execute", "multisig_add_member",
		"multisig_change_threshold", "batch_create", "batch_execute_transaction", "spending_limit_use",
		"vault_transaction_accounts_close", "transaction_buffer_create", "vault_transaction_create_from_buffer", ""} {
		t.Run("may only propose: "+name, func(t *testing.T) {
			data := []byte{9, 9, 9, 9, 9, 9, 9, 9, 0}
			if name != "" {
				h := sha256.Sum256([]byte("global:" + name))
				data = append(h[:8:8], 0)
			}
			tx := outerFor(t, f, inner, 7, func(ixs *[]wallet.Instruction) {
				*ixs = append(*ixs, wallet.Instruction{ProgramID: squads.ProgramID, Data: data, Accounts: []wallet.AccountMeta{
					{PubKey: f.multisig}, {PubKey: f.agent, IsSigner: true, IsWritable: true}, {PubKey: pa, IsWritable: true}}})
			})
			r := CheckOuter(tx, inner, filing)
			wantRefusal(t, r, StepOuter, RefuseAgentMayOnlyPropose)
			if name != "" && r.Detail["squads_instruction"] != name {
				t.Fatal(r.Detail)
			}
		})
	}
	// Someone else pays.
	tx := outerFor(t, f, inner, 7, nil)
	wantRefusal(t, CheckOuter(tx, inner, Filing{Multisig: f.multisig, TransactionIndex: 7, Agent: other}), StepOuter, RefuseFeePayer)
	// A compute unit price over the cap.
	wantRefusal(t, CheckOuter(tx, inner, Filing{Multisig: f.multisig, TransactionIndex: 7, Agent: f.agent, MaxComputeUnitPrice: 10}), StepOuter, RefuseInstruction)
}

func TestRunStopsAtFirstRefusal(t *testing.T) {
	f := newFixture(t)
	inner := compile(t, f.vault, f.transferIx(t))
	dst, _ := f.transfer.DestAccount()
	in := Input{Transfer: f.transfer, Inner: inner, Outer: outerFor(t, f, inner, 7, nil),
		Filing: Filing{Multisig: f.multisig, TransactionIndex: 7, Agent: f.agent},
		Price:  PriceInput{Amount: f.transfer.Amount, Decimals: 9, Symbol: "ORBT", PriceUSD: 0.48, SellUSD: 19_680},
		Sim:    &fakeSim{results: []*wallet.SimResult{okSim(inner, dst, f.mint, "0", "41000000000000")}}}
	rs := Run(context.Background(), in)
	if !AllOK(rs) {
		t.Fatal(rs)
	}
	in.Price.SellUSD = 30_000
	in.Sim = &fakeSim{results: []*wallet.SimResult{okSim(inner, dst, f.mint, "0", "41000000000000")}}
	rs = Run(context.Background(), in)
	if len(rs) != 3 || rs[2].Reason != RefusePriceGap || AllOK(rs) {
		t.Fatal(rs)
	}
}

func TestFormat(t *testing.T) {
	cases := map[string]string{
		FormatAmount(41_000_000_000_000, 9): "41,000",
		FormatAmount(1_234_567, 6):          "1.234567",
		FormatAmount(5, 9):                  "0.000000005",
		FormatAmount(0, 0):                  "0",
		FormatAmount(1_000_000, 0):          "1,000,000",
		FormatUSD(19_692.3):                 "$19,692",
		FormatUSD(12.5):                     "$12.50",
		FormatUSD(0.4803):                   "$0.4803",
		FormatUSD(0.000123456):              "$0.0001235",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}
