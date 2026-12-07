package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/internal/coinpage"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

func jsonUnmarshal(b []byte, v any) error {
	if len(b) == 0 {
		return errors.New("empty")
	}
	return json.Unmarshal(b, v)
}

// Groups of facts, in the order the Facts tab draws them.
const (
	GroupSocial    = "social"
	GroupNews      = "news"
	GroupHolders   = "holders"
	GroupLiquidity = "liquidity" // printed "Pools and trading"
	GroupSafety    = "safety"
	GroupMarket    = "market"
)

// TrendFrom is the first day of Mandate's daily numbers.
var TrendFrom = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

// groupOf is the group of a fact by its key.
func groupOf(key string) string {
	k := strings.ToLower(key)
	switch k {
	case tokenmeasures.Holders, tokenmeasures.HoldersChange7, tokenmeasures.HoldersChange30, tokenmeasures.Top10Share, tokenmeasures.CreatorShare:
		return GroupHolders
	case tokenmeasures.PoolMoney, tokenmeasures.VolumeVs30d:
		return GroupLiquidity
	case tokenmeasures.MintAuthority, tokenmeasures.FreezeAuthority:
		return GroupSafety
	}
	block, name, ok := strings.Cut(k, ".")
	if !ok {
		name = k
	}
	switch {
	case block == "social" || strings.Contains(name, "telegram") || strings.Contains(name, "discord") || strings.Contains(name, "watchlist") || strings.Contains(name, "sentiment"):
		return GroupSocial
	case block == "news":
		return GroupNews
	case strings.Contains(name, "authority") || strings.Contains(name, "freeze") || strings.HasPrefix(name, "mint_"):
		return GroupSafety
	case strings.Contains(name, "holder") || strings.Contains(name, "top10") || strings.Contains(name, "concentration"):
		return GroupHolders
	case strings.Contains(name, "liquidity") || strings.Contains(name, "pool") || strings.Contains(name, "volume") || strings.Contains(name, "flow"):
		return GroupLiquidity
	}
	return GroupMarket
}

// labels for the pack's own keys, so no internal name reaches the page.
var packLabels = map[string]string{
	"price_usd": "Price", "market_cap": "Market value", "fully_diluted_valuation": "Value if every coin that can exist were out", "ath": "Highest price ever",
	"atl": "Lowest price ever", "ath_change_pct": "Below its highest price by", "high_24h": "Highest price in 24 hours",
	"volume_24h": "Trading in 24 hours", "price_365d_low": "Lowest price in a year", "price_365d_high": "Highest price in a year",
	"tvl_usd": "Money kept in the app", "tvl_change_30d_pct": "Change in money kept in the app over 30 days",
	"circulating_pct": "Share already trading", "unlock_overhang_pct": "Share still to be released",
	"price_change_30d_pct": "Price change over 30 days", "price_change_60d_pct": "Price change over 60 days",
	"price_change_90d_pct": "Price change over 90 days", "rsi_14": "Price momentum over 14 days (RSI)",
	"fear_greed": "Whole-market mood (fear and greed, of 100)", "dev_issue_close_ratio": "Code issues closed against opened",
	"dev_commits_4w": "Code changes in 4 weeks", "holders": "Wallets that hold it", "top10_pct": "Share held by the 10 largest wallets",
	"pool_count": "Pools it trades in", "onchain_liquidity_usd": "Money in its pools", "onchain_volume_24h": "Trading in its pools in 24 hours",
	"largest_pool_liquidity_usd": "Money in its largest pool", "watchlist_users": "CoinGecko users watching it",
	"sentiment_votes_up_pct": "CoinGecko votes that are up", "telegram_subscribers": "Telegram channel subscribers",
	"telegram_posts_7d": "Telegram posts in 7 days", "telegram_posts_30d": "Telegram posts in 30 days",
	"telegram_median_views": "Median views of a Telegram post", "discord_members": "Discord members", "discord_online": "Discord members online",
	"discord_online_pct": "Share of Discord members online", "telegram_days_read": "Days of Telegram readings",
	"discord_days_read": "Days of Discord readings",
	// the engine's measure names (metrics.dev.*, metrics.chain.*, ...) and CoinGecko's code fields
	"commits_4w": "Code changes in 4 weeks", "issue_close_ratio": "Code issues closed against opened",
	"prs_merged_30d": "Code changes accepted in 30 days", "dev_prs_merged_total": "Code changes accepted, all time",
	"dev_stars": "Stars on its code", "dev_forks": "Copies of its code (forks)", "genesis_date": "Start date",
	"description": "CoinGecko's description", "tvl": "Money kept in the app", "tvl_change_30d": "Change in money kept in the app over 30 days",
	"fees_1y": "Fees paid in a year", "fees_30d": "Fees paid in 30 days", "mcap_to_fees": "Market value against a year of fees",
}

