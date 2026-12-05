// Package labels gives every find and every asset a few plain labels (the
// operator, 12 Oct 2026: "I want each discovered to have labels like meme,
// protocol, project"). The labels are derived by rules from what the feeds
// already store, with no AI: the find's kind, its DefiLlama category, its
// CoinGecko category tags, its name, symbol and address, and its
// DexScreener profile's own words. The Scout refines them when it reads the
// find (worker/worker/scout.py): its labels replace these when it returns
// any.
package labels

import (
	"regexp"
	"sort"
	"strings"
)

// The taxonomy, small and plain. The order is the order chips show in.
const (
	Meme       = "Meme"
	Protocol   = "Protocol"
	Project    = "Project"
	Layer1     = "Layer 1"
	Layer2     = "Layer 2"
	DeFi       = "DeFi"
	AI         = "AI"
	Privacy    = "Privacy"
	RWA        = "RWA"
	Gaming     = "Gaming"
	Stablecoin = "Stablecoin"
	Exchange   = "Exchange token"
	Stock      = "Stock"
)

// All is every label in chip order. Keep it in step with the worker's
// Label type (worker/worker/schemas) and the console's (#lib/labels).
var All = []string{Meme, Protocol, Project, Layer1, Layer2, DeFi, AI, Privacy, RWA, Gaming, Stablecoin, Exchange, Stock}

// Help says what each label means, for the console's tips.
var Help = map[string]string{
	Meme:       "A memecoin: its value is attention and community, not a product.",
	Protocol:   "A DeFi app with money locked in it (from DefiLlama).",
	Project:    "A project or infrastructure that builds something: code, a product, a network service.",
	Layer1:     "A base blockchain.",
	Layer2:     "A network built on top of a base blockchain.",
	DeFi:       "Decentralised finance: trading, lending, yield, derivatives.",
	AI:         "Artificial intelligence or AI agents.",
	Privacy:    "Private or anonymous payments and computation.",
	RWA:        "Real world assets brought on chain: treasuries, credit, property.",
	Gaming:     "Games and gaming platforms.",
	Stablecoin: "A coin pegged to a currency, or its issuer.",
	Exchange:   "The token of an exchange.",
	Stock:      "A company's shares, or a token that tracks them.",
}

var order = func() map[string]int {
	m := map[string]int{}
	for i, l := range All {
		m[strings.ToLower(l)] = i
	}
	return m
}()

// Normalise keeps known labels only (matched without case), once each, in
// chip order, and never returns nil.
func Normalise(xs []string) []string {
	seen := map[int]bool{}
	var idx []int
	for _, x := range xs {
		i, ok := order[strings.ToLower(strings.TrimSpace(x))]
		if !ok || seen[i] {
			continue
		}
		seen[i] = true
		idx = append(idx, i)
	}
	sort.Ints(idx)
	out := make([]string, 0, len(idx))
	for _, i := range idx {
		out = append(out, All[i])
	}
	return out
}

// CGCategory maps the CoinGecko categories the labels use to a label. The
// categories feed reads the largest coins of each into coin_categories.
var CGCategory = map[string]string{
	"meme-token":                 Meme,
	"layer-1":                    Layer1,
	"layer-2":                    Layer2,
	"decentralized-finance-defi": DeFi,
	"artificial-intelligence":    AI,
	"ai-agents":                  AI,
	"privacy-coins":              Privacy,
	"real-world-assets-rwa":      RWA,
	"gaming":                     Gaming,
	"stablecoins":                Stablecoin,
	"exchange-based-tokens":      Exchange,
	"tokenized-stock":            Stock,
	"infrastructure":             Project,
}

// CGTagCategories are CGCategory's keys, sorted.
func CGTagCategories() []string {
	out := make([]string, 0, len(CGCategory))
	for k := range CGCategory {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// llamaCategory maps a DefiLlama protocol category to labels beyond
// Protocol (which every protocol gets).
var llamaCategory = map[string][]string{
	"dexs": {DeFi}, "dexes": {DeFi}, "lending": {DeFi}, "yield": {DeFi}, "yield aggregator": {DeFi}, "derivatives": {DeFi},
	"liquid staking": {DeFi}, "liquid restaking": {DeFi}, "restaking": {DeFi}, "cdp": {DeFi, Stablecoin}, "options": {DeFi},
	"perps": {DeFi}, "insurance": {DeFi}, "launchpad": {DeFi}, "leveraged farming": {DeFi}, "synthetics": {DeFi},
	"basis trading": {DeFi}, "farm": {DeFi}, "staking pool": {DeFi}, "onchain capital allocator": {DeFi}, "dex aggregator": {DeFi},
	"stablecoin issuer": {Stablecoin}, "algo-stables": {Stablecoin, DeFi}, "rwa": {RWA}, "rwa lending": {RWA, DeFi},
	"gaming": {Gaming}, "nft marketplace": {Gaming}, "privacy": {Privacy}, "ai agents": {AI},
	"bridge": {Project}, "cross chain bridge": {Project}, "oracle": {Project}, "services": {Project}, "infrastructure": {Project},
	"chain": {Layer1}, "rollup": {Layer2}, "cex": {Exchange}, "memes": {Meme},
}

var stableSymbols = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`usdt usdc dai usde usds usdg pyusd fdusd tusd usdp gusd lusd frax crvusd gho rlusd usd0 usd1 eurc eurs susde`) {
		stableSymbols[s] = true
	}
}

