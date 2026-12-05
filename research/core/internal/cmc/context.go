package cmc

// The research context jobs (migration 0055), all off with no key:
//
//   - Probe: one call to each endpoint whose Basic plan access the
//     documentation does not state. HTTP 200 means allowed; a refusal as not
//     on the plan (HTTP 403, error 1006) costs nothing and means not
//     allowed; anything else is not known yet and is asked again after
//     ProbeRetry. Kept in cmc_endpoint_access and shown in Settings.
//   - DailyPass, from the price refresher: at 00:30 UTC (or the first
//     refresh after it), the full latest quote of every matched coin
//     (Essential, 1 credit per 100 coins), then the regime (global metrics,
//     and CoinMarketCap's fear and greed when the probe allowed it) and the
//     categories snapshot when allowed (Optional).
//   - InfoPass, from the resolver loop: the profile of every matched coin,
//     weekly (Optional, 1 credit per 100 coins).
//   - BackfillPass, from the resolver loop: one year of daily quotes for
//     held and watchlist coins only, once each, at most BackfillPerDay
//     credits a UTC day (Optional, 4 credits a coin).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cadence and pacing.
const (
	// DailyAt is when the daily snapshot is due: 00:30 UTC, after the UTC
	// day's rollover has settled.
	DailyAt = 30 * time.Minute
	// InfoEvery is how old a profile may grow.
	InfoEvery = 7 * 24 * time.Hour
	// InfoPerPass bounds the profiles one pass asks for.
	InfoPerPass = 200
	// BackfillPerDay is the most credits the backfill spends in a UTC day.
	BackfillPerDay = 50
	// BackfillDays is the history it asks for: one year, the Basic plan's
	// daily range.
	BackfillDays = 365
	// BackfillRetry is how long a coin whose backfill failed waits.
	BackfillRetry = 24 * time.Hour
	// ProbeRetry is how long an endpoint whose access is not known waits
	// before it is asked again.
	ProbeRetry = 7 * 24 * time.Hour
)

// BackfillCost is the credits one coin's year costs (1 per 100 points).
var BackfillCost = HistCredits(BackfillDays + 1)

// Endpoint is one endpoint the probe asks about.
type Endpoint struct {
	Name  string
	Label string
	Path  string
	Query url.Values
}

// A public token address the DEX probes ask about (wrapped ether on
// Ethereum): a probe needs an address, and any well known one will do.
const probeAddress = "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2"

// Probes are the endpoints whose Basic plan access is not stated.
var Probes = []Endpoint{
	{Name: "categories", Label: "Categories", Path: "/v1/cryptocurrency/categories", Query: url.Values{"start": {"1"}, "limit": {"1"}}},
	{Name: "fear_greed", Label: "Fear and greed", Path: "/v3/fear-and-greed/latest"},
	{Name: "price_performance", Label: "Price performance stats", Path: "/v2/cryptocurrency/price-performance-stats/latest",
		Query: url.Values{"id": {"1"}, "time_period": {"all_time"}}},
	{Name: "content", Label: "Content (news)", Path: "/v1/content/latest", Query: url.Values{"limit": {"1"}}},
	{Name: "dex_holders", Label: "DEX holders", Path: "/v1/dex/holders/count", Query: url.Values{"platform": {"ethereum"}, "address": {probeAddress}}},
	{Name: "dex_security", Label: "DEX security", Path: "/v1/dex/security/detail", Query: url.Values{"platform": {"ethereum"}, "address": {probeAddress}}},
}

// HistoryEndpoint is the row the backfill keeps of whether daily history
// answers on this key (the documentation says it does on Basic, one year).
const HistoryEndpoint = "quotes_historical"

// Access is one row of cmc_endpoint_access.
type Access struct {
	Endpoint   string    `json:"endpoint"`
	Label      string    `json:"label"`
	Path       string    `json:"path"`
	Allowed    *bool     `json:"allowed"`
	HTTPStatus *int      `json:"http_status"`
	ErrorCode  *int      `json:"error_code"`
	Detail     string    `json:"detail,omitempty"`
	Credits    int       `json:"credits"`
	ProbedAt   time.Time `json:"probed_at"`
}

