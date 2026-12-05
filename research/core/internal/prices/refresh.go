package prices

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/cmc"
	"github.com/mide-clp/mandate/research/core/internal/quota"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Cadence of the legacy scheduler and its manual refresh cooldown.
const (
	RefreshInterval = 30 * time.Minute
	ManualCooldown  = 5 * time.Minute
)

// Target is one subject to mark.
type Target struct {
	SubjectID  string `json:"subject_id"`
	Kind       string `json:"kind"`
	Chain      string `json:"chain"`
	Identifier string `json:"identifier"`
	Symbol     string `json:"symbol"`
	// CoinGeckoID is the resolver's id (subject_tokens.coingecko_id): a
	// protocol is priced by its token through it, and a coin uses it ahead
	// of its identifier.
	CoinGeckoID string `json:"coingecko_id,omitempty"`
	// CMCID is the CoinMarketCap id the identity pass matched
	// (subject_tokens.cmc_id); 0 when none.
	CMCID int `json:"cmc_id,omitempty"`
	// CMCMain says CoinMarketCap is asked first for it: the usual sources
	// gave no price MainAfter scheduled checks in a row and CoinMarketCap
	// answered (subject_tokens.cmc_main_since).
	CMCMain bool `json:"cmc_main,omitempty"`
	// CMCProbe is set on a main target once a ProbeEvery: the usual sources
	// are asked first again that time, and a price from them ends the
	// CoinMarketCap first spell.
	CMCProbe bool `json:"-"`
}

// When CoinMarketCap becomes an asset's first price source, and how often
// the usual sources are tried again while it is.
const (
	MainAfter  = 3
	ProbeEvery = 24 * time.Hour
)

// crypto says whether a target is a crypto asset CoinMarketCap can price.
func crypto(t Target) bool {
	switch strings.ToLower(t.Kind) {
	case "coin", "token", "memecoin", "protocol", "project":
		return true
	}
	return false
}

type scheduledKey struct{}

// Scheduled marks ctx as the scheduled price check, whose CoinMarketCap
// calls may use the day's reserve (cmc.Essential); every other quote (a
// watchlist opened, a logged quantity) stops at it (cmc.Optional).
func Scheduled(ctx context.Context) context.Context {
	return context.WithValue(ctx, scheduledKey{}, true)
}

func cmcClass(ctx context.Context) cmc.Class {
	if v, _ := ctx.Value(scheduledKey{}).(bool); v {
		return cmc.Essential
	}
	return cmc.Optional
}

// CoinID is the CoinGecko id a target is priced by: the resolver's, else a
// coin's own identifier.
func (t Target) CoinID() string {
	if id := strings.TrimSpace(t.CoinGeckoID); id != "" {
		return id
	}
	if strings.EqualFold(t.Kind, "coin") {
		return strings.TrimSpace(t.Identifier)
	}
	return ""
}

// Route names the source family a subject is priced from: cash, fx, stock,
// coingecko (a coin, or a protocol or project by its token's CoinGecko id),
// dex (a token by its contract), or "" when it has no price path (Why says
// why).
func Route(t Target) string {
	kind := strings.ToLower(t.Kind)
	ident := strings.TrimSpace(t.Identifier)
	switch {
	case kind == "cash":
		return "cash"
	case kind == "fx" || (kind == "stock" && KnownFX[strings.ToUpper(ident)]):
		return "fx"
	case kind == "coin":
		if t.CoinID() != "" {
			return "coingecko"
		}
	case kind == "stock":
		if ident != "" {
			return "stock"
		}
	case kind == "token" || kind == "memecoin":
		if ident != "" {
			return "dex"
		}
		if t.CoinID() != "" {
			return "coingecko"
		}
	case kind == "project" || kind == "protocol":
		// a protocol's identifier is its DefiLlama slug, not a token: it is
		// priced by the token the resolver found for it
		if kind == "project" && addressLike(ident) {
			return "dex"
		}
		if t.CoinID() != "" {
			return "coingecko"
		}
	}
	return ""
}

