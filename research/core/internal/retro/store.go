// Package retro grades every report against what happened next: it samples
// a daily market snapshot for every researched subject, re-fetches every
// cited source, and once a horizon has passed writes an outcome row with
// return, excess return over the chain benchmark, drawdown, liquidity and
// volume change, source survival and a Brier contribution. Metrics over the
// outcomes feed the eval loop.
package retro

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// ActiveStatuses are the subject statuses at researched or beyond.
var ActiveStatuses = []string{"researched", "watchlist", "promoted", "position", "exited"}

// Horizons are the outcome horizons in days.
var Horizons = []int{7, 30, 90}

// DefaultBandPct is the excess-return band outside which a direction call
// counts as right, used when the report did not set one.
const DefaultBandPct = 15.0

// Subject is the part of a subjects row the retro reads.
type Subject struct {
	ID         string
	Kind       string
	Chain      string
	Identifier string
	Name       string
	Status     string
	// From the mint resolver (subject_tokens), so a protocol or a project
	// can be priced: its CoinGecko id, and its Solana mint when resolved at
	// or above the trading floor.
	CoinGeckoID string
	Mint        string
}

// tokenCols reads the resolver's columns for a subject aliased s.
const tokenCols = `coalesce((select t.coingecko_id from subject_tokens t where t.subject_id = s.id), ''),
	coalesce((select t.solana_mint from subject_tokens t where t.subject_id = s.id and t.confidence >= 0.8), '')`

// MarketSnapshot is one subject's market row for one UTC day. Pointer fields
// are nil where the source had nothing (liquidity for a coin).
type MarketSnapshot struct {
	SubjectID    string
	Day          time.Time
	PriceUSD     *float64
	LiquidityUSD *float64
	FDVUSD       *float64
	Volume24hUSD *float64
	Source       string
	PoolAddress  string
}

// Source is one cited evidence URL with the hash stored when it was read.
type Source struct {
	EvidenceID   int64
	URL          string
	BaselineHash string
}

// SourceCheck is the result of one re-fetch of a cited URL.
type SourceCheck struct {
	EvidenceID int64
	CheckedAt  time.Time
	Status     string // alive, changed, gone
	Hash       string
	HTTPStatus int
}

// SourceCounts is the latest status per evidence row of one report.
type SourceCounts struct {
	Alive, Changed, Gone int
}

// Report is the part of a report the grader reads, with its subject.
type Report struct {
	ID         string
	SubjectID  string
	CreatedAt  time.Time
	Direction  string // undervalued, overvalued, neutral or ""
	Horizon    int
	Confidence float64
	Benchmark  string // the report's own benchmark field, "" when unset
	BandPct    float64
	Risks      []string
	Score      *float64
	CostUSD    float64
	Subject    Subject
	// The final review's bear, base and bull cases (runs.report scenarios):
	// the probability the report itself gave its call, DirectionProb.
	Scenarios []Scenario
}

// Scenario is one of a report's cases: its name, probability and implied
// change in percent (nil when the report gave none).
type Scenario struct {
	Name             string   `json:"name"`
	Probability      float64  `json:"probability"`
	ImpliedChangePct *float64 `json:"implied_change_pct"`
}

// Outcome is one graded horizon of one report.
type Outcome struct {
	ReportID           string
	HorizonDays        int
	Benchmark          string
	PriceStart         *float64
	PriceEnd           *float64
	ReturnPct          *float64
	BenchmarkReturnPct *float64
	ExcessReturnPct    *float64
	MaxDrawdownPct     *float64
	LiquidityChangePct *float64
	VolumeChangePct    *float64
	Sources            SourceCounts
	RisksMaterialised  *int // the risk grader's count (risks.go); nil when nothing could be judged
	RiskGrades         []RiskGrade
	RisksTotal         int
	DirectionCorrect   *bool
	// Brier is the confidence Brier: the report's confidence (a thesis
	// confidence, not a probability of the call) against the verdict. Kept
	// for continuity; BrierDirection is the honest one.
	Brier *float64
	// DirectionProb is the probability the report's own scenarios put on
	// its call coming right, and BrierDirection that probability against the
	// verdict. Nil when the report had no scenarios.
	DirectionProb  *float64
	BrierDirection *float64
	// NeutralBandPct is the band a neutral call was judged inside, tied to
	// the asset's volatility (NeutralBand); nil for a directional call.
	// VolatilityPct is the horizon's excess-return volatility it came from.
	NeutralBandPct *float64
	VolatilityPct  *float64
	CostUSD        float64
	PriceDays      int
	GradedAt       time.Time
}

