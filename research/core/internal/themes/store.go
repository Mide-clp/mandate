package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// DB is a pool or a transaction.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// BTC is the benchmark's CoinGecko id.
const BTC = "bitcoin"

// LoadSeries reads the daily history of ids since a day (oldest first).
func LoadSeries(ctx context.Context, q DB, ids []string, since time.Time) (map[string]Series, error) {
	out := map[string]Series{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select coingecko_id, day, coalesce(price_usd, 0), coalesce(market_cap, 0), coalesce(volume_usd, 0)
		from theme_member_daily where coingecko_id = any($1) and day >= $2 and price_usd > 0 order by coingecko_id, day`, ids, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b Bar
		if err := rows.Scan(&id, &b.Day, &b.Price, &b.MarketCap, &b.Volume); err != nil {
			return nil, err
		}
		b.Day = Day(b.Day)
		out[id] = append(out[id], b)
	}
	return out, rows.Err()
}

// SaveBars upserts one coin's days.
func SaveBars(ctx context.Context, q DB, id string, bars []Bar) error {
	if len(bars) == 0 {
		return nil
	}
	days := make([]time.Time, 0, len(bars))
	p, m, v := make([]float64, 0, len(bars)), make([]float64, 0, len(bars)), make([]float64, 0, len(bars))
	for _, b := range bars {
		days = append(days, Day(b.Day))
		p, m, v = append(p, b.Price), append(m, b.MarketCap), append(v, b.Volume)
	}
	_, err := q.Exec(ctx, `insert into theme_member_daily (coingecko_id, day, price_usd, market_cap, volume_usd)
		select $1, d, p, nullif(m, 0), v from unnest($2::date[], $3::float8[], $4::float8[], $5::float8[]) as t(d, p, m, v)
		on conflict (coingecko_id, day) do update set price_usd = excluded.price_usd,
			market_cap = coalesce(excluded.market_cap, theme_member_daily.market_cap), volume_usd = excluded.volume_usd`,
		id, days, p, m, v)
	return err
}

// HistoryDays is how many days of history each id has.
func HistoryDays(ctx context.Context, q DB, ids []string) (map[string]int, error) {
	out := map[string]int{}
	rows, err := q.Query(ctx, `select coingecko_id, count(*)::int from theme_member_daily where coingecko_id = any($1) group by 1`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Theme is one themes row.
type Theme struct {
	ID          string          `json:"id"`
	SubjectID   string          `json:"subject_id"`
	Slug        string          `json:"slug"`
	Name        string          `json:"name"`
	Market      string          `json:"market"`
	Source      string          `json:"source"`
	Categories  []string        `json:"category_ids"`
	Terms       []string        `json:"search_terms"`
	Benchmark   string          `json:"benchmark"`
	Status      string          `json:"status"`
	Reason      *string         `json:"status_reason"`
	Detected    time.Time       `json:"first_detected_at"`
	Adopted     *time.Time      `json:"adopted_at"`
	StatusAt    time.Time       `json:"status_at"`
	Evidence    json.RawMessage `json:"evidence"`
	Draft       json.RawMessage `json:"draft"`
	Score       *float64        `json:"score"`
	CreatedBy   string          `json:"created_by"`
	adoptedByIs string
}

const themeCols = `t.id::text, t.subject_id::text, t.slug, t.name, t.market, t.source, t.category_ids, t.search_terms, t.benchmark, t.status,
	t.status_reason, t.first_detected_at, t.adopted_at, t.status_at, t.evidence, t.draft, t.score, t.created_by, coalesce(t.adopted_by, '')`

func scanTheme(r pgx.Row) (Theme, error) {
	var t Theme
	var draft []byte
	err := r.Scan(&t.ID, &t.SubjectID, &t.Slug, &t.Name, &t.Market, &t.Source, &t.Categories, &t.Terms, &t.Benchmark, &t.Status,
		&t.Reason, &t.Detected, &t.Adopted, &t.StatusAt, &t.Evidence, &draft, &t.Score, &t.CreatedBy, &t.adoptedByIs)
	if len(draft) > 0 {
		t.Draft = draft
	}
	return t, err
}

// ErrNotFound is a theme id or slug that does not exist.
var ErrNotFound = errors.New("no such theme")

// Get reads one theme by id or slug.
func Get(ctx context.Context, q DB, idOrSlug string) (Theme, error) {
	t, err := scanTheme(q.QueryRow(ctx, `select `+themeCols+` from themes t where t.id::text = $1 or t.slug = $1`, idOrSlug))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// List reads every theme, proposals first.
func List(ctx context.Context, q DB) ([]Theme, error) {
	rows, err := q.Query(ctx, `select `+themeCols+` from themes t order by case t.status when 'proposed' then 0 when 'active' then 1
		when 'weakening' then 2 when 'candidate' then 3 when 'invalidated' then 4 when 'expired' then 5 else 6 end, t.status_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Theme
	for rows.Next() {
		t, err := scanTheme(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify makes a slug from a name.
func Slugify(s string) string {
	s = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		s = "theme"
	}
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	return s
}

// NewTheme is what Create needs.
type NewTheme struct {
	Slug, Name, Source, Status, CreatedBy string
	// Market is crypto (the default) or stocks; Benchmark BTC or SPY follows it.
	Market     string
	Categories []string
	Terms      []string
	Evidence   map[string]any
	Score      float64
}

// Create inserts a theme and its subject (kind theme) in tx; a taken slug
// gets a date suffix.
func Create(ctx context.Context, tx DB, n NewTheme) (Theme, error) {
	if n.Status == "" {
		n.Status = "candidate"
	}
	if n.CreatedBy == "" {
		n.CreatedBy = "detector"
	}
	if n.Market == "" {
		n.Market = "crypto"
	}
	slug := n.Slug
	var taken bool
	_ = tx.QueryRow(ctx, `select exists (select 1 from themes where slug = $1)`, slug).Scan(&taken)
	if taken {
		slug = fmt.Sprintf("%s-%s", slug, time.Now().UTC().Format("2006-01-02"))
		_ = tx.QueryRow(ctx, `select exists (select 1 from themes where slug = $1)`, slug).Scan(&taken)
		if taken {
			slug = fmt.Sprintf("%s-%d", slug, time.Now().UnixNano()%100000)
		}
	}
	var sid string
	if err := tx.QueryRow(ctx, `insert into subjects (kind, identifier, name, status) values ('theme', $1, $2, 'theme')
		on conflict (kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, '')) do update set updated_at = now()
		returning id::text`, slug, n.Name).Scan(&sid); err != nil {
		return Theme{}, err
	}
	ev, _ := json.Marshal(nonNilMap(n.Evidence))
	var adopted any
	var by any
	if n.Status == "active" {
		adopted, by = time.Now().UTC(), "you"
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into themes (subject_id, slug, name, source, category_ids, search_terms, status, evidence, score, created_by, adopted_at, adopted_by,
		market, benchmark)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) returning id::text`,
		sid, slug, n.Name, n.Source, nonNil(n.Categories), nonNil(n.Terms), n.Status, ev, n.Score, n.CreatedBy, adopted, by,
		n.Market, BenchLabel(n.Market)).Scan(&id); err != nil {
		return Theme{}, err
	}
	return Get(ctx, tx, id)
}

func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

func nonNilMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// AddEvent appends a theme_event.
func AddEvent(ctx context.Context, q DB, themeID, kind string, detail map[string]any) error {
	b, _ := json.Marshal(nonNilMap(detail))
	_, err := q.Exec(ctx, `insert into theme_event (theme_id, kind, detail) values ($1, $2, $3)`, themeID, kind, b)
	return err
}

// Narrate writes one Activity line about a theme.
func Narrate(ctx context.Context, pool *pgxpool.Pool, actor string, verb events.Verb, t Theme, line string, extra map[string]any) {
	p := map[string]any{"line": line, "theme": t.Name, "slug": t.Slug, "status": t.Status}
	for k, v := range extra {
		p[k] = v
	}
	events.EmitAs(ctx, pool, actor, verb, "theme."+string(verb), "theme", t.ID, p)
}

// MemberRow is a theme member as stored.
type MemberRow struct {
	Coin      string
	Symbol    string
	Name      string
	SubjectID *string
	Role      string
	Rank      *int
	Numbers   json.RawMessage
	Reason    *string
	SetBy     string
	Emitted   *time.Time
	Added     time.Time
	Removed   *time.Time
}

// Members reads a theme's members (removed ones too when all).
func Members(ctx context.Context, q DB, themeID string, all bool) ([]MemberRow, error) {
	where := ` and removed_at is null`
	if all {
		where = ``
	}
	rows, err := q.Query(ctx, `select coingecko_id, coalesce(symbol, ''), coalesce(name, ''), subject_id::text, role, rank, numbers, reason, set_by,
		emitted_at, added_at, removed_at from theme_members where theme_id = $1`+where+`
		order by removed_at nulls first, case role when 'leader' then 0 when 'catch_up' then 1 when 'shovel' then 2 when 'member' then 3 else 4 end, rank nulls last, coingecko_id`, themeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberRow
	for rows.Next() {
		var m MemberRow
		if err := rows.Scan(&m.Coin, &m.Symbol, &m.Name, &m.SubjectID, &m.Role, &m.Rank, &m.Numbers, &m.Reason, &m.SetBy, &m.Emitted, &m.Added, &m.Removed); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetRanked writes the detector's ranking into theme_members: a coin the
// user set (set_by operator) or excluded keeps its role, and so does a
// draft's shovel; numbers and rank are refreshed for all. A coin the
// detector does not rank any more is left as a member.
func SetRanked(ctx context.Context, q DB, themeID string, ranked []Ranked, names map[string][2]string) (added []string, err error) {
	for _, r := range ranked {
		nums, _ := json.Marshal(numbersOf(r.CoinNumbers))
		nm := names[r.ID]
		var inserted bool
		err = q.QueryRow(ctx, `insert into theme_members (theme_id, coingecko_id, symbol, name, role, rank, numbers, reason, subject_id)
			values ($1, $2, nullif($3, ''), nullif($4, ''), $5, $6, $7, nullif($8, ''), `+SubjectOfSQL("$2")+`)
			on conflict (theme_id, coingecko_id) do update set
				role = case when theme_members.set_by = 'operator' or theme_members.role in ('excluded', 'shovel') then theme_members.role else excluded.role end,
				rank = excluded.rank, numbers = excluded.numbers,
				reason = case when theme_members.set_by = 'operator' or theme_members.role in ('excluded', 'shovel') then theme_members.reason else coalesce(excluded.reason, theme_members.reason) end,
				symbol = coalesce(excluded.symbol, theme_members.symbol), name = coalesce(excluded.name, theme_members.name),
				subject_id = coalesce(theme_members.subject_id, excluded.subject_id), removed_at = case when theme_members.set_by = 'operator' then theme_members.removed_at else null end
			returning (xmax = 0)`, themeID, r.ID, nm[0], nm[1], string(r.Role), r.Rank, nums, r.Reason).Scan(&inserted)
		if err != nil {
			return added, err
		}
		if inserted {
			added = append(added, r.ID)
		}
	}
	return added, nil
}

// numbersOf is the stored numbers of a member; unavailable ones are left out.
func numbersOf(n CoinNumbers) map[string]any {
	k30, k7 := RelKeys(n.Bench)
	m := map[string]any{"market_cap": round(n.MarketCap, 0), "volume_24h": round(n.Volume, 0), "price_usd": n.Price}
	if n.Bench != "" && n.Bench != "BTC" {
		// a stock: the volume is the 20 day dollar average; an unknown market cap is left out
		delete(m, "volume_24h")
		m["dollar_volume_20d"] = round(n.Volume, 0)
		m["bench"] = n.Bench
		if n.MarketCap <= 0 {
			delete(m, "market_cap")
		}
	}
	if n.Has30 {
		m[k30] = round(n.RelBTC30, 2)
	}
	if n.Has7 {
		m[k7] = round(n.RelBTC7, 2)
	}
	if n.HasVol {
		m["vol_ratio"] = round(n.VolRatio, 2)
	}
	if n.HasCorr {
		m["corr_leader"] = round(n.CorrLeader, 3)
	}
	return m
}

func round(x float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if x < 0 {
		return -float64(int64(-x*p+0.5)) / p
	}
	return float64(int64(x*p+0.5)) / p
}

// RelKeys are the stored names of a member's 30 and 7 day moves against
// its benchmark: rel_btc_30d for coins, rel_spy_30d for stocks.
func RelKeys(bench string) (k30, k7 string) {
	if bench == "" || strings.EqualFold(bench, "BTC") {
		return "rel_btc_30d", "rel_btc_7d"
	}
	b := strings.ToLower(bench)
	return "rel_" + b + "_30d", "rel_" + b + "_7d"
}

// subjectOf is the SQL that finds a member's asset: a coin by its CoinGecko
// id, a stock ("us:TICKER") by its ticker whatever its exchange.
const subjectOf = `(select s.id from subjects s where (s.kind = 'coin' and s.identifier = %[1]s)
	or (s.kind = 'stock' and %[1]s like 'us:%%' and upper(s.identifier) in (substr(%[1]s, 4), replace(substr(%[1]s, 4), '-', '.')))
	order by s.created_at limit 1)`

// SubjectOfSQL is subjectOf on a parameter or column.
func SubjectOfSQL(arg string) string { return fmt.Sprintf(subjectOf, arg) }

// RecordSignal stores one signal (one per day, kind and key).
func RecordSignal(ctx context.Context, q DB, themeID *string, day time.Time, kind, key string, score float64, evidence map[string]any) error {
	b, _ := json.Marshal(nonNilMap(evidence))
	_, err := q.Exec(ctx, `insert into theme_signals (theme_id, day, kind, key, score, evidence) values ($1, $2, $3, $4, $5, $6)
		on conflict (day, kind, key) do update set theme_id = coalesce(excluded.theme_id, theme_signals.theme_id), score = excluded.score, evidence = excluded.evidence`,
		themeID, Day(day), kind, key, score, b)
	return err
}
