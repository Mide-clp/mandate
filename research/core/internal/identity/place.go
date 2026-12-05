package identity

import (
	"net/url"
	"strings"
	"unicode"
)

// Place is where a crypto asset lives, as the cards print it: its chain, or
// "Native coin" for a layer 1's own coin, or "Chain not known"; and for a
// token its contract or mint address with the chain's explorer.
//
// It never guesses. The chain comes from the asset record (a token's
// stored chain), the address format (a base58 mint is a Solana token),
// the resolver's CoinGecko home platform (asset_platform_id), the list of
// layer 1 coins below, or a protocol's main chain from DefiLlama. A
// Solana mint the resolver found for a coin whose home is not known is
// never shown as its address: CoinGecko lists bridged copies on Solana
// for many Ethereum tokens (BAT, INJ), and that was what made every coin
// read "Solana" (15 Oct 2026).
type Place struct {
	// Chain is the chain id the links table uses (solana, ethereum, base),
	// or the stored value when the table does not know it; empty when not
	// known.
	Chain string `json:"chain,omitempty"`
	// Label is the words: "Solana", "Ethereum", "Native coin", "Chain not
	// known".
	Label  string `json:"label"`
	Known  bool   `json:"known"`
	Native bool   `json:"native,omitempty"`
	// NativeOf names the chain whose own coin it is ("Bitcoin").
	NativeOf    string `json:"native_of,omitempty"`
	Address     string `json:"address,omitempty"`
	Short       string `json:"short,omitempty"`
	AddressKind string `json:"address_kind,omitempty"` // mint or contract
	Explorer    *Link  `json:"explorer,omitempty"`
	// Source says how the chain is known, in words.
	Source string `json:"source,omitempty"`
}

// PlaceInput is what Place reads: the subject's own record and the
// resolver's home platform (subject_tokens, migration 0044).
type PlaceInput struct {
	Kind        string
	Chain       string
	Identifier  string
	CoinGeckoID string
	HomeChain   string
	HomeAddress string
	// Native is the resolver's answer: true for a layer 1's own coin, false
	// for a token with a home platform, nil when not known.
	Native     *bool
	HomeSource string
}

// NativeCoin is a layer 1's own coin: the chain id and its name.
type NativeCoin struct {
	Chain string
	Label string
}

// NativeCoins are layer 1 coins by CoinGecko id: each pays the gas of its
// own chain and has no contract address. Only unambiguous ones; a coin that
// is a contract on another chain (POL, ARB, OP) is left to CoinGecko's home
// platform. Migration 0044 carries the same list; TestNativeCoinsMatchMigration
// keeps the two equal.
var NativeCoins = map[string]NativeCoin{
	"bitcoin":          {"bitcoin", "Bitcoin"},
	"ethereum":         {"ethereum", "Ethereum"},
	"solana":           {"solana", "Solana"},
	"near":             {"near", "NEAR"},
	"sui":              {"sui", "Sui"},
	"avalanche-2":      {"avalanche", "Avalanche"},
	"celestia":         {"celestia", "Celestia"},
	"kaia":             {"kaia", "Kaia"},
	"the-open-network": {"ton", "TON"},
	"aptos":            {"aptos", "Aptos"},
	"cardano":          {"cardano", "Cardano"},
	"polkadot":         {"polkadot", "Polkadot"},
	"cosmos":           {"cosmos", "Cosmos Hub"},
	"tron":             {"tron", "TRON"},
	"binancecoin":      {"bsc", "BNB Chain"},
	"litecoin":         {"litecoin", "Litecoin"},
	"dogecoin":         {"dogecoin", "Dogecoin"},
	"ripple":           {"xrp", "XRP Ledger"},
	"stellar":          {"stellar", "Stellar"},
	"monero":           {"monero", "Monero"},
	"zcash":            {"zcash", "Zcash"},
	"bitcoin-cash":     {"bitcoin-cash", "Bitcoin Cash"},
	"algorand":         {"algorand", "Algorand"},
	"hedera-hashgraph": {"hedera", "Hedera"},
	"tezos":            {"tezos", "Tezos"},
	"kaspa":            {"kaspa", "Kaspa"},
	"hyperliquid":      {"hyperliquid", "Hyperliquid"},
}

// Platform names a CoinGecko asset platform the way the links table does
// (arbitrum-one is arbitrum, binance-smart-chain is bsc); an unknown one
// comes back lower case and trimmed.
func Platform(p string) string { return NormChain(p) }