// Mark is one quote ready for price_history.
type Mark struct {
	SubjectID string   `json:"subject_id"`
	Price     float64  `json:"price"`
	Liquidity *float64 `json:"liquidity,omitempty"`
	Source    string   `json:"source"`
}

// Quote prices a set of targets with one batched call per family. It never
// fails as a whole: per family errors are returned as notes beside whatever
// was priced.
func Quote(ctx context.Context, s *Sources, targets []Target, now time.Time) ([]Mark, []string) {
	marks, notes, _ := QuoteWhy(ctx, s, targets, now)
	return marks, notes
}

// QuoteWhy is Quote that also says, per subject id, why a target got no
// price, in words the console can print after "Price unavailable:".
//
// CoinMarketCap, when a key is configured, is the fallback for crypto: a
// target the usual route left unpriced is asked there by its CoinMarketCap
// id, in one batched call (source "coinmarketcap"); a token with no id
// whose chain the DEX API covers is asked by address, at most once a
// cmc.DexEvery (source "coinmarketcap_dex"). A target marked CMCMain is
// asked at CoinMarketCap first and goes to its usual route only when
// CoinMarketCap has nothing for it.
func QuoteWhy(ctx context.Context, s *Sources, targets []Target, now time.Time) ([]Mark, []string, map[string]string) {
	if !s.CMC.On() {
		return quoteRoutes(ctx, s, targets, now)
	}
	class := cmcClass(ctx)
	var first, rest []Target
	for _, t := range targets {
		if t.CMCMain && !t.CMCProbe && t.CMCID > 0 && crypto(t) {
			first = append(first, t)
		} else {
			rest = append(rest, t)
		}
	}
	var marks []Mark
	var notes []string
	tried := map[string]bool{}
	if len(first) > 0 {
		got, err := s.cmcQuotes(ctx, class, first)
		if err != nil {
			notes = append(notes, err.Error())
		}
		for _, t := range first {
			tried[t.SubjectID] = true
			if p, ok := got[t.CMCID]; ok {
				marks = append(marks, Mark{SubjectID: t.SubjectID, Price: p, Source: "coinmarketcap"})
			} else {
				rest = append(rest, t)
			}
		}
	}
	m2, n2, why := quoteRoutes(ctx, s, rest, now)
	marks, notes = append(marks, m2...), append(notes, n2...)
	priced := map[string]bool{}
	for _, m := range marks {
		priced[m.SubjectID] = true
	}
	var need []Target
	for _, t := range rest {
		if !priced[t.SubjectID] && !tried[t.SubjectID] && t.CMCID > 0 && crypto(t) {
			need = append(need, t)
		}
	}
	n := 0
	if len(need) > 0 {
		got, err := s.cmcQuotes(ctx, class, need)
		if err != nil {
			notes = append(notes, err.Error())
		}
		for _, t := range need {
			if p, ok := got[t.CMCID]; ok {
				marks = append(marks, Mark{SubjectID: t.SubjectID, Price: p, Source: "coinmarketcap"})
				priced[t.SubjectID] = true
				delete(why, t.SubjectID)
				n++
			} else {
				why[t.SubjectID] = withCMC(ctx, why[t.SubjectID], err)
			}
		}
	}
	for _, t := range rest {
		k := strings.ToLower(t.Kind)
		if priced[t.SubjectID] || t.CMCID > 0 || (k != "token" && k != "memecoin") || !addressLike(strings.TrimSpace(t.Identifier)) {
			continue
		}
		if _, ok := cmc.DexPlatforms[strings.ToLower(strings.TrimSpace(t.Chain))]; !ok {
			continue
		}
		q, err := s.CMC.DexPrice(ctx, t.Chain, t.Identifier)
		if errors.Is(err, cmc.ErrTooSoon) {
			continue
		}
		if err != nil {
			why[t.SubjectID] = withCMC(ctx, why[t.SubjectID], err)
			continue
		}
		liq := q.Liquidity
		m := Mark{SubjectID: t.SubjectID, Price: q.Price, Source: "coinmarketcap_dex"}
		if liq > 0 {
			m.Liquidity = &liq
		}
		marks = append(marks, m)
		priced[t.SubjectID] = true
		delete(why, t.SubjectID)
		n++
	}
	if n > 0 {
		notes = append(notes, fmt.Sprintf("coinmarketcap priced %d the usual sources could not", n))
	}
	return marks, notes, why
}

