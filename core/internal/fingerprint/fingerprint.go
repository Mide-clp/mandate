// Package fingerprint sends a note's SHA-256 to Solana as one SPL Memo
// signed by the agent's key (PLAN-v3 M6), and nothing else in the
// transaction. Before it is signed, the transaction passes two checks: the
// platform's inspector (wallet.Inspect with MaxMemoBytes) and an outer
// check here that refuses anything but one memo instruction carrying the
// expected text (plus compute budget instructions) with the agent as the
// only signer and fee payer.
//
// Never two memos for one note: the signature and the blockhash's last
// valid height are stored on the note before the first send, so a crash
// after sending is settled from Solana (Recheck); a note is sent again only
// once Solana shows its first memo never landed and never can.
//
// Ported from Reckoner's core/internal/proof (Build, Send, Recheck, the
// genesis table and ClusterOf), the same memo code through the platform.
// Changes: the outer check, the memo text, the balance floor, the note
// store and the loop.
package fingerprint

import (
	"context"
	"encoding/binary"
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
var Genesis = map[string]string{
	"EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG": Devnet,
	"4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY": Testnet,
	"5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d": Mainnet,
}

// ClusterOf names the cluster behind an RPC from its genesis hash: a public
// cluster by its hash, else localnet when the RPC is on this machine.
// Anything else is refused.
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
	return "", fmt.Errorf("the RPC serves an unknown cluster")
}

// MaxMemoBytes caps the memo; a note's is 80 bytes.
const MaxMemoBytes = 96

// MemoPrefix starts every note's memo; the rest is the SHA-256 in hex. It
// carries no address.
const MemoPrefix = "mandate note v1 "

// MemoFor is the memo text of a note's SHA-256.
func MemoFor(sha string) (string, error) {
	if len(sha) != 64 || strings.Trim(strings.ToLower(sha), "0123456789abcdef") != "" {
		return "", fmt.Errorf("a note's SHA-256 is 64 hex characters")
	}
	return MemoPrefix + strings.ToLower(sha), nil
}

// MinLamports is the agent's balance below which nothing is sent (0.005 SOL).
const MinLamports = 5_000_000

// ComputeUnits is the compute limit set on every memo transaction; a memo
// of 80 bytes with one signer uses well under it.
const ComputeUnits = 100_000

// RPC is what sending and reading a memo needs (wallet.Client has it).
type RPC interface {
	GetLatestBlockhash(ctx context.Context) (wallet.Hash, uint64, error)
	GetBlockHeight(ctx context.Context) (uint64, error)
	GetBalance(ctx context.Context, owner wallet.PublicKey) (uint64, error)
	SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error)
	SendTransaction(ctx context.Context, tx []byte) (wallet.Signature, error)
	GetSignatureStatuses(ctx context.Context, sigs []wallet.Signature) ([]*wallet.SignatureStatus, error)
	GetTransaction(ctx context.Context, sig wallet.Signature) (*wallet.TxMeta, error)
}

// Refusal is the outer check's refusal.
type Refusal struct{ Detail string }

func (r *Refusal) Error() string { return "fingerprint: refused: " + r.Detail }

func refuse(f string, a ...any) error { return &Refusal{Detail: fmt.Sprintf(f, a...)} }

