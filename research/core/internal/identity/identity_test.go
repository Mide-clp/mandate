package identity

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/tokens"
)

// Fictional addresses only: obviously fake mints and contracts.
const (
	fakeMint  = "FakeMint1111111111111111111111111111111111"
	fakeMint2 = "FakeMintTwo22222222222222222222222222222222"
	fakeEVM   = "0xfeedfacefeedfacefeedfacefeedfacefeedface"
	fakePair  = "FakePair3333333333333333333333333333333333"
)

func urls(ls []Link) map[string]string {
	m := map[string]string{}
	for _, l := range ls {
		m[l.Label] = l.URL
	}
	return m
}

func hasWarning(id Identity, code string) *Warning {
	for i := range id.Warnings {
		if id.Warnings[i].Code == code {
			return &id.Warnings[i]
		}
	}
	return nil
}

func TestTokenLinksPerChain(t *testing.T) {
	sol := urls(TokenLinks("solana", fakeMint))
	want := map[string]string{
		"DexScreener":   "https://dexscreener.com/solana/" + fakeMint,
		"Solscan":       "https://solscan.io/token/" + fakeMint,
		"GeckoTerminal": "https://www.geckoterminal.com/solana/tokens/" + fakeMint,
		"Birdeye":       "https://birdeye.so/token/" + fakeMint + "?chain=solana",
		"Jupiter":       "https://jup.ag/tokens/" + fakeMint,
		"RugCheck":      "https://rugcheck.xyz/tokens/" + fakeMint,
	}
	for k, v := range want {
		if sol[k] != v {
			t.Errorf("solana %s = %q, want %q", k, sol[k], v)
		}
	}
	cases := []struct{ chain, label, url string }{
		{"ethereum", "Etherscan", "https://etherscan.io/token/" + fakeEVM},
		{"eth", "Blockscout", "https://eth.blockscout.com/token/" + fakeEVM},
		{"base", "Basescan", "https://basescan.org/token/" + fakeEVM},
		{"base", "GeckoTerminal", "https://www.geckoterminal.com/base/tokens/" + fakeEVM},
		{"arbitrum", "Arbiscan", "https://arbiscan.io/token/" + fakeEVM},
		{"bnb", "BscScan", "https://bscscan.com/token/" + fakeEVM},
		{"bsc", "DexScreener", "https://dexscreener.com/bsc/" + fakeEVM},
		{"polygon", "GeckoTerminal", "https://www.geckoterminal.com/polygon_pos/tokens/" + fakeEVM},
		{"robinhood", "Blockscout", "https://robinhoodchain.blockscout.com/token/" + fakeEVM},
		{"Robinhood Chain", "DexScreener", "https://dexscreener.com/robinhood/" + fakeEVM},
	}
	for _, c := range cases {
		if got := urls(TokenLinks(c.chain, fakeEVM))[c.label]; got != c.url {
			t.Errorf("%s %s = %q, want %q", c.chain, c.label, got, c.url)
		}
	}
	if _, ok := urls(TokenLinks("ethereum", fakeEVM))["Birdeye"]; ok {
		t.Error("Birdeye is a Solana link only")
	}
	// An unknown chain searches by address instead of guessing a chain path.
	unk := TokenLinks("evm", fakeEVM)
	if len(unk) != 1 || unk[0].URL != "https://dexscreener.com/search?q="+fakeEVM || unk[0].Note == "" {
		t.Errorf("unknown chain links = %+v", unk)
	}
	// Pools.
	pl := urls(PairLinks("solana", fakePair))
	if pl["DexScreener pool"] != "https://dexscreener.com/solana/"+fakePair || pl["GeckoTerminal pool"] != "https://www.geckoterminal.com/solana/pools/"+fakePair {
		t.Errorf("pair links = %v", pl)
	}
	// A path character in an address is escaped, never a second path.
	for _, l := range TokenLinks("solana", "abc/../../x") {
		if strings.Contains(l.URL, "/../") {
			t.Errorf("unescaped path in %s", l.URL)
		}
	}
}