// labelOf is a fact's label as the page prints it.
func labelOf(key, label, sym string) string {
	name := key[strings.LastIndex(key, ".")+1:] // metrics.social.discord_members: discord_members
	if key == tokenmeasures.FDVToMarketCap || name == tokenmeasures.FDVToMarketCap {
		coin := sym
		if coin == "" {
			coin = "coin"
		}
		return "Value if every " + coin + " that can exist were out, against the value of those out now"
	}
	if l, ok := packLabels[name]; ok {
		return l
	}
	if m, ok := tokenmeasures.Find(key); ok && m.Label != "" {
		label = m.Label
	}
	l := strings.TrimSpace(label)
	if sym != "" && strings.HasPrefix(strings.ToUpper(l), sym+" ") {
		l = strings.TrimSpace(l[len(sym):])
	}
	if l == "" {
		l = strings.ReplaceAll(name, "_", " ")
	}
	l = noInternal(l)
	return capFirst(l)
}

var liquidityRE = regexp.MustCompile(`(?i)liquidity`)

// noInternal keeps words the page does not use off it.
func noInternal(s string) string { return liquidityRE.ReplaceAllString(s, "money in pools") }

// credit names who a CoinGecko answer is credited to: its on-chain reads
// (pools, trades, holders, a coin's own details) are GeckoTerminal's.
func credit(source, endpoint string) string {
	if source == "CoinGecko" && strings.Contains(endpoint, "/onchain") {
		return "GeckoTerminal"
	}
	return source
}

// sourceWords is where a fact came from, as the page says it.
func sourceWords(source, formula string) string {
	f := strings.ToLower(formula)
	switch {
	case strings.Contains(f, "telegram"):
		return "Telegram"
	case strings.Contains(f, "discord"):
		return "Discord"
	}
	switch source {
	case "coingecko":
		return "CoinGecko"
	case "solana_rpc":
		return "Solana"
	case "defillama":
		return "DefiLlama"
	case "alternative_me":
		return "alternative.me"
	case "github":
		return "GitHub"
	case "news":
		return "News"
	}
	return "Worked out from the facts above"
}

