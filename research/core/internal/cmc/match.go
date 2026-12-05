package cmc

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Asset is what the match reads of one crypto subject and its resolution.
type Asset struct {
	Kind        string
	Chain       string
	Identifier  string
	Name        string
	Symbol      string
	CoinGeckoID string
	// HomeChain and HomeAddress are where the resolver read it is issued;
	// Platforms is CoinGecko's platform to address map as read.
	HomeChain   string
	HomeAddress string
	Platforms   map[string]string
}

// Match is the answer for one asset: the CoinMarketCap id and slug, or none
// with the reason in Note.
type Match struct {
	ID   int
	Slug string
	Note string
}

// OK says a coin was matched.
func (m Match) OK() bool { return m.ID > 0 }

var evmAddr = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// sameAddress compares two addresses: EVM ones without case, any other
// (Solana, Sui) exactly.
func sameAddress(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if evmAddr.MatchString(a) || evmAddr.MatchString(b) {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// platformChains maps a CoinMarketCap parent platform slug to Mandate's
// chain names (identity.NormChain's), to tell apart one EVM address listed
// on several chains. A slug not here never confirms a chain.
var platformChains = map[string]string{
	"ethereum": "ethereum", "solana": "solana", "bnb": "bsc", "binance-coin": "bsc", "base": "base",
	"arbitrum": "arbitrum", "arbitrum-one": "arbitrum", "polygon": "polygon", "polygon-ecosystem-token": "polygon",
	"optimism-ethereum": "optimism", "optimism": "optimism", "avalanche": "avalanche", "sui": "sui", "toncoin": "ton",
}

var chainAliases = map[string]string{"eth": "ethereum", "sol": "solana", "bnb": "bsc", "binance-smart-chain": "bsc",
	"arbitrum-one": "arbitrum", "polygon-pos": "polygon", "optimistic-ethereum": "optimism", "avax": "avalanche",
	"sui-network": "sui", "the-open-network": "ton", "robinhood-chain": "robinhood"}

func normChain(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if a, ok := chainAliases[c]; ok {
		return a
	}
	return c
}

// norm is a name or slug reduced to letters and digits, lower case.
func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Slugify is a name as a CoinMarketCap style slug ("Pump Fun" is pump-fun),
// used only to find candidates; a match still needs the rules below.
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// Addresses are the contract or mint addresses known for the asset: a
// token's own identifier, the resolver's home address, and CoinGecko's
// platform addresses, each with the chain it is on ("" when not known).
func (a Asset) Addresses() map[string]string {
	out := map[string]string{}
	add := func(addr, chain string) {
		addr = strings.TrimSpace(addr)
		if addr == "" || len(addr) < 20 {
			return
		}
		if _, seen := out[addr]; !seen || out[addr] == "" {
			out[addr] = normChain(chain)
		}
	}
	if k := strings.ToLower(a.Kind); k == "token" || k == "memecoin" || k == "project" {
		chain := a.Chain
		if strings.EqualFold(chain, "evm") {
			chain = ""
		}
		add(a.Identifier, chain)
	}
	add(a.HomeAddress, a.HomeChain)
	for plat, addr := range a.Platforms {
		add(addr, plat)
	}
	return out
}

// MatchAsset picks the CoinMarketCap coin for an asset among candidates
// from the id map. Symbols collide (many coins share a ticker), so a
// symbol alone never matches:
//
//   - a contract or mint address the asset is known by matches the map's
//     token address (EVM without case); when one address is listed for
//     several coins, the chain must agree, and if it still names more than
//     one there is no match;
//   - otherwise the symbol must match and so must the name or the slug
//     (the slug against the CoinGecko id, which is usually the same word);
//   - with no symbol stored, both the name and the slug must match.
//
// When several coins pass, the one matching on most counts wins; a tie is
// no match, with the reason said.
func MatchAsset(a Asset, cands []MapEntry) Match {
	sym := strings.ToUpper(strings.TrimSpace(a.Symbol))
	name := norm(a.Name)
	slugs := map[string]bool{}
	if id := strings.ToLower(strings.TrimSpace(a.CoinGeckoID)); id != "" {
		slugs[id] = true
	}
	if strings.EqualFold(a.Kind, "coin") {
		if id := strings.ToLower(strings.TrimSpace(a.Identifier)); id != "" && ValidSlug(id) {
			slugs[id] = true
		}
	}
	addrs := a.Addresses()

	type scored struct {
		e     MapEntry
		score int
		why   []string
	}
	var byAddr, byWord []scored
	sameSym := 0
	for _, e := range cands {
		symOK := sym != "" && strings.EqualFold(e.Symbol, sym)
		if symOK {
			sameSym++
		}
		nameOK := name != "" && norm(e.Name) == name
		slugOK := slugs[strings.ToLower(e.Slug)]
		if ta := e.TokenAddress(); ta != "" {
			for addr, chain := range addrs {
				if !sameAddress(addr, ta) {
					continue
				}
				s := scored{e: e, score: 10, why: []string{"the contract address matches"}}
				if c, ok := platformChains[strings.ToLower(e.PlatformSlug())]; ok && chain != "" && c == chain {
					s.score += 5
					s.why = append(s.why, "on the same chain")
				}
				if symOK {
					s.score++
				}
				byAddr = append(byAddr, s)
				break
			}
		}
		var why []string
		score := 0
		switch {
		case symOK && (nameOK || slugOK):
			score = 2
			why = append(why, "the ticker matches")
		case sym == "" && nameOK && slugOK:
			score = 2
		default:
			continue
		}
		if nameOK {
			score++
			why = append(why, "the name matches")
		}
		if slugOK {
			score++
			why = append(why, "its slug is the CoinGecko id")
		}
		byWord = append(byWord, scored{e: e, score: score, why: why})
	}

	pick := func(list []scored, what string) (Match, bool) {
		if len(list) == 0 {
			return Match{}, false
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
		if len(list) > 1 && list[0].score == list[1].score {
			n := 1
			for _, s := range list[1:] {
				if s.score == list[0].score {
					n++
				}
			}
			return Match{Note: fmt.Sprintf("%d CoinMarketCap coins match %s equally (%s among them), so none is chosen", n, what, list[0].e.Slug)}, true
		}
		best := list[0]
		return Match{ID: best.e.ID, Slug: best.e.Slug,
			Note: fmt.Sprintf("CoinMarketCap %s (id %d): %s", best.e.Slug, best.e.ID, strings.Join(best.why, ", "))}, true
	}
	if m, ok := pick(byAddr, "its contract address"); ok {
		if m.OK() || len(byWord) == 0 {
			return m
		}
	}
	if m, ok := pick(byWord, "its ticker and name"); ok {
		return m
	}
	switch {
	case sameSym > 1:
		return Match{Note: fmt.Sprintf("%d CoinMarketCap coins use the ticker %s and none matches its name, its CoinGecko id or its address; a ticker alone is not proof", sameSym, sym)}
	case sameSym == 1:
		return Match{Note: fmt.Sprintf("one CoinMarketCap coin uses the ticker %s, but neither its name, its CoinGecko id nor its address matches; a ticker alone is not proof", sym)}
	}
	return Match{Note: "CoinMarketCap's map has no coin with this ticker, name, CoinGecko id or address"}
}
