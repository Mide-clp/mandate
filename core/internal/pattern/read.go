package pattern

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/teamread"
)

// Money coins: what a buy pays with and a sell is paid in.
const (
	WSOL = teamread.WSOL
	USDC = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	USDT = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
)

// Lookback is how far back a wallet's swaps are read.
const Lookback = 183 * 24 * time.Hour

// swap is one swap as read from Solana, before prices.
type swap struct {
	sig    string
	at     time.Time
	mint   string
	tokens float64 // in (a buy) or out (a sell), always positive
	buy    bool
	sol    float64 // SOL paid or received (0 when it was a dollar coin)
	usd    float64 // dollars paid or received in USDC or USDT
}

// swapOf reads one transaction's moves as a swap: one money coin against
// one other coin, the larger when there are several.
func swapOf(t teamread.VaultTx) (swap, bool) {
	if t.Failed {
		return swap{}, false
	}
	var sol, usd float64
	var coin teamread.Move
	for _, m := range t.Moves {
		switch m.Mint {
		case WSOL:
			sol += m.Amount
		case USDC, USDT:
			usd += m.Amount
		default:
			if math.Abs(m.Amount) > math.Abs(coin.Amount) {
				coin = m
			}
		}
	}
	if coin.Mint == "" || coin.Amount == 0 {
		return swap{}, false
	}
	s := swap{sig: t.Signature, at: t.At, mint: coin.Mint, tokens: math.Abs(coin.Amount), buy: coin.Amount > 0}
	// the money moves the other way
	if s.buy {
		s.sol, s.usd = -sol, -usd
	} else {
		s.sol, s.usd = sol, usd
	}
	if s.usd > 0.5 {
		s.sol = 0 // paid in dollars; the SOL that moved is the fee
	} else {
		s.usd = 0
	}
	if s.sol <= 0.001 && s.usd <= 0 {
		return swap{}, false // a coin moved with no money against it: a transfer, not a trade
	}
	return s, true
}

// Swaps is a wallet's swaps as read.
type Swaps struct {
	List     []swap
	Read     int       // transactions read
	Complete bool      // every transaction back to the lookback was read
	BackTo   time.Time // the oldest transaction read
}

// ReadSwaps reads addr's transactions back to since, at most maxTx, and
// keeps its swaps.
func ReadSwaps(ctx context.Context, rd *teamread.Reader, addr string, since time.Time, maxTx int) (Swaps, error) {
	var out Swaps
	before := ""
	for out.Read < maxTx {
		n := min(100, maxTx-out.Read)
		p, err := rd.Vault(ctx, addr, before, since, n)
		if err != nil {
			if out.Read > 0 {
				return out, nil // what was read stands; the rest is said as not read
			}
			return out, err
		}
		out.Read += len(p.Items)
		for _, t := range p.Items {
			if s, ok := swapOf(t); ok {
				out.List = append(out.List, s)
			}
			if !t.At.IsZero() && (out.BackTo.IsZero() || t.At.Before(out.BackTo)) {
				out.BackTo = t.At
			}
		}
		if p.Complete || p.Next == "" {
			out.Complete = p.Complete
			break
		}
		before = p.Next
	}
	return out, nil
}

