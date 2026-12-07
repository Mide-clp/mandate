package teamread

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/vault"
)

func key(b byte) wallet.PublicKey {
	var k wallet.PublicKey
	for i := range k {
		k[i] = b
	}
	return k
}

// fake answers getProgramAccounts and getTransaction from fixed data, and
// refuses the first call with a 429.
type fake struct {
	accounts map[string][]programAccount // by discriminator (base58)
	txs      map[string]json.RawMessage
	calls    atomic.Int64
	refuse   atomic.Bool
}

func (f *fake) Call(_ context.Context, method string, params any, out any) error {
	f.calls.Add(1)
	if f.refuse.CompareAndSwap(true, false) {
		return errors.New("rpc: http 429 Too Many Requests")
	}
	var v any
	switch method {
	case "getProgramAccounts":
		cfg := params.([]any)[1].(map[string]any)
		d := cfg["filters"].([]any)[0].(map[string]any)["memcmp"].(map[string]any)["bytes"].(string)
		v = f.accounts[d]
		if v == nil {
			v = []programAccount{}
		}
	case "getTransaction":
		v = f.txs[params.([]any)[0].(string)]
	default:
		return errors.New("unexpected " + method)
	}
	b, _ := json.Marshal(v)
	return json.Unmarshal(b, out)
}

func acct(addr wallet.PublicKey, data []byte) programAccount {
	var a programAccount
	a.Pubkey = addr.String()
	a.Account.Data = []string{base64.StdEncoding.EncodeToString(data), "base64"}
	return a
}

func TestProposalsJoinTheirCreator(t *testing.T) {
	ms, agent, alice := key(1), key(2), key(3)
	prop := squads.EncodeProposal(&squads.Proposal{Multisig: ms, TransactionIndex: 4, Status: squads.StatusActive, StatusTimestamp: 1_796_000_000,
		Approved: []wallet.PublicKey{alice}})
	// a vault transaction's head: discriminator, multisig, creator, index, bump, vault index
	head := append([]byte{}, squads.VaultTransactionDiscriminator[:]...)
	head = append(head, ms[:]...)
	head = append(head, agent[:]...)
	head = binary.LittleEndian.AppendUint64(head, 4)
	head = append(head, 255, 1)
	f := &fake{accounts: map[string][]programAccount{
		wallet.Base58Encode(squads.ProposalDiscriminator[:]):         {acct(key(9), prop)},
		wallet.Base58Encode(squads.VaultTransactionDiscriminator[:]): {acct(key(8), head)},
	}}
	f.refuse.Store(true)
	r := &Reader{RPC: func() vault.Caller { return f }}
	ps, err := r.Proposals(context.Background(), ms)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 {
		t.Fatalf("got %d proposals", len(ps))
	}
	p := ps[0]
	if p.Index != 4 || p.Kind != "vault" || p.Creator != agent.String() || p.VaultIndex == nil || *p.VaultIndex != 1 ||
		len(p.Approved) != 1 || p.Approved[0] != alice.String() || p.Status != squads.StatusActive || p.StatusAt.IsZero() {
		t.Fatalf("proposal %+v", p)
	}
	// kept for a minute: no second read
	n := f.calls.Load()
	if _, err := r.Proposals(context.Background(), ms); err != nil || f.calls.Load() != n {
		t.Fatalf("read again: %v, %d calls", err, f.calls.Load()-n)
	}
}