// cmcQuotes asks CoinMarketCap for the targets' ids in one batched call.
func (s *Sources) cmcQuotes(ctx context.Context, class cmc.Class, ts []Target) (map[int]float64, error) {
	ids := make([]int, 0, len(ts))
	for _, t := range ts {
		ids = append(ids, t.CMCID)
	}
	got, err := s.CMC.Quotes(ctx, class, ids)
	out := make(map[int]float64, len(got))
	for id, q := range got {
		out[id] = q.Price
	}
	return out, err
}

// quoteRoutes is the usual sources by route, CoinMarketCap aside.
func quoteRoutes(ctx context.Context, s *Sources, targets []Target, now time.Time) ([]Mark, []string, map[string]string) {
	var marks []Mark
	var notes []string
	why := map[string]string{}
	byRoute := map[string][]Target{}
	for _, t := range targets {
		r := Route(t)
		if r == "" {
			notes = append(notes, "no price route for "+t.Kind+" "+t.Identifier)
			why[t.SubjectID] = Why(t)
			continue
		}
		byRoute[r] = append(byRoute[r], t)
	}
	for _, t := range byRoute["cash"] {
		marks = append(marks, Mark{SubjectID: t.SubjectID, Price: 1, Source: "fixed"})
	}
	if ts := byRoute["coingecko"]; len(ts) > 0 {
		ids := make([]string, len(ts))
		for i, t := range ts {
			ids[i] = t.CoinID()
		}
		got, err := s.CoinGecko(ctx, ids)
		if err != nil {
			notes = append(notes, "coingecko: "+err.Error())
		}
		for _, t := range ts {
			if p, ok := got[t.CoinID()]; ok {
				marks = append(marks, Mark{SubjectID: t.SubjectID, Price: p, Source: "coingecko"})
			} else {
				why[t.SubjectID] = coinWhy(ctx, t, err)
			}
		}
	}
	if ts := byRoute["stock"]; len(ts) > 0 {
		syms := make([]string, len(ts))
		for i, t := range ts {
			syms[i] = strings.ToUpper(t.Identifier)
		}
		got, src := s.Stocks(ctx, uniqSorted(syms), now)
		for _, t := range ts {
			sym := strings.ToUpper(t.Identifier)
			if p, ok := got[sym]; ok {
				marks = append(marks, Mark{SubjectID: t.SubjectID, Price: p, Source: src[sym]})
			} else {
				notes = append(notes, "no stock quote for "+sym)
				why[t.SubjectID] = late(ctx, "neither FMP nor Yahoo Finance has a quote for "+sym)
			}
		}
	}
	if ts := byRoute["fx"]; len(ts) > 0 {
		codes := make([]string, len(ts))
		for i, t := range ts {
			codes[i] = strings.ToUpper(t.Identifier)
		}
		got, src := s.FX(ctx, codes)
		for _, t := range ts {
			c := strings.ToUpper(t.Identifier)
			if p, ok := got[c]; ok {
				marks = append(marks, Mark{SubjectID: t.SubjectID, Price: p, Source: src[c]})
			} else {
				notes = append(notes, "no FX rate for "+c)
				why[t.SubjectID] = late(ctx, "no exchange rate source has "+c)
			}
		}
	}
	if ts := byRoute["dex"]; len(ts) > 0 {
		cg, cgNotes := TokenPrices(ctx, s, ts, now)
		notes = append(notes, cgNotes...)
		for _, t := range ts {
			// DexScreener's deepest pair is still read for every token: its
			// liquidity is what the liquidity alerts compare day on day, and
			// it is the price when CoinGecko has none.
			q, err := s.DexDeepest(ctx, t.Identifier)
			if m, ok := cg[t.SubjectID]; ok {
				if err == nil {
					liq := q.Liquidity
					m.Liquidity = &liq
				}
				marks = append(marks, m)
				continue
			}
			if err != nil {
				notes = append(notes, err.Error())
				why[t.SubjectID] = dexWhy(ctx, err)
				continue
			}
			liq := q.Liquidity
			marks = append(marks, Mark{SubjectID: t.SubjectID, Price: q.Price, Liquidity: &liq, Source: "dexscreener"})
		}
	}
	return marks, notes, why
}

