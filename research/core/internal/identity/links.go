// Package identity assembles what the console needs to find and verify an
// asset by hand: its full contract or mint address and chain, the pools the
// gate saw, direct links that work when a site's own search does not
// (DexScreener by chain and address, the chain's explorer, GeckoTerminal,
// CoinGecko by id, SEC EDGAR for a stock), the project's own links gathered
// from its listings and from research, and where it came from.
//
// Everything is read from the database (subjects, candidates and their gate
// verdicts, the mint resolver, evidence, watchlists, price history, reports
// and deep dives). Nothing is fetched on view, nothing is stored, and every
// URL served is http or https. An address Mandate only guessed (a search
// match below the resolver's trading floor) is never served as the asset's
// address: it is listed as unconfirmed, with a warning.
package identity

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
)

// Link is one place to look, with where Mandate got it.
type Link struct {
	// Kind: market, explorer, chart, filing, quote, data for the direct
	// links; website, x, telegram, discord, github, docs, other for the
	// project's own.
	Kind  string `json:"kind"`
	Label string `json:"label"`
	URL   string `json:"url"`
	// Sources says where the link came from ("DexScreener listing",
	// "research, project role, 9 Oct 2026"); direct links built from the
	// address carry none.
	Sources []string `json:"sources,omitempty"`
	// Note qualifies it ("a search, it may not find it").
	Note string `json:"note,omitempty"`
}

// chainInfo is how each outside site names one chain. The DexScreener chain
// ids, GeckoTerminal network ids and CoinGecko platforms are the worker's
// table (worker/worker/data/__init__.py, read from the live listings on 11
// Oct 2026); explorers are each chain's public token pages.
type chainInfo struct {
	Label     string
	Family    string // solana, evm, sui, ton
	Dex       string // DexScreener chain id
	GT        string // GeckoTerminal network id
	Explorers []explorer
}

type explorer struct {
	Label string
	Token string // a pattern with one %s for the address
}

var chains = map[string]chainInfo{
	"solana": {Label: "Solana", Family: "solana", Dex: "solana", GT: "solana", Explorers: []explorer{
		{"Solscan", "https://solscan.io/token/%s"}}},
	"ethereum": {Label: "Ethereum", Family: "evm", Dex: "ethereum", GT: "eth", Explorers: []explorer{
		{"Etherscan", "https://etherscan.io/token/%s"}, {"Blockscout", "https://eth.blockscout.com/token/%s"}}},
	"base": {Label: "Base", Family: "evm", Dex: "base", GT: "base", Explorers: []explorer{
		{"Basescan", "https://basescan.org/token/%s"}, {"Blockscout", "https://base.blockscout.com/token/%s"}}},
	"bsc": {Label: "BNB Chain", Family: "evm", Dex: "bsc", GT: "bsc", Explorers: []explorer{
		{"BscScan", "https://bscscan.com/token/%s"}}},
	"arbitrum": {Label: "Arbitrum", Family: "evm", Dex: "arbitrum", GT: "arbitrum", Explorers: []explorer{
		{"Arbiscan", "https://arbiscan.io/token/%s"}}},
	"polygon": {Label: "Polygon", Family: "evm", Dex: "polygon", GT: "polygon_pos", Explorers: []explorer{
		{"PolygonScan", "https://polygonscan.com/token/%s"}}},
	"optimism": {Label: "OP Mainnet", Family: "evm", Dex: "optimism", GT: "optimism", Explorers: []explorer{
		{"Optimistic Etherscan", "https://optimistic.etherscan.io/token/%s"}}},
	"avalanche": {Label: "Avalanche", Family: "evm", Dex: "avalanche", GT: "avax", Explorers: []explorer{
		{"Snowtrace", "https://snowtrace.io/token/%s"}}},
	// Robinhood Chain: Etherscan does not support it; its explorer is a
	// Blockscout instance.
	"robinhood": {Label: "Robinhood Chain", Family: "evm", Dex: "robinhood", GT: "robinhood", Explorers: []explorer{
		{"Blockscout", "https://robinhoodchain.blockscout.com/token/%s"}}},
	"sui": {Label: "Sui", Family: "sui", Dex: "sui", GT: "sui-network", Explorers: []explorer{
		{"Suiscan", "https://suiscan.xyz/mainnet/coin/%s"}}},
	"ton": {Label: "TON", Family: "ton", Dex: "ton", GT: "ton", Explorers: []explorer{
		{"Tonviewer", "https://tonviewer.com/%s"}}},
}

