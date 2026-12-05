package portfolio

// Portfolio ideas: similar assets for what the book holds (the daily
// portfolio review, review.go). Found and ranked in code from what the
// Mandate already keeps, with no AI and no network:
//
//   - a stock's theme peers (the themes it is a member of), the other
//     holdings of the sector and thematic ETFs that hold it
//     (theme_etf_holdings), and the stocks Mandate knows in its
//     industry, SEC industry or sector (equity identity, subjects.meta);
//   - a coin's CoinGecko categories (coin_categories, broad ones left out),
//     its themes and the coins that move with them (theme_peers);
//   - Mandate's own research: an asset whose newest report calls it
//     undervalued counts as a source when it is related to a position.
//
// Then filtered to mid and high caps (portfolio_ideas_min_stock_mcap_usd,
// default $2B; portfolio_ideas_min_crypto_mcap_usd, default $100M; an asset
// whose size is not known is left out) and the safety check's own floors
// (a stock's price and 20 day dollar volume, a coin's volume against its
// size, the blocklist), never an ETF, a stablecoin, a position already held
// or an asset the operator rejected. Ranked by how closely it is related,
// its 30 day strength against the benchmark (SPY, or BTC), its research's
// value gap where there is one, and its theme's status. The top
// portfolio_ideas_daily new ones go on Mandate's list Portfolio ideas
// with their reason; one cheap call a day (idea_lines) writes why each fits
// next to its position. An idea the operator rejects stays on the list,
// marked rejected, and is never suggested again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/core/internal/gate"
	"github.com/mide-clp/mandate/research/core/internal/labels"
)

// IdeasListName is Mandate's second list.
const (
	IdeasListName = "Portfolio ideas"
	IdeasPurpose  = "portfolio_ideas"
)

// Source weights: how closely a relation ties an idea to its position.
var sourceWeight = map[string]float64{
	"theme": 3, "industry": 2.5, "sic": 2, "etf": 2, "category": 2, "moves_with": 1.5, "sector": 1,
}

// excludedCategories are CoinGecko categories too broad to make two coins
// similar, and the stablecoins, which are never an idea.
var excludedCategories = map[string]bool{"decentralized-finance-defi": true, "governance": true, "infrastructure": true, "dao": true,
	"defi": true, "analytics": true, "yield-farming": true, "smart-contract-platform": true,
	"stablecoins": true, "usd-stablecoin": true, "fiat-backed-stablecoin": true, "eur-stablecoin": true,
	"binance-alpha-spotlight": true, "coinbase-50-index": true, "made-in-usa": true, "world-liberty-financial-portfolio": true}

var stableCategories = []string{"stablecoins", "usd-stablecoin", "fiat-backed-stablecoin", "eur-stablecoin", "yield-bearing-stablecoins"}

// cgMarket is a category member as the themes cache keeps it
// (coingecko_reads, kind category_members).
type cgMarket struct {
	ID        string  `json:"id"`
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	Price     float64 `json:"price"`
	MarketCap float64 `json:"market_cap"`
	Volume    float64 `json:"volume"`
}

// IdeaCandidate is one similar asset as the ranking sees it.
type IdeaCandidate struct {
	Key               string   `json:"key"` // us:TICKER or a CoinGecko id
	Market            string   `json:"market"`
	Symbol            string   `json:"symbol"`
	Name              string   `json:"name"`
	SubjectID         string   `json:"subject_id,omitempty"`
	SourceSubjectID   string   `json:"source_subject_id"`
	SourcePortfolioID string   `json:"source_portfolio_id"`
	SourceTicker      string   `json:"source_ticker"`
	Sources           []string `json:"sources"`
	Relations         []string `json:"relations"`
	MarketCap         *float64 `json:"market_cap"`
	Price             *float64 `json:"price"`
	Volume            *float64 `json:"volume"`        // a coin's 24 hour volume
	DollarVolume      *float64 `json:"dollar_volume"` // a stock's 20 day dollar volume
	Rel30             *float64 `json:"rel_30d"`       // % against SPY or BTC over 30 days
	ValueGap          *float64 `json:"value_gap_pct"` // its newest report's gap, + below value
	ValueWord         string   `json:"value_word,omitempty"`
	Favourable        bool     `json:"favourable"`
	ThemeStatus       string   `json:"theme_status,omitempty"`
	Score             float64  `json:"score"`
	Rejected          bool     `json:"-"`
	Held              bool     `json:"-"`
	Stable            bool     `json:"-"`
}

