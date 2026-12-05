package identity

import (
	"net/url"
	"sort"
	"strings"
)

// Project links: the asset's own website, X, Telegram, Discord, GitHub and
// docs, deduplicated across its listings and its research, each with every
// place it was found.

// marketHosts are the aggregators and explorers: a listing or a research
// source on one of them is not the project's own link (the direct links
// already cover them).
var marketHosts = []string{"dexscreener.com", "coingecko.com", "coinmarketcap.com", "defillama.com", "geckoterminal.com",
	"birdeye.so", "jup.ag", "rugcheck.xyz", "solscan.io", "solana.fm", "etherscan.io", "basescan.org", "bscscan.com",
	"arbiscan.io", "polygonscan.com", "snowtrace.io", "blockscout.com", "suiscan.xyz", "tonviewer.com", "pump.fun",
	"dextools.io", "finance.yahoo.com", "sec.gov", "tradingview.com", "financialmodelingprep.com"}

// xReserved are x.com paths that are not a handle.
var xReserved = map[string]bool{"i": true, "intent": true, "search": true, "home": true, "hashtag": true, "share": true,
	"explore": true, "settings": true, "messages": true, "notifications": true, "login": true, "signup": true}

func hostOf(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }

func hostIs(h, domain string) bool { return h == domain || strings.HasSuffix(h, "."+domain) }

func isMarketHost(h string) bool {
	for _, m := range marketHosts {
		if hostIs(h, m) {
			return true
		}
	}
	return false
}

// classify names a clean URL's kind by its host and returns the canonical
// URL for that kind: an X profile (https://x.com/handle, from a post too), a
// Telegram or Discord invite, a GitHub org or repository, docs, or a site.
// kind is "" for a market or explorer page.
func classify(clean string) (kind, canon string) {
	u, err := url.Parse(clean)
	if err != nil {
		return "", ""
	}
	h := hostOf(u)
	segs := []string{}
	for _, s := range strings.Split(u.Path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	switch {
	case isMarketHost(h):
		return "", ""
	case h == "x.com" || h == "twitter.com" || h == "mobile.twitter.com" || h == "mobile.x.com":
		if len(segs) == 0 || xReserved[strings.ToLower(segs[0])] {
			return "", ""
		}
		return "x", "https://x.com/" + segs[0]
	case h == "t.me" || h == "telegram.me":
		if len(segs) == 0 {
			return "", ""
		}
		if segs[0] == "s" && len(segs) > 1 {
			segs = segs[1:]
		}
		return "telegram", "https://t.me/" + segs[0]
	case h == "discord.gg":
		if len(segs) == 0 {
			return "", ""
		}
		return "discord", "https://discord.gg/" + segs[0]
	case h == "discord.com" || h == "discordapp.com":
		if len(segs) >= 2 && segs[0] == "invite" {
			return "discord", "https://discord.gg/" + segs[1]
		}
		return "", ""
	case h == "github.com":
		switch len(segs) {
		case 0:
			return "", ""
		case 1:
			return "github", "https://github.com/" + segs[0]
		}
		return "github", "https://github.com/" + segs[0] + "/" + strings.TrimSuffix(segs[1], ".git")
	case strings.HasPrefix(h, "docs.") || hostIs(h, "gitbook.io") || hostIs(h, "readthedocs.io") ||
		(len(segs) > 0 && (strings.EqualFold(segs[0], "docs") || strings.EqualFold(segs[0], "whitepaper"))):
		return "docs", strings.TrimSuffix(u.Scheme+"://"+u.Host+u.EscapedPath(), "/")
	}
	return "website", u.Scheme + "://" + u.Host
}

// keyOf is the dedup key: host without www, path without a trailing slash,
// lower case, no query.
func keyOf(canon string) string {
	u, err := url.Parse(canon)
	if err != nil {
		return canon
	}
	return hostOf(u) + strings.ToLower(strings.TrimSuffix(u.EscapedPath(), "/"))
}

// listingKind maps a listing's link key (DexScreener's link type or label,
// DefiLlama's fields) to a kind; "" means classify by host.
func listingKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "website", "site", "homepage", "web":
		return "website"
	case "twitter", "x":
		return "x"
	case "telegram", "tg":
		return "telegram"
	case "discord":
		return "discord"
	case "github":
		return "github"
	case "docs", "documentation", "whitepaper", "gitbook":
		return "docs"
	}
	return ""
}

var kindLabel = map[string]string{"website": "Website", "x": "X", "telegram": "Telegram", "discord": "Discord",
	"github": "GitHub", "docs": "Docs", "other": "Link"}

var kindOrder = map[string]int{"website": 0, "x": 1, "telegram": 2, "discord": 3, "github": 4, "docs": 5, "other": 6}

// projectSet gathers project links, deduplicated, keeping every source.
type projectSet struct {
	byKey map[string]*Link
	order []string
}

func newProjectSet() *projectSet { return &projectSet{byKey: map[string]*Link{}} }

// add files one raw URL from source. want, when set, is the kind a listing
// named; a listing that names a kind keeps the URL as given (the project
// chose it) unless it is an X, Telegram, Discord or GitHub link, which are
// canonicalised so the same handle from research merges with it.
func (p *projectSet) add(raw, want, source string) {
	clean, ok := CleanURL(raw)
	if !ok {
		return
	}
	kind, canon := classify(clean)
	if kind == "" {
		return
	}
	if kind == "website" && (want == "website" || want == "docs") {
		kind, canon = want, strings.TrimSuffix(clean, "/")
	}
	k := keyOf(canon)
	if l, ok := p.byKey[k]; ok {
		for _, s := range l.Sources {
			if s == source {
				return
			}
		}
		l.Sources = append(l.Sources, source)
		return
	}
	l := &Link{Kind: kind, Label: labelFor(kind, canon), URL: canon, Sources: []string{source}}
	p.byKey[k] = l
	p.order = append(p.order, k)
}

func labelFor(kind, canon string) string {
	u, err := url.Parse(canon)
	if err != nil {
		return kindLabel[kind]
	}
	switch kind {
	case "x":
		return "X @" + strings.TrimPrefix(u.Path, "/")
	case "telegram":
		return "Telegram " + strings.TrimPrefix(u.Path, "/")
	case "github":
		return "GitHub " + strings.TrimPrefix(u.Path, "/")
	case "discord":
		return "Discord"
	case "docs":
		return "Docs " + hostOf(u)
	}
	return hostOf(u)
}

// MaxProjectLinks bounds the list; listings come first, then research.
const MaxProjectLinks = 16

func (p *projectSet) links() []Link {
	out := make([]Link, 0, len(p.order))
	for _, k := range p.order {
		out = append(out, *p.byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if kindOrder[out[i].Kind] != kindOrder[out[j].Kind] {
			return kindOrder[out[i].Kind] < kindOrder[out[j].Kind]
		}
		return len(out[i].Sources) > len(out[j].Sources)
	})
	if len(out) > MaxProjectLinks {
		out = out[:MaxProjectLinks]
	}
	return out
}