var chainAliases = map[string]string{"eth": "ethereum", "mainnet": "ethereum", "sol": "solana", "bnb": "bsc",
	"binance-smart-chain": "bsc", "bnb chain": "bsc", "binance": "bsc", "arbitrum-one": "arbitrum", "arb": "arbitrum",
	"matic": "polygon", "polygon-pos": "polygon", "polygon_pos": "polygon", "avax": "avalanche", "op": "optimism",
	"optimistic-ethereum": "optimism", "robinhood-chain": "robinhood", "robinhood chain": "robinhood", "sui-network": "sui", "the-open-network": "ton"}

// NormChain names a chain the way the table does; an unknown chain comes
// back lower case and trimmed.
func NormChain(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if a, ok := chainAliases[c]; ok {
		return a
	}
	return c
}

// ChainLabel is a chain's display name, or the stored value when unknown.
func ChainLabel(c string) string {
	if ci, ok := chains[NormChain(c)]; ok {
		return ci.Label
	}
	if strings.EqualFold(c, "evm") {
		return "Unknown EVM chain"
	}
	return c
}

var (
	base58Re = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
	evmRe    = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	suiRe    = regexp.MustCompile(`^0x[0-9a-fA-F]{1,64}(::[A-Za-z_][A-Za-z0-9_]*){2}$`)
	tonRe    = regexp.MustCompile(`^[EUk0][Qf][A-Za-z0-9_-]{46}$`)
)

// Shape says which family an address looks like: solana, evm, sui, ton, or
// "" when it looks like none.
func Shape(addr string) string {
	switch {
	case evmRe.MatchString(addr):
		return "evm"
	case suiRe.MatchString(addr):
		return "sui"
	case tonRe.MatchString(addr):
		return "ton"
	case base58Re.MatchString(addr):
		return "solana"
	}
	return ""
}

// TokenLinks are the direct links for a token address on a known chain:
// DexScreener by chain and address, each explorer, GeckoTerminal, and for
// Solana Birdeye, Jupiter and RugCheck. An unknown chain gets a DexScreener
// search by address, which lists every chain the address trades on.
func TokenLinks(chain, addr string) []Link {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	p := url.PathEscape(addr)
	ci, ok := chains[NormChain(chain)]
	if !ok {
		return keep([]Link{{Kind: "market", Label: "DexScreener", URL: "https://dexscreener.com/search?q=" + url.QueryEscape(addr),
			Note: "a search by address, since the chain is not recorded"}})
	}
	out := []Link{{Kind: "market", Label: "DexScreener", URL: "https://dexscreener.com/" + ci.Dex + "/" + p}}
	for _, e := range ci.Explorers {
		out = append(out, Link{Kind: "explorer", Label: e.Label, URL: strings.Replace(e.Token, "%s", p, 1)})
	}
	out = append(out, Link{Kind: "chart", Label: "GeckoTerminal", URL: "https://www.geckoterminal.com/" + ci.GT + "/tokens/" + p})
	if ci.Family == "solana" {
		out = append(out,
			Link{Kind: "market", Label: "Birdeye", URL: "https://birdeye.so/token/" + p + "?chain=solana"},
			Link{Kind: "market", Label: "Jupiter", URL: "https://jup.ag/tokens/" + p},
			Link{Kind: "data", Label: "RugCheck", URL: "https://rugcheck.xyz/tokens/" + p})
	}
	return keep(out)
}

// PairLinks are a pool's pages: DexScreener and GeckoTerminal by pair address.
func PairLinks(chain, pair string) []Link {
	ci, ok := chains[NormChain(chain)]
	if !ok || strings.TrimSpace(pair) == "" {
		return nil
	}
	p := url.PathEscape(strings.TrimSpace(pair))
	return keep([]Link{
		{Kind: "market", Label: "DexScreener pool", URL: "https://dexscreener.com/" + ci.Dex + "/" + p},
		{Kind: "chart", Label: "GeckoTerminal pool", URL: "https://www.geckoterminal.com/" + ci.GT + "/pools/" + p},
	})
}