// noteFacts numbers a note's facts in the note's own order, then the
// safety readings the note did not carry, from the daily collection on the
// day the note was written (so a number never changes for a note).
func (s *Service) noteFacts(ctx context.Context, n *notes.NoteOut, mint string) ([]Fact, map[int64]int, error) {
	ids := make([]int64, 0, len(n.Facts))
	for _, f := range n.Facts {
		ids = append(ids, f.ID)
	}
	ep := map[int64]string{}
	if len(ids) > 0 {
		rows, err := s.Pool.Query(ctx, `select f.id, coalesce(x.endpoint, '') from mandate.analyst_fact f left join mandate.response x on x.hash = f.response_hash where f.id = any($1)`, ids)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var id int64
			var e string
			if err := rows.Scan(&id, &e); err != nil {
				rows.Close()
				return nil, nil, err
			}
			ep[id] = e
		}
		rows.Close()
	}
	sym := symOf(n.Token)
	out := []Fact{}
	byID := map[int64]int{}
	have := map[string]bool{}
	for _, f := range n.Facts {
		key := f.Measure
		if key == "" {
			key = f.Name
		}
		at := f.AsOf.UTC()
		x := Fact{N: len(out) + 1, ID: f.ID, Key: key, Group: groupOf(key), Label: labelOf(key, f.Label, sym), Display: displayOf(key, f),
			Source: credit(sourceWords(f.Source, f.Formula), ep[f.ID]), Where: where(ep[f.ID], f.JSONPath), AsOf: &at, ResponseHash: f.ResponseHash,
			Used: []string{}, Trend: []TrendPoint{}, measure: key, value: f.Value}
		if f.Text != nil {
			x.text = *f.Text
		}
		byID[f.ID] = x.N
		have[key] = true
		out = append(out, x)
	}
	day := time.Now().UTC()
	if n.WrittenAt != nil {
		day = n.WrittenAt.UTC()
	}
	for _, m := range []string{tokenmeasures.MintAuthority, tokenmeasures.FreezeAuthority} {
		if have[m] || have["safety."+m] {
			continue
		}
		var text, hash, path, endpoint string
		var at time.Time
		err := s.Pool.QueryRow(ctx, `select coalesce(r.text, ''), r.response_hash, r.json_path, r.fetched_at, coalesce(x.endpoint, '')
			from mandate.collect_reading r left join mandate.response x on x.hash = r.response_hash
			where r.network = 'solana' and r.address = $1 and r.pool = '' and r.measure = $2 and r.day <= $3::date
			order by r.day desc limit 1`, mint, m, day).Scan(&text, &hash, &path, &at, &endpoint)
		if errors.Is(err, pgx.ErrNoRows) || text == "" {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		at = at.UTC()
		out = append(out, Fact{N: len(out) + 1, Key: m, Group: GroupSafety, Label: labelOf(m, "", sym), Display: authorityWords(m, text),
			Source: credit("CoinGecko", endpoint), Where: where(endpoint, path), AsOf: &at, ResponseHash: hash, Used: []string{}, Trend: []TrendPoint{}, measure: m, text: text})
	}
	return out, byID, nil
}

func where(endpoint, path string) string {
	switch {
	case endpoint != "" && path != "":
		return endpoint + " → " + path
	case endpoint != "":
		return endpoint
	}
	return path
}

func displayOf(key string, f notes.Fact) string {
	if f.Text != nil && (key == tokenmeasures.MintAuthority || key == tokenmeasures.FreezeAuthority) {
		return authorityWords(key, *f.Text)
	}
	if f.Display != "" {
		return f.Display
	}
	if f.Text != nil {
		return *f.Text
	}
	return "Could not check"
}

func authorityWords(m, text string) string {
	switch m + ":" + strings.ToLower(text) {
	case tokenmeasures.MintAuthority + ":none":
		return "No one can make more"
	case tokenmeasures.MintAuthority + ":live":
		return "Someone can still make more"
	case tokenmeasures.FreezeAuthority + ":none":
		return "No one can freeze it"
	case tokenmeasures.FreezeAuthority + ":live":
		return "Someone can still freeze it"
	}
	return "Not known"
}

// measureFacts numbers a coin's measures now, for a coin with no note.
func (s *Service) measureFacts(ctx context.Context, c *Coin, base coinpage.Page) {
	sym := c.Symbol
	for _, m := range base.Measures {
		if m.Why != "" || m.Display == "Could not check" {
			label, reason := labelOf(m.ID, m.Label, sym), reasonWords(m.Why)
			if reason == couldNotRead {
				src := "market."
				if strings.Contains(m.Endpoint, "/onchain") {
					src = "geckoterminal."
				}
				reason = unreadLine(src+m.ID, m.Why, label, m.AsOf)
			}
			c.Missing = append(c.Missing, Missing{Group: groupOf(m.ID), Label: label, Reason: reason})
			continue
		}
		f := Fact{N: len(c.Facts) + 1, Key: m.ID, Group: groupOf(m.ID), Label: labelOf(m.ID, m.Label, sym), Display: m.Display,
			Source: credit("CoinGecko", m.Endpoint), Where: where(m.Endpoint, m.JSONPath), AsOf: m.AsOf, ResponseHash: m.ResponseHash, Used: []string{}, Trend: []TrendPoint{},
			measure: m.ID, value: m.Value, text: m.Text}
		if m.ID == tokenmeasures.MintAuthority || m.ID == tokenmeasures.FreezeAuthority {
			f.Display = authorityWords(m.ID, m.Text)
		}
		c.Facts = append(c.Facts, f)
	}
	c.FactsAt = base.MeasuresAt
	s.trends(ctx, c)
}

