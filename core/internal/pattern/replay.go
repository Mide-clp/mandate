// Package pattern finds the exit that would have made a wallet the most on
// its own trades ("Your pattern"), and says when a coin the wallet holds
// meets it, so a sale that follows it can be prepared for the wallet to
// sign. It reads the wallet's swaps from Solana and the coins' prices from
// CoinGecko's candles; it never signs, sends or sells.
package pattern

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Buy is one swap into a coin: what it cost in SOL, and how much came in.
type Buy struct {
	Mint      string
	Signature string
	At        time.Time
	SOL       float64 // what it cost, in SOL (a USDC buy at that day's SOL price)
	Tokens    float64
	PriceUSD  float64 // paid for one whole token, in dollars
}

// Sell is one swap out of a coin.
type Sell struct {
	Mint   string
	At     time.Time
	SOL    float64 // what it brought, in SOL
	Tokens float64
}

// Candle is one stretch of a coin's price, in dollars.
type Candle struct {
	At                     time.Time // its start
	Span                   time.Duration
	Open, High, Low, Close float64
}

// Exit is one way of selling a buy.
type Exit struct {
	Key   string  `json:"key"`
	Kind  string  `json:"kind"`            // gain, stop, time, half
	Gain  float64 `json:"gain,omitempty"`  // take the profit at this rise (0.5: +50%)
	Stop  float64 `json:"stop,omitempty"`  // stop the loss at this fall (0.2: -20%)
	Hours int     `json:"hours,omitempty"` // sell after this many hours
}

// Words is the exit as a person would say it: "selling half at +50% and the
// rest at -20%".
func (e Exit) Words() string {
	switch e.Kind {
	case KindGain:
		return fmt.Sprintf("selling at +%s", pctWord(e.Gain))
	case KindStop:
		return fmt.Sprintf("selling at -%s", pctWord(e.Stop))
	case KindTime:
		return "selling " + hoursWord(e.Hours) + " after you buy"
	case KindHalf:
		return fmt.Sprintf("selling half at +%s and the rest at -%s", pctWord(e.Gain), pctWord(e.Stop))
	}
	return ""
}

// Short is the exit in a few words, for a sale's heading: "your +50% pattern".
func (e Exit) Short() string {
	switch e.Kind {
	case KindGain, KindHalf:
		return "+" + pctWord(e.Gain)
	case KindStop:
		return "-" + pctWord(e.Stop)
	case KindTime:
		return hoursWord(e.Hours)
	}
	return ""
}

