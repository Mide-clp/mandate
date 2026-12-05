package themes

// The radar's pass over stored data (radar.go says what it looks for), and
// the step from radar to theme: the top persistent entries a day become
// candidate themes (source radar) that the ordinary theme_draft call names,
// under the same caps. Nothing is adopted on its own.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/notify"
)

// RadarResult is what one radar pass did.
type RadarResult struct {
	Day     string   `json:"day"`
	Read    int      `json:"categories_read"`
	Now     int      `json:"now"`
	Next    int      `json:"next"`
	Opened  []string `json:"themes_opened"`
	Notes   []string `json:"notes,omitempty"`
	Reading int      `json:"candidates"`
}

// radarCand is one candidate the pass measures.
type radarCand struct {
	market, key, name string
	members           []cachedMarket // crypto: the category's members above the floor; stocks: holdings
	ids               []string
}

// blockedKeys are the keys the radar leaves out: live themes' categories,
// and those dismissed (a radar dismissal, or a theme on them dismissed or
// invalidated) in the last 30 days.
func blockedKeys(ctx context.Context, q DB, now time.Time) (map[string]string, error) {
	out := map[string]string{}
	live, err := liveThemes(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, t := range live {
		for _, c := range t.Categories {
			out[t.Market+"|"+c] = "already the theme " + t.Name
		}
	}
	rows, err := q.Query(ctx, `select market, key from trend_radar_dismissals where dismissed_at > $1`, now.AddDate(0, 0, -RadarDismissedDays))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m, k string
		if rows.Scan(&m, &k) == nil {
			out[m+"|"+k] = "dismissed"
		}
	}
	rows.Close()
	rows, err = q.Query(ctx, `select market, unnest(category_ids) from themes where status in ('dismissed', 'invalidated') and status_at > $1`,
		now.AddDate(0, 0, -RadarDismissedDays))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m, k string
		if rows.Scan(&m, &k) == nil {
			if _, ok := out[m+"|"+k]; !ok {
				out[m+"|"+k] = "dismissed"
			}
		}
	}
	rows.Close()
	return out, nil
}

// radarPreScore ranks categories to read members for, from the snapshots
// alone: its share change over the last week and its volume against its
// own average, a never read category first.
type snapCat struct {
	id, name    string
	vol, pre    float64
	read        bool
	snapshotDay time.Time
}

func (s *Scanner) radarCategories(ctx context.Context, blocked map[string]string) ([]snapCat, error) {
	rows, err := s.Pool.Query(ctx, `with last as (select max(day) d from category_snapshots)
		select c.category_id, c.name, coalesce(c.volume_24h, 0)::float8, c.day,
			coalesce((select avg(x.volume_24h) from category_snapshots x where x.category_id = c.category_id and x.day > c.day - 30), 0)::float8,
			(select x.market_cap / nullif(m.total_market_cap, 0) from category_snapshots x join market_daily m on m.day = x.day
				where x.category_id = c.category_id and x.day >= c.day - 7 and x.market_cap > 0 order by x.day limit 1)::float8,
			(select c.market_cap / nullif(m.total_market_cap, 0) from market_daily m where m.day = c.day)::float8,
			exists (select 1 from coingecko_reads r where r.kind = 'category_members' and r.key = c.category_id)
		from category_snapshots c, last where c.day = last.d and coalesce(c.volume_24h, 0) >= $1`, RadarMinVolume)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []snapCat
	for rows.Next() {
		var c snapCat
		var avg float64
		var then, now *float64
		if err := rows.Scan(&c.id, &c.name, &c.vol, &c.snapshotDay, &avg, &then, &now, &c.read); err != nil {
			return nil, err
		}
		if Generic(c.id) {
			continue
		}
		if _, ok := blocked["crypto|"+c.id]; ok {
			continue
		}
		if avg > 0 {
			c.pre += c.vol/avg - 1
		}
		if then != nil && now != nil && *then > 0 {
			c.pre += (*now / *then - 1) * 10
		}
		if !c.read {
			c.pre += 0.5
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pre != out[j].pre {
			return out[i].pre > out[j].pre
		}
		return out[i].id < out[j].id
	})
	return out, rows.Err()
}

var alnum = regexp.MustCompile(`[^a-z0-9]+`)

func normName(s string) string {
	return strings.Trim(alnum.ReplaceAllString(strings.ToLower(s), " "), " ")
}

// tvlMatch is the DefiLlama category with the same name as a CoinGecko
// category ("Derivatives" for "Derivatives"; "Perpetuals" inside
// "Decentralized Perpetuals"), or "".
func tvlMatch(cgName string, llama []string) string {
	n := normName(cgName)
	best := ""
	for _, l := range llama {
		ln := normName(l)
		if len(ln) < 4 {
			continue
		}
		if ln == n {
			return l
		}
		if strings.HasSuffix(n, " "+ln) && len(ln) > len(normName(best)) {
			best = l
		}
	}
	return best
}

