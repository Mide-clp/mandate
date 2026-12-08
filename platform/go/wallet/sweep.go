package wallet

import (
	"errors"
	"fmt"
)

// SweepPlan is what the sweep moves to the fixed address.
// It moves all tokens, then all lamports except the fee of the last transaction.
// Tokens go first, in their own transaction.
// Thus the SOL sweep uses the balance after the token sweep.
type SweepPlan struct {
	Tokens []Instruction // a create, transfer and close for each held account; a close for each empty account
	SOL    uint64        // lamports that the final transfer moves, from the planned balance
}

// PlanTokenSweep builds the token part.
// For each held token account, it makes the associated account of the sweep address.
// The wallet pays for that account.
// It moves the full balance with TransferChecked.
// It closes the empty account, and the rent goes back to the wallet.
// The SOL sweep then moves that rent.
func PlanTokenSweep(wallet, to PublicKey, tokens []TokenAccount) ([]Instruction, error) {
	if to == wallet || to.IsZero() {
		return nil, errors.New("sweep: the pinned address is the wallet itself or empty")
	}
	var out []Instruction
	for _, t := range tokens {
		if t.Raw > 0 {
			create, dest, err := CreateATAIdempotent(wallet, to, t.Mint, t.Program)
			if err != nil {
				return nil, err
			}
			out = append(out, create, TransferChecked(t.Program, t.Account, t.Mint, dest, wallet, t.Raw, uint8(t.Decimals)))
		}
		out = append(out, CloseAccount(t.Program, t.Account, wallet, wallet))
	}
	return out, nil
}

// PlanSOLSweep is the SOL part: all lamports except the fee of the transfer.
func PlanSOLSweep(wallet, to PublicKey, lamports uint64) (Instruction, uint64, error) {
	if to == wallet || to.IsZero() {
		return Instruction{}, 0, errors.New("sweep: the pinned address is the wallet itself or empty")
	}
	if lamports <= BaseFeeLamports {
		return Instruction{}, 0, fmt.Errorf("sweep: %d lamports do not cover the fee", lamports)
	}
	amt := lamports - BaseFeeLamports
	return SystemTransfer(wallet, to, amt), amt, nil
}
