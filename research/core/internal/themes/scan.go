package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/quota"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// The scan's CoinGecko calls are counted under their own host in api_calls
// (package quota), so a busy day can never take the price loop's share of
// the Demo key (10,000 calls a month; prices use about 3,000).
const (
	QuotaHost = "coingecko-themes"
	// DailyCalls is the most CoinGecko calls one day's scans may make. A
	// usual day is 6 to 20; the first days, which backfill 365 days of the
	// coins that matter, use more.
	DailyCalls = 120
	// BackfillPerScan bounds the 365 day backfills one scan starts.
	BackfillPerScan = 40
	// CategoriesPerScan bounds the category member reads one scan makes.
	CategoriesPerScan = 16
	// MaxNewPerDay is the most candidate themes one scan opens.
	MaxNewPerDay = 5
	// MinCategoryVolume and the member floors are the liquidity floor.
	MinCategoryVolume = 50e6
	MinMemberMcap     = 20e6
	MaxMembers        = 30
)

// Scanner is one daily detector pass.
type Scanner struct {
	Pool *pgxpool.Pool
	C    *clients.Clients
	Now  func() time.Time
	// Quota takes one CoinGecko call; nil uses api_calls under QuotaHost.
	Quota func(ctx context.Context) bool
	Logf  func(format string, args ...any)
	// Stocks is the stock half's data (SEC, FMP, Yahoo history); nil skips it.
	Stocks StockSource
	// SkipDrafts leaves the drafts to the caller (ScanOnce queues them once,
	// after both markets, so the shared cap is split fairly).
	SkipDrafts bool
	// HistoryBudget bounds the Yahoo history reads of one stock scan; 0 is
	// StockHistoryPerScan.
	HistoryBudget int
}

func (s *Scanner) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Scanner) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
		return
	}
	log.Printf("themes: "+format, args...)
}

func (s *Scanner) take(ctx context.Context) bool {
	if s.Quota != nil {
		return s.Quota(ctx)
	}
	ok, _, err := quota.Take(ctx, s.Pool, QuotaHost, DailyCalls)
	return ok && err == nil
}

// ThresholdsFrom reads the detector's knobs.
func ThresholdsFrom(ctx context.Context, q knobs.Querier) Thresholds {
	t := Defaults
	t.LeaderRelBTC = knobs.Float(ctx, q, "themes_leader_rel_btc_pct")
	t.LeaderVolRatio = knobs.Float(ctx, q, "themes_leader_volume_ratio")
	t.LeaderMinMcap = knobs.Float(ctx, q, "themes_leader_min_mcap_usd")
	t.BreadthMedian = knobs.Float(ctx, q, "themes_breadth_median_pct")
	t.CategoryShare = knobs.Float(ctx, q, "themes_category_share_pct")
	t.StockETFRel = knobs.Float(ctx, q, "themes_stock_etf_rel_spy_pct")
	t.StockETFVolRatio = knobs.Float(ctx, q, "themes_stock_etf_volume_ratio")
	t.StockLeaderRel = knobs.Float(ctx, q, "themes_stock_leader_rel_spy_pct")
	t.StockLeaderVolRatio = knobs.Float(ctx, q, "themes_stock_leader_volume_ratio")
	t.StockLeaderMinMcap = knobs.Float(ctx, q, "themes_stock_leader_min_mcap_usd")
	t.StockBreadthMedian = knobs.Float(ctx, q, "themes_stock_breadth_median_pct")
	t.StockEarningsBeatPct = knobs.Float(ctx, q, "themes_stock_earnings_beat_pct")
	t.StockEarningsReaction = knobs.Float(ctx, q, "themes_stock_earnings_reaction_pct")
	return t
}

// Result is what one scan did, for the log and the tests.
type Result struct {
	Day        string   `json:"day"`
	Calls      int      `json:"calls"`
	Leaders    []string `json:"leaders"`
	Categories []string `json:"categories"`
	New        []string `json:"new"`
	Updated    []string `json:"updated"`
	Drafts     int      `json:"drafts_queued"`
	Signals    int      `json:"signals"`
	Notes      []string `json:"notes,omitempty"`
}