// changeOver is (v at day / v at the earliest day within 30 days before,
// at least 7 days back) - 1, in percent.
func changeOver(by map[time.Time]float64, day time.Time) (float64, int, bool) {
	now, ok := by[day]
	if !ok || now <= 0 {
		return 0, 0, false
	}
	for k := 30; k >= 7; k-- {
		if then, ok := by[day.AddDate(0, 0, -k)]; ok && then > 0 {
			return (now/then - 1) * 100, k, true
		}
	}
	return 0, 0, false
}

// RadarPass measures every candidate on the last 5 days, stores today's
// entries and opens at most RadarThemesPerDay candidate themes from the
// persistent ones. It spends no AI; it may read up to RadarReadsPerDay
// category member lists from CoinGecko under the themes allowance.
func (s *Scanner) RadarPass(ctx context.Context) (RadarResult, error) {
	now := s.now()
	today := Day(now)
	res := RadarResult{Day: today.Format("2006-01-02")}
	blocked, err := blockedKeys(ctx, s.Pool, now)
	if err != nil {
		return res, err
	}
	var entries []RadarEntry
	cs, err := s.radarCrypto(ctx, today, blocked, &res)
	if err != nil {
		return res, err
	}
	entries = append(entries, cs...)
	ss, err := s.radarStocks(ctx, blocked, &res)
	if err != nil {
		return res, err
	}
	entries = append(entries, ss...)
	if err := storeRadar(ctx, s.Pool, entries); err != nil {
		return res, err
	}
	for _, e := range entries {
		if e.Kind == "now" {
			res.Now++
		} else {
			res.Next++
		}
	}
	opened, err := RadarThemes(ctx, s.Pool, today, now)
	if err != nil {
		return res, err
	}
	res.Opened = opened
	return res, nil
}

// radarCrypto measures the categories with member lists.
func (s *Scanner) radarCrypto(ctx context.Context, today time.Time, blocked map[string]string, res *RadarResult) ([]RadarEntry, error) {
	cats, err := s.radarCategories(ctx, blocked)
	if err != nil {
		return nil, err
	}
	call := func() bool {
		if !s.take(ctx) {
			res.Notes = append(res.Notes, "CoinGecko allowance for themes reached")
			return false
		}
		return true
	}
	reads := 0
	var cands []radarCand
	for _, c := range cats {
		var ms []cachedMarket
		fresh := cacheGet(ctx, s.Pool, "category_members", c.id, CategoryCacheFor, s.now(), &ms)
		if !fresh && reads < RadarReadsPerDay && s.C != nil && s.C.CoinGecko != nil {
			got, _, err := s.readCategory(ctx, c.id, call)
			if errors.Is(err, errQuota) {
				reads = RadarReadsPerDay
			} else if err != nil {
				res.Notes = append(res.Notes, c.id+": "+err.Error())
			} else {
				reads++
				ms = ms[:0]
				for _, m := range got {
					ms = append(ms, cachedMarket{ID: m.ID, Symbol: m.Symbol, Name: m.Name, Price: m.Price, MarketCap: m.MarketCap, Volume: m.TotalVolume,
						Change7: m.Change7d, Change30: m.Change30d})
				}
			}
		}
		if len(ms) == 0 {
			// a list read in the last 3 days still counts
			if !cacheGet(ctx, s.Pool, "category_members", c.id, 72*time.Hour, s.now(), &ms) {
				continue
			}
		}
		cd := radarCand{market: "crypto", key: c.id, name: c.name}
		for _, m := range ms {
			if m.ID == "" || m.ID == BTC || m.MarketCap < RadarMemberFloor || len(cd.members) >= MaxMembers {
				continue
			}
			cd.members = append(cd.members, m)
			cd.ids = append(cd.ids, m.ID)
		}
		cands = append(cands, cd)
	}
	res.Read += reads
	if len(cands) == 0 {
		return nil, nil
	}
	var ids []string
	for _, c := range cands {
		ids = append(ids, c.ids...)
	}
	ser, err := LoadSeries(ctx, s.Pool, uniq(append(ids, BTC)), today.AddDate(0, 0, -130))
	if err != nil {
		return nil, err
	}
	btc := ser[BTC]
	last, ok := btc.Last()
	if !ok {
		res.Notes = append(res.Notes, "no bitcoin history: the radar has nothing to measure crypto against")
		return nil, nil
	}
	day := last.Day
	shares, err := categoryShares(ctx, s.Pool)
	if err != nil {
		return nil, err
	}
	tvl, llamaCats, err := tvlByCategory(ctx, s.Pool)
	if err != nil {
		return nil, err
	}
	var out []RadarEntry
	for _, c := range cands {
		res.Reading++
		var window []bool
		var todayR RadarReading
		var todayS RadarScore
		var floor string
		for k := RadarDays - 1; k >= 0; k-- {
			d := day.AddDate(0, 0, -k)
			r := cryptoReading(ctx, s.Pool, c, ser, btc, d, k == 0, shares[c.key], tvl, llamaCats)
			sc := ScoreRadar(r)
			fl := RadarFloor(r)
			window = append(window, sc.Kind != "" && fl == "")
			if k == 0 {
				todayR, todayS, floor = r, sc, fl
			}
		}
		if todayS.Kind == "" || floor != "" {
			continue
		}
		window = mergeStored(ctx, s.Pool, "crypto", c.key, day, window)
		n, persistent := DaysSeen(window)
		out = append(out, RadarEntry{Day: day.Format("2006-01-02"), Market: "crypto", Key: c.key, Kind: todayS.Kind, Name: c.name,
			NowScore: todayS.NowScore, NextScore: todayS.NextScore, Evidence: radarEvidence(todayR, todayS, ""), DaysSeen: max(n, 1), Persistent: persistent,
			Label: RadarLabel(todayS.Kind, max(n, 1), persistent)})
	}
	return out, nil
}

