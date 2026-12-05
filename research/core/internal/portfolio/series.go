package portfolio

// Stored price series for the console's lines: one subject with an optional
// daily roll-up, a start and a point limit (GET
// /api/portfolio/price-history/{subject}), and a whole watchlist in one call
// (GET /api/watchlists/{id}/history), each item from the day it was added.

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// maxPoints bounds ?points= so a single call cannot ask for an unbounded
// response by accident; with no ?points= the full series is returned, as
// before, for the callers that want it.
const maxPoints = 2000

// SeriesPoint is one stored price, in the shape the endpoint always had.
type SeriesPoint struct {
	Price     float64   `json:"price_value"`
	Liquidity *float64  `json:"liquidity_usd"`
	Source    string    `json:"source"`
	TS        time.Time `json:"timestamp"`
}

// HistoryQuery narrows a series: Rollup "day" keeps the last price of each
// UTC day; Since drops earlier points; Points thins evenly to at most that
// many, the first and last always kept (0 means no limit).
type HistoryQuery struct {
	Rollup string
	Since  *time.Time
	Points int
}

func parseHistoryQuery(v url.Values) (HistoryQuery, error) {
	var q HistoryQuery
	switch v.Get("rollup") {
	case "", "none":
	case "day", "daily":
		q.Rollup = "day"
	default:
		return q, fmt.Errorf("rollup must be day or left out")
	}
	if raw := v.Get("points"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 2 || n > maxPoints {
			return q, fmt.Errorf("points must be a whole number from 2 to %d", maxPoints)
		}
		q.Points = n
	}
	if raw := v.Get("since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			if t, err = time.Parse("2006-01-02", raw); err != nil {
				return q, fmt.Errorf("since must be a date (2026-01-31) or an RFC 3339 time")
			}
		}
		q.Since = &t
	}
	return q, nil
}

// Thin samples at most n points evenly, keeping the first and the last.
func Thin[T any](xs []T, n int) []T {
	if n <= 0 || len(xs) <= n {
		return xs
	}
	if n == 1 {
		return xs[len(xs)-1:]
	}
	out := make([]T, n)
	step := float64(len(xs)-1) / float64(n-1)
	for i := range out {
		out[i] = xs[int(float64(i)*step+0.5)]
	}
	return out
}

// RollupDay keeps the last point of each UTC day; the input is oldest first.
func RollupDay(xs []SeriesPoint) []SeriesPoint {
	out := make([]SeriesPoint, 0, len(xs))
	for _, p := range xs {
		if n := len(out); n > 0 && dayOf(out[n-1].TS) == dayOf(p.TS) {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

// PriceSeries reads one subject's stored prices, oldest first, shaped by q.
func PriceSeries(ctx context.Context, pool *pgxpool.Pool, subjectID string, q HistoryQuery) ([]SeriesPoint, error) {
	rows, err := pool.Query(ctx, `select price_usd, liquidity_usd, source, ts from price_history
		where subject_id = $1 and ($2::timestamptz is null or ts >= $2) order by ts, id`, subjectID, q.Since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SeriesPoint{}
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.Price, &p.Liquidity, &p.Source, &p.TS); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if q.Rollup == "day" {
		out = RollupDay(out)
	}
	return Thin(out, q.Points), nil
}

// HistoryPoint is the compact point the batched watchlist history sends.
type HistoryPoint struct {
	TS    time.Time `json:"timestamp"`
	Price float64   `json:"price_value"`
}

// SinceAdded is one item's line: the stored prices from the day it was added
// (all of them when fewer than two are that recent, so a coin added today
// still draws), thinned to n.
func SinceAdded(all []HistoryPoint, added time.Time, n int) []HistoryPoint {
	recent := make([]HistoryPoint, 0, len(all))
	for _, p := range all {
		if !p.TS.Before(added) {
			recent = append(recent, p)
		}
	}
	use := recent
	if len(recent) < 2 {
		use = all
	}
	return Thin(use, n)
}

// WatchlistHistory is every item's line on one list, keyed by item id.
func WatchlistHistory(ctx context.Context, pool *pgxpool.Pool, watchlistID string, n int) (map[string][]HistoryPoint, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `select exists(select 1 from watchlists where id::text = $1)`, watchlistID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}
	items, err := pool.Query(ctx, `select id::text, subject_id::text, added_at from watchlist_items where watchlist_id = $1`, watchlistID)
	if err != nil {
		return nil, err
	}
	type it struct {
		id, subject string
		added       time.Time
	}
	var list []it
	subjects := []string{}
	for items.Next() {
		var x it
		if err := items.Scan(&x.id, &x.subject, &x.added); err != nil {
			items.Close()
			return nil, err
		}
		list = append(list, x)
		subjects = append(subjects, x.subject)
	}
	items.Close()
	out := map[string][]HistoryPoint{}
	if len(list) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `select subject_id::text, ts, price_usd from price_history
		where subject_id = any($1::uuid[]) and price_usd > 0 order by subject_id, ts, id`, subjects)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	by := map[string][]HistoryPoint{}
	for rows.Next() {
		var sid string
		var p HistoryPoint
		if err := rows.Scan(&sid, &p.TS, &p.Price); err != nil {
			return nil, err
		}
		by[sid] = append(by[sid], p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, x := range list {
		pts := SinceAdded(by[x.subject], x.added, n)
		if pts == nil {
			pts = []HistoryPoint{}
		}
		out[x.id] = pts
	}
	return out, nil
}
