package fingerprint

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
)

const sha = "65077b794ae4c1f0aa11bb22cc33dd44ee55ff6600112233445566778899aabb"

func TestMemoFor(t *testing.T) {
	m, err := MemoFor(sha)
	if err != nil || m != "mandate note v1 "+sha || len(m) != 80 {
		t.Fatal(m, err)
	}
	if _, err := MemoFor("abc"); err == nil {
		t.Fatal("a short hash")
	}
}

func key(t *testing.T) *hotkey.Signer {
	k, err := hotkey.NewEphemeral()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestCheck(t *testing.T) {
	agent := key(t).PublicKey()
	other := key(t).PublicKey()
	memo, _ := MemoFor(sha)
	var bh wallet.Hash
	good, err := Unsigned(agent, memo, bh, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(good, agent, memo); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]wallet.Instruction{
		"a transfer beside the memo": {wallet.Memo(agent, []byte(memo)), wallet.SystemTransfer(agent, other, 1)},
		"two memos":                  {wallet.Memo(agent, []byte(memo)), wallet.Memo(agent, []byte(memo))},
		"another memo text":          {wallet.Memo(agent, []byte("mandate note v1 something else"))},
		"no memo":                    {wallet.SetComputeUnitLimit(1000)},
		"a second signer":            {wallet.Memo(agent, []byte(memo)), wallet.Memo(other, []byte(memo))},
		"two compute limits":         {wallet.SetComputeUnitLimit(1000), wallet.SetComputeUnitLimit(1000), wallet.Memo(agent, []byte(memo))},
	}
	for name, ixs := range bad {
		tx, err := wallet.Compile(agent, ixs, bh, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := Check(tx, agent, memo); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	// another fee payer
	tx, _ := wallet.Compile(other, []wallet.Instruction{wallet.Memo(agent, []byte(memo))}, bh, nil)
	if err := Check(tx, agent, memo); err == nil {
		t.Error("another fee payer: not refused")
	}
}

// fakeRPC lands every sent transaction at once and counts sends.
type fakeRPC struct {
	mu      sync.Mutex
	balance uint64
	sent    map[wallet.Signature]int
	landed  bool
	height  uint64
}

func (f *fakeRPC) GetLatestBlockhash(ctx context.Context) (wallet.Hash, uint64, error) {
	return wallet.Hash{1}, 100, nil
}
func (f *fakeRPC) GetBlockHeight(ctx context.Context) (uint64, error) { return f.height, nil }
func (f *fakeRPC) GetBalance(ctx context.Context, owner wallet.PublicKey) (uint64, error) {
	return f.balance, nil
}
func (f *fakeRPC) SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error) {
	return &wallet.SimResult{UnitsConsumed: 900}, nil
}
func (f *fakeRPC) SendTransaction(ctx context.Context, raw []byte) (wallet.Signature, error) {
	tx, err := wallet.DecodeTransaction(raw)
	if err != nil {
		return wallet.Signature{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[wallet.Signature]int{}
	}
	f.sent[tx.ID()]++
	return tx.ID(), nil
}
func (f *fakeRPC) GetSignatureStatuses(ctx context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.landed || f.sent[sigs[0]] == 0 {
		return []*wallet.SignatureStatus{nil}, nil
	}
	return []*wallet.SignatureStatus{{Slot: 42, ConfirmationStatus: wallet.Confirmed}}, nil
}
func (f *fakeRPC) GetTransaction(ctx context.Context, sig wallet.Signature) (*wallet.TxMeta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.landed || f.sent[sig] == 0 {
		return nil, nil
	}
	return &wallet.TxMeta{Slot: 42}, nil
}

func TestSendRecordsBeforeSending(t *testing.T) {
	rpc := &fakeRPC{balance: MinLamports, landed: true}
	s := &Sender{RPC: rpc, Signer: key(t), Poll: 1}
	memo, _ := MemoFor(sha)
	var recorded string
	l, err := s.Send(context.Background(), memo, func(sig string, lv uint64) error {
		if len(rpc.sent) != 0 {
			t.Error("sent before it was recorded")
		}
		recorded = sig
		return nil
	})
	if err != nil || l.Signature != recorded || l.Slot != 42 {
		t.Fatal(l, err)
	}
	// a refused record stops the send
	rpc2 := &fakeRPC{balance: MinLamports}
	s2 := &Sender{RPC: rpc2, Signer: key(t), Poll: 1}
	if _, err := s2.Send(context.Background(), memo, func(string, uint64) error { return errors.New("taken") }); err == nil || len(rpc2.sent) != 0 {
		t.Fatal("sent after a refused record", err)
	}
}

func TestRecheck(t *testing.T) {
	rpc := &fakeRPC{height: 50}
	sig := wallet.Signature{9}
	if o, _, _ := Recheck(context.Background(), rpc, sig.String(), 100); o != InFlight {
		t.Fatal(o)
	}
	rpc.height = 101
	if o, _, _ := Recheck(context.Background(), rpc, sig.String(), 100); o != Dropped {
		t.Fatal(o)
	}
	if o, _, _ := Recheck(context.Background(), rpc, sig.String(), 0); o != InFlight {
		t.Fatal("unknown last valid height is never dropped")
	}
}

func TestClusterOf(t *testing.T) {
	if c, _ := ClusterOf("5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d", "http://127.0.0.1:1"); c != Mainnet {
		t.Fatal(c)
	}
	if c, _ := ClusterOf("x", "http://127.0.0.1:18899"); c != Localnet {
		t.Fatal(c)
	}
	if _, err := ClusterOf("x", "https://rpc.example.com"); err == nil || strings.Contains(err.Error(), "example") {
		t.Fatal("an unknown remote cluster", err)
	}
}