// mergeStored marks a day of the window seen when a radar row was stored
// for it (a reading the history can no longer repeat).
func mergeStored(ctx context.Context, q DB, market, key string, day time.Time, window []bool) []bool {
	rows, err := q.Query(ctx, `select day from trend_radar where market = $1 and key = $2 and day > $3 and day < $4`,
		market, key, day.AddDate(0, 0, -RadarDays), day)
	if err != nil {
		return window
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		if rows.Scan(&d) != nil {
			continue
		}
		k := int(Day(day).Sub(Day(d)).Hours() / 24)
		if i := len(window) - 1 - k; i >= 0 && i < len(window) {
			window[i] = true
		}
	}
	return window
}

// cryptoReading measures one category on day d. On today a member with no
// 30 days of Mandate's own history is read from CoinGecko's own moves.
func cryptoReading(ctx context.Context, q DB, c radarCand, ser map[string]Series, btc Series, d time.Time, today bool,
	share map[time.Time]float64, tvl map[string]map[time.Time]float64, llama []string) RadarReading {
	r := RadarReading{Market: "crypto", Key: c.key, Name: c.name, Day: d.Format("2006-01-02")}
	b30, b30ok := pctChange(btc, d, 30)
	b7, b7ok := pctChange(btc, d, 7)
	var ns []CoinNumbers
	var vols [][2]float64
	for _, m := range c.members {
		n := Numbers(m.ID, ser[m.ID], btc, d)
		if today {
			if !n.Has30 && m.Change30 != nil && b30ok {
				if v, ok := relFromChanges(m.Change30, &b30); ok {
					n.RelBTC30, n.Has30 = v, true
				}
			}
			if !n.Has7 && m.Change7 != nil && b7ok {
				if v, ok := relFromChanges(m.Change7, &b7); ok {
					n.RelBTC7, n.Has7 = v, true
				}
			}
			if n.MarketCap <= 0 {
				n.MarketCap = m.MarketCap
			}
			if n.Volume <= 0 {
				n.Volume = m.Volume
			}
		}
		if n.MarketCap >= RadarMemberFloor {
			r.Big++
		}
		r.Volume += n.Volume
		ns = append(ns, n)
		if a, b, ok := basketVolumes("crypto", ser[m.ID], d); ok {
			vols = append(vols, [2]float64{a, b})
		}
	}
	r.Members = len(c.members)
	r.BasketReading = BasketOf("crypto", ns, vols)
	r.BasketReading.Day = d
	if ago := BasketAt("crypto", seriesOf(ser, c.ids), btc, d.AddDate(0, 0, -7)); ago.Has30 {
		r.BreadthAgo, r.HasBreadthAgo = ago.Breadth, true
	}
	var snapVol float64
	if q.QueryRow(ctx, `select coalesce(volume_24h, 0)::float8 from category_snapshots where category_id = $1 and day = $2`, c.key, d).Scan(&snapVol) == nil && snapVol > 0 {
		r.Volume = snapVol
	}
	if v, n, ok := changeOver(share, d); ok {
		r.ShareChange, r.ShareDays, r.HasShare = v, n, true
	}
	if l := tvlMatch(c.name, llama); l != "" {
		if v, _, ok := changeOver(tvl[l], d); ok {
			r.TVLChange, r.TVLCategory, r.HasTVL = v, l, true
		}
	}
	r.Listings = listingsOf(ctx, q, c.ids, d)
	r.Clusters = clustersOf(ctx, q, c.ids, d)
	r.Top = topMembers(c.members, ns, 5)
	return r
}

