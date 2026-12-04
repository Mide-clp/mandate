package checkup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/mandate/internal/vault"
)

// SpendDays is the window monthly spending is estimated over.
const SpendDays = 90

// Payment is one stablecoin payment out of the treasury: a transaction in
// which the owner's stablecoins fell and none of its other tokens rose (a
// swap out of a stablecoin is not a payment).
type Payment struct {
	Signature string
	At        time.Time
	Slot      uint64
	Mint      string  // the stablecoin that fell most
	Amount    float64 // whole tokens, all stablecoins together, counted at $1
	Body      []byte  // the transaction as Solana answered it
	Hash      string  // sha256 of Body
}

// Spend is the estimate.
type Spend struct {
	Payments []Payment
	// Read is how many transactions were read; Capped is true when the
	// cap stopped the reading before the window's start, and Days is then
	// the span the transactions read cover.
	Read     int
	Capped   bool
	Days     float64
	TotalUSD float64
	// MonthlyUSD is TotalUSD per 30 days of Days; nil with no payments.
	MonthlyUSD *float64
}

// EstimateSpend reads up to maxTx of owner's successful transactions from
// the last SpendDays days and adds up its stablecoin payments.
// progress is told how many have been read, of how many.
func EstimateSpend(ctx context.Context, c vault.Caller, owner string, stables map[string]bool, now time.Time, maxTx int, progress func(read, of int)) (Spend, error) {
	from := now.Add(-SpendDays * 24 * time.Hour)
	var sigs []sigInfo
	before := ""
	done, capped := false, false
	for !done {
		page, err := signatures(ctx, c, owner, min(1000, maxTx-len(sigs)+10), before)
		if err != nil {
			return Spend{}, err
		}
		for _, s := range page {
			if !s.at().IsZero() && s.at().Before(from) {
				done = true
				break
			}
			if s.failed() {
				continue
			}
			if len(sigs) == maxTx { // more in the window than the cap reads
				done, capped = true, true
				break
			}
			sigs = append(sigs, s)
		}
		if len(page) == 0 {
			done = true
		} else {
			before = page[len(page)-1].Signature
		}
	}
	sp := Spend{Days: SpendDays, Capped: capped}
	oldest := now
	for i, s := range sigs {
		if progress != nil {
			progress(i, len(sigs))
		}
		t, raw, err := getTransaction(ctx, c, s.Signature)
		if err != nil {
			return sp, err
		}
		sp.Read++
		if t == nil || t.Meta == nil || (len(t.Meta.Err) > 0 && string(t.Meta.Err) != "null") {
			continue
		}
		at := s.at()
		if t.BlockTime != nil {
			at = time.Unix(*t.BlockTime, 0).UTC()
		}
		if !at.IsZero() && at.Before(oldest) {
			oldest = at
		}
		if p, ok := payment(t, owner, stables); ok {
			p.Signature, p.At, p.Slot = s.Signature, at, t.Slot
			p.Body, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "result": raw})
			sum := sha256.Sum256(p.Body)
			p.Hash = hex.EncodeToString(sum[:])
			sp.Payments = append(sp.Payments, p)
			sp.TotalUSD += p.Amount
		}
	}
	if progress != nil {
		progress(len(sigs), len(sigs))
	}
	if sp.Capped {
		sp.Days = math.Max(1, now.Sub(oldest).Hours()/24)
	}
	if len(sp.Payments) > 0 {
		m := sp.TotalUSD / sp.Days * 30
		sp.MonthlyUSD = &m
	}
	sort.SliceStable(sp.Payments, func(i, j int) bool { return sp.Payments[i].At.After(sp.Payments[j].At) })
	return sp, nil
}

// payment reads owner's token balance changes in one transaction.
func payment(t *txResult, owner string, stables map[string]bool) (Payment, bool) {
	delta := map[string]float64{}
	add := func(bs []tokenBalance, sign float64) {
		for _, b := range bs {
			if b.Owner != owner {
				continue
			}
			n, err := strconv.ParseFloat(b.UITokenAmount.Amount, 64)
			if err != nil {
				continue
			}
			delta[b.Mint] += sign * n / math.Pow10(b.UITokenAmount.Decimals)
		}
	}
	add(t.Meta.PreTokenBalances, -1)
	add(t.Meta.PostTokenBalances, 1)
	stable, most, mint := 0.0, 0.0, ""
	for m, d := range delta {
		if stables[m] {
			stable += d
			if d < most {
				most, mint = d, m
			}
		} else if d > 1e-12 {
			return Payment{}, false // something came back: a swap, not a payment
		}
	}
	if stable >= -1e-9 {
		return Payment{}, false
	}
	return Payment{Mint: mint, Amount: -stable}, true
}