// TokenPrices is the source selection for tokens tracked by contract
// address (CoinGecko's portfolio tracking guide): CoinGecko's aggregated
// /simple/token_price per asset platform first (source "coingecko"), then
// the on-chain simple price for what CoinGecko does not list or holds only
// a stale price for (source "coingecko_onchain"). What neither prices is
// left to DexScreener's deepest pair, which Quote reads anyway. A token
// whose chain has no CoinGecko platform goes straight to DexScreener.
func TokenPrices(ctx context.Context, s *Sources, ts []Target, now time.Time) (map[string]Mark, []string) {
	out := map[string]Mark{}
	var notes []string
	byChain := map[string][]Target{}
	var chains []string
	for _, t := range ts {
		c := strings.ToLower(strings.TrimSpace(t.Chain))
		if _, ok := TokenChains[c]; !ok {
			continue
		}
		if _, seen := byChain[c]; !seen {
			chains = append(chains, c)
		}
		byChain[c] = append(byChain[c], t)
	}
	for _, c := range chains {
		tc := TokenChains[c]
		group := byChain[c]
		addrs := make([]string, len(group))
		for i, t := range group {
			addrs[i] = strings.TrimSpace(t.Identifier)
		}
		got, stale, err := s.CoinGeckoTokens(ctx, tc, addrs, now)
		if err != nil {
			notes = append(notes, "coingecko token price "+tc.Platform+": "+err.Error())
		}
		var missing []string
		for _, t := range group {
			a := strings.TrimSpace(t.Identifier)
			if p, ok := got[a]; ok {
				out[t.SubjectID] = Mark{SubjectID: t.SubjectID, Price: p, Source: "coingecko"}
			} else {
				missing = append(missing, a)
			}
		}
		for _, a := range stale {
			notes = append(notes, "coingecko price for "+a+" on "+tc.Platform+" is older than "+MaxTokenAge.String()+"; next source used")
		}
		if len(missing) == 0 {
			continue
		}
		oc, err := s.CoinGeckoOnchain(ctx, tc, missing)
		if err != nil {
			notes = append(notes, "coingecko onchain "+tc.Network+": "+err.Error())
		}
		for _, t := range group {
			if _, done := out[t.SubjectID]; done {
				continue
			}
			if p, ok := oc[strings.TrimSpace(t.Identifier)]; ok {
				out[t.SubjectID] = Mark{SubjectID: t.SubjectID, Price: p, Source: "coingecko_onchain"}
			}
		}
	}
	return out, notes
}