func seriesOf(ser map[string]Series, ids []string) map[string]Series {
	out := map[string]Series{}
	for _, id := range ids {
		if s, ok := ser[id]; ok {
			out[id] = s
		}
	}
	return out
}

// pctChange is a series' own move over n days at d, in percent.
func pctChange(s Series, d time.Time, n int) (float64, bool) {
	a, ok1 := s.At(d)
	b, ok2 := s.At(d.AddDate(0, 0, -n))
	if !ok1 || !ok2 || b.Price <= 0 {
		return 0, false
	}
	return (a.Price/b.Price - 1) * 100, true
}

func topMembers(ms []cachedMarket, ns []CoinNumbers, n int) []MemberRef {
	type x struct {
		ref MemberRef
		rel float64
	}
	var xs []x
	for i, m := range ms {
		if i >= len(ns) || !ns[i].Has30 {
			continue
		}
		mc, rel := m.MarketCap, round(ns[i].RelBTC30, 1)
		xs = append(xs, x{MemberRef{ID: m.ID, Symbol: m.Symbol, MarketCap: &mc}, rel})
	}
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].rel > xs[j].rel })
	out := []MemberRef{}
	for i, v := range xs {
		if i == n {
			break
		}
		out = append(out, v.ref)
	}
	return out
}

// categoryShares is every category's share of the whole market by day.
func categoryShares(ctx context.Context, q DB) (map[string]map[time.Time]float64, error) {
	rows, err := q.Query(ctx, `select c.category_id, c.day, (c.market_cap / m.total_market_cap)::float8 from category_snapshots c join market_daily m on m.day = c.day
		where c.market_cap > 0 and m.total_market_cap > 0 and c.day > current_date - 45`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[time.Time]float64{}
	for rows.Next() {
		var id string
		var d time.Time
		var v float64
		if rows.Scan(&id, &d, &v) == nil {
			if out[id] == nil {
				out[id] = map[time.Time]float64{}
			}
			out[id][Day(d)] = v
		}
	}
	return out, rows.Err()
}

func tvlByCategory(ctx context.Context, q DB) (map[string]map[time.Time]float64, []string, error) {
	rows, err := q.Query(ctx, `select category, day, tvl::float8 from tvl_category_daily where day > current_date - 45 and tvl > 1e7`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := map[string]map[time.Time]float64{}
	for rows.Next() {
		var c string
		var d time.Time
		var v float64
		if rows.Scan(&c, &d, &v) == nil {
			if out[c] == nil {
				out[c] = map[time.Time]float64{}
			}
			out[c][Day(d)] = v
		}
	}
	return out, keys(out), rows.Err()
}

// listingsOf are the members newly listed on an exchange in the 14 days to d.
func listingsOf(ctx context.Context, q DB, ids []string, d time.Time) []string {
	out := []string{}
	if len(ids) == 0 {
		return out
	}
	rows, err := q.Query(ctx, `select distinct upper(base) from exchange_assets where cg_id = any($1) and not seeded
		and first_seen > $2 and first_seen <= $3 order by 1`, ids, d.AddDate(0, 0, -14), d.AddDate(0, 0, 1))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var b string
		if rows.Scan(&b) == nil {
			out = append(out, b)
		}
	}
	return out
}

// clustersOf are the scan's cluster pairs of the week to d with both coins
// among the members.
func clustersOf(ctx context.Context, q DB, ids []string, d time.Time) []string {
	out := []string{}
	if len(ids) < 2 {
		return out
	}
	rows, err := q.Query(ctx, `select distinct evidence->>'a', evidence->>'b' from theme_signals where kind = 'cluster' and day > $2 and day <= $3
		and evidence->>'a' = any($1) and evidence->>'b' = any($1)`, ids, d.AddDate(0, 0, -7), d)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var a, b string
		if rows.Scan(&a, &b) == nil {
			out = append(out, a+" and "+b)
		}
	}
	sort.Strings(out)
	return out
}

