package identity

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/tokens"
)

// Identity is what GET /api/subjects/{id}/identity answers.
type Identity struct {
	SubjectID string `json:"subject_id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Symbol    string `json:"symbol"`
	// Chain as stored, its display label, and whether Mandate knows the
	// chain well enough to build chain links (an "evm" chain is not).
	Chain      string `json:"chain"`
	ChainLabel string `json:"chain_label"`
	ChainKnown bool   `json:"chain_known"`
	// Address is the confirmed contract or mint address, in full: the
	// subject's own identifier for a token, or the resolver's mint at or
	// above the trading floor. Empty when none is confirmed; a guess is
	// never put here (see Unconfirmed).
	Address       string `json:"address"`
	AddressSource string `json:"address_source,omitempty"`
	// Standard is the token program when the gate read it (SPL Token,
	// Token-2022); empty when not known.
	Standard    string `json:"standard,omitempty"`
	CoinGeckoID string `json:"coingecko_id,omitempty"`
	// CoinMarketCapSlug is the slug the CoinMarketCap match found (migration
	// 0048); the CoinMarketCap link is served only when it is known.
	CoinMarketCapSlug string `json:"coinmarketcap_slug,omitempty"`
	// A stock: its ticker, and the exchange and CIK when stored.
	Ticker   string `json:"ticker,omitempty"`
	Exchange string `json:"exchange,omitempty"`
	CIK      string `json:"cik,omitempty"`
	// Identifier is the stored identifier (a CoinGecko id, a DefiLlama
	// slug, a ticker) when it is not an address.
	Identifier string `json:"identifier,omitempty"`
	// Place is where it lives, as the cards print it (place.go); nil for a
	// stock, a currency or cash.
	Place *Place `json:"place,omitempty"`

	Pairs       []Pair        `json:"pairs"`
	Direct      []Link        `json:"direct"`
	Project     []Link        `json:"project"`
	Unconfirmed []Unconfirmed `json:"unconfirmed"`
	SameSymbol  []Twin        `json:"same_symbol"`
	Provenance  Provenance    `json:"provenance"`
	Warnings    []Warning     `json:"warnings"`
}

// Pair is one pool the gate read on DexScreener.
type Pair struct {
	Address      string     `json:"address"`
	Dex          string     `json:"dex,omitempty"`
	Chain        string     `json:"chain"`
	LiquidityUSD *float64   `json:"liquidity_usd"`
	SeenAt       *time.Time `json:"seen_at"`
	Links        []Link     `json:"links"`
}

// Unconfirmed is an address Mandate has not confirmed belongs to this
// asset: a search match, an alternative the resolver found, or another
// listing linked to it.
type Unconfirmed struct {
	Address      string   `json:"address"`
	Chain        string   `json:"chain"`
	Why          string   `json:"why"`
	Confidence   *float64 `json:"confidence,omitempty"`
	LiquidityUSD *float64 `json:"liquidity_usd,omitempty"`
	Links        []Link   `json:"links"`
}

// Twin is another asset in Mandate with the same symbol.
type Twin struct {
	SubjectID  string `json:"subject_id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Chain      string `json:"chain"`
	Identifier string `json:"identifier"`
}

// Warning says plainly why the identity may be wrong. Level is caution
// (check before acting) or note (worth knowing).
type Warning struct {
	Code  string `json:"code"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Provenance is where the asset came from and what research has run.
type Provenance struct {
	// FoundBy: Mandate (a feed found it), you (you added it), or unknown.
	FoundBy    string     `json:"found_by"`
	Feed       string     `json:"feed,omitempty"`
	FeedLabel  string     `json:"feed_label,omitempty"`
	Feeds      []string   `json:"feeds"`
	FirstSeen  *time.Time `json:"first_seen"`
	SeenCount  int        `json:"seen_count"`
	ListingURL string     `json:"listing_url,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	Lists      []OnList   `json:"lists"`
	// The first stored price and pool money, and where they came from.
	FirstPrice       *float64   `json:"first_price_usd"`
	FirstPriceAt     *time.Time `json:"first_price_at"`
	FirstPriceSource string     `json:"first_price_source,omitempty"`
	FirstLiquidity   *float64   `json:"first_liquidity_usd"`
	FirstLiquidityAt *time.Time `json:"first_liquidity_at"`
	// Research: the newest report and deep dive, and when it was last
	// researched (the later of the report and a finished deep dive).
	ReportID       string     `json:"report_id,omitempty"`
	ReportAt       *time.Time `json:"report_at"`
	DeepDiveID     string     `json:"deep_dive_id,omitempty"`
	DeepDiveAt     *time.Time `json:"deep_dive_at"`
	DeepDiveStatus string     `json:"deep_dive_status,omitempty"`
	LastResearched *time.Time `json:"last_researched"`
}