func TestCleanURL(t *testing.T) {
	good := map[string]string{
		"https://example.org":          "https://example.org",
		"HTTPS://Example.ORG/Docs":     "https://example.org/Docs",
		"http://example.org/a?b=1":     "http://example.org/a?b=1",
		"example.org/whitepaper":       "https://example.org/whitepaper",
		" https://t.me/example_chan  ": "https://t.me/example_chan",
	}
	for in, want := range good {
		got, ok := CleanURL(in)
		if !ok || got != want {
			t.Errorf("CleanURL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	bad := []string{"", "javascript:alert(1)", "JavaScript:alert(1)", "data:text/html,hi", "mailto:someone@example.org",
		"ftp://example.org/file", "/relative/path", "./x", "https://user:pass@example.org", "https://localhost/x",
		"https://exa mple.org", "https://example.org/a b", "https://example.org/\x00", "https://", "file:///etc/passwd",
		"https://" + strings.Repeat("a", 2050) + ".org", "vbscript:msgbox", "https://example_bad.org"}
	for _, in := range bad {
		if got, ok := CleanURL(in); ok {
			t.Errorf("CleanURL(%q) accepted as %q", in, got)
		}
	}
}

func gateJSON(t *testing.T, pair, dex string, liq float64, program string) json.RawMessage {
	t.Helper()
	ex := func(m map[string]any) string { b, _ := json.Marshal(m); return string(b) }
	v := map[string]any{"hard": map[string]any{
		"liquidity_usd":        map[string]any{"excerpt": ex(map[string]any{"dex": dex, "pair": pair, "liquidity_usd": liq})},
		"token2022_extensions": map[string]any{"excerpt": ex(map[string]any{"program": program, "extensions": []string{}})},
	}, "soft": map[string]any{}}
	b, _ := json.Marshal(v)
	return b
}

func TestMandateFoundSolanaToken(t *testing.T) {
	seen := time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC)
	gateAt := seen.Add(time.Hour)
	in := Input{
		Subject: Subject{ID: "s1", Kind: "token", Chain: "solana", Identifier: fakeMint, Name: "Example Dog", Symbol: "exdog", CreatedAt: seen},
		Candidates: []Candidate{{ID: "c1", Feed: "dexscreener", Chain: "solana", Identifier: fakeMint, Feeds: []string{"dexscreener"},
			FirstSeen: seen, SeenCount: 3, URL: "https://dexscreener.com/solana/" + fakeMint,
			Links: map[string]string{"twitter": "https://twitter.com/exampledog", "website": "https://exampledog.example/",
				"telegram": "https://t.me/exampledog", "bad": "javascript:alert(1)"},
			Gate: gateJSON(t, fakePair, "raydium", 52000, splToken), GateAt: &gateAt}},
		Sources: []Source{
			{URL: "https://x.com/exampledog/status/123", Reliability: "official", Role: "project", At: seen.Add(48 * time.Hour)},
			{URL: "https://exampledog.example/about", Reliability: "official", Role: "narrative", At: seen.Add(48 * time.Hour)},
			{URL: "https://github.com/exampledog/contracts/tree/main", Reliability: "primary", Role: "project", At: seen.Add(48 * time.Hour)},
			{URL: "https://x.com/someinfluencer/status/9", Reliability: "social", Role: "narrative", At: seen},
			{URL: "https://docs.exampledog.example/tokenomics", Reliability: "official", Role: "project", At: seen},
			{URL: "javascript:alert(1)", Reliability: "official", Role: "project", At: seen},
		},
		Lists:      []OnList{{ListID: "l1", List: "Mandate picks", Owner: "mandate", AddedAt: seen.Add(72 * time.Hour), AddedBy: "mandate"}},
		FirstPrice: &PricePoint{Price: 0.0012, Source: "dexscreener", At: seen.Add(2 * time.Hour)},
		Research:   Research{ReportID: "r1", ReportAt: ptrT(seen.Add(50 * time.Hour)), BundleID: "b1", BundleStatus: "done", BundleAt: ptrT(seen.Add(46 * time.Hour)), BundleDone: ptrT(seen.Add(51 * time.Hour))},
	}
	id := Build(in)
	if id.Address != fakeMint || id.AddressSource == "" || !id.ChainKnown || id.ChainLabel != "Solana" || id.Symbol != "EXDOG" {
		t.Fatalf("identity = %+v", id)
	}
	if id.Standard != "SPL Token" {
		t.Errorf("standard = %q", id.Standard)
	}
	if len(id.Pairs) != 1 || id.Pairs[0].Address != fakePair || id.Pairs[0].Dex != "raydium" || *id.Pairs[0].LiquidityUSD != 52000 || len(id.Pairs[0].Links) != 2 {
		t.Errorf("pairs = %+v", id.Pairs)
	}
	if urls(id.Direct)["Solscan"] == "" {
		t.Error("no Solscan link")
	}
	// Project links: deduplicated, canonical, each with every source.
	byURL := map[string]Link{}
	for _, l := range id.Project {
		byURL[l.URL] = l
		if !strings.HasPrefix(l.URL, "https://") {
			t.Errorf("unsafe project URL %q", l.URL)
		}
	}
	x, ok := byURL["https://x.com/exampledog"]
	if !ok || len(x.Sources) != 2 || x.Sources[0] != "DexScreener listing" || !strings.HasPrefix(x.Sources[1], "research, project role") {
		t.Errorf("x link = %+v (all %v)", x, id.Project)
	}
	if w, ok := byURL["https://exampledog.example"]; !ok || len(w.Sources) != 2 {
		t.Errorf("website = %+v", w)
	}
	if g, ok := byURL["https://github.com/exampledog/contracts"]; !ok || g.Kind != "github" {
		t.Errorf("github = %+v", g)
	}
	if d, ok := byURL["https://docs.exampledog.example/tokenomics"]; !ok || d.Kind != "docs" {
		t.Errorf("docs = %+v", d)
	}
	if _, ok := byURL["https://x.com/someinfluencer"]; ok {
		t.Error("a social source quoting another account became a project link")
	}
	if id.Project[0].Kind != "website" {
		t.Errorf("website should lead, got %s", id.Project[0].Kind)
	}
	p := id.Provenance
	if p.FoundBy != "mandate" || p.Feed != "dexscreener" || p.FeedLabel == "" || p.FirstSeen == nil || !p.FirstSeen.Equal(seen) || p.SeenCount != 3 {
		t.Errorf("provenance = %+v", p)
	}
	if p.FirstLiquidity == nil || *p.FirstLiquidity != 52000 || p.FirstPrice == nil || *p.FirstPrice != 0.0012 {
		t.Errorf("first price and liquidity = %+v", p)
	}
	if p.ReportID != "r1" || p.DeepDiveID != "b1" || p.LastResearched == nil || !p.LastResearched.Equal(seen.Add(51*time.Hour)) {
		t.Errorf("research = %+v", p)
	}
	if p.ListingURL != "https://dexscreener.com/solana/"+fakeMint {
		t.Errorf("listing = %q", p.ListingURL)
	}
	if len(id.Warnings) != 0 {
		t.Errorf("unexpected warnings %+v", id.Warnings)
	}
}

func ptrT(t time.Time) *time.Time { return &t }

func TestAmbiguousIdentity(t *testing.T) {
	// No address stored at all.
	id := Build(Input{Subject: Subject{ID: "s", Kind: "token", Chain: "solana", Name: "Nameless", Symbol: "NML"}})
	if w := hasWarning(id, "no_address"); w == nil || w.Level != "caution" || id.Address != "" {
		t.Errorf("no address: %+v", id)
	}
	// An EVM address on an unrecorded chain.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "token", Chain: "evm", Identifier: fakeEVM, Symbol: "AMB"}})
	if hasWarning(id, "chain_unknown") == nil || id.ChainKnown || len(id.Direct) != 1 || !strings.Contains(id.Direct[0].URL, "search?q=") {
		t.Errorf("unknown chain: %+v", id)
	}
	if !strings.Contains(hasWarning(id, "chain_unknown").Text, "EVM") {
		t.Error("the warning should say it is only known to be EVM")
	}
	// An address that does not fit its chain.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "token", Chain: "solana", Identifier: fakeEVM}})
	if hasWarning(id, "address_shape") == nil {
		t.Errorf("wrong shape: %+v", id.Warnings)
	}
	// The same symbol on several chains.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "token", Chain: "solana", Identifier: fakeMint, Symbol: "TWIN"},
		Twins: []Twin{{SubjectID: "t1", Kind: "token", Chain: "base", Identifier: fakeEVM, Name: "Twin on Base"},
			{SubjectID: "t2", Kind: "coin", Identifier: "twin-coin", Name: "Twin coin"}}})
	w := hasWarning(id, "same_symbol")
	if w == nil || len(id.SameSymbol) != 2 || !strings.Contains(w.Text, "Base 0xfeed...face") || !strings.Contains(w.Text, "2 other assets") {
		t.Errorf("same symbol: %+v %+v", w, id.SameSymbol)
	}
	// A coin whose mint was only matched by a symbol search: never the address.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin", Symbol: "EXC"},
		Token: &Resolution{Mint: fakeMint, Source: "dexscreener", Confidence: 0.5,
			Alternatives: []tokens.Alternative{{Mint: fakeMint2, Symbol: "EXC", LiquidityUSD: 12000}}}})
	if id.Address != "" {
		t.Fatalf("a guessed mint was served as the address: %q", id.Address)
	}
	if len(id.Unconfirmed) != 2 || id.Unconfirmed[0].Address != fakeMint || *id.Unconfirmed[0].Confidence != 0.5 {
		t.Errorf("unconfirmed = %+v", id.Unconfirmed)
	}
	if hasWarning(id, "unconfirmed_mint") == nil || hasWarning(id, "alternatives") == nil {
		t.Errorf("warnings = %+v", id.Warnings)
	}
	if urls(id.Direct)["CoinGecko"] != "https://www.coingecko.com/en/coins/example-coin" {
		t.Errorf("coingecko link = %v", urls(id.Direct))
	}
	if w := hasWarning(id, "no_address"); w == nil || w.Level != "note" {
		t.Errorf("a coin with a CoinGecko id gets a note, not a caution: %+v", w)
	}
	// The same coin with a confirmed mint and its home not read yet: the
	// mint is listed apart, never the address, and the chain is not known
	// (it is what made every coin read Solana, 15 Oct 2026).
	id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin", Symbol: "EXC"},
		Token: &Resolution{Mint: fakeMint, Source: "coingecko", Confidence: 0.9}})
	if id.Address != "" || id.Chain == "solana" || id.Place == nil || id.Place.Label != "Chain not known" {
		t.Errorf("confirmed mint, home not known: %+v", id)
	}
	if len(id.Unconfirmed) != 1 || id.Unconfirmed[0].Address != fakeMint || !strings.Contains(id.Unconfirmed[0].Why, "not known yet") {
		t.Errorf("unconfirmed = %+v", id.Unconfirmed)
	}
	if hasWarning(id, "unconfirmed_mint") != nil {
		t.Errorf("warnings = %+v", id.Warnings)
	}
	// Its home is Solana: the mint is the address, with Solana links.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin", Symbol: "EXC"},
		Token: &Resolution{Mint: fakeMint, Source: "coingecko", Confidence: 0.9, HomeChain: "solana", HomeAddress: fakeMint, Native: &no}})
	if id.Address != fakeMint || id.Chain != "solana" || id.ChainLabel != "Solana" || urls(id.Direct)["Solscan"] == "" || len(id.Unconfirmed) != 0 {
		t.Errorf("solana home: %+v", id)
	}
	if hasWarning(id, "unconfirmed_mint") != nil || hasWarning(id, "no_address") != nil {
		t.Errorf("warnings = %+v", id.Warnings)
	}
	// Its home is Ethereum with a bridged copy on Solana: the Ethereum
	// contract is the address, Etherscan the explorer, the mint apart.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin", Symbol: "EXC"},
		Token: &Resolution{Mint: fakeMint, Source: "coingecko", Confidence: 0.9, HomeChain: "ethereum", HomeAddress: fakeEVM, Native: &no}})
	if id.Address != fakeEVM || id.Chain != "ethereum" || urls(id.Direct)["Etherscan"] == "" || urls(id.Direct)["Solscan"] != "" {
		t.Errorf("ethereum home: %+v", id)
	}
	if len(id.Unconfirmed) != 1 || !strings.Contains(id.Unconfirmed[0].Why, "bridged") {
		t.Errorf("the Solana copy: %+v", id.Unconfirmed)
	}
	// A protocol on Ethereum never shows a Solana mint as its address.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "protocol", Chain: "ethereum", Identifier: "example-protocol"},
		Token: &Resolution{Mint: fakeMint, CoinGeckoID: "example-coin", Source: "coingecko", Confidence: 0.9}})
	if id.Address != "" || id.ChainLabel != "Ethereum" {
		t.Errorf("protocol on ethereum: %+v", id)
	}
	// A layer 1 coin says so.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "bitcoin", Symbol: "BTC"}})
	if id.Address != "" || id.ChainLabel != "Native coin of Bitcoin" || id.Place == nil || !id.Place.Native {
		t.Errorf("native: %+v", id)
	}
}

