package coinresearch

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/news"
	"github.com/mide-clp/mandate/internal/reading"
)

func sp(s string) *string { return &s }

func count(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func day(t time.Time) string { return t.UTC().Format("2 Jan") }

func dayYear(t time.Time, now time.Time) string {
	if t.Year() == now.Year() {
		return day(t)
	}
	return t.UTC().Format("2 Jan 2006")
}

func clock(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }

// pct prints a share or a move: "64.7%".
func pct(v float64) string { return reading.Percent(v) }

// moved says how a number changed: "up 2.1% in 30 days".
func moved(from, to float64, days int) string {
	if from == 0 || days < 1 {
		return ""
	}
	ch := (to/from - 1) * 100
	unit := "days"
	if days == 1 {
		unit = "day"
	}
	switch {
	case math.Abs(ch) < 0.05:
		return fmt.Sprintf("unchanged in %d %s", days, unit)
	case ch > 0:
		return fmt.Sprintf("up %s in %d %s", pct(ch), days, unit)
	}
	return fmt.Sprintf("down %s in %d %s", pct(-ch), days, unit)
}

func figure(key, label string, v *float64, display, sub string, st *Stamp) Figure {
	f := Figure{Key: key, Label: label, Value: v, Sub: upperFirst(sub), Trend: []TrendPoint{}}
	if v != nil {
		f.Display = display
	}
	if st != nil {
		f.Source = st.Source
		if u := httpURL(st.URL); u != "" {
			f.SourceURL = &u
		}
		at := st.At
		f.At = &at
	}
	return f
}

func money(v *float64) string {
	if v == nil {
		return ""
	}
	return reading.Money(*v)
}

func price(v *float64) string {
	if v == nil {
		return ""
	}
	return reading.Price(*v)
}

func src(st *Stamp, kind string) *Source {
	if st == nil {
		return nil
	}
	s := &Source{Name: st.Source, Kind: kind, Opened: true}
	if u := httpURL(st.URL); u != "" {
		s.URL = &u
	}
	at := st.At
	s.OpenedAt = &at
	return s
}

// kindOf says what sort of coin it is, from its listing.
func kindOf(p *Pack) string {
	if p.Mint == SOLMint {
		return "Network coin"
	}
	for _, c := range p.Tags {
		l := strings.ToLower(c)
		if strings.Contains(l, "meme") {
			return "Meme coin"
		}
	}
	for _, c := range p.Tags {
		l := strings.ToLower(c)
		if strings.Contains(l, "stablecoin") {
			return "Stablecoin"
		}
	}
	if p.Llama != nil || p.Market.TVL != nil {
		return "Token of a protocol"
	}
	return "Token"
}

// overview fills section 1 from the pack.
func overview(o *Out, p *Pack, first time.Time, checkHour int, now time.Time) {
	ov := &o.Overview
	ov.Profile.Text = p.Profile
	if p.Profile != "" {
		ov.Profile.Source = src(&Stamp{sourceName(p.ProfileURL), p.ProfileURL, p.At}, "data")
	}
	ov.Categories = append(ov.Categories, p.Categories...)
	ov.Kind = kindOf(p)
	m, st := p.Market, p.MarketAt
	sym := p.Symbol
	add := func(f Figure) {
		if f.Value != nil {
			ov.Figures = append(ov.Figures, f)
		}
	}
	add(figure("price", "Price", m.PriceUSD, price(m.PriceUSD), changeSub(m.Change24h, "24 hours"), st))
	capSub := ""
	if m.Rank != nil {
		capSub = fmt.Sprintf("number %d of all coins by market cap", *m.Rank)
	}
	add(figure("market_cap", "Market cap", m.MarketCap, money(m.MarketCap), capSub, st))
	fdvSub := ""
	if m.FDV != nil && m.MarketCap != nil && *m.MarketCap > 0 && *m.FDV / *m.MarketCap >= 1.05 {
		fdvSub = fmt.Sprintf("%s times the market cap: more %s is still to come out", strconv.FormatFloat(math.Round(*m.FDV / *m.MarketCap * 10)/10, 'f', -1, 64), sym)
	}
	add(figure("fdv", "Value if every "+sym+" were out", m.FDV, money(m.FDV), fdvSub, st))
	add(figure("volume_24h", "Traded in 24 hours", m.Volume24h, money(m.Volume24h), "", st))
	if m.Rank != nil {
		r := float64(*m.Rank)
		add(figure("rank", "Place among all coins by market cap", &r, "Number "+count(int64(*m.Rank)), "", st))
	}
	if m.ATH != nil && *m.ATH > 0 {
		sub := ""
		if t, err := time.Parse(time.RFC3339, m.ATHAt); err == nil {
			sub = "reached on " + dayYear(t, now)
		}
		if m.PriceUSD != nil && *m.PriceUSD < *m.ATH {
			if sub != "" {
				sub += "; "
			}
			sub += "today's price is " + pct((1 - *m.PriceUSD / *m.ATH)*100) + " below it"
		}
		add(figure("ath", "Highest price ever", m.ATH, price(m.ATH), sub, st))
	}
	if m.Circulating != nil && m.Total != nil && *m.Total > 0 {
		out := *m.Circulating / *m.Total * 100
		if out > 100 {
			out = 100
		}
		add(figure("supply_out", "Share of all "+sym+" that is out now", &out, pct(out), "the rest is locked or not yet released", st))
	}
	if l := p.Llama; l != nil {
		add(figure("tvl", "Money held in the protocol", l.TVL, money(l.TVL), "", &l.Stamp))
		add(figure("fees_24h", "Fees paid by users in 24 hours", l.Fees24h, money(l.Fees24h), "", &l.Stamp))
		add(figure("fees_30d", "Fees paid by users in 30 days", l.Fees30d, money(l.Fees30d), "", &l.Stamp))
		sub := ""
		if l.Revenue30d != nil && l.Fees30d != nil && *l.Fees30d > 0 {
			sub = pct(*l.Revenue30d / *l.Fees30d * 100) + " of the fees"
		}
		kept := "Kept by the protocol in 30 days"
		if p.Mint == SOLMint {
			kept = "Kept by the network in 30 days"
		}
		add(figure("revenue_30d", kept, l.Revenue30d, money(l.Revenue30d), sub, &l.Stamp))
	} else if m.TVL != nil {
		add(figure("tvl", "Money held in the protocol", m.TVL, money(m.TVL), "", st))
	}
	f := first
	ov.ResearchedSince = &f
	ov.Line = fmt.Sprintf("Mandate has read the facts on %s since %s. It reads them again every day.", sym, dayYear(first, now))
	// facts more than a day and a half old were not read again: the line
	// gives the day they are from and promises nothing
	if now.Sub(p.At) > PackAge+PackAge/2 {
		ov.Line = fmt.Sprintf("Mandate has read the facts on %s since %s. It last read them on %s at %s.", sym, dayYear(first, now), dayYear(p.At, now), clock(p.At))
	}
}

func changeSub(v *float64, over string) string {
	if v == nil {
		return ""
	}
	switch {
	case math.Abs(*v) < 0.05:
		return "unchanged in " + over
	case *v > 0:
		return "up " + pct(*v) + " in " + over
	}
	return "down " + pct(-*v) + " in " + over
}

// sourceName names the site a link opens.
func sourceName(u string) string {
	switch {
	case strings.Contains(u, "coingecko.com"):
		return "CoinGecko"
	case strings.Contains(u, "geckoterminal.com"):
		return "GeckoTerminal"
	case strings.Contains(u, "defillama.com"), strings.Contains(u, "llama.fi"):
		return "DefiLlama"
	case strings.Contains(u, "solscan.io"):
		return "Solscan"
	}
	h := strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	return strings.TrimPrefix(h, "www.")
}

func points(s [][2]float64) []SeriesPoint {
	out := make([]SeriesPoint, 0, len(s))
	for _, p := range s {
		out = append(out, SeriesPoint{int64(p[0]), p[1]})
	}
	return out
}

var rangeDays = map[string]float64{"24h": 1, "7d": 7, "30d": 30, "90d": 90}

// priceSection fills section 2 from the chart, with SOL's own chart for
// the comparison.
func priceSection(o *Out, p *Pack, c, sol *Chart) Part {
	pr := &o.Price
	if p != nil && p.Market.PriceUSD != nil && p.MarketAt != nil {
		pr.USD, pr.Source = p.Market.PriceUSD, p.MarketAt.Source
		at := p.MarketAt.At
		pr.At = &at
	}
	if c == nil {
		return Part{State: Gathering, Line: "Mandate is reading the price history."}
	}
	for _, r := range []string{"24h", "7d", "30d", "90d"} {
		s, ok := c.Series[r]
		if !ok {
			continue
		}
		pr.Ranges = append(pr.Ranges, r)
		pr.Series[r] = points(s)
		pr.Volume[r] = points(c.Volume[r])
		if ch, ok := change(s, rangeDays[r]); ok {
			v := math.Round(ch*100) / 100
			pr.ChangePct[r] = &v
		}
	}
	for _, r := range []string{"90d", "30d", "7d", "24h"} {
		if s := c.Series[r]; len(s) > 0 {
			pr.First = &FirstPrice{USD: s[0][1], At: time.UnixMilli(int64(s[0][0])).UTC()}
			break
		}
	}
	if last := c.Series["24h"]; len(last) > 0 {
		v, at := last[len(last)-1][1], time.UnixMilli(int64(last[len(last)-1][0])).UTC()
		pr.USD, pr.At, pr.Source = &v, &at, c.Source
	}
	if sol != nil && p != nil && p.Mint != SOLMint {
		for _, r := range []string{"7d", "30d"} {
			a, b := pr.ChangePct[r], (*float64)(nil)
			if ch, ok := change(sol.Series[r], rangeDays[r]); ok {
				b = &ch
			}
			if a != nil && b != nil {
				// how the coin did against SOL: both moves as growth, one over the other
				v := math.Round(((1+*a/100)/(1+*b/100)-1)*10000) / 100
				pr.VsSOLPct[r] = &v
			}
		}
	}
	pr.Sources = []string{c.Source}
	if p != nil && p.MarketAt != nil && p.MarketAt.Source != c.Source {
		pr.Sources = append(pr.Sources, p.MarketAt.Source)
	}
	at := c.At
	if len(pr.Ranges) == 0 {
		return Part{State: None, At: &at, Line: "Mandate has no price history for this coin yet."}
	}
	return Part{State: Ready, At: &at}
}

// launchpadOf names where the coin was launched, when its address or its
// first pool says so.
func launchpadOf(p *Pack) string {
	switch {
	case strings.HasSuffix(p.Mint, "pump"):
		return "pump.fun"
	case strings.HasSuffix(p.Mint, "bonk"):
		return "LetsBonk"
	case strings.HasSuffix(p.Mint, "moon"):
		return "Moonshot"
	case strings.HasSuffix(p.Mint, "BAGS"):
		return "Bags"
	}
	for _, pl := range p.Pools {
		switch pl.Dex {
		case "pump.fun", "Raydium LaunchLab", "Moonshot", "LetsBonk":
			return pl.Dex
		}
	}
	return ""
}

func firstPool(p *Pack) (time.Time, bool) {
	var first time.Time
	for _, pl := range p.Pools {
		t, err := time.Parse(time.RFC3339, pl.OpenedAt)
		if err != nil {
			continue
		}
		if first.IsZero() || t.Before(first) {
			first = t
		}
	}
	return first, !first.IsZero()
}

// onchain fills section 7 from the pack.
// stalePools: every pool says it holds money and none traded in 24 hours
// (ai16z after its move to elizaOS), so the money figure is likely old.
func stalePools(p *Pack) bool {
	money := 0.0
	for _, pl := range p.Pools {
		if pl.Volume24h == nil || *pl.Volume24h > 0 {
			return false
		}
		money += val(pl.MoneyUSD)
	}
	return len(p.Pools) > 0 && money > 0
}

const staleLine = " None of them traded in the last 24 hours, so the money they show may be out of date."

func onchain(o *Out, p *Pack, now time.Time) {
	oc := &o.Onchain
	sym := p.Symbol
	sol := p.Mint == SOLMint
	m := p.Market
	var poolMoney float64
	for _, pl := range p.Pools {
		poolMoney += val(pl.MoneyUSD)
	}
	if m.MarketCap != nil {
		oc.Figures = append(oc.Figures, figure("market_cap", "Market cap", m.MarketCap, money(m.MarketCap), "", p.MarketAt))
	}
	if m.Volume24h != nil {
		oc.Figures = append(oc.Figures, figure("volume_24h", "Traded in 24 hours", m.Volume24h, money(m.Volume24h), "", p.MarketAt))
	}
	if len(p.Pools) > 0 {
		sub := ""
		if len(p.Pools) >= 20 {
			sub = "in its 20 largest pools"
		}
		oc.Figures = append(oc.Figures, figure("pool_money", "Money in its trading pools", &poolMoney, reading.Money(poolMoney), sub, p.PoolsAt))
	}
	oc.Tags = append(oc.Tags, p.Tags...)

	// the coin's own account
	ct := &oc.Contract
	ct.Mint = p.Mint
	switch {
	case sol:
		no := false
		ct.MintAuthority = Authority{Open: &no, Line: "SOL is the network's own coin. New SOL comes only from the network's set rate of issue."}
		ct.FreezeAuthority = Authority{Open: &no, Line: "No one can freeze SOL."}
		at := p.At
		ct.At = &at
	case p.Chain != nil:
		ch := p.Chain
		ct.Program, ct.Decimals, ct.Supply = &ch.Program, &ch.Decimals, &ch.Supply
		ct.Extensions = append(ct.Extensions, ch.Extensions...)
		ct.MintAuthority = authority(ch.MintAuthority != "", ch.MintAuthority, "No one can make more "+sym+".", "One address can still make more "+sym+".")
		ct.FreezeAuthority = authority(ch.FreezeAuthority != "", ch.FreezeAuthority, "No one can freeze "+sym+" in a wallet.", "One address can freeze "+sym+" in any wallet.")
		at := ch.At
		ct.At = &at
	case p.Info != nil:
		ct.MintAuthority = authorityWord(p.Info.Mint, "No one can make more "+sym+".", "Someone can still make more "+sym+".", "Mandate could not read whether more "+sym+" can be made.")
		ct.FreezeAuthority = authorityWord(p.Info.Freeze, "No one can freeze "+sym+" in a wallet.", "Someone can freeze "+sym+" in any wallet.", "Mandate could not read whether "+sym+" can be frozen.")
		at := p.Info.At
		ct.At = &at
	default:
		ct.MintAuthority.Line = "Mandate could not read whether more " + sym + " can be made."
		ct.FreezeAuthority.Line = "Mandate could not read whether " + sym + " can be frozen."
	}

	// holders
	h := &oc.Holders
	if in := p.Info; in != nil {
		h.Count, h.Top10Share = in.Holders, in.Top10
		if in.Holders != nil {
			v := float64(*in.Holders)
			f := figure("holders", "Wallets that hold it", &v, count(*in.Holders), "", &in.Stamp)
			for _, pt := range p.Holders {
				f.Trend = append(f.Trend, TrendPoint{pt.At, pt.Value})
			}
			if n := len(p.Holders); n > 1 {
				days := int(p.Holders[n-1].At.Sub(p.Holders[0].At).Hours()/24 + 0.5)
				f.Sub = moved(p.Holders[0].Value, v, days)
			}
			oc.Figures = append(oc.Figures, f)
		}
		if in.Top10 != nil {
			f := figure("top10_share", "Held by the 10 largest wallets", in.Top10, pct(*in.Top10), "", &in.Stamp)
			oc.Figures = append(oc.Figures, f)
		}
	}
	for _, t := range p.Top {
		h.Top = append(h.Top, TopHolder{t.Rank, t.Address, math.Round(t.Share*100) / 100, t.Label})
	}
	for _, pt := range p.Holders {
		h.Trend = append(h.Trend, TrendPoint{pt.At, pt.Value})
	}
	switch {
	case sol:
		h.Line = "SOL is held across the whole network. Mandate does not count its holders."
	case h.Count != nil && h.Top10Share != nil:
		h.Line = fmt.Sprintf("%s wallets hold %s. The 10 largest hold %s of it.", count(*h.Count), sym, pct(*h.Top10Share))
		if len(p.Top) > 0 {
			big := p.Top[0]
			who := "The largest wallet"
			if big.Label != "" {
				who = "The largest, a " + lowerFirst(big.Label) + ","
			}
			h.Line += fmt.Sprintf(" %s holds %s.", who, pct(big.Share))
		}
	case h.Count != nil:
		h.Line = fmt.Sprintf("%s wallets hold %s.", count(*h.Count), sym)
	default:
		h.Line = "Mandate could not read who holds " + sym + " today."
	}

	// pools
	var top3 float64
	for i, pl := range p.Pools {
		if i >= 8 {
			break
		}
		po := PoolOut{Dex: pl.Dex, Pair: pl.Pair, Address: pl.Address, URL: "https://www.geckoterminal.com/solana/pools/" + pl.Address,
			MoneyUSD: pl.MoneyUSD, Volume24hUSD: pl.Volume24h}
		if pl.OpenedAt != "" {
			po.OpenedAt = sp(pl.OpenedAt)
		}
		if poolMoney > 0 && pl.MoneyUSD != nil {
			sh := math.Round(*pl.MoneyUSD/poolMoney*1000) / 10
			po.Share = &sh
			if i < 3 {
				top3 += *pl.MoneyUSD / poolMoney * 100
			}
		}
		oc.Pools = append(oc.Pools, po)
	}
	switch n := len(p.Pools); {
	case n == 0:
		oc.PoolsLine = "Mandate found no trading pool for " + sym + "."
	case n == 1:
		oc.PoolsLine = fmt.Sprintf("%s trades in one pool, on %s, holding %s.", sym, p.Pools[0].Dex, reading.Money(poolMoney))
	case n <= 3:
		oc.PoolsLine = fmt.Sprintf("%s trades in %d pools holding %s between them.", sym, n, reading.Money(poolMoney))
	default:
		oc.PoolsLine = fmt.Sprintf("The three largest pools hold %s of the %s in %s's pools.", pct(top3), reading.Money(poolMoney), sym)
	}
	if stalePools(p) {
		oc.PoolsLine += staleLine
	}

	// where it came from
	og := &oc.Origin
	if lp := launchpadOf(p); lp != "" {
		og.Launchpad = &lp
	}
	first, hasFirst := firstPool(p)
	if hasFirst && len(p.Pools) < 20 { // with 20 or more, older pools may be off the list
		s := first.UTC().Format(time.RFC3339)
		og.CreatedAt = &s
	}
	if p.Info != nil {
		if p.Info.Creator != "" {
			og.Creator = sp(p.Info.Creator)
		}
		og.CreatorShare = p.Info.CreatorShare
	}
	var parts []string
	switch {
	case sol:
		parts = append(parts, "SOL is the Solana network's own coin, live since March 2020.")
	case og.Launchpad != nil && og.CreatedAt != nil:
		parts = append(parts, fmt.Sprintf("%s was launched on %s; its first pool opened on %s.", sym, *og.Launchpad, dayYear(first, now)))
	case og.Launchpad != nil:
		parts = append(parts, fmt.Sprintf("%s was launched on %s.", sym, *og.Launchpad))
	case og.CreatedAt != nil:
		parts = append(parts, fmt.Sprintf("%s's first pool opened on %s.", sym, dayYear(first, now)))
	}
	if og.CreatorShare != nil && !sol {
		if *og.CreatorShare < 0.005 {
			parts = append(parts, "The wallet that made it holds none now.")
		} else {
			parts = append(parts, fmt.Sprintf("The wallet that made it still holds %s.", pct(*og.CreatorShare)))
		}
	}
	og.Line = strings.Join(parts, " ")

	oc.Checks = checks(p, poolMoney, first, hasFirst, now)
}

func authority(open bool, addr, closed, opened string) Authority {
	a := Authority{Open: &open, Line: closed}
	if open {
		a.Address, a.Line = &addr, opened
	}
	return a
}

func authorityWord(w, closed, opened, unknown string) Authority {
	switch w {
	case "no":
		f := false
		return Authority{Open: &f, Line: closed}
	case "yes":
		t := true
		return Authority{Open: &t, Line: opened}
	}
	return Authority{Line: unknown}
}

// Mandate's rules for a coin's on-chain facts. Each check prints its number
// and the limit it was held against.
const (
	top10Look, top10Risk         = 40.0, 60.0
	oneWalletLook, oneWalletRisk = 20.0, 40.0
	creatorLook, creatorRisk     = 5.0, 15.0
	poolLook, poolRisk           = 250_000.0, 50_000.0
	holdersFall                  = -10.0
	youngLook, youngRisk         = 30, 7
	tradersLook                  = 50
)

func checks(p *Pack, poolMoney float64, first time.Time, hasFirst bool, now time.Time) []Check {
	sym := p.Symbol
	out := []Check{}
	if p.Mint == SOLMint {
		out = append(out, Check{"mint_authority", "Can more be made", "ok", "Network issue only", "No one address", "New SOL comes only from the network's set rate of issue."},
			Check{"freeze_authority", "Can it be frozen", "ok", "No", "No", "No one can freeze SOL in a wallet."})
	} else {
		mintOpen, freezeOpen := "unknown", "unknown"
		if p.Chain != nil {
			mintOpen, freezeOpen = yn(p.Chain.MintAuthority != ""), yn(p.Chain.FreezeAuthority != "")
		} else if p.Info != nil {
			mintOpen, freezeOpen = p.Info.Mint, p.Info.Freeze
		}
		out = append(out, authCheck("mint_authority", "Can more be made", mintOpen, "risk",
			"No one can make more "+sym+".", "One address can still make more "+sym+", which would lower the share of every holder.", "Mandate could not read this today."))
		out = append(out, authCheck("freeze_authority", "Can it be frozen", freezeOpen, "look",
			"No one can freeze "+sym+" in a wallet.", "One address can freeze "+sym+" in any wallet.", "Mandate could not read this today."))
		if p.Chain != nil && len(p.Chain.Extensions) > 0 {
			out = append(out, Check{"extensions", "Special rules in the coin itself", "risk", strings.Join(p.Chain.Extensions, "; "), "None",
				sym + " carries rules of its own: " + lowerFirst(strings.Join(p.Chain.Extensions, "; ")) + "."})
		}
	}
	if in := p.Info; in != nil && p.Mint != SOLMint {
		if in.Top10 != nil {
			c := Check{Key: "top10_share", Label: "Held by the 10 largest wallets", Value: pct(*in.Top10), Limit: fmt.Sprintf("Look above %s, risk above %s", pct(top10Look), pct(top10Risk))}
			switch {
			case *in.Top10 > top10Risk:
				c.Level, c.Line = "risk", fmt.Sprintf("The 10 largest wallets hold %s. If a few of them sell, the price can fall fast.", pct(*in.Top10))
			case *in.Top10 > top10Look:
				c.Level, c.Line = "look", fmt.Sprintf("The 10 largest wallets hold %s.", pct(*in.Top10))
			default:
				c.Level, c.Line = "ok", fmt.Sprintf("The 10 largest wallets hold %s.", pct(*in.Top10))
			}
			if pooled := pooledShare(p); pooled > 0.5 && c.Level != "ok" {
				c.Line += fmt.Sprintf(" %s of that sits in trading pools, not with one owner.", pct(pooled))
			}
			out = append(out, c)
		}
		if big, ok := largestOwner(p); ok {
			c := Check{Key: "largest_wallet", Label: "Largest single wallet", Value: pct(big.Share), Limit: fmt.Sprintf("Look above %s, risk above %s", pct(oneWalletLook), pct(oneWalletRisk))}
			switch {
			case big.Share > oneWalletRisk:
				c.Level = "risk"
			case big.Share > oneWalletLook:
				c.Level = "look"
			default:
				c.Level = "ok"
			}
			c.Line = fmt.Sprintf("The largest wallet that is not a trading pool holds %s of all %s.", pct(big.Share), sym)
			out = append(out, c)
		}
		if in.CreatorShare != nil {
			c := Check{Key: "creator_share", Label: "Held by the wallet that made it", Value: pct(*in.CreatorShare), Limit: fmt.Sprintf("Look above %s, risk above %s", pct(creatorLook), pct(creatorRisk))}
			switch {
			case *in.CreatorShare > creatorRisk:
				c.Level = "risk"
			case *in.CreatorShare > creatorLook:
				c.Level = "look"
			default:
				c.Level = "ok"
			}
			if *in.CreatorShare < 0.005 {
				c.Line = "The wallet that made " + sym + " holds none now."
			} else {
				c.Line = fmt.Sprintf("The wallet that made %s still holds %s.", sym, pct(*in.CreatorShare))
			}
			out = append(out, c)
		}
		if n := len(p.Holders); n > 1 && p.Holders[0].Value > 0 {
			ch := (p.Holders[n-1].Value/p.Holders[0].Value - 1) * 100
			days := int(p.Holders[n-1].At.Sub(p.Holders[0].At).Hours()/24 + 0.5)
			c := Check{Key: "holder_trend", Label: "Wallets that hold it, over time", Value: signed(ch) + fmt.Sprintf(" in %d days", days), Limit: "Look when down more than " + pct(-holdersFall), Level: "ok"}
			if ch < holdersFall {
				c.Level = "look"
			}
			c.Line = fmt.Sprintf("The count of wallets holding %s went from %s to %s in %d days.", sym, count(int64(p.Holders[0].Value)), count(int64(p.Holders[n-1].Value)), days)
			out = append(out, c)
		}
	}
	if len(p.Pools) > 0 && p.Mint != SOLMint {
		c := Check{Key: "pool_money", Label: "Money in its trading pools", Value: reading.Money(poolMoney), Limit: fmt.Sprintf("Look below %s, risk below %s", reading.Money(poolLook), reading.Money(poolRisk))}
		switch {
		case poolMoney < poolRisk:
			c.Level, c.Line = "risk", fmt.Sprintf("Only %s sits in %s's pools. A sale of a few thousand dollars would move the price.", reading.Money(poolMoney), sym)
		case poolMoney < poolLook:
			c.Level, c.Line = "look", fmt.Sprintf("%s sits in %s's pools. A large sale would move the price.", reading.Money(poolMoney), sym)
		default:
			c.Level, c.Line = "ok", fmt.Sprintf("%s sits in %s's pools.", reading.Money(poolMoney), sym)
		}
		if stalePools(p) {
			if c.Level == "ok" {
				c.Level = "look"
			}
			c.Line += staleLine
		}
		out = append(out, c)
		traders := 0
		for _, pl := range p.Pools {
			traders += pl.Traders24
		}
		tc := Check{Key: "traders_24h", Label: "Wallets that traded it in 24 hours", Value: count(int64(traders)), Limit: fmt.Sprintf("Look below %d", tradersLook), Level: "ok"}
		if traders < tradersLook {
			tc.Level = "look"
		}
		tc.Line = fmt.Sprintf("%s wallets traded %s in its pools in the last 24 hours.", count(int64(traders)), sym)
		if len(p.Pools) > 1 {
			tc.Line = fmt.Sprintf("About %s wallets traded %s in its pools in the last 24 hours (a wallet in two pools is counted twice).", count(int64(traders)), sym)
		}
		out = append(out, tc)
	}
	if hasFirst && len(p.Pools) < 20 && p.Mint != SOLMint {
		age := int(now.Sub(first).Hours() / 24)
		c := Check{Key: "age", Label: "Days since its first pool opened", Value: count(int64(age)), Limit: fmt.Sprintf("Look under %d days, risk under %d", youngLook, youngRisk), Level: "ok"}
		switch {
		case age < youngRisk:
			c.Level = "risk"
		case age < youngLook:
			c.Level = "look"
		}
		c.Line = fmt.Sprintf("%s's first pool opened %d days ago, on %s.", sym, age, dayYear(first, now))
		if age == 1 {
			c.Line = fmt.Sprintf("%s's first pool opened yesterday.", sym)
		}
		out = append(out, c)
	}
	return out
}

func yn(open bool) string {
	if open {
		return "yes"
	}
	return "no"
}

func authCheck(key, label, open, bad, closed, opened, unknown string) Check {
	switch open {
	case "no":
		return Check{key, label, "ok", "No", "No", closed}
	case "yes":
		return Check{key, label, bad, "Yes", "No", opened}
	}
	return Check{key, label, "unknown", "Not read", "No", unknown}
}

func signed(v float64) string {
	if v > 0 {
		return "+" + pct(v)
	}
	if v < 0 {
		return "-" + pct(-v)
	}
	return pct(0)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// pooledShare is how much of the largest 10 wallets' holding sits in pools.
func pooledShare(p *Pack) float64 {
	var pooled, all float64
	for i, h := range p.Top {
		if i >= 10 {
			break
		}
		all += h.Share
		if strings.HasSuffix(h.Label, "pool") {
			pooled += h.Share
		}
	}
	if all == 0 {
		return 0
	}
	return pooled / all * 100
}

// largestOwner is the largest wallet that is not a trading pool.
func largestOwner(p *Pack) (Holder, bool) {
	for _, h := range p.Top {
		if !strings.HasSuffix(h.Label, "pool") {
			return h, true
		}
	}
	return Holder{}, false
}

// findIt lists the pages where a person can look the coin up.
func findIt(p *Pack) []Link {
	m := p.Mint
	from := "the coin's address"
	out := []Link{
		{"Solscan", "https://solscan.io/token/" + m, "explorer", from},
		{"GeckoTerminal", "https://www.geckoterminal.com/solana/tokens/" + m, "chart", from},
		{"DexScreener", "https://dexscreener.com/solana/" + m, "chart", from},
		{"Birdeye", "https://birdeye.so/token/" + m + "?chain=solana", "market", from},
		{"Jupiter", "https://jup.ag/tokens/" + m, "market", from},
	}
	if m != SOLMint {
		out = append(out, Link{"RugCheck", "https://rugcheck.xyz/tokens/" + m, "data", from})
	}
	if p.CoinID != "" && strings.Contains(p.ProfileURL, "coingecko.com") {
		out = append(out, Link{"CoinGecko", p.ProfileURL, "data", "CoinGecko's listing"})
	}
	if p.Llama != nil {
		out = append(out, Link{"DefiLlama", p.Llama.URL, "data", "DefiLlama's protocol list"})
	}
	return out
}

// socialFigures takes the Telegram and Discord numbers from the coin desk
// and adds CoinGecko's count of people watching the coin.
func socialFigures(c *desk.Coin, p *Pack) []Figure {
	out := []Figure{}
	for _, f := range c.Facts {
		if f.Group != desk.GroupSocial {
			continue
		}
		fg := Figure{Key: f.Key, Label: f.Label, Display: f.Display, Sub: f.Sub, Source: f.Source, At: f.AsOf, Trend: []TrendPoint{}}
		if u := httpURL(f.Where); u != "" {
			fg.SourceURL = &u
		}
		for _, t := range f.Trend {
			fg.Trend = append(fg.Trend, TrendPoint{t.At, t.Value})
		}
		if n := len(fg.Trend); n > 0 {
			v := fg.Trend[n-1].Value
			fg.Value = &v
		} else if v, err := strconv.ParseFloat(strings.ReplaceAll(f.Display, ",", ""), 64); err == nil {
			fg.Value = &v
		}
		out = append(out, fg)
	}
	if p != nil && p.Watchers != nil && p.MarketAt != nil {
		v := float64(*p.Watchers)
		out = append(out, figure("coingecko_watchers", "People watching it on CoinGecko", &v, count(*p.Watchers), "", p.MarketAt))
	}
	return out
}

// sources counts what was read from each source, most first.
func sources(o *Out, p *Pack, c *desk.Coin) []SourceSum {
	type key struct{ name, kind string }
	sum := map[key]*SourceSum{}
	add := func(name, kind string, opened bool, at *time.Time) {
		if name == "" {
			return
		}
		k := key{name, kind}
		s, ok := sum[k]
		if !ok {
			s = &SourceSum{Name: name, Kind: kind}
			sum[k] = s
		}
		s.Count++
		if opened {
			s.Opened++
		}
		if at != nil && (s.LastAt == nil || at.After(*s.LastAt)) {
			t := *at
			s.LastAt = &t
		}
	}
	if p != nil {
		for _, st := range []*Stamp{p.MarketAt, p.PoolsAt, p.TopAt} {
			if st != nil {
				add(st.Source, "data", true, &st.At)
			}
		}
		if p.Info != nil {
			add(p.Info.Source, "data", true, &p.Info.At)
		}
		if p.Chain != nil {
			add("Solana", "chain", true, &p.Chain.At)
		}
		if p.Llama != nil {
			add("DefiLlama", "data", true, &p.Llama.At)
		}
	}
	for _, f := range o.Record.Social {
		if f.Source != "CoinGecko" {
			add(f.Source, "social", true, f.At)
		}
	}
	for _, n := range c.News {
		if news.Noise(n.Title) {
			continue
		}
		add(n.Publisher, "news", false, c.NewsReadAt)
	}
	for _, cl := range o.Research.Claims {
		kind := cl.Source.Kind
		add(cl.Source.Name, kind, cl.Source.Opened, cl.Source.OpenedAt)
	}
	out := make([]SourceSum, 0, len(sum))
	for _, s := range sum {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// upperFirst is s with its first letter in upper case.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