// OnList is one watchlist the asset is on.
type OnList struct {
	ListID     string    `json:"list_id"`
	List       string    `json:"list"`
	Owner      string    `json:"owner"`
	AddedAt    time.Time `json:"added_at"`
	AddedBy    string    `json:"added_by"`
	EntryPrice *float64  `json:"entry_price"`
}

// ---- input, as the loader reads it

// Subject is the subjects row.
type Subject struct {
	ID, Kind, Chain, Identifier, Name, Symbol, URL, Status string
	CreatedAt                                              time.Time
	Meta                                                   map[string]any
}

// Candidate is one candidates row linked to the subject.
type Candidate struct {
	ID, Feed, Chain, Identifier, Symbol, Name, URL string
	Feeds                                          []string
	FirstSeen                                      time.Time
	SeenCount                                      int
	Signals                                        map[string]float64
	Links                                          map[string]string
	Gate                                           json.RawMessage
	GateAt                                         *time.Time
}

// Resolution is the subject_tokens row.
type Resolution struct {
	Mint, CoinGeckoID, Source, Note string
	Confidence                      float64
	Alternatives                    []tokens.Alternative
	// The home platform (migration 0044): the chain the coin or the
	// protocol's token is issued on and its address there, or Native for a
	// layer 1's own coin; empty and nil when not known.
	HomeChain, HomeAddress, HomeSource string
	Native                             *bool
	// CMCSlug is the CoinMarketCap slug (migration 0048), "" when not matched.
	CMCSlug string
}

// Source is one research evidence URL.
type Source struct {
	URL, Reliability, Role string
	At                     time.Time
}

// PricePoint is the first stored price.
type PricePoint struct {
	Price     float64
	Liquidity *float64
	Source    string
	At        time.Time
}

// Research is the newest report and deep dive.
type Research struct {
	ReportID     string
	ReportAt     *time.Time
	BundleID     string
	BundleStatus string
	BundleAt     *time.Time
	BundleDone   *time.Time
}

// Input is everything Build reads.
type Input struct {
	Subject    Subject
	Candidates []Candidate
	Token      *Resolution
	Sources    []Source
	Lists      []OnList
	FirstPrice *PricePoint
	Research   Research
	Twins      []Twin
}

// FeedLabel names a feed for people.
func FeedLabel(f string) string {
	switch f {
	case "dexscreener":
		return "DexScreener new and boosted tokens"
	case "coingecko":
		return "CoinGecko trending"
	case "defillama":
		return "DefiLlama protocols"
	case "mispricing":
		return "the mispricing check"
	case "theme":
		return "a theme Mandate found"
	case "":
		return ""
	}
	return f
}

func feedSource(c Candidate) string {
	switch c.Feed {
	case "dexscreener":
		return "DexScreener listing"
	case "coingecko":
		return "CoinGecko listing"
	case "defillama":
		return "DefiLlama listing"
	}
	return FeedLabel(c.Feed) + " listing"
}

const (
	splToken  = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	token2022 = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
)

// gateVerdict is the part of candidates.gate_result read here.
type gateVerdict struct {
	Hard map[string]gateResult `json:"hard"`
	Soft map[string]gateResult `json:"soft"`
}

type gateResult struct {
	Excerpt string `json:"excerpt"`
}

func (g gateVerdict) excerpt(name string) map[string]any {
	r, ok := g.Hard[name]
	if !ok {
		r, ok = g.Soft[name]
	}
	if !ok || r.Excerpt == "" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(r.Excerpt), &m) != nil {
		return nil
	}
	return m
}