var no = false

func TestStockIdentity(t *testing.T) {
	id := Build(Input{Subject: Subject{ID: "s", Kind: "stock", Identifier: "exmp", Symbol: "EXMP", Name: "Example Corp"}})
	if id.Ticker != "EXMP" || id.Address != "" {
		t.Fatalf("stock = %+v", id)
	}
	u := urls(id.Direct)
	if !strings.HasPrefix(u["SEC EDGAR"], "https://www.sec.gov/cgi-bin/browse-edgar?") || !strings.Contains(u["SEC EDGAR"], "CIK=EXMP") {
		t.Errorf("edgar = %q", u["SEC EDGAR"])
	}
	if u["Yahoo Finance"] != "https://finance.yahoo.com/quote/EXMP" || u["FMP"] != "https://site.financialmodelingprep.com/financial-summary/EXMP" {
		t.Errorf("quotes = %v", u)
	}
	if hasWarning(id, "no_exchange") == nil {
		t.Error("an unrecorded exchange should be said")
	}
	// With the exchange and CIK stored.
	id = Build(Input{Subject: Subject{ID: "s", Kind: "stock", Identifier: "EXMP", Meta: map[string]any{"exchange": "NASDAQ", "cik": "0000123456"}}})
	u = urls(id.Direct)
	if u["SEC EDGAR"] != "https://www.sec.gov/edgar/browse/?CIK=123456" || u["TradingView"] != "https://www.tradingview.com/symbols/NASDAQ-EXMP/" {
		t.Errorf("with exchange and cik = %v", u)
	}
	if id.Exchange != "NASDAQ" || id.CIK != "0000123456" || hasWarning(id, "no_exchange") != nil {
		t.Errorf("stock = %+v", id)
	}
	if len(id.SameSymbol) != 0 {
		t.Error("stocks have no symbol twins")
	}
}