var factToken = regexp.MustCompile(`\{fact:(\d+)\}`)

// sentenceEnd splits a case into sentences: a full stop, question or
// exclamation mark followed by a space and a capital or a digit.
var sentenceEnd = regexp.MustCompile(`([.!?])\s+([A-Z0-9"{])`)

// claims splits a case into one claim a sentence, each with the numbers of
// the facts it cites, the tokens written out as their numbers' words.
func claims(text string, byID map[int64]int) []Claim {
	out := []Claim{}
	text = strings.TrimSpace(text)
	if text == "" {
		return out
	}
	marked := sentenceEnd.ReplaceAllString(text, "$1\x00$2")
	for _, part := range strings.Split(marked, "\x00") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		c := Claim{Facts: []int{}}
		seen := map[int]bool{}
		for _, m := range factToken.FindAllStringSubmatch(part, -1) {
			id, _ := strconv.ParseInt(m[1], 10, 64)
			if n, ok := byID[id]; ok && !seen[n] {
				seen[n] = true
				c.Facts = append(c.Facts, n)
			}
		}
		c.Text = part
		out = append(out, c)
	}
	return out
}

// renderClaims writes the fact tokens out as the facts' words.
func renderClaims(cs []Claim, text map[int64]string) []Claim {
	for i := range cs {
		cs[i].Text = factToken.ReplaceAllStringFunc(cs[i].Text, func(m string) string {
			id, _ := strconv.ParseInt(m[6:len(m)-1], 10, 64)
			if t, ok := text[id]; ok {
				return t
			}
			return "not known"
		})
	}
	return cs
}

// markUsed tags each fact with where the note uses it, and writes the
// claims' tokens out.
func markUsed(fs []Fact, n *Note, conds []Condition) {
	byN := map[int]*Fact{}
	text := map[int64]string{}
	for i := range fs {
		byN[fs[i].N] = &fs[i]
		if fs[i].ID != 0 {
			text[fs[i].ID] = fs[i].Display
		}
	}
	add := func(num int, tag string) {
		if f, ok := byN[num]; ok {
			for _, t := range f.Used {
				if t == tag {
					return
				}
			}
			f.Used = append(f.Used, tag)
		}
	}
	for _, c := range n.CaseFor {
		for _, x := range c.Facts {
			add(x, "for")
		}
	}
	for _, c := range n.CaseAgainst {
		for _, x := range c.Facts {
			add(x, "against")
		}
	}
	for _, c := range conds {
		if c.Fact != nil {
			add(*c.Fact, fmt.Sprintf("cond:%d", c.N))
		}
	}
	n.CaseFor, n.CaseAgainst = renderClaims(n.CaseFor, text), renderClaims(n.CaseAgainst, text)
}

// trends fills each fact's daily numbers since Mandate began: a
// condition's own checks when one rests on it, else the daily collection.
func (s *Service) trends(ctx context.Context, c *Coin) {
	byFact := map[int]*Condition{}
	for i := range c.Conditions {
		if c.Conditions[i].Fact != nil && c.Conditions[i].Kind == "counted" {
			byFact[*c.Conditions[i].Fact] = &c.Conditions[i]
		}
	}
	for i := range c.Facts {
		f := &c.Facts[i]
		if k, ok := byFact[f.N]; ok {
			var t []TrendPoint
			if k.ValueAtFreeze != nil && c.Note != nil && c.Note.WrittenAt != nil {
				t = append(t, TrendPoint{At: *c.Note.WrittenAt, Value: *k.ValueAtFreeze})
			}
			for _, x := range k.Checks {
				if x.Value != nil {
					t = append(t, TrendPoint{At: x.At, Value: *x.Value})
				}
			}
			if len(t) > 1 {
				f.Trend = t
			}
			continue
		}
		if _, ok := tokenmeasures.Find(f.measure); !ok || f.measure == tokenmeasures.MintAuthority || f.measure == tokenmeasures.FreezeAuthority {
			continue
		}
		rows, err := s.Pool.Query(ctx, `select day, value from mandate.collect_reading where network = 'solana' and address = $1 and pool = ''
			and measure = $2 and value is not null and day >= $3 order by day limit 60`, c.Mint, f.measure, TrendFrom)
		if err != nil {
			continue
		}
		var t []TrendPoint
		for rows.Next() {
			var d time.Time
			var v float64
			if rows.Scan(&d, &v) == nil {
				t = append(t, TrendPoint{At: d.UTC(), Value: v})
			}
		}
		rows.Close()
		if len(t) > 1 {
			f.Trend = t
		}
	}
}