func str(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func num(m map[string]any, k string) *float64 {
	if v, ok := m[k].(float64); ok {
		return &v
	}
	return nil
}

func day(t time.Time) string { return t.UTC().Format("2 Jan 2006") }

func shortAddr(a string) string {
	if len(a) <= 14 {
		return a
	}
	return a[:6] + "..." + a[len(a)-4:]
}

// Build assembles the identity from what the loader read. It is pure, so
// the link building, the URL checks and the warnings are tested without a
// database.
func Build(in Input) Identity {
	s := in.Subject
	id := Identity{SubjectID: s.ID, Kind: s.Kind, Name: s.Name, Symbol: strings.ToUpper(s.Symbol), Chain: s.Chain,
		Pairs: []Pair{}, Direct: []Link{}, Project: []Link{}, Unconfirmed: []Unconfirmed{}, SameSymbol: []Twin{}, Warnings: []Warning{}}
	if id.Symbol == "" {
		for _, c := range in.Candidates {
			if c.Symbol != "" {
				id.Symbol = strings.ToUpper(c.Symbol)
				break
			}
		}
	}
	if id.Name == "" {
		for _, c := range in.Candidates {
			if c.Name != "" {
				id.Name = c.Name
				break
			}
		}
	}
	warn := func(code, level, text string) { id.Warnings = append(id.Warnings, Warning{code, level, text}) }
	ident := strings.TrimSpace(s.Identifier)
	chain := NormChain(s.Chain)
	_, id.ChainKnown = chains[chain]
	id.ChainLabel = ChainLabel(s.Chain)
	gates := make([]gateVerdict, len(in.Candidates))
	for i, c := range in.Candidates {
		_ = json.Unmarshal(c.Gate, &gates[i])
	}

	project := newProjectSet()
	switch s.Kind {
	case "stock":
		id.Ticker = strings.ToUpper(ident)
		id.Exchange = metaStr(s.Meta, "exchange")
		if id.Exchange == "" {
			id.Exchange = equity.ExchangeName(s.Chain)
		}
		id.CIK = metaStr(s.Meta, "cik")
		// a stock's chain is its listing's MIC (migration 0036): say the exchange
		if id.Exchange != "" {
			id.ChainLabel = id.Exchange
		}
		id.Direct = append(id.Direct, StockLinks(id.Ticker, id.Exchange, id.CIK)...)
		if id.Ticker == "" {
			warn("no_ticker", "caution", "No ticker is stored for it, so none of the links below can be built.")
		} else if id.Exchange == "" {
			warn("no_exchange", "note", fmt.Sprintf("Its exchange is not recorded. %s may name a different company on another exchange; check the company name on the quote page.", id.Ticker))
		}
	case "fx", "cash":
		id.Identifier = ident
	default:
		// A token stored with no chain or only "evm": the resolver's lookup
		// names it when it could (one chain only), never a guess.
		if t := in.Token; t != nil && (chain == "" || chain == "evm") && t.HomeChain != "" && s.Kind != "coin" && s.Kind != "protocol" {
			chain = Platform(t.HomeChain)
			id.Chain, id.ChainLabel = chain, ChainLabel(chain)
			_, id.ChainKnown = chains[chain]
		}
		cryptoIdentity(&id, in, chain, ident, gates, warn)
	}

	// Project links: the asset's own url, each listing's links, then research.
	if s.URL != "" {
		project.add(s.URL, "website", "the asset record")
	}
	for _, c := range in.Candidates {
		src := feedSource(c)
		keys := make([]string, 0, len(c.Links))
		for k := range c.Links {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.EqualFold(k, "coingecko") {
				continue
			}
			project.add(c.Links[k], listingKind(k), src)
		}
		if c.Feed == "defillama" && c.URL != "" {
			project.add(c.URL, "website", src)
		}
	}
	for _, e := range in.Sources {
		clean, ok := CleanURL(e.URL)
		if !ok {
			continue
		}
		kind, _ := classify(clean)
		rel := strings.ToLower(e.Reliability)
		// Only what the project says about itself, and repositories (primary):
		// a narrative source quoting someone else's X post is not the
		// project's account.
		if rel != "official" && !(kind == "github" && rel == "primary") {
			continue
		}
		role := e.Role
		if role == "" {
			role = "research"
		}
		project.add(clean, "", fmt.Sprintf("research, %s role, %s", role, day(e.At)))
	}
	id.Project = project.links()

	id.Provenance = provenance(in)
	if len(id.Direct) == 0 && len(id.Project) == 0 && s.Kind != "fx" && s.Kind != "cash" {
		warn("no_links", "caution", "Nothing stored is enough to build a link to it. Search by name, and check the match before acting.")
	}
	return id
}

func metaStr(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return fmt.Sprintf("%.0f", v)
	}
	return ""
}