// radarStocks measures every curated ETF against SPY: its own strength,
// its holdings' breadth, its earnings clusters and breakouts.
func (s *Scanner) radarStocks(ctx context.Context, blocked map[string]string, res *RadarResult) ([]RadarEntry, error) {
	holds := map[string][]string{}
	rows, err := s.Pool.Query(ctx, `select etf, holdings from theme_etf_holdings`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var etf string
		var raw []byte
		if rows.Scan(&etf, &raw) == nil {
			var hs []equity.Holding
			_ = json.Unmarshal(raw, &hs)
			for _, h := range hs {
				if h.Ticker != "" && !IsYardstick(h.Ticker) {
					holds[strings.ToUpper(etf)] = append(holds[strings.ToUpper(etf)], StockKey(h.Ticker))
				}
			}
		}
	}
	rows.Close()
	var ids []string
	ids = append(ids, StockKey(SPY))
	for _, e := range StockETFs {
		ids = append(ids, StockKey(e.Ticker))
		if len(holds[e.Ticker]) == 0 {
			for _, h := range e.Holdings {
				holds[e.Ticker] = append(holds[e.Ticker], StockKey(h))
			}
		}
		ids = append(ids, holds[e.Ticker]...)
	}
	ser, err := LoadSeries(ctx, s.Pool, uniq(ids), Day(s.now()).AddDate(0, 0, -130))
	if err != nil {
		return nil, err
	}
	spy := ser[StockKey(SPY)]
	if len(spy) == 0 {
		return nil, nil
	}
	// the last 5 trading days
	var days []time.Time
	for i := len(spy) - 1; i >= 0 && len(days) < RadarDays; i-- {
		days = append([]time.Time{spy[i].Day}, days...)
	}
	var out []RadarEntry
	for _, e := range StockETFs {
		key := ETFCategory(e.Ticker)
		if _, ok := blocked["stocks|"+key]; ok {
			continue
		}
		es := ser[StockKey(e.Ticker)]
		if len(es) == 0 {
			continue
		}
		res.Reading++
		members := seriesOf(ser, holds[e.Ticker])
		var window []bool
		var todayR RadarReading
		var todayS RadarScore
		var floor string
		for i, d := range days {
			r := stockReading(ctx, s.Pool, e, key, es, members, spy, d)
			sc := ScoreRadar(r)
			fl := RadarFloor(r)
			window = append(window, sc.Kind != "" && fl == "")
			if i == len(days)-1 {
				todayR, todayS, floor = r, sc, fl
			}
		}
		if todayS.Kind == "" || floor != "" {
			continue
		}
		day := days[len(days)-1]
		window = mergeStored(ctx, s.Pool, "stocks", key, day, window)
		n, persistent := DaysSeen(window)
		out = append(out, RadarEntry{Day: day.Format("2006-01-02"), Market: "stocks", Key: key, Kind: todayS.Kind, Name: fmt.Sprintf("%s (%s)", e.Name, e.Ticker),
			NowScore: todayS.NowScore, NextScore: todayS.NextScore, Evidence: radarEvidence(todayR, todayS, ""), DaysSeen: max(n, 1), Persistent: persistent,
			Label: RadarLabel(todayS.Kind, max(n, 1), persistent)})
	}
	return out, nil
}

func stockReading(ctx context.Context, q DB, e ETF, key string, es Series, members map[string]Series, spy Series, d time.Time) RadarReading {
	r := RadarReading{Market: "stocks", Key: key, Name: e.Name, Day: d.Format("2006-01-02")}
	hold := BasketAt("stocks", members, spy, d)
	r.BasketReading = hold
	// the ETF's own strength is the theme's
	r.Has30, r.Has7, r.HasVol = false, false, false
	if v, ok := RelBench(es, spy, d, 30); ok {
		r.Basket30, r.Has30 = v, true
	}
	if v, ok := RelBench(es, spy, d, 7); ok {
		r.Basket7, r.Has7 = v, true
	}
	if v, ok := VolumeRatioTD(es, d); ok {
		r.VolRatio, r.HasVol = v, true
	}
	if !hold.Has30 {
		r.Breadth = 0
	}
	if ago := BasketAt("stocks", members, spy, d.AddDate(0, 0, -7)); ago.Has30 && hold.Has30 {
		r.BreadthAgo, r.HasBreadthAgo = ago.Breadth, true
	}
	r.Volume, _ = DollarVolume20(es, d)
	ids := keys(members)
	sort.Strings(ids)
	r.Members = len(ids)
	for _, id := range ids {
		n := StockNumbers(id, members[id], spy, d)
		if n.MarketCap >= RadarMemberFloor || (n.MarketCap <= 0 && n.Volume >= 20e6) {
			r.Big++
		}
	}
	var beats []byte
	if q.QueryRow(ctx, `select evidence->'beats' from theme_signals where kind = 'earnings_cluster' and key = $1 and day > $2 and day <= $3 order by day desc limit 1`,
		key, d.AddDate(0, 0, -14), d).Scan(&beats) == nil {
		var bs []any
		_ = json.Unmarshal(beats, &bs)
		r.Earnings = len(bs)
	}
	_ = q.QueryRow(ctx, `select exists (select 1 from theme_signals where kind = 'etf_breakout' and key = $1 and day > $2 and day <= $3)`,
		key, d.AddDate(0, 0, -7), d).Scan(&r.Breakout)
	return r
}

