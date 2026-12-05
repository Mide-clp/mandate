package portfolio

// The asset page's position: what you hold of one asset across every book,
// and what that holding was worth day by day (the value held over time, not
// just the asset's price). The figures come from the same replay as /api/portfolio/holdings
// and the same per asset reconstruction as /api/portfolio/history?by=asset,
// read for one subject only, so the page never downloads a whole book.

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// BookPosition is one book's part of the asset.
type BookPosition struct {
	PortfolioID string     `json:"portfolio_id"`
	Book        string     `json:"book"`
	Qty         float64    `json:"qty"`
	AvgCost     float64    `json:"avg_cost"`
	Invested    float64    `json:"invested"`
	Value       float64    `json:"value"`
	PnL         float64    `json:"pnl"`
	PnLPct      *float64   `json:"pnl_pct"`
	Realized    float64    `json:"realized"`
	Weight      *float64   `json:"weight"` // of the book's value, 0 to 1
	OpenedAt    *time.Time `json:"opened_at"`
	LockedAt    *time.Time `json:"locked_at"`
	LockState   string     `json:"lock_state,omitempty"`
}

// PositionTrade is one quantity change: a buy or a sell, with the price used.
type PositionTrade struct {
	At          time.Time `json:"at"`
	Day         string    `json:"day"`
	PortfolioID string    `json:"portfolio_id"`
	Book        string    `json:"book"`
	Side        string    `json:"side"` // buy or sell
	QtyDelta    float64   `json:"qty_delta"`
	QtyTotal    float64   `json:"qty_total"`
	Price       *float64  `json:"price"`
}

// PositionBookDay is one book's share of a day.
type PositionBookDay struct {
	PortfolioID string  `json:"portfolio_id"`
	Qty         float64 `json:"qty"`
	Value       float64 `json:"value"`
	Invested    float64 `json:"invested"`
}

// PositionDay is one day of the value held: quantity times the last price on
// or before the day, and what was put in. PricedOn earlier than Day means the
// price was carried forward.
type PositionDay struct {
	Day      string            `json:"day"`
	Qty      float64           `json:"qty"`
	Price    float64           `json:"price"`
	PricedOn string            `json:"priced_on"`
	Value    float64           `json:"value"`
	Invested float64           `json:"invested"`
	PnL      float64           `json:"pnl"`
	Books    []PositionBookDay `json:"books"`
}

// AssetPosition is the whole answer: Held says whether any book holds it now.
type AssetPosition struct {
	SubjectID string          `json:"subject_id"`
	Held      bool            `json:"held"`
	Qty       float64         `json:"qty"`
	AvgCost   float64         `json:"avg_cost"`
	Invested  float64         `json:"invested"`
	Value     float64         `json:"value"`
	PnL       float64         `json:"pnl"`
	PnLPct    *float64        `json:"pnl_pct"`
	Realized  float64         `json:"realized"`
	Price     *float64        `json:"price"`
	PriceAsOf *time.Time      `json:"price_as_of"`
	OpenedAt  *time.Time      `json:"opened_at"`
	DaysHeld  *int            `json:"days_held"`
	Books     []BookPosition  `json:"books"`
	Trades    []PositionTrade `json:"trades"`
	History   []PositionDay   `json:"history"`
	// ExitPlan is the take-profit levels set on the asset, as stored.
	ExitPlan any `json:"exit_plan"`
}

func pct(num, den float64) *float64 {
	if den == 0 {
		return nil
	}
	v := num / den * 100
	return &v
}

