package wallet

import (
	"context"
	"errors"
	"time"
)

// LamportsPerSOL is 1e9.
const LamportsPerSOL = 1_000_000_000

// BaseFeeLamports is the fee per signature.
const BaseFeeLamports = 5_000

// TokenAccountSize is the size of an SPL token account, for the rent-exempt minimum.
const TokenAccountSize = 165

// Snapshot is the wallet state that the readers found.
type Snapshot struct {
	Address  PublicKey
	Lamports uint64
	Tokens   []TokenAccount
	At       time.Time
}

// SOL is the balance in SOL.
func (s Snapshot) SOL() float64 { return float64(s.Lamports) / LamportsPerSOL }

// Token returns the raw balance of a mint in all accounts of the wallet, and its decimals.
// found is false when the wallet has none.
func (s Snapshot) Token(mint PublicKey) (raw uint64, decimals int, found bool) {
	for _, t := range s.Tokens {
		if t.Mint == mint {
			raw += t.Raw
			decimals, found = t.Decimals, true
		}
	}
	return raw, decimals, found
}

// ReadWallet reads the SOL balance and all token accounts.
func ReadWallet(ctx context.Context, rpc RPC, owner PublicKey, now time.Time) (Snapshot, error) {
	if rpc == nil {
		return Snapshot{}, errors.New("wallet readers: no RPC")
	}
	lam, err := rpc.GetBalance(ctx, owner)
	if err != nil {
		return Snapshot{}, err
	}
	toks, err := rpc.GetTokenAccountsByOwner(ctx, owner)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Address: owner, Lamports: lam, Tokens: toks, At: now}, nil
}

// Cap is the upper limit of the wallet.
// It is the exposure limit of the rule set plus the reserve for fees and rent.
type Cap struct {
	MaxExposureSOL float64
	ReserveSOL     float64
}

// Ceiling is cap plus reserve.
func (c Cap) Ceiling() float64 { return c.MaxExposureSOL + c.ReserveSOL }

// Over reports if a SOL balance is above the ceiling.
// Then the app refuses new buys and tells the operator to sweep the excess.
// The token value is not counted, because the rails already limit that exposure.
func (c Cap) Over(balanceSOL float64) bool { return balanceSOL > c.Ceiling()+1e-9 }