// Check is the outer check: the transaction holds exactly one SPL Memo
// whose text is memo and whose only account is the agent as signer, plus
// at most one compute unit limit and one compute unit price; the agent is
// the fee payer and the only signer; no lookup table. Then the platform's
// inspector, with memos allowed up to MaxMemoBytes.
func Check(tx *wallet.Transaction, agent wallet.PublicKey, memo string) error {
	m := &tx.Message
	if len(m.AccountKeys) == 0 || m.FeePayer() != agent {
		return refuse("the fee payer is not the agent's key")
	}
	if m.Header.NumRequiredSignatures != 1 {
		return refuse("%d signers; the agent's key must be the only one", m.Header.NumRequiredSignatures)
	}
	if len(m.Lookups) > 0 {
		return refuse("the transaction uses a lookup table")
	}
	ixs, err := m.Decompile(nil)
	if err != nil {
		return refuse("the transaction cannot be read: %v", err)
	}
	memos, limits, prices := 0, 0, 0
	for i, ix := range ixs {
		switch ix.ProgramID {
		case wallet.MemoProgram:
			memos++
			if string(ix.Data) != memo {
				return refuse("instruction %d: the memo is not the note's", i)
			}
			if len(ix.Accounts) != 1 || ix.Accounts[0].PubKey != agent || !ix.Accounts[0].IsSigner {
				return refuse("instruction %d: the memo's only account must be the agent's key, signing", i)
			}
		case wallet.ComputeBudgetProgram:
			if len(ix.Data) == 0 || len(ix.Accounts) != 0 {
				return refuse("instruction %d: a compute budget instruction that is not a limit or a price", i)
			}
			switch {
			case ix.Data[0] == 2 && len(ix.Data) == 5:
				limits++
				if binary.LittleEndian.Uint32(ix.Data[1:]) > 200_000 {
					return refuse("instruction %d: a compute limit over 200,000", i)
				}
			case ix.Data[0] == 3 && len(ix.Data) == 9:
				prices++
			default:
				return refuse("instruction %d: a compute budget instruction that is not a limit or a price", i)
			}
		default:
			return refuse("instruction %d: program %s is not the memo program", i, ix.ProgramID)
		}
	}
	if memos != 1 || limits > 1 || prices > 1 {
		return refuse("%d memos, %d compute limits and %d compute prices; one memo is allowed", memos, limits, prices)
	}
	return wallet.Inspect(tx, nil, wallet.Policy{Wallet: agent, MaxMemoBytes: MaxMemoBytes, MaxComputeUnitPrice: 1_000_000})
}

// Sender builds, checks, signs and sends one memo.
type Sender struct {
	RPC    RPC
	Signer wallet.TxSigner
	Poll   time.Duration // between status checks; 2 s when zero
	// MicroLamports is the compute unit price (0: none is set).
	MicroLamports uint64
}

// Instructions are the memo transaction's instructions for an agent.
func Instructions(agent wallet.PublicKey, memo string, microLamports uint64) []wallet.Instruction {
	ixs := []wallet.Instruction{wallet.SetComputeUnitLimit(ComputeUnits)}
	if microLamports > 0 {
		ixs = append(ixs, wallet.SetComputeUnitPrice(microLamports))
	}
	return append(ixs, wallet.Memo(agent, []byte(memo)))
}

// Unsigned builds the memo transaction for agent and runs the checks,
// without signing (the mainnet dry run simulates it so).
func Unsigned(agent wallet.PublicKey, memo string, bh wallet.Hash, microLamports uint64) (*wallet.Transaction, error) {
	if len(memo) == 0 || len(memo) > MaxMemoBytes {
		return nil, fmt.Errorf("a memo of %d bytes; it must be 1 to %d", len(memo), MaxMemoBytes)
	}
	tx, err := wallet.Compile(agent, Instructions(agent, memo, microLamports), bh, nil)
	if err != nil {
		return nil, err
	}
	if err := Check(tx, agent, memo); err != nil {
		return nil, err
	}
	return tx, nil
}

// Build makes the signed, checked memo transaction and its last valid height.
func (s *Sender) Build(ctx context.Context, memo string) (*wallet.Transaction, uint64, error) {
	bh, last, err := s.RPC.GetLatestBlockhash(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("blockhash: %w", err)
	}
	me := s.Signer.PublicKey()
	tx, err := Unsigned(me, memo, bh, s.MicroLamports)
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.Signer.SignTransaction(tx); err != nil {
		return nil, 0, err
	}
	if err := wallet.Verify(tx); err != nil {
		return nil, 0, err
	}
	// the signed bytes once more: nothing changed after the check
	again, err := wallet.DecodeTransaction(tx.Serialize())
	if err != nil {
		return nil, 0, err
	}
	if err := Check(again, me, memo); err != nil {
		return nil, 0, err
	}
	return tx, last, nil
}