// storeRadar upserts today's entries.
func storeRadar(ctx context.Context, pool *pgxpool.Pool, es []RadarEntry) error {
	for _, e := range es {
		ev, _ := json.Marshal(e.Evidence)
		if _, err := pool.Exec(ctx, `insert into trend_radar (day, market, key, kind, name, now_score, next_score, evidence, days_seen, persistent)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			on conflict (day, market, key) do update set kind = excluded.kind, name = excluded.name, now_score = excluded.now_score,
				next_score = excluded.next_score, evidence = excluded.evidence, days_seen = excluded.days_seen, persistent = excluded.persistent`,
			e.Day, e.Market, e.Key, e.Kind, e.Name, e.NowScore, e.NextScore, ev, e.DaysSeen, e.Persistent); err != nil {
			return err
		}
	}
	return nil
}

// ---- reading the radar ----

// RadarView is GET /api/themes/radar: the newest day's entries per market.
type RadarView struct {
	Day    string       `json:"day"`
	Now    []RadarEntry `json:"now"`
	Next   []RadarEntry `json:"next"`
	Counts struct {
		Now        int `json:"now"`
		Next       int `json:"next"`
		Persistent int `json:"persistent"`
	} `json:"counts"`
	Floors []string `json:"floors"`
}

// ReadRadar reads the newest entries of each market (one day each),
// leaving out what was dismissed or became a live theme since.
func ReadRadar(ctx context.Context, q DB, now time.Time) (RadarView, error) {
	v := RadarView{Now: []RadarEntry{}, Next: []RadarEntry{}, Floors: []string{
		fmt.Sprintf("category volume %s or more (an ETF's 20 day dollar volume)", usd(RadarMinVolume)),
		fmt.Sprintf("%d members of %s or more", RadarMinMembers, usd(RadarMemberFloor)),
		"not already a live theme, not dismissed in the last 30 days",
		fmt.Sprintf("seen on %d of the last %d days to become a theme", RadarPersistent, RadarDays),
	}}
	blocked, err := blockedKeys(ctx, q, now)
	if err != nil {
		return v, err
	}
	rows, err := q.Query(ctx, `select r.day, r.market, r.key, r.kind, r.name, r.now_score, r.next_score, r.evidence, r.days_seen, r.persistent,
			r.theme_id::text, t.slug, t.status
		from trend_radar r left join themes t on t.id = r.theme_id
		where (r.market, r.day) in (select market, max(day) from trend_radar where day > $1 group by market)`, Day(now).AddDate(0, 0, -7))
	if err != nil {
		return v, err
	}
	defer rows.Close()
	var all []RadarEntry
	for rows.Next() {
		var e RadarEntry
		var d time.Time
		var ev []byte
		var slug, status *string
		if err := rows.Scan(&d, &e.Market, &e.Key, &e.Kind, &e.Name, &e.NowScore, &e.NextScore, &ev, &e.DaysSeen, &e.Persistent, &e.ThemeID, &slug, &status); err != nil {
			return v, err
		}
		e.Day = d.Format("2006-01-02")
		_ = json.Unmarshal(ev, &e.Evidence)
		e.ThemeSlug = slug
		e.Label = RadarLabel(e.Kind, e.DaysSeen, e.Persistent)
		// off the radar: dismissed, or a live theme it did not start
		if _, ok := blocked[e.Market+"|"+e.Key]; ok && e.ThemeID == nil {
			continue
		}
		if status != nil && *status == "dismissed" {
			continue
		}
		all = append(all, e)
		if v.Day == "" || e.Day > v.Day {
			v.Day = e.Day
		}
	}
	rankRadar(all)
	for _, e := range all {
		if e.Kind == "now" {
			v.Now = append(v.Now, e)
		} else {
			v.Next = append(v.Next, e)
		}
		if e.Persistent {
			v.Counts.Persistent++
		}
	}
	v.Counts.Now, v.Counts.Next = len(v.Now), len(v.Next)
	return v, rows.Err()
}

// ---- from radar to theme ----

