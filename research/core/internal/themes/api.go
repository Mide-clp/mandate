package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// RegisterRoutes serves the Themes page. Reads are open like the rest of
// the API; every write needs the bearer or a console session (the guard).
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) {
	registerRoutes(mux, pool, guard, nil)
}

// registerRoutes is RegisterRoutes on a clock (nil is the wall clock), so a
// test reads the page on the day it seeded.
func registerRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard, clock func() time.Time) {
	a := &handler{pool: pool, guard: guard, clock: clock}
	mux.HandleFunc("GET /api/themes", a.list)
	mux.HandleFunc("POST /api/themes", a.write(a.create))
	mux.HandleFunc("GET /api/themes/{id}", a.get)
	mux.HandleFunc("POST /api/themes/{id}/adopt", a.write(a.action(Adopt3)))
	mux.HandleFunc("POST /api/themes/{id}/dismiss", a.write(a.dismiss))
	mux.HandleFunc("POST /api/themes/{id}/close", a.write(a.action(Close)))
	mux.HandleFunc("POST /api/themes/{id}/renew", a.write(a.action(Renew)))
	mux.HandleFunc("PUT /api/themes/{id}/members/{coin}", a.write(a.member))
	mux.HandleFunc("GET /api/subjects/{id}/themes", a.subjectThemes)
	registerReviewRoutes(mux, a)
	registerUpsideRoutes(mux, a)
	mux.HandleFunc("GET /api/themes/radar", a.radar)
	mux.HandleFunc("POST /api/themes/radar/{market}/{key}/draft", a.write(a.radarDraft))
	mux.HandleFunc("POST /api/themes/radar/{market}/{key}/dismiss", a.write(a.radarDismiss))
}

func (a *handler) radar(w http.ResponseWriter, r *http.Request) {
	v, err := ReadRadar(r.Context(), a.pool, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *handler) radarDraft(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	e, err := radarEntry(ctx, a.pool, r.PathValue("market"), r.PathValue("key"))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, "That is not on the trend radar.")
			return
		}
		fail(w, err)
		return
	}
	now := a.now()
	t, err := DraftFromRadar(ctx, a.pool, e, "you", now)
	if err != nil {
		fail(w, err)
		return
	}
	n, _ := QueueDrafts(ctx, a.pool, now)
	row, err := RowOf(ctx, a.pool, t, now)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"theme": row, "draft_queued": n > 0})
}

func (a *handler) radarDismiss(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, err)
		return
	}
	if err := DismissRadar(r.Context(), a.pool, r.PathValue("market"), r.PathValue("key"), "you", body.Note); err != nil {
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, "That is not on the trend radar.")
			return
		}
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dismissed": true, "until_days": RadarDismissedDays})
}

// Adopt3 is Adopt in the shape the action routes share.
func Adopt3(ctx context.Context, pool *pgxpool.Pool, id, by string) (Theme, error) {
	return Adopt(ctx, pool, id, by)
}

type handler struct {
	pool  *pgxpool.Pool
	guard *authz.Guard
	// clock is the handlers' now; nil is the wall clock.
	clock func() time.Time
}

func (a *handler) now() time.Time {
	if a.clock != nil {
		return a.clock().UTC()
	}
	return time.Now().UTC()
}

func (a *handler) write(next http.HandlerFunc) http.HandlerFunc {
	if a.guard == nil {
		return next
	}
	return a.guard.Wrap(next)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func fail(w http.ResponseWriter, err error) {
	var ref Refusal
	var con Conflict
	switch {
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, "There is no such theme.")
	case errors.As(err, &ref):
		writeErr(w, http.StatusBadRequest, ref.Msg)
	case errors.As(err, &con):
		writeErr(w, http.StatusConflict, con.Msg)
	default:
		log.Printf("themes: api: %v", err)
		writeErr(w, http.StatusServiceUnavailable, "The database did not answer; nothing was changed.")
	}
}

func decode(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return Refusal{"The request body is not valid JSON."}
	}
	return nil
}

