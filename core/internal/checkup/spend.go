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
	// Now is when the window ends (the check-up's time).
	Now time.Time
}

// Valued is the spend at today's prices.
type Valued struct {
	TotalUSD float64
	// MonthlyUSD is the typical month: the median of the 30-day windows
	// read, one-off payments left out (nil when nothing could be valued).
	MonthlyUSD *float64
	Counted    []int     // payments valued, by index
	USD        []float64 // each counted payment's value, by position in Counted
	LeftOut    []string  // mints sent that have no price today
	// OneOff marks, by position in Counted, the payments left out of the
	// typical month: larger than the whole treasury now, or more than
	// OneOffTimes the typical month of every payment read.
	OneOff []bool
	// Windows are the 30-day windows' totals without the one-offs (a
	// shorter last window scaled to 30 days), newest first.
	Windows []float64
	// Mean is true when the median was nothing (most windows quiet) and
	// the average of the windows is used instead.
	Mean bool
}

// OneOffTimes is how many typical months one payment must exceed to be a
// one-off.
const OneOffTimes = 3

// minLastWindow is the shortest last window kept (shorter: left out).
const minLastWindow = 7.0

// windows sums each counted payment not excluded into 30-day windows back
// from sp.Now; a last window shorter than 30 days is scaled to 30.
func (sp Spend) windows(at []time.Time, usd []float64, skip func(k int) bool) []float64 {
	days := sp.Days
	if days <= 0 {
		days = SpendDays
	}
	n := int(math.Ceil(days/30 - 1e-9))
	last := days - 30*float64(n-1)
	if n > 1 && last < minLastWindow {
		n, last = n-1, 30
	}
	n = max(1, n)
	out := make([]float64, n)
	for k := range usd {
		if skip != nil && skip(k) {
			continue
		}
		age := math.Max(0, sp.Now.Sub(at[k]).Hours()/24)
		if age > math.Min(days, 30*float64(n))+1e-9 {
			continue // before the windows kept
		}
		out[min(int(age/30), n-1)] += usd[k]
	}
	if last > 0 && last < 30 {
		out[n-1] *= 30 / last
	}
	return out
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64{}, xs...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func mean(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	if len(xs) == 0 {
		return 0
	}
	return t / float64(len(xs))
}

// Value prices each payment at today's prices (by mint) and works out the
// typical month. treasuryUSD is the treasury's value now (0: unknown); a
// payment larger than it, or more than OneOffTimes the typical month of
// every payment read, is a one-off and left out of the month.
func (sp Spend) Value(prices map[string]float64, treasuryUSD float64) Valued {
	var v Valued
	left := map[string]bool{}
	var at []time.Time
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
			at = append(at, p.At)
			v.TotalUSD += usd
		}
	}
	sort.Strings(v.LeftOut)
	if len(v.Counted) == 0 {
		return v
	}
	v.OneOff = make([]bool, len(v.USD))
	typical := median(sp.windows(at, v.USD, nil))
	for k, usd := range v.USD {
		v.OneOff[k] = (treasuryUSD > 0 && usd > treasuryUSD) || (typical > 0 && usd > OneOffTimes*typical)
	}
	v.Windows = sp.windows(at, v.USD, func(k int) bool { return v.OneOff[k] })
	m := median(v.Windows)
	if m == 0 {
		if m = mean(v.Windows); m > 0 {
			v.Mean = true
		}
	}
	v.MonthlyUSD = &m
	return v
}

// OneOffs are the positions in Counted of the one-off payments, largest
// first.
func (v Valued) OneOffs() []int {
	var out []int
	for k, o := range v.OneOff {
		if o {
			out = append(out, k)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return v.USD[out[i]] > v.USD[out[j]] })
	return out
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
	return EstimateSpendTeam(ctx, c, owners, nil, now, maxTx, progress)
}

// EstimateSpendTeam is EstimateSpendAll where team names every other
// address of the same treasury (a Squads' other vaults, empty or not):
// money moved to one of them is never spending.
func EstimateSpendTeam(ctx context.Context, c vault.Caller, owners, team []string, now time.Time, maxTx int, progress func(read, of int)) (Spend, error) {
	from := now.Add(-SpendDays * 24 * time.Hour)
	var sigs []sigInfo
	seen := map[string]bool{}
	capped := false
	set := map[string]bool{}
	for _, owner := range append(append([]string{}, owners...), team...) {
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
	sp := Spend{Days: SpendDays, Capped: capped, Now: now}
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
