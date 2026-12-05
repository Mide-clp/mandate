// Package synth is the synthetic test data set (testkit/testdata): a
// made-up team, its vault, and CoinGecko answers shaped like the real ones.
// Tests only; the app never reads it. Addresses for the
// fictional token, pools, multisig and members are derived from fixed seeds
// and pinned as synthetic in scripts/address-pins.txt; the stablecoin and SOL
// mints are the public program-level mints.
package synth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"net/http"

	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/clients/clienttest"
)

// Public mints (well known, pinned).
const (
	USDC = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	USDT = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
	WSOL = "So11111111111111111111111111111111111111112"
)

// Addr derives a synthetic address from a seed.
func Addr(seed string) string {
	sum := sha256.Sum256([]byte("mandate-synthetic:" + seed))
	var k wallet.PublicKey
	copy(k[:], sum[:])
	return k.String()
}

// Token is one holding in the scenario.
type Token struct {
	Mint, Symbol, Name, CoinID string
	Decimals                   int
	Amount                     float64 // whole tokens
	PriceA, PriceB             float64 // pool price, market price
	Stable                     bool
	Pools                      []Pool
	Top10                      float64 // share, 0..1
	MintAuth, FreezeAuth       string  // "none" or "live"
}

// Pool is one pool of a token.
type Pool struct {
	Address, Name     string
	ReserveUSD, Vol24 float64
}

// Scenario is the whole synthetic world.
type Scenario struct {
	Asof       time.Time
	TeamName   string
	Multisig   string
	Vault      string
	Threshold  int
	Members    []Member
	Agent      string
	MonthlyUSD float64
	Tokens     []Token
	Slot       uint64
}

// Member is one multisig member; Perms is the Squads mask (1 initiate, 2 vote, 4 execute).
type Member struct {
	Address string
	Perms   uint8
}

// Default is the demo scenario of docs/API.md: total $2,481,300, runway 11.2
// months on $84,000 a month, ORBT at 52% of the vault.
func Default() Scenario {
	asof := time.Date(2026, 12, 2, 10, 2, 11, 0, time.UTC)
	orbtMain := Pool{Address: Addr("pool:orbt-usdc"), Name: "ORBT / USDC", ReserveUSD: 1_840_000, Vol24: 2_050_000}
	orbtSol := Pool{Address: Addr("pool:orbt-sol"), Name: "ORBT / SOL", ReserveUSD: 610_000, Vol24: 520_000}
	solMain := Pool{Address: Addr("pool:sol-usdc"), Name: "SOL / USDC", ReserveUSD: 48_000_000, Vol24: 210_000_000}
	members := []Member{}
	for i := 1; i <= 5; i++ {
		members = append(members, Member{Address: Addr(fmt.Sprintf("member:%d", i)), Perms: 7})
	}
	agent := Addr("agent:orbit-labs")
	members = append(members, Member{Address: agent, Perms: 1})
	return Scenario{
		Asof: asof, TeamName: "Example Co-op", Multisig: Addr("multisig:orbit-labs"), Vault: Addr("vault:orbit-labs"),
		Threshold: 3, Members: members, Agent: agent, MonthlyUSD: 84_000, Slot: 331_204_118,
		Tokens: []Token{
			{Mint: USDC, Symbol: "USDC", Name: "USD Coin", CoinID: "usd-coin", Decimals: 6, Amount: 612_400, PriceA: 1.0, PriceB: 1.0, Stable: true, Top10: 0.21, MintAuth: "live", FreezeAuth: "live"},
			{Mint: USDT, Symbol: "USDT", Name: "Tether USD", CoinID: "tether", Decimals: 6, Amount: 330_500, PriceA: 1.0, PriceB: 1.0, Stable: true, Top10: 0.33, MintAuth: "live", FreezeAuth: "live"},
			{Mint: Addr("mint:orbt"), Symbol: "ORBT", Name: "Co-op token", CoinID: "orbit-synthetic", Decimals: 6, Amount: 2_686_445, PriceA: 0.4803, PriceB: 0.4811,
				Pools: []Pool{orbtMain, orbtSol}, Top10: 0.38, MintAuth: "none", FreezeAuth: "none"},
			{Mint: WSOL, Symbol: "SOL", Name: "Solana", CoinID: "solana", Decimals: 9, Amount: 1_500, PriceA: 165.31, PriceB: 165.40,
				Pools: []Pool{solMain}, Top10: 0.0, MintAuth: "none", FreezeAuth: "none"},
		},
	}
}

