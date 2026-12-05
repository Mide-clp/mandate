package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/equity"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// StockSource is what the stock scan reads; *equity.Client is the live one
// (SEC EDGAR, the FMP free key under the shared day, Yahoo history counted
// and spaced), tests pass a fake.
type StockSource interface {
	History(ctx context.Context, ticker, rng string) (equity.History, error)
	ETFHoldings(ctx context.Context, etf string, top int) (equity.HoldingsSet, error)
	SharesOutstanding(ctx context.Context, cik string) (equity.Shares, error)
	Listing(ctx context.Context, ticker string) (cik, name, exchange string, ok bool, err error)
	FMPProfile(ctx context.Context, ticker string) (*equity.Profile, error)
	EarningsCalendar(ctx context.Context, from, to time.Time) ([]equity.Earning, error)
	Movers(ctx context.Context, list string) ([]equity.Mover, error)
	Funds(ctx context.Context) (map[string]equity.Fund, error)
}

// The stock scan's bounds. Yahoo history is the scarce one (unofficial; the
// core's whole day is equity.YahooDailyCeiling calls): a scan reads at most
// StockHistoryPerScan series, the 32 benchmarks and ETFs first.
const (
	StockHistoryPerScan = 120
	StockETFsPerScan    = 8
	StockMembersPerETF  = 15
	StockNewPerDay      = 3
	// StockProfilesPerScan bounds the FMP profile calls one scan makes to
	// confirm a would-be leader's market cap where SEC has no share count.
	StockProfilesPerScan = 5
	// StockMinMembers is the liquidity floor's member count: holdings at or
	// above the safety check's market cap floor.
	StockMinMembers = 3
)

// StockResult is what one stock scan did.
type StockResult struct {
	Day       string   `json:"day"`
	History   int      `json:"history_calls"`
	Profiles  int      `json:"fmp_profile_calls"`
	Breakouts []string `json:"etf_breakouts"`
	Warm      []string `json:"etfs_read"`
	Leaders   []string `json:"leaders"`
	New       []string `json:"new"`
	Updated   []string `json:"updated"`
	Signals   int      `json:"signals"`
	Notes     []string `json:"notes,omitempty"`
}

type stockMeta struct {
	CIK, Name, Exchange string
	Shares              float64
	SharesSrc           string
}

// nyClose is the newest weekday US session that has closed at now (a
// holiday is not known here: it costs one needless read): the stock numbers
// are read on it, never on a partial day.
func nyClose(now time.Time) time.Time {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.FixedZone("ET", -4*3600)
	}
	ny := now.In(loc)
	d := time.Date(ny.Year(), ny.Month(), ny.Day(), 0, 0, 0, 0, time.UTC)
	if ny.Hour() < 16 || (ny.Hour() == 16 && ny.Minute() < 15) {
		d = d.AddDate(0, 0, -1)
	}
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// refreshStock reads a ticker's history from Yahoo (a year on first sight
// or after a gap, a month after) and stores it: the close as price, close
// times share volume as dollar volume, and the market cap when SEC's share
// count is known (applied to every stored day: an approximation for old
// days that the leader floor tolerates).
func (s *Scanner) refreshStock(ctx context.Context, ticker string, meta *stockMeta, budget *int, res *StockResult) bool {
	id := StockKey(ticker)
	var n int
	var last *time.Time
	_ = s.Pool.QueryRow(ctx, `select count(*)::int, max(day) from theme_member_daily where coingecko_id = $1`, id).Scan(&n, &last)
	today := Day(s.now())
	if last != nil && !last.Before(nyClose(s.now())) {
		return true // already has the newest closed session
	}
	if *budget <= 0 {
		return n > 0
	}
	rng := "1y"
	if n >= 120 && last != nil && today.Sub(*last) < 25*24*time.Hour {
		rng = "1mo"
	}
	*budget--
	res.History++
	h, err := s.Stocks.History(ctx, ticker, rng)
	if err != nil {
		res.Notes = append(res.Notes, ticker+" history: "+err.Error())
		return n > 0
	}
	if t := strings.ToUpper(h.InstrumentType); meta != nil && t != "" && t != "EQUITY" {
		res.Notes = append(res.Notes, fmt.Sprintf("%s is %s on Yahoo, not a company: left out", ticker, strings.ToLower(t)))
		return false
	}
	bars := make([]Bar, 0, len(h.Bars))
	for _, b := range h.Bars {
		if b.Day.After(nyClose(s.now())) {
			continue // a session still trading
		}
		mc := 0.0
		if meta != nil && meta.Shares > 0 {
			mc = meta.Shares * b.Close
		}
		bars = append(bars, Bar{Day: b.Day, Price: b.Close, Volume: b.Close * b.Volume, MarketCap: mc})
	}
	if err := SaveBars(ctx, s.Pool, id, bars); err != nil {
		res.Notes = append(res.Notes, ticker+" history: "+err.Error())
		return n > 0
	}
	return true
}

