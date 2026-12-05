package portfolio

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/identity"
)

// SubjectInfo is what a holding needs to know about its subject.
type SubjectInfo struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Chain       string          `json:"chain"`
	Identifier  string          `json:"identifier"`
	Symbol      string          `json:"symbol"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	Invalidated bool            `json:"invalidated"`
	Meta        json.RawMessage `json:"meta"`
}

// Ticker is the short label the operator sees: the symbol, else the name,
// else the identifier.
func (s SubjectInfo) Ticker() string {
	for _, v := range []string{s.Symbol, s.Name, s.Identifier} {
		if v != "" {
			return v
		}
	}
	return s.ID
}

// AssetClass maps a subject kind to the legacy asset_type the charts and
// analytics group by: crypto, stock, fx, cash.
func AssetClass(kind string) string {
	switch kind {
	case "stock":
		return "stock"
	case "fx":
		return "fx"
	case "cash":
		return "cash"
	}
	return "crypto"
}

// Mark is the newest stored price for a subject.
type Mark struct {
	Price float64   `json:"price"`
	TS    time.Time `json:"timestamp"`
}

// Holding is one valued position, the shape the legacy /holdings returned.
type Holding struct {
	SubjectID         string          `json:"subject_id"`
	Ticker            string          `json:"ticker"`
	Kind              string          `json:"kind"`
	AssetType         string          `json:"asset_type"`
	Qty               float64         `json:"qty"`
	AvgPrice          float64         `json:"avg_price"`
	Invested          float64         `json:"invested"`
	RealizedPnL       float64         `json:"realized_pnl"`
	CurrentPrice      float64         `json:"current_price"`
	PriceAsOf         *time.Time      `json:"price_as_of"`
	Value             float64         `json:"value"`
	PnL               float64         `json:"pnl"`
	PnLPercent        float64         `json:"pnl_percent"`
	Note              string          `json:"note"`
	LastChange        time.Time       `json:"last_change"`
	MoonTarget        float64         `json:"moon_target"`
	MoonProgress      float64         `json:"moon_progress"`
	PotentialValue    float64         `json:"potential_value"`
	Efficiency        float64         `json:"efficiency"`
	Color             string          `json:"color"`
	ThesisText        string          `json:"thesis_text"`
	InvalidationPrice string          `json:"invalidation_price"`
	Invalidated       bool            `json:"invalidated"`
	ExitLadder        json.RawMessage `json:"exit_ladder"`
	Status            string          `json:"subject_status"`
	// TradeThesis is the position's locked thesis with its conditions, or
	// null: "No thesis locked".
	TradeThesis *TradeLock `json:"trade_thesis"`
	// Place and PriceWhy: where a crypto asset lives, and why its price is
	// missing or out of date (chains.go).
	Place    *identity.Place `json:"place,omitempty"`
	PriceWhy string          `json:"price_why,omitempty"`
}

// meta is the human block on subjects.meta.
type meta struct {
	ThesisText        string          `json:"thesis_text"`
	InvalidationPrice string          `json:"invalidation_price"`
	MoonTarget        string          `json:"moon_target"`
	ExitLadder        json.RawMessage `json:"exit_ladder"`
	Color             string          `json:"color"`
}

func parseMeta(raw json.RawMessage) meta {
	var m meta
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	return m
}

// ParseNum keeps the digits and dots of a human target like "$25.00" or
// "8x from entry".
func ParseNum(s string) float64 {
	var b strings.Builder
	for _, c := range s {
		if (c >= '0' && c <= '9') || c == '.' {
			b.WriteRune(c)
		}
	}
	f, err := strconv.ParseFloat(b.String(), 64)
	if err != nil {
		return 0
	}
	return f
}

// BuildHoldings is the pure half of Holdings: replay every position of one
// portfolio, drop the closed ones, value the rest at the newest mark, and
// sort by value. lows carries the all time minimum of each subject's stored
// price series (the cycle low the efficiency score is measured from).
func BuildHoldings(groups map[Key][]LogRow, info map[string]SubjectInfo, marks map[string]Mark, lows map[string]float64, notes map[string]string) []Holding {
	var out []Holding
	for k, rows := range groups {
		acct := ReplayCosts(rows)
		if acct.Qty <= Epsilon {
			continue
		}
		s := info[k.SubjectID]
		m := parseMeta(s.Meta)
		mark, hasMark := marks[k.SubjectID]
		price := mark.Price
		value := acct.Qty * price
		avg := 0.0
		if acct.Qty != 0 {
			avg = acct.Invested / acct.Qty
		}
		moon := ParseNum(m.MoonTarget)
		cycleLow, hasLow := lows[k.SubjectID]
		if !hasLow {
			cycleLow = price * 0.8
		}
		efficiency := 100.0
		if cycleLow > 0 {
			efficiency = math.Max(0, 100-((avg-cycleLow)/cycleLow*100))
		}
		h := Holding{
			SubjectID: k.SubjectID, Ticker: s.Ticker(), Kind: s.Kind, AssetType: AssetClass(s.Kind),
			Qty: acct.Qty, AvgPrice: avg, Invested: acct.Invested, RealizedPnL: acct.Realized,
			CurrentPrice: price, Value: value, PnL: value - acct.Invested,
			Note: notes[k.SubjectID], LastChange: rows[len(rows)-1].TS,
			MoonTarget: moon, PotentialValue: value, Efficiency: efficiency,
			Color: m.Color, ThesisText: m.ThesisText, InvalidationPrice: m.InvalidationPrice,
			Invalidated: s.Invalidated, ExitLadder: m.ExitLadder, Status: s.Status,
		}
		if hasMark {
			t := mark.TS
			h.PriceAsOf = &t
		}
		if acct.Invested != 0 {
			h.PnLPercent = (value - acct.Invested) / acct.Invested * 100
		}
		if moon != 0 {
			h.MoonProgress = math.Min(100, price/moon*100)
			h.PotentialValue = acct.Qty * moon
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].Ticker < out[j].Ticker
	})
	if out == nil {
		out = []Holding{}
	}
	return out
}

// Holdings reads one portfolio's current positions valued at the newest
// stored price.
func Holdings(ctx context.Context, pool *pgxpool.Pool, portfolioID string) ([]Holding, error) {
	rows, err := loadRows(ctx, pool, selectLog+` where portfolio_id = $1 order by ts, id`, portfolioID)
	if err != nil {
		return nil, err
	}
	groups := Group(rows)
	ids := make([]string, 0, len(groups))
	for k := range groups {
		ids = append(ids, k.SubjectID)
	}
	info, err := SubjectInfos(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	marks, err := LatestMarks(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	lows, err := seriesLows(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	notes, err := Notes(ctx, pool, portfolioID)
	if err != nil {
		return nil, err
	}
	out := withBookPlaces(ctx, pool, BuildHoldings(groups, info, marks, lows, notes), marks, time.Now())
	locks, err := BookLocks(ctx, pool, portfolioID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].TradeThesis = locks[out[i].SubjectID]
	}
	return out, nil
}

// SubjectInfos loads the subject rows for a set of ids.
func SubjectInfos(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]SubjectInfo, error) {
	out := map[string]SubjectInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select id::text, kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(symbol, ''), coalesce(name, ''), status, invalidated, meta
		from subjects where id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s SubjectInfo
		if err := rows.Scan(&s.ID, &s.Kind, &s.Chain, &s.Identifier, &s.Symbol, &s.Name, &s.Status, &s.Invalidated, &s.Meta); err != nil {
			return nil, err
		}
		out[s.ID] = s
	}
	return out, rows.Err()
}

// LatestMarks returns the newest price_history row per subject.
func LatestMarks(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]Mark, error) {
	out := map[string]Mark{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select distinct on (subject_id) subject_id::text, price_usd, ts from price_history
		where subject_id = any($1::uuid[]) order by subject_id, ts desc, id desc`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m Mark
		if err := rows.Scan(&id, &m.Price, &m.TS); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

