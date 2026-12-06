// Package tokens resolves a researched subject (a project, a protocol, a
// coin) to the Solana mint it trades as, where one exists, and to its
// CoinGecko id for pricing, so a researched coin can reach the paper
// trader and the retro grader can price a protocol.
//
// Sources, most trusted first: the subject itself (a Solana token whose
// identifier is its mint), DefiLlama's protocol list (gecko_id and a
// "solana:<mint>" address), CoinGecko's platform addresses for the coin
// id, and, only when nothing names the coin's CoinGecko id, a DexScreener
// search by symbol. Two sources that agree raise the confidence; a search
// match never reaches the trader's floor (MinTradeConfidence).
package tokens

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// MinTradeConfidence is the least confidence a resolved mint needs before
// the trader may use it. Only the subject itself, DefiLlama and CoinGecko
// reach it; a search match never does.
const MinTradeConfidence = 0.8

// Confidence of each source alone.
const (
	confIdentity  = 1.0
	confLlama     = 0.85
	confCoinGecko = 0.9
	confAgree     = 0.97
	confConflict  = 0.5
	confSearch    = 0.5
	minSearchLiq  = 10_000.0
)

// Subject is the part of a subjects row the resolver reads.
type Subject struct {
	ID         string
	Kind       string
	Chain      string
	Identifier string
	Name       string
	Symbol     string
	// Listed is the CoinGecko id the asset record already carries
	// (meta.coingecko_id), for a token known by its address.
	Listed string
}

// Alternative is another mint a search found.
type Alternative struct {
	Mint         string  `json:"mint"`
	Symbol       string  `json:"symbol"`
	Name         string  `json:"name"`
	LiquidityUSD float64 `json:"liquidity_usd"`
}

// Resolution is what the resolver found for one subject.
type Resolution struct {
	SolanaMint   string        `json:"solana_mint,omitempty"`
	CoinGeckoID  string        `json:"coingecko_id,omitempty"`
	Symbol       string        `json:"symbol,omitempty"`
	Source       string        `json:"source"`
	Confidence   float64       `json:"confidence"`
	Alternatives []Alternative `json:"alternatives"`
	Note         string        `json:"note"`

	// Home is where the asset is issued (migration 0044): the chain as the
	// record or CoinGecko names it (a CoinGecko platform id, read through
	// identity.Platform), the address there, and Native for a layer 1's own
	// coin. HomeRead says the answer was read now, so home_checked_at moves;
	// an empty HomeChain with HomeRead is "looked, not known".
	HomeChain   string            `json:"home_chain,omitempty"`
	HomeAddress string            `json:"home_address,omitempty"`
	HomeSource  string            `json:"home_source,omitempty"`
	Native      *bool             `json:"native,omitempty"`
	Platforms   map[string]string `json:"platforms,omitempty"`
	HomeRead    bool              `json:"-"`
}

var evmRe = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

func flag(b bool) *bool { return &b }

// homeFromCoin reads CoinGecko's answer for where a coin is issued: its
// asset platform and its address there; no platform and no contract
// anywhere is a layer 1's own coin; no platform but contracts elsewhere is
// left not known.
func homeFromCoin(res *Resolution, coin *clients.CGCoin) {
	res.HomeRead = true
	plats := map[string]string{}
	for k, v := range coin.Platforms {
		if k = strings.TrimSpace(k); k != "" && strings.TrimSpace(v) != "" {
			plats[k] = strings.TrimSpace(v)
		}
	}
	if len(plats) > 0 {
		res.Platforms = plats
	}
	plat := ""
	if coin.AssetPlatformID != nil {
		plat = strings.TrimSpace(*coin.AssetPlatformID)
	}
	switch {
	case plat != "":
		res.HomeChain, res.HomeAddress, res.Native = plat, plats[plat], flag(false)
		res.HomeSource = "CoinGecko's home platform for it"
	case len(plats) == 0:
		res.Native = flag(true)
		res.HomeSource = "CoinGecko lists no contract for it: a layer 1 coin"
	}
}