// ReadAssetPosition reads one subject's position across every book. A
// subject never logged in any book comes back with Held false and empty
// lists.
func ReadAssetPosition(ctx context.Context, pool *pgxpool.Pool, subjectID string, now time.Time) (AssetPosition, error) {
	out := AssetPosition{SubjectID: subjectID, Books: []BookPosition{}, Trades: []PositionTrade{}, History: []PositionDay{}}
	if !uuidRe.MatchString(subjectID) {
		return out, nil
	}
	rows, err := loadRows(ctx, pool, selectLog+` where subject_id = $1 order by ts, id`, subjectID)
	if err != nil {
		return out, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	names := map[string]string{}
	nr, err := pool.Query(ctx, `select id::text, name from portfolios`)
	if err != nil {
		return out, err
	}
	for nr.Next() {
		var id, name string
		if err := nr.Scan(&id, &name); err != nil {
			nr.Close()
			return out, err
		}
		names[id] = name
	}
	nr.Close()
	info, err := SubjectInfos(ctx, pool, []string{subjectID})
	if err != nil {
		return out, err
	}
	out.ExitPlan = parseMeta(info[subjectID].Meta).ExitLadder

	groups := Group(rows)
	var bookIDs []string
	for k := range groups {
		bookIDs = append(bookIDs, k.PortfolioID)
	}
	sort.Strings(bookIDs)

	// Today's figures per book, from the book's own holdings read (so the
	// value, the weight and the locked thesis are the book page's).
	for _, pid := range bookIDs {
		k := Key{PortfolioID: pid, SubjectID: subjectID}
		acct := ReplayCosts(groups[k])
		if acct.Qty <= Epsilon {
			out.Realized += acct.Realized
			continue
		}
		hs, err := Holdings(ctx, pool, pid)
		if err != nil {
			return out, err
		}
		total := 0.0
		var mine *Holding
		for i := range hs {
			total += hs[i].Value
			if hs[i].SubjectID == subjectID {
				mine = &hs[i]
			}
		}
		if mine == nil {
			continue
		}
		b := BookPosition{PortfolioID: pid, Book: names[pid], Qty: mine.Qty, AvgCost: mine.AvgPrice, Invested: mine.Invested,
			Value: mine.Value, PnL: mine.PnL, PnLPct: pct(mine.PnL, mine.Invested), Realized: mine.RealizedPnL}
		if total > 0 {
			w := mine.Value / total
			b.Weight = &w
		}
		b.OpenedAt = openedAt(groups[k])
		if mine.TradeThesis != nil {
			t := mine.TradeThesis.LockedAt
			b.LockedAt, b.LockState = &t, mine.TradeThesis.State
		}
		out.Books = append(out.Books, b)
		out.Qty += b.Qty
		out.Invested += b.Invested
		out.Value += b.Value
		out.Realized += b.Realized
		if mine.CurrentPrice > 0 {
			p := mine.CurrentPrice
			out.Price = &p
			out.PriceAsOf = mine.PriceAsOf
		}
		if b.OpenedAt != nil && (out.OpenedAt == nil || b.OpenedAt.Before(*out.OpenedAt)) {
			out.OpenedAt = b.OpenedAt
		}
	}
	out.Held = out.Qty > Epsilon
	if out.Held {
		out.PnL = out.Value - out.Invested
		out.PnLPct = pct(out.PnL, out.Invested)
		out.AvgCost = out.Invested / out.Qty
		if out.OpenedAt != nil {
			d := int(now.Sub(*out.OpenedAt).Hours() / 24)
			out.DaysHeld = &d
		}
	}

	for _, r := range rows {
		side := "buy"
		if r.QtyDelta < 0 {
			side = "sell"
		}
		if r.QtyDelta == 0 {
			continue
		}
		out.Trades = append(out.Trades, PositionTrade{At: r.TS, Day: dayOf(r.TS), PortfolioID: r.PortfolioID, Book: names[r.PortfolioID],
			Side: side, QtyDelta: r.QtyDelta, QtyTotal: r.QtyTotal, Price: r.PriceUsed})
	}

	prices, err := subjectDailyPrices(ctx, pool, subjectID)
	if err != nil {
		return out, err
	}
	out.History = PositionHistory(groups, info, prices, bookIDs)
	return out, nil
}

// openedAt is when the position last went from nothing to something.
func openedAt(rows []LogRow) *time.Time {
	var at *time.Time
	prev := 0.0
	for i := range rows {
		if prev <= Epsilon && rows[i].QtyTotal > Epsilon {
			t := rows[i].TS
			at = &t
		}
		prev = rows[i].QtyTotal
	}
	return at
}

// PositionHistory sums one subject's per asset rows over its books, one row
// per day from its first log row. A book with no row on a day (another
// book's trade day) carries its last quantity and what went in, valued at
// the day's price.
func PositionHistory(groups map[Key][]LogRow, info map[string]SubjectInfo, prices []PricePoint, bookIDs []string) []PositionDay {
	type state struct {
		qty, invested float64
		seen          bool
	}
	perBook := map[string]map[string]AssetDay{}
	days := map[string]bool{}
	for _, pid := range bookIDs {
		g := map[Key][]LogRow{}
		for k, rs := range groups {
			if k.PortfolioID == pid {
				g[k] = rs
			}
		}
		m := map[string]AssetDay{}
		for _, p := range ReconstructByAsset(g, info, prices, "", nil) {
			days[p.Date] = true
			// a day with no row is a day the book held none: before its first
			// buy, or after it sold out (Qty stays 0)
			ad := AssetDay{}
			for _, a := range p.Assets {
				ad = a
			}
			m[p.Date] = ad
		}
		perBook[pid] = m
	}
	var order []string
	for d := range days {
		order = append(order, d)
	}
	sort.Strings(order)
	last := map[string]*state{}
	out := []PositionDay{}
	lastPx, lastOn := 0.0, ""
	for _, d := range order {
		day := PositionDay{Day: d, Books: []PositionBookDay{}}
		px, on := lastPx, lastOn
		for _, pid := range bookIDs {
			if a, ok := perBook[pid][d]; ok && a.PricedOn != "" && a.PricedOn >= on {
				px, on = a.Price, a.PricedOn
			}
		}
		for _, p := range prices {
			if p.Day <= d && p.Day >= on {
				px, on = p.Price, p.Day
			}
		}
		for _, pid := range bookIDs {
			st := last[pid]
			if st == nil {
				st = &state{}
				last[pid] = st
			}
			if a, ok := perBook[pid][d]; ok && a.Qty > Epsilon {
				st.qty, st.invested, st.seen = a.Qty, a.Invested, true
			} else if ok && st.seen {
				st.qty, st.invested = 0, 0
			}
			if !st.seen {
				continue
			}
			v := st.qty * px
			day.Books = append(day.Books, PositionBookDay{PortfolioID: pid, Qty: st.qty, Value: v, Invested: st.invested})
			day.Qty += st.qty
			day.Value += v
			day.Invested += st.invested
		}
		if len(day.Books) == 0 {
			continue
		}
		day.Price, day.PricedOn = px, on
		day.PnL = day.Value - day.Invested
		lastPx, lastOn = px, on
		out = append(out, day)
	}
	return out
}

func subjectDailyPrices(ctx context.Context, pool *pgxpool.Pool, subjectID string) ([]PricePoint, error) {
	rows, err := pool.Query(ctx, `select distinct on ((ts at time zone 'utc')::date) subject_id::text, price_usd, ts
		from price_history where subject_id = $1 order by (ts at time zone 'utc')::date, ts desc, id desc`, subjectID)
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

func (a *api) assetPosition(w http.ResponseWriter, r *http.Request) {
	out, err := ReadAssetPosition(r.Context(), a.pool, r.PathValue("id"), time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