// generic categories say nothing about why a coin moves: chains'
// ecosystems, consensus kinds, size buckets, portfolios and launchpads.
var genericPrefix = []string{"layer-1", "layer-2", "smart-contract-platform", "proof-of-", "top-", "binance-", "coinbase-", "gmci",
	"made-in", "alleged", "world-liberty", "fdv", "index", "exchange-based", "centralized-exchange", "decentralized-exchange", "tokenized",
	"stablecoins", "usd-stablecoin", "wrapped", "bridged", "liquid-staking", "mineable", "pow", "pos", "x-portfolio", "kraken-", "okx-", "bybit-",
	"upbit-", "bitget-", "gate-", "mexc-", "kucoin-", "launchpool", "binance-launch", "multicoin", "a16z", "paradigm", "pantera", "polychain",
	"dwf-labs", "delphi", "animoca", "galaxy-digital", "coinbase-ventures", "andreessen", "grayscale", "solana-meme", "ethereum-ecosystem"}

// Generic reports whether a category is too broad to be a theme.
func Generic(id string) bool {
	id = strings.ToLower(id)
	if strings.HasSuffix(id, "-ecosystem") || strings.HasSuffix(id, "-portfolio") || strings.Contains(id, "launchpad") || strings.Contains(id, "holdings") {
		return true
	}
	for _, p := range genericPrefix {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

func relFromChanges(c, b *float64) (float64, bool) {
	if c == nil || b == nil || *b <= -100 {
		return 0, false
	}
	return ((1+*c/100)/(1+*b/100) - 1) * 100, true
}

// Run is one scan. It takes the day's snapshots, refreshes the coins that
// matter, fires the signals, opens and refreshes candidate themes, ranks
// their members and queues drafts under the daily cap.
func (s *Scanner) Run(ctx context.Context) (Result, error) {
	now := s.now()
	today := Day(now)
	res := Result{Day: today.Format("2006-01-02")}
	th := ThresholdsFrom(ctx, s.Pool)
	cg := s.C.CoinGecko
	call := func() bool {
		if !s.take(ctx) {
			res.Notes = append(res.Notes, "CoinGecko allowance for themes reached")
			return false
		}
		res.Calls++
		return true
	}

	// 1. The category snapshot: the feed's, or one now when the feed has not run today.
	var have bool
	_ = s.Pool.QueryRow(ctx, `select exists (select 1 from category_snapshots where day = $1)`, today).Scan(&have)
	if !have && call() {
		cats, _, err := cg.Categories(clients.NoSnapshot(clients.Fresh(ctx)))
		if err != nil {
			res.Notes = append(res.Notes, "categories: "+err.Error())
		} else if err := saveCategories(ctx, s.Pool, today, cats); err != nil {
			return res, err
		}
	}
	// 2. The whole market's cap (the share's denominator).
	if call() {
		if g, _, err := cg.Global(clients.Fresh(ctx)); err == nil && g.Data.TotalMarketCap["usd"] > 0 {
			_, _ = s.Pool.Exec(ctx, `insert into market_daily (day, total_market_cap, btc_dominance) values ($1, $2, $3)
				on conflict (day) do update set total_market_cap = excluded.total_market_cap, btc_dominance = excluded.btc_dominance, taken_at = now()`,
				today, g.Data.TotalMarketCap["usd"], g.Data.MarketCapPercentage["btc"])
		} else if err != nil {
			res.Notes = append(res.Notes, "global: "+err.Error())
		}
	}
	// 3. DefiLlama TVL by category (free, cached by the client an hour).
	if ps, _, err := s.C.DefiLlama.Protocols(clients.NoSnapshot(ctx)); err == nil {
		if err := saveTVL(ctx, s.Pool, today, ps); err != nil {
			return res, err
		}
	} else {
		res.Notes = append(res.Notes, "defillama: "+err.Error())
	}

	// 4. The largest 500 coins with their 30 day moves: today's bar for each
	// and the leader breakout's first pass.
	var top []clients.CGMarketChange
	for page := 1; page <= 2; page++ {
		if !call() {
			break
		}
		ms, _, err := cg.MarketsTop(clients.NoSnapshot(clients.Fresh(ctx)), page)
		if err != nil {
			res.Notes = append(res.Notes, fmt.Sprintf("markets page %d: %v", page, err))
			break
		}
		top = append(top, ms...)
	}
	names := map[string][2]string{}
	if err := s.saveToday(ctx, today, top, names); err != nil {
		return res, err
	}
	var btcChange *float64
	for _, m := range top {
		if m.ID == BTC {
			btcChange = m.Change30d
		}
	}
	type hot struct {
		id  string
		rel float64
		cap float64
	}
	var hots []hot
	for _, m := range top {
		if m.ID == BTC || m.MarketCap < th.LeaderMinMcap {
			continue
		}
		if rel, ok := relFromChanges(m.Change30d, btcChange); ok && rel >= th.LeaderRelBTC {
			hots = append(hots, hot{m.ID, rel, m.MarketCap})
		}
	}
	sort.Slice(hots, func(i, j int) bool { return hots[i].rel > hots[j].rel })

	// 5. Backfill what is needed: bitcoin, the hot coins, members of live themes.
	live, err := liveThemesOf(ctx, s.Pool, "crypto")
	if err != nil {
		return res, err
	}
	need := []string{BTC}
	for _, h := range hots {
		need = append(need, h.id)
	}
	for _, t := range live {
		ms, _ := Members(ctx, s.Pool, t.ID, false)
		for _, m := range ms {
			need = append(need, m.Coin)
		}
	}
	backfills := s.backfill(ctx, need, call, &res)

	// 6. Leader breakouts, confirmed on Mandate's own history (volume ratio).
	series, err := LoadSeries(ctx, s.Pool, uniq(need), today.AddDate(-1, 0, -5))
	if err != nil {
		return res, err
	}
	btc := series[BTC]
	day := today
	if b, ok := btc.Last(); ok && b.Day.Before(today) {
		day = b.Day // the newest day bitcoin has: the day every number is read on
	}
	var leaders []string
	for _, h := range hots {
		n := Numbers(h.id, series[h.id], btc, day)
		if LeaderFires(n, th) {
			leaders = append(leaders, h.id)
			ev := map[string]any{"coin": h.id, "symbol": names[h.id][0], "rel_btc_30d": round(n.RelBTC30, 1), "vol_ratio": round(n.VolRatio, 2),
				"market_cap": round(n.MarketCap, 0), "price_usd": n.Price, "line": leaderReason(names[h.id][0], n)}
			if err := RecordSignal(ctx, s.Pool, nil, day, "leader_breakout", h.id, leaderScore(n, th), ev); err != nil {
				return res, err
			}
			res.Signals++
		}
	}
	res.Leaders = leaders

	// 7. Which categories: the leaders' (one call each for its category
	// names), live themes', and any whose market share broke out.
	catNames, err := categoryNames(ctx, s.Pool)
	if err != nil {
		return res, err
	}
	why := map[string][]string{} // category -> leaders in it
	for _, id := range leaders {
		if !call() {
			break
		}
		cc, _, err := cg.CoinCategories(clients.Fresh(ctx), id)
		if err != nil {
			res.Notes = append(res.Notes, id+" categories: "+err.Error())
			continue
		}
		// kept a week: the theme's category mapping reads the same answer
		cachePut(ctx, s.Pool, "coin_categories", id, now, coinInfo{Symbol: cc.Symbol, Name: cc.Name, Categories: nonNil(cc.Categories)})
		for _, nm := range cc.Categories {
			if cid, ok := catNames[strings.ToLower(nm)]; ok && !Generic(cid) {
				why[cid] = append(why[cid], id)
			}
		}
	}
	breakouts, err := s.categoryBreakouts(ctx, day, th)
	if err != nil {
		return res, err
	}
	for cid := range breakouts {
		if _, ok := why[cid]; !ok {
			why[cid] = nil
		}
	}
	for _, t := range live {
		for _, cid := range t.Categories {
			if _, ok := why[cid]; !ok {
				why[cid] = nil
			}
		}
	}
	cats := keys(why)
	sort.Slice(cats, func(i, j int) bool {
		if len(why[cats[i]]) != len(why[cats[j]]) {
			return len(why[cats[i]]) > len(why[cats[j]])
		}
		return cats[i] < cats[j]
	})
	if len(cats) > CategoriesPerScan {
		cats = cats[:CategoriesPerScan]
	}

	// 8. Each category's members: today's bars, breadth, ranking.
	type found struct {
		cat     string
		members map[string]Series
		ranked  []Ranked
		breadth Breadth
		vol     float64
		score   float64
		ev      map[string]any
	}
	var founds []found
	for _, cid := range cats {
		// a category a theme read today is not read again (cached a day)
		ms, _, err := s.readCategory(ctx, cid, call)
		if errors.Is(err, errQuota) {
			break
		}
		if err != nil {
			res.Notes = append(res.Notes, cid+": "+err.Error())
			continue
		}
		var keep []clients.CGMarketChange
		var catVol float64
		for _, m := range ms {
			catVol += m.TotalVolume
			if m.MarketCap >= MinMemberMcap && m.ID != BTC && len(keep) < MaxMembers {
				keep = append(keep, m)
			}
		}
		if err := s.saveToday(ctx, today, keep, names); err != nil {
			return res, err
		}
		ids := make([]string, 0, len(keep))
		for _, m := range keep {
			ids = append(ids, m.ID)
		}
		// members big enough to be a catch-up need history for the correlation
		var big []string
		for _, m := range keep {
			if m.MarketCap > th.CatchUpMinMcap {
				big = append(big, m.ID)
			}
		}
		backfills += s.backfillUpTo(ctx, big, call, &res, BackfillPerScan-backfills)
		ser, err := LoadSeries(ctx, s.Pool, ids, today.AddDate(0, 0, -400))
		if err != nil {
			return res, err
		}
		// a member with no 30 days of history yet is read from CoinGecko's own 30 day change
		var ns []CoinNumbers
		chg := map[string]clients.CGMarketChange{}
		for _, m := range keep {
			chg[m.ID] = m
		}
		for _, id := range ids {
			n := Numbers(id, ser[id], btc, day)
			if !n.Has30 {
				if rel, ok := relFromChanges(chg[id].Change30d, btcChange); ok {
					n.RelBTC30, n.Has30 = rel, true
				}
				n.MarketCap, n.Volume = chg[id].MarketCap, chg[id].TotalVolume
			}
			ns = append(ns, n)
		}
		br, _ := BasketBreadth(ns, th)
		withHistory := map[string]Series{}
		for _, id := range ids {
			if len(ser[id]) >= 31 {
				withHistory[id] = ser[id]
			}
		}
		ranked := Rank(withHistory, btc, day, th, func(id string) string { return names[id][0] })
		// members without history join as plain members with CoinGecko's numbers
		in := map[string]bool{}
		for _, r := range ranked {
			in[r.ID] = true
		}
		for _, n := range ns {
			if !in[n.ID] {
				ranked = append(ranked, Ranked{CoinNumbers: n, Role: Member, Rank: len(ranked) + 1})
			}
		}
		lead := 0
		for _, r := range ranked {
			if r.Role == Leader {
				lead++
			}
		}
		big20 := 0
		for _, m := range keep {
			if m.MarketCap >= MinMemberMcap {
				big20++
			}
		}
		ev := map[string]any{"category": cid, "category_volume_24h": round(catVol, 0), "members": len(keep),
			"breadth": br, "leaders": why[cid]}
		if b, ok := breakouts[cid]; ok {
			ev["category_breakout"] = b
		}
		if br.Fires {
			if err := RecordSignal(ctx, s.Pool, nil, day, "breadth", cid, (br.Median-th.BreadthMedian)/math.Max(th.BreadthMedian, 1),
				map[string]any{"category": cid, "median_rel_btc_30d": round(br.Median, 1), "breadth_30d": round(br.Share, 1), "members": br.Members,
					"line": fmt.Sprintf("%s: the median member is %s against BTC in 30 days and %s of %d are up more than 10%%.", catLabel(ctx, s.Pool, cid), pct(br.Median), trim(br.Share, 0)+"%", br.Members)}); err != nil {
				return res, err
			}
			res.Signals++
		}
		// The plan's floor: category volume above $50M and at least 3 members above $20M.
		if catVol < MinCategoryVolume || big20 < 3 || (lead == 0 && !br.Fires) {
			founds = append(founds, found{cat: cid, members: ser, ranked: ranked, breadth: br, vol: catVol, score: math.Inf(-1), ev: ev})
			continue
		}
		score := 0.0
		for _, r := range ranked {
			if r.Role == Leader {
				score += leaderScore(r.CoinNumbers, th)
			}
		}
		if br.Fires {
			score += (br.Median - th.BreadthMedian) / math.Max(th.BreadthMedian, 1)
		}
		if b, ok := breakouts[cid]; ok && b.Fires {
			score += (b.ShareChange - th.CategoryShare) / math.Max(th.CategoryShare, 1)
		}
		founds = append(founds, found{cat: cid, members: ser, ranked: ranked, breadth: br, vol: catVol, score: score, ev: ev})
	}
	res.Categories = cats

	// 9. Candidate themes: new ones (at most 5 a day, strongest first), and
	// fresh numbers for the themes already open.
	sort.Slice(founds, func(i, j int) bool { return founds[i].score > founds[j].score })
	opened := 0
	for _, f := range founds {
		t, exists, blocked, err := themeFor(ctx, s.Pool, f.cat, live)
		if err != nil {
			return res, err
		}
		if blocked {
			continue
		}
		if !exists {
			if math.IsInf(f.score, -1) || opened >= MaxNewPerDay {
				continue
			}
			name := catLabel(ctx, s.Pool, f.cat)
			err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
				var err error
				t, err = Create(ctx, tx, NewTheme{Slug: Slugify(f.cat), Name: name, Source: "category", Categories: []string{f.cat},
					Evidence: f.ev, Score: f.score})
				if err != nil {
					return err
				}
				return AddEvent(ctx, tx, t.ID, "detected", map[string]any{"line": detectedLine(name, f.ranked, f.breadth, names), "score": round(f.score, 2)})
			})
			if err != nil {
				return res, err
			}
			opened++
			res.New = append(res.New, t.Slug)
			Narrate(ctx, s.Pool, "Themes", events.Proposed, t, "Found a possible theme: "+detectedLine(name, f.ranked, f.breadth, names), nil)
		} else {
			ev, _ := json.Marshal(f.ev)
			if !math.IsInf(f.score, -1) {
				_, _ = s.Pool.Exec(ctx, `update themes set evidence = evidence || $2::jsonb, score = $3 where id = $1`, t.ID, ev, f.score)
			}
			res.Updated = append(res.Updated, t.Slug)
		}
		added, err := SetRanked(ctx, s.Pool, t.ID, f.ranked, names)
		if err != nil {
			return res, err
		}
		if exists && len(added) > 0 {
			_ = AddEvent(ctx, s.Pool, t.ID, "members_added", map[string]any{"coins": added,
				"line": fmt.Sprintf("%s joined the theme.", joinSyms(added, names))})
		}
		_, _ = s.Pool.Exec(ctx, `update theme_signals set theme_id = $1 where day = $2 and theme_id is null and
			((kind in ('breadth', 'category_breakout') and key = $3) or (kind = 'leader_breakout' and key = any($4)))`, t.ID, day, f.cat, rankedLeaders(f.ranked))
	}

	// 10. Every live theme: its categories mapped (once a day), the union of
	// their members ranked, and the coins that move with its seeds.
	if err := s.refreshPeersAll(ctx, &res, BackfillPerScan-backfills); err != nil {
		return res, err
	}
	// 11. Co-movement links among tracked coins; TVL rotation; news velocity.
	if n, err := s.clusters(ctx, day); err == nil {
		res.Signals += n
	} else {
		res.Notes = append(res.Notes, "clusters: "+err.Error())
	}
	if n, err := s.tvlRotation(ctx, today); err == nil {
		res.Signals += n
	} else {
		res.Notes = append(res.Notes, "tvl: "+err.Error())
	}
	res.Signals += s.news(ctx, today, &res)

	// 12. Drafts, under the daily cap.
	if !s.SkipDrafts {
		n, err := QueueDrafts(ctx, s.Pool, now)
		if err != nil {
			return res, err
		}
		res.Drafts = n
	}
	_ = backfills
	return res, nil
}