func pctWord(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

func hoursWord(h int) string {
	if h == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", h)
}

// Kinds of exit.
const (
	KindGain = "gain"
	KindStop = "stop"
	KindTime = "time"
	KindHalf = "half"
)

// Exits are the exits each buy is replayed against.
var Exits = func() []Exit {
	var out []Exit
	for _, g := range []float64{0.25, 0.5, 1} {
		out = append(out, Exit{Key: fmt.Sprintf("gain%.0f", g*100), Kind: KindGain, Gain: g})
	}
	for _, s := range []float64{0.2, 0.3} {
		out = append(out, Exit{Key: fmt.Sprintf("stop%.0f", s*100), Kind: KindStop, Stop: s})
	}
	for _, h := range []int{1, 6, 24} {
		out = append(out, Exit{Key: fmt.Sprintf("time%d", h), Kind: KindTime, Hours: h})
	}
	for _, g := range []float64{0.25, 0.5, 1} {
		for _, s := range []float64{0.2, 0.3} {
			out = append(out, Exit{Key: fmt.Sprintf("half%.0f_%.0f", g*100, s*100), Kind: KindHalf, Gain: g, Stop: s})
		}
	}
	return out
}()

// ExitByKey is the exit with this key.
func ExitByKey(k string) (Exit, bool) {
	for _, e := range Exits {
		if e.Key == k {
			return e, true
		}
	}
	return Exit{}, false
}

// MinTrades is the fewest buys a pattern is found from.
const MinTrades = 10

// Outcome is what an exit would have done to one buy, as a multiple of
// what was paid, and when the last of it was sold (zero: still held now).
type Outcome struct {
	Ratio float64
	At    time.Time
	Held  bool
}

// Path is a coin's candles after a buy: hourly first, then daily.
type Path []Candle

// replayOne runs exit e over the candles after a buy at entry (dollars).
// Where a candle reaches both the profit and the stop, the stop is counted:
// the price's order inside a candle is not known.
func replayOne(e Exit, at time.Time, entry float64, path Path) (Outcome, bool) {
	if entry <= 0 || len(path) == 0 {
		return Outcome{}, false
	}
	last := path[len(path)-1]
	mark := Outcome{Ratio: last.Close / entry, At: last.At.Add(last.Span), Held: true}
	switch e.Kind {
	case KindTime:
		want := at.Add(time.Duration(e.Hours) * time.Hour)
		for _, c := range path {
			if !c.At.Add(c.Span).Before(want) {
				if c.Span > time.Hour {
					return Outcome{}, false // no hourly price this soon after the buy
				}
				return Outcome{Ratio: c.Close / entry, At: c.At.Add(c.Span)}, true
			}
		}
		return Outcome{}, false
	case KindGain:
		up := entry * (1 + e.Gain)
		for _, c := range path {
			if c.High >= up {
				return Outcome{Ratio: 1 + e.Gain, At: c.At.Add(c.Span)}, true
			}
		}
		return mark, true
	case KindStop:
		down := entry * (1 - e.Stop)
		for _, c := range path {
			if c.Low <= down {
				return Outcome{Ratio: 1 - e.Stop, At: c.At.Add(c.Span)}, true
			}
		}
		return mark, true
	case KindHalf:
		up, down := entry*(1+e.Gain), entry*(1-e.Stop)
		for i, c := range path {
			if c.Low <= down {
				return Outcome{Ratio: 1 - e.Stop, At: c.At.Add(c.Span)}, true
			}
			if c.High >= up {
				// half sold; the rest waits for the stop
				for _, d := range path[i+1:] {
					if d.Low <= down {
						return Outcome{Ratio: 0.5*(1+e.Gain) + 0.5*(1-e.Stop), At: d.At.Add(d.Span)}, true
					}
				}
				return Outcome{Ratio: 0.5*(1+e.Gain) + 0.5*mark.Ratio, At: mark.At, Held: true}, true
			}
		}
		return mark, true
	}
	return Outcome{}, false
}

// Input is everything one replay needs.
type Input struct {
	Buys  []Buy
	Sells []Sell
	// Paths are each buy's candles after it, by signature.
	Paths map[string]Path
	// SOLUSD is SOL's price in dollars at a time.
	SOLUSD func(time.Time) float64
	// PriceNow is a coin's latest price in dollars (0: unknown).
	PriceNow func(mint string) float64
	Now      time.Time
}

// Result is one exit's replay over every buy that could be replayed.
type Result struct {
	Exit   Exit    `json:"exit"`
	Trades int     `json:"trades"`
	SOL    float64 `json:"sol"`  // what the exit would have brought, in SOL
	More   float64 `json:"more"` // that against what the wallet's own selling brought, in SOL
	Beat   int     `json:"beat"` // buys where the exit did better than the wallet did
	T      float64 `json:"-"`
}

// Found is a replay of every exit.
type Found struct {
	Trades int       `json:"trades"` // buys replayed
	Buys   int       `json:"buys"`   // buys found
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Actual float64   `json:"actual_sol"` // what the wallet's own selling brought on the buys replayed (held: at today's price)
	Spent  float64   `json:"spent_sol"`
	All    []Result  `json:"all"` // best first
	Best   *Result   `json:"best,omitempty"`
	// Sure is how sure the best is: likely, possible, unsure.
	Sure string `json:"sure,omitempty"`
}

// Sure levels.
const (
	SureLikely   = "likely"
	SurePossible = "possible"
	SureUnsure   = "unsure"
)

// actual is what the wallet's own selling brought for each buy, in SOL:
// its sells matched to its buys first in, first out, and what is still held
// at today's price.
func actual(in Input) map[string]float64 {
	out := map[string]float64{}
	byMint := map[string][]Buy{}
	for _, b := range in.Buys {
		byMint[b.Mint] = append(byMint[b.Mint], b)
	}
	sells := map[string][]Sell{}
	for _, s := range in.Sells {
		sells[s.Mint] = append(sells[s.Mint], s)
	}
	for mint, bs := range byMint {
		sort.Slice(bs, func(i, j int) bool { return bs[i].At.Before(bs[j].At) })
		ss := sells[mint]
		sort.Slice(ss, func(i, j int) bool { return ss[i].At.Before(ss[j].At) })
		left := make([]float64, len(bs))
		for i, b := range bs {
			left[i] = b.Tokens
		}
		for _, s := range ss {
			if s.Tokens <= 0 {
				continue
			}
			per := s.SOL / s.Tokens
			rest := s.Tokens
			for i := range bs {
				if rest <= 0 {
					break
				}
				if left[i] <= 0 || bs[i].At.After(s.At) {
					continue
				}
				take := math.Min(left[i], rest)
				left[i] -= take
				rest -= take
				out[bs[i].Signature] += take * per
			}
		}
		now := 0.0
		if in.PriceNow != nil {
			now = in.PriceNow(mint)
		}
		sol := 0.0
		if in.SOLUSD != nil {
			sol = in.SOLUSD(in.Now)
		}
		for i, b := range bs {
			if left[i] > 0 && now > 0 && sol > 0 {
				out[b.Signature] += left[i] * now / sol
			}
		}
	}
	return out
}

// Replay runs every exit over every buy with prices after it.
func Replay(in Input) Found {
	f := Found{Buys: len(in.Buys)}
	act := actual(in)
	type row struct {
		buy Buy
		res []float64 // by exit, in SOL; NaN when it could not be replayed
	}
	var rows []row
	for _, b := range in.Buys {
		path := in.Paths[b.Signature]
		if len(path) == 0 || b.PriceUSD <= 0 || b.SOL <= 0 {
			continue
		}
		r := row{buy: b, res: make([]float64, len(Exits))}
		ok := true
		for i, e := range Exits {
			o, good := replayOne(e, b.At, b.PriceUSD, path)
			if !good {
				ok = false
				break
			}
			at := o.At
			if o.Held || at.After(in.Now) {
				at = in.Now
			}
			s0, s1 := in.SOLUSD(b.At), in.SOLUSD(at)
			if s0 <= 0 || s1 <= 0 {
				ok = false
				break
			}
			r.res[i] = b.SOL * o.Ratio * s0 / s1
		}
		if ok {
			rows = append(rows, r)
		}
	}
	f.Trades = len(rows)
	if len(rows) == 0 {
		return f
	}
	f.From, f.To = rows[0].buy.At, rows[0].buy.At
	for _, r := range rows {
		if r.buy.At.Before(f.From) {
			f.From = r.buy.At
		}
		if r.buy.At.After(f.To) {
			f.To = r.buy.At
		}
		f.Spent += r.buy.SOL
		f.Actual += act[r.buy.Signature]
	}
	for i, e := range Exits {
		res := Result{Exit: e, Trades: len(rows)}
		var ds []float64
		for _, r := range rows {
			d := r.res[i] - act[r.buy.Signature]
			res.SOL += r.res[i]
			res.More += d
			if d > 0 {
				res.Beat++
			}
			ds = append(ds, d)
		}
		res.T = tStat(ds)
		f.All = append(f.All, res)
	}
	sort.SliceStable(f.All, func(i, j int) bool { return f.All[i].More > f.All[j].More })
	if f.Trades >= MinTrades && f.All[0].More > 0 {
		b := f.All[0]
		f.Best = &b
		f.Sure = sureOf(b)
	}
	return f
}

// tStat is the mean over its standard error.
func tStat(ds []float64) float64 {
	n := float64(len(ds))
	if n < 2 {
		return 0
	}
	var m float64
	for _, d := range ds {
		m += d
	}
	m /= n
	var v float64
	for _, d := range ds {
		v += (d - m) * (d - m)
	}
	v /= n - 1
	if v <= 0 {
		if m > 0 {
			return math.Inf(1)
		}
		return 0
	}
	return m / math.Sqrt(v/n)
}

// sureOf says how sure the best exit is: likely when it did better on most
// buys and the gain is well above the spread between trades; possible when
// it is above it; else unsure.
func sureOf(r Result) string {
	share := float64(r.Beat) / float64(r.Trades)
	switch {
	case r.Trades >= 20 && r.T >= 2 && share >= 0.5:
		return SureLikely
	case r.T >= 1:
		return SurePossible
	}
	return SureUnsure
}

// SureWords is a sure level in plain words.
func SureWords(s string) string {
	switch s {
	case SureLikely:
		return "likely"
	case SurePossible:
		return "possible, not certain"
	case SureUnsure:
		return "unsure: a few big trades decide it"
	}
	return ""
}

// Sentence is the pattern in one sentence: "Selling half at +50% and the
// rest at -20% would have made you 12.4 SOL more over 41 trades (likely)."
func (f Found) Sentence() string {
	if f.Best == nil {
		return ""
	}
	w := f.Best.Exit.Words()
	return fmt.Sprintf("%s would have made you %s more over %d trades (%s).", strings.ToUpper(w[:1])+w[1:], SOLWords(f.Best.More), f.Trades, SureWords(f.Sure))
}

// SOLWords is an amount of SOL: "12.4 SOL", "0.38 SOL".
func SOLWords(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 100:
		return fmt.Sprintf("%.0f SOL", v)
	case a >= 10:
		return fmt.Sprintf("%.1f SOL", v)
	case a >= 0.01:
		return fmt.Sprintf("%.2f SOL", v)
	}
	return fmt.Sprintf("%.4f SOL", v)
}