// memeWords are whole words in a name or symbol that mark a memecoin.
var memeWords = map[string]bool{}

// memeRoots are strong enough to mark one inside a longer word.
var memeRoots = []string{"pepe", "doge", "shib", "wojak", "floki", "bonk", "meme", "frog", "kitty", "pup"}

func init() {
	for _, w := range strings.Fields(`dog dogs inu cat cats wif moon elon trump maga chad hamster ape apes monke monkey pnut goat fart
		based degen wen gm gn lol lmao pump rizz sigma skibidi baby mog popcat mew neiro`) {
		memeWords[w] = true
	}
}

var wordRe = regexp.MustCompile(`[a-z0-9]+`)

// descriptionRules match a DexScreener profile's own words.
var descriptionRules = []struct {
	re    *regexp.Regexp
	label string
}{
	{regexp.MustCompile(`\bmeme(coin|s)?\b|\bcommunity[- ](driven |owned )?token\b|\bfor the culture\b|\bno roadmap\b|\bdegens?\b`), Meme},
	{regexp.MustCompile(`\bai\b|\bartificial intelligence\b|\bai[- ]agents?\b|\bagentic\b|\bllm\b`), AI},
	{regexp.MustCompile(`\brwa\b|\breal[- ]world[- ]assets?\b|\btokeni[sz]ed (treasur|credit|real estate|gold)`), RWA},
	{regexp.MustCompile(`\bgam(e|es|ing)\b|\bplay[- ]to[- ]earn\b|\bp2e\b`), Gaming},
	{regexp.MustCompile(`\bprivacy\b|\bprivate (payments|transactions)\b|\bzero[- ]knowledge\b|\bzk[- ]?proofs?\b`), Privacy},
	{regexp.MustCompile(`\blayer[- ]?2\b|\brollup\b|\bl2\b`), Layer2},
	{regexp.MustCompile(`\blayer[- ]?1\b|\bl1 blockchain\b`), Layer1},
	{regexp.MustCompile(`\bdex\b|\blending\b|\byield\b|\bperps?\b|\bperpetuals?\b|\bliquid staking\b|\bdefi\b`), DeFi},
	{regexp.MustCompile(`\bstablecoin\b`), Stablecoin},
	{regexp.MustCompile(`\btokeni[sz]ed (stocks?|equit)`), Stock},
}

// Input is what the rules read about a find or an asset.
type Input struct {
	Kind        string // token, coin, protocol, stock
	Feeds       []string
	Chain       string
	Identifier  string
	Name        string
	Symbol      string
	Description string            // a DexScreener profile's own words
	Category    string            // a DefiLlama category
	CGTags      []string          // CoinGecko category ids (coin_categories)
	Links       map[string]string // website, twitter, github, ...
}

// Derive is the rule-based label set, in chip order.
func Derive(in Input) []string {
	var out []string
	add := func(ls ...string) { out = append(out, ls...) }
	kind := strings.ToLower(in.Kind)
	if kind == "stock" {
		return []string{Stock}
	}
	if kind == "protocol" {
		add(Protocol)
	}
	if ls, ok := llamaCategory[strings.ToLower(strings.TrimSpace(in.Category))]; ok {
		add(ls...)
	}
	for _, c := range in.CGTags {
		if l, ok := CGCategory[c]; ok {
			add(l)
		}
	}
	if stableSymbols[strings.ToLower(strings.TrimSpace(in.Symbol))] {
		add(Stablecoin)
	}
	if isMemeName(in.Name, in.Symbol) || isLaunchpadMint(in.Chain, in.Identifier) {
		add(Meme)
	}
	desc := strings.ToLower(in.Description)
	for _, r := range descriptionRules {
		if desc != "" && r.re.MatchString(desc) {
			add(r.label)
		}
	}
	got := Normalise(out)
	meme := false
	for _, l := range got {
		if l == Meme {
			meme = true
		}
	}
	// a token with code in the open that nothing marks as a memecoin is a project
	if !meme && kind != "protocol" && in.Links["github"] != "" {
		got = Normalise(append(got, Project))
	}
	return got
}

// isMemeName: a meme word in the name or symbol.
func isMemeName(name, symbol string) bool {
	text := strings.ToLower(name + " " + symbol)
	for _, w := range wordRe.FindAllString(text, -1) {
		if memeWords[w] {
			return true
		}
	}
	for _, r := range memeRoots {
		if strings.Contains(text, r) {
			return true
		}
	}
	return false
}

// isLaunchpadMint: a Solana mint address ending the way pump.fun's and
// letsbonk.fun's vanity mints do.
func isLaunchpadMint(chain, identifier string) bool {
	if !strings.EqualFold(chain, "solana") || len(identifier) < 32 {
		return false
	}
	return strings.HasSuffix(identifier, "pump") || strings.HasSuffix(identifier, "bonk")
}

// Merge is the Scout's refinement: its labels replace the rule labels when
// it returned any; otherwise the rule labels stay.
func Merge(rules, scout []string) []string {
	if s := Normalise(scout); len(s) > 0 {
		return s
	}
	return Normalise(rules)
}
