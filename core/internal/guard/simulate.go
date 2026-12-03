package guard

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Simulation modes, recorded in the detail.
const (
	// SimVaultPays simulates the inner message as built: the vault is the
	// fee payer and the transfer's authority. sigVerify is off, so the
	// vault PDA needs no signature; it does need lamports for the fee.
	SimVaultPays = "inner_vault_pays"
	// SimAgentPays recompiles the same instructions with the agent key as
	// fee payer and the vault as a second, unsigned signer. Used only when
	// the vault cannot pay the simulated fee (empty of SOL). The token
	// movement simulated is the same; the fee is not the vault's.
	SimAgentPays = "inner_agent_pays"
)

// feeErrors are simulation errors that mean the fee payer could not pay,
// not that the transfer would fail.
var feeErrors = []string{"AccountNotFound", "InsufficientFundsForFee", "InvalidAccountForFee"}

// CheckSimulation simulates the inner message (check 2). It refuses a
// failed simulation and, when the RPC returns balance changes, a transfer
// that does not credit the destination with exactly the planned amount.
func CheckSimulation(ctx context.Context, sim Simulator, m *wallet.Message, t Transfer, agent wallet.PublicKey) Result {
	refuse := func(sentence string, d map[string]any) Result {
		return fail(StepSimulation, RefuseSimulationFailed, sentence, d)
	}
	if sim == nil {
		return refuse("Mandate has no connection to Solana set up, so the transaction could not be test-run.", nil)
	}
	if m == nil {
		return refuse("There is no Squads transaction to test.", nil)
	}
	mode := SimVaultPays
	msg := *m
	res, err := simulate(ctx, sim, &msg, t)
	if err == nil && !res.OK() && isFeeError(res) && !agent.IsZero() {
		ixs, derr := m.Decompile(nil)
		if derr == nil {
			var tx *wallet.Transaction
			if tx, derr = wallet.Compile(agent, ixs, m.RecentBlockhash, nil); derr == nil {
				mode, msg = SimAgentPays, tx.Message
				res, err = simulate(ctx, sim, &msg, t)
			}
		}
	}
	d := map[string]any{"mode": mode}
	if err != nil {
		d["error"] = err.Error()
		return refuse("The test run could not be done: Solana did not answer.", d)
	}
	d["units_consumed"] = res.UnitsConsumed
	d["context_slot"] = res.ContextSlot
	d["logs_tail"] = tail(res.Logs, 8)
	if !res.OK() {
		d["err"] = string(res.Err)
		return refuse("The transaction fails in a test run, so it would fail for the signers too.", d)
	}
	got, known, why := credited(res, &msg, t)
	d["balances_returned"] = known
	if known {
		d["credited"] = got
		if got != t.Amount {
			d["want_credited"] = t.Amount
			return refuse(fmt.Sprintf("In the test run %s receives %s, not the planned %s.", t.destLabel(),
				FormatAmount(got, t.decimals()), t.Words()), d)
		}
	} else {
		d["balances_note"] = why
	}
	who := "the treasury paying the fee"
	if mode == SimAgentPays {
		who = "the agent's key paying the fee in the test run, because the treasury holds no SOL"
	}
	return pass(StepSimulation, fmt.Sprintf("The transaction succeeds in a test run, with %s.", who), d)
}

func simulate(ctx context.Context, sim Simulator, m *wallet.Message, t Transfer) (*wallet.SimResult, error) {
	tx := &wallet.Transaction{Signatures: make([]wallet.Signature, m.Header.NumRequiredSignatures), Message: *m}
	opts := wallet.SimOptions{SigVerify: false, ReplaceRecentBlockhash: true, Commitment: wallet.Confirmed}
	return sim.SimulateTransaction(ctx, tx.Serialize(), opts)
}

func isFeeError(r *wallet.SimResult) bool {
	s := string(r.Err)
	for _, e := range feeErrors {
		if strings.Contains(s, e) {
			return true
		}
	}
	return false
}

// credited reads how much the destination received from the simulation's
// balance fields; known is false when the RPC did not send them.
func credited(r *wallet.SimResult, m *wallet.Message, t Transfer) (uint64, bool, string) {
	if t.Native {
		if !r.HasBalances() {
			return 0, false, "the RPC returned no lamport balances"
		}
		for i, k := range m.AccountKeys {
			if k == t.Destination && i < len(r.PreBalances) {
				return gain(r.PostBalances[i], r.PreBalances[i]), true, ""
			}
		}
		return 0, false, "the destination is not among the balances"
	}
	if len(r.PostTokenBalances) == 0 {
		return 0, false, "the RPC returned no token balances"
	}
	dst, err := t.DestAccount()
	if err != nil {
		return 0, false, err.Error()
	}
	idx := -1
	for i, k := range m.AccountKeys {
		if k == dst {
			idx = i
		}
	}
	if idx < 0 {
		return 0, false, "the destination account is not a static key"
	}
	amount := func(list []wallet.TokenBalance) uint64 {
		for _, b := range list {
			if b.AccountIndex == idx && b.Mint == t.Mint.String() {
				v, _ := strconv.ParseUint(b.Amount, 10, 64)
				return v
			}
		}
		return 0 // absent before: the account was created in the transaction
	}
	return gain(amount(r.PostTokenBalances), amount(r.PreTokenBalances)), true, ""
}

// gain is post minus pre, or 0 when the balance fell.
func gain(post, pre uint64) uint64 {
	if post < pre {
		return 0
	}
	return post - pre
}

func tail(s []string, n int) []string {
	if len(s) <= n {
		return append([]string{}, s...)
	}
	return append([]string{}, s[len(s)-n:]...)
}