// Verdict reads a probe call's outcome: allowed (true), refused as not on
// the plan (false), or not known (nil), with the HTTP status and error code
// and a line for Settings. ok false means nothing was asked (no key, the
// guard refused) and nothing is recorded.
func Verdict(err error) (allowed *bool, status, code int, detail string, ok bool) {
	yes, no := true, false
	if err == nil {
		return &yes, http.StatusOK, 0, "answered: on this plan", true
	}
	if errors.Is(err, ErrOff) || isBudget(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, 0, 0, "", false
	}
	var ae *APIError
	if errors.As(err, &ae) {
		if ae.Status == http.StatusForbidden || ae.Code == 1006 {
			return &no, ae.Status, ae.Code, "refused: not on this plan (a refused call costs nothing)", true
		}
		return nil, ae.Status, ae.Code, "not known yet: " + ae.Error(), true
	}
	return nil, 0, 0, "not known yet: " + err.Error(), true
}

// ProbeOne asks one endpoint once (Optional, 1 credit when it answers).
func (c *Client) ProbeOne(ctx context.Context, e Endpoint) error {
	return c.get(WithJob(ctx, JobProbe), Optional, 1, e.Path, e.Query, nil)
}

// Probe asks every endpoint with no verdict yet (and one not known for
// ProbeRetry) and records what it learned. Returns how many it asked.
func Probe(ctx context.Context, pool *pgxpool.Pool, c *Client) (int, error) {
	if !c.On() || pool == nil {
		return 0, nil
	}
	asked := 0
	for _, e := range Probes {
		var allowed *bool
		var at time.Time
		err := pool.QueryRow(ctx, `select allowed, probed_at from cmc_endpoint_access where endpoint = $1`, e.Name).Scan(&allowed, &at)
		if err == nil && (allowed != nil || time.Since(at) < ProbeRetry) {
			continue
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return asked, err
		}
		perr := c.ProbeOne(ctx, e)
		ok, status, code, detail, record := Verdict(perr)
		if !record {
			if isBudget(perr) {
				return asked, nil
			}
			continue
		}
		asked++
		credits := 0
		if ok != nil && *ok {
			credits = 1
		}
		if err := recordAccess(ctx, pool, e.Name, e.Path, ok, status, code, detail, credits); err != nil {
			return asked, err
		}
	}
	return asked, nil
}

func recordAccess(ctx context.Context, pool *pgxpool.Pool, name, path string, allowed *bool, status, code int, detail string, credits int) error {
	_, err := pool.Exec(ctx, `insert into cmc_endpoint_access (endpoint, path, allowed, http_status, error_code, detail, credits, probed_at)
		values ($1, $2, $3, nullif($4, 0), nullif($5, 0), nullif($6, ''), $7, now())
		on conflict (endpoint) do update set path = excluded.path, allowed = excluded.allowed, http_status = excluded.http_status,
			error_code = excluded.error_code, detail = excluded.detail, credits = cmc_endpoint_access.credits + excluded.credits, probed_at = now()`,
		name, path, allowed, status, code, detail, credits)
	return err
}

// Allowed says the probe found the endpoint on this plan.
func Allowed(ctx context.Context, pool *pgxpool.Pool, endpoint string) bool {
	var ok *bool
	if pool.QueryRow(ctx, `select allowed from cmc_endpoint_access where endpoint = $1`, endpoint).Scan(&ok) != nil {
		return false
	}
	return ok != nil && *ok
}