// reasonWords keeps a reason a reader can follow; a source's own error text
// is not one.
func reasonWords(r string) string {
	r = strings.TrimSpace(r)
	low := strings.ToLower(r)
	switch {
	case r == "" || r == "not available":
		return "The source had no number for it when the facts were gathered."
	case plainReason(r) != "":
		return plainReason(r)
	case strings.Contains(low, "http") || strings.Contains(low, "error") || strings.Contains(low, "exception") || strings.Contains(low, "timeout") ||
		strings.Contains(low, "traceback") || strings.Contains(low, "status") || strings.Contains(low, "{"):
		return couldNotRead
	}
	return noInternal(capFirst(strings.TrimSuffix(r, ".")) + ".")
}

// missing lists what Mandate could not check for the note: the pack's own
// list for an engine note; for an earlier note, the measures it had no
// number for; and always the safety readings it could not take.
func (s *Service) missing(fs []Fact, th *thesisRow) []Missing {
	out := []Missing{}
	have := map[string]bool{}
	for _, f := range fs {
		have[f.Key] = true
		if _, name, ok := strings.Cut(f.Key, "."); ok {
			have[name] = true
		}
	}
	sym := ""
	if th != nil && len(th.missing) > 0 {
		for _, m := range th.missing {
			if have[m.Field] {
				continue
			}
			label, reason := labelOf(m.Field, "", sym), reasonWords(m.Reason)
			if reason == couldNotRead {
				reason = unreadLine(m.Field, m.Reason, label, th.packAt)
			}
			out = append(out, Missing{Group: groupOf(m.Field), Label: label, Reason: reason})
		}
	} else {
		for _, m := range tokenmeasures.Registry {
			if have[m.ID] || m.ListedOnly {
				continue
			}
			out = append(out, Missing{Group: groupOf(m.ID), Label: capFirst(noInternal(m.Label)), Reason: "Mandate had no number for it when the note was written."})
		}
	}
	out = append(out, Missing{Group: GroupSafety, Label: "Whether Solana and CoinGecko agree on who can make more of it or freeze it",
		Reason: "Mandate did not read this coin on Solana for its note."})
	sort.SliceStable(out, func(i, j int) bool { return groupRank[out[i].Group] < groupRank[out[j].Group] })
	return out
}

var groupRank = map[string]int{GroupSocial: 0, GroupNews: 1, GroupHolders: 2, GroupLiquidity: 3, GroupSafety: 4, GroupMarket: 5}

// levels is the five check tiles: each one's state word and one reason,
// worked out in code from the facts and the conditions resting on them.
func levels(sym string, fs []Fact, conds []Condition, th *thesisRow) map[string]Level {
	out := map[string]Level{}
	byN := map[int]string{}
	count := map[string]int{}
	for _, f := range fs {
		byN[f.N] = f.Group
		count[f.Group]++
	}
	worst := map[string]*Condition{}
	rank := map[string]int{Broken: 3, Out: 2, Unknown: 1, Holds: 0}
	for i := range conds {
		c := &conds[i]
		g := ""
		switch {
		case c.Kind == "event":
			g = GroupNews
		case c.Fact != nil:
			g = byN[*c.Fact]
		}
		if g == "" {
			continue
		}
		if w, ok := worst[g]; !ok || rank[c.State] > rank[w.State] {
			worst[g] = c
		}
	}
	for _, g := range []string{GroupSocial, GroupNews, GroupHolders, GroupLiquidity} {
		if w, ok := worst[g]; ok {
			t := strings.TrimSuffix(w.Text, ".")
			switch w.State {
			case Broken:
				out[g] = Level{"risk", "A condition broke: " + lowerFirst(t) + "."}
			case Out:
				out[g] = Level{"watch", "Outside its limit: " + lowerFirst(t) + "."}
			case Unknown:
				out[g] = Level{"unknown", "Mandate could not check " + lowerFirst(t) + " at the last check."}
			default:
				out[g] = Level{"ok", "Every condition on it is within its limit."}
			}
			continue
		}
		n := count[g]
		switch {
		case g == GroupNews && th != nil && len(th.news) > 0:
			out[g] = Level{"ok", fmt.Sprintf("Mandate read %d %s. No condition rests on the news.", len(th.news), plural(len(th.news), "article", "articles"))}
		case g == GroupNews:
			out[g] = Level{"unknown", fmt.Sprintf("Mandate has not read the news on %s yet.", sym)}
		case n == 0 && g == GroupSocial:
			out[g] = Level{"unknown", fmt.Sprintf("Mandate has no Telegram or Discord numbers for %s yet.", sym)}
		case n == 0:
			out[g] = Level{"unknown", "Mandate has no facts on this."}
		case g == GroupHolders && top10Level(fs) != nil:
			out[g] = *top10Level(fs)
		default:
			out[g] = Level{"ok", fmt.Sprintf("%d %s, nothing out of line.", n, plural(n, "fact", "facts"))}
		}
	}
	out[GroupSafety] = safetyLevel(sym, fs)
	return out
}