func leaderScore(n CoinNumbers, t Thresholds) float64 {
	return (n.RelBTC30-t.LeaderRelBTC)/math.Max(t.LeaderRelBTC, 1) + (n.VolRatio-t.LeaderVolRatio)/math.Max(t.LeaderVolRatio, 0.1)
}

func rankedLeaders(r []Ranked) []string {
	var out []string
	for _, x := range r {
		if x.Role == Leader {
			out = append(out, x.ID)
		}
	}
	return out
}

func detectedLine(name string, ranked []Ranked, br Breadth, names map[string][2]string) string {
	n := len(ranked)
	var lead, catch []string
	for _, r := range ranked {
		switch r.Role {
		case Leader:
			lead = append(lead, sym(names[r.ID][0]))
		case CatchUp:
			catch = append(catch, sym(names[r.ID][0]))
		}
	}
	line := fmt.Sprintf("%s, %d coins", name, n)
	if br.Members > 0 {
		line += fmt.Sprintf(", basket %s vs BTC in 30 days", pct(br.Median))
	}
	if len(lead) > 0 && len(catch) > 0 {
		line += fmt.Sprintf(", %s flagged as catching up to %s", strings.Join(catch, " and "), strings.Join(lead, " and "))
	} else if len(lead) > 0 {
		line += ", led by " + strings.Join(lead, " and ")
	}
	return line + "."
}