// RadarThemes opens candidate themes (source radar) from the top persistent
// entries of the newest day with no theme yet: at most RadarThemesPerDay a
// day and never past the scan's MaxNewPerDay themes opened today. The
// ordinary draft queue (QueueDrafts, under themes_daily_ai_cap) names them.
func RadarThemes(ctx context.Context, pool *pgxpool.Pool, today, now time.Time) ([]string, error) {
	var opened, radarToday int
	if err := pool.QueryRow(ctx, `select count(*)::int, count(*) filter (where source = 'radar')::int from themes where first_detected_at >= $1`, Day(now)).
		Scan(&opened, &radarToday); err != nil {
		return nil, err
	}
	room := min(RadarThemesPerDay-radarToday, MaxNewPerDay-opened)
	if room <= 0 {
		return nil, nil
	}
	v, err := ReadRadar(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range append(append([]RadarEntry{}, v.Now...), v.Next...) {
		if len(out) >= room {
			break
		}
		if !e.Persistent || e.ThemeID != nil {
			continue
		}
		t, err := DraftFromRadar(ctx, pool, e, "mandate", now)
		if err != nil {
			var c Conflict
			if errors.As(err, &c) {
				continue
			}
			return out, err
		}
		out = append(out, t.Slug)
	}
	return out, nil
}

// radarEntry reads the newest entry of a key.
func radarEntry(ctx context.Context, q DB, market, key string) (RadarEntry, error) {
	var e RadarEntry
	var d time.Time
	var ev []byte
	err := q.QueryRow(ctx, `select day, market, key, kind, name, now_score, next_score, evidence, days_seen, persistent, theme_id::text
		from trend_radar where market = $1 and key = $2 order by day desc limit 1`, market, key).
		Scan(&d, &e.Market, &e.Key, &e.Kind, &e.Name, &e.NowScore, &e.NextScore, &ev, &e.DaysSeen, &e.Persistent, &e.ThemeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	e.Day = d.Format("2006-01-02")
	_ = json.Unmarshal(ev, &e.Evidence)
	return e, err
}

// DraftFromRadar opens a candidate theme from a radar entry (Mandate
// for the top persistent ones, or the operator's Draft): its category or
// ETF, its members above the floor, the radar's evidence. The theme_draft
// call names it; nothing is adopted.
func DraftFromRadar(ctx context.Context, pool *pgxpool.Pool, e RadarEntry, by string, now time.Time) (Theme, error) {
	if e.ThemeID != nil {
		return Theme{}, Conflict{e.Name + " is already a theme."}
	}
	blocked, err := blockedKeys(ctx, pool, now)
	if err != nil {
		return Theme{}, err
	}
	if why, ok := blocked[e.Market+"|"+e.Key]; ok {
		return Theme{}, Conflict{fmt.Sprintf("%s is off the radar: %s.", e.Name, why)}
	}
	ev := map[string]any{"radar": e.Evidence, "radar_kind": e.Kind, "radar_day": e.Day, "days_seen": e.DaysSeen, "by": by}
	name := e.Name
	if e.Market == "stocks" {
		if etf := ETFOfCategory(e.Key); etf != "" {
			ev["etf"] = etf
			if x, ok := ETFByTicker(etf); ok {
				ev["etf_name"], name = x.Name, x.Name
			}
		}
	} else {
		ev["category"], ev["category_name"] = e.Key, e.Name
	}
	var t Theme
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		t, err = Create(ctx, tx, NewTheme{Slug: Slugify(name), Name: name, Source: "radar", Market: e.Market, Categories: []string{e.Key},
			Evidence: ev, Score: e.NowScore + e.NextScore, CreatedBy: "detector"})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update trend_radar set theme_id = $1 where market = $2 and key = $3 and day = $4`, t.ID, e.Market, e.Key, e.Day); err != nil {
			return err
		}
		word := "running"
		if e.Kind == "next" {
			word = "early, unconfirmed"
		}
		return AddEvent(ctx, tx, t.ID, "detected", map[string]any{"line": fmt.Sprintf("The trend radar saw %s (%s) on %d of the last %d days.", name, word, e.DaysSeen, RadarDays),
			"source": "radar", "by": by})
	})
	if err != nil {
		return t, err
	}
	if err := seedRadarMembers(ctx, pool, t, e, now); err != nil {
		log.Printf("themes: radar members for %s: %v", t.Slug, err)
	}
	Narrate(ctx, pool, "Themes", events.Proposed, t, fmt.Sprintf("The trend radar found a possible theme: %s, seen on %d of the last %d days.", name, e.DaysSeen, RadarDays),
		map[string]any{"source": "radar", "kind": e.Kind})
	return Get(ctx, pool, t.ID)
}

// seedRadarMembers gives a radar theme its members, ranked from the
// Mandate's history: a category's coins above the floor from its cached
// list, an ETF's holdings.
func seedRadarMembers(ctx context.Context, pool *pgxpool.Pool, t Theme, e RadarEntry, now time.Time) error {
	var ids []string
	names := map[string][2]string{}
	if t.Market == "stocks" {
		etf := ETFOfCategory(e.Key)
		var raw []byte
		if pool.QueryRow(ctx, `select holdings from theme_etf_holdings where etf = $1`, etf).Scan(&raw) == nil {
			var hs []equity.Holding
			_ = json.Unmarshal(raw, &hs)
			for _, h := range hs {
				if h.Ticker != "" && !IsYardstick(h.Ticker) && len(ids) < MaxMembers {
					ids = append(ids, StockKey(h.Ticker))
					names[StockKey(h.Ticker)] = [2]string{strings.ToUpper(h.Ticker), h.Name}
				}
			}
		}
		if len(ids) == 0 {
			if x, ok := ETFByTicker(etf); ok {
				for _, h := range x.Holdings {
					ids = append(ids, StockKey(h))
					names[StockKey(h)] = [2]string{h, ""}
				}
			}
		}
	} else {
		var ms []cachedMarket
		var body []byte
		if pool.QueryRow(ctx, `select body from coingecko_reads where kind = 'category_members' and key = $1`, e.Key).Scan(&body) == nil {
			_ = json.Unmarshal(body, &ms)
		}
		for _, m := range ms {
			if m.ID != "" && m.ID != BTC && m.MarketCap >= RadarMemberFloor && len(ids) < MaxMembers {
				ids = append(ids, m.ID)
				names[m.ID] = [2]string{m.Symbol, m.Name}
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	bench := BenchID(t.Market)
	ser, err := LoadSeries(ctx, pool, append(append([]string{}, ids...), bench), Day(now).AddDate(0, 0, -400))
	if err != nil {
		return err
	}
	b := ser[bench]
	delete(ser, bench)
	last, ok := b.Last()
	var ranked []Ranked
	th := ThresholdsFrom(ctx, pool)
	if t.Market == "stocks" {
		th = th.ForStocks()
	}
	if ok {
		with := map[string]Series{}
		for id, s := range ser {
			if len(s) >= 22 {
				with[id] = s
			}
		}
		ranked = RankBy(MeasureOf(t.Market), with, b, last.Day, th, func(id string) string { return names[id][0] })
	}
	in := map[string]bool{}
	for _, r := range ranked {
		in[r.ID] = true
	}
	for _, id := range ids {
		if !in[id] {
			ranked = append(ranked, Ranked{CoinNumbers: CoinNumbers{ID: id, Bench: map[bool]string{true: SPY, false: ""}[t.Market == "stocks"]}, Role: Member, Rank: len(ranked) + 1})
		}
	}
	_, err = SetRanked(ctx, pool, t.ID, ranked, names)
	return err
}

// DismissRadar takes an entry off the radar for 30 days.
func DismissRadar(ctx context.Context, pool *pgxpool.Pool, market, key, by, note string) error {
	if market != "crypto" && market != "stocks" {
		return Refusal{"A market is crypto or stocks."}
	}
	if _, err := radarEntry(ctx, pool, market, key); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `insert into trend_radar_dismissals (market, key, dismissed_at, dismissed_by, note) values ($1, $2, now(), $3, nullif($4, ''))
		on conflict (market, key) do update set dismissed_at = now(), dismissed_by = excluded.dismissed_by, note = excluded.note`, market, key, by, note)
	return err
}

// TrendNotices tells the operator of each radar theme drafted and waiting
// (kind trend_emerging), once per theme.
func TrendNotices(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `select t.id::text from themes t where t.source = 'radar' and t.status = 'proposed'
		and not exists (select 1 from theme_event e where e.theme_id = t.id and e.kind = 'trend_notified')`)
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
	n := 0
	for _, id := range ids {
		t, err := Get(ctx, pool, id)
		if err != nil {
			return n, err
		}
		kind, _ := evidenceString(t.Evidence, "radar_kind")
		days, _ := evidenceNumber(t.Evidence, "days_seen")
		word := "a trend running"
		if kind == "next" {
			word = "an early, unconfirmed trend"
		}
		var claim string
		var d struct {
			Claim string `json:"claim"`
		}
		if len(t.Draft) > 0 && json.Unmarshal(t.Draft, &d) == nil {
			claim = d.Claim
		}
		body := fmt.Sprintf("The trend radar saw %s on %d of the last %d days, and the cheap model drafted it.", word, int(days), RadarDays)
		if claim != "" {
			body += " " + claim
		}
		body += " Nothing is adopted until you say so: adopt it or dismiss it on the Themes page."
		if _, err := notify.Notify(ctx, pool, notify.N{Kind: notify.TrendEmerging, Title: "A trend is emerging: " + t.Name, Body: body,
			Href: "/themes/" + t.Slug, Entity: "theme", EntityID: t.ID, DedupeKey: notify.Key(notify.TrendEmerging, t.ID),
			Payload: map[string]any{"theme_id": t.ID, "radar_kind": kind}}); err != nil {
			return n, err
		}
		if err := AddEvent(ctx, pool, t.ID, "trend_notified", map[string]any{"line": "You were told of this radar theme."}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func evidenceString(raw json.RawMessage, k string) (string, bool) {
	m := map[string]any{}
	if json.Unmarshal(raw, &m) != nil {
		return "", false
	}
	v, ok := m[k].(string)
	return v, ok
}

func evidenceNumber(raw json.RawMessage, k string) (float64, bool) {
	m := map[string]any{}
	if json.Unmarshal(raw, &m) != nil {
		return 0, false
	}
	v, ok := m[k].(float64)
	return v, ok
}