// metaOf reads a ticker's EDGAR listing and shares outstanding (free;
// cached by the client).
func (s *Scanner) metaOf(ctx context.Context, ticker string) *stockMeta {
	m := &stockMeta{}
	cik, name, ex, ok, err := s.Stocks.Listing(ctx, ticker)
	if err != nil || !ok {
		return m
	}
	m.CIK, m.Name, m.Exchange = cik, name, ex
	if sh, err := s.Stocks.SharesOutstanding(ctx, cik); err == nil && sh.Shares > 0 {
		m.Shares, m.SharesSrc = sh.Shares, sh.Source
	}
	return m
}

// holdingsOf is an ETF's members: the stored N-PORT match when under a
// week old, else a fresh read from EDGAR, else the curated list. The row
// records which and why.
func (s *Scanner) holdingsOf(ctx context.Context, e ETF, res *StockResult) (tickers []string, names map[string]string, source string) {
	names = map[string]string{}
	var src string
	var raw []byte
	var at time.Time
	err := s.Pool.QueryRow(ctx, `select source, holdings, fetched_at from theme_etf_holdings where etf = $1`, e.Ticker).Scan(&src, &raw, &at)
	fresh := err == nil && s.now().Sub(at) < 7*24*time.Hour
	var hs []equity.Holding
	if fresh {
		_ = json.Unmarshal(raw, &hs)
	} else {
		set, ferr := s.Stocks.ETFHoldings(ctx, e.Ticker, 40)
		matched := 0
		for _, h := range set.Holdings {
			if h.Ticker != "" && !IsYardstick(h.Ticker) {
				matched++
			}
		}
		why := ""
		switch {
		case ferr != nil:
			why = ferr.Error()
		case matched < StockMinMembers:
			why = fmt.Sprintf("N-PORT filing of %s matched only %d US listed holdings", set.Filed, matched)
		}
		if why == "" {
			src, hs = "nport", set.Holdings
			b, _ := json.Marshal(hs)
			var filed any
			if set.Filed != "" {
				filed = set.Filed
			}
			_, _ = s.Pool.Exec(ctx, `insert into theme_etf_holdings (etf, source, filed, url, holdings, unmatched, error, fetched_at)
				values ($1, 'nport', $2, $3, $4, $5, null, now()) on conflict (etf) do update set source = 'nport', filed = excluded.filed,
				url = excluded.url, holdings = excluded.holdings, unmatched = excluded.unmatched, error = null, fetched_at = now()`,
				e.Ticker, filed, set.URL, b, set.Unmatched)
		} else {
			res.Notes = append(res.Notes, e.Ticker+" holdings: "+why+"; the curated list stands in")
			src = "curated"
			hs = nil
			for _, t := range e.Holdings {
				hs = append(hs, equity.Holding{Ticker: t})
			}
			b, _ := json.Marshal(hs)
			_, _ = s.Pool.Exec(ctx, `insert into theme_etf_holdings (etf, source, holdings, error, fetched_at)
				values ($1, 'curated', $2, $3, now()) on conflict (etf) do update set source = 'curated', filed = null, url = null,
				holdings = excluded.holdings, unmatched = 0, error = excluded.error, fetched_at = now()`, e.Ticker, b, why)
		}
	}
	seen := map[string]bool{}
	for _, h := range hs {
		t := strings.ToUpper(strings.ReplaceAll(h.Ticker, ".", "-"))
		if t == "" || seen[t] || IsYardstick(t) {
			continue
		}
		seen[t] = true
		tickers = append(tickers, t)
		if h.Name != "" {
			names[t] = h.Name
		}
		if len(tickers) >= StockMembersPerETF {
			break
		}
	}
	return tickers, names, src
}