// cryptoIdentity fills the address, chain links, pools, unconfirmed
// addresses and the ambiguity warnings for a token, coin or protocol.
func cryptoIdentity(id *Identity, in Input, chain, ident string, gates []gateVerdict, warn func(code, level, text string)) {
	s := in.Subject
	shape := Shape(ident)
	isAddr := shape != ""
	switch {
	case s.Kind == "token" || (isAddr && s.Kind != "coin" && s.Kind != "protocol"):
		if ident == "" {
			warn("no_address", "caution", "No contract address is stored for this token. Any match by symbol may be a different token; check before acting.")
			break
		}
		id.Address, id.AddressSource = ident, "the asset record"
		if !id.ChainKnown {
			if chain == "" || chain == "evm" {
				warn("chain_unknown", "caution", fmt.Sprintf("The chain is not recorded%s. The same address can be a different token on another chain; the DexScreener link searches every chain.",
					map[bool]string{true: " (only that it is an EVM address)", false: ""}[shape == "evm"]))
			} else {
				warn("chain_unmapped", "note", fmt.Sprintf("Mandate has no links for the chain %q; the DexScreener link searches by address.", s.Chain))
			}
		} else if fam := chains[chain].Family; fam != shape && !(fam == "sui" && shape == "evm") {
			warn("address_shape", "caution", fmt.Sprintf("The stored address does not look like a %s address. Check it on the explorer before acting.", chains[chain].Label))
		}
		id.Direct = append(id.Direct, TokenLinks(chain, ident)...)
	case s.Kind == "protocol":
		id.Identifier = ident
		id.Direct = append(id.Direct, ProtocolLinks(ident)...)
	default: // coin: the identifier is a CoinGecko id
		id.Identifier = ident
		id.CoinGeckoID = ident
	}

	// Where it lives: for a coin or a protocol whose own record names no
	// chain, the place decides the chain and the address shown.
	id.Place = PlaceOf(placeInput(s, in.Token))
	if p := id.Place; p != nil && s.Kind != "token" && id.Address == "" && p.Chain != "" && (chain == "" || p.Native || p.Address != "") {
		id.Chain, id.ChainKnown = p.Chain, true
		id.ChainLabel = p.Label
		if p.Native {
			id.ChainLabel = "Native coin of " + p.NativeOf
		}
		if p.Address != "" {
			id.Address, id.AddressSource = p.Address, p.Source
			id.Direct = append(id.Direct, TokenLinks(p.Chain, p.Address)...)
		}
	}
	// The resolver's Solana mint is the address only when Solana is the
	// asset's own chain. For a coin issued elsewhere (or whose home is not
	// read yet) it is a copy on Solana, listed apart, never the address.
	solanaHome := id.Chain == "solana" || (chain == "" && id.Place != nil && id.Place.Chain == "solana")

	// The resolver: a confirmed mint becomes the address (for a coin or
	// protocol); a search match or a conflict stays unconfirmed.
	if t := in.Token; t != nil {
		if id.CoinGeckoID == "" && t.CoinGeckoID != "" {
			id.CoinGeckoID = t.CoinGeckoID
		}
		if t.Mint != "" && t.Mint != id.Address && t.Confidence >= tokens.MinTradeConfidence && !solanaHome {
			conf := t.Confidence
			why := "CoinGecko also lists this Solana address for it: a bridged or wrapped copy, not where it is issued"
			if id.Place == nil || !id.Place.Known {
				why = "the mint resolver found this Solana address for it; whether Solana is where it is issued is not known yet"
			}
			id.Unconfirmed = append(id.Unconfirmed, Unconfirmed{Address: t.Mint, Chain: "solana", Confidence: &conf, Why: why,
				Links: TokenLinks("solana", t.Mint)})
		} else if t.Mint != "" && t.Mint != id.Address {
			conf := t.Confidence
			if conf >= tokens.MinTradeConfidence && id.Address == "" {
				id.Address, id.AddressSource = t.Mint, fmt.Sprintf("the mint resolver (%s, %.0f%% sure, enough for paper trading to buy it)", t.Source, conf*100)
				if id.Chain == "" {
					id.Chain, id.ChainLabel, id.ChainKnown = "solana", "Solana", true
				}
				id.Direct = append(id.Direct, TokenLinks("solana", t.Mint)...)
			} else {
				id.Unconfirmed = append(id.Unconfirmed, Unconfirmed{Address: t.Mint, Chain: "solana", Confidence: &conf,
					Why:   fmt.Sprintf("the mint resolver matched it through %s, %.0f%% sure, below the %.0f%% it needs to call it this asset", t.Source, conf*100, tokens.MinTradeConfidence*100),
					Links: TokenLinks("solana", t.Mint)})
				warn("unconfirmed_mint", "caution", fmt.Sprintf("A Solana mint was matched by %s only (%.0f%% sure). It is listed as unconfirmed, not as this asset's address.", t.Source, conf*100))
			}
		}
		n := 0
		for _, a := range t.Alternatives {
			if a.Mint == "" || a.Mint == id.Address || a.Mint == t.Mint {
				continue
			}
			liq := a.LiquidityUSD
			id.Unconfirmed = append(id.Unconfirmed, Unconfirmed{Address: a.Mint, Chain: "solana", LiquidityUSD: &liq,
				Why: fmt.Sprintf("another mint a search found under %s", strings.TrimSpace(a.Symbol+" "+a.Name)), Links: TokenLinks("solana", a.Mint)})
			n++
		}
		if n > 0 {
			warn("alternatives", "caution", fmt.Sprintf("A search found %d other Solana %s with this symbol. They are listed below as unconfirmed.", n, map[bool]string{true: "mint", false: "mints"}[n == 1]))
		}
	}
	if id.CoinGeckoID != "" {
		id.Direct = append(id.Direct, CoinLinks(id.CoinGeckoID)...)
	} else {
		for _, c := range in.Candidates {
			if cg := cgID(c.Links["coingecko"]); cg != "" {
				id.CoinGeckoID = cg
				id.Direct = append(id.Direct, CoinLinks(cg)...)
				break
			}
		}
	}
	// CoinMarketCap beside CoinGecko, only when the match found its slug.
	if t := in.Token; t != nil && t.CMCSlug != "" {
		if ls := CoinMarketCapLinks(t.CMCSlug); len(ls) > 0 {
			id.CoinMarketCapSlug = t.CMCSlug
			id.Direct = append(id.Direct, ls...)
		}
	}
	if s.Kind != "token" && id.Address == "" {
		if id.CoinGeckoID != "" {
			warn("no_address", "note", "No contract address is stored; it is known by its CoinGecko id, and the CoinGecko page lists its contracts.")
		} else {
			warn("no_address", "caution", "No contract address or CoinGecko id is stored. Any match by name or symbol may be a different asset; check before acting.")
		}
		q := id.Symbol
		if q == "" {
			q = id.Name
		}
		id.Direct = append(id.Direct, SymbolSearch(q)...)
	}

	// Other listings Mandate linked to it under another address.
	for _, c := range in.Candidates {
		ci := strings.TrimSpace(c.Identifier)
		if ci == "" || ci == id.Address || ci == ident || Shape(ci) == "" {
			continue
		}
		id.Unconfirmed = append(id.Unconfirmed, Unconfirmed{Address: ci, Chain: c.Chain,
			Why: fmt.Sprintf("a %s Mandate linked to this asset", feedSource(c)), Links: TokenLinks(c.Chain, ci)})
	}

	// The pools and the token program, from the gate.
	seen := map[string]bool{}
	for i, c := range in.Candidates {
		g := gates[i]
		if m := g.excerpt("liquidity_usd"); m != nil {
			pair := str(m, "pair")
			if pair != "" && !seen[pair] {
				seen[pair] = true
				pc := c.Chain
				if pc == "" {
					pc = id.Chain
				}
				id.Pairs = append(id.Pairs, Pair{Address: pair, Dex: str(m, "dex"), Chain: pc, LiquidityUSD: num(m, "liquidity_usd"), SeenAt: c.GateAt,
					Links: PairLinks(pc, pair)})
			}
		}
		if id.Standard == "" {
			if m := g.excerpt("token2022_extensions"); m != nil {
				switch str(m, "program") {
				case splToken:
					id.Standard = "SPL Token"
				case token2022:
					id.Standard = "Token-2022"
				}
			}
		}
	}

	// The same symbol elsewhere in Mandate.
	for _, t := range in.Twins {
		if t.SubjectID == s.ID || (id.Address != "" && t.Identifier == id.Address) {
			continue
		}
		id.SameSymbol = append(id.SameSymbol, t)
	}
	if n := len(id.SameSymbol); n > 0 && id.Symbol != "" {
		where := []string{}
		for _, t := range id.SameSymbol {
			w := ChainLabel(t.Chain)
			if t.Chain == "" {
				w = map[bool]string{true: "CoinGecko", false: "no chain"}[t.Kind == "coin"]
			}
			if Shape(t.Identifier) != "" {
				w += " " + shortAddr(t.Identifier)
			}
			where = append(where, w)
		}
		warn("same_symbol", "caution", fmt.Sprintf("%d other %s in Mandate also %s the symbol %s (%s). Match by the address, not the symbol.",
			n, map[bool]string{true: "asset", false: "assets"}[n == 1], map[bool]string{true: "uses", false: "use"}[n == 1], id.Symbol, strings.Join(where, "; ")))
	}
}