// Row is one theme on the Themes page.
type Row struct {
	ID              string     `json:"id"`
	Slug            string     `json:"slug"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	StatusWord      string     `json:"status_word"`
	StatusReason    *string    `json:"status_reason"`
	Source          string     `json:"source"`
	OperatorSourced bool       `json:"operator_sourced"`
	Categories      []string   `json:"category_ids"`
	Detected        time.Time  `json:"first_detected_at"`
	Adopted         *time.Time `json:"adopted_at"`
	StatusAt        time.Time  `json:"status_at"`
	Days            int        `json:"days_since_detected"`
	Claim           *string    `json:"claim"`
	Basket30        *float64   `json:"basket_rel_btc_30d"`
	Breadth30       *float64   `json:"breadth_30d"`
	// Market is crypto or stocks; Benchmark what every move is against (BTC
	// or SPY); BasketRel30 the basket's 30 day move against it (for a crypto
	// theme the same number as basket_rel_btc_30d, which stays for them).
	Market      string   `json:"market"`
	Benchmark   string   `json:"benchmark"`
	BasketRel30 *float64 `json:"basket_rel_30d"`
	// ETF is a stock theme's yardstick and its own move against SPY.
	ETF            *ETFRef    `json:"etf"`
	Members        int        `json:"members"`
	Leader         *LeaderRef `json:"leader"`
	CatchingUp     []CoinRef  `json:"catching_up"`
	Spark          []float64  `json:"spark"`
	WaitingSignoff int        `json:"waiting_signoff"`
	Line           string     `json:"line"`
	// Stage is the daily review's word for where the theme is (emerging,
	// building, leading, fading, ended; the status is untouched); Review its
	// newest reading: what changed, the note, the rebuild asked for.
	Stage     string          `json:"stage"`
	StageWord string          `json:"stage_word"`
	Review    *ThemeReviewRef `json:"review"`
	members   []MemberRow     `json:"-"`
}

// LeaderRef is a theme's leading coin or stock.
type LeaderRef struct {
	ID       string   `json:"coingecko_id"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	RelBTC30 *float64 `json:"rel_btc_30d"`
	Rel30    *float64 `json:"rel_30d"`
}

// ETFRef is a stock theme's yardstick ETF.
type ETFRef struct {
	Ticker   string   `json:"ticker"`
	Name     string   `json:"name"`
	RelSPY30 *float64 `json:"rel_spy_30d"`
	RelQQQ30 *float64 `json:"rel_qqq_30d"`
	Source   string   `json:"holdings_source"`
	Filed    *string  `json:"holdings_filed"`
}

// CoinRef is a coin by id and symbol.
type CoinRef struct {
	ID     string `json:"coingecko_id"`
	Symbol string `json:"symbol"`
}

func numF(raw json.RawMessage, k string) *float64 {
	m := map[string]any{}
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	if v, ok := m[k].(float64); ok {
		return &v
	}
	return nil
}

func numS(raw json.RawMessage, k string) string {
	m := map[string]any{}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	v, _ := m[k].(string)
	return v
}

func numB(raw json.RawMessage, k string) bool {
	m := map[string]any{}
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	v, _ := m[k].(bool)
	return v
}

// RowOf builds a theme's page row.
func RowOf(ctx context.Context, q DB, t Theme, now time.Time) (Row, error) {
	r := Row{ID: t.ID, Slug: t.Slug, Name: t.Name, Status: t.Status, StatusWord: StatusWord(t.Status), StatusReason: t.Reason,
		Source: t.Source, OperatorSourced: t.Source == "operator", Categories: nonNil(t.Categories), Detected: t.Detected.UTC(),
		Adopted: utc(t.Adopted), StatusAt: t.StatusAt.UTC(), Days: int(now.Sub(t.Detected).Hours() / 24), CatchingUp: []CoinRef{}, Spark: []float64{},
		Market: t.Market, Benchmark: BenchLabel(t.Market)}
	k30, _ := RelKeys(r.Benchmark)
	if t.Market == "stocks" {
		r.ETF = etfRef(ctx, q, t)
	}
	var headline string
	if err := q.QueryRow(ctx, `select headline from thesis where subject_id = $1 and status in ('active', 'broken', 'proposed') order by case when status = 'proposed' then 1 else 0 end, version desc limit 1`, t.SubjectID).Scan(&headline); err == nil {
		r.Claim = &headline
	} else if len(t.Draft) > 0 {
		var d struct {
			Claim string `json:"claim"`
		}
		if json.Unmarshal(t.Draft, &d) == nil && d.Claim != "" {
			r.Claim = &d.Claim
		}
	}
	ms, err := Members(ctx, q, t.ID, false)
	if err != nil {
		return r, err
	}
	r.members = ms
	var rels []float64
	up := 0
	upBar := 10.0
	if t.Market == "stocks" {
		upBar = knobs.Float(ctx, q, "themes_stock_breadth_median_pct")
	}
	for _, m := range ms {
		if m.Role == string(Exclude) {
			continue
		}
		r.Members++
		if v := numF(m.Numbers, k30); v != nil {
			rels = append(rels, *v)
			if *v > upBar {
				up++
			}
		}
		switch m.Role {
		case string(Leader):
			if r.Leader == nil {
				r.Leader = &LeaderRef{ID: m.Coin, Symbol: sym(m.Symbol), Name: m.Name, Rel30: numF(m.Numbers, k30)}
				if t.Market != "stocks" {
					r.Leader.RelBTC30 = r.Leader.Rel30
				}
			}
		case string(CatchUp):
			r.CatchingUp = append(r.CatchingUp, CoinRef{ID: m.Coin, Symbol: sym(m.Symbol)})
		}
	}
	if med, ok := Median(rels); ok {
		med = round(med, 1)
		br := round(100*float64(up)/float64(len(rels)), 0)
		r.BasketRel30, r.Breadth30 = &med, &br
		if t.Market != "stocks" {
			r.Basket30 = &med
		}
	}
	_ = q.QueryRow(ctx, `select count(*)::int from candidates c join theme_members m on `+candidateMatch+`
		where m.theme_id = $1 and m.removed_at is null and c.status = 'awaiting_signoff'`, t.ID).Scan(&r.WaitingSignoff)
	basket, err := basketSeries(ctx, q, ms, BenchID(t.Market), now, 90)
	if err != nil {
		return r, err
	}
	for _, b := range basket {
		r.Spark = append(r.Spark, b.Basket)
	}
	r.Line = rowLine(r)
	r.Review = LatestReview(ctx, q, t.ID, now)
	r.Stage = StageFromStatus(t.Status, r.BasketRel30, r.Breadth30)
	if r.Review != nil && statusOfStage(r.Review.Stage, t.Status) != "" {
		r.Stage = r.Review.Stage
	}
	r.StageWord = StageWordOf(r.Stage)
	return r, nil
}