// Targets lists every subject the book or a watchlist cares about: open
// portfolio positions, every watchlist item, and fx and cash subjects that
// were ever logged.
func Targets(ctx context.Context, pool *pgxpool.Pool) ([]Target, error) {
	rows, err := pool.Query(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.symbol, ''),
			coalesce(nullif(t.coingecko_id, ''), nullif(s.meta->>'coingecko_id', ''), ''),
			coalesce(t.cmc_id, 0), t.cmc_main_since is not null,
			coalesce(t.cmc_main_since is not null and (t.cmc_probe_at is null or t.cmc_probe_at < now() - make_interval(secs => $1)), false)
		from subjects s left join subject_tokens t on t.subject_id = s.id where s.id in (
			select subject_id from portfolio_positions where status = 'open'
			union select subject_id from watchlist_items
			union select l.subject_id from position_log l join subjects x on x.id = l.subject_id where x.kind in ('fx', 'cash'))
		order by s.kind, s.identifier`, ProbeEvery.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Target
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.SubjectID, &t.Kind, &t.Chain, &t.Identifier, &t.Symbol, &t.CoinGeckoID, &t.CMCID, &t.CMCMain, &t.CMCProbe); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Store appends marks to price_history in one batch at one timestamp.
func Store(ctx context.Context, pool *pgxpool.Pool, marks []Mark, ts time.Time) error {
	if len(marks) == 0 {
		return nil
	}
	ids := make([]string, len(marks))
	px := make([]float64, len(marks))
	liq := make([]*float64, len(marks))
	src := make([]string, len(marks))
	for i, m := range marks {
		ids[i], px[i], liq[i], src[i] = m.SubjectID, m.Price, m.Liquidity, m.Source
	}
	_, err := pool.Exec(ctx, `insert into price_history (subject_id, price_usd, liquidity_usd, source, ts)
		select u.id::uuid, u.p, u.l, u.s, $5 from unnest($1::text[], $2::float8[], $3::float8[], $4::text[]) as u(id, p, l, s)`,
		ids, px, liq, src, ts)
	return err
}

// Result is what one refresh did.
type Result struct {
	Requested int       `json:"requested"`
	Updated   int       `json:"updated"`
	Errors    []string  `json:"errors,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// Refresher is the one price loop of the process, shared by the scheduler
// and the manual refresh endpoint so they agree on the cooldown.
type Refresher struct {
	pool    *pgxpool.Pool
	sources *Sources

	mu         sync.Mutex
	refreshing bool
	last       time.Time
	lastResult *Result
	subs       []chan time.Time
	// why is the last refresh's reason per subject id that got no price.
	why map[string]string
}

// Why is the last scheduled refresh's reason a subject got no price; ""
// when it was priced or has not been tried.
func (r *Refresher) Why(subjectID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.why[subjectID]
}

var (
	sharedOnce sync.Once
	shared     *Refresher
)

// Shared returns the process wide refresher.
func Shared(pool *pgxpool.Pool) *Refresher {
	sharedOnce.Do(func() {
		src := NewSources()
		if pool != nil {
			// the price loop stops at its own ceiling of the shared FMP day,
			// below research's (package quota)
			src.Quota = func(ctx context.Context) bool {
				ok, _, err := quota.Take(ctx, pool, quota.FMP, quota.FMPPriceCeiling)
				return ok && err == nil
			}
		}
		if pool != nil {
			// CoinMarketCap: off unless its key file holds a key; its
			// credits are guarded per day in api_calls (package cmc)
			src.CMC = cmc.Shared(pool)
		}
		shared = &Refresher{pool: pool, sources: src}
	})
	return shared
}

// Sources exposes the live sources (the watchlist API prices items with them).
func (r *Refresher) Sources() *Sources { return r.sources }

// Subscribe returns a channel that receives the timestamp of each completed
// refresh; the portfolio snapshot loop values the book right after prices land.
func (r *Refresher) Subscribe() <-chan time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := make(chan time.Time, 1)
	r.subs = append(r.subs, ch)
	return ch
}

// ErrBusy means a refresh is already running.
var ErrBusy = errors.New("a price refresh is already in progress")

