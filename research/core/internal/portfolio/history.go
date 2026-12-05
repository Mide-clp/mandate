package portfolio

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Point is one row of the chart series.
type Point struct {
	Date       string  `json:"date"`
	Invested   float64 `json:"invested"`
	Value      float64 `json:"value"`
	PnL        float64 `json:"pnl"`
	PnLPercent float64 `json:"pnlPercent"`
	// Assets and Unlogged are filled only for the by=asset read.
	Assets   []AssetDay `json:"assets,omitempty"`
	Unlogged *Unlogged  `json:"unlogged,omitempty"`
}

// PricePoint is one stored mark collapsed to its UTC day; the reconstruction
// takes the last mark on or before each day.
type PricePoint struct {
	SubjectID string
	Day       string // YYYY-MM-DD
	Price     float64
	TS        time.Time
}

func dayOf(t time.Time) string { return t.UTC().Format("2006-01-02") }

func point(date string, invested, value float64) Point {
	p := Point{Date: date, Invested: invested, Value: value, PnL: value - invested}
	if invested != 0 {
		p.PnLPercent = (value - invested) / invested * 100
	}
	return p
}

// AssetDay is one holding's share of a day on the chart series: what it was
// worth at the last mark on or before that day, and what went into it. PricedOn
// is the day of the mark used; earlier than the point's day means the price was
// carried forward.
type AssetDay struct {
	SubjectID  string  `json:"subjectId"`
	Ticker     string  `json:"ticker"`
	AssetClass string  `json:"assetClass"`
	Qty        float64 `json:"qty"`
	Price      float64 `json:"price"`
	PricedOn   string  `json:"pricedOn"`
	Value      float64 `json:"value"`
	Invested   float64 `json:"invested"`
}

// Unlogged is the part of a stored snapshot the position log does not explain
// (a position since removed from the log, say): the snapshot total less the
// sum of the per asset rows for that day.
type Unlogged struct {
	Value    float64 `json:"value"`
	Invested float64 `json:"invested"`
}

// ReconstructDaily is the pre-snapshot era rebuilt one UTC day at a time
// from the log and the stored marks. The date set is every day that saw a
// log row or a mark on any subject, cut at `until` (a date, exclusive) when
// given.
// classFilter narrows the log to one asset class; "" or "ALL" keeps all.
func ReconstructDaily(groups map[Key][]LogRow, info map[string]SubjectInfo, prices []PricePoint, until string, classFilter string) []Point {
	return reconstruct(groups, info, prices, until, classFilter, nil, false)
}

// ReconstructByAsset is ReconstructDaily with every point carrying its per
// asset rows (largest value first), over the whole log with no cut. extraDays
// adds days to the date set, so every snapshot day has a row of its own.
func ReconstructByAsset(groups map[Key][]LogRow, info map[string]SubjectInfo, prices []PricePoint, classFilter string, extraDays []string) []Point {
	return reconstruct(groups, info, prices, "", classFilter, extraDays, true)
}

