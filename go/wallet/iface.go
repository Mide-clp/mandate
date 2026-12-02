// Package wallet is the platform's live execution runtime for Solana (the MW
// brief 5; TECHNICAL 7.2, D32): the signer that alone holds a hot wallet
// key, the transaction inspector that runs before every signature, the
// transaction codec, the RPC client and the wallet readers. It is written
// fresh, with the research trader's solana package read as a lesson only
// (D5): nothing is copied from it and the trader is not changed.
//
// Only an executor binary links the signer (meme-executor for Meme Desk);
// meme/scripts/key-check proves every other binary's dependency list leaves
// this package's signer out. The signer's type has no exported field and
// prints as its address, so a log line, an error or a panic dump cannot
// carry the key.
//
// This file (WF) is the interface the workstreams build against: the
// shapes of keys, instructions, the RPC surface the live venue and the
// readers use, and the inspector's policy.
package wallet

import (
	"context"
	"encoding/json"
	"time"
)

// PublicKey is a 32 byte Solana address.
type PublicKey [32]byte

// Signature is a 64 byte ed25519 signature; the first one of a transaction
// is its id.
type Signature [64]byte

// Hash is a 32 byte blockhash.
type Hash [32]byte

// AccountMeta is one account of an instruction.
type AccountMeta struct {
	PubKey     PublicKey
	IsSigner   bool
	IsWritable bool
}

// Instruction is an instruction before it is compiled into a message.
type Instruction struct {
	ProgramID PublicKey
	Accounts  []AccountMeta
	Data      []byte
}

// LookupTable is an address lookup table's key and its addresses, as
// Jupiter's build reply or the RPC gives them.
type LookupTable struct {
	Key       PublicKey
	Addresses []PublicKey
}

// TxSigner signs a transaction for one address. *Signer is the only
// implementation that holds a real key; it is linked only into an
// executor.
type TxSigner interface {
	PublicKey() PublicKey
	// SignTransaction puts the signer's signature into its slot among the
	// message's required signers and returns it.
	SignTransaction(tx *Transaction) (Signature, error)
}

// Commitment levels the executor uses.
const (
	Processed = "processed"
	Confirmed = "confirmed"
	Finalized = "finalized"
)

// SimOptions are simulateTransaction's options.
type SimOptions struct {
	SigVerify              bool
	ReplaceRecentBlockhash bool
	Commitment             string
	// Accounts, when set, asks for these accounts' state after the
	// simulation (base64).
	Accounts []PublicKey
}

// SimResult is simulateTransaction's value.
type SimResult struct {
	Err           json.RawMessage `json:"err"` // null when the simulation succeeded
	Logs          []string        `json:"logs"`
	UnitsConsumed uint64          `json:"unitsConsumed"`
	Raw           json.RawMessage `json:"-"`
	// The balance fields a current RPC (Agave 2.3 and later; verified on
	// mainnet 4.4.0, 9 Nov 2026) returns with every simulation: the fee
	// the transaction would pay, lamports before and after per account
	// (static keys, then loaded writable, then loaded readonly), and token
	// balances before and after. The post state includes the fee. Nil or
	// empty from an RPC that does not send them.
	Fee               *uint64        `json:"fee"`
	PreBalances       []uint64       `json:"preBalances"`
	PostBalances      []uint64       `json:"postBalances"`
	PreTokenBalances  []TokenBalance `json:"-"`
	PostTokenBalances []TokenBalance `json:"-"`
	LoadedWritable    []PublicKey    `json:"-"`
	LoadedReadonly    []PublicKey    `json:"-"`
	// ContextSlot is the slot the RPC read the simulated state at (the
	// reply's context); 0 when it sent none.
	ContextSlot uint64 `json:"-"`
}

// HasBalances reports whether the simulation carried its balance changes.
func (r *SimResult) HasBalances() bool {
	return r != nil && r.Fee != nil && len(r.PreBalances) > 0 && len(r.PreBalances) == len(r.PostBalances)
}

// OK reports whether the simulation succeeded.
func (r *SimResult) OK() bool { return r != nil && (len(r.Err) == 0 || string(r.Err) == "null") }

// SignatureStatus is one getSignatureStatuses entry; nil means not found.
type SignatureStatus struct {
	Slot               uint64          `json:"slot"`
	Confirmations      *uint64         `json:"confirmations"`
	Err                json.RawMessage `json:"err"`
	ConfirmationStatus string          `json:"confirmationStatus"`
}

// Landed reports whether the status is at least confirmed.
func (s *SignatureStatus) Landed() bool {
	return s != nil && (s.ConfirmationStatus == Confirmed || s.ConfirmationStatus == Finalized)
}

// Failed reports whether the transaction landed with an error.
func (s *SignatureStatus) Failed() bool {
	return s != nil && len(s.Err) > 0 && string(s.Err) != "null"
}

// TokenBalance is one pre or post token balance of a transaction's meta.
type TokenBalance struct {
	AccountIndex int    `json:"accountIndex"`
	Mint         string `json:"mint"`
	Owner        string `json:"owner"`
	ProgramID    string `json:"programId"`
	Amount       string `json:"amount"` // raw units
	Decimals     int    `json:"decimals"`
}