// Candles reads a coin's candles from CoinGecko: "hour" or "day", at most
// limit, ending before before (zero: now), oldest first.
func Candles(ctx context.Context, c *cg.Client, mint, step string, limit int, before time.Time) ([]Candle, error) {
	q := url.Values{"aggregate": {"1"}, "limit": {strconv.Itoa(limit)}, "currency": {"usd"}}
	if !before.IsZero() {
		q.Set("before_timestamp", strconv.FormatInt(before.Unix(), 10))
	}
	a, err := c.Get(ctx, cg.EPTokenOHLCV, "/api/v3/onchain/networks/solana/tokens/"+mint+"/ohlcv/"+step, q)
	if err != nil {
		return nil, err
	}
	var body struct {
		Data struct {
			Attributes struct {
				List [][]float64 `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(a.Body, &body); err != nil {
		return nil, errors.New("CoinGecko's candles could not be read")
	}
	span := time.Hour
	if step == "day" {
		span = 24 * time.Hour
	}
	var out []Candle
	for _, r := range body.Data.Attributes.List {
		if len(r) < 5 || r[4] <= 0 {
			continue
		}
		out = append(out, Candle{At: time.Unix(int64(r[0]), 0).UTC(), Span: span, Open: r[1], High: r[2], Low: r[3], Close: r[4]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

// Prices is what the candles of a wallet's coins say.
type Prices struct {
	Hours map[string][]Candle // by mint
	Days  map[string][]Candle
	SOL   []Candle // SOL's days
	Calls int
	// Short is true when the day's CoinGecko calls ran out before every coin was read.
	Short bool
}

// PathFor is the candles after a buy: hourly for its first day, daily after.
func (p Prices) PathFor(mint string, at time.Time) Path {
	start := at.Truncate(time.Hour).Add(time.Hour)
	dayFrom := at.Add(24 * time.Hour).Truncate(24 * time.Hour).Add(24 * time.Hour)
	var out Path
	for _, c := range p.Hours[mint] {
		if !c.At.Before(start) && c.At.Before(dayFrom) {
			out = append(out, c)
		}
	}
	// no hourly price in the buy's first hours: it cannot be replayed
	if len(out) == 0 || out[0].At.Sub(start) > 2*time.Hour {
		return nil
	}
	for _, c := range p.Days[mint] {
		if !c.At.Before(dayFrom) {
			out = append(out, c)
		}
	}
	return out
}

// SOLAt is SOL's price in dollars on the day of t (the nearest day read).
func (p Prices) SOLAt(t time.Time) float64 {
	if len(p.SOL) == 0 {
		return 0
	}
	i := sort.Search(len(p.SOL), func(i int) bool { return p.SOL[i].At.After(t) })
	if i == 0 {
		return p.SOL[0].Close
	}
	return p.SOL[i-1].Close
}

// Now is a coin's latest price in the candles read.
func (p Prices) Now(mint string) float64 {
	var last Candle
	for _, c := range p.Hours[mint] {
		if c.At.After(last.At) {
			last = c
		}
	}
	for _, c := range p.Days[mint] {
		if c.At.After(last.At) {
			last = c
		}
	}
	return last.Close
}

// ReadPrices reads the candles the buys need: SOL's days, then for each coin
// (most bought first, at most maxCoins) its days and the hours of each buy's
// first day, within maxCalls CoinGecko calls.
func ReadPrices(ctx context.Context, c *cg.Client, ss []swap, now time.Time, maxCoins, maxCalls int) (Prices, error) {
	p := Prices{Hours: map[string][]Candle{}, Days: map[string][]Candle{}}
	call := func(mint, step string, limit int, before time.Time) ([]Candle, error) {
		if p.Calls >= maxCalls {
			p.Short = true
			return nil, cg.ErrAllowanceUsed
		}
		p.Calls++
		out, err := Candles(ctx, c, mint, step, limit, before)
		if errors.Is(err, cg.ErrAllowanceUsed) {
			p.Short = true
		}
		return out, err
	}
	var err error
	if p.SOL, err = call(WSOL, "day", 200, time.Time{}); err != nil {
		return p, fmt.Errorf("SOL's price: %w", err)
	}
	buys := map[string][]time.Time{}
	for _, s := range ss {
		if s.buy {
			buys[s.mint] = append(buys[s.mint], s.at)
		}
	}
	mints := make([]string, 0, len(buys))
	for m := range buys {
		mints = append(mints, m)
	}
	sort.Slice(mints, func(i, j int) bool {
		if len(buys[mints[i]]) != len(buys[mints[j]]) {
			return len(buys[mints[i]]) > len(buys[mints[j]])
		}
		return mints[i] < mints[j]
	})
	if len(mints) > maxCoins {
		mints = mints[:maxCoins]
	}
	for _, m := range mints {
		ts := buys[m]
		sort.Slice(ts, func(i, j int) bool { return ts[i].After(ts[j]) }) // newest first
		days := int(now.Sub(ts[len(ts)-1]).Hours()/24) + 3
		d, err := call(m, "day", min(days, 200), time.Time{})
		if err != nil {
			if p.Short {
				break
			}
			continue // CoinGecko has no prices for this coin
		}
		p.Days[m] = d
		// hours: each call covers 1000 hours back from the newest buy not yet covered
		var hours []Candle
		covered := time.Time{} // hours from here on are read
		for i, k := 0, 0; i < len(ts) && k < 4; i++ {
			end := ts[i].Add(50 * time.Hour)
			if end.After(now) {
				end = now
			}
			if !covered.IsZero() && !ts[i].Before(covered) {
				continue
			}
			h, err := call(m, "hour", 1000, end)
			k++
			if err != nil {
				break
			}
			hours = append(hours, h...)
			covered = end.Add(-1000 * time.Hour)
		}
		sort.Slice(hours, func(i, j int) bool { return hours[i].At.Before(hours[j].At) })
		p.Hours[m] = hours
		if p.Short {
			break
		}
	}
	return p, nil
}

// Build turns swaps into buys and sells, with what each cost or brought in
// SOL at the day's SOL price.
func Build(ss []swap, p Prices) ([]Buy, []Sell) {
	var buys []Buy
	var sells []Sell
	for _, s := range ss {
		solUSD := p.SOLAt(s.at)
		sol := s.sol
		if s.usd > 0 {
			if solUSD <= 0 {
				continue
			}
			sol = s.usd / solUSD
		}
		if s.buy {
			b := Buy{Mint: s.mint, Signature: s.sig, At: s.at, SOL: sol, Tokens: s.tokens}
			if s.tokens > 0 && solUSD > 0 {
				b.PriceUSD = sol * solUSD / s.tokens
			}
			buys = append(buys, b)
		} else {
			sells = append(sells, Sell{Mint: s.mint, At: s.at, SOL: sol, Tokens: s.tokens})
		}
	}
	return buys, sells
}