// EarningsReaction is a stock's move against the benchmark across a
// report: the close before the report day against the close of the session
// after it (so a report before the open or after the close are both in).
func EarningsReaction(s, bench Series, report time.Time) (float64, bool) {
	_, i, ok := s.AtOrBefore(report.AddDate(0, 0, -1), StockLookbackTolerance)
	if !ok {
		return 0, false
	}
	j := sort.Search(len(s), func(k int) bool { return s[k].Day.After(report) })
	if j >= len(s) {
		return 0, false
	}
	pre, post := s[i], s[j]
	b0, ok1 := bench.At(pre.Day)
	b1, ok2 := bench.At(post.Day)
	if !ok1 || !ok2 || pre.Price <= 0 || b0.Price <= 0 {
		return 0, false
	}
	return ((post.Price/pre.Price)/(b1.Price/b0.Price) - 1) * 100, true
}

// Beat is one holding's earnings beat with its reaction.
type Beat struct {
	Ticker   string  `json:"ticker"`
	Date     string  `json:"date"`
	Surprise float64 `json:"eps_surprise_pct"`
	Reaction float64 `json:"reaction_vs_spy_pct"`
}

// EarningsCluster counts the members whose reported EPS beat the estimate
// by the threshold and whose stock then rose against SPY by the reaction
// threshold, in the 14 days ending day.
func EarningsCluster(rows []equity.Earning, members map[string]Series, spy Series, day time.Time, t Thresholds) []Beat {
	var out []Beat
	seen := map[string]bool{}
	for _, e := range rows {
		id := StockKey(e.Symbol)
		s, ok := members[id]
		if !ok || seen[id] {
			continue
		}
		d, err := time.Parse("2006-01-02", e.Date)
		if err != nil || d.After(day) || day.Sub(d) > 14*24*time.Hour {
			continue
		}
		sp, ok := e.Surprise()
		if !ok || sp < t.StockEarningsBeatPct {
			continue
		}
		r, ok := EarningsReaction(s, spy, d)
		if !ok || r < t.StockEarningsReaction {
			continue
		}
		seen[id] = true
		out = append(out, Beat{Ticker: TickerOf(id), Date: e.Date, Surprise: round(sp, 1), Reaction: round(r, 1)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Reaction > out[j].Reaction })
	return out
}

// RunStocks is the stock half of the daily scan: the benchmarks and the ETF
// yardsticks from Yahoo history, ETF breakouts against SPY, the holdings of
// the ETFs that matter (N-PORT, else curated) and their histories, leaders
// (market cap confirmed by SEC or FMP), breadth, earnings clusters,
// catch-up stocks, candidate themes (market stocks), and co-movement among
// the stocks Mandate tracks.
func (s *Scanner) RunStocks(ctx context.Context) (StockResult, error) {
	res := StockResult{}
	if s.Stocks == nil {
		res.Notes = append(res.Notes, "no stock data source")
		return res, nil
	}
	now := s.now()
	th := ThresholdsFrom(ctx, s.Pool)
	ts := th.ForStocks()
	budget := StockHistoryPerScan
	if s.HistoryBudget > 0 {
		budget = s.HistoryBudget
	}

	// 1. The benchmarks and the yardsticks.
	for _, t := range append([]string{SPY, QQQ}, etfTickers()...) {
		s.refreshStock(ctx, t, nil, &budget, &res)
	}
	ids := []string{StockKey(SPY), StockKey(QQQ)}
	for _, e := range StockETFs {
		ids = append(ids, StockKey(e.Ticker))
	}
	ser, err := LoadSeries(ctx, s.Pool, ids, Day(now).AddDate(0, 0, -400))
	if err != nil {
		return res, err
	}
	spy, qqq := ser[StockKey(SPY)], ser[StockKey(QQQ)]
	b, ok := spy.Last()
	if !ok {
		res.Notes = append(res.Notes, "no SPY history: the stock scan has nothing to measure against")
		return res, nil
	}
	day := b.Day
	res.Day = day.Format("2006-01-02")

	// 2. ETF breakouts.
	type etfRead struct {
		e     ETF
		r     ETFBreakout
		score float64
	}
	var reads []etfRead
	for _, e := range StockETFs {
		r, ok := ReadETF(e, ser[StockKey(e.Ticker)], spy, qqq, day, th)
		if !ok {
			continue
		}
		sc := (r.RelSPY30-th.StockETFRel)/math.Max(th.StockETFRel, 1) + (r.VolRatio-th.StockETFVolRatio)/math.Max(th.StockETFVolRatio, 0.1)
		reads = append(reads, etfRead{e, r, sc})
		if r.Fires {
			res.Breakouts = append(res.Breakouts, e.Ticker)
			line := fmt.Sprintf("%s (%s) is %s against SPY in 30 days on %sx its usual dollar volume.", e.Ticker, e.Name, pct(r.RelSPY30), trim(r.VolRatio, 1))
			if e.Tech && r.HasQQQ {
				line = strings.TrimSuffix(line, ".") + fmt.Sprintf(", and %s against QQQ.", pct(r.RelQQQ30))
			}
			if err := RecordSignal(ctx, s.Pool, nil, day, "etf_breakout", ETFCategory(e.Ticker), sc, map[string]any{"etf": e.Ticker, "etf_name": e.Name,
				"rel_spy_30d": round(r.RelSPY30, 1), "rel_spy_7d": round(r.RelSPY7, 1), "rel_qqq_30d": nilIf(!r.HasQQQ, round(r.RelQQQ30, 1)),
				"vol_ratio": round(r.VolRatio, 2), "dollar_volume_20d": round(r.DollarV, 0), "line": line}); err != nil {
				return res, err
			}
			res.Signals++
		}
	}

	// 3. Which ETFs to open: live stock themes', breakouts, the ones half way
	// there, and those holding today's FMP movers (an attention hint).
	live, err := liveThemesOf(ctx, s.Pool, "stocks")
	if err != nil {
		return res, err
	}
	movers := map[string]bool{}
	for _, list := range []string{"biggest-gainers", "most-actives"} {
		ms, err := s.Stocks.Movers(ctx, list)
		if err != nil {
			res.Notes = append(res.Notes, "FMP "+list+": "+err.Error())
			continue
		}
		for _, m := range ms {
			if m.Price >= th.StockMinPrice {
				movers[strings.ToUpper(m.Symbol)] = true
			}
		}
	}
	held := map[string][]string{} // ETF -> stored holdings, for the movers hint
	if rows, err := s.Pool.Query(ctx, `select etf, holdings from theme_etf_holdings`); err == nil {
		for rows.Next() {
			var etf string
			var raw []byte
			if rows.Scan(&etf, &raw) == nil {
				var hs []equity.Holding
				_ = json.Unmarshal(raw, &hs)
				for _, h := range hs {
					if h.Ticker != "" {
						held[etf] = append(held[etf], strings.ToUpper(h.Ticker))
					}
				}
			}
		}
		rows.Close()
	}
	want := map[string]float64{}
	for _, t := range live {
		for _, c := range t.Categories {
			if etf := ETFOfCategory(c); etf != "" {
				want[etf] = math.Inf(1)
			}
		}
	}
	for _, r := range reads {
		hint := 0
		for _, h := range held[r.e.Ticker] {
			if movers[h] {
				hint++
			}
		}
		if r.r.Fires || r.r.RelSPY30 >= th.StockETFRel/2 || hint >= 2 {
			if _, ok := want[r.e.Ticker]; !ok {
				want[r.e.Ticker] = r.score + float64(hint)
			}
		}
	}
	warm := keys(want)
	sort.Slice(warm, func(i, j int) bool {
		if want[warm[i]] != want[warm[j]] {
			return want[warm[i]] > want[warm[j]]
		}
		return warm[i] < warm[j]
	})
	if n := StockETFsPerScan + len(live); len(warm) > n {
		warm = warm[:n]
	}
	res.Warm = warm

	// 4. Their holdings, the holdings' histories and market caps.
	readOf := map[string]etfRead{}
	for _, r := range reads {
		readOf[r.e.Ticker] = r
	}
	names := map[string][2]string{}
	metas := map[string]*stockMeta{}
	type found struct {
		etf     ETF
		read    etfRead
		members map[string]Series
		ranked  []Ranked
		breadth Breadth
		beats   []Beat
		source  string
		score   float64
		ok      bool
		ev      map[string]any
	}
	var founds []found
	earnings, eerr := s.Stocks.EarningsCalendar(ctx, day.AddDate(0, 0, -14), day)
	if eerr != nil {
		res.Notes = append(res.Notes, "FMP earnings calendar: "+eerr.Error())
	}
	profiles := 0
	for _, etf := range warm {
		e, ok := ETFByTicker(etf)
		if !ok {
			continue
		}
		tickers, hnames, src := s.holdingsOf(ctx, e, &res)
		var mids []string
		for _, t := range tickers {
			m := metas[t]
			if m == nil {
				m = s.metaOf(ctx, t)
				metas[t] = m
			}
			if !s.refreshStock(ctx, t, m, &budget, &res) {
				continue
			}
			id := StockKey(t)
			nm := hnames[t]
			if nm == "" {
				nm = m.Name
			}
			names[id] = [2]string{t, nm}
			mids = append(mids, id)
		}
		mser, err := LoadSeries(ctx, s.Pool, mids, day.AddDate(0, 0, -400))
		if err != nil {
			return res, err
		}
		members := map[string]Series{}
		for _, id := range mids {
			if len(mser[id]) >= StockLongBars+1 {
				members[id] = mser[id]
			}
		}
		// a would-be leader with no SEC share count gets one FMP profile for its market cap
		for id, ser := range members {
			n := StockNumbers(id, ser, spy, day)
			if n.MarketCap > 0 || profiles >= StockProfilesPerScan || !n.Has30 || !n.HasVol || n.RelBTC30 < ts.LeaderRelBTC ||
				n.VolRatio < ts.LeaderVolRatio || n.Price < ts.LeaderMinPrice || n.Volume < ts.LeaderMinVol {
				continue
			}
			profiles++
			res.Profiles++
			p, err := s.Stocks.FMPProfile(ctx, TickerOf(id))
			if err != nil || p == nil || p.MarketCap <= 0 {
				res.Notes = append(res.Notes, TickerOf(id)+": market cap not confirmed (no SEC share count, no FMP profile)")
				continue
			}
			sh := p.MarketCap / math.Max(n.Price, 0.01)
			metas[TickerOf(id)].Shares, metas[TickerOf(id)].SharesSrc = sh, "fmp_profile market cap"
			for k := range ser {
				ser[k].MarketCap = sh * ser[k].Price
			}
			_, _ = s.Pool.Exec(ctx, `update theme_member_daily set market_cap = price_usd * $2 where coingecko_id = $1`, id, sh)
		}
		ranked := RankBy(StockMeasure, members, spy, day, ts, func(id string) string { return TickerOf(id) })
		var ns []CoinNumbers
		for _, r := range ranked {
			ns = append(ns, r.CoinNumbers)
		}
		br, _ := BasketBreadth(ns, ts)
		beats := EarningsCluster(earnings, members, spy, day, th)
		big := 0
		var leaders []string
		for _, r := range ranked {
			if r.MarketCap >= th.StockCatchUpMinMcap {
				big++
			}
			if r.Role == Leader {
				leaders = append(leaders, r.ID)
				m := metas[TickerOf(r.ID)]
				ev := map[string]any{"ticker": TickerOf(r.ID), "etf": e.Ticker, "rel_spy_30d": round(r.RelBTC30, 1), "vol_ratio": round(r.VolRatio, 2),
					"market_cap": round(r.MarketCap, 0), "price_usd": r.Price, "dollar_volume_20d": round(r.Volume, 0), "line": r.Reason}
				if m != nil {
					ev["market_cap_source"] = m.SharesSrc
				}
				if err := RecordSignal(ctx, s.Pool, nil, day, "leader_breakout", r.ID, leaderScore(r.CoinNumbers, ts), ev); err != nil {
					return res, err
				}
				res.Signals++
				res.Leaders = append(res.Leaders, TickerOf(r.ID))
			}
		}
		cat := ETFCategory(e.Ticker)
		if br.Fires {
			if err := RecordSignal(ctx, s.Pool, nil, day, "breadth", cat, (br.Median-ts.BreadthMedian)/math.Max(ts.BreadthMedian, 1),
				map[string]any{"etf": e.Ticker, "median_rel_spy_30d": round(br.Median, 1), "breadth_30d": round(br.Share, 1), "members": br.Members,
					"line": fmt.Sprintf("%s holdings: the median one is %s against SPY in 30 days and %s of %d are up more than %s%%.",
						e.Ticker, pct(br.Median), trim(br.Share, 0)+"%", br.Members, trim(ts.BreadthUp, 0))}); err != nil {
				return res, err
			}
			res.Signals++
		}
		earnCluster := len(beats) >= th.StockEarningsCluster
		if earnCluster {
			var bs []string
			for i, x := range beats {
				if i == 4 {
					break
				}
				bs = append(bs, fmt.Sprintf("%s %s", x.Ticker, pct(x.Reaction)))
			}
			if err := RecordSignal(ctx, s.Pool, nil, day, "earnings_cluster", cat, float64(len(beats))/float64(th.StockEarningsCluster),
				map[string]any{"etf": e.Ticker, "beats": beats, "line": fmt.Sprintf("%d %s holdings beat estimates and rose against SPY in two weeks: %s.",
					len(beats), e.Ticker, strings.Join(bs, ", "))}); err != nil {
				return res, err
			}
			res.Signals++
		}
		r := readOf[e.Ticker]
		ev := map[string]any{"etf": e.Ticker, "etf_name": e.Name, "benchmark": SPY, "rel_spy_30d": round(r.r.RelSPY30, 1), "rel_spy_7d": round(r.r.RelSPY7, 1),
			"vol_ratio": round(r.r.VolRatio, 2), "dollar_volume_20d": round(r.r.DollarV, 0), "holdings_source": src, "members": len(members),
			"breadth": br, "leaders": leaders, "earnings_beats": beats}
		if r.r.HasQQQ {
			ev["rel_qqq_30d"] = round(r.r.RelQQQ30, 1)
		}
		f := found{etf: e, read: r, members: members, ranked: ranked, breadth: br, beats: beats, source: src, ev: ev}
		f.ok = r.r.DollarV >= th.StockETFMinDollarVol && big >= StockMinMembers && (r.r.Fires || len(leaders) > 0 || br.Fires || earnCluster)
		if r.r.Fires {
			f.score += r.score
		}
		for _, x := range ranked {
			if x.Role == Leader {
				f.score += leaderScore(x.CoinNumbers, ts)
			}
		}
		if br.Fires {
			f.score += (br.Median - ts.BreadthMedian) / math.Max(ts.BreadthMedian, 1)
		}
		if earnCluster {
			f.score += float64(len(beats)) / float64(th.StockEarningsCluster)
		}
		founds = append(founds, f)
	}

	// 5. Candidate themes (at most StockNewPerDay a day, strongest first)
	// and fresh numbers for the stock themes already open.
	sort.Slice(founds, func(i, j int) bool { return founds[i].score > founds[j].score })
	opened := 0
	for _, f := range founds {
		cat := ETFCategory(f.etf.Ticker)
		t, exists, blocked, err := themeFor(ctx, s.Pool, cat, live)
		if err != nil {
			return res, err
		}
		if blocked || (!exists && (!f.ok || opened >= StockNewPerDay)) {
			continue
		}
		if !exists {
			name := fmt.Sprintf("%s (%s)", f.etf.Name, f.etf.Ticker)
			line := stockDetectedLine(name, f.ranked, f.read.r, f.breadth)
			err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
				var err error
				t, err = Create(ctx, tx, NewTheme{Slug: Slugify(f.etf.Name + "-stocks"), Name: name, Source: "category", Market: "stocks",
					Categories: []string{cat}, Evidence: f.ev, Score: f.score})
				if err != nil {
					return err
				}
				return AddEvent(ctx, tx, t.ID, "detected", map[string]any{"line": line, "score": round(f.score, 2)})
			})
			if err != nil {
				return res, err
			}
			opened++
			res.New = append(res.New, t.Slug)
			Narrate(ctx, s.Pool, "Themes", events.Proposed, t, "Found a possible stock theme: "+line, map[string]any{"market": "stocks"})
		} else {
			ev, _ := json.Marshal(f.ev)
			_, _ = s.Pool.Exec(ctx, `update themes set evidence = evidence || $2::jsonb, score = $3 where id = $1`, t.ID, ev, f.score)
			res.Updated = append(res.Updated, t.Slug)
		}
		added, err := SetRanked(ctx, s.Pool, t.ID, f.ranked, names)
		if err != nil {
			return res, err
		}
		s.stampStockMeta(ctx, t.ID, f.ranked, metas)
		if exists && len(added) > 0 {
			_ = AddEvent(ctx, s.Pool, t.ID, "members_added", map[string]any{"coins": added,
				"line": fmt.Sprintf("%s joined the theme.", joinSyms(added, names))})
		}
		_, _ = s.Pool.Exec(ctx, `update theme_signals set theme_id = $1 where day = $2 and theme_id is null and
			((kind in ('etf_breakout', 'breadth', 'earnings_cluster') and key = $3) or (kind = 'leader_breakout' and key = any($4)))`,
			t.ID, day, cat, rankedLeaders(f.ranked))
	}

	// 6. Stock themes no ETF read covered today (an operator's theme, a
	// theme whose ETF fell out of the warm list): their own members.
	if err := s.refreshLiveStocks(ctx, day, spy, ts, names, metas, &budget, &res); err != nil {
		return res, err
	}
	// 7. Co-movement among the stocks Mandate tracks.
	if n, err := s.stockClusters(ctx, day, spy, &budget, &res); err == nil {
		res.Signals += n
	} else {
		res.Notes = append(res.Notes, "stock clusters: "+err.Error())
	}
	return res, nil
}

