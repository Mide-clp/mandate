// Package memo writes a short text to Solana as one SPL Memo, signed by an app's own key, and reads it back:
// the proof that a fingerprint (an edition's, a note's) existed at a time. The transaction holds the memo and
// nothing else; the wallet inspector checks that before it is signed and the RPC simulates it before it is sent.
//
// Publisher, Send, ReadMemo, Check and Recheck are Half-Life's proof package (F13), lifted as they were proven.
// Sender wraps them for an app: one memo per call from a keypair file, the cluster checked against the RPC's
// genesis hash, the balance checked and a daily cap counted before each send, and an explorer link back. Nothing
// here retries a send with a new transaction: the only repeat is the same signed bytes while one blockhash is
// valid, which Solana charges once.
package memo

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Clusters.
const (
	Localnet = "localnet"
	Devnet   = "devnet"
	Testnet  = "testnet"
	Mainnet  = "mainnet-beta"
)

// Genesis hashes tell the public clusters apart whatever the RPC URL says.
// A local test validator makes a new genesis on every reset.
var Genesis = map[string]string{
	"EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG": Devnet,
	"4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": Testnet,
	"5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": Mainnet,
}

// ClusterOf names the cluster behind an RPC from its genesis hash: a
// public cluster by its hash, else localnet when the RPC is on this
// machine. Anything else is refused.
func ClusterOf(genesis, rpcURL string) (string, error) {
	if c, ok := Genesis[genesis]; ok {
		return c, nil
	}
	if u, err := url.Parse(rpcURL); err == nil {
		switch u.Hostname() {
		case "127.0.0.1", "localhost", "::1":
			return Localnet, nil
		}
	}
	return "", fmt.Errorf("the RPC serves an unknown cluster (genesis %s)", genesis)
}

// MaxMemoBytes caps the memo; an edition's is about 90 bytes.
const MaxMemoBytes = 128

// RPC is what sending and reading a memo needs (wallet.Client has it).
type RPC interface {
	GetLatestBlockhash(ctx context.Context) (wallet.Hash, uint64, error)
	GetBlockHeight(ctx context.Context) (uint64, error)
	SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error)
	SendTransaction(ctx context.Context, tx []byte) (wallet.Signature, error)
	GetSignatureStatuses(ctx context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error)
	GetTransaction(ctx context.Context, sig wallet.Signature) (*wallet.TxMeta, error)
}

// Publisher sends memos.
type Publisher struct {
	RPC    RPC
	Signer wallet.TxSigner
	Poll   time.Duration // between status checks; 2 s when zero
}

// Landed is a memo that reached the cluster.
type Landed struct {
	Signature string
	Slot      uint64
	BlockTime *time.Time
}

// Build makes the signed one-memo transaction and its last valid height.
func (p *Publisher) Build(ctx context.Context, memo string) (*wallet.Transaction, uint64, error) {
	if len(memo) == 0 || len(memo) > MaxMemoBytes {
		return nil, 0, fmt.Errorf("a memo of %d bytes; it must be 1 to %d", len(memo), MaxMemoBytes)
	}
	bh, last, err := p.RPC.GetLatestBlockhash(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("blockhash: %w", err)
	}
	me := p.Signer.PublicKey()
	tx, err := wallet.Compile(me, []wallet.Instruction{wallet.Memo(me, []byte(memo))}, bh, nil)
	if err != nil {
		return nil, 0, err
	}
	if err := wallet.Inspect(tx, nil, wallet.Policy{Wallet: me, MaxMemoBytes: MaxMemoBytes}); err != nil {
		return nil, 0, err
	}
	if _, err := p.Signer.SignTransaction(tx); err != nil {
		return nil, 0, err
	}
	if err := wallet.Verify(tx); err != nil {
		return nil, 0, err
	}
	return tx, last, nil
}

// ErrExpired is returned when the blockhash expired before the memo landed.
var ErrExpired = errors.New("the memo did not land before its blockhash expired")