func joinSyms(ids []string, names map[string][2]string) string {
	var out []string
	for _, id := range ids {
		s := sym(names[id][0])
		if s == "" {
			s = id
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func saveCategories(ctx context.Context, pool *pgxpool.Pool, day time.Time, cats []clients.CGCategory) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		b := &pgx.Batch{}
		for _, c := range cats {
			if c.ID == "" {
				continue
			}
			b.Queue(`insert into category_snapshots (day, category_id, name, market_cap, change_24h, volume_24h, top_coins)
				values ($1, $2, $3, $4, $5, $6, $7) on conflict (day, category_id) do nothing`,
				day, c.ID, c.Name, c.MarketCap, c.MarketCapChange, c.Volume24h, nonNil(c.Top3))
		}
		return tx.SendBatch(ctx, b).Close()
	})
}

func saveTVL(ctx context.Context, pool *pgxpool.Pool, day time.Time, ps []clients.LlamaProtocol) error {
	by := map[string][2]float64{}
	total := 0.0
	for _, p := range ps {
		if p.Category == "" || p.TVL <= 0 || strings.EqualFold(p.Category, "CEX") {
			continue
		}
		v := by[p.Category]
		by[p.Category] = [2]float64{v[0] + p.TVL, v[1] + 1}
		total += p.TVL
	}
	if total <= 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for c, v := range by {
			if _, err := tx.Exec(ctx, `insert into tvl_category_daily (day, category, tvl, protocols) values ($1, $2, $3, $4)
				on conflict (day, category) do update set tvl = excluded.tvl, protocols = excluded.protocols`, day, c, v[0], int(v[1])); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `insert into market_daily (day, defi_tvl) values ($1, $2) on conflict (day) do update set defi_tvl = excluded.defi_tvl`, day, total)
		return err
	})
}