func nilIf(cond bool, v any) any {
	if cond {
		return nil
	}
	return v
}

func etfTickers() []string {
	out := make([]string, 0, len(StockETFs))
	for _, e := range StockETFs {
		out = append(out, e.Ticker)
	}
	return out
}

// stampStockMeta puts each stock member's CIK, exchange and the source of
// its market cap into its numbers (the feed sends the exchange on to the
// candidate; the page shows the source).
func (s *Scanner) stampStockMeta(ctx context.Context, themeID string, ranked []Ranked, metas map[string]*stockMeta) {
	for _, r := range ranked {
		m := metas[TickerOf(r.ID)]
		if m == nil {
			continue
		}
		extra := map[string]any{}
		if m.CIK != "" {
			extra["cik"] = m.CIK
		}
		if mic := equity.MIC(m.Exchange, ""); mic != "" {
			extra["mic"] = mic
		}
		if m.SharesSrc != "" {
			extra["market_cap_source"] = m.SharesSrc
		}
		if len(extra) == 0 {
			continue
		}
		b, _ := json.Marshal(extra)
		_, _ = s.Pool.Exec(ctx, `update theme_members set numbers = numbers || $3::jsonb where theme_id = $1 and coingecko_id = $2`, themeID, r.ID, b)
	}
}