// statusOfStage keeps a review's stage only while the status it was read
// on still holds: a theme adopted or ended since then reads from its status.
func statusOfStage(stage, status string) string {
	switch {
	case stage == StageEmerging && (status == "candidate" || status == "proposed"):
		return status
	case stage == StageEnded && (status == "invalidated" || status == "expired" || status == "dismissed"):
		return status
	case (stage == StageBuilding || stage == StageLeading || stage == StageFading) && (status == "active" || status == "weakening"):
		return status
	}
	return ""
}

// candidateMatch joins a member (m) to its candidate (c): a coin by its
// CoinGecko id with no chain, a stock by its ticker.
const candidateMatch = `((m.coingecko_id not like 'us:%' and lower(m.coingecko_id) = lower(c.identifier) and coalesce(c.chain, '') = '')
	or (m.coingecko_id like 'us:%' and c.kind = 'stock' and upper(replace(c.identifier, '.', '-')) = substr(m.coingecko_id, 4)))`

// etfRef reads a stock theme's yardstick: the ETF, its move against SPY and
// QQQ from the detector's evidence, and where its holdings came from.
func etfRef(ctx context.Context, q DB, t Theme) *ETFRef {
	etf := ""
	for _, c := range t.Categories {
		if e := ETFOfCategory(c); e != "" {
			etf = e
			break
		}
	}
	if etf == "" {
		return nil
	}
	ref := &ETFRef{Ticker: etf}
	if e, ok := ETFByTicker(etf); ok {
		ref.Name = e.Name
	}
	ref.RelSPY30, ref.RelQQQ30 = numF(t.Evidence, "rel_spy_30d"), numF(t.Evidence, "rel_qqq_30d")
	var src string
	var filed *time.Time
	if q.QueryRow(ctx, `select source, filed from theme_etf_holdings where etf = $1`, etf).Scan(&src, &filed) == nil {
		ref.Source = src
		if filed != nil {
			f := filed.Format("2006-01-02")
			ref.Filed = &f
		}
	}
	return ref
}

func rowLine(r Row) string {
	unit := plural(r.Members, "coin", "coins")
	if r.Market == "stocks" {
		unit = plural(r.Members, "stock", "stocks")
	}
	line := fmt.Sprintf("%s: %s", r.Name, unit)
	if r.BasketRel30 != nil {
		line += fmt.Sprintf(", basket %s vs %s in 30 days", pct(*r.BasketRel30), r.Benchmark)
	}
	if r.Leader != nil && len(r.CatchingUp) > 0 {
		var cs []string
		for i, c := range r.CatchingUp {
			if i == 2 {
				break
			}
			cs = append(cs, c.Symbol)
		}
		line += fmt.Sprintf("; %s catching up to %s", strings.Join(cs, " and "), r.Leader.Symbol)
	} else if r.Leader != nil {
		line += "; led by " + r.Leader.Symbol
	}
	return line + "."
}

// BasketPoint is one day of the basket and its leader over BTC, indexed to
// 100 on the first day.
type BasketPoint struct {
	Day    string   `json:"day"`
	Basket float64  `json:"basket"`
	Leader *float64 `json:"leader"`
}

