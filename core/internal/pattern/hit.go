package pattern

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Lot is the part of one buy still held: sells are taken from the oldest
// buy first.
type Lot struct {
	Tokens   float64   `json:"tokens"`   // still held
	Bought   float64   `json:"bought"`   // bought in that buy
	PriceUSD float64   `json:"price_usd"`
	At       time.Time `json:"at"`
}

// OpenLots is what is left of each of mint's buys after its sells.
func OpenLots(buys []Buy, sells []Sell, mint string) []Lot {
	var lots []Lot
	for _, b := range buys {
		if b.Mint == mint && b.Tokens > 0 {
			lots = append(lots, Lot{Tokens: b.Tokens, Bought: b.Tokens, PriceUSD: b.PriceUSD, At: b.At})
		}
	}
	sort.Slice(lots, func(i, j int) bool { return lots[i].At.Before(lots[j].At) })
	var ss []Sell
	for _, s := range sells {
		if s.Mint == mint {
			ss = append(ss, s)
		}
	}
	sort.Slice(ss, func(i, j int) bool { return ss[i].At.Before(ss[j].At) })
	for _, s := range ss {
		rest := s.Tokens
		for i := range lots {
			if rest <= 0 {
				break
			}
			if lots[i].Tokens <= 0 || lots[i].At.After(s.At) {
				continue
			}
			take := math.Min(lots[i].Tokens, rest)
			lots[i].Tokens -= take
			rest -= take
		}
	}
	out := lots[:0]
	for _, l := range lots {
		if l.Tokens > l.Bought*1e-6 {
			out = append(out, l)
		}
	}
	return out
}

// Hit is a held coin that meets the wallet's pattern: the sale it calls for.
type Hit struct {
	Mint     string    `json:"mint"`
	Symbol   string    `json:"symbol"`
	Share    float64   `json:"share"`  // of what is held, 0 to 1
	Reason   string    `json:"reason"` // gain, stop, time, condition
	Heading  string    `json:"heading"`
	Line     string    `json:"line"`
	EntryUSD float64   `json:"entry_usd"` // the average price paid for what is still held
	PriceUSD float64   `json:"price_usd"` // the price checked
	Since    time.Time `json:"since"`     // the first buy still held
	// Up and Down are the prices that call for the sale (0: none).
	Up, Down float64 `json:"-"`
}

// Reasons for a hit.
const (
	ReasonGain      = "gain"
	ReasonStop      = "stop"
	ReasonTime      = "time"
	ReasonCondition = "condition"
)

// Check says whether lots meet exit e at price, now, or a broken condition
// on the coin calls for the pattern's sale.
func Check(e Exit, sym string, lots []Lot, price float64, now time.Time, broken bool) (Hit, bool) {
	var held, bought, paid float64
	var since time.Time
	for _, l := range lots {
		held += l.Tokens
		bought += l.Bought
		paid += l.Tokens * l.PriceUSD
		if since.IsZero() || l.At.Before(since) {
			since = l.At
		}
	}
	if held <= 0 || paid <= 0 {
		return Hit{}, false
	}
	h := Hit{Symbol: sym, EntryUSD: paid / held, PriceUSD: price, Since: since}
	// a half pattern that has sold about half already waits only for its stop
	halfDone := e.Kind == KindHalf && held <= bought*0.6
	rise := func() string { return fmt.Sprintf("%s is %s above what you paid", sym, pctWord(price/h.EntryUSD-1)) }
	fall := func() string { return fmt.Sprintf("%s is %s below what you paid", sym, pctWord(1-price/h.EntryUSD)) }
	switch {
	case price > 0 && (e.Kind == KindStop || e.Kind == KindHalf) && price <= h.EntryUSD*(1-e.Stop):
		h.Reason, h.Share, h.Down = ReasonStop, 1, h.EntryUSD*(1-e.Stop)
		what := "all your " + sym
		if halfDone {
			what = "the rest of your " + sym
		}
		h.Heading = fmt.Sprintf("Sell %s now: your -%s pattern", what, pctWord(e.Stop))
		h.Line = fall() + "."
	case price > 0 && (e.Kind == KindGain || (e.Kind == KindHalf && !halfDone)) && price >= h.EntryUSD*(1+e.Gain):
		h.Reason, h.Share, h.Up = ReasonGain, 1, h.EntryUSD*(1+e.Gain)
		h.Heading = fmt.Sprintf("Sell all your %s now: your +%s pattern", sym, pctWord(e.Gain))
		if e.Kind == KindHalf {
			h.Share = 0.5
			h.Heading = fmt.Sprintf("Sell 50%% of %s now: your +%s pattern", sym, pctWord(e.Gain))
		}
		h.Line = rise() + "."
	case e.Kind == KindTime && now.Sub(since) >= time.Duration(e.Hours)*time.Hour:
		h.Reason, h.Share = ReasonTime, 1
		h.Heading = fmt.Sprintf("Sell all your %s now: your %s pattern", sym, hoursWord(e.Hours))
		h.Line = fmt.Sprintf("You bought it more than %s ago.", hoursWord(e.Hours))
	case broken:
		h.Reason, h.Share = ReasonCondition, 1
		h.Heading = fmt.Sprintf("Sell all your %s now: a condition broke", sym)
		if e.Kind == KindHalf && !halfDone {
			h.Share = 0.5
			h.Heading = fmt.Sprintf("Sell 50%% of %s now: a condition broke", sym)
		}
		h.Line = "One of the conditions in Mandate's note on " + sym + " broke. Your pattern says sell."
	default:
		return Hit{}, false
	}
	return h, true
}

// Still says whether a fresh price still calls for hit's sale.
func (h Hit) Still(price float64) (bool, string) {
	switch {
	case h.Up > 0 && price < h.Up:
		return false, fmt.Sprintf("%s has fallen back below your +%s mark since Mandate checked, so your pattern does not sell yet.", h.Symbol, pctWord(h.Up/h.EntryUSD-1))
	case h.Down > 0 && price > h.Down:
		return false, fmt.Sprintf("%s has risen back above your stop since Mandate checked, so your pattern does not sell yet.", h.Symbol)
	}
	return true, ""
}