// RefreshNow prices every target and stores the marks.
func (r *Refresher) RefreshNow(ctx context.Context) (*Result, error) {
	r.mu.Lock()
	if r.refreshing {
		r.mu.Unlock()
		return nil, ErrBusy
	}
	r.refreshing = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.refreshing = false
		r.mu.Unlock()
	}()
	targets, err := Targets(ctx, r.pool)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	marks, notes, why := QuoteWhy(Scheduled(ctx), r.sources, targets, now)
	if err := Store(ctx, r.pool, marks, now); err != nil {
		return nil, err
	}
	Explain(ctx, r.pool, targets, why)
	markCoinGecko(ctx, r.pool, r.sources)
	if r.sources.CMC.On() {
		if err := Streaks(ctx, r.pool, targets, marks); err != nil {
			log.Printf("prices: coinmarketcap streaks: %v", err)
		}
		cmc.RefreshKeyInfo(ctx, r.pool, r.sources.CMC)
		// the 00:30 UTC snapshot for the research context (migration 0055)
		if d, err := cmc.DailyPass(ctx, r.pool, r.sources.CMC, now); err != nil {
			log.Printf("prices: coinmarketcap daily: %v", err)
		} else if d.Quotes > 0 {
			log.Printf("prices: coinmarketcap daily: %d quote(s), regime %v, %d categories", d.Quotes, d.Regime, d.Categories)
		}
	}
	res := &Result{Requested: len(targets), Updated: len(marks), Errors: notes, Timestamp: now}
	r.mu.Lock()
	r.last, r.lastResult, r.why = now, res, why
	subs := append([]chan time.Time{}, r.subs...)
	r.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- now:
		default:
		}
	}
	return res, nil
}

// Status is the legacy /prices/status payload.
type Status struct {
	IsRefreshing      bool       `json:"isRefreshing"`
	LastRefresh       *time.Time `json:"lastRefresh"`
	CanRefresh        bool       `json:"canRefresh"`
	SecondsUntilNext  int        `json:"secondsUntilNext"`
	IntervalSeconds   int        `json:"intervalSeconds"`
	LastRefreshResult *Result    `json:"lastRefreshResult"`
}

// StatusAt reports the cooldown state as of now.
func (r *Refresher) StatusAt(now time.Time) Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	interval, cooldown := r.cadence()
	st := Status{IsRefreshing: r.refreshing, CanRefresh: true, IntervalSeconds: int(interval.Seconds()), LastRefreshResult: r.lastResult}
	if !r.last.IsZero() {
		t := r.last
		st.LastRefresh = &t
		elapsed := now.Sub(r.last)
		st.CanRefresh = elapsed >= cooldown
		if !st.CanRefresh {
			st.SecondsUntilNext = int((cooldown - elapsed).Seconds())
		}
	}
	return st
}

// Live is the live price for one subject when the operator logs
// a quantity: always a live quote first, the newest stored mark only when
// every live source fails, and the source named either way.
func (r *Refresher) Live(ctx context.Context, t Target) (price float64, source string, asOf *time.Time, err error) {
	marks, _ := Quote(ctx, r.sources, []Target{t}, time.Now().UTC())
	if len(marks) > 0 {
		return marks[0].Price, "live", nil, nil
	}
	var p float64
	var ts time.Time
	if err := r.pool.QueryRow(ctx, `select price_usd, ts from price_history where subject_id = $1 order by ts desc, id desc limit 1`, t.SubjectID).Scan(&p, &ts); err == nil {
		return p, "stored", &ts, nil
	}
	return 0, "none", nil, errors.New("no live price available; pass price_override to log it manually")
}