func TestProtocolFromDefiLlama(t *testing.T) {
	id := Build(Input{Subject: Subject{ID: "s", Kind: "protocol", Identifier: "example-dex", Name: "Example DEX", Symbol: "EXD"},
		Candidates: []Candidate{{Feed: "defillama", Identifier: "example-dex", URL: "https://exampledex.example",
			Links: map[string]string{"website": "https://exampledex.example", "twitter": "https://x.com/exampledex",
				"github": "https://github.com/exampledex", "coingecko": "https://www.coingecko.com/en/coins/example-dex-token"}}}})
	u := urls(id.Direct)
	if u["DefiLlama"] != "https://defillama.com/protocol/example-dex" || u["CoinGecko"] != "https://www.coingecko.com/en/coins/example-dex-token" {
		t.Errorf("direct = %v", u)
	}
	if id.CoinGeckoID != "example-dex-token" {
		t.Errorf("coingecko id = %q", id.CoinGeckoID)
	}
	if len(id.Project) != 3 {
		t.Errorf("project = %+v", id.Project)
	}
	for _, l := range id.Project {
		if strings.Contains(l.URL, "coingecko") {
			t.Error("CoinGecko is a direct link, not a project link")
		}
	}
}

func TestClassify(t *testing.T) {
	cases := map[string][2]string{
		"https://twitter.com/Example/status/1": {"x", "https://x.com/Example"},
		"https://x.com/i/web/status/1":         {"", ""},
		"https://t.me/s/examplechan":           {"telegram", "https://t.me/examplechan"},
		"https://discord.com/invite/abc":       {"discord", "https://discord.gg/abc"},
		"https://github.com/org/repo.git":      {"github", "https://github.com/org/repo"},
		"https://example.gitbook.io/x":         {"docs", "https://example.gitbook.io/x"},
		"https://dexscreener.com/solana/x":     {"", ""},
		"https://www.example.org/blog/post":    {"website", "https://www.example.org"},
	}
	for in, want := range cases {
		k, c := classify(in)
		if k != want[0] || c != want[1] {
			t.Errorf("classify(%q) = %q %q, want %q %q", in, k, c, want[0], want[1])
		}
	}
}