// evmHome looks up which chain a 0x address trades on. DexScreener's
// search by address lists every chain's pools; one chain only is an
// answer, several (or none) is not known.
func evmHome(ctx context.Context, c *clients.Clients, res *Resolution, addr string) error {
	pairs, _, err := c.DexScreener.Search(ctx, addr)
	if err != nil {
		return fmt.Errorf("dexscreener search %s: %w", addr, err)
	}
	res.HomeRead = true
	seen := map[string]bool{}
	for _, p := range pairs {
		if strings.EqualFold(p.BaseToken.Address, addr) || strings.EqualFold(p.QuoteToken.Address, addr) {
			if ch := strings.ToLower(strings.TrimSpace(p.ChainID)); ch != "" {
				seen[ch] = true
			}
		}
	}
	if len(seen) != 1 {
		res.Note = fmt.Sprintf("an EVM address with no chain recorded; DexScreener has its pools on %d chains, so the chain is left not known", len(seen))
		return nil
	}
	for ch := range seen {
		res.HomeChain, res.HomeAddress, res.Native = ch, addr, flag(false)
		res.HomeSource = "DexScreener: every pool for the address is on that chain"
	}
	res.Note = "an EVM token; its chain read from DexScreener's pools"
	return nil
}

var mintRe = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)

// IsMint reports whether s has the shape of a Solana address.
func IsMint(s string) bool { return mintRe.MatchString(strings.TrimSpace(s)) }

// Llama is the DefiLlama protocol list by slug, loaded once per pass.
type Llama map[string]clients.LlamaProtocol

// LoadLlama reads the protocol list.
func LoadLlama(ctx context.Context, c *clients.Clients) (Llama, error) {
	all, _, err := c.DefiLlama.Protocols(ctx)
	if err != nil {
		return nil, err
	}
	m := Llama{}
	for _, p := range all {
		if p.Slug != "" {
			m[strings.ToLower(p.Slug)] = p
		}
	}
	return m, nil
}

// find returns the protocol for a subject: by slug, else by exact name.
func (l Llama) find(s Subject) (clients.LlamaProtocol, bool) {
	if l == nil {
		return clients.LlamaProtocol{}, false
	}
	if p, ok := l[strings.ToLower(strings.TrimSpace(s.Identifier))]; ok {
		return p, true
	}
	name := strings.ToLower(strings.TrimSpace(s.Name))
	if name == "" {
		return clients.LlamaProtocol{}, false
	}
	for _, p := range l {
		if strings.ToLower(p.Name) == name {
			return p, true
		}
	}
	return clients.LlamaProtocol{}, false
}

// llamaMint reads a Solana mint from DefiLlama's address field.
func llamaMint(p clients.LlamaProtocol) string {
	if p.Address == nil {
		return ""
	}
	a := strings.TrimSpace(*p.Address)
	if strings.HasPrefix(strings.ToLower(a), "solana:") {
		if m := strings.TrimSpace(a[len("solana:"):]); IsMint(m) {
			return m
		}
	}
	return ""
}

// Resolve finds the Solana mint and CoinGecko id for one subject. The
// error is only for a service failure that should be retried; a subject
// with no Solana token resolves with an empty mint and a note.
func Resolve(ctx context.Context, c *clients.Clients, llama Llama, s Subject) (Resolution, error) {
	kind := strings.ToLower(s.Kind)
	chain := strings.ToLower(s.Chain)
	res := Resolution{Symbol: strings.ToUpper(strings.TrimSpace(s.Symbol)), Alternatives: []Alternative{}}

	if (kind == "token" || kind == "memecoin") && chain != "" {
		ident := strings.TrimSpace(s.Identifier)
		if (chain == "solana" || chain == "sol") && IsMint(s.Identifier) {
			res.SolanaMint, res.Source, res.Confidence = ident, "identity", confIdentity
			res.Note = "the subject is a Solana token; its identifier is the mint"
			res.HomeChain, res.HomeAddress, res.Native, res.HomeRead = "solana", ident, flag(false), true
			res.HomeSource = "the asset record"
			res.CoinGeckoID = strings.TrimSpace(s.Listed)
			return res, nil
		}
		res.Source = "identity"
		if chain == "evm" && evmRe.MatchString(ident) {
			return res, evmHome(ctx, c, &res, ident)
		}
		res.Note = "a token on " + s.Chain + ", not Solana"
		if ident != "" && chain != "evm" {
			res.HomeChain, res.HomeAddress, res.Native, res.HomeRead = chain, ident, flag(false), true
			res.HomeSource = "the asset record"
		}
		return res, nil
	}

	var llamaMintAddr string
	switch kind {
	case "protocol", "project":
		if p, ok := llama.find(s); ok {
			res.CoinGeckoID = strings.TrimSpace(p.GeckoID)
			llamaMintAddr = llamaMint(p)
			if res.Symbol == "" && p.Symbol != "" && p.Symbol != "-" {
				res.Symbol = strings.ToUpper(p.Symbol)
			}
		}
	case "coin":
		res.CoinGeckoID = strings.TrimSpace(s.Identifier)
	}

	var cgMint string
	if res.CoinGeckoID != "" {
		coin, _, err := c.CoinGecko.Coin(ctx, res.CoinGeckoID)
		if err != nil {
			return res, fmt.Errorf("coingecko %s: %w", res.CoinGeckoID, err)
		}
		if m := strings.TrimSpace(coin.Platforms["solana"]); IsMint(m) {
			cgMint = m
		}
		homeFromCoin(&res, coin)
		if res.Symbol == "" && coin.Symbol != "" {
			res.Symbol = strings.ToUpper(coin.Symbol)
		}
	}

	switch {
	case llamaMintAddr != "" && cgMint != "" && llamaMintAddr == cgMint:
		res.SolanaMint, res.Source, res.Confidence = cgMint, "defillama+coingecko", confAgree
		res.Note = "DefiLlama and CoinGecko name the same Solana mint"
	case llamaMintAddr != "" && cgMint != "":
		res.SolanaMint, res.Source, res.Confidence = cgMint, "coingecko", confConflict
		res.Alternatives = append(res.Alternatives, Alternative{Mint: llamaMintAddr, Symbol: res.Symbol, Name: s.Name})
		res.Note = "DefiLlama and CoinGecko disagree on the mint; CoinGecko's is kept below the trading floor"
	case cgMint != "":
		res.SolanaMint, res.Source, res.Confidence = cgMint, "coingecko", confCoinGecko
		res.Note = "CoinGecko lists a Solana address for " + res.CoinGeckoID
	case llamaMintAddr != "":
		res.SolanaMint, res.Source, res.Confidence = llamaMintAddr, "defillama", confLlama
		res.Note = "DefiLlama lists a Solana address for the protocol"
	case res.CoinGeckoID != "":
		res.Source = "coingecko"
		res.Note = "CoinGecko knows the coin (" + res.CoinGeckoID + ") and lists no Solana address: not on Solana"
	default:
		return search(ctx, c, s, res)
	}
	return res, nil
}

