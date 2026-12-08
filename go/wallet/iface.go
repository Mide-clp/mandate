// Package wallet is the live execution runtime of the platform for Solana.
// It has these parts:
//   - the signer, which is the only holder of a hot wallet key;
//   - the transaction inspector, which runs before each signature;
//   - the transaction codec;
//   - the RPC client;
//   - the wallet readers.
//
// Only an executor binary links the signer.
// A key check in each app makes sure that no other binary includes the signer.
// The signer type has no exported field and prints as its address.
// Thus a log line, an error or a panic dump cannot show the key.
//
// This file holds the shared types: keys, instructions, the RPC methods and the inspector policy.
package wallet

import (
	"context"
	"encoding/json"
	"time"
)

// PublicKey is a 32-byte Solana address.
type PublicKey [32]byte

// Signature is a 64-byte ed25519 signature.
// The first signature of a transaction is its id.
type Signature [64]byte

// Hash is a 32-byte blockhash.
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

// LookupTable is the key and the addresses of an address lookup table.
// Jupiter's build reply or the RPC gives them.
type LookupTable struct {
	Key       PublicKey
	Addresses []PublicKey
}

// TxSigner signs a transaction for one address.
// *Signer is the only implementation with a real key.
// Only an executor links it.
type TxSigner interface {
	PublicKey() PublicKey
	// SignTransaction puts the signature into the slot of this signer and returns it.
	// The slots are the required signers of the message.
	SignTransaction(tx *Transaction) (Signature, error)
}

// Commitment levels the executor uses.
const (
	Processed = "processed"
	Confirmed = "confirmed"
	Finalized = "finalized"
)

// SimOptions are the options of simulateTransaction.
type SimOptions struct {
	SigVerify              bool
	ReplaceRecentBlockhash bool
	Commitment             string
	// Accounts, if set, asks for the state of these accounts after the simulation (base64).
	Accounts []PublicKey
}

// SimResult is the value of simulateTransaction.
type SimResult struct {
	Err           json.RawMessage `json:"err"` // null when the simulation succeeded
	Logs          []string        `json:"logs"`
	UnitsConsumed uint64          `json:"unitsConsumed"`
	Raw           json.RawMessage `json:"-"`
	// The balance fields that an RPC returns with each simulation (Agave 2.3 and later).
	// They are the fee of the transaction, and lamports before and after for each account.
	// The account order is static keys, then loaded writable, then loaded readonly.
	// They also give token balances before and after.
	// The post state includes the fee.
	// They are nil or empty from an RPC that does not send them.
	Fee               *uint64        `json:"fee"`
	PreBalances       []uint64       `json:"preBalances"`
	PostBalances      []uint64       `json:"postBalances"`
	PreTokenBalances  []TokenBalance `json:"-"`
	PostTokenBalances []TokenBalance `json:"-"`
	LoadedWritable    []PublicKey    `json:"-"`
	LoadedReadonly    []PublicKey    `json:"-"`
	// ContextSlot is the slot of the simulated state, from the reply context.
	// It is 0 when the reply has no context.
	ContextSlot uint64 `json:"-"`
}

// HasBalances reports if the simulation has its balance changes.
func (r *SimResult) HasBalances() bool {
	return r != nil && r.Fee != nil && len(r.PreBalances) > 0 && len(r.PreBalances) == len(r.PostBalances)
}

// OK reports if the simulation succeeded.
func (r *SimResult) OK() bool { return r != nil && (len(r.Err) == 0 || string(r.Err) == "null") }

// SignatureStatus is one getSignatureStatuses entry. nil means "not found".
type SignatureStatus struct {
	Slot               uint64          `json:"slot"`
	Confirmations      *uint64         `json:"confirmations"`
	Err                json.RawMessage `json:"err"`
	ConfirmationStatus string          `json:"confirmationStatus"`
}

// Landed reports if the status is confirmed or higher.
func (s *SignatureStatus) Landed() bool {
	return s != nil && (s.ConfirmationStatus == Confirmed || s.ConfirmationStatus == Finalized)
}

// Failed reports if the transaction landed with an error.
func (s *SignatureStatus) Failed() bool {
	return s != nil && len(s.Err) > 0 && string(s.Err) != "null"
}

// TokenBalance is one pre or post token balance in the meta of a transaction.
type TokenBalance struct {
	AccountIndex int    `json:"accountIndex"`
	Mint         string `json:"mint"`
	Owner        string `json:"owner"`
	ProgramID    string `json:"programId"`
	Amount       string `json:"amount"` // raw units
	Decimals     int    `json:"decimals"`
}

