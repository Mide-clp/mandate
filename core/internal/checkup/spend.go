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

// Payment is one transaction that took money out of the treasury and
// brought nothing back (a swap brings something back, so it is not one):
// every token the owner sent, in whole tokens (SOL under the wrapped SOL
// mint). Network fees and account rent (under 0.01 SOL) are not counted.
type Payment struct {
	Signature string
	At        time.Time
	Slot      uint64
	Out       map[string]float64
	Body      []byte // the transaction as Solana answered it
	Hash      string // sha256 of Body
}

// Spend is what left the treasury in the window.
type Spend struct {
	Payments []Payment
	// Read is how many transactions were read; Capped is true when the
	// cap stopped the reading before the window's start, and Days is then
	// the span the transactions read cover.
	Read   int
	Capped bool
	Days   float64
}

// Valued is the spend at today's prices.
type Valued struct {
	TotalUSD   float64
	MonthlyUSD *float64 // nil when nothing could be valued
	Counted    []int    // payments valued, by index
	USD        []float64
	LeftOut    []string // mints sent that have no price today
}

// Value prices each payment at today's prices (by mint) and works out the
// monthly figure: the total over Days, times 30.
func (sp Spend) Value(prices map[string]float64) Valued {
	var v Valued
	left := map[string]bool{}
	for i, p := range sp.Payments {
		usd, priced := 0.0, false
		for m, amt := range p.Out {
			if pr, ok := prices[m]; ok {
				usd += amt * pr
				priced = true
			} else if !left[m] {
				left[m] = true
				v.LeftOut = append(v.LeftOut, m)
			}
		}
		if priced && usd >= 0.01 {
			v.Counted = append(v.Counted, i)
			v.USD = append(v.USD, usd)
			v.TotalUSD += usd
		}
	}
	sort.Strings(v.LeftOut)
	if len(v.Counted) > 0 && sp.Days > 0 {
		m := v.TotalUSD / sp.Days * 30
		v.MonthlyUSD = &m
	}
	return v
}

// EstimateSpend reads up to maxTx of owner's successful transactions from
// the last SpendDays days and keeps those that took money out and brought
// nothing back. progress is told how many have been read, of how many.
func EstimateSpend(ctx context.Context, c vault.Caller, owner string, now time.Time, maxTx int, progress func(read, of int)) (Spend, error) {
	return EstimateSpendAll(ctx, c, []string{owner}, now, maxTx, progress)
}

// EstimateSpendAll is EstimateSpend over a team's vaults read as one
// treasury: a transaction counts once whichever vaults it touched, and money
// moved from one of the vaults to another is not spending (the treasury
// as a whole sent nothing). maxTx is shared by all the vaults.
func EstimateSpendAll(ctx context.Context, c vault.Caller, owners []string, now time.Time, maxTx int, progress func(read, of int)) (Spend, error) {
	from := now.Add(-SpendDays * 24 * time.Hour)
	var sigs []sigInfo
	seen := map[string]bool{}
	capped := false
	set := map[string]bool{}
	for _, owner := range owners {
		set[owner] = true
	}
	for _, owner := range owners {
		before := ""
		done := false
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
				if s.failed() || seen[s.Signature] {
					continue
				}
				if len(sigs) == maxTx { // more in the window than the cap reads
					done, capped = true, true
					break
				}
				seen[s.Signature] = true
				sigs = append(sigs, s)
			}
			if len(page) == 0 {
				done = true
			} else {
				before = page[len(page)-1].Signature
			}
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
		if out := outflow(t, set); len(out) > 0 {
			p := Payment{Signature: s.Signature, At: at, Slot: t.Slot, Out: out}
			p.Body, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "result": raw})
			sum := sha256.Sum256(p.Body)
			p.Hash = hex.EncodeToString(sum[:])
			sp.Payments = append(sp.Payments, p)
		}
	}
	if progress != nil {
		progress(len(sigs), len(sigs))
	}
	if sp.Capped {
		sp.Days = math.Max(1, now.Sub(oldest).Hours()/24)
	}
	sort.SliceStable(sp.Payments, func(i, j int) bool { return sp.Payments[i].At.After(sp.Payments[j].At) })
	return sp, nil
}

// solDust is the SOL change left out (network fees, account rent).
const solDust = 0.01

// wsol is the mint SOL is counted under.
const wsol = "So11111111111111111111111111111111111111112"

// outflow reads the owners' balance changes in one transaction, added
// together: what they sent, or nothing when they sent nothing or something
// came back.
func outflow(t *txResult, owners map[string]bool) map[string]float64 {
	delta := map[string]float64{}
	add := func(bs []tokenBalance, sign float64) {
		for _, b := range bs {
			if !owners[b.Owner] {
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
	lamports := 0.0
	for i, k := range t.keys() {
		if !owners[k] || i >= len(t.Meta.PreBalances) || i >= len(t.Meta.PostBalances) {
			continue
		}
		lamports += float64(t.Meta.PostBalances[i]) - float64(t.Meta.PreBalances[i])
		if i == 0 {
			lamports += float64(t.Meta.Fee) // the fee is not spending
		}
	}
	if sol := lamports / 1e9; math.Abs(sol) >= solDust {
		delta[wsol] += sol
	}
	out := map[string]float64{}
	for m, d := range delta {
		switch {
		case d > 1e-9:
			return nil // something came back: a swap or money in
		case d < -1e-9:
			out[m] = -d
		}
	}
	return out
}