func stockDetectedLine(name string, ranked []Ranked, r ETFBreakout, br Breadth) string {
	var lead, catch []string
	for _, x := range ranked {
		switch x.Role {
		case Leader:
			lead = append(lead, TickerOf(x.ID))
		case CatchUp:
			catch = append(catch, TickerOf(x.ID))
		}
	}
	line := fmt.Sprintf("%s, %d stocks, the ETF %s against SPY in 30 days", name, len(ranked), pct(r.RelSPY30))
	if br.Members > 0 {
		line += fmt.Sprintf(", median holding %s", pct(br.Median))
	}
	if len(lead) > 0 && len(catch) > 0 {
		line += fmt.Sprintf(", %s flagged as catching up to %s", strings.Join(catch, " and "), strings.Join(lead, " and "))
	} else if len(lead) > 0 {
		line += ", led by " + strings.Join(lead, " and ")
	}
	return line + "."
}

// refreshLiveStocks ranks the live stock themes the ETF pass did not
// update, on their own members (their histories topped up first).
func (s *Scanner) refreshLiveStocks(ctx context.Context, day time.Time, spy Series, ts Thresholds, names map[string][2]string,
	metas map[string]*stockMeta, budget *int, res *StockResult) error {
	live, err := liveThemesOf(ctx, s.Pool, "stocks")
	if err != nil {
		return err
	}
	for _, t := range live {
		if contains(res.Updated, t.Slug) || contains(res.New, t.Slug) {
			continue
		}
		ms, err := Members(ctx, s.Pool, t.ID, false)
		if err != nil {
			return err
		}
		var ids []string
		for _, m := range ms {
			tk := TickerOf(m.Coin)
			if tk == "" || m.Role == string(Exclude) {
				continue
			}
			meta := metas[tk]
			if meta == nil {
				meta = s.metaOf(ctx, tk)
				metas[tk] = meta
			}
			if s.refreshStock(ctx, tk, meta, budget, res) {
				ids = append(ids, m.Coin)
			}
			if _, ok := names[m.Coin]; !ok {
				names[m.Coin] = [2]string{firstNonEmpty(m.Symbol, tk), m.Name}
			}
		}
		ser, err := LoadSeries(ctx, s.Pool, ids, day.AddDate(0, 0, -400))
		if err != nil {
			return err
		}
		for id, x := range ser {
			if len(x) < StockLongBars+1 {
				delete(ser, id)
			}
		}
		ranked := RankBy(StockMeasure, ser, spy, day, ts, func(id string) string { return TickerOf(id) })
		if _, err := SetRanked(ctx, s.Pool, t.ID, ranked, names); err != nil {
			return err
		}
		s.stampStockMeta(ctx, t.ID, ranked, metas)
		res.Updated = append(res.Updated, t.Slug)
	}
	return nil
}