// Send simulates, sends and waits for the memo to be confirmed, sending
// the same bytes again while it waits. sent is called with the signature
// and the blockhash's last valid height as soon as they are known (before
// the first send), so a crash after sending leaves both on record and
// Recheck can settle the memo later.
func (p *Publisher) Send(ctx context.Context, memo string, sent func(sig string, lastValid uint64)) (*Landed, error) {
	tx, last, err := p.Build(ctx, memo)
	if err != nil {
		return nil, err
	}
	raw := tx.Serialize()
	sim, err := p.RPC.SimulateTransaction(ctx, raw, wallet.SimOptions{SigVerify: true, Commitment: wallet.Confirmed})
	if err != nil {
		return nil, fmt.Errorf("simulate: %w", err)
	}
	if !sim.OK() {
		return nil, fmt.Errorf("the simulation failed: %s %s", string(sim.Err), strings.Join(sim.Logs, " | "))
	}
	sig := tx.ID()
	if sent != nil {
		sent(sig.String(), last)
	}
	poll := p.Poll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	for i := 0; ; i++ {
		if i%5 == 0 { // send, and send again every five checks
			if _, err := p.RPC.SendTransaction(ctx, raw); err != nil && i == 0 {
				return nil, fmt.Errorf("send: %w", err)
			}
		}
		st, err := p.RPC.GetSignatureStatuses(ctx, []wallet.Signature{sig})
		if err == nil && len(st) == 1 && st[0] != nil {
			if st[0].Failed() {
				return nil, fmt.Errorf("the memo landed with an error: %s", string(st[0].Err))
			}
			if st[0].Landed() {
				l := &Landed{Signature: sig.String(), Slot: st[0].Slot}
				if m, err := p.RPC.GetTransaction(ctx, sig); err == nil && m != nil {
					l.BlockTime = m.BlockTime
				}
				return l, nil
			}
		}
		if h, err := p.RPC.GetBlockHeight(ctx); err == nil && h > last {
			return nil, ErrExpired
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(poll):
		}
	}
}

// Read is a memo as found on the cluster.
type Read struct {
	Found     bool
	Memo      string
	Signer    string
	Slot      uint64
	BlockTime *time.Time
	Failed    bool
}

// ReadMemo reads a transaction and the memo in it.
func ReadMemo(ctx context.Context, rpc RPC, signature string) (*Read, error) {
	sig, err := wallet.ParseSignature(signature)
	if err != nil {
		return nil, err
	}
	m, err := rpc.GetTransaction(ctx, sig)
	if err != nil {
		return nil, err
	}
	if m == nil || m.Message == nil {
		return &Read{}, nil
	}
	out := &Read{Found: true, Slot: m.Slot, BlockTime: m.BlockTime, Failed: m.Failed(), Signer: m.Message.FeePayer().String()}
	ixs, err := m.Message.Decompile(nil)
	if err != nil {
		return out, err
	}
	for _, ix := range ixs {
		if ix.ProgramID == wallet.MemoProgram {
			out.Memo = string(ix.Data)
			break
		}
	}
	return out, nil
}

// Check says whether r proves memo signed by publisher.
func Check(r *Read, memo, publisher string) error {
	switch {
	case r == nil || !r.Found:
		return errors.New("the transaction was not found")
	case r.Failed:
		return errors.New("the transaction failed")
	case r.Memo != memo:
		return fmt.Errorf("the memo reads %q, not %q", r.Memo, memo)
	case publisher != "" && r.Signer != publisher:
		return fmt.Errorf("signed by %s, not the publisher %s", r.Signer, publisher)
	}
	return nil
}

// Outcome is what Recheck found for a memo sent earlier.
type Outcome int

const (
	InFlight      Outcome = iota // not found yet, and its blockhash is still valid
	OnChain                      // on the cluster, without error
	Dropped                      // not found and its blockhash expired: it never landed and may be sent again
	FailedOnChain                // landed with an error: it may be sent again
)

// Recheck settles a memo sent earlier from its signature and the last
// valid height of its blockhash (0 when unknown, which is never taken as
// dropped).
func Recheck(ctx context.Context, rpc RPC, signature string, lastValid uint64) (Outcome, *Landed, error) {
	sig, err := wallet.ParseSignature(signature)
	if err != nil {
		return InFlight, nil, err
	}
	m, err := rpc.GetTransaction(ctx, sig)
	if err != nil {
		return InFlight, nil, err
	}
	if m != nil {
		if m.Failed() {
			return FailedOnChain, nil, nil
		}
		return OnChain, &Landed{Signature: signature, Slot: m.Slot, BlockTime: m.BlockTime}, nil
	}
	if lastValid == 0 {
		return InFlight, nil, nil
	}
	h, err := rpc.GetBlockHeight(ctx)
	if err != nil {
		return InFlight, nil, err
	}
	if h > lastValid {
		// one more look: a transaction can land in the last valid block
		if m, err := rpc.GetTransaction(ctx, sig); err == nil && m != nil {
			if m.Failed() {
				return FailedOnChain, nil, nil
			}
			return OnChain, &Landed{Signature: signature, Slot: m.Slot, BlockTime: m.BlockTime}, nil
		}
		return Dropped, nil, nil
	}
	return InFlight, nil, nil
}