// CoinLinks are the links for a CoinGecko id.
func CoinLinks(id string) []Link {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	return keep([]Link{{Kind: "data", Label: "CoinGecko", URL: "https://www.coingecko.com/en/coins/" + url.PathEscape(strings.ToLower(id))}})
}

// CoinMarketCapLinks is the coin's CoinMarketCap page for a known slug
// (https://coinmarketcap.com/currencies/{slug}/); none for an empty or
// malformed slug: Mandate never builds a search for it.
func CoinMarketCapLinks(slug string) []Link {
	u := cmc.CurrencyURL(strings.TrimSpace(slug))
	if u == "" {
		return nil
	}
	return keep([]Link{{Kind: "data", Label: "CoinMarketCap", URL: u}})
}

// SymbolSearch is DexScreener's search by symbol or name, the last resort.
func SymbolSearch(q string) []Link {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	return keep([]Link{{Kind: "market", Label: "DexScreener search", URL: "https://dexscreener.com/search?q=" + url.QueryEscape(q),
		Note: "a search by symbol, it may show other tokens or none"}})
}

// StockLinks are a stock's pages: SEC EDGAR (by CIK when stored, else by
// ticker, which EDGAR's company search also takes), Yahoo Finance, FMP and
// TradingView (with the exchange when stored).
func StockLinks(ticker, exchange, cik string) []Link {
	t := strings.ToUpper(strings.TrimSpace(ticker))
	if t == "" {
		return nil
	}
	edgar := Link{Kind: "filing", Label: "SEC EDGAR", URL: "https://www.sec.gov/cgi-bin/browse-edgar?action=getcompany&type=&dateb=&owner=include&count=40&CIK=" + url.QueryEscape(t),
		Note: "company search by ticker; US filers only"}
	if c := strings.TrimLeft(strings.TrimSpace(cik), "0"); c != "" && isDigits(c) {
		edgar = Link{Kind: "filing", Label: "SEC EDGAR", URL: "https://www.sec.gov/edgar/browse/?CIK=" + c, Note: "by CIK " + c}
	}
	tv := "https://www.tradingview.com/symbols/" + url.PathEscape(t) + "/"
	if ex := strings.ToUpper(strings.TrimSpace(exchange)); ex != "" && isAlnum(ex) {
		tv = "https://www.tradingview.com/symbols/" + url.PathEscape(ex+"-"+t) + "/"
	}
	return keep([]Link{
		edgar,
		{Kind: "quote", Label: "Yahoo Finance", URL: "https://finance.yahoo.com/quote/" + url.PathEscape(t)},
		{Kind: "quote", Label: "FMP", URL: "https://site.financialmodelingprep.com/financial-summary/" + url.PathEscape(t)},
		{Kind: "quote", Label: "TradingView", URL: tv},
	})
}

// ProtocolLinks is DefiLlama's protocol page for a slug.
func ProtocolLinks(slug string) []Link {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil
	}
	return keep([]Link{{Kind: "data", Label: "DefiLlama", URL: "https://defillama.com/protocol/" + url.PathEscape(strings.ToLower(slug))}})
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func isAlnum(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

// keep drops any link whose URL fails CleanURL; built links always pass,
// the check is the net under the builders.
func keep(ls []Link) []Link {
	out := ls[:0]
	for _, l := range ls {
		if u, ok := CleanURL(l.URL); ok {
			l.URL = u
			out = append(out, l)
		}
	}
	return out
}

// CleanURL validates a URL for serving: http or https only, a host with a
// dot, no credentials, no whitespace or control characters, at most 2048
// characters. A bare domain ("example.org/docs") gets https. ok is false for
// anything else (javascript:, data:, mailto:, a relative path).
func CleanURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 2048 {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", false
		}
	}
	if !strings.Contains(s, "://") {
		if strings.Contains(s, ":") && !strings.Contains(strings.SplitN(s, "/", 2)[0], ".") {
			return "", false // a scheme without slashes (javascript:, mailto:)
		}
		if strings.HasPrefix(s, "/") || strings.HasPrefix(s, ".") {
			return "", false
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if u.User != nil || host == "" || !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", false
	}
	for _, r := range host {
		if !(r == '.' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return "", false
		}
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	return u.String(), true
}