// Chain is what the vault reader would read from Solana, for tests.
type Chain struct {
	Multisig  string         `json:"multisig"`
	Vault     string         `json:"vault"`
	Threshold int            `json:"threshold"`
	Members   []ChainMember  `json:"members"`
	Slot      uint64         `json:"slot"`
	ReadAt    time.Time      `json:"read_at"`
	Balances  []ChainBalance `json:"balances"`
	Mints     []ChainMint    `json:"mints"`
}

// ChainMember is one member and its permission mask.
type ChainMember struct {
	Address     string `json:"address"`
	Permissions uint8  `json:"permissions"`
}

// ChainBalance is one balance of the vault in base units.
type ChainBalance struct {
	Mint     string `json:"mint"`
	Raw      string `json:"raw"`
	Decimals int    `json:"decimals"`
	Native   bool   `json:"native"`
}

// ChainMint is a mint's authorities as read from the chain.
type ChainMint struct {
	Mint            string `json:"mint"`
	MintAuthority   bool   `json:"mint_authority"`
	FreezeAuthority bool   `json:"freeze_authority"`
}

// Chain returns the scenario's chain state.
func (s Scenario) Chain() Chain {
	c := Chain{Multisig: s.Multisig, Vault: s.Vault, Threshold: s.Threshold, Slot: s.Slot, ReadAt: s.Asof}
	for _, m := range s.Members {
		c.Members = append(c.Members, ChainMember{Address: m.Address, Permissions: m.Perms})
	}
	for _, t := range s.Tokens {
		raw := fmt.Sprintf("%.0f", t.Amount*math.Pow10(t.Decimals))
		c.Balances = append(c.Balances, ChainBalance{Mint: t.Mint, Raw: raw, Decimals: t.Decimals, Native: t.Mint == WSOL})
		c.Mints = append(c.Mints, ChainMint{Mint: t.Mint, MintAuthority: t.MintAuth == "live", FreezeAuthority: t.FreezeAuth == "live"})
	}
	return c
}

func write(dir, name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0o644)
}

func fx(dir, path string, q url.Values, v any) error {
	return write(dir, FixtureName(path, q), v)
}

// FixtureName is the file name a test answer for this CoinGecko call must
// have.
func FixtureName(path string, query url.Values) string {
	u := clients.CoinGeckoProRoot + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	return clienttest.Name(req)
}

func f(v float64) string { return fmt.Sprintf("%g", v) }

// History is the scenario's daily price series for a token: 365 days ending
// at Asof, with a rally about 9 months ago and a fall about 5 months ago, so
// practice cases have past moments to find.
func (s Scenario) History(t Token) [][2]float64 {
	var out [][2]float64
	end := s.Asof.Truncate(24 * time.Hour)
	for i := 365; i >= 0; i-- {
		day := end.AddDate(0, 0, -i)
		x := float64(365 - i)
		p := t.PriceB
		if !t.Stable {
			base := 0.62 + 0.18*math.Sin(x/37)
			if x > 80 && x < 120 {
				base += 0.55 * math.Sin((x-80)/40*math.Pi) // rally
			}
			if x > 200 && x < 240 {
				base -= 0.25 * math.Sin((x-200)/40*math.Pi) // fall
			}
			if t.Symbol == "SOL" {
				base = 0.8 + 0.25*math.Sin(x/45)
			}
			// end exactly on today's market price
			p = t.PriceB * base / (0.62 + 0.18*math.Sin(365.0/37))
			if t.Symbol == "SOL" {
				p = t.PriceB * base / (0.8 + 0.25*math.Sin(365.0/45))
			}
		}
		out = append(out, [2]float64{float64(day.UnixMilli()), math.Round(p*1e6) / 1e6})
	}
	return out
}