func txWith(t *testing.T, keys []string, signers int, ixs []txIx, pre, post []uint64, preTok, postTok []tokenBal) json.RawMessage {
	t.Helper()
	at := int64(1_796_000_000)
	j := txJSON{BlockTime: &at}
	j.Transaction.Message.Header.NumRequiredSignatures = signers
	j.Transaction.Message.AccountKeys = keys
	j.Transaction.Message.Instructions = ixs
	j.Meta = &struct {
		Err               json.RawMessage `json:"err"`
		PreBalances       []uint64        `json:"preBalances"`
		PostBalances      []uint64        `json:"postBalances"`
		PreTokenBalances  []tokenBal      `json:"preTokenBalances"`
		PostTokenBalances []tokenBal      `json:"postTokenBalances"`
		LoadedAddresses   struct {
			Writable []string `json:"writable"`
			Readonly []string `json:"readonly"`
		} `json:"loadedAddresses"`
		InnerInstructions []struct {
			Instructions []txIx `json:"instructions"`
		} `json:"innerInstructions"`
	}{Err: json.RawMessage("null"), PreBalances: pre, PostBalances: post, PreTokenBalances: preTok, PostTokenBalances: postTok}
	b, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tok(i int, mint, owner, amount string, dec int) tokenBal {
	b := tokenBal{AccountIndex: i, Mint: mint, Owner: owner}
	b.UITokenAmount.Amount, b.UITokenAmount.Decimals = amount, dec
	return b
}

func TestVaultTransactionReadsMovesAndWhoCarriedItOut(t *testing.T) {
	ms, member, vaultKey := key(1), key(3), key(5)
	txAddr, _, _ := squads.TransactionAddress(ms, 4)
	propAddr, _, _ := squads.ProposalAddress(ms, 4)
	execData := wallet.Base58Encode(append(append([]byte{}, func() []byte { d := anchor("global", "vault_transaction_execute"); return d[:] }()...), 0))
	keys := []string{member.String(), ms.String(), propAddr.String(), txAddr.String(), vaultKey.String(), squads.ProgramID.String(), "USDCacct", "JUPacct"}
	ix := txIx{ProgramIDIndex: 5, Accounts: []int{1, 2, 3, 0, 4}, Data: execData}
	raw := txWith(t, keys, 1, []txIx{ix},
		[]uint64{5e9, 0, 0, 0, 2e9, 0, 0, 0}, []uint64{5e9 - 5000, 0, 0, 0, 2e9 - 2_000_000, 0, 0, 0}, // a little SOL for an account: not a move
		[]tokenBal{tok(6, "USDC", vaultKey.String(), "150000000", 6)},
		[]tokenBal{tok(6, "USDC", vaultKey.String(), "0", 6), tok(7, "JUP", vaultKey.String(), "300000000", 6)})
	f := &fake{txs: map[string]json.RawMessage{"sig1": raw}}
	r := &Reader{RPC: func() vault.Caller { return f }}
	x, err := r.Transaction(context.Background(), "sig1")
	if err != nil || x == nil {
		t.Fatal(err)
	}
	if len(x.Steps) != 1 || x.Steps[0].Name != "vault_transaction_execute" || len(x.Steps[0].Signed) != 1 || x.Steps[0].Signed[0] != member.String() {
		t.Fatalf("steps %+v", x.Steps)
	}
	ms2 := movesOf(x, vaultKey.String())
	if len(ms2) != 2 || Kind(ms2) != "swap" {
		t.Fatalf("moves %+v kind %s", ms2, Kind(ms2))
	}
	for _, m := range ms2 {
		if (m.Mint == "USDC" && m.Amount != -150) || (m.Mint == "JUP" && m.Amount != 300) {
			t.Fatalf("move %+v", m)
		}
	}
	idx := Indexer(ms, 10)
	if i, ok := idx(txAddr.String()); !ok || i != 4 {
		t.Fatalf("index of the transaction: %d %v", i, ok)
	}
	if i, ok := idx(propAddr.String()); !ok || i != 4 {
		t.Fatalf("index of the proposal: %d %v", i, ok)
	}
}

func TestHistoryWhos(t *testing.T) {
	ms, agent, alice := key(1), key(2), key(3)
	txAddr, _, _ := squads.TransactionAddress(ms, 2)
	propAddr, _, _ := squads.ProposalAddress(ms, 2)
	h := &History{Txs: []*Tx{
		{At: time.Unix(20, 0), Steps: []Step{{Name: "proposal_approve", Accounts: []string{ms.String(), alice.String(), propAddr.String()}, Signed: []string{alice.String()}}}},
		{At: time.Unix(10, 0), Steps: []Step{{Name: "vault_transaction_create", Accounts: []string{ms.String(), txAddr.String(), agent.String()}, Signed: []string{agent.String()}}}},
	}}
	w := h.Whos(ms, Indexer(ms, 3))[2]
	if w == nil || w.ProposedBy != agent.String() || len(w.Approved) != 1 || w.Approved[0] != alice.String() {
		t.Fatalf("who %+v", w)
	}
	last := h.LastSigned()
	if !last[alice.String()].Equal(time.Unix(20, 0)) || !last[agent.String()].Equal(time.Unix(10, 0)) {
		t.Fatalf("last signed %v", last)
	}
}

func TestRefused(t *testing.T) {
	for _, s := range []string{"rpc: http 429", "Too Many Requests", "read: connection reset by peer"} {
		if !refused(errors.New(s)) {
			t.Errorf("%q should be asked again", s)
		}
	}
	if refused(errors.New("rpc getAccountInfo: http 401")) || strings.Contains("", "x") {
		t.Error("a 401 is not asked again")
	}
}