// Graded is one outcome joined with its report's score, the Metrics input.
type Graded struct {
	ReportID         string
	HorizonDays      int
	Score            *float64
	ExcessReturnPct  *float64
	Brier            *float64
	DirectionCorrect *bool
	CostUSD          float64
	Direction        string
	BrierDirection   *float64
}

// Store is what the retro needs from the database. PGStore implements it on
// a pool; tests use an in-memory fake.
type Store interface {
	ActiveSubjects(ctx context.Context) ([]Subject, error)
	SnapshottedOn(ctx context.Context, day time.Time) (map[string]bool, error)
	InsertSnapshot(ctx context.Context, s MarketSnapshot) error
	Snapshots(ctx context.Context, subjectID string, from, to time.Time) ([]MarketSnapshot, error)
	SourcesDue(ctx context.Context, since time.Time, limit int) ([]Source, error)
	RecordSourceCheck(ctx context.Context, c SourceCheck) error
	SourceCounts(ctx context.Context, reportID string) (SourceCounts, error)
	ReportsDue(ctx context.Context, now time.Time, horizon int, limit int) ([]Report, error)
	InsertOutcome(ctx context.Context, o Outcome) error
	Outcomes(ctx context.Context, horizon int) ([]Graded, error)
	// StoredPrices is the subject's daily close from what Mandate
	// already keeps (price_history, CoinMarketCap's daily quotes, the theme
	// member archive), so a horizon grades when the price services have
	// nothing (a stock, an expired pool). StoredBenchmark is the same for a
	// benchmark by symbol (BTC, ETH, SOL, BNB, or a stock index like SPY).
	StoredPrices(ctx context.Context, s Subject, from, to time.Time) (Series, error)
	StoredBenchmark(ctx context.Context, symbol string, from, to time.Time) (Series, error)
}

// PGStore is the Store on a pgx pool.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) ActiveSubjects(ctx context.Context) ([]Subject, error) {
	rows, err := s.pool.Query(ctx, `select s.id::text, s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.name, ''), s.status, `+tokenCols+`
		from subjects s where s.status = any($1) order by s.created_at`, ActiveStatuses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subject
	for rows.Next() {
		var su Subject
		if err := rows.Scan(&su.ID, &su.Kind, &su.Chain, &su.Identifier, &su.Name, &su.Status, &su.CoinGeckoID, &su.Mint); err != nil {
			return nil, err
		}
		out = append(out, su)
	}
	return out, rows.Err()
}

func (s *PGStore) SnapshottedOn(ctx context.Context, day time.Time) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `select subject_id::text from market_snapshots where day = $1`, dayOf(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *PGStore) InsertSnapshot(ctx context.Context, m MarketSnapshot) error {
	_, err := s.pool.Exec(ctx, `insert into market_snapshots (subject_id, day, price_usd, liquidity_usd, fdv_usd, volume_24h_usd, source, pool_address)
		values ($1, $2, $3, $4, $5, $6, $7, nullif($8, '')) on conflict (subject_id, day) do nothing`,
		m.SubjectID, dayOf(m.Day), m.PriceUSD, m.LiquidityUSD, m.FDVUSD, m.Volume24hUSD, m.Source, m.PoolAddress)
	return err
}