// Loop refreshes every 30 minutes for the life of ctx, after a short boot
// delay. Prices are not research spend, so the kill switch does not stop them.
func Loop(ctx context.Context, pool *pgxpool.Pool) {
	r := Shared(pool)
	select {
	case <-ctx.Done():
		return
	case <-time.After(15 * time.Second):
	}
	for {
		if res, err := r.RefreshNow(ctx); err != nil {
			log.Printf("prices: refresh: %v", err)
		} else {
			log.Printf("prices: %d/%d subjects marked, %d note(s)", res.Updated, res.Requested, len(res.Errors))
		}
		interval, _ := r.cadence()
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// cadence is the refresh interval and the manual cooldown from Settings
// (price_refresh_minutes, price_manual_cooldown_minutes), read each time;
// the constants are the fallback with no database.
func (r *Refresher) cadence() (time.Duration, time.Duration) {
	if r.pool == nil {
		return RefreshInterval, ManualCooldown
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	iv, cd := knobs.Minutes(ctx, r.pool, "price_refresh_minutes"), knobs.Minutes(ctx, r.pool, "price_manual_cooldown_minutes")
	if iv <= 0 {
		iv = RefreshInterval
	}
	if cd <= 0 {
		cd = ManualCooldown
	}
	return iv, cd
}

// markCoinGecko records the CoinGecko price calls' last success and last
// error under connection_status "coingecko", the row Settings > Connections
// shows (the worker's data tools write the same row). Never the key: the
// error is a key-free URL and a status, and the key travels in a header.
func markCoinGecko(ctx context.Context, pool *pgxpool.Pool, s *Sources) {
	if pool == nil {
		return
	}
	ok, errText, errAt := s.CoinGeckoStatus()
	present := s.CoinGeckoKey != ""
	if !ok.IsZero() {
		_, _ = pool.Exec(ctx, `insert into connection_status (name, present, reported_by, last_success, updated_at) values ('coingecko', $1, 'core', $2, now())
			on conflict (name) do update set last_success = greatest(connection_status.last_success, excluded.last_success), updated_at = now()`, present, ok)
	}
	if !errAt.IsZero() {
		_, _ = pool.Exec(ctx, `insert into connection_status (name, present, reported_by, last_error, last_error_at, updated_at) values ('coingecko', $1, 'core', $2, $3, now())
			on conflict (name) do update set last_error = excluded.last_error, last_error_at = excluded.last_error_at, updated_at = now()
			where connection_status.last_error_at is null or connection_status.last_error_at < excluded.last_error_at`, present, errText, errAt)
	}
}

// Streaks keeps, per crypto asset with a CoinMarketCap id, how many
// scheduled checks in a row the usual sources gave it no price, and moves
// CoinMarketCap to first for it when that reaches MainAfter and
// CoinMarketCap priced it. A price from the usual sources (on a probe, or
// after CoinMarketCap had nothing) ends the spell; so does CoinMarketCap
// failing it. Only the scheduled check calls this.
func Streaks(ctx context.Context, pool *pgxpool.Pool, targets []Target, marks []Mark) error {
	src := map[string]string{}
	for _, m := range marks {
		src[m.SubjectID] = m.Source
	}
	var ids []string
	var usual, viaCMC, probed []bool
	for _, t := range targets {
		if t.CMCID <= 0 || !crypto(t) {
			continue
		}
		s, ok := src[t.SubjectID]
		ids = append(ids, t.SubjectID)
		usual = append(usual, ok && !strings.HasPrefix(s, "coinmarketcap"))
		viaCMC = append(viaCMC, ok && s == "coinmarketcap")
		probed = append(probed, t.CMCMain && t.CMCProbe)
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `update subject_tokens t set
			price_misses = case when u.usual then 0 else t.price_misses + 1 end,
			cmc_main_since = case when u.usual or not u.cmc then null
				when t.price_misses + 1 >= $5 then coalesce(t.cmc_main_since, now())
				else t.cmc_main_since end,
			cmc_probe_at = case when u.probed then now()
				when t.cmc_main_since is null and u.cmc and not u.usual and t.price_misses + 1 >= $5 then now()
				else t.cmc_probe_at end
		from unnest($1::uuid[], $2::bool[], $3::bool[], $4::bool[]) as u(id, usual, cmc, probed)
		where t.subject_id = u.id`, ids, usual, viaCMC, probed, MainAfter)
	return err
}