func safetyLevel(sym string, fs []Fact) Level {
	var mint, freeze string
	for _, f := range fs {
		switch f.measure {
		case tokenmeasures.MintAuthority, "safety.mint_authority":
			mint = strings.ToLower(f.text)
		case tokenmeasures.FreezeAuthority, "safety.freeze_authority":
			freeze = strings.ToLower(f.text)
		}
	}
	switch {
	case mint == "live" && freeze == "live":
		return Level{"risk", fmt.Sprintf("Someone can still make more %s and freeze it.", sym)}
	case mint == "live":
		return Level{"risk", fmt.Sprintf("Someone can still make more %s.", sym)}
	case freeze == "live":
		return Level{"risk", fmt.Sprintf("Someone can still freeze %s.", sym)}
	case mint == "none" && freeze == "none":
		return Level{"ok", fmt.Sprintf("No one can make more %s or freeze it.", sym)}
	}
	return Level{"unknown", "Mandate could not read who can make more of it or freeze it."}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// top10Level reads the share held by the 10 largest wallets: over 40% is
// worth watching, over 60% at risk. Nil when the share is not known.
func top10Level(fs []Fact) *Level {
	for _, f := range fs {
		if f.measure != tokenmeasures.Top10Share || f.value == nil {
			continue
		}
		v := *f.value
		if v <= 1 {
			v *= 100
		}
		switch {
		case v > 60:
			return &Level{"risk", "The 10 largest wallets hold more than 60%."}
		case v > 40:
			return &Level{"watch", "The 10 largest wallets hold more than 40%."}
		}
		return nil
	}
	return nil
}

// groupTitle is each check tile's name, as the page prints it.
var groupTitle = map[string]string{GroupSocial: "Social activity", GroupNews: "News", GroupHolders: "Holders", GroupLiquidity: "Pools and trading", GroupSafety: "Safety"}

// groupGaps lists each check with no facts at all as something Mandate
// could not check, with the tile's reason.
func groupGaps(c *Coin) {
	// one line per thing missing: two sources of the same measure
	// (social.x and metrics.social.x) read as one, the first reason kept
	seen := map[string]bool{}
	kept := c.Missing[:0]
	for _, m := range c.Missing {
		if k := strings.ToLower(m.Label); !seen[k] {
			seen[k] = true
			kept = append(kept, m)
		}
	}
	c.Missing = kept
	have := map[string]bool{}
	for _, f := range c.Facts {
		have[f.Group] = true
	}
	for _, m := range c.Missing {
		if m.Label == groupTitle[m.Group] {
			have[m.Group] = true
		}
	}
	for _, g := range []string{GroupSocial, GroupNews, GroupHolders, GroupLiquidity, GroupSafety} {
		if l, ok := c.Checks[g]; ok && l.Level == "unknown" && !have[g] {
			c.Missing = append(c.Missing, Missing{Group: g, Label: groupTitle[g], Reason: l.Reason})
		}
	}
}
