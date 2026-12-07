package desk

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
)

// listCoin is one Solana coin of CoinGecko's coin list.
type listCoin struct {
	id, symbol, name, mint string
}

// coinList is CoinGecko's coin list (/coins/list with platforms) as last
// stored, Solana coins only, read once and kept for a day.
type coinList struct {
	mu    sync.Mutex
	at    time.Time
	coins []listCoin
}

var kept coinList

// failed keeps what was read before, and tries again in ten minutes.
func (k *coinList) failed() []listCoin {
	if k.coins == nil {
		k.coins = []listCoin{}
	}
	k.at = time.Now().Add(-24*time.Hour + 10*time.Minute)
	return k.coins
}

func (s *Service) solanaCoins(ctx context.Context) []listCoin {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if kept.coins != nil && time.Since(kept.at) < 24*time.Hour {
		return kept.coins
	}
	var body []byte
	if err := s.Pool.QueryRow(ctx, `select body from mandate.response where endpoint = '/coins/list' and status = 200 and body is not null
		order by fetched_at desc limit 1`).Scan(&body); err != nil {
		return kept.failed()
	}
	var rows []struct {
		ID        string            `json:"id"`
		Symbol    string            `json:"symbol"`
		Name      string            `json:"name"`
		Platforms map[string]string `json:"platforms"`
	}
	if json.Unmarshal(body, &rows) != nil {
		return kept.failed()
	}
	out := make([]listCoin, 0, 8000)
	for _, r := range rows {
		m := strings.TrimSpace(r.Platforms["solana"])
		if r.ID == "solana" {
			m = "So11111111111111111111111111111111111111112"
		}
		if m == "" {
			continue
		}
		out = append(out, listCoin{id: r.ID, symbol: strings.ToUpper(r.Symbol), name: r.Name, mint: m})
	}
	kept.at, kept.coins = time.Now(), out
	return out
}

// searchList is the best matches of q in CoinGecko's coin list: ticker
// equal, then ticker, then name starting with q, then name holding it.
func searchList(coins []listCoin, q string, most int) []Match {
	low := strings.ToLower(q)
	type hit struct {
		c     listCoin
		score int
	}
	var hits []hit
	for _, c := range coins {
		sym, name := strings.ToLower(c.symbol), strings.ToLower(c.name)
		score := -1
		switch {
		case sym == low || c.mint == q:
			score = 0
		case strings.HasPrefix(sym, low):
			score = 1
		case strings.HasPrefix(name, low):
			score = 2
		case len(low) >= 3 && strings.Contains(name, low):
			score = 3
		case len(q) >= 4 && strings.HasPrefix(c.mint, q):
			score = 4
		}
		if score >= 0 {
			hits = append(hits, hit{c, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		if len(hits[i].c.symbol) != len(hits[j].c.symbol) {
			return len(hits[i].c.symbol) < len(hits[j].c.symbol)
		}
		return hits[i].c.symbol < hits[j].c.symbol
	})
	out := []Match{}
	for _, h := range hits {
		if len(out) == most {
			break
		}
		out = append(out, Match{ID: h.c.mint, Symbol: h.c.symbol, Name: h.c.name, Mint: h.c.mint})
	}
	return out
}

// MintOf is the mint for q without asking a provider: q itself when it is
// an address, else the coin of CoinGecko's coin list whose ticker is q (the
// best match, as search ranks it), else "".
func (s *Service) MintOf(ctx context.Context, q string) string {
	v := strings.TrimPrefix(strings.TrimSpace(q), "$")
	if len(v) >= 32 && len(v) <= 44 && !strings.ContainsAny(v, "0OIl+/=") {
		return v
	}
	if v == "" || len(v) > 20 {
		return ""
	}
	for _, m := range searchList(s.solanaCoins(ctx), v, 1) {
		if strings.EqualFold(m.Symbol, v) {
			return m.Mint
		}
	}
	return ""
}

// Named is a coin's ticker and name from CoinGecko's coin list.
func (s *Service) Named(ctx context.Context, mint string) (string, string) {
	for _, c := range s.solanaCoins(ctx) {
		if c.mint == mint {
			return c.symbol, c.name
		}
	}
	return "", ""
}