// basketSeries is the equal weighted basket of the members (mean of each
// coin's price over BTC, each indexed to 100 on the window's first day) and
// the leader's line, for the last days days.
func basketSeries(ctx context.Context, q DB, ms []MemberRow, bench string, now time.Time, days int) ([]BasketPoint, error) {
	var ids []string
	lead := ""
	for _, m := range ms {
		if m.Role == string(Exclude) {
			continue
		}
		ids = append(ids, m.Coin)
		if m.Role == string(Leader) && lead == "" {
			lead = m.Coin
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ser, err := LoadSeries(ctx, q, append(ids, bench), Day(now).AddDate(0, 0, -days-1))
	if err != nil {
		return nil, err
	}
	btc := ser[bench]
	if len(btc) < 2 {
		return nil, nil
	}
	start := btc[0].Day
	b0 := btc[0].Price
	base := map[string]float64{}
	for _, id := range ids {
		if b, ok := ser[id].At(start); ok && b.Price > 0 {
			base[id] = b.Price
		}
	}
	if len(base) == 0 {
		return nil, nil
	}
	var out []BasketPoint
	for _, bb := range btc {
		sum, n := 0.0, 0
		for id, p0 := range base {
			if b, ok := ser[id].At(bb.Day); ok && b.Price > 0 {
				sum += (b.Price / p0) / (bb.Price / b0) * 100
				n++
			}
		}
		if n == 0 {
			continue
		}
		pt := BasketPoint{Day: bb.Day.Format("2006-01-02"), Basket: round(sum/float64(n), 2)}
		if p0, ok := base[lead]; ok {
			if b, ok := ser[lead].At(bb.Day); ok {
				v := round((b.Price/p0)/(bb.Price/b0)*100, 2)
				pt.Leader = &v
			}
		}
		out = append(out, pt)
	}
	return out, nil
}

func (a *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := a.now()
	ts, err := List(ctx, a.pool)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"now": now, "enabled": !controls.IsPaused(ctx, a.pool, "themes"), "ai_cap": knobs.Int(ctx, a.pool, "themes_daily_ai_cap"),
		"catchup_cap": knobs.Int(ctx, a.pool, "themes_max_members_to_signoff")}
	var drafts int
	_ = a.pool.QueryRow(ctx, `select count(*)::int from jobs where kind = 'theme_draft' and created_at >= $1`, Day(now)).Scan(&drafts)
	out["drafts_today"] = drafts
	counts := map[string]int{"proposed": 0, "active": 0, "weakening": 0, "invalidated": 0, "watching": 0}
	markets := map[string]map[string]int{"crypto": {"themes": 0, "proposed": 0}, "stocks": {"themes": 0, "proposed": 0}}
	rows := []Row{}
	for _, t := range ts {
		row, err := RowOf(ctx, a.pool, t, now)
		if err != nil {
			fail(w, err)
			return
		}
		rows = append(rows, row)
		if mk, ok := markets[t.Market]; ok {
			mk["themes"]++
			if t.Status == "proposed" {
				mk["proposed"]++
			}
		}
		k := t.Status
		if k == "candidate" {
			k = "watching"
		}
		if _, ok := counts[k]; ok {
			counts[k]++
		}
	}
	out["counts"], out["themes"], out["markets"] = counts, rows, markets
	out["scans"] = ScanRuns(ctx, a.pool)
	writeJSON(w, http.StatusOK, out)
}

// ScanRun is one market's newest scan as the Themes page shows it.
type ScanRun struct {
	Market   string          `json:"market"`
	Day      string          `json:"day"`
	Finished time.Time       `json:"finished_at"`
	OK       bool            `json:"ok"`
	Notes    []string        `json:"notes"`
	Summary  json.RawMessage `json:"summary"`
}

// ScanRuns are the newest scan of each market (none before the first).
func ScanRuns(ctx context.Context, q DB) []ScanRun {
	out := []ScanRun{}
	rows, err := q.Query(ctx, `select distinct on (market) market, day, finished_at, ok, notes, summary from theme_scan_runs order by market, day desc, finished_at desc`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r ScanRun
		var d time.Time
		if rows.Scan(&r.Market, &d, &r.Finished, &r.OK, &r.Notes, &r.Summary) == nil {
			r.Day = d.Format("2006-01-02")
			if r.Notes == nil {
				r.Notes = []string{}
			}
			out = append(out, r)
		}
	}
	return out
}

// Detail is GET /api/themes/{id}.
type Detail struct {
	Theme  map[string]any `json:"theme"`
	Thesis *ThesisView    `json:"thesis"`
	// Proposed is a newer version waiting beside the thesis (a review's
	// rebuild): the operator accepts or rejects it on the theme's page.
	Proposed   *ThesisView   `json:"proposed"`
	Building   bool          `json:"building"`
	Predicates []PredView    `json:"predicates"`
	Members    []MemberView  `json:"members"`
	Signals    []SignalView  `json:"signals"`
	Events     []EventView   `json:"events"`
	Basket     []BasketPoint `json:"basket"`
	// Peers is a crypto theme's categories, the coins that move with it
	// and the similar size group (peers_api.go); nil for a stock theme.
	Peers *PeersView `json:"peers"`
}

// ThesisView is the theme's newest thesis.
type ThesisView struct {
	ID         string    `json:"id"`
	Version    int       `json:"version"`
	Status     string    `json:"status"`
	Headline   string    `json:"headline"`
	Body       string    `json:"body"`
	Horizon    int       `json:"horizon_months"`
	Confidence string    `json:"confidence"`
	Created    time.Time `json:"created_at"`
	Sources    []Source  `json:"sources"`
}

// Source is one cited source.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// PredView is one line of the invalidation checklist.
type PredView struct {
	ID          string     `json:"predicate_id"`
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	Claim       string     `json:"claim"`
	BreachMeans string     `json:"breach_means"`
	State       string     `json:"state"`
	TripCount   int        `json:"trip_count"`
	Required    int        `json:"required"`
	LastValue   *string    `json:"last_value"`
	LastChecked *time.Time `json:"last_checked_at"`
	Metric      string     `json:"metric"`
	Op          string     `json:"op"`
	Threshold   *float64   `json:"threshold"`
	Unit        string     `json:"unit"`
	Cadence     string     `json:"cadence"`
	StateLine   string     `json:"state_line"`
	// Faulty and Loose say why a hard condition is no fair test (it could
	// never have been one, or it can hardly ever fail); empty when it is.
	Faulty string `json:"faulty,omitempty"`
	Loose  string `json:"loose,omitempty"`
}

// MemberView is one coin of a theme.
type MemberView struct {
	ID       string   `json:"coingecko_id"`
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	Rank     *int     `json:"rank"`
	RelBTC30 *float64 `json:"rel_btc_30d"`
	RelBTC7  *float64 `json:"rel_btc_7d"`
	// Kind is coin or stock; Rel30 and Rel7 are against the theme's
	// benchmark (BTC or SPY); a stock's volume is its 20 day dollar average.
	Kind         string   `json:"kind"`
	Ticker       string   `json:"ticker,omitempty"`
	Rel30        *float64 `json:"rel_30d"`
	Rel7         *float64 `json:"rel_7d"`
	DollarVol20  *float64 `json:"dollar_volume_20d"`
	MarketCapSrc string   `json:"market_cap_source,omitempty"`
	CorrLeader   *float64 `json:"corr_leader"`
	MarketCap    *float64 `json:"market_cap"`
	Volume       *float64 `json:"volume_24h"`
	Reason       *string  `json:"reason"`
	SetBy        string   `json:"set_by"`
	Unverified   bool     `json:"unverified"`
	SubjectID    *string  `json:"subject_id"`
	CandidateID  *string  `json:"candidate_id"`
	Stage        string   `json:"stage"`
	StageWord    string   `json:"stage_word"`
	Href         *string  `json:"href"`
	Removed      bool     `json:"removed"`
}

// SignalView is one detector signal.
type SignalView struct {
	Day      string          `json:"day"`
	Kind     string          `json:"kind"`
	Key      string          `json:"key"`
	Score    *float64        `json:"score"`
	Evidence json.RawMessage `json:"evidence"`
	Line     string          `json:"line"`
}

// EventView is one line of the theme's history.
type EventView struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	Line string    `json:"line"`
}

