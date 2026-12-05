package callrecord

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/notes"
)

// TrackFor is how long the prices behind "since then, against SOL" serve
// every visitor of the Record.
const TrackFor = time.Hour

// perCall is how many mints one simple/token_price call asks for.
const perCall = 50

// Market is the CoinGecko reads the tracker makes (*cg.Client).
type Market interface {
	SimpleTokenPrice(ctx context.Context, mints []string, labels map[string]string) (map[string]cg.Draft, error)
	SimplePrice(ctx context.Context, ids []string, subject map[string]string, labels map[string]string) (map[string]cg.Draft, error)
}

// Tracker is "since then, against SOL" for every note on the Record: the
// coin's change since the note was written less SOL's (BTC's for SOL's own
// note), in points, worked out as the coin page does (notes.Grade on the
// note's starting prices and CoinGecko's price now). It is not the 7-day
// result. Prices for every note come in a few calls (50 mints a call, and
// one for SOL and BTC), kept for TrackFor.
type Tracker struct {
	CG  Market
	Now func() time.Time

	mu     sync.Mutex
	at     time.Time
	tokens map[string]float64 // by mint
	asked  map[string]bool    // mints asked for at the last read, priced or not
	sol    float64            // SOL by its coin id, for SOL's own note
	btc    float64
}

func (t *Tracker) now() time.Time {
	if t.Now != nil {
		return t.Now().UTC()
	}
	return time.Now().UTC()
}

// Fill sets Since on each row whose prices are known.
func (t *Tracker) Fill(ctx context.Context, rows []*Row, calls map[int64]notes.CanonicalCall) {
	if t == nil || t.CG == nil || len(rows) == 0 {
		return
	}
	t.refresh(ctx, rows, calls)
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, x := range rows {
		c, ok := calls[x.ID]
		if !ok {
			continue
		}
		var tok, bench float64
		if c.Benchmark == notes.SOLBenchmark || x.Coin.Mint == notes.WSOL {
			tok, bench = t.sol, t.btc
		} else {
			tok, bench = t.tokens[x.Coin.Mint], t.tokens[notes.WSOL]
		}
		if tok <= 0 || bench <= 0 {
			continue
		}
		_, gap, _, ok := notes.Grade(c, tok, bench)
		if !ok {
			continue
		}
		b := c.Benchmark
		if b == "" {
			b = notes.Benchmark
		}
		x.Since = &coinpage.Since{Points: math.Round(gap*100) / 100, Words: coinpage.SinceWords(gap, b), Benchmark: b, At: t.at,
			TokenNow: tok, BenchNow: bench}
	}
}

// refresh reads the prices again once they are older than TrackFor, or
// when a note's coin is missing. On an error the last prices stay.
func (t *Tracker) refresh(ctx context.Context, rows []*Row, calls map[int64]notes.CanonicalCall) {
	t.mu.Lock()
	fresh := !t.at.IsZero() && t.now().Sub(t.at) < TrackFor
	missing := false
	needBTC := false
	set := map[string]string{notes.WSOL: "SOL"}
	for _, x := range rows {
		c := calls[x.ID]
		if c.Benchmark == notes.SOLBenchmark || x.Coin.Mint == notes.WSOL {
			needBTC = true
			continue
		}
		set[x.Coin.Mint] = x.Coin.Symbol
		if !t.asked[x.Coin.Mint] {
			missing = true
		}
	}
	t.mu.Unlock()
	if fresh && !missing {
		return
	}
	mints := make([]string, 0, len(set))
	for m := range set {
		mints = append(mints, m)
	}
	sort.Strings(mints)
	got := map[string]float64{}
	for i := 0; i < len(mints); i += perCall {
		part := mints[i:min(i+perCall, len(mints))]
		ps, err := t.CG.SimpleTokenPrice(ctx, part, set)
		if err != nil {
			return
		}
		for m, d := range ps {
			if d.Value != nil && *d.Value > 0 {
				got[m] = *d.Value
			}
		}
	}
	var sol, btc float64
	if needBTC {
		ps, err := t.CG.SimplePrice(ctx, []string{"solana", "bitcoin"}, map[string]string{"solana": notes.WSOL, "bitcoin": "bitcoin"},
			map[string]string{"solana": "SOL", "bitcoin": "BTC"})
		if err == nil {
			if d, ok := ps["solana"]; ok && d.Value != nil {
				sol = *d.Value
			}
			if d, ok := ps["bitcoin"]; ok && d.Value != nil {
				btc = *d.Value
			}
		}
	}
	t.mu.Lock()
	t.at, t.tokens, t.asked = t.now(), got, map[string]bool{}
	for _, m := range mints {
		t.asked[m] = true
	}
	if needBTC {
		t.sol, t.btc = sol, btc
	}
	t.mu.Unlock()
}