// IdeaFloors are the filters every idea passes.
type IdeaFloors struct {
	MinStockMcap, MinCryptoMcap float64
	MinStockPrice               float64
	MinStockDollarVolume        float64
	MinVolToMcap                float64
	Blocklist                   []string
}

// FilterIdea says whether a candidate may be suggested, or why not.
func FilterIdea(c IdeaCandidate, fl IdeaFloors) (bool, string) {
	switch {
	case c.Held:
		return false, "already held"
	case c.Rejected:
		return false, "rejected"
	case c.Stable:
		return false, "a stablecoin"
	case c.Market == "stocks" && equity.IsYardstick(strings.TrimPrefix(c.Key, "us:")):
		return false, "an ETF"
	}
	for _, b := range fl.Blocklist {
		b = strings.ToLower(strings.TrimSpace(b))
		if b != "" && (b == strings.ToLower(c.Key) || b == strings.ToLower(c.Symbol) || b == strings.ToLower(strings.TrimPrefix(c.Key, "us:"))) {
			return false, "on the blocklist"
		}
	}
	floor := fl.MinCryptoMcap
	if c.Market == "stocks" {
		floor = fl.MinStockMcap
	}
	if c.MarketCap == nil || *c.MarketCap <= 0 {
		return false, "size not known"
	}
	if *c.MarketCap < floor {
		return false, "below the market cap floor"
	}
	if c.Market == "stocks" {
		if c.Price != nil && fl.MinStockPrice > 0 && *c.Price < fl.MinStockPrice {
			return false, "below the price floor"
		}
		if c.DollarVolume != nil && fl.MinStockDollarVolume > 0 && *c.DollarVolume < fl.MinStockDollarVolume {
			return false, "too little trading"
		}
	} else if c.Volume != nil && fl.MinVolToMcap > 0 && *c.Volume/(*c.MarketCap) < fl.MinVolToMcap {
		return false, "too little trading for its size"
	}
	return true, ""
}

// ScoreIdea ranks a candidate: how closely it is related (the sum of its
// sources' weights, at most 6), plus up to 2 for its 30 day strength
// against the benchmark, up to 1.5 for its research's value gap (or as
// much off for a gap the other way), 2 for a favourable research call,
// and half a point for an active theme (half off for a weakening one).
func ScoreIdea(c IdeaCandidate) float64 {
	rel := 0.0
	seen := map[string]bool{}
	for _, s := range c.Sources {
		if !seen[s] {
			seen[s] = true
			rel += sourceWeight[s]
		}
	}
	rel = math.Min(rel, 6)
	s := rel
	if c.Rel30 != nil {
		s += math.Max(-2, math.Min(2, *c.Rel30/10))
	}
	if c.ValueGap != nil {
		s += math.Max(-1.5, math.Min(1.5, *c.ValueGap/20))
	}
	if c.Favourable {
		s += 2
	}
	switch c.ThemeStatus {
	case "active":
		s += 0.5
	case "weakening":
		s -= 0.5
	}
	return math.Round(s*100) / 100
}

// mergeCandidate folds b into a (the same asset found again).
func mergeCandidate(a *IdeaCandidate, b IdeaCandidate) {
	for _, s := range b.Sources {
		if !hasStr(a.Sources, s) {
			a.Sources = append(a.Sources, s)
		}
	}
	for _, r := range b.Relations {
		if !hasStr(a.Relations, r) {
			a.Relations = append(a.Relations, r)
		}
	}
	if a.ThemeStatus != "active" && b.ThemeStatus != "" {
		a.ThemeStatus = b.ThemeStatus
	}
	if a.Name == "" {
		a.Name = b.Name
	}
	if a.Symbol == "" {
		a.Symbol = b.Symbol
	}
}

func hasStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// RankIdeas scores and orders candidates (best first, then the larger, then
// by key), at most perSource from any one position while others have
// candidates, and returns the top n.
func RankIdeas(cs []IdeaCandidate, n, perSource int) []IdeaCandidate {
	for i := range cs {
		cs[i].Score = ScoreIdea(cs[i])
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Score != cs[j].Score {
			return cs[i].Score > cs[j].Score
		}
		mi, mj := 0.0, 0.0
		if cs[i].MarketCap != nil {
			mi = *cs[i].MarketCap
		}
		if cs[j].MarketCap != nil {
			mj = *cs[j].MarketCap
		}
		if mi != mj {
			return mi > mj
		}
		return cs[i].Key < cs[j].Key
	})
	var out, rest []IdeaCandidate
	per := map[string]int{}
	for _, c := range cs {
		if len(out) >= n {
			break
		}
		if perSource > 0 && per[c.SourceSubjectID] >= perSource {
			rest = append(rest, c)
			continue
		}
		per[c.SourceSubjectID]++
		out = append(out, c)
	}
	for _, c := range rest {
		if len(out) >= n {
			break
		}
		out = append(out, c)
	}
	return out
}

func capWord(v float64) string {
	switch {
	case v >= 1e12:
		return fmt.Sprintf("$%.1fT", v/1e12)
	case v >= 1e9:
		return fmt.Sprintf("$%.1fB", v/1e9)
	}
	return fmt.Sprintf("$%.0fM", v/1e6)
}

// IdeaReason is the idea's reason in code, a research note: how it is
// related to the position, its strength, its size.
func IdeaReason(c IdeaCandidate) string {
	rel := joinWords(firstN(c.Relations, 2))
	if rel == "" {
		rel = "related to it"
	}
	parts := []string{fmt.Sprintf("Similar to %s: %s", c.SourceTicker, rel)}
	bench := "BTC"
	if c.Market == "stocks" {
		bench = "SPY"
	}
	if c.Rel30 != nil {
		dir := "ahead of"
		if *c.Rel30 < 0 {
			dir = "behind"
		}
		parts = append(parts, fmt.Sprintf("%.0f%% %s %s over 30 days", math.Abs(*c.Rel30), dir, bench))
	}
	if c.Favourable {
		parts = append(parts, "our research calls it undervalued")
	}
	if c.MarketCap != nil {
		parts = append(parts, "market cap "+capWord(*c.MarketCap))
	}
	return strings.Join(parts, "; ") + "."
}

// ---- gathering, from the tables ----

// positionKey is a held asset as the theme tables name it: us:TICKER for a
// stock, its CoinGecko id for a coin or token (when known).
type positionKey struct {
	SubjectID, PortfolioID, Ticker, Kind, Key, Market string
	Sector, Industry, SIC                             string
}

func stockKey(t string) string {
	return "us:" + strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(t), ".", "-"))
}