// StageWord names where a member coin is in the pipeline.
func StageWord(stage string) string {
	switch stage {
	case "none":
		return "Not sent yet"
	case "new", "gating":
		return "Safety check"
	case "gated":
		return "Initial screen"
	case "scouted":
		return "Screened"
	case "awaiting_signoff":
		return "Waiting for research approval"
	case "picked":
		return "In research"
	case "researched":
		return "Researched"
	case "watchlist", "promoted", "position":
		return "Watched"
	case "dropped":
		return "Dropped"
	case "signoff_rejected":
		return "Passed at research approval"
	}
	return upperFirst(strings.ReplaceAll(stage, "_", " "))
}

// StateLine is a predicate's live state in words.
func StateLine(p PredView, reason string) string {
	if p.LastChecked == nil && p.State == "holding" {
		return "Not checked yet"
	}
	switch p.State {
	case "holding":
		return "Intact"
	case "tripping":
		return fmt.Sprintf("At risk, %d of %d checks", p.TripCount, max(p.Required, 1))
	case "breached":
		return "Broken"
	case "unevaluable":
		if reason == "" {
			reason = "the metric could not be read"
		}
		return "Cannot check: " + reason
	}
	return upperFirst(p.State)
}

// DetailOf builds a theme's page.
func DetailOf(ctx context.Context, q DB, t Theme, now time.Time) (Detail, error) {
	row, err := RowOf(ctx, q, t, now)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Predicates: []PredView{}, Members: []MemberView{}, Signals: []SignalView{}, Events: []EventView{}, Basket: []BasketPoint{}}
	b, _ := json.Marshal(row)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	var draft any
	if len(t.Draft) > 0 {
		_ = json.Unmarshal(t.Draft, &draft)
	}
	var ev any
	_ = json.Unmarshal(t.Evidence, &ev)
	m["subject_id"], m["search_terms"], m["evidence"], m["draft"] = t.SubjectID, nonNil(t.Terms), ev, draft
	m["benchmark"], m["market"], m["created_by"], m["horizon_ends"] = t.Benchmark, t.Market, t.CreatedBy, nil
	d.Theme = m

	// the newest thesis and its checklist
	var th ThesisView
	var sources []byte
	// the thesis being checked (active or broken) first; a proposal or a
	// closed one only when there is none (a rebuild's proposal is shown
	// beside it, never in its place)
	err = q.QueryRow(ctx, `select id::text, version, status, headline, body, horizon_months, confidence, created_at, sources
		from thesis where subject_id = $1 and status in ('active', 'broken', 'proposed', 'closed')
		order by case when status in ('active', 'broken') then 0 else 1 end, version desc limit 1`, t.SubjectID).
		Scan(&th.ID, &th.Version, &th.Status, &th.Headline, &th.Body, &th.Horizon, &th.Confidence, &th.Created, &sources)
	if err == nil {
		th.Sources = []Source{}
		var raw []map[string]any
		_ = json.Unmarshal(sources, &raw)
		for _, s := range raw {
			u, _ := s["url"].(string)
			title, _ := s["title"].(string)
			if u != "" {
				if title == "" {
					title = u
				}
				th.Sources = append(th.Sources, Source{Title: title, URL: u})
			}
			if len(th.Sources) == 12 {
				break
			}
		}
		d.Thesis = &th
		m["horizon_ends"] = th.Created.AddDate(0, th.Horizon, 0)
		if th.Status == "active" || th.Status == "broken" {
			var p ThesisView
			if q.QueryRow(ctx, `select id::text, version, status, headline, body, horizon_months, confidence, created_at from thesis
				where subject_id = $1 and status = 'proposed' and version > $2 order by version desc limit 1`, t.SubjectID, th.Version).
				Scan(&p.ID, &p.Version, &p.Status, &p.Headline, &p.Body, &p.Horizon, &p.Confidence, &p.Created) == nil {
				p.Sources = []Source{}
				d.Proposed = &p
			}
		}
		ps, err := predicateViews(ctx, q, th.ID)
		if err != nil {
			return d, err
		}
		if ser, bench, last, err := ThemeSeries(ctx, q, t, Day(now).AddDate(0, 0, -130)); err == nil && !last.IsZero() {
			if flags, err := ConditionFlags(ctx, q, th.ID, BasketDays(t.Market, ser, bench, last, 90)); err == nil {
				by := map[string]CondFlag{}
				for _, f := range flags {
					by[f.ID] = f
				}
				for i := range ps {
					if f, ok := by[ps[i].ID]; ok {
						ps[i].Faulty, ps[i].Loose = f.Faulty, f.Loose
					}
				}
			}
		}
		d.Predicates = ps
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return d, err
	}
	_ = q.QueryRow(ctx, `select exists (select 1 from jobs where kind = 'thesis_build' and subject_id = $1 and status in ('queued', 'running'))`, t.SubjectID).Scan(&d.Building)

	// the coins and where each is in the pipeline
	all, err := Members(ctx, q, t.ID, true)
	if err != nil {
		return d, err
	}
	k30, k7 := RelKeys(BenchLabel(t.Market))
	for _, mr := range all {
		mv := MemberView{ID: mr.Coin, Symbol: sym(mr.Symbol), Name: mr.Name, Role: mr.Role, Rank: mr.Rank, Reason: mr.Reason, SetBy: mr.SetBy,
			Rel30: numF(mr.Numbers, k30), Rel7: numF(mr.Numbers, k7), CorrLeader: numF(mr.Numbers, "corr_leader"),
			MarketCap: numF(mr.Numbers, "market_cap"), Volume: numF(mr.Numbers, "volume_24h"), DollarVol20: numF(mr.Numbers, "dollar_volume_20d"),
			Unverified: mr.Role == string(Shovel) && (mr.SetBy == "draft" || numB(mr.Numbers, "unverified")), SubjectID: mr.SubjectID, Removed: mr.Removed != nil,
			Stage: "none", Kind: "coin"}
		if tk := TickerOf(mr.Coin); tk != "" {
			mv.Kind, mv.Ticker = "stock", tk
			if mv.Symbol == "" {
				mv.Symbol = tk
			}
			mv.MarketCapSrc = numS(mr.Numbers, "market_cap_source")
		} else {
			mv.RelBTC30, mv.RelBTC7 = mv.Rel30, mv.Rel7
		}
		var cand, cstatus string
		if q.QueryRow(ctx, `select c.id::text, c.status from candidates c, (select $1::text as coingecko_id) m where `+candidateMatch+` order by c.first_seen desc limit 1`, mr.Coin).Scan(&cand, &cstatus) == nil {
			mv.CandidateID, mv.Stage = &cand, cstatus
		}
		var sid, sstatus string
		if q.QueryRow(ctx, `select id::text, status from subjects where id = `+SubjectOfSQL("$1::text"), mr.Coin).Scan(&sid, &sstatus) == nil {
			mv.SubjectID = &sid
			switch sstatus {
			case "researched", "watchlist", "promoted", "position":
				mv.Stage = sstatus
			}
		}
		mv.StageWord = StageWord(mv.Stage)
		if mv.SubjectID != nil {
			h := "/assets/" + *mv.SubjectID
			mv.Href = &h
		} else if mv.CandidateID != nil {
			h := "/ideas?id=" + *mv.CandidateID
			mv.Href = &h
		}
		d.Members = append(d.Members, mv)
	}

	// the detector's evidence
	rows, err := q.Query(ctx, `select day, kind, key, score, evidence from theme_signals where theme_id = $1 order by day desc, id desc limit 30`, t.ID)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var s SignalView
		var day time.Time
		if err := rows.Scan(&day, &s.Kind, &s.Key, &s.Score, &s.Evidence); err != nil {
			rows.Close()
			return d, err
		}
		s.Day = day.Format("2006-01-02")
		var e struct {
			Line string `json:"line"`
		}
		_ = json.Unmarshal(s.Evidence, &e)
		s.Line = e.Line
		d.Signals = append(d.Signals, s)
	}
	rows.Close()

	// history: the theme's own events and its theses'
	if d.Events, err = history(ctx, q, t); err != nil {
		return d, err
	}
	if d.Basket, err = basketSeries(ctx, q, row.members, BenchID(t.Market), now, 90); err != nil {
		return d, err
	}
	if d.Basket == nil {
		d.Basket = []BasketPoint{}
	}
	return d, nil
}