// TxMeta is what getTransaction tells the executor about a landed
// transaction: the truth a live fill is booked from (the brief 4.3).
type TxMeta struct {
	Slot              uint64
	BlockTime         *time.Time
	Err               json.RawMessage
	Fee               uint64      // base plus priority, lamports
	AccountKeys       []PublicKey // static keys, then loaded writable, then loaded readonly
	PreBalances       []uint64
	PostBalances      []uint64
	PreTokenBalances  []TokenBalance
	PostTokenBalances []TokenBalance
	ComputeUnits      *uint64
	Logs              []string
	// Message is the decoded message (its static keys, header and top
	// level instructions); nil when the reply carried no transaction.
	Message *Message
	// Inner are the inner (CPI) instructions, in the order the meta lists
	// them, each indexing AccountKeys.
	Inner []InnerInstruction
}

// InnerInstruction is one inner instruction of a landed transaction: the
// top level instruction it ran under, its program and accounts as indexes
// into TxMeta.AccountKeys, and its data.
type InnerInstruction struct {
	Index          int
	ProgramIDIndex int
	Accounts       []int
	Data           []byte
}

// SignatureInfo is one getSignaturesForAddress entry, newest first.
type SignatureInfo struct {
	Signature          string          `json:"signature"`
	Slot               uint64          `json:"slot"`
	Err                json.RawMessage `json:"err"`
	BlockTime          *int64          `json:"blockTime"`
	ConfirmationStatus string          `json:"confirmationStatus"`
}

// Failed reports whether the transaction landed with an error.
func (m *TxMeta) Failed() bool { return m != nil && len(m.Err) > 0 && string(m.Err) != "null" }

// TokenAccount is one token account a wallet owns.
type TokenAccount struct {
	Account  PublicKey
	Mint     PublicKey
	Program  PublicKey // SPL Token or Token-2022
	Raw      uint64
	Decimals int
}

// RPC is the JSON-RPC surface the live venue, the readers and the sweep
// use. *Client (rpc.go) talks to the Helius RPC through the egress proxy;
// meme/scripts/fake-chain and the tests serve the same methods.
type RPC interface {
	GetBalance(ctx context.Context, owner PublicKey) (uint64, error)
	GetTokenAccountsByOwner(ctx context.Context, owner PublicKey) ([]TokenAccount, error)
	GetMinimumBalanceForRentExemption(ctx context.Context, size int) (uint64, error)
	GetLatestBlockhash(ctx context.Context) (Hash, uint64, error) // the blockhash and its last valid block height
	GetBlockHeight(ctx context.Context) (uint64, error)
	SimulateTransaction(ctx context.Context, tx []byte, o SimOptions) (*SimResult, error)
	// SendTransaction sends with skipPreflight true and maxRetries 0: the
	// simulation was the preflight, and the executor rebroadcasts the same
	// bytes itself (the brief 4.2 step 6).
	SendTransaction(ctx context.Context, tx []byte) (Signature, error)
	GetSignatureStatuses(ctx context.Context, sigs []Signature) ([]*SignatureStatus, error)
	// GetTransaction returns nil, nil when the transaction is not found.
	GetTransaction(ctx context.Context, sig Signature) (*TxMeta, error)
	// GetPriorityFeeEstimate is Helius's estimate in microlamports per
	// compute unit for the accounts at the level (Low, Medium, High,
	// VeryHigh).
	GetPriorityFeeEstimate(ctx context.Context, accounts []PublicKey, level string) (uint64, error)
	GetAddressLookupTable(ctx context.Context, key PublicKey) ([]PublicKey, error)
}

// Policy is what the inspector allows (the brief 5.3).
type Policy struct {
	// Wallet is the desk wallet: the fee payer and the only signer.
	Wallet PublicKey
	// Jupiter is the pinned Jupiter aggregator program (JupiterV6).
	Jupiter PublicKey
	// SweepTo is the pinned sweep address; nil refuses every sweep.
	SweepTo *PublicKey
	// AllowSweep lets a System transfer of SOL to SweepTo, and a token
	// transfer to SweepTo's associated token account, through: set only by
	// the sweep command.
	AllowSweep bool
	// MaxComputeUnitPrice caps SetComputeUnitPrice (microlamports per CU);
	// 0 is no cap.
	MaxComputeUnitPrice uint64
	// TipAccounts are the pinned tip accounts of the protected sender
	// (D39): one System transfer of at most MaxTipLamports to one of them
	// is allowed. Empty refuses every tip.
	TipAccounts    []PublicKey
	MaxTipLamports uint64
	// MaxMemoBytes lets an SPL Memo instruction of at most this many bytes
	// through, signed by nothing but the transaction's signers; 0 refuses
	// every memo.
	MaxMemoBytes int
	// Squads lets the wallet file proposals to one Squads v4 multisig's
	// vault (vault_transaction_create, proposal_create and, with
	// AllowApprove, proposal_approve); nil refuses the Squads program.
	Squads *SquadsPolicy
}

// SquadsPolicy names the one Squads v4 multisig and vault the wallet may
// file proposals for.
type SquadsPolicy struct {
	// Multisig is the multisig account.
	Multisig PublicKey
	// VaultIndex picks the vault PDA (seeds "multisig", multisig, "vault",
	// vault index); a vault transaction must be for this vault.
	VaultIndex uint8
	// AllowApprove lets the wallet, as a member, approve a proposal.
	AllowApprove bool
}