func reconstruct(groups map[Key][]LogRow, info map[string]SubjectInfo, prices []PricePoint, until string, classFilter string, extraDays []string, withAssets bool) []Point {
	want := strings.ToLower(strings.TrimSpace(classFilter))
	if want == "all" {
		want = ""
	}
	var events []LogRow
	firstRow := map[string]LogRow{}
	keys := make([]Key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].PortfolioID != keys[j].PortfolioID {
			return keys[i].PortfolioID < keys[j].PortfolioID
		}
		return keys[i].SubjectID < keys[j].SubjectID
	})
	for _, k := range keys {
		rows := groups[k]
		if want != "" && AssetClass(info[k.SubjectID].Kind) != want {
			continue
		}
		events = append(events, rows...)
		if _, ok := firstRow[k.SubjectID]; !ok && len(rows) > 0 {
			firstRow[k.SubjectID] = rows[0]
		}
	}
	if len(events) == 0 {
		return []Point{}
	}
	cut := ""
	if len(until) >= 10 {
		cut = until[:10]
	}
	dates := map[string]bool{}
	for _, r := range events {
		dates[dayOf(r.TS)] = true
	}
	for _, d := range extraDays {
		if len(d) >= 10 {
			dates[d[:10]] = true
		}
	}
	bySubject := map[string][]PricePoint{}
	sortedPrices := make([]PricePoint, len(prices))
	copy(sortedPrices, prices)
	sort.SliceStable(sortedPrices, func(i, j int) bool { return sortedPrices[i].TS.Before(sortedPrices[j].TS) })
	for _, p := range sortedPrices {
		dates[p.Day] = true
		bySubject[p.SubjectID] = append(bySubject[p.SubjectID], p)
	}
	var days []string
	for d := range dates {
		if cut == "" || d < cut {
			days = append(days, d)
		}
	}
	sort.Strings(days)

	byDate := map[string][]LogRow{}
	for _, r := range events {
		d := dayOf(r.TS)
		byDate[d] = append(byDate[d], r)
	}
	qty := map[string]float64{}
	invested := map[string]float64{}
	// next[t] is the index of subject t's first mark after the day being
	// valued; days go oldest first, so each subject's marks are walked once.
	next := map[string]int{}
	var out []Point
	for _, d := range days {
		todays := byDate[d]
		sort.SliceStable(todays, func(i, j int) bool {
			if !todays[i].TS.Equal(todays[j].TS) {
				return todays[i].TS.Before(todays[j].TS)
			}
			return todays[i].ID < todays[j].ID
		})
		for _, r := range todays {
			t := r.SubjectID
			px := 0.0
			if r.PriceUsed != nil {
				px = *r.PriceUsed
			}
			if r.QtyDelta >= 0 {
				if r.ValueDelta != nil {
					invested[t] += *r.ValueDelta
				} else {
					invested[t] += r.QtyDelta * px
				}
			} else {
				avg := 0.0
				if qty[t] > Epsilon {
					avg = invested[t] / qty[t]
				}
				invested[t] += r.QtyDelta * avg
			}
			qty[t] = r.QtyTotal
		}
		total := 0.0
		var assets []AssetDay
		for t, q := range qty {
			marks := bySubject[t]
			i := next[t]
			for i < len(marks) && marks[i].Day <= d {
				i++
			}
			next[t] = i
			if q <= Epsilon {
				continue
			}
			px, on := 0.0, ""
			if i > 0 {
				px, on = marks[i-1].Price, marks[i-1].Day
			} else if f, ok := firstRow[t]; ok {
				if f.PriceUsed != nil {
					px = *f.PriceUsed
				}
				on = dayOf(f.TS)
			}
			total += q * px
			if withAssets {
				s := info[t]
				assets = append(assets, AssetDay{SubjectID: t, Ticker: s.Ticker(), AssetClass: AssetClass(s.Kind),
					Qty: q, Price: px, PricedOn: on, Value: q * px, Invested: invested[t]})
			}
		}
		inv := 0.0
		for _, v := range invested {
			inv += v
		}
		p := point(d, inv, total)
		if withAssets {
			sortAssets(assets)
			p.Assets = assets
			if p.Assets == nil {
				p.Assets = []AssetDay{}
			}
		}
		out = append(out, p)
	}
	if out == nil {
		out = []Point{}
	}
	return out
}

// sortAssets orders a day's rows largest value first, ties by ticker then id,
// so the order is the same on every read.
func sortAssets(a []AssetDay) {
	sort.Slice(a, func(i, j int) bool {
		if a[i].Value != a[j].Value {
			return a[i].Value > a[j].Value
		}
		if a[i].Ticker != a[j].Ticker {
			return a[i].Ticker < a[j].Ticker
		}
		return a[i].SubjectID < a[j].SubjectID
	})
}

// SnapshotRow is one portfolio_value_history row.
type SnapshotRow struct {
	Value    float64
	Invested float64
	TS       time.Time
}

// MergeHistory assembles the value history: the reconstructed
// pre-snapshot era followed by the stored snapshots for the whole book, or
// the full reconstruction when a class filter is on (snapshots are whole
// portfolio).
func MergeHistory(reconstructed []Point, snaps []SnapshotRow, classFilter string) []Point {
	want := strings.ToLower(strings.TrimSpace(classFilter))
	if want != "" && want != "all" {
		return reconstructed
	}
	out := append([]Point{}, reconstructed...)
	for _, s := range snaps {
		out = append(out, point(s.TS.UTC().Format(time.RFC3339), s.Invested, s.Value))
	}
	return out
}