func predicateViews(ctx context.Context, q DB, thesisID string) ([]PredView, error) {
	rows, err := q.Query(ctx, `select p.predicate_id, p.kind, p.severity, p.claim, coalesce(p.spec->>'breach_means', ''), p.state, p.trip_count,
		coalesce((p.spec->'persistence'->>'consecutive_checks')::int, 3), p.last_value, p.last_checked_at, coalesce(p.spec->>'metric', ''),
		coalesce(p.spec->>'op', ''), (p.spec->>'threshold')::float8, coalesce(p.spec->>'unit', ''), coalesce(p.spec->>'cadence', 'daily'),
		coalesce((select e.detail->>'error' from thesis_event e where e.thesis_id = p.thesis_id and e.kind = 'check' order by e.id desc limit 1), '')
		from thesis_predicate p where p.thesis_id = $1 order by case p.severity when 'fatal' then 0 when 'structural' then 1 else 2 end, p.id`, thesisID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PredView{}
	for rows.Next() {
		var p PredView
		var reason string
		if err := rows.Scan(&p.ID, &p.Kind, &p.Severity, &p.Claim, &p.BreachMeans, &p.State, &p.TripCount, &p.Required, &p.LastValue, &p.LastChecked,
			&p.Metric, &p.Op, &p.Threshold, &p.Unit, &p.Cadence, &reason); err != nil {
			return nil, err
		}
		if p.Kind == "soft" {
			p.Unit = "event"
		}
		lv := ""
		if p.LastValue != nil {
			lv = *p.LastValue
		}
		if p.State == "unevaluable" && reason == "" {
			reason = lv
		}
		p.StateLine = StateLine(p, reason)
		out = append(out, p)
	}
	return out, rows.Err()
}

func history(ctx context.Context, q DB, t Theme) ([]EventView, error) {
	out := []EventView{}
	rows, err := q.Query(ctx, `select created_at, kind, coalesce(detail->>'line', '') from theme_event where theme_id = $1 order by id desc limit 60`, t.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e EventView
		if err := rows.Scan(&e.At, &e.Kind, &e.Line); err != nil {
			rows.Close()
			return nil, err
		}
		if e.Line == "" {
			e.Line = upperFirst(strings.ReplaceAll(e.Kind, "_", " ")) + "."
		}
		out = append(out, e)
	}
	rows.Close()
	rows, err = q.Query(ctx, `select e.created_at, e.kind, coalesce(p.claim, e.predicate_id, ''), x.version, coalesce(p.trip_count, 0),
		coalesce((p.spec->'persistence'->>'consecutive_checks')::int, 3)
		from thesis_event e join thesis x on x.id = e.thesis_id
		left join thesis_predicate p on p.thesis_id = e.thesis_id and p.predicate_id = e.predicate_id
		where x.subject_id = $1 and e.kind in ('created', 'trip', 'untrip', 'breach', 'proposed', 'accepted', 'superseded', 'override', 'closed')
		order by e.id desc limit 60`, t.SubjectID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at time.Time
		var kind, claim string
		var version, trips, req int
		if err := rows.Scan(&at, &kind, &claim, &version, &trips, &req); err != nil {
			rows.Close()
			return nil, err
		}
		line := ""
		switch kind {
		case "created":
			line = fmt.Sprintf("Thesis version %d written.", version)
		case "trip":
			line = "Tripped: " + strings.TrimSuffix(claim, ".") + "."
		case "untrip":
			line = "Holding again: " + strings.TrimSuffix(claim, ".") + "."
		case "breach":
			line = "Breached: " + strings.TrimSuffix(claim, ".") + "."
		case "proposed":
			line = fmt.Sprintf("A new thesis version %d was proposed.", version)
		default:
			line = fmt.Sprintf("Thesis version %d %s.", version, kind)
		}
		out = append(out, EventView{At: at, Kind: "thesis_" + kind, Line: line})
	}
	rows.Close()
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > 60 {
		out = out[:60]
	}
	return out, nil
}

func (a *handler) get(w http.ResponseWriter, r *http.Request) {
	t, err := Get(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	d, err := DetailOf(r.Context(), a.pool, t, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	if d.Peers, err = PeersOf(r.Context(), a.pool, t); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *handler) respond(w http.ResponseWriter, r *http.Request, code int, t Theme) {
	row, err := RowOf(r.Context(), a.pool, t, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, code, map[string]any{"theme": row})
}

func (a *handler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Coins  any    `json:"coins"`
		Note   string `json:"note"`
		Market string `json:"market"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, err)
		return
	}
	var coins []string
	switch v := body.Coins.(type) {
	case string:
		coins = strings.FieldsFunc(v, func(c rune) bool { return c == ',' || c == ' ' || c == '\n' })
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				coins = append(coins, s)
			}
		}
	}
	if m := strings.TrimSpace(strings.ToLower(body.Market)); m != "" && m != "crypto" && m != "stocks" {
		fail(w, Refusal{"A theme's market is crypto or stocks."})
		return
	}
	t, err := CreateOperatorIn(r.Context(), a.pool, strings.ToLower(strings.TrimSpace(body.Market)), body.Name, coins, strings.TrimSpace(body.Note), "you")
	if err != nil {
		fail(w, err)
		return
	}
	Kick()
	a.respond(w, r, http.StatusCreated, t)
}

func (a *handler) action(fn func(context.Context, *pgxpool.Pool, string, string) (Theme, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, err := fn(r.Context(), a.pool, r.PathValue("id"), "you")
		if err != nil {
			fail(w, err)
			return
		}
		Kick()
		a.respond(w, r, http.StatusOK, t)
	}
}

func (a *handler) dismiss(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, err)
		return
	}
	t, err := Dismiss(r.Context(), a.pool, r.PathValue("id"), "you", strings.TrimSpace(body.Note))
	if err != nil {
		fail(w, err)
		return
	}
	a.respond(w, r, http.StatusOK, t)
}

func (a *handler) member(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, err)
		return
	}
	m, err := SetMember(r.Context(), a.pool, r.PathValue("id"), r.PathValue("coin"), body.Role, "you")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"member": map[string]any{"coingecko_id": m.Coin, "symbol": sym(m.Symbol), "role": m.Role, "set_by": m.SetBy}})
}

// SubjectTheme is a theme an asset belongs to.
type SubjectTheme struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	StatusWord string `json:"status_word"`
	Role       string `json:"role"`
	Market     string `json:"market"`
	Benchmark  string `json:"benchmark"`
	// Stage is the daily review's word for the theme (StageWordOf).
	Stage     string `json:"stage"`
	StageWord string `json:"stage_word"`
}

// ForSubject lists the themes a coin belongs to (dismissed ones and
// excluded memberships left out), adopted ones first.
func ForSubject(ctx context.Context, q DB, subjectID string) ([]SubjectTheme, error) {
	rows, err := q.Query(ctx, `select distinct on (t.id) t.id::text, t.slug, t.name, t.status, m.role, t.market from theme_members m join themes t on t.id = m.theme_id
		join subjects s on s.id = $1
		where (m.subject_id = s.id or (s.kind = 'coin' and m.coingecko_id = s.identifier)
		       or (s.kind = 'stock' and m.coingecko_id = 'us:' || upper(replace(s.identifier, '.', '-')))
		       or (s.meta->>'coingecko_id' is not null and m.coingecko_id = s.meta->>'coingecko_id'))
		  and m.removed_at is null and m.role <> 'excluded' and t.status not in ('dismissed', 'candidate')`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SubjectTheme{}
	for rows.Next() {
		var s SubjectTheme
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.Status, &s.Role, &s.Market); err != nil {
			return nil, err
		}
		s.StatusWord, s.Benchmark = StatusWord(s.Status), BenchLabel(s.Market)
		out = append(out, s)
	}
	rows.Close()
	now := time.Now().UTC()
	for i := range out {
		out[i].Stage = StageFromStatus(out[i].Status, nil, nil)
		if rv := LatestReview(ctx, q, out[i].ID, now); rv != nil && statusOfStage(rv.Stage, out[i].Status) != "" {
			out[i].Stage = rv.Stage
		}
		out[i].StageWord = StageWordOf(out[i].Stage)
	}
	order := map[string]int{"active": 0, "weakening": 1, "proposed": 2, "invalidated": 3, "expired": 4}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Status] < order[out[j].Status] })
	return out, rows.Err()
}

func (a *handler) subjectThemes(w http.ResponseWriter, r *http.Request) {
	ts, err := ForSubject(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		var pe interface{ SQLState() string }
		if errors.As(err, &pe) && pe.SQLState() == "22P02" {
			writeErr(w, http.StatusNotFound, "There is no such asset.")
			return
		}
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": ts})
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
