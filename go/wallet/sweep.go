package wallet

import (
	"errors"
	"fmt"
)

// SweepPlan is what the sweep moves to the pinned address (the brief 5.6):
// every token, then every lamport but the last transaction's fee. Tokens
// go first, in their own transaction, so the SOL sweep is computed from the
// balance after them.
type SweepPlan struct {
	Tokens []Instruction // one create, transfer and close per held account; a close per empty one
	SOL    uint64        // lamports the final transfer moves, given the balance it was planned from
}

// PlanTokenSweep builds the token half: for each held token account, the
// sweep address's associated account is created (paid by the wallet), the
// whole balance moved with TransferChecked, and the emptied account closed
// back to the wallet (its rent then leaves with the SOL sweep).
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

// PlanSOLSweep is the SOL half: everything but the transfer's own fee.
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