// Landed is a memo that reached the cluster.
type Landed struct {
	Signature string
	Slot      uint64
	BlockTime *time.Time
}

// ErrExpired is returned when the blockhash expired before the memo landed.
var ErrExpired = errors.New("the memo did not land before its blockhash expired")

// Send simulates, records (via sent, before the first send), sends and
// waits for the memo to be confirmed, sending the same bytes again while it
// waits. A sent error stops it before anything is sent.
func (s *Sender) Send(ctx context.Context, memo string, sent func(sig string, lastValid uint64) error) (*Landed, error) {
	tx, last, err := s.Build(ctx, memo)
	if err != nil {
		return nil, err
	}
	raw := tx.Serialize()
	sim, err := s.RPC.SimulateTransaction(ctx, raw, wallet.SimOptions{SigVerify: true, Commitment: wallet.Confirmed})
	if err != nil {
		return nil, fmt.Errorf("simulate: %w", err)
	}
	if !sim.OK() {
		return nil, fmt.Errorf("the simulation failed: %s %s", string(sim.Err), strings.Join(sim.Logs, " | "))
	}
	sig := tx.ID()
	if sent != nil {
		if err := sent(sig.String(), last); err != nil {
			return nil, err
		}
	}
	poll := s.Poll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	for i := 0; ; i++ {
		if i%5 == 0 {
			if _, err := s.RPC.SendTransaction(ctx, raw); err != nil && i == 0 {
				return nil, fmt.Errorf("send: %w", err)
			}
		}
		st, err := s.RPC.GetSignatureStatuses(ctx, []wallet.Signature{sig})
		if err == nil && len(st) == 1 && st[0] != nil {
			if st[0].Failed() {
				return nil, fmt.Errorf("the memo landed with an error: %s", string(st[0].Err))
			}
			if st[0].Landed() {
				l := &Landed{Signature: sig.String(), Slot: st[0].Slot}
				if m, err := s.RPC.GetTransaction(ctx, sig); err == nil && m != nil {
					l.BlockTime = m.BlockTime
				}
				return l, nil
			}
		}
		if h, err := s.RPC.GetBlockHeight(ctx); err == nil && h > last {
			return nil, ErrExpired
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(poll):
		}
	}
}

// Outcome is what Recheck found for a memo sent earlier.
type Outcome int

const (
	InFlight      Outcome = iota // not found yet, and its blockhash is still valid
	OnChain                      // on the cluster, without error
	Dropped                      // not found and its blockhash expired: it never landed
	FailedOnChain                // landed with an error
)

// Recheck settles a memo sent earlier from its signature and the last
// valid height of its blockhash (0 when unknown, never taken as dropped).
func Recheck(ctx context.Context, rpc RPC, signature string, lastValid uint64) (Outcome, *Landed, error) {
	sig, err := wallet.ParseSignature(signature)
	if err != nil {
		return InFlight, nil, err
	}
	look := func() (Outcome, *Landed, bool, error) {
		m, err := rpc.GetTransaction(ctx, sig)
		if err != nil {
			return InFlight, nil, false, err
		}
		if m == nil {
			return InFlight, nil, false, nil
		}
		if len(m.Err) > 0 && string(m.Err) != "null" {
			return FailedOnChain, nil, true, nil
		}
		return OnChain, &Landed{Signature: signature, Slot: m.Slot, BlockTime: m.BlockTime}, true, nil
	}
	if o, l, found, err := look(); err != nil || found {
		return o, l, err
	}
	if lastValid == 0 {
		return InFlight, nil, nil
	}
	h, err := rpc.GetBlockHeight(ctx)
	if err != nil {
		return InFlight, nil, err
	}
	if h <= lastValid {
		return InFlight, nil, nil
	}
	// one more look: a transaction can land in the last valid block
	if o, l, found, err := look(); err != nil || found {
		return o, l, err
	}
	return Dropped, nil, nil
}