// stockClusters records pairs of tracked stocks (watched, held, members of
// live stock themes) whose returns against SPY moved together (correlation
// 0.5 or more over 21 trading days) though no ETF Mandate reads holds
// both: a link the yardsticks miss.
func (s *Scanner) stockClusters(ctx context.Context, day time.Time, spy Series, budget *int, res *StockResult) (int, error) {
	rows, err := s.Pool.Query(ctx, `select distinct id from (
			select 'us:' || upper(replace(s.identifier, '.', '-')) as id from subjects s where s.kind = 'stock' and (s.status in ('watchlist', 'promoted', 'position')
				or exists (select 1 from watchlist_items w where w.subject_id = s.id)
				or exists (select 1 from portfolio_positions p where p.subject_id = s.id and p.status = 'open'))
			union select m.coingecko_id from theme_members m join themes t on t.id = m.theme_id
				where m.removed_at is null and m.role <> 'excluded' and t.market = 'stocks' and t.status in ('candidate', 'proposed', 'active', 'weakening')
		) x where id like 'us:%' limit 60`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && !IsYardstick(TickerOf(id)) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	// a watched stock no theme reads gets its history too (within the scan's bound)
	for _, id := range ids {
		s.refreshStock(ctx, TickerOf(id), s.metaOf(ctx, TickerOf(id)), budget, res)
	}
	ser, err := LoadSeries(ctx, s.Pool, ids, day.AddDate(0, 0, -60))
	if err != nil {
		return 0, err
	}
	together := map[string]map[string]bool{} // ticker -> ETFs holding it
	if hr, err := s.Pool.Query(ctx, `select etf, holdings from theme_etf_holdings`); err == nil {
		for hr.Next() {
			var etf string
			var raw []byte
			if hr.Scan(&etf, &raw) == nil {
				var hs []equity.Holding
				_ = json.Unmarshal(raw, &hs)
				for _, h := range hs {
					k := StockKey(h.Ticker)
					if together[k] == nil {
						together[k] = map[string]bool{}
					}
					together[k][etf] = true
				}
			}
		}
		hr.Close()
	}
	shared := func(a, b string) bool {
		for e := range together[a] {
			if together[b][e] {
				return true
			}
		}
		return false
	}
	sort.Strings(ids)
	n := 0
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			a, b := ids[i], ids[j]
			c, ok := Corr21(ser[a], ser[b], spy, day)
			if !ok || c < 0.5 || shared(a, b) {
				continue
			}
			var themeID *string
			var tid string
			if s.Pool.QueryRow(ctx, `select m.theme_id::text from theme_members m join themes t on t.id = m.theme_id
				where m.coingecko_id in ($1, $2) and m.removed_at is null and t.status in ('proposed', 'active', 'weakening') limit 1`, a, b).Scan(&tid) == nil {
				themeID = &tid
			}
			if err := RecordSignal(ctx, s.Pool, themeID, day, "cluster", a+"+"+b, c, map[string]any{"a": a, "b": b, "corr_21d": round(c, 2), "benchmark": SPY,
				"line": fmt.Sprintf("%s and %s moved together against SPY over a month (correlation %s) though no ETF we read holds both.",
					TickerOf(a), TickerOf(b), trim(c, 2))}); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