// search is the last resort for a subject nothing identifies: DexScreener
// pairs on Solana whose base token has the subject's symbol. The deepest
// mint wins; a close second, a name that differs or thin liquidity lower
// the confidence, and the others are kept as alternatives.
func search(ctx context.Context, c *clients.Clients, s Subject, res Resolution) (Resolution, error) {
	res.Source = "dexscreener"
	sym := res.Symbol
	if sym == "" {
		res.Note = "no CoinGecko id, no DefiLlama token and no symbol to search for"
		return res, nil
	}
	pairs, _, err := c.DexScreener.Search(ctx, sym)
	if err != nil {
		return res, fmt.Errorf("dexscreener search %s: %w", sym, err)
	}
	type acc struct {
		Alternative
	}
	by := map[string]*acc{}
	for _, p := range pairs {
		if strings.ToLower(p.ChainID) != "solana" || !strings.EqualFold(p.BaseToken.Symbol, sym) || !IsMint(p.BaseToken.Address) {
			continue
		}
		a := by[p.BaseToken.Address]
		if a == nil {
			a = &acc{Alternative{Mint: p.BaseToken.Address, Symbol: p.BaseToken.Symbol, Name: p.BaseToken.Name}}
			by[p.BaseToken.Address] = a
		}
		a.LiquidityUSD += p.Liquidity.Usd
	}
	if len(by) == 0 {
		res.Note = "no Solana pair with the symbol " + sym
		return res, nil
	}
	list := make([]Alternative, 0, len(by))
	for _, a := range by {
		list = append(list, a.Alternative)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].LiquidityUSD > list[j].LiquidityUSD })
	best := list[0]
	conf := confSearch
	why := []string{fmt.Sprintf("the deepest Solana pair for %s (%.0f USD liquidity)", sym, best.LiquidityUSD)}
	if s.Name != "" && strings.EqualFold(strings.TrimSpace(best.Name), strings.TrimSpace(s.Name)) {
		conf += 0.1
		why = append(why, "the name matches")
	}
	if len(list) > 1 && list[1].LiquidityUSD > 0.25*best.LiquidityUSD {
		conf -= 0.2
		why = append(why, fmt.Sprintf("%d other mints share the symbol with comparable liquidity", len(list)-1))
	}
	if best.LiquidityUSD < minSearchLiq {
		conf -= 0.2
		why = append(why, "thin liquidity")
	}
	res.SolanaMint = best.Mint
	res.Confidence = math.Max(0.05, math.Round(conf*100)/100)
	if len(list) > 1 {
		res.Alternatives = list[1:min(len(list), 6)]
	}
	res.Note = "search match, below the trading floor: " + strings.Join(why, "; ")
	return res, nil
}