// TxMeta is the data that getTransaction gives about a landed transaction.
// The executor records a live fill from this data.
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
	// Message is the decoded message: its static keys, header and top-level instructions.
	// It is nil when the reply has no transaction.
	Message *Message
	// Inner are the inner (CPI) instructions, in the order of the meta.
	// Their indexes point into AccountKeys.
	Inner []InnerInstruction
}

// InnerInstruction is one inner instruction of a landed transaction.
// It holds its top-level instruction, its program, its accounts and its data.
// The program and accounts are indexes into TxMeta.AccountKeys.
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

// Failed reports if the transaction landed with an error.
func (m *TxMeta) Failed() bool { return m != nil && len(m.Err) > 0 && string(m.Err) != "null" }

// TokenAccount is one token account of a wallet.
type TokenAccount struct {
	Account  PublicKey
	Mint     PublicKey
	Program  PublicKey // SPL Token or Token-2022
	Raw      uint64
	Decimals int
}

// RPC holds the JSON-RPC methods that the live venue, the readers and the sweep use.
// *Client (rpc.go) calls the Helius RPC through the egress proxy.
// The tests serve the same methods.
type RPC interface {
	GetBalance(ctx context.Context, owner PublicKey) (uint64, error)
	GetTokenAccountsByOwner(ctx context.Context, owner PublicKey) ([]TokenAccount, error)
	GetMinimumBalanceForRentExemption(ctx context.Context, size int) (uint64, error)
	GetLatestBlockhash(ctx context.Context) (Hash, uint64, error) // the blockhash and its last valid block height
	GetBlockHeight(ctx context.Context) (uint64, error)
	SimulateTransaction(ctx context.Context, tx []byte, o SimOptions) (*SimResult, error)
	// SendTransaction sends with skipPreflight true and maxRetries 0.
	// The simulation is the preflight.
	// The executor sends the same bytes again itself.
	SendTransaction(ctx context.Context, tx []byte) (Signature, error)
	GetSignatureStatuses(ctx context.Context, sigs []Signature) ([]*SignatureStatus, error)
	// GetTransaction returns nil, nil when it cannot find the transaction.
	GetTransaction(ctx context.Context, sig Signature) (*TxMeta, error)
	// GetPriorityFeeEstimate is the Helius estimate for the accounts at the level.
	// The unit is microlamports per compute unit.
	// The levels are Low, Medium, High and VeryHigh.
	GetPriorityFeeEstimate(ctx context.Context, accounts []PublicKey, level string) (uint64, error)
	GetAddressLookupTable(ctx context.Context, key PublicKey) ([]PublicKey, error)
}

// Policy sets what the inspector allows.
type Policy struct {
	// Wallet is the desk wallet. It is the fee payer and the only signer.
	Wallet PublicKey
	// Jupiter is the fixed Jupiter aggregator program (JupiterV6).
	Jupiter PublicKey
	// SweepTo is the fixed sweep address. nil refuses all sweeps.
	SweepTo *PublicKey
	// AllowSweep allows a System transfer of SOL to SweepTo.
	// It also allows a token transfer to the associated token account of SweepTo.
	// Only the sweep command sets it.
	AllowSweep bool
	// MaxComputeUnitPrice is the limit of SetComputeUnitPrice, in microlamports per CU.
	// 0 means no limit.
	MaxComputeUnitPrice uint64
	// TipAccounts are the fixed tip accounts of the protected sender.
	// The inspector allows one System transfer of MaxTipLamports or less to one of them.
	// An empty list refuses all tips.
	TipAccounts    []PublicKey
	MaxTipLamports uint64
	// MaxMemoBytes allows one SPL Memo instruction of this many bytes or fewer.
	// Only the signers of the transaction can sign the memo.
	// 0 refuses all memos.
	MaxMemoBytes int
	// Squads lets the wallet send proposals to the vault of one Squads v4 multisig.
	// The allowed instructions are vault_transaction_create and proposal_create.
	// With AllowApprove, proposal_approve is also allowed.
	// nil refuses the Squads program.
	Squads *SquadsPolicy
}

// SquadsPolicy names the Squads v4 multisig and vault for the proposals of the wallet.
type SquadsPolicy struct {
	// Multisig is the multisig account.
	Multisig PublicKey
	// VaultIndex selects the vault PDA (seeds "multisig", multisig, "vault", vault index).
	// A vault transaction must be for this vault.
	VaultIndex uint8
	// AllowApprove lets the wallet, as a member, approve a proposal.
	AllowApprove bool
}