// cgID reads a CoinGecko id from a coins page URL.
func cgID(raw string) string {
	clean, ok := CleanURL(raw)
	if !ok {
		return ""
	}
	u, _ := url.Parse(clean)
	if !hostIs(hostOf(u), "coingecko.com") {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, sg := range segs {
		if sg == "coins" && i+1 < len(segs) {
			return segs[i+1]
		}
	}
	return ""
}

func provenance(in Input) Provenance {
	p := Provenance{CreatedAt: in.Subject.CreatedAt, Feeds: []string{}, Lists: in.Lists, FoundBy: "unknown"}
	if p.Lists == nil {
		p.Lists = []OnList{}
	}
	feeds := map[string]bool{}
	var first *Candidate
	for i := range in.Candidates {
		c := &in.Candidates[i]
		if first == nil || c.FirstSeen.Before(first.FirstSeen) {
			first = c
		}
		p.SeenCount += c.SeenCount
		for _, f := range append([]string{c.Feed}, c.Feeds...) {
			if f != "" && !feeds[f] {
				feeds[f] = true
				p.Feeds = append(p.Feeds, f)
			}
		}
	}
	if first != nil {
		p.FoundBy = "mandate"
		p.Feed, p.FeedLabel = first.Feed, FeedLabel(first.Feed)
		t := first.FirstSeen
		p.FirstSeen = &t
		if u, ok := CleanURL(first.URL); ok {
			p.ListingURL = u
		}
		if v, ok := first.Signals["price_usd"]; ok && v > 0 {
			p.FirstPrice, p.FirstPriceAt, p.FirstPriceSource = &v, &t, FeedLabel(first.Feed)
		}
	} else {
		// No feed found it: whoever put it on a list first.
		var early *OnList
		for i := range in.Lists {
			if early == nil || in.Lists[i].AddedAt.Before(early.AddedAt) {
				early = &in.Lists[i]
			}
		}
		if early != nil {
			p.FoundBy = map[bool]string{true: "mandate", false: "you"}[early.AddedBy == "mandate"]
		}
	}
	// Pool money: the gate's first read, else the first stored price's.
	for i, c := range in.Candidates {
		var g gateVerdict
		_ = json.Unmarshal(c.Gate, &g)
		if m := g.excerpt("liquidity_usd"); m != nil {
			if v := num(m, "liquidity_usd"); v != nil && (p.FirstLiquidityAt == nil || (c.GateAt != nil && c.GateAt.Before(*p.FirstLiquidityAt))) {
				p.FirstLiquidity, p.FirstLiquidityAt = v, in.Candidates[i].GateAt
			}
		}
	}
	if fp := in.FirstPrice; fp != nil {
		if p.FirstPrice == nil || fp.At.Before(*p.FirstPriceAt) {
			v, t := fp.Price, fp.At
			p.FirstPrice, p.FirstPriceAt, p.FirstPriceSource = &v, &t, fp.Source
		}
		if p.FirstLiquidity == nil && fp.Liquidity != nil {
			v, t := *fp.Liquidity, fp.At
			p.FirstLiquidity, p.FirstLiquidityAt = &v, &t
		}
	}
	r := in.Research
	p.ReportID, p.ReportAt = r.ReportID, r.ReportAt
	p.DeepDiveID, p.DeepDiveAt, p.DeepDiveStatus = r.BundleID, r.BundleAt, r.BundleStatus
	p.LastResearched = r.ReportAt
	if r.BundleDone != nil && r.BundleStatus == "done" && (p.LastResearched == nil || r.BundleDone.After(*p.LastResearched)) {
		p.LastResearched = r.BundleDone
	}
	return p
}

// placeInput is what Place needs from the subject and its resolution.
func placeInput(s Subject, t *Resolution) PlaceInput {
	in := PlaceInput{Kind: s.Kind, Chain: s.Chain, Identifier: s.Identifier}
	if t != nil {
		in.CoinGeckoID, in.HomeChain, in.HomeAddress, in.HomeSource, in.Native = t.CoinGeckoID, t.HomeChain, t.HomeAddress, t.HomeSource, t.Native
	}
	if s.Kind == "coin" && in.CoinGeckoID == "" {
		in.CoinGeckoID = s.Identifier
	}
	return in
}