// MergeByAsset is MergeHistory for the by=asset read: the reconstruction
// (built over the whole log by ReconstructByAsset) up to the first snapshot,
// then the last snapshot of each UTC day carrying that day's per asset rows.
// A snapshot total the rows do not add up to keeps its total, and the gap is
// named in Unlogged, so the rows and Unlogged always sum to the point. A class
// filter returns the reconstruction alone, as MergeHistory does.
func MergeByAsset(rec []Point, snaps []SnapshotRow, classFilter string) []Point {
	want := strings.ToLower(strings.TrimSpace(classFilter))
	if (want != "" && want != "all") || len(snaps) == 0 {
		return rec
	}
	first := dayOf(snaps[0].TS)
	byDay := map[string]Point{}
	out := []Point{}
	for _, p := range rec {
		byDay[p.Date] = p
		if p.Date < first {
			out = append(out, p)
		}
	}
	last := map[string]SnapshotRow{}
	var order []string
	for _, s := range snaps {
		d := dayOf(s.TS)
		if _, ok := last[d]; !ok {
			order = append(order, d)
		}
		last[d] = s
	}
	sort.Strings(order)
	for _, d := range order {
		s := last[d]
		p := point(s.TS.UTC().Format(time.RFC3339), s.Invested, s.Value)
		r, ok := byDay[d]
		p.Assets = []AssetDay{}
		if ok {
			p.Assets = r.Assets
		}
		var sv, si float64
		for _, a := range p.Assets {
			sv += a.Value
			si += a.Invested
		}
		if gv, gi := s.Value-sv, s.Invested-si; math.Abs(gv) >= 0.005 || math.Abs(gi) >= 0.005 {
			p.Unlogged = &Unlogged{Value: gv, Invested: gi}
		}
		out = append(out, p)
	}
	return out
}

// DailyPrices reads every stored mark collapsed to the last of each subject's
// day, the input ReconstructDaily expects.
func DailyPrices(ctx context.Context, pool *pgxpool.Pool) ([]PricePoint, error) {
	rows, err := pool.Query(ctx, `select distinct on (subject_id, (ts at time zone 'utc')::date) subject_id::text, price_usd, ts
		from price_history order by subject_id, (ts at time zone 'utc')::date, ts desc, id desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PricePoint
	for rows.Next() {
		var p PricePoint
		if err := rows.Scan(&p.SubjectID, &p.Price, &p.TS); err != nil {
			return nil, err
		}
		p.Day = dayOf(p.TS)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ValueHistory is the chart series for one portfolio.
func ValueHistory(ctx context.Context, pool *pgxpool.Pool, portfolioID, classFilter string) ([]Point, error) {
	return valueHistory(ctx, pool, portfolioID, classFilter, false)
}

// ValueHistoryByAsset is the chart series with each day's per asset rows: one
// point per UTC day (see MergeByAsset), read with the same queries as the plain series.
func ValueHistoryByAsset(ctx context.Context, pool *pgxpool.Pool, portfolioID, classFilter string) ([]Point, error) {
	return valueHistory(ctx, pool, portfolioID, classFilter, true)
}

func valueHistory(ctx context.Context, pool *pgxpool.Pool, portfolioID, classFilter string, byAsset bool) ([]Point, error) {
	snapRows, err := pool.Query(ctx, `select total_value, total_invested, ts from portfolio_value_history where portfolio_id = $1 order by ts`, portfolioID)
	if err != nil {
		return nil, err
	}
	var snaps []SnapshotRow
	for snapRows.Next() {
		var s SnapshotRow
		if err := snapRows.Scan(&s.Value, &s.Invested, &s.TS); err != nil {
			snapRows.Close()
			return nil, err
		}
		snaps = append(snaps, s)
	}
	snapRows.Close()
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
	prices, err := DailyPrices(ctx, pool)
	if err != nil {
		return nil, err
	}
	if byAsset {
		extra := make([]string, 0, len(snaps))
		for _, sn := range snaps {
			extra = append(extra, dayOf(sn.TS))
		}
		return MergeByAsset(ReconstructByAsset(groups, info, prices, classFilter, extra), snaps, classFilter), nil
	}
	until := ""
	want := strings.ToLower(strings.TrimSpace(classFilter))
	if len(snaps) > 0 && (want == "" || want == "all") {
		until = dayOf(snaps[0].TS)
	}
	rec := ReconstructDaily(groups, info, prices, until, classFilter)
	return MergeHistory(rec, snaps, classFilter), nil
}