// saveToday stores today's bar for each market row and remembers its symbol and name.
func (s *Scanner) saveToday(ctx context.Context, day time.Time, ms []clients.CGMarketChange, names map[string][2]string) error {
	for _, m := range ms {
		if m.ID == "" {
			continue
		}
		names[m.ID] = [2]string{m.Symbol, m.Name}
		if m.Price <= 0 {
			continue
		}
		if err := SaveBars(ctx, s.Pool, m.ID, []Bar{{Day: day, Price: m.Price, MarketCap: m.MarketCap, Volume: m.TotalVolume}}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scanner) backfill(ctx context.Context, ids []string, call func() bool, res *Result) int {
	return s.backfillUpTo(ctx, ids, call, res, BackfillPerScan)
}

// backfillUpTo reads 365 days for coins with under 31 days of history, at
// most limit of them.
func (s *Scanner) backfillUpTo(ctx context.Context, ids []string, call func() bool, res *Result, limit int) int {
	ids = uniq(ids)
	if limit <= 0 || len(ids) == 0 {
		return 0
	}
	have, err := HistoryDays(ctx, s.Pool, ids)
	if err != nil {
		return 0
	}
	n := 0
	for _, id := range ids {
		if have[id] >= 31 || n >= limit {
			continue
		}
		if !call() {
			break
		}
		ch, _, err := s.C.CoinGecko.MarketChart(clients.NoSnapshot(clients.Fresh(ctx)), id, 365)
		if err != nil {
			res.Notes = append(res.Notes, id+" history: "+err.Error())
			continue
		}
		if err := SaveBars(ctx, s.Pool, id, chartBars(ch)); err != nil {
			res.Notes = append(res.Notes, id+" history: "+err.Error())
			continue
		}
		n++
	}
	return n
}

// chartBars buckets a market chart into one bar per UTC day (the last point
// of a day wins, so today's partial point is today's bar).
func chartBars(ch *clients.CGChart) []Bar {
	by := map[time.Time]*Bar{}
	var order []time.Time
	get := func(ms float64) *Bar {
		d := Day(time.UnixMilli(int64(ms)))
		b, ok := by[d]
		if !ok {
			b = &Bar{Day: d}
			by[d] = b
			order = append(order, d)
		}
		return b
	}
	for _, p := range ch.Prices {
		get(p[0]).Price = p[1]
	}
	for _, p := range ch.MarketCaps {
		get(p[0]).MarketCap = p[1]
	}
	for _, p := range ch.TotalVolumes {
		get(p[0]).Volume = p[1]
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })
	out := make([]Bar, 0, len(order))
	for _, d := range order {
		if by[d].Price > 0 {
			out = append(out, *by[d])
		}
	}
	return out
}

func categoryNames(ctx context.Context, q DB) (map[string]string, error) {
	rows, err := q.Query(ctx, `select distinct on (category_id) category_id, name from category_snapshots order by category_id, day desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[strings.ToLower(name)] = id
	}
	return out, rows.Err()
}

func catLabel(ctx context.Context, q DB, id string) string {
	var name string
	if err := q.QueryRow(ctx, `select name from category_snapshots where category_id = $1 order by day desc limit 1`, id).Scan(&name); err != nil || name == "" {
		return strings.ReplaceAll(id, "-", " ")
	}
	return name
}

// CategoryBreak is one category's share breakout reading.
type CategoryBreak struct {
	ShareChange float64 `json:"share_change_30d"`
	VolRatio    float64 `json:"vol_ratio"`
	Fires       bool    `json:"fires"`
}

// categoryBreakouts reads every non generic category with 31 days of the
// Mandate's own snapshots and records the ones whose share broke out.
func (s *Scanner) categoryBreakouts(ctx context.Context, day time.Time, th Thresholds) (map[string]CategoryBreak, error) {
	rows, err := s.Pool.Query(ctx, `select c.category_id, c.day, coalesce(c.market_cap, 0), coalesce(c.volume_24h, 0), coalesce(m.total_market_cap, 0)
		from category_snapshots c join market_daily m on m.day = c.day
		where c.day between $1::date - 30 and $1::date and c.category_id in (
			select category_id from category_snapshots where day = $1::date - 30 and coalesce(volume_24h, 0) >= $2)
		order by c.category_id, c.day`, day, MinCategoryVolume)
	if err != nil {
		return nil, err
	}
	by := map[string][]CategoryDay{}
	for rows.Next() {
		var id string
		var d CategoryDay
		if err := rows.Scan(&id, &d.Day, &d.MarketCap, &d.Volume, &d.Total); err != nil {
			rows.Close()
			return nil, err
		}
		by[id] = append(by[id], d)
	}
	rows.Close()
	out := map[string]CategoryBreak{}
	for id, days := range by {
		if Generic(id) {
			continue
		}
		share, vr, fires, ok := CategoryBreakout(days, day, th)
		if !ok || !fires {
			continue
		}
		out[id] = CategoryBreak{ShareChange: round(share, 1), VolRatio: round(vr, 2), Fires: true}
		if err := RecordSignal(ctx, s.Pool, nil, day, "category_breakout", id, (share-th.CategoryShare)/math.Max(th.CategoryShare, 1),
			map[string]any{"category": id, "share_change_30d": round(share, 1), "vol_ratio": round(vr, 2),
				"line": fmt.Sprintf("%s's share of the whole market is %s in 30 days, on %sx its usual volume.", catLabel(ctx, s.Pool, id), pct(share), trim(vr, 1))}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// liveThemesOf are one market's live themes.
func liveThemesOf(ctx context.Context, q DB, market string) ([]Theme, error) {
	all, err := liveThemes(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []Theme
	for _, t := range all {
		if t.Market == market {
			out = append(out, t)
		}
	}
	return out, nil
}

// liveThemes are the themes the scan keeps fresh.
func liveThemes(ctx context.Context, q DB) ([]Theme, error) {
	all, err := List(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []Theme
	for _, t := range all {
		switch t.Status {
		case "candidate", "proposed", "active", "weakening":
			out = append(out, t)
		}
	}
	return out, nil
}

// themeFor finds the open theme for a category; blocked is a category
// dismissed in the last 30 days (the operator said no).
func themeFor(ctx context.Context, q DB, cat string, live []Theme) (t Theme, exists, blocked bool, err error) {
	for _, x := range live {
		for _, c := range x.Categories {
			if c == cat {
				return x, true, false, nil
			}
		}
	}
	err = q.QueryRow(ctx, `select exists (select 1 from themes where $1 = any(category_ids) and status in ('dismissed', 'invalidated') and status_at > now() - interval '30 days')`, cat).Scan(&blocked)
	return Theme{}, false, blocked, err
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// clusters records pairs of tracked coins (held, watched, theme members)
// whose BTC relative returns moved together (correlation 0.5 or more over
// 30 days) though no shared category says so: a link CoinGecko's tags miss.
func (s *Scanner) clusters(ctx context.Context, day time.Time) (int, error) {
	rows, err := s.Pool.Query(ctx, `select distinct id from (
			select s.identifier as id from subjects s where s.kind = 'coin' and (s.status in ('watchlist', 'promoted', 'position')
				or exists (select 1 from watchlist_items w where w.subject_id = s.id)
				or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))
			union select m.coingecko_id from theme_members m join themes t on t.id = m.theme_id
				where m.removed_at is null and m.role <> 'excluded' and t.market = 'crypto' and t.status in ('candidate', 'proposed', 'active', 'weakening')
		) x where id is not null and id <> '' and id not like 'us:%' limit 60`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	ser, err := LoadSeries(ctx, s.Pool, append(ids, BTC), day.AddDate(0, 0, -40))
	if err != nil {
		return 0, err
	}
	btc := ser[BTC]
	sort.Strings(ids)
	shared := func(a, b string) bool {
		var ok bool
		_ = s.Pool.QueryRow(ctx, `select exists (select 1 from theme_members x join theme_members y on x.theme_id = y.theme_id
			where x.coingecko_id = $1 and y.coingecko_id = $2 and x.removed_at is null and y.removed_at is null)
			or exists (select 1 from coin_categories x join coin_categories y on x.category_id = y.category_id where x.coin_id = $1 and y.coin_id = $2)`, a, b).Scan(&ok)
		return ok
	}
	n := 0
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			a, b := ids[i], ids[j]
			if a == BTC || b == BTC {
				continue
			}
			c, ok := Corr30(ser[a], ser[b], btc, day)
			if !ok || c < 0.5 || shared(a, b) {
				continue
			}
			var themeID *string
			var tid string
			if s.Pool.QueryRow(ctx, `select m.theme_id::text from theme_members m join themes t on t.id = m.theme_id
				where m.coingecko_id in ($1, $2) and m.removed_at is null and t.status in ('proposed', 'active', 'weakening') limit 1`, a, b).Scan(&tid) == nil {
				themeID = &tid
			}
			if err := RecordSignal(ctx, s.Pool, themeID, day, "cluster", a+"+"+b, c, map[string]any{"a": a, "b": b, "corr_30d": round(c, 2),
				"line": fmt.Sprintf("%s and %s moved together against BTC over 30 days (correlation %s) though no category links them.", a, b, trim(c, 2))}); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// tvlRotation records DefiLlama categories whose TVL rose 30% in 30 days
// while the whole of DeFi stayed within 10%.
func (s *Scanner) tvlRotation(ctx context.Context, day time.Time) (int, error) {
	var totalNow, totalThen float64
	if err := s.Pool.QueryRow(ctx, `select coalesce((select defi_tvl from market_daily where day = $1), 0), coalesce((select defi_tvl from market_daily where day = $1::date - 30), 0)`, day).Scan(&totalNow, &totalThen); err != nil {
		return 0, err
	}
	if totalNow <= 0 || totalThen <= 0 {
		return 0, nil
	}
	rows, err := s.Pool.Query(ctx, `select a.category, a.tvl, b.tvl from tvl_category_daily a join tvl_category_daily b on b.category = a.category and b.day = $1::date - 30
		where a.day = $1 and b.tvl > 1e7`, day)
	if err != nil {
		return 0, err
	}
	type rot struct {
		cat       string
		now, then float64
	}
	var rs []rot
	for rows.Next() {
		var r rot
		if rows.Scan(&r.cat, &r.now, &r.then) == nil {
			rs = append(rs, r)
		}
	}
	rows.Close()
	n := 0
	for _, r := range rs {
		ch, fires := TVLRotation(r.now, r.then, totalNow, totalThen)
		if !fires {
			continue
		}
		var themeID *string
		var tid string
		if s.Pool.QueryRow(ctx, `select id::text from themes where evidence->>'tvl_category' = $1 and status in ('proposed', 'active', 'weakening') limit 1`, r.cat).Scan(&tid) == nil {
			themeID = &tid
		}
		if err := RecordSignal(ctx, s.Pool, themeID, day, "tvl_rotation", r.cat, ch/30, map[string]any{"category": r.cat, "tvl_change_30d": round(ch, 1),
			"line": fmt.Sprintf("TVL in DefiLlama's %s protocols is %s in 30 days while DeFi as a whole is flat.", r.cat, pct(ch))}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// QueueDrafts queues theme_draft jobs for candidate themes with no draft
// yet, strongest first, while today's drafts (UTC) are under the cap.
func QueueDrafts(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	limit := knobs.Int(ctx, pool, "themes_daily_ai_cap")
	var today int
	if err := pool.QueryRow(ctx, `select count(*)::int from jobs where kind = 'theme_draft' and created_at >= $1`, Day(now)).Scan(&today); err != nil {
		return 0, err
	}
	room := limit - today
	if room <= 0 {
		return 0, nil
	}
	// The cap is shared by both markets: the strongest of each market in
	// turn (scores are not comparable across markets), so neither starves.
	tag, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id)
		select 'theme_draft', jsonb_build_object('theme_id', x.id::text, 'subject_id', x.subject_id::text, 'reason', 'detected', 'market', x.market), 1, x.subject_id
		from (select t.id, t.subject_id, t.market, t.score, t.first_detected_at,
				row_number() over (partition by t.market order by t.score desc nulls last, t.first_detected_at) as turn
			from themes t where t.status = 'candidate' and t.draft is null and t.source <> 'operator'
			  and not exists (select 1 from jobs j where j.kind = 'theme_draft' and j.subject->>'theme_id' = t.id::text and j.status in ('queued', 'running', 'done'))
		) x
		order by x.turn, case x.market when 'crypto' then 0 else 1 end
		limit $1`, room)
	return int(tag.RowsAffected()), err
}