// ReadAccess lists every verdict, in the probe's order, for Settings.
func ReadAccess(ctx context.Context, pool *pgxpool.Pool) ([]Access, error) {
	rows, err := pool.Query(ctx, `select endpoint, path, allowed, http_status, error_code, coalesce(detail, ''), credits, probed_at
		from cmc_endpoint_access`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	got := map[string]Access{}
	for rows.Next() {
		var a Access
		if err := rows.Scan(&a.Endpoint, &a.Path, &a.Allowed, &a.HTTPStatus, &a.ErrorCode, &a.Detail, &a.Credits, &a.ProbedAt); err != nil {
			return nil, err
		}
		got[a.Endpoint] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []Access
	for _, e := range Probes {
		if a, ok := got[e.Name]; ok {
			a.Label = e.Label
			out = append(out, a)
			delete(got, e.Name)
		}
	}
	if a, ok := got[HistoryEndpoint]; ok {
		a.Label = "Daily history"
		out = append(out, a)
	}
	return out, nil
}

// JobCredits is one job's credits this month.
type JobCredits struct {
	Job     string `json:"job"`
	Credits int    `json:"credits"`
	Calls   int    `json:"calls"`
	Today   int    `json:"today"`
}

// RecordSpend adds one answered call's credits to its job's UTC day.
func RecordSpend(ctx context.Context, pool *pgxpool.Pool, job string, credits int) {
	if pool == nil || strings.TrimSpace(job) == "" {
		return
	}
	_, _ = pool.Exec(ctx, `insert into cmc_credit_jobs (day, job, credits, calls) values ((now() at time zone 'utc')::date, $1, $2, 1)
		on conflict (day, job) do update set credits = cmc_credit_jobs.credits + excluded.credits, calls = cmc_credit_jobs.calls + 1, updated_at = now()`,
		job, max(credits, 0))
}

// ReadJobs is this month's credits by job, the largest first.
func ReadJobs(ctx context.Context, pool *pgxpool.Pool) ([]JobCredits, error) {
	rows, err := pool.Query(ctx, `select job, sum(credits)::int, sum(calls)::int,
			coalesce(sum(credits) filter (where day = (now() at time zone 'utc')::date), 0)::int
		from cmc_credit_jobs where day >= date_trunc('month', now() at time zone 'utc')::date
		group by job order by 2 desc, 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobCredits
	for rows.Next() {
		var j JobCredits
		if err := rows.Scan(&j.Job, &j.Credits, &j.Calls, &j.Today); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// jobToday is what a job spent today.
func jobToday(ctx context.Context, pool *pgxpool.Pool, job string) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `select coalesce((select credits from cmc_credit_jobs where job = $1 and day = (now() at time zone 'utc')::date), 0)`, job).Scan(&n)
	return n, err
}

// --- cadence ---

// DailySlot is the most recent 00:30 UTC at or before now.
func DailySlot(now time.Time) time.Time {
	now = now.UTC()
	slot := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Add(DailyAt)
	if now.Before(slot) {
		slot = slot.AddDate(0, 0, -1)
	}
	return slot
}

// DailyDue says the daily snapshot is due: the last one was taken before
// the most recent 00:30 UTC, or never.
func DailyDue(now time.Time, last *time.Time) bool {
	return last == nil || last.Before(DailySlot(now))
}

// --- storing ---

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// StoreInfo upserts profiles.
func StoreInfo(ctx context.Context, pool *pgxpool.Pool, infos map[int]AssetInfo) (int, error) {
	b := &pgx.Batch{}
	for _, a := range infos {
		if a.ID <= 0 {
			continue
		}
		b.Queue(`insert into cmc_asset_info (cmc_id, slug, name, symbol, description, tags, category, urls, contracts, date_added, date_launched,
				notice, self_reported_circulating_supply, self_reported_market_cap, self_reported_tags, infinite_supply, fetched_at)
			values ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), nullif($5, ''), $6::jsonb, nullif($7, ''), $8::jsonb, $9::jsonb, $10, $11,
				nullif($12, ''), $13, $14, $15::jsonb, $16, now())
			on conflict (cmc_id) do update set slug = excluded.slug, name = excluded.name, symbol = excluded.symbol, description = excluded.description,
				tags = excluded.tags, category = excluded.category, urls = excluded.urls, contracts = excluded.contracts, date_added = excluded.date_added,
				date_launched = excluded.date_launched, notice = excluded.notice,
				self_reported_circulating_supply = excluded.self_reported_circulating_supply,
				self_reported_market_cap = excluded.self_reported_market_cap, self_reported_tags = excluded.self_reported_tags,
				infinite_supply = excluded.infinite_supply, fetched_at = now()`,
			a.ID, a.Slug, a.Name, a.Symbol, a.Description, jsonOf(a.Tags), a.Category, jsonOf(a.URLs), jsonOf(a.Contracts), a.DateAdded, a.DateLaunched,
			a.Notice, a.SelfReportedCirculatingSupply, a.SelfReportedMarketCap, jsonOf(a.SelfReportedTags), a.InfiniteSupply)
	}
	n := b.Len()
	if n == 0 {
		return 0, nil
	}
	return n, pool.SendBatch(ctx, b).Close()
}

// StoreQuotes keeps the day's latest quotes; a day already held from the
// history is replaced by the fuller latest quote.
func StoreQuotes(ctx context.Context, pool *pgxpool.Pool, day time.Time, qs map[int]QuoteDetail) (int, error) {
	b := &pgx.Batch{}
	d := day.UTC().Format("2006-01-02")
	for _, q := range qs {
		b.Queue(`insert into cmc_quote_daily (cmc_id, day, source, price, market_cap, circulating_supply, total_supply, max_supply, supply_note,
				unlocked_circulating_supply, unlocked_market_cap, fully_diluted_market_cap, market_cap_dominance,
				percent_change_1h, percent_change_24h, percent_change_7d, percent_change_30d, percent_change_60d, percent_change_90d,
				volume_24h, volume_7d, volume_30d, cex_volume_24h, dex_volume_24h, tvl_ratio, num_market_pairs, cmc_rank, quoted_at, fetched_at)
			values ($1, $2::date, 'latest', $3, $4, $5, $6, $7, nullif($8, ''), $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23,
				$24, $25, $26, $27, now())
			on conflict (cmc_id, day) do update set source = 'latest', price = excluded.price, market_cap = excluded.market_cap,
				circulating_supply = excluded.circulating_supply, total_supply = excluded.total_supply, max_supply = excluded.max_supply,
				supply_note = excluded.supply_note, unlocked_circulating_supply = excluded.unlocked_circulating_supply,
				unlocked_market_cap = excluded.unlocked_market_cap, fully_diluted_market_cap = excluded.fully_diluted_market_cap,
				market_cap_dominance = excluded.market_cap_dominance, percent_change_1h = excluded.percent_change_1h,
				percent_change_24h = excluded.percent_change_24h, percent_change_7d = excluded.percent_change_7d,
				percent_change_30d = excluded.percent_change_30d, percent_change_60d = excluded.percent_change_60d,
				percent_change_90d = excluded.percent_change_90d, volume_24h = excluded.volume_24h, volume_7d = excluded.volume_7d,
				volume_30d = excluded.volume_30d, cex_volume_24h = excluded.cex_volume_24h, dex_volume_24h = excluded.dex_volume_24h,
				tvl_ratio = excluded.tvl_ratio, num_market_pairs = excluded.num_market_pairs, cmc_rank = excluded.cmc_rank,
				quoted_at = excluded.quoted_at, fetched_at = now()`,
			q.ID, d, q.Price, q.MarketCap, q.CirculatingSupply, q.TotalSupply, q.MaxSupply, q.SupplyNote,
			q.UnlockedCirculatingSupply, q.UnlockedMarketCap, q.FullyDilutedMarketCap, q.MarketCapDominance,
			q.PercentChange1h, q.PercentChange24h, q.PercentChange7d, q.PercentChange30d, q.PercentChange60d, q.PercentChange90d,
			q.Volume24h, q.Volume7d, q.Volume30d, q.CexVolume24h, q.DexVolume24h, q.TVLRatio, q.NumMarketPairs, q.CMCRank, q.QuotedAt)
	}
	n := b.Len()
	if n == 0 {
		return 0, nil
	}
	return n, pool.SendBatch(ctx, b).Close()
}

// StoreHistory keeps a coin's history days it does not hold yet; a day
// already held (a fuller latest quote) is left alone.
func StoreHistory(ctx context.Context, pool *pgxpool.Pool, id int, pts []HistPoint) (int, error) {
	b := &pgx.Batch{}
	for _, p := range pts {
		b.Queue(`insert into cmc_quote_daily (cmc_id, day, source, price, market_cap, circulating_supply, total_supply, supply_note, volume_24h,
				percent_change_1h, percent_change_24h, percent_change_7d, percent_change_30d, quoted_at, fetched_at)
			values ($1, $2::date, 'historical', $3, $4, $5, $6, nullif($7, ''), $8, $9, $10, $11, $12, $13, now())
			on conflict (cmc_id, day) do nothing`,
			id, p.Day.Format("2006-01-02"), p.Price, p.MarketCap, p.CirculatingSupply, p.TotalSupply, p.SupplyNote, p.Volume24h,
			p.PercentChange1h, p.PercentChange24h, p.PercentChange7d, p.PercentChange30d, p.At)
	}
	n := b.Len()
	if n == 0 {
		return 0, nil
	}
	return n, pool.SendBatch(ctx, b).Close()
}

// StoreRegime keeps the day's regime; a part not read (nil) leaves what the
// row already holds.
func StoreRegime(ctx context.Context, pool *pgxpool.Pool, day time.Time, g *Global, fg *FearGreed) error {
	if g == nil && fg == nil {
		return nil
	}
	if g == nil {
		g = &Global{}
	}
	var fv *int
	var fl *string
	var fat *time.Time
	if fg != nil {
		fv, fl, fat = &fg.Value, &fg.Label, fg.At
	}
	_, err := pool.Exec(ctx, `insert into cmc_regime_daily (day, fear_greed, fear_greed_label, fear_greed_at, btc_dominance, eth_dominance, total_market_cap,
			stablecoin_market_cap, defi_market_cap, derivatives_volume_24h, fetched_at)
		values ($1::date, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, now())
		on conflict (day) do update set fear_greed = coalesce(excluded.fear_greed, cmc_regime_daily.fear_greed),
			fear_greed_label = coalesce(excluded.fear_greed_label, cmc_regime_daily.fear_greed_label),
			fear_greed_at = coalesce(excluded.fear_greed_at, cmc_regime_daily.fear_greed_at),
			btc_dominance = coalesce(excluded.btc_dominance, cmc_regime_daily.btc_dominance),
			eth_dominance = coalesce(excluded.eth_dominance, cmc_regime_daily.eth_dominance),
			total_market_cap = coalesce(excluded.total_market_cap, cmc_regime_daily.total_market_cap),
			stablecoin_market_cap = coalesce(excluded.stablecoin_market_cap, cmc_regime_daily.stablecoin_market_cap),
			defi_market_cap = coalesce(excluded.defi_market_cap, cmc_regime_daily.defi_market_cap),
			derivatives_volume_24h = coalesce(excluded.derivatives_volume_24h, cmc_regime_daily.derivatives_volume_24h),
			fetched_at = now()`,
		day.UTC().Format("2006-01-02"), fv, fl, fat, g.BTCDominance, g.ETHDominance, g.TotalMarketCap, g.StablecoinMarketCap, g.DefiMarketCap,
		g.DerivativesVolume24h)
	return err
}

// StoreCategories keeps the day's categories snapshot.
func StoreCategories(ctx context.Context, pool *pgxpool.Pool, day time.Time, cats []Category) (int, error) {
	b := &pgx.Batch{}
	d := day.UTC().Format("2006-01-02")
	for _, c := range cats {
		b.Queue(`insert into cmc_category_daily (day, category_id, name, title, num_tokens, market_cap, market_cap_change, volume, volume_change,
				avg_price_change, fetched_at)
			values ($1::date, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10, now())
			on conflict (day, category_id) do update set name = excluded.name, title = excluded.title, num_tokens = excluded.num_tokens,
				market_cap = excluded.market_cap, market_cap_change = excluded.market_cap_change, volume = excluded.volume,
				volume_change = excluded.volume_change, avg_price_change = excluded.avg_price_change, fetched_at = now()`,
			d, c.ID, c.Name, c.Title, c.NumTokens, c.MarketCap, c.MarketCapChange, c.Volume, c.VolumeChange, c.AvgPriceChange)
	}
	n := b.Len()
	if n == 0 {
		return 0, nil
	}
	return n, pool.SendBatch(ctx, b).Close()
}

// --- the passes ---

// matchedIDs is every CoinMarketCap id a subject is matched to.
func matchedIDs(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, `select distinct cmc_id from subject_tokens where cmc_id is not null and cmc_id > 0 order by 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

// DailyResult is what one daily pass did.
type DailyResult struct {
	Quotes     int
	Regime     bool
	Categories int
}

// DailyPass takes the daily snapshot when it is due: the latest quote of
// every matched coin (Essential), then the day's regime and categories
// (Optional) when not held yet. Off with no key.
func DailyPass(ctx context.Context, pool *pgxpool.Pool, c *Client, now time.Time) (DailyResult, error) {
	var res DailyResult
	if !c.On() || pool == nil {
		return res, nil
	}
	slot := DailySlot(now)
	day := time.Date(slot.Year(), slot.Month(), slot.Day(), 0, 0, 0, 0, time.UTC)
	var last *time.Time
	if err := pool.QueryRow(ctx, `select max(fetched_at) from cmc_quote_daily where source = 'latest'`).Scan(&last); err != nil {
		return res, err
	}
	var first error
	if DailyDue(now, last) {
		ids, err := matchedIDs(ctx, pool)
		if err != nil {
			return res, err
		}
		if len(ids) > 0 {
			qs, qerr := c.QuotesDetail(WithJob(ctx, JobDaily), Essential, ids)
			n, err := StoreQuotes(ctx, pool, day, qs)
			if err != nil {
				return res, err
			}
			res.Quotes = n
			first = qerr
		}
	}
	var held int
	if err := pool.QueryRow(ctx, `select count(*) from cmc_regime_daily where day = $1::date and btc_dominance is not null`, day.Format("2006-01-02")).Scan(&held); err != nil {
		return res, err
	}
	if held == 0 {
		rctx := WithJob(ctx, JobRegime)
		g, gerr := c.GlobalLatest(rctx, Optional)
		var fg *FearGreed
		if Allowed(ctx, pool, "fear_greed") {
			var ferr error
			if fg, ferr = c.FearGreedLatest(rctx, Optional); ferr != nil && first == nil {
				first = ferr
			}
		}
		if err := StoreRegime(ctx, pool, day, g, fg); err != nil {
			return res, err
		}
		res.Regime = g != nil || fg != nil
		if gerr != nil && first == nil {
			first = gerr
		}
	}
	if Allowed(ctx, pool, "categories") {
		var have int
		if err := pool.QueryRow(ctx, `select count(*) from cmc_category_daily where day = $1::date`, day.Format("2006-01-02")).Scan(&have); err != nil {
			return res, err
		}
		if have == 0 {
			cats, cerr := c.Categories(WithJob(ctx, JobCategories), Optional, CategoryLimit)
			n, err := StoreCategories(ctx, pool, day, cats)
			if err != nil {
				return res, err
			}
			res.Categories = n
			if cerr != nil && first == nil {
				first = cerr
			}
		}
	}
	return res, first
}

// InfoPass refreshes the profiles of matched coins with none or one older
// than InfoEvery. Returns how many it stored.
func InfoPass(ctx context.Context, pool *pgxpool.Pool, c *Client) (int, error) {
	if !c.On() || pool == nil {
		return 0, nil
	}
	rows, err := pool.Query(ctx, `select distinct t.cmc_id from subject_tokens t left join cmc_asset_info i on i.cmc_id = t.cmc_id
		where t.cmc_id is not null and t.cmc_id > 0 and (i.cmc_id is null or i.fetched_at < now() - make_interval(secs => $1))
		order by 1 limit $2`, InfoEvery.Seconds(), InfoPerPass)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	infos, ierr := c.Info(WithJob(ctx, JobInfo), Optional, ids)
	n, err := StoreInfo(ctx, pool, infos)
	if err != nil {
		return n, err
	}
	return n, ierr
}

// BackfillDue lists held and watchlist coins whose year of history is not
// in yet, the ones never tried first.
func BackfillDue(ctx context.Context, pool *pgxpool.Pool, limit int) ([]int, error) {
	rows, err := pool.Query(ctx, `select t.cmc_id from subjects s join subject_tokens t on t.subject_id = s.id
		left join cmc_backfill b on b.cmc_id = t.cmc_id
		where t.cmc_id is not null and t.cmc_id > 0
		  and (s.status in ('position', 'watchlist') or exists (select 1 from watchlist_items w where w.subject_id = s.id))
		  and b.done_at is null and (b.cmc_id is null or b.tried_at < now() - make_interval(secs => $1))
		group by t.cmc_id order by min(b.tried_at) nulls first, t.cmc_id limit $2`, BackfillRetry.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

// BackfillPass asks one year of daily quotes for due coins until the day's
// BackfillPerDay credits would be passed. A refusal as not on the plan
// stops the backfill for good (recorded beside the probes). Returns the
// coins it completed.
func BackfillPass(ctx context.Context, pool *pgxpool.Pool, c *Client, now time.Time) (int, error) {
	if !c.On() || pool == nil {
		return 0, nil
	}
	var refused *bool
	if pool.QueryRow(ctx, `select allowed from cmc_endpoint_access where endpoint = $1`, HistoryEndpoint).Scan(&refused) == nil &&
		refused != nil && !*refused {
		return 0, nil
	}
	spent, err := jobToday(ctx, pool, JobBackfill)
	if err != nil {
		return 0, err
	}
	left := BackfillPerDay - spent
	if left < BackfillCost {
		return 0, nil
	}
	due, err := BackfillDue(ctx, pool, left/BackfillCost)
	if err != nil {
		return 0, err
	}
	end := now.UTC()
	start := end.AddDate(0, 0, -BackfillDays)
	done := 0
	bctx := WithJob(ctx, JobBackfill)
	for _, id := range due {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		// the day's count, or this pass's own when the count lags (a
		// client with no spend recorder)
		today, err := jobToday(ctx, pool, JobBackfill)
		if err != nil {
			return done, err
		}
		spent = max(today, spent)
		if BackfillPerDay-spent < BackfillCost {
			break
		}
		spent += BackfillCost
		pts, herr := c.QuotesHistorical(bctx, Optional, id, start, end)
		if herr != nil {
			if isBudget(herr) || errors.Is(herr, ErrOff) {
				return done, nil
			}
			allowed, status, code, detail, record := Verdict(herr)
			if record && allowed != nil && !*allowed {
				_ = recordAccess(ctx, pool, HistoryEndpoint, "/v3/cryptocurrency/quotes/historical", allowed, status, code, detail, 0)
				return done, nil
			}
			if _, err := pool.Exec(ctx, `insert into cmc_backfill (cmc_id, note, tried_at) values ($1, $2, now())
				on conflict (cmc_id) do update set note = excluded.note, tried_at = now()`, id, cut(herr.Error(), 200)); err != nil {
				return done, err
			}
			continue
		}
		n, err := StoreHistory(ctx, pool, id, pts)
		if err != nil {
			return done, err
		}
		yes := true
		_ = recordAccess(ctx, pool, HistoryEndpoint, "/v3/cryptocurrency/quotes/historical", &yes, http.StatusOK, 0, "answered: daily history on this plan", 0)
		note := fmt.Sprintf("%d days stored of %d asked", n, BackfillDays)
		if _, err := pool.Exec(ctx, `insert into cmc_backfill (cmc_id, rows, credits, note, done_at, tried_at) values ($1, $2, $3, $4, now(), now())
			on conflict (cmc_id) do update set rows = excluded.rows, credits = cmc_backfill.credits + excluded.credits, note = excluded.note,
				done_at = now(), tried_at = now()`, id, n, BackfillCost, note); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// ContextPass is the resolver loop's part: the probe, the weekly profiles
// and the day's share of the backfill. Errors are logged, never fatal.
func ContextPass(ctx context.Context, pool *pgxpool.Pool, c *Client) {
	if !c.On() || pool == nil {
		return
	}
	if _, err := Probe(ctx, pool, c); err != nil {
		log.Printf("cmc: probe: %v", err)
	}
	if n, err := InfoPass(ctx, pool, c); err != nil {
		log.Printf("cmc: profiles: %v", err)
	} else if n > 0 {
		log.Printf("cmc: stored %d profile(s)", n)
	}
	if n, err := BackfillPass(ctx, pool, c, time.Now()); err != nil {
		log.Printf("cmc: backfill: %v", err)
	} else if n > 0 {
		log.Printf("cmc: backfilled a year of history for %d coin(s)", n)
	}
}