// WriteFixtures writes every CoinGecko answer the scenario needs, under the
// platform's clienttest file names, plus chain.json.
func (s Scenario) WriteFixtures(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var mints, nonNative []string
	for _, t := range s.Tokens {
		mints = append(mints, t.Mint)
	}
	sort.Strings(mints)
	nonNative = mints
	join := strings.Join(nonNative, ",")

	prices := map[string]string{}
	simple := map[string]map[string]any{}
	var multi, pools []map[string]any
	for _, t := range s.Tokens {
		prices[t.Mint] = f(t.PriceA)
		simple[t.Mint] = map[string]any{"usd": t.PriceB, "last_updated_at": s.Asof.Add(-90 * time.Second).Unix()}
		multi = append(multi, map[string]any{"id": "solana_" + t.Mint, "type": "token", "attributes": map[string]any{
			"address": t.Mint, "name": t.Name, "symbol": t.Symbol, "decimals": t.Decimals, "price_usd": f(t.PriceA), "coingecko_coin_id": t.CoinID,
			"total_reserve_in_usd": "250000.0"},
			"relationships": map[string]any{"top_pools": map[string]any{"data": []any{map[string]any{"id": "solana_pool_" + t.Mint, "type": "pool"}}}}})
		pools = append(pools, map[string]any{"id": "solana_pool_" + t.Mint, "type": "pool", "attributes": map[string]any{
			"transactions": map[string]any{"h24": map[string]any{"buys": 60, "sells": 40}}}})
	}
	if err := fx(dir, "/api/v3/onchain/simple/networks/solana/token_price/"+join, nil,
		map[string]any{"data": map[string]any{"id": "synthetic", "type": "simple_token_price", "attributes": map[string]any{"token_prices": prices}}}); err != nil {
		return err
	}
	if err := fx(dir, "/api/v3/simple/token_price/solana", url.Values{"contract_addresses": {join}, "vs_currencies": {"usd"}, "include_last_updated_at": {"true"}}, simple); err != nil {
		return err
	}
	var ids []string
	byID := map[string]any{}
	for _, t := range s.Tokens {
		ids = append(ids, t.CoinID)
		byID[t.CoinID] = map[string]any{"usd": t.PriceB, "last_updated_at": s.Asof.Add(-90 * time.Second).Unix()}
	}
	sort.Strings(ids)
	if err := fx(dir, "/api/v3/simple/price", url.Values{"ids": {strings.Join(ids, ",")}, "vs_currencies": {"usd"}, "include_last_updated_at": {"true"}}, byID); err != nil {
		return err
	}
	if err := fx(dir, "/api/v3/onchain/networks/solana/tokens/multi/"+join, url.Values{"include": {"top_pools"}}, map[string]any{"data": multi, "included": pools}); err != nil {
		return err
	}
	for _, t := range s.Tokens {
		auth := func(a string) any {
			if a == "live" {
				return Addr("authority:" + t.Symbol)
			}
			return "no"
		}
		info := map[string]any{"data": map[string]any{"id": "solana_" + t.Mint, "type": "token", "attributes": map[string]any{
			"address": t.Mint, "name": t.Name, "symbol": t.Symbol, "mint_authority": auth(t.MintAuth), "freeze_authority": auth(t.FreezeAuth),
			"gt_score": 71.5, "holders": map[string]any{"count": 18_204, "distribution_percentage": map[string]any{
				"top_10": f(math.Round(t.Top10*10000) / 100), "11_30": "12.4", "31_50": "6.1", "rest": "43.5"}}}}}
		if err := fx(dir, "/api/v3/onchain/networks/solana/tokens/"+t.Mint+"/info", nil, info); err != nil {
			return err
		}
		var pools []map[string]any
		for _, p := range t.Pools {
			attrs := map[string]any{"address": p.Address, "name": p.Name, "reserve_in_usd": f(p.ReserveUSD),
				"volume_usd": map[string]any{"h24": f(p.Vol24)}, "base_token_price_usd": f(t.PriceA)}
			pools = append(pools, map[string]any{"id": "solana_" + p.Address, "type": "pool", "attributes": attrs})
			if err := fx(dir, "/api/v3/onchain/networks/solana/pools/"+p.Address, nil, map[string]any{"data": pools[len(pools)-1]}); err != nil {
				return err
			}
			var trades []map[string]any
			for i := 0; i < 20; i++ {
				kind := "buy"
				if i%3 == 0 {
					kind = "sell"
				}
				trades = append(trades, map[string]any{"type": "trade", "attributes": map[string]any{
					"block_timestamp": s.Asof.Add(-time.Duration(i*7) * time.Minute).Format(time.RFC3339), "kind": kind,
					"volume_in_usd": f(math.Round((800+float64((i*3779)%9000))*100) / 100)}})
			}
			if err := fx(dir, "/api/v3/onchain/networks/solana/pools/"+p.Address+"/trades", nil, map[string]any{"data": trades}); err != nil {
				return err
			}
		}
		if pools == nil {
			pools = []map[string]any{}
		}
		if err := fx(dir, "/api/v3/onchain/networks/solana/tokens/"+t.Mint+"/pools", nil, map[string]any{"data": pools}); err != nil {
			return err
		}
		var holders []map[string]any
		for i := 1; i <= 10; i++ {
			holders = append(holders, map[string]any{"rank": i, "address": Addr(fmt.Sprintf("holder:%s:%d", t.Symbol, i)), "percentage": f(math.Round(t.Top10*100/float64(i)/2.93*100) / 100)})
		}
		if err := fx(dir, "/api/v3/onchain/networks/solana/tokens/"+t.Mint+"/top_holders", nil,
			map[string]any{"data": map[string]any{"type": "top_holder", "attributes": map[string]any{"holders": holders}}}); err != nil {
			return err
		}
		for _, days := range []int{30, 365} {
			h := s.History(t)
			h = h[len(h)-days-1:]
			if err := fx(dir, "/api/v3/coins/"+t.CoinID+"/market_chart", url.Values{"vs_currency": {"usd"}, "days": {fmt.Sprint(days)}, "interval": {"daily"}},
				map[string]any{"prices": h}); err != nil {
				return err
			}
		}
	}
	if err := fx(dir, "/api/v3/coins/top_gainers_losers", url.Values{"vs_currency": {"usd"}, "duration": {"24h"}}, map[string]any{
		"top_gainers": []map[string]any{{"id": "orbit-synthetic", "symbol": "orbt", "usd_24h_change": 9.4}, {"id": "synthetic-two", "symbol": "syn2", "usd_24h_change": 7.1}},
		"top_losers":  []map[string]any{{"id": "synthetic-three", "symbol": "syn3", "usd_24h_change": -8.2}}}); err != nil {
		return err
	}
	if err := fx(dir, "/api/v3/coins/categories", nil, []map[string]any{
		{"id": "solana-ecosystem", "name": "Solana Ecosystem", "market_cap_change_24h": 1.8},
		{"id": "stablecoins", "name": "Stablecoins", "market_cap_change_24h": 0.1}}); err != nil {
		return err
	}
	if err := fx(dir, "/api/v3/key", nil, map[string]any{"plan": "Synthetic", "rate_limit_request_per_minute": 500,
		"monthly_call_credit": 500000, "current_total_monthly_calls": 1204, "current_remaining_monthly_calls": 498796}); err != nil {
		return err
	}
	if err := write(dir, "chain.json", s.Chain()); err != nil {
		return err
	}
	return write(dir, "scenario.json", map[string]any{"label": "Synthetic data", "asof": s.Asof, "team": s.TeamName,
		"monthly_burn_usd": s.MonthlyUSD, "stable_mints": []string{USDC, USDT}, "note": "Every figure in this set is made up. Nothing here is live; nothing is signed or sent."})
}
