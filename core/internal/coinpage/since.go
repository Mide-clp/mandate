package coinpage

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

// SinceFor is how long the prices behind "since it was written" serve
// every visitor.
const SinceFor = 15 * time.Minute

const wsol = "So11111111111111111111111111111111111111112"

// Since is the tracker under a call: the coin's change since the note was
// written less its benchmark's, in percentage points, from CoinGecko's
// prices then (in the note) and now. It is not the 7-day result.
type Since struct {
	Points    float64   `json:"points"`
	Words     string    `json:"words"` // "0.1 points behind SOL", "level with SOL"
	Benchmark string    `json:"benchmark"`
	At        time.Time `json:"at"`
	TokenNow  float64   `json:"token_price_usd"`
	BenchNow  float64   `json:"benchmark_price_usd"`
}

type cachedSince struct {
	at           time.Time
	token, bench float64
}

// SinceWords says the gap between a coin's change and its benchmark's, in
// percentage points written as %: "6.2% ahead of SOL", "level with Bitcoin".
func SinceWords(points float64, bench string) string {
	b := notes.BenchName(bench)
	r := math.Round(math.Abs(points)*10) / 10
	switch {
	case r < 0.05:
		return "level with " + b
	case points > 0:
		return fmt.Sprintf("%s%% ahead of %s", trimPoint(r), b)
	}
	return fmt.Sprintf("%s%% behind %s", trimPoint(r), b)
}

func trimPoint(v float64) string {
	if v == 1 {
		return "1.0"
	}
	return fmt.Sprintf("%.1f", v)
}

// since works out the tracker for a note; nil when a price is missing.
func (s *Service) since(ctx context.Context, n notes.Note) *Since {
	if s.Reader == nil || s.Reader.CG == nil {
		return nil
	}
	var call notes.CanonicalCall
	if json.Unmarshal(n.Call, &call) != nil || call.TokenPriceUSD == nil || call.BenchPriceUSD == nil || *call.TokenPriceUSD <= 0 || *call.BenchPriceUSD <= 0 {
		return nil
	}
	mint := n.Token.Mint
	s.mu.Lock()
	c, ok := s.prices[mint]
	s.mu.Unlock()
	if !ok || s.now().Sub(c.at) > SinceFor {
		c = cachedSince{at: s.now()}
		g := s.Reader.CG
		if call.Benchmark == notes.SOLBenchmark || mint == wsol {
			got, err := g.SimplePrice(ctx, []string{"solana", "bitcoin"}, map[string]string{"solana": wsol, "bitcoin": "bitcoin"},
				map[string]string{"solana": "SOL", "bitcoin": "BTC"})
			if err != nil {
				return nil
			}
			c.token, c.bench = val(got["solana"].Value), val(got["bitcoin"].Value)
		} else {
			got, err := g.SimpleTokenPrice(ctx, []string{mint, wsol}, map[string]string{mint: n.Token.Symbol, wsol: "SOL"})
			if err != nil {
				return nil
			}
			c.token, c.bench = val(got[mint].Value), val(got[wsol].Value)
		}
		if c.token <= 0 || c.bench <= 0 {
			return nil
		}
		s.mu.Lock()
		if s.prices == nil {
			s.prices = map[string]cachedSince{}
		}
		s.prices[mint] = c
		s.mu.Unlock()
	}
	_, gap, _, ok2 := notes.Grade(call, c.token, c.bench)
	if !ok2 {
		return nil
	}
	return &Since{Points: math.Round(gap*100) / 100, Words: SinceWords(gap, call.Benchmark), Benchmark: call.Benchmark, At: c.at, TokenNow: c.token, BenchNow: c.bench}
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