func titleWord(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// chainWords is a chain's label: the table's, else the stored value with a
// capital.
func chainWords(c string) string {
	if ci, ok := chains[c]; ok {
		return ci.Label
	}
	return titleWord(c)
}

// ShortAddress keeps both ends of an address: 0x9401...6631.
func ShortAddress(a string) string {
	if len(a) <= 14 {
		return a
	}
	return a[:6] + "..." + a[len(a)-4:]
}

// addressFits says whether an address has the shape the chain uses, so a
// Solana mint is never served under an Ethereum label.
func addressFits(chain, addr string) bool {
	shape := Shape(addr)
	ci, ok := chains[chain]
	if !ok {
		return shape != ""
	}
	return ci.Family == shape || (ci.Family == "sui" && shape == "evm")
}

func (p *Place) withAddress(chain, addr string) {
	p.Address, p.Short = addr, ShortAddress(addr)
	p.AddressKind = "contract"
	if Shape(addr) == "solana" {
		p.AddressKind = "mint"
	}
	if ci, ok := chains[chain]; ok && len(ci.Explorers) > 0 {
		if u, ok := CleanURL(strings.Replace(ci.Explorers[0].Token, "%s", url.PathEscape(addr), 1)); ok {
			p.Explorer = &Link{Kind: "explorer", Label: ci.Explorers[0].Label, URL: u}
		}
	}
}

func notKnown(why string) *Place {
	return &Place{Label: "Chain not known", Source: why}
}

// PlaceOf works out where an asset lives. Nil for what has no chain: a
// stock, a currency, cash, a theme.
func PlaceOf(in PlaceInput) *Place {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	ident := strings.TrimSpace(in.Identifier)
	chain := NormChain(in.Chain)
	home := Platform(in.HomeChain)
	homeAddr := strings.TrimSpace(in.HomeAddress)
	switch kind {
	case "token", "memecoin":
	case "project":
		if Shape(ident) != "" {
			kind = "token"
		}
	case "coin", "protocol":
	default:
		return nil
	}

	if kind == "token" || kind == "memecoin" {
		if ident == "" {
			return notKnown("no contract address is stored")
		}
		p := &Place{Known: true, Source: "the asset record"}
		switch {
		case chain != "" && chain != "evm":
			p.Chain = chain
		case home != "":
			p.Chain, p.Source = home, in.HomeSource
		case Shape(ident) == "solana":
			p.Chain, p.Source = "solana", "the address format: a base58 mint is a Solana token"
		case Shape(ident) == "sui", Shape(ident) == "ton":
			p.Chain, p.Source = Shape(ident), "the address format"
		default:
			p = &Place{Label: "Chain not known", Source: "an EVM address is the same shape on every EVM chain, and no lookup has named its chain yet"}
			p.withAddress("", ident)
			return p
		}
		p.Label = chainWords(p.Chain)
		p.withAddress(p.Chain, ident)
		return p
	}

	// A coin, or a protocol's token: the resolver first, then the layer 1
	// list, then a protocol's main chain.
	cg := strings.TrimSpace(in.CoinGeckoID)
	if cg == "" && kind == "coin" {
		cg = ident
	}
	nc, listed := NativeCoins[strings.ToLower(cg)]
	native := in.Native != nil && *in.Native
	if native || (in.Native == nil && listed && kind == "coin") {
		p := &Place{Label: "Native coin", Known: true, Native: true, Source: in.HomeSource}
		if listed {
			p.Chain, p.NativeOf = nc.Chain, nc.Label
		} else if home != "" {
			p.Chain, p.NativeOf = home, chainWords(home)
		}
		if p.Source == "" {
			p.Source = "a layer 1 coin, with no contract"
		}
		return p
	}
	if home != "" {
		p := &Place{Chain: home, Label: chainWords(home), Known: true, Source: in.HomeSource}
		if p.Source == "" {
			p.Source = "CoinGecko's home platform for it"
		}
		if homeAddr != "" && addressFits(home, homeAddr) {
			p.withAddress(home, homeAddr)
		}
		return p
	}
	if kind == "protocol" && chain != "" {
		return &Place{Chain: chain, Label: chainWords(chain), Known: true, Source: "DefiLlama's main chain for the protocol"}
	}
	if cg == "" {
		return notKnown("no CoinGecko id is stored")
	}
	return notKnown("CoinGecko's home platform for it has not been read yet")
}