// CoinMarketCap sits beside CoinGecko when the match found its slug, and
// is absent otherwise: no search is ever built for it.
func TestCoinMarketCapLink(t *testing.T) {
	id := Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin", Symbol: "EXC"},
		Token: &Resolution{CoinGeckoID: "example-coin", Source: "coingecko", CMCSlug: "example-coin-cmc"}})
	labels := make([]string, 0, len(id.Direct))
	for _, l := range id.Direct {
		labels = append(labels, l.Label)
	}
	got := strings.Join(labels, ",")
	if !strings.Contains(got, "CoinGecko,CoinMarketCap") {
		t.Fatalf("order: %s", got)
	}
	if u := urls(id.Direct)["CoinMarketCap"]; u != "https://coinmarketcap.com/currencies/example-coin-cmc/" {
		t.Fatalf("url: %q", u)
	}
	if id.CoinMarketCapSlug != "example-coin-cmc" {
		t.Fatalf("slug: %q", id.CoinMarketCapSlug)
	}
	// a token by address: CoinMarketCap after the DexScreener and explorer links
	id = Build(Input{Subject: Subject{ID: "s", Kind: "token", Chain: "solana", Identifier: fakeMint, Symbol: "FAKE"},
		Token: &Resolution{Source: "identity", CMCSlug: "fake-token"}})
	if u := urls(id.Direct); u["CoinMarketCap"] == "" || u["DexScreener"] == "" {
		t.Fatalf("token links: %v", u)
	}
	for _, slug := range []string{"", "Bad Slug", "javascript:alert(1)", "../x"} {
		id = Build(Input{Subject: Subject{ID: "s", Kind: "coin", Identifier: "example-coin"}, Token: &Resolution{CMCSlug: slug}})
		if _, ok := urls(id.Direct)["CoinMarketCap"]; ok || id.CoinMarketCapSlug != "" {
			t.Fatalf("slug %q gave a link", slug)
		}
	}
	if len(CoinMarketCapLinks("")) != 0 {
		t.Fatal("no slug, no link")
	}
}