func (s *PGStore) Snapshots(ctx context.Context, subjectID string, from, to time.Time) ([]MarketSnapshot, error) {
	rows, err := s.pool.Query(ctx, `select subject_id::text, day, price_usd, liquidity_usd, fdv_usd, volume_24h_usd, source, coalesce(pool_address, '')
		from market_snapshots where subject_id = $1 and day between $2 and $3 order by day`, subjectID, dayOf(from), dayOf(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MarketSnapshot
	for rows.Next() {
		var m MarketSnapshot
		if err := rows.Scan(&m.SubjectID, &m.Day, &m.PriceUSD, &m.LiquidityUSD, &m.FDVUSD, &m.Volume24hUSD, &m.Source, &m.PoolAddress); err != nil {
			return nil, err
		}
		m.Day = dayOf(m.Day)
		out = append(out, m)
	}
	return out, rows.Err()
}

// SourcesDue lists cited URLs with no check at or after since. The baseline
// hash is the one stored at research time, else the first check's hash.
func (s *PGStore) SourcesDue(ctx context.Context, since time.Time, limit int) ([]Source, error) {
	rows, err := s.pool.Query(ctx, `select e.id, e.source_url,
			coalesce(e.snapshot_hash, e.content_hash, (select c.hash from source_checks c where c.evidence_id = e.id order by c.checked_at limit 1), '')
		from evidence e
		where e.source_url like 'http%'
		  and not exists (select 1 from source_checks c where c.evidence_id = e.id and c.checked_at >= $1)
		order by e.id limit $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.EvidenceID, &src.URL, &src.BaselineHash); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

func (s *PGStore) RecordSourceCheck(ctx context.Context, c SourceCheck) error {
	_, err := s.pool.Exec(ctx, `insert into source_checks (evidence_id, checked_at, status, hash, http_status) values ($1, $2, $3, nullif($4, ''), $5)`,
		c.EvidenceID, c.CheckedAt, c.Status, c.Hash, c.HTTPStatus)
	return err
}

func (s *PGStore) SourceCounts(ctx context.Context, reportID string) (SourceCounts, error) {
	var c SourceCounts
	err := s.pool.QueryRow(ctx, `with ev as (
			select e.id from evidence e, reports r
			where r.id = $1 and (e.run_id = r.run_id or (r.bundle_id is not null and e.run_id in (select id from runs where bundle_id = r.bundle_id)))
		), latest as (
			select distinct on (c.evidence_id) c.evidence_id, c.status from source_checks c join ev on ev.id = c.evidence_id
			order by c.evidence_id, c.checked_at desc
		)
		select coalesce(sum((status = 'alive')::int), 0), coalesce(sum((status = 'changed')::int), 0), coalesce(sum((status = 'gone')::int), 0) from latest`,
		reportID).Scan(&c.Alive, &c.Changed, &c.Gone)
	return c, err
}

func (s *PGStore) ReportsDue(ctx context.Context, now time.Time, horizon int, limit int) ([]Report, error) {
	rows, err := s.pool.Query(ctx, `select r.id::text, r.subject_id::text, r.created_at, coalesce(r.direction, ''), coalesce(r.horizon_days, 0),
			coalesce(r.confidence::float8, 0), coalesce(run.report->>'benchmark', ''), coalesce((run.report->>'outperformance_band_pct')::float8, $3),
			coalesce(r.risks, '[]'::jsonb), r.score_total::float8, coalesce(b.cost_usd::float8, run.cost_usd::float8, 0),
			s.kind, coalesce(s.chain, ''), coalesce(s.identifier, ''), coalesce(s.name, ''), s.status, `+tokenCols+`,
			case when jsonb_typeof(run.report->'scenarios') = 'array' then run.report->'scenarios' else '[]'::jsonb end
		from reports r
		join subjects s on s.id = r.subject_id
		join runs run on run.id = r.run_id
		left join run_bundles b on b.id = r.bundle_id
		where r.created_at + make_interval(days => $2) <= $1
		  and not exists (select 1 from retro_outcomes o where o.report_id = r.id and o.horizon_days = $2)
		order by r.created_at limit $4`, now, horizon, DefaultBandPct, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Report
	for rows.Next() {
		var r Report
		var risks, scen []byte
		if err := rows.Scan(&r.ID, &r.SubjectID, &r.CreatedAt, &r.Direction, &r.Horizon, &r.Confidence, &r.Benchmark, &r.BandPct,
			&risks, &r.Score, &r.CostUSD, &r.Subject.Kind, &r.Subject.Chain, &r.Subject.Identifier, &r.Subject.Name, &r.Subject.Status,
			&r.Subject.CoinGeckoID, &r.Subject.Mint, &scen); err != nil {
			return nil, err
		}
		r.Subject.ID = r.SubjectID
		r.Risks = decodeRisks(risks)
		r.Scenarios = decodeScenarios(scen)
		out = append(out, r)
	}
	return out, rows.Err()
}

// decodeScenarios reads the report's scenario list; anything malformed is
// no scenarios.
func decodeScenarios(b []byte) []Scenario {
	var out []Scenario
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// decodeRisks accepts a list of strings or a list of objects; anything else
// counts as no risks.
func decodeRisks(b []byte) []string {
	var strs []string
	if err := json.Unmarshal(b, &strs); err == nil {
		return strs
	}
	var objs []map[string]any
	if err := json.Unmarshal(b, &objs); err == nil {
		out := make([]string, 0, len(objs))
		for _, o := range objs {
			if s, ok := o["risk"].(string); ok {
				out = append(out, s)
			} else if s, ok := o["text"].(string); ok {
				out = append(out, s)
			} else {
				enc, _ := json.Marshal(o)
				out = append(out, string(enc))
			}
		}
		return out
	}
	return nil
}

func (s *PGStore) InsertOutcome(ctx context.Context, o Outcome) error {
	_, err := s.pool.Exec(ctx, `insert into retro_outcomes (report_id, horizon_days, benchmark, price_start_usd, price_end_usd, return_pct,
			benchmark_return_pct, excess_return_pct, max_drawdown_pct, liquidity_change_pct, volume_change_pct,
			sources_alive, sources_changed, sources_gone, risks_materialised, risks_total, direction_correct, brier, cost_usd, price_days, graded_at, risk_grades,
			direction_prob, brier_direction, neutral_band_pct, volatility_pct)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26)
		on conflict (report_id, horizon_days) do nothing`,
		o.ReportID, o.HorizonDays, o.Benchmark, o.PriceStart, o.PriceEnd, o.ReturnPct, o.BenchmarkReturnPct, o.ExcessReturnPct,
		o.MaxDrawdownPct, o.LiquidityChangePct, o.VolumeChangePct, o.Sources.Alive, o.Sources.Changed, o.Sources.Gone,
		o.RisksMaterialised, o.RisksTotal, o.DirectionCorrect, o.Brier, o.CostUSD, o.PriceDays, o.GradedAt, riskGradesJSON(o.RiskGrades),
		o.DirectionProb, o.BrierDirection, o.NeutralBandPct, o.VolatilityPct)
	return err
}

func (s *PGStore) Outcomes(ctx context.Context, horizon int) ([]Graded, error) {
	rows, err := s.pool.Query(ctx, `select o.report_id::text, o.horizon_days, r.score_total::float8, o.excess_return_pct, o.brier, o.direction_correct, coalesce(o.cost_usd, 0),
			coalesce(r.direction, ''), o.brier_direction
		from retro_outcomes o join reports r on r.id = o.report_id where o.horizon_days = $1 order by o.graded_at`, horizon)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Graded
	for rows.Next() {
		var g Graded
		if err := rows.Scan(&g.ReportID, &g.HorizonDays, &g.Score, &g.ExcessReturnPct, &g.Brier, &g.DirectionCorrect, &g.CostUSD,
			&g.Direction, &g.BrierDirection); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// StoredPrices reads the subject's daily closes from Mandate's own
// tables, one value a UTC day, in this order of preference: price_history
// (the day's last price), CoinMarketCap's daily quote (subject_tokens.cmc_id)
// and the theme member archive (its CoinGecko id). Days with no row are left
// out; an empty series is not an error.
func (s *PGStore) StoredPrices(ctx context.Context, su Subject, from, to time.Time) (Series, error) {
	cg := su.CoinGeckoID
	switch {
	case cg == "" && su.Kind == "coin":
		cg = su.Identifier
	case su.Kind == "stock" && su.Identifier != "":
		cg = "us:" + strings.ToUpper(su.Identifier) // the theme archive keys a stock so
	}
	return s.series(ctx, `with ph as (
			select (ts at time zone 'utc')::date as day, (array_agg(price_usd order by ts desc))[1] as price, 1 as pri
			from price_history where subject_id = $1::uuid and ts >= $2::date and ts < $3::date + 1 and price_usd > 0 group by 1
		), cmc as (
			select q.day, q.price::float8, 2 from cmc_quote_daily q join subject_tokens t on t.cmc_id = q.cmc_id
			where t.subject_id = $1::uuid and q.day between $2::date and $3::date and q.price > 0
		), tmd as (
			select d.day, d.price_usd, 3 from theme_member_daily d
			where $4 <> '' and d.coingecko_id = $4 and d.day between $2::date and $3::date and d.price_usd > 0
		)
		select distinct on (day) day, price from (select * from ph union all select * from cmc union all select * from tmd) x
		order by day, pri`, su.ID, dayOf(from), dayOf(to), cg)
}

// StoredBenchmark reads a benchmark's daily closes: a crypto benchmark from
// the theme member archive (its CoinGecko id) or CoinMarketCap's daily
// quote, a stock index (SPY) from price_history of the stock subject with
// that ticker.
func (s *PGStore) StoredBenchmark(ctx context.Context, symbol string, from, to time.Time) (Series, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	cg, crypto := "", false
	if b := clients.BenchmarkBySymbol(sym, ""); b.Symbol == sym {
		cg, crypto = b.CoinGeckoID, true
	} else if sym != "" {
		cg = "us:" + sym // a stock index, as the theme archive keys it
	}
	return s.series(ctx, `with tmd as (
			select d.day, d.price_usd as price, 1 as pri from theme_member_daily d
			where $4 <> '' and d.coingecko_id = $4 and d.day between $2::date and $3::date and d.price_usd > 0
		), cmc as (
			select q.day, q.price::float8, 2 from cmc_quote_daily q
			where $5 and q.cmc_id = (select id from cmc_map where upper(symbol) = $1 order by rank nulls last limit 1)
			  and q.day between $2::date and $3::date and q.price > 0
		), stock as (
			select (p.ts at time zone 'utc')::date, (array_agg(p.price_usd order by p.ts desc))[1], 3
			from price_history p join subjects su on su.id = p.subject_id
			where not $5 and su.kind = 'stock' and upper(su.identifier) = $1 and p.ts >= $2::date and p.ts < $3::date + 1 and p.price_usd > 0
			group by 1
		)
		select distinct on (day) day, price from (select * from tmd union all select * from cmc union all select * from stock) x
		order by day, pri`, sym, dayOf(from), dayOf(to), cg, crypto)
}

func (s *PGStore) series(ctx context.Context, q string, args ...any) (Series, error) {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := Series{}
	for rows.Next() {
		var d time.Time
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			return nil, err
		}
		out.Set(d, v)
	}
	return out, rows.Err()
}

// ErrNoPrices is returned when neither snapshots nor history cover a horizon.
var ErrNoPrices = errors.New("retro: no prices for the horizon")

var _ Store = (*PGStore)(nil)

func dayOf(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func ptr(f float64) *float64 { return &f }

func riskGradesJSON(g []RiskGrade) []byte {
	if g == nil {
		return nil
	}
	b, _ := json.Marshal(g)
	return b
}