// AllLatestMarks returns the newest mark of every subject that has one,
// keyed by subject id, the legacy /prices payload.
func AllLatestMarks(ctx context.Context, pool *pgxpool.Pool) (map[string]Mark, error) {
	out := map[string]Mark{}
	rows, err := pool.Query(ctx, `select distinct on (subject_id) subject_id::text, price_usd, ts from price_history order by subject_id, ts desc, id desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m Mark
		if err := rows.Scan(&id, &m.Price, &m.TS); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

func seriesLows(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]float64, error) {
	out := map[string]float64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select subject_id::text, min(price_usd) from price_history where subject_id = any($1::uuid[]) group by subject_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var low float64
		if err := rows.Scan(&id, &low); err != nil {
			return nil, err
		}
		out[id] = low
	}
	return out, rows.Err()
}

// Notes returns subject id to standing note for a portfolio.
func Notes(ctx context.Context, pool *pgxpool.Pool, portfolioID string) (map[string]string, error) {
	out := map[string]string{}
	rows, err := pool.Query(ctx, `select subject_id::text, note from position_note where portfolio_id = $1`, portfolioID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, note string
		if err := rows.Scan(&id, &note); err != nil {
			return nil, err
		}
		out[id] = note
	}
	return out, rows.Err()
}

// SetNote writes the standing note on a position; empty text clears it.
func SetNote(ctx context.Context, pool *pgxpool.Pool, portfolioID, subjectID, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		_, err := pool.Exec(ctx, `delete from position_note where portfolio_id = $1 and subject_id = $2`, portfolioID, subjectID)
		return err
	}
	_, err := pool.Exec(ctx, `insert into position_note (portfolio_id, subject_id, note, updated_at) values ($1, $2, $3, now())
		on conflict (portfolio_id, subject_id) do update set note = excluded.note, updated_at = now()`, portfolioID, subjectID, note)
	return err
}

// RealizedRow is realized P&L for one subject ever held in a portfolio.
type RealizedRow struct {
	SubjectID  string    `json:"subject_id"`
	Ticker     string    `json:"ticker"`
	Realized   float64   `json:"realized"`
	Closed     bool      `json:"closed"`
	AssetType  string    `json:"asset_type"`
	LastChange time.Time `json:"last_change"`
}

// RealizedByTicker is every position ever
// held with a realized figure, closed ones included.
func RealizedByTicker(groups map[Key][]LogRow, info map[string]SubjectInfo) []RealizedRow {
	var out []RealizedRow
	for k, rows := range groups {
		acct := ReplayCosts(rows)
		if math.Abs(acct.Realized) < 1e-9 && acct.Qty > Epsilon {
			continue
		}
		s := info[k.SubjectID]
		out = append(out, RealizedRow{SubjectID: k.SubjectID, Ticker: s.Ticker(), Realized: acct.Realized,
			Closed: acct.Qty <= Epsilon, AssetType: AssetClass(s.Kind), LastChange: rows[len(rows)-1].TS})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ticker < out[j].Ticker })
	return out
}

// Snapshot values one portfolio at the newest marks and stores one
// portfolio_value_history row.
func Snapshot(ctx context.Context, pool *pgxpool.Pool, portfolioID string, ts time.Time) (float64, float64, error) {
	hs, err := Holdings(ctx, pool, portfolioID)
	if err != nil {
		return 0, 0, err
	}
	var value, invested float64
	for _, h := range hs {
		value += h.Value
		invested += h.Invested
	}
	_, err = pool.Exec(ctx, `insert into portfolio_value_history (portfolio_id, total_value, total_invested, ts) values ($1, $2, $3, $4)`, portfolioID, value, invested, ts)
	return value, invested, err
}

// SnapshotAll values every portfolio.
func SnapshotAll(ctx context.Context, pool *pgxpool.Pool, ts time.Time) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, `select id::text from portfolios order by created_at`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	var out []map[string]any
	for _, id := range ids {
		v, inv, err := Snapshot(ctx, pool, id, ts)
		if err != nil {
			return out, err
		}
		out = append(out, map[string]any{"portfolio_id": id, "value": v, "invested": inv})
	}
	return out, nil
}