func heldKeys(ctx context.Context, pool *pgxpool.Pool) ([]positionKey, error) {
	rows, err := pool.Query(ctx, `select distinct on (s.id) s.id::text, p.portfolio_id::text, coalesce(s.symbol, s.name, s.identifier, ''), s.kind,
			coalesce(s.identifier, ''), coalesce(s.meta->>'coingecko_id', ''), coalesce(t.coingecko_id, ''),
			coalesce(s.meta->>'sector', ''), coalesce(s.meta->>'industry', ''), coalesce(s.meta->>'sic_description', '')
		from portfolio_positions p join subjects s on s.id = p.subject_id left join subject_tokens t on t.subject_id = s.id
		where p.status = 'open' and p.qty > 0 and s.kind not in ('fx', 'cash')
		order by s.id, p.invested desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []positionKey
	for rows.Next() {
		var k positionKey
		var ident, metaCG, tokCG string
		if err := rows.Scan(&k.SubjectID, &k.PortfolioID, &k.Ticker, &k.Kind, &ident, &metaCG, &tokCG, &k.Sector, &k.Industry, &k.SIC); err != nil {
			return nil, err
		}
		switch {
		case k.Kind == "stock":
			k.Key, k.Market = stockKey(ident), "stocks"
		case k.Kind == "coin":
			k.Key, k.Market = ident, "crypto"
		case metaCG != "":
			k.Key, k.Market = metaCG, "crypto"
		case tokCG != "":
			k.Key, k.Market = tokCG, "crypto"
		default:
			k.Market = "crypto"
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func numOf(raw []byte, keys ...string) *float64 {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	for _, k := range keys {
		if v, ok := m[k].(float64); ok {
			return &v
		}
	}
	return nil
}

// gatherCandidates reads every related asset of every held position.
func gatherCandidates(ctx context.Context, pool *pgxpool.Pool, held []positionKey) ([]IdeaCandidate, error) {
	var out []IdeaCandidate
	add := func(c IdeaCandidate) { out = append(out, c) }
	for _, p := range held {
		if p.Key == "" && p.Market == "crypto" {
			continue
		}
		base := IdeaCandidate{Market: p.Market, SourceSubjectID: p.SubjectID, SourcePortfolioID: p.PortfolioID, SourceTicker: p.Ticker}
		// themes it belongs to, and their other members
		if p.Key != "" {
			rows, err := pool.Query(ctx, `select t.name, t.status, m2.coingecko_id, coalesce(m2.symbol, ''), coalesce(m2.name, ''), m2.numbers
				from theme_members m join themes t on t.id = m.theme_id join theme_members m2 on m2.theme_id = t.id
				where m.coingecko_id = $1 and m.removed_at is null and m.role <> 'excluded'
				  and m2.removed_at is null and m2.role <> 'excluded' and m2.coingecko_id <> $1
				  and t.status in ('proposed', 'active', 'weakening') limit 200`, p.Key)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var name, status, key, sym, nm string
				var nums []byte
				if rows.Scan(&name, &status, &key, &sym, &nm, &nums) != nil {
					continue
				}
				c := base
				c.Key, c.Symbol, c.Name, c.ThemeStatus = key, sym, nm, status
				c.Sources, c.Relations = []string{"theme"}, []string{fmt.Sprintf("in the theme %s (%s)", name, map[string]string{"active": "adopted", "proposed": "proposed", "weakening": "weakening"}[status])}
				c.MarketCap = numOf(nums, "market_cap")
				c.DollarVolume = numOf(nums, "dollar_volume_20d")
				if p.Market == "stocks" {
					c.Rel30 = numOf(nums, "rel_spy_30d")
				} else {
					c.Rel30 = numOf(nums, "rel_btc_30d")
				}
				if strings.HasPrefix(key, "us:") {
					c.Market = "stocks"
					if c.Symbol == "" {
						c.Symbol = strings.TrimPrefix(key, "us:")
					}
				} else {
					c.Market = "crypto"
				}
				if c.Market == p.Market {
					add(c)
				}
			}
			rows.Close()
		}
		if p.Market == "stocks" {
			t := strings.TrimPrefix(p.Key, "us:")
			alts := []string{t, strings.ReplaceAll(t, "-", ".")}
			rows, err := pool.Query(ctx, `select etf, holdings from theme_etf_holdings
				where holdings @> jsonb_build_array(jsonb_build_object('ticker', $1::text)) or holdings @> jsonb_build_array(jsonb_build_object('ticker', $2::text))`,
				alts[0], alts[1])
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var etf string
				var raw []byte
				if rows.Scan(&etf, &raw) != nil {
					continue
				}
				var hs []equity.Holding
				_ = json.Unmarshal(raw, &hs)
				label := etf
				if e, ok := equity.ETFByTicker(etf); ok {
					label = fmt.Sprintf("%s (%s)", etf, strings.ToLower(e.Name))
				}
				for _, h := range hs {
					k := stockKey(h.Ticker)
					if h.Ticker == "" || k == p.Key {
						continue
					}
					c := base
					c.Key, c.Symbol, c.Name = k, strings.TrimPrefix(k, "us:"), h.Name
					c.Sources, c.Relations = []string{"etf"}, []string{"a fellow holding of " + label}
					add(c)
				}
			}
			rows.Close()
			// the stocks Mandate knows in its industry or sector
			if p.Industry != "" || p.Sector != "" || p.SIC != "" {
				rows, err := pool.Query(ctx, `select s.id::text, coalesce(s.identifier, ''), coalesce(s.symbol, ''), coalesce(s.name, ''),
						coalesce(s.meta->>'industry', ''), coalesce(s.meta->>'sector', ''), coalesce(s.meta->>'sic_description', '')
					from subjects s where s.kind = 'stock' and s.id <> $1 and coalesce(s.identifier, '') <> ''
					  and ((s.meta->>'industry' = $2 and $2 <> '') or (s.meta->>'sic_description' = $4 and $4 <> '') or (s.meta->>'sector' = $3 and $3 <> ''))
					limit 100`, p.SubjectID, p.Industry, p.Sector, p.SIC)
				if err != nil {
					return nil, err
				}
				for rows.Next() {
					var id, ident, sym, nm, ind, sec, sic string
					if rows.Scan(&id, &ident, &sym, &nm, &ind, &sec, &sic) != nil {
						continue
					}
					c := base
					c.Key, c.SubjectID, c.Symbol, c.Name = stockKey(ident), id, sym, nm
					switch {
					case p.Industry != "" && ind == p.Industry:
						c.Sources, c.Relations = []string{"industry"}, []string{"the same industry (" + ind + ")"}
					case p.SIC != "" && sic == p.SIC:
						c.Sources, c.Relations = []string{"sic"}, []string{"the same SEC industry (" + strings.ToLower(sic) + ")"}
					default:
						c.Sources, c.Relations = []string{"sector"}, []string{"the same sector (" + sec + ")"}
					}
					add(c)
				}
				rows.Close()
			}
		} else if p.Key != "" {
			rows, err := pool.Query(ctx, `select c2.coin_id, c.category_id,
					coalesce((select s.name from category_snapshots s where s.category_id = c.category_id order by s.day desc limit 1), c.category_id)
				from coin_categories c join coin_categories c2 on c2.category_id = c.category_id
				where c.coin_id = $1 and c2.coin_id <> $1 limit 400`, p.Key)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var coin, cat, catName string
				if rows.Scan(&coin, &cat, &catName) != nil || excludedCategories[cat] {
					continue
				}
				c := base
				c.Key, c.Sources, c.Relations = coin, []string{"category"}, []string{"the same CoinGecko category (" + catName + ")"}
				add(c)
			}
			rows.Close()
			rows, err = pool.Query(ctx, `select distinct pe.coingecko_id, coalesce(pe.symbol, ''), coalesce(pe.name, ''), t.name
				from theme_members m join themes t on t.id = m.theme_id join theme_peers pe on pe.theme_id = t.id
				where m.coingecko_id = $1 and m.removed_at is null and t.status in ('proposed', 'active', 'weakening') and pe.coingecko_id <> $1 limit 50`, p.Key)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var coin, sym, nm, theme string
				if rows.Scan(&coin, &sym, &nm, &theme) != nil {
					continue
				}
				c := base
				c.Key, c.Symbol, c.Name = coin, sym, nm
				c.Sources, c.Relations = []string{"moves_with"}, []string{"moves with the theme " + theme}
				add(c)
			}
			rows.Close()
		}
	}
	return out, nil
}

// enrich fills each candidate's size, price, volume and strength from the
// daily bars (theme_member_daily) and the CoinGecko cache, its subject,
// research and status, and marks what is held, rejected or a stablecoin.
func enrich(ctx context.Context, pool *pgxpool.Pool, cs map[string]*IdeaCandidate, heldSet map[string]bool, now time.Time) error {
	keys := make([]string, 0, len(cs))
	for k := range cs {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return nil
	}
	since := now.AddDate(0, 0, -45).Format("2006-01-02")
	type bar struct {
		day              string
		price, mcap, vol *float64
	}
	series := map[string][]bar{}
	rows, err := pool.Query(ctx, `select coingecko_id, day::text, price_usd, market_cap, volume_usd from theme_member_daily
		where coingecko_id = any($1) and day >= $2::date order by coingecko_id, day`, append(keys, "us:SPY", "bitcoin"), since)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var b bar
		if rows.Scan(&k, &b.day, &b.price, &b.mcap, &b.vol) == nil {
			series[k] = append(series[k], b)
		}
	}
	rows.Close()
	last := func(k string) (bar, bool) {
		s := series[k]
		for i := len(s) - 1; i >= 0; i-- {
			if s[i].price != nil {
				return s[i], true
			}
		}
		return bar{}, false
	}
	ret30 := func(k string) (float64, bool) {
		s := series[k]
		l, ok := last(k)
		if !ok || l.price == nil || *l.price <= 0 {
			return 0, false
		}
		lt, _ := time.Parse("2006-01-02", l.day)
		cut := lt.AddDate(0, 0, -30).Format("2006-01-02")
		for i := len(s) - 1; i >= 0; i-- {
			if s[i].day <= cut && s[i].price != nil && *s[i].price > 0 {
				return *l.price / *s[i].price - 1, true
			}
		}
		return 0, false
	}
	// the CoinGecko cache: a coin's size, price and volume from a category read
	cg := map[string]cgMarket{}
	if rows, err := pool.Query(ctx, `select e from coingecko_reads r, jsonb_array_elements(r.body) e
		where r.kind = 'category_members' and jsonb_typeof(r.body) = 'array' and e->>'id' = any($1) order by r.read_at`, keys); err == nil {
		for rows.Next() {
			var raw []byte
			var m cgMarket
			if rows.Scan(&raw) == nil && json.Unmarshal(raw, &m) == nil && m.ID != "" {
				cg[m.ID] = m
			}
		}
		rows.Close()
	}
	stable := map[string]bool{}
	if rows, err := pool.Query(ctx, `select distinct coin_id from coin_categories where coin_id = any($1) and category_id = any($2)`, keys, stableCategories); err == nil {
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil {
				stable[k] = true
			}
		}
		rows.Close()
	}
	for k, c := range cs {
		c.Held = heldSet[k]
		c.Stable = stable[k]
		if l, ok := last(k); ok {
			c.Price = l.price
			if l.mcap != nil && *l.mcap > 0 {
				c.MarketCap = l.mcap
			}
			if c.Market == "crypto" && l.vol != nil {
				c.Volume = l.vol
			}
		}
		if m, ok := cg[k]; ok {
			if c.MarketCap == nil && m.MarketCap > 0 {
				v := m.MarketCap
				c.MarketCap = &v
			}
			if c.Price == nil && m.Price > 0 {
				v := m.Price
				c.Price = &v
			}
			if c.Volume == nil && m.Volume > 0 {
				v := m.Volume
				c.Volume = &v
			}
			if c.Symbol == "" {
				c.Symbol = strings.ToUpper(m.Symbol)
			}
			if c.Name == "" {
				c.Name = m.Name
			}
		}
		bench := "bitcoin"
		if c.Market == "stocks" {
			bench = "us:SPY"
		}
		if r, ok := ret30(k); ok {
			if b, ok := ret30(bench); ok && b > -1 {
				v := math.Round(((1+r)/(1+b)-1)*1000) / 10
				c.Rel30 = &v
			}
		}
	}
	// subjects, research and rejection
	for k, c := range cs {
		var sid, status string
		var err error
		if c.Market == "stocks" {
			err = pool.QueryRow(ctx, `select id::text, status from subjects where kind = 'stock' and upper(replace(identifier, '.', '-')) = $1
				order by (coalesce(meta->>'cik', '') <> '') desc, created_at limit 1`, strings.TrimPrefix(k, "us:")).Scan(&sid, &status)
		} else {
			err = pool.QueryRow(ctx, `select s.id::text, s.status from subjects s left join subject_tokens t on t.subject_id = s.id
				where (s.kind = 'coin' and s.identifier = $1) or s.meta->>'coingecko_id' = $1 or t.coingecko_id = $1
				order by (s.kind = 'coin') desc, s.created_at limit 1`, k).Scan(&sid, &status)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		c.SubjectID = sid
		c.Rejected = status == "dropped"
		if heldSet["subject:"+sid] {
			c.Held = true
		}
		var word, dir *string
		var gap *float64
		var at *time.Time
		if err := pool.QueryRow(ctx, `select value_word, direction, value_gap_pct::float8, created_at from reports where subject_id = $1 order by created_at desc limit 1`, sid).
			Scan(&word, &dir, &gap, &at); err == nil && at != nil && now.Sub(*at) < 120*24*time.Hour {
			c.ValueGap = gap
			if word != nil {
				c.ValueWord = *word
			}
			if (word != nil && strings.Contains(strings.ToLower(*word), "undervalued")) || (dir != nil && *dir == "undervalued") {
				c.Favourable = true
				if !hasStr(c.Sources, "research") {
					c.Sources = append(c.Sources, "research")
				}
			}
		}
	}
	return nil
}

// FindIdeas gathers, filters and ranks today's similar assets: every
// candidate that passes, best first, with the ones already on the list
// marked (listed).
func FindIdeas(ctx context.Context, pool *pgxpool.Pool, k ReviewKnobs, now time.Time) ([]IdeaCandidate, map[string]string, error) {
	held, err := heldKeys(ctx, pool)
	if err != nil {
		return nil, nil, err
	}
	heldSet := map[string]bool{}
	for _, h := range held {
		if h.Key != "" {
			heldSet[h.Key] = true
		}
		heldSet["subject:"+h.SubjectID] = true
	}
	raw, err := gatherCandidates(ctx, pool, held)
	if err != nil {
		return nil, nil, err
	}
	// one candidate per asset per position, then one per asset (its best position)
	by := map[string]*IdeaCandidate{}
	order := []string{}
	for _, c := range raw {
		if c.Key == "" {
			continue
		}
		id := c.Key + "|" + c.SourceSubjectID
		if x, ok := by[id]; ok {
			mergeCandidate(x, c)
			continue
		}
		cc := c
		by[id] = &cc
		order = append(order, id)
	}
	perAsset := map[string]*IdeaCandidate{}
	for _, id := range order {
		c := by[id]
		perAsset[c.Key] = c // enrich reads per asset; positions share the asset's numbers
	}
	if err := enrich(ctx, pool, perAsset, heldSet, now); err != nil {
		return nil, nil, err
	}
	g := gate.Load(ctx, pool)
	fl := IdeaFloors{MinStockMcap: k.MinStockMcap, MinCryptoMcap: k.MinCryptoMcap, MinStockPrice: g.MinStockPriceUSD,
		MinStockDollarVolume: g.MinStockDollarVolumeUSD, MinVolToMcap: g.MinVolToMcap, Blocklist: g.Blocklist}
	why := map[string]string{}
	var passed []IdeaCandidate
	best := map[string]int{}
	for _, id := range order {
		c := *by[id]
		e := perAsset[c.Key]
		c.MarketCap, c.Price, c.Volume, c.Rel30, c.ValueGap, c.ValueWord, c.Favourable = e.MarketCap, e.Price, e.Volume, e.Rel30, e.ValueGap, e.ValueWord, e.Favourable
		c.SubjectID, c.Held, c.Rejected, c.Stable = e.SubjectID, e.Held, e.Rejected, e.Stable
		if c.Symbol == "" {
			c.Symbol = e.Symbol
		}
		if c.Name == "" {
			c.Name = e.Name
		}
		if c.DollarVolume == nil {
			c.DollarVolume = e.DollarVolume
		}
		if c.Favourable && !hasStr(c.Sources, "research") {
			c.Sources = append(c.Sources, "research")
		}
		if ok, w := FilterIdea(c, fl); !ok {
			why[c.Key] = w
			continue
		}
		c.Score = ScoreIdea(c)
		if i, ok := best[c.Key]; ok {
			if c.Score > passed[i].Score {
				passed[i] = c
			}
			continue
		}
		best[c.Key] = len(passed)
		passed = append(passed, c)
	}
	return passed, why, nil
}

// ensureIdeasList returns the Portfolio ideas list's id, creating it.
func ensureIdeasList(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (string, error) {
	var id string
	err := q.QueryRow(ctx, `insert into watchlists (owner, name, purpose) values ('mandate', $1, $2)
		on conflict (purpose) where purpose is not null do update set name = watchlists.name returning id::text`, IdeasListName, IdeasPurpose).Scan(&id)
	return id, err
}

// ideaSubject finds or makes the subject of an idea, as the list's add would.
func ideaSubject(ctx context.Context, pool *pgxpool.Pool, c IdeaCandidate) (string, bool, error) {
	if c.SubjectID != "" {
		return c.SubjectID, false, nil
	}
	var kind, ident, sym string
	if c.Market == "stocks" {
		kind, ident = "stock", strings.TrimPrefix(c.Key, "us:")
		sym = ident
	} else {
		kind, ident, sym = "coin", c.Key, strings.ToUpper(c.Symbol)
	}
	var name any
	if c.Name != "" {
		name = c.Name
	}
	var symArg any
	if sym != "" {
		symArg = sym
	}
	var id string
	err := pool.QueryRow(ctx, `insert into subjects (kind, identifier, name, symbol, status) values ($1, $2, $3, $4, 'candidate')
		on conflict do nothing returning id::text`, kind, ident, name, symArg).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pool.QueryRow(ctx, `select id::text from subjects where kind = $1 and identifier = $2 order by created_at limit 1`, kind, ident).Scan(&id)
		return id, false, err
	}
	return id, err == nil, err
}

// NewIdea is one idea the pass added.
type NewIdea struct {
	ID        string `json:"id"`
	SubjectID string `json:"subject_id"`
	Symbol    string `json:"symbol"`
}

// RefreshIdeas finds today's ideas and adds the top new ones to Portfolio
// ideas (an idea already listed is kept, with its numbers refreshed; a
// rejected one is never added again). Returns the new ones.
func RefreshIdeas(ctx context.Context, pool *pgxpool.Pool, rid string, k ReviewKnobs, now time.Time) ([]NewIdea, error) {
	if k.IdeasDaily <= 0 {
		return nil, nil
	}
	found, _, err := FindIdeas(ctx, pool, k, now)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	rows, err := pool.Query(ctx, `select key from portfolio_ideas`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key string
		if rows.Scan(&key) == nil {
			listed[key] = true
		}
	}
	rows.Close()
	var fresh []IdeaCandidate
	for _, c := range found {
		if listed[c.Key] {
			sig, _ := json.Marshal(c)
			if _, err := pool.Exec(ctx, `update portfolio_ideas set last_seen_at = now(), score = $2, signals = $3 where key = $1`, c.Key, c.Score, sig); err != nil {
				return nil, err
			}
			continue
		}
		fresh = append(fresh, c)
	}
	top := RankIdeas(fresh, k.IdeasDaily, 2)
	if len(top) == 0 {
		return nil, nil
	}
	listID, err := ensureIdeasList(ctx, pool)
	if err != nil {
		return nil, err
	}
	var out []NewIdea
	for _, c := range top {
		sid, created, err := ideaSubject(ctx, pool, c)
		if err != nil {
			return nil, err
		}
		if created {
			_ = labels.FillSubject(ctx, pool, sid)
			if c.Market == "stocks" && resolveStocks {
				equity.ResolveLater(pool, sid)
			}
		}
		reason := IdeaReason(c)
		sig, _ := json.Marshal(c)
		var at any
		if c.Price != nil {
			at = now
		}
		var itemID, ideaID string
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `insert into watchlist_items (watchlist_id, subject_id, entry_price, entry_price_at, added_by, note)
				values ($1, $2, $3, $4, 'mandate', $5)
				on conflict (watchlist_id, subject_id) do update set note = excluded.note returning id::text`,
				listID, sid, c.Price, at, reason).Scan(&itemID); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `insert into portfolio_ideas (subject_id, key, market, source_subject_id, source_portfolio_id, review_id, watchlist_item_id,
					sources, reason, score, signals)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
				on conflict (subject_id) do update set last_seen_at = now(), review_id = excluded.review_id, watchlist_item_id = excluded.watchlist_item_id,
					sources = excluded.sources, reason = excluded.reason, score = excluded.score, signals = excluded.signals
				returning id::text`,
				sid, c.Key, c.Market, c.SourceSubjectID, nullable(c.SourcePortfolioID), rid, itemID, c.Sources, reason, c.Score, sig).Scan(&ideaID)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, NewIdea{ID: ideaID, SubjectID: sid, Symbol: c.Symbol})
	}
	return out, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// queueIdeaLines queues the day's one idea_lines call for the new ideas, or
// adds them to one still waiting in the queue.
func queueIdeaLines(ctx context.Context, pool *pgxpool.Pool, rid string, ideas []NewIdea) error {
	ids := make([]string, 0, len(ideas))
	for _, i := range ideas {
		ids = append(ids, i.ID)
	}
	var jid string
	var raw []byte
	err := pool.QueryRow(ctx, `select id::text, subject from jobs where kind = 'idea_lines' and status = 'queued' order by created_at limit 1`).Scan(&jid, &raw)
	if err == nil {
		var s struct {
			IdeaIDs []string `json:"idea_ids"`
		}
		_ = json.Unmarshal(raw, &s)
		for _, x := range s.IdeaIDs {
			if !hasStr(ids, x) {
				ids = append(ids, x)
			}
		}
		b, _ := json.Marshal(map[string]any{"review_id": rid, "idea_ids": ids, "reason": "daily review"})
		_, err = pool.Exec(ctx, `update jobs set subject = $2 where id = $1`, jid, b)
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	b, _ := json.Marshal(map[string]any{"review_id": rid, "idea_ids": ids, "reason": "daily review"})
	_, err = pool.Exec(ctx, `insert into jobs (kind, subject, priority) values ('idea_lines', $1, 1)`, b)
	return err
}
