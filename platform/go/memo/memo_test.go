package memo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
)

// cluster is a fake RPC that keeps what was sent.
type cluster struct {
	sent      map[wallet.Signature]*wallet.Transaction
	sends     int
	landAfter int // status checks before the memo lands
	checks    int
	height    uint64
	simErr    string
}

func newCluster() *cluster { return &cluster{sent: map[wallet.Signature]*wallet.Transaction{}} }

func (c *cluster) GetLatestBlockhash(context.Context) (wallet.Hash, uint64, error) {
	return wallet.Hash{1, 2, 3}, 100, nil
}
func (c *cluster) GetBlockHeight(context.Context) (uint64, error) { return c.height, nil }
func (c *cluster) SimulateTransaction(_ context.Context, raw []byte, o wallet.SimOptions) (*wallet.SimResult, error) {
	if !o.SigVerify {
		return &wallet.SimResult{Err: json.RawMessage(`"no sig verify"`)}, nil
	}
	tx, err := wallet.DecodeTransaction(raw)
	if err != nil || wallet.Verify(tx) != nil {
		return &wallet.SimResult{Err: json.RawMessage(`"bad"`)}, nil
	}
	if c.simErr != "" {
		return &wallet.SimResult{Err: json.RawMessage(c.simErr)}, nil
	}
	return &wallet.SimResult{Err: json.RawMessage("null")}, nil
}
func (c *cluster) SendTransaction(_ context.Context, raw []byte) (wallet.Signature, error) {
	tx, err := wallet.DecodeTransaction(raw)
	if err != nil {
		return wallet.Signature{}, err
	}
	c.sends++
	c.sent[tx.ID()] = tx
	return tx.ID(), nil
}
func (c *cluster) GetSignatureStatuses(_ context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error) {
	c.checks++
	if _, ok := c.sent[sigs[0]]; !ok || c.checks <= c.landAfter {
		return []*wallet.SignatureStatus{nil}, nil
	}
	return []*wallet.SignatureStatus{{Slot: 4242, ConfirmationStatus: wallet.Confirmed, Err: json.RawMessage("null")}}, nil
}
func (c *cluster) GetTransaction(_ context.Context, sig wallet.Signature) (*wallet.TxMeta, error) {
	tx, ok := c.sent[sig]
	if !ok {
		return nil, nil
	}
	bt := time.Date(2026, 12, 7, 0, 31, 0, 0, time.UTC)
	return &wallet.TxMeta{Slot: 4242, BlockTime: &bt, Message: &tx.Message, Err: json.RawMessage("null")}, nil
}

const memo = "half-life:v1:3:0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"

func TestSendAndReadBack(t *testing.T) {
	key, err := hotkey.NewEphemeral()
	if err != nil {
		t.Fatal(err)
	}
	c := newCluster()
	c.landAfter = 6 // lands on the seventh check, after one resend
	p := &Publisher{RPC: c, Signer: key, Poll: time.Millisecond}
	var early string
	l, err := p.Send(context.Background(), memo, func(s string, _ uint64) { early = s })
	if err != nil {
		t.Fatal(err)
	}
	if l.Signature != early || l.Slot != 4242 || l.BlockTime == nil {
		t.Errorf("landed = %+v, early = %s", l, early)
	}
	if c.sends != 2 || len(c.sent) != 1 {
		t.Errorf("sends = %d of %d distinct transactions; want the same bytes twice", c.sends, len(c.sent))
	}
	for _, tx := range c.sent {
		ixs, _ := tx.Message.Decompile(nil)
		if len(ixs) != 1 || ixs[0].ProgramID != wallet.MemoProgram {
			t.Errorf("the transaction holds %d instructions; want one memo", len(ixs))
		}
	}
	r, err := ReadMemo(context.Background(), c, l.Signature)
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(r, memo, key.PublicKey().String()); err != nil {
		t.Error(err)
	}
	if err := Check(r, memo+"x", ""); err == nil {
		t.Error("a different memo must not check")
	}
	if err := Check(r, memo, wallet.MemoProgram.String()); err == nil {
		t.Error("a different publisher must not check")
	}
}

func TestRefusals(t *testing.T) {
	key, _ := hotkey.NewEphemeral()
	c := newCluster()
	p := &Publisher{RPC: c, Signer: key, Poll: time.Millisecond}
	if _, err := p.Send(context.Background(), strings.Repeat("x", MaxMemoBytes+1), nil); err == nil {
		t.Error("an oversize memo must be refused")
	}
	c.simErr = `{"InstructionError":[0,"InvalidInstructionData"]}`
	if _, err := p.Send(context.Background(), memo, nil); err == nil || c.sends != 0 {
		t.Errorf("a failed simulation must stop before sending: %v, %d sends", err, c.sends)
	}
	c.simErr, c.landAfter, c.height = "", 1<<30, 101
	if _, err := p.Send(context.Background(), memo, nil); err != ErrExpired {
		t.Errorf("err = %v, want expired", err)
	}
}

// TestRecheck settles a memo sent earlier (review finding 6): on chain,
// still in flight while its blockhash is valid, dropped after it expired,
// and never dropped when the last valid height is unknown.
func TestRecheck(t *testing.T) {
	ctx := context.Background()
	key, _ := hotkey.NewEphemeral()
	c := newCluster()
	p := &Publisher{RPC: c, Signer: key, Poll: time.Millisecond}
	l, err := p.Send(ctx, memo, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out, got, err := Recheck(ctx, c, l.Signature, 100); err != nil || out != OnChain || got.Slot != 4242 {
		t.Errorf("landed memo: %v %+v %v", out, got, err)
	}
	// signed and recorded, but it never reached the cluster
	tx, last, err := p.Build(ctx, memo[:len(memo)-1]+"1")
	if err != nil {
		t.Fatal(err)
	}
	sig := tx.ID().String()
	c.height = last - 1
	if out, _, _ := Recheck(ctx, c, sig, last); out != InFlight {
		t.Errorf("before expiry: %v, want in flight", out)
	}
	c.height = last + 1
	if out, _, _ := Recheck(ctx, c, sig, last); out != Dropped {
		t.Errorf("after expiry: %v, want dropped", out)
	}
	if out, _, _ := Recheck(ctx, c, sig, 0); out != InFlight {
		t.Errorf("unknown last valid height: %v, want in flight (never resent blind)", out)
	}
}
