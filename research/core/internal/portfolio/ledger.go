// Package portfolio is the operator's manual book and watchlists: the append
// only position log, its average cost replay, holdings valued at the newest mark, the
// value history series, analytics, watchlist CRUD and the HTTP API for all of
// it. The trading service owns the paper and live positions it manages; this
// package owns what the operator logs by hand.
package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// Epsilon is the quantity below which a position counts as closed.
const Epsilon = 1e-12

// LogRow is one position_log row.
type LogRow struct {
	ID          int64     `json:"id"`
	PortfolioID string    `json:"portfolio_id"`
	SubjectID   string    `json:"subject_id"`
	Ticker      string    `json:"ticker"`
	QtyTotal    float64   `json:"qty_total"`
	QtyDelta    float64   `json:"qty_delta"`
	PriceUsed   *float64  `json:"price_used"`
	ValueDelta  *float64  `json:"value_delta"`
	Source      string    `json:"source"`
	Note        string    `json:"note"`
	TS          time.Time `json:"ts"`
}

// Account is the replay result for one (portfolio, subject).
type Account struct {
	Qty      float64 `json:"qty"`
	Invested float64 `json:"invested"`
	Realized float64 `json:"realized"`
}

// ReplayCosts is the average cost replay over one position's ordered log
// rows: an add
// books its value_delta (or qty times price) into invested; a trim releases
// the average cost of the units sold and books the difference against the
// trim price as realized; the running quantity is whatever the row says it
// is after the change. Invested never goes negative.
func ReplayCosts(rows []LogRow) Account {
	var qty, invested, realized float64
	for _, r := range rows {
		d := r.QtyDelta
		px := 0.0
		if r.PriceUsed != nil {
			px = *r.PriceUsed
		}
		if d >= 0 {
			if r.ValueDelta != nil {
				invested += *r.ValueDelta
			} else {
				invested += d * px
			}
		} else {
			avg := 0.0
			if qty > Epsilon {
				avg = invested / qty
			}
			invested += d * avg
			realized += (-d) * (px - avg)
		}
		qty = r.QtyTotal
	}
	return Account{Qty: qty, Invested: math.Max(invested, 0), Realized: realized}
}

// Key identifies one position.
type Key struct {
	PortfolioID string
	SubjectID   string
}

// Group orders rows by (ts, id) and buckets them per position, the shape
// every replay reads.
func Group(rows []LogRow) map[Key][]LogRow {
	sorted := make([]LogRow, len(rows))
	copy(sorted, rows)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].TS.Equal(sorted[j].TS) {
			return sorted[i].TS.Before(sorted[j].TS)
		}
		return sorted[i].ID < sorted[j].ID
	})
	out := map[Key][]LogRow{}
	for _, r := range sorted {
		k := Key{r.PortfolioID, r.SubjectID}
		out[k] = append(out[k], r)
	}
	return out
}

// LogInput is what a quantity change arrives as. Exactly one of QtyTotal and
// QtyDelta is set; the other is derived from the previous row.
type LogInput struct {
	PortfolioID      string
	SubjectID        string
	QtyTotal         *float64
	QtyDelta         *float64
	Price            float64
	Source           string // manual, policy, exit; migrated is reserved for the migration script
	Note             string
	TS               *time.Time
	PolicyDecisionID *string
}

// LogResult is the stored row plus what the transaction did around it.
type LogResult struct {
	Entry         LogRow         `json:"entry"`
	Position      Position       `json:"position"`
	Opened        bool           `json:"opened"`
	Exited        bool           `json:"exited"`
	AdoptedThesis *AdoptedThesis `json:"adopted_thesis,omitempty"`
	// LockID is the trade thesis locked as the position opened ("" when
	// there was no thesis to lock).
	LockID        string `json:"lock_id,omitempty"`
	RetroJobID    string `json:"retro_job_id,omitempty"`
	SubjectStatus string `json:"subject_status"`
	PromotedLists int    `json:"promoted_lists"`
}

// Position is one portfolio_positions row.
type Position struct {
	PortfolioID string     `json:"portfolio_id"`
	SubjectID   string     `json:"subject_id"`
	Qty         float64    `json:"qty"`
	AvgCost     float64    `json:"avg_cost"`
	Invested    float64    `json:"invested"`
	Realized    float64    `json:"realized"`
	Status      string     `json:"status"`
	OpenedAt    *time.Time `json:"opened_at"`
	ClosedAt    *time.Time `json:"closed_at"`
	LastChange  *time.Time `json:"last_change"`
}

// AdoptedThesis is the standing thesis re-pointed at the portfolio on promotion.
type AdoptedThesis struct {
	ThesisID  string    `json:"thesis_id"`
	Headline  string    `json:"headline"`
	Stance    string    `json:"stance"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	// ErrNegative is returned when a change would take the holding below zero.
	ErrNegative = errors.New("resulting holding would be negative")
	// ErrNoQuantity is returned when neither a total nor a delta was given.
	ErrNoQuantity = errors.New("provide qty_total or qty_delta")
)

func loadRows(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, sql string, args ...any) ([]LogRow, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogRow
	for rows.Next() {
		var r LogRow
		var note *string
		if err := rows.Scan(&r.ID, &r.PortfolioID, &r.SubjectID, &r.QtyTotal, &r.QtyDelta, &r.PriceUsed, &r.ValueDelta, &r.Source, &note, &r.TS); err != nil {
			return nil, err
		}
		if note != nil {
			r.Note = *note
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const selectLog = `select id, portfolio_id::text, subject_id::text, qty_total::float8, qty_delta::float8,
	price_used::float8, value_delta::float8, source, note, ts from position_log`

// InsertLog appends one quantity change and, in the same transaction,
// rewrites the position cache, promotes the subject when the position opens
// (status position, standing thesis adopted, watchlist rows stamped) and
// retires it when the quantity reaches zero (status exited, thesis closed, a
// retro job enqueued).
func InsertLog(ctx context.Context, pool *pgxpool.Pool, in LogInput) (*LogResult, error) {
	if in.QtyTotal == nil && in.QtyDelta == nil {
		return nil, ErrNoQuantity
	}
	if in.Source == "" {
		in.Source = "manual"
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Serialise writers on the portfolio so two concurrent logs cannot both
	// read the same previous total.
	var exists bool
	if err := tx.QueryRow(ctx, `select true from portfolios where id = $1 for update`, in.PortfolioID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("portfolio %s does not exist", in.PortfolioID)
		}
		return nil, err
	}
	prior, err := loadRows(ctx, tx, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts, id`, in.PortfolioID, in.SubjectID)
	if err != nil {
		return nil, err
	}
	prevQty := 0.0
	if len(prior) > 0 {
		prevQty = prior[len(prior)-1].QtyTotal
	}
	var total, delta float64
	if in.QtyTotal == nil {
		delta = *in.QtyDelta
		total = prevQty + delta
	} else {
		total = *in.QtyTotal
		delta = total - prevQty
	}
	if total < 0 {
		return nil, ErrNegative
	}
	ts := time.Now().UTC()
	if in.TS != nil {
		ts = in.TS.UTC()
	}
	value := delta * in.Price
	entry := LogRow{PortfolioID: in.PortfolioID, SubjectID: in.SubjectID, QtyTotal: total, QtyDelta: delta,
		PriceUsed: &in.Price, ValueDelta: &value, Source: in.Source, Note: in.Note, TS: ts}
	if err := tx.QueryRow(ctx, `insert into position_log (portfolio_id, subject_id, qty_total, qty_delta, price_used, value_delta, source, note, ts, policy_decision_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) returning id`,
		in.PortfolioID, in.SubjectID, total, delta, in.Price, value, in.Source, in.Note, ts, in.PolicyDecisionID).Scan(&entry.ID); err != nil {
		return nil, err
	}
	all := append(prior, entry)
	pos, err := writePositionCache(ctx, tx, in.PortfolioID, in.SubjectID, all)
	if err != nil {
		return nil, err
	}
	res := &LogResult{Entry: entry, Position: *pos}
	opened := prevQty <= Epsilon && total > Epsilon
	exited := prevQty > Epsilon && total <= Epsilon
	var status, name string
	if err := tx.QueryRow(ctx, `select status, coalesce(symbol, name, identifier, '') from subjects where id = $1`, in.SubjectID).Scan(&status, &name); err != nil {
		return nil, fmt.Errorf("subject %s: %w", in.SubjectID, err)
	}
	res.SubjectStatus = status
	if opened {
		res.Opened = true
		if status != "position" {
			if _, err := tx.Exec(ctx, `update subjects set status = 'position', updated_at = now() where id = $1`, in.SubjectID); err != nil {
				return nil, err
			}
			_, _ = tx.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, $2, 'position', 'position opened', 'portfolio')`, in.SubjectID, status)
			res.SubjectStatus = "position"
		}
		adopted, err := adoptThesis(ctx, tx, in.PortfolioID, in.SubjectID)
		if err != nil {
			return nil, err
		}
		res.AdoptedThesis = adopted
		// The trade's thesis: the asset's current one, locked as it opens.
		if res.LockID, err = LockOnOpen(ctx, tx, in.PortfolioID, in.SubjectID); err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `update watchlist_items set promoted_at = coalesce(promoted_at, now()) where subject_id = $1`, in.SubjectID)
		if err != nil {
			return nil, err
		}
		res.PromotedLists = int(tag.RowsAffected())
	}
	if exited {
		res.Exited = true
		if _, err := tx.Exec(ctx, `update subjects set status = 'exited', updated_at = now() where id = $1`, in.SubjectID); err != nil {
			return nil, err
		}
		_, _ = tx.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor) values ($1, $2, 'exited', 'position closed', 'portfolio')`, in.SubjectID, status)
		res.SubjectStatus = "exited"
		if _, err := releaseLock(ctx, tx, in.PortfolioID, in.SubjectID, "position closed", nil); err != nil {
			return nil, err
		}
		jobID, err := closeOnExit(ctx, tx, in.PortfolioID, in.SubjectID, name, all, *pos)
		if err != nil {
			return nil, err
		}
		res.RetroJobID = jobID
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if opened {
		events.EmitAs(ctx, pool, events.ActorYou, events.Promoted, "subject.status", "subject", in.SubjectID,
			map[string]any{"from": status, "to": "position", "subject": name, "stage": "position", "portfolio_id": in.PortfolioID,
				"qty": total, "price": in.Price, "actor": "console"})
	}
	if exited {
		events.EmitAs(ctx, pool, events.ActorYou, events.Vetoed, "subject.status", "subject", in.SubjectID,
			map[string]any{"from": status, "to": "exited", "subject": name, "stage": "exited", "portfolio_id": in.PortfolioID,
				"realized": pos.Realized, "actor": "console"})
	}
	return res, nil
}

// writePositionCache replays the rows and upserts portfolio_positions.
func writePositionCache(ctx context.Context, tx pgx.Tx, portfolioID, subjectID string, rows []LogRow) (*Position, error) {
	if len(rows) == 0 {
		if _, err := tx.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1 and subject_id = $2`, portfolioID, subjectID); err != nil {
			return nil, err
		}
		return &Position{PortfolioID: portfolioID, SubjectID: subjectID, Status: "closed"}, nil
	}
	acct := ReplayCosts(rows)
	pos := Position{PortfolioID: portfolioID, SubjectID: subjectID, Qty: acct.Qty, Invested: acct.Invested, Realized: acct.Realized, Status: "closed"}
	if acct.Qty > Epsilon {
		pos.Status = "open"
		pos.AvgCost = acct.Invested / acct.Qty
	}
	// opened_at is the first row of the current open streak; closed_at the
	// row that took the quantity to zero.
	var opened, closed *time.Time
	for _, r := range rows {
		t := r.TS
		if opened == nil && r.QtyTotal > Epsilon {
			opened = &t
		}
		if r.QtyTotal <= Epsilon {
			closed = &t
			opened = nil
		}
	}
	if pos.Status == "open" {
		closed = nil
	}
	last := rows[len(rows)-1].TS
	pos.OpenedAt, pos.ClosedAt, pos.LastChange = opened, closed, &last
	_, err := tx.Exec(ctx, `insert into portfolio_positions (portfolio_id, subject_id, qty, avg_cost, invested, realized, status, opened_at, closed_at, last_change)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		on conflict (portfolio_id, subject_id) do update set qty = excluded.qty, avg_cost = excluded.avg_cost, invested = excluded.invested,
		realized = excluded.realized, status = excluded.status, opened_at = excluded.opened_at, closed_at = excluded.closed_at, last_change = excluded.last_change`,
		portfolioID, subjectID, pos.Qty, nullIfZero(pos.AvgCost), pos.Invested, pos.Realized, pos.Status, pos.OpenedAt, pos.ClosedAt, pos.LastChange)
	return &pos, err
}

func nullIfZero(f float64) *float64 {
	if f == 0 {
		return nil
	}
	return &f
}

// adoptThesis adopts a watchlist thesis: a thesis
// written before the buy (portfolio_id null) moves onto the portfolio that
// now holds the subject, unless that portfolio already has an active one.
func adoptThesis(ctx context.Context, tx pgx.Tx, portfolioID, subjectID string) (*AdoptedThesis, error) {
	var existing bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from thesis where subject_id = $1 and portfolio_id = $2 and status = 'active')`, subjectID, portfolioID).Scan(&existing); err != nil {
		return nil, err
	}
	if existing {
		return nil, nil
	}
	var a AdoptedThesis
	err := tx.QueryRow(ctx, `select id::text, headline, stance, created_at from thesis where subject_id = $1 and portfolio_id is null and status = 'active' order by version desc limit 1`, subjectID).
		Scan(&a.ThesisID, &a.Headline, &a.Stance, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update thesis set portfolio_id = $1 where id = $2`, portfolioID, a.ThesisID); err != nil {
		return nil, err
	}
	detail, _ := json.Marshal(map[string]any{"from": "watchlist", "portfolio_id": portfolioID, "subject_id": subjectID,
		"note": "written before the position was opened"})
	if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'adopted', $2)`, a.ThesisID, detail); err != nil {
		return nil, err
	}
	return &a, nil
}

// closeOnExit retires the thesis and enqueues the retro job when a log row
// takes the quantity to zero. The retro consumer is another deep dive; this
// guarantees the row.
func closeOnExit(ctx context.Context, tx pgx.Tx, portfolioID, subjectID, name string, rows []LogRow, pos Position) (string, error) {
	var thesisID *string
	var predicates []map[string]any
	err := tx.QueryRow(ctx, `select id::text from thesis where subject_id = $1 and portfolio_id = $2 and status in ('active', 'broken', 'proposed') order by version desc limit 1`, subjectID, portfolioID).Scan(&thesisID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if thesisID != nil {
		prows, err := tx.Query(ctx, `select predicate_id, state, severity, trip_count from thesis_predicate where thesis_id = $1 order by id`, *thesisID)
		if err != nil {
			return "", err
		}
		for prows.Next() {
			var pid, state, sev string
			var trips int
			if prows.Scan(&pid, &state, &sev, &trips) == nil {
				predicates = append(predicates, map[string]any{"predicate_id": pid, "state": state, "severity": sev, "trip_count": trips})
			}
		}
		prows.Close()
		if _, err := tx.Exec(ctx, `update thesis set status = 'closed', superseded_at = now(), supersede_reason = 'position exited' where id = $1`, *thesisID); err != nil {
			return "", err
		}
		detail, _ := json.Marshal(map[string]any{"reason": "position exited", "portfolio_id": portfolioID, "realized": pos.Realized})
		if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'closed', $2)`, *thesisID, detail); err != nil {
			return "", err
		}
	}
	subject := retroPayload(subjectID, name, portfolioID, lastStreak(rows), pos.Realized, thesisID, predicates)
	b, _ := json.Marshal(subject)
	var jobID string
	if err := tx.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id) values ('retro', $1, 1, $2) returning id::text`, b, subjectID).Scan(&jobID); err != nil {
		return "", err
	}
	return jobID, nil
}

// lastStreak is the rows of the holding that closed last: everything after
// the previous time the quantity stood at zero.
func lastStreak(rows []LogRow) []LogRow {
	for i := len(rows) - 2; i >= 0; i-- {
		if rows[i].QtyTotal <= Epsilon {
			return rows[i+1:]
		}
	}
	return rows
}

// retroPayload is the retro job's subject for a closed streak: entry and
// exit averages, the hold, and the thesis it closed on (worker/retro.py).
// ok is false when the streak has no priced buy and sell to grade.
func retroPayload(subjectID, name, portfolioID string, rows []LogRow, realized float64, thesisID *string, predicates []map[string]any) map[string]any {
	var buyQty, buyValue, sellQty, sellValue float64
	var first time.Time
	for _, r := range rows {
		px := 0.0
		if r.PriceUsed != nil {
			px = *r.PriceUsed
		}
		if r.QtyDelta > 0 {
			if buyQty == 0 {
				first = r.TS
			}
			buyQty += r.QtyDelta
			buyValue += r.QtyDelta * px
		} else if r.QtyDelta < 0 {
			sellQty += -r.QtyDelta
			sellValue += -r.QtyDelta * px
		}
	}
	last := time.Time{}
	if len(rows) > 0 {
		last = rows[len(rows)-1].TS
	}
	if first.IsZero() {
		first = last
	}
	return map[string]any{
		"kind": "retro", "subject_id": subjectID, "name": name, "portfolio_id": portfolioID,
		"entry_avg": safeDiv(buyValue, buyQty), "exit_avg": safeDiv(sellValue, sellQty),
		"realized": realized, "hold_days": last.Sub(first).Hours() / 24, "opened_at": first, "closed_at": last,
		"thesis_id": thesisID, "predicate_states": predicates,
	}
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

// RebuildPosition recomputes the cache for one position from its log.
func RebuildPosition(ctx context.Context, pool *pgxpool.Pool, portfolioID, subjectID string) (*Position, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := loadRows(ctx, tx, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts, id`, portfolioID, subjectID)
	if err != nil {
		return nil, err
	}
	pos, err := writePositionCache(ctx, tx, portfolioID, subjectID, rows)
	if err != nil {
		return nil, err
	}
	return pos, tx.Commit(ctx)
}

// RebuildAll rewrites every portfolio_positions row from the log, for the
// migration and for repair.
func RebuildAll(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := loadRows(ctx, pool, selectLog+` order by ts, id`)
	if err != nil {
		return 0, err
	}
	n := 0
	for k, grp := range Group(rows) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return n, err
		}
		if _, err := writePositionCache(ctx, tx, k.PortfolioID, k.SubjectID, grp); err != nil {
			tx.Rollback(ctx)
			return n, err
		}
		if err := tx.Commit(ctx); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// DeleteLogEntry is the legacy delete-with-shift: the row goes, later rows
// for the same position have their running totals shifted down by the
// removed delta, and the cache is rebuilt.
func DeleteLogEntry(ctx context.Context, pool *pgxpool.Pool, id int64) (map[string]any, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := loadRows(ctx, tx, selectLog+` where id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, pgx.ErrNoRows
	}
	row := rows[0]
	wasOpen := positionOpen(ctx, tx, row.PortfolioID, row.SubjectID)
	var snap json.RawMessage
	var label string
	if err := tx.QueryRow(ctx, `select to_jsonb(l), coalesce(s.symbol, s.name, s.identifier, '') from position_log l
		join subjects s on s.id = l.subject_id where l.id = $1`, id).Scan(&snap, &label); err != nil {
		return nil, err
	}
	ticket, err := hold(ctx, tx, "log_undo", label, map[string]any{"row": snap})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `delete from position_log where id = $1`, id); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `update position_log set qty_total = qty_total - $1 where portfolio_id = $2 and subject_id = $3 and (ts > $4 or (ts = $4 and id > $5))`,
		row.QtyDelta, row.PortfolioID, row.SubjectID, row.TS, id)
	if err != nil {
		return nil, err
	}
	rest, err := loadRows(ctx, tx, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts, id`, row.PortfolioID, row.SubjectID)
	if err != nil {
		return nil, err
	}
	pos, err := writePositionCache(ctx, tx, row.PortfolioID, row.SubjectID, rest)
	if err != nil {
		return nil, err
	}
	if err := syncLock(ctx, tx, row.PortfolioID, row.SubjectID, pos, wasOpen); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"removed": row, "adjusted": tag.RowsAffected(), "position": pos,
		"undo_token": ticket.Token, "undo_ms": ticket.UndoMS, "undo_until": ticket.UndoUntil}, nil
}

// DeletePosition purges every log row for a position, and its note, keeping
// them on an undo ticket (nil when there was nothing to remove).
func DeletePosition(ctx context.Context, pool *pgxpool.Pool, portfolioID, subjectID string) (int64, *Ticket, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback(ctx)
	var logs, note json.RawMessage
	var label string
	if err := tx.QueryRow(ctx, `select coalesce((select jsonb_agg(to_jsonb(l) order by l.ts, l.id) from position_log l
			where l.portfolio_id = $1 and l.subject_id = $2), '[]'::jsonb),
		(select to_jsonb(n) from position_note n where n.portfolio_id = $1 and n.subject_id = $2),
		coalesce((select coalesce(s.symbol, s.name, s.identifier, '') from subjects s where s.id = $2), '')`,
		portfolioID, subjectID).Scan(&logs, &note, &label); err != nil {
		return 0, nil, err
	}
	tag, err := tx.Exec(ctx, `delete from position_log where portfolio_id = $1 and subject_id = $2`, portfolioID, subjectID)
	if err != nil {
		return 0, nil, err
	}
	if _, err := tx.Exec(ctx, `delete from position_note where portfolio_id = $1 and subject_id = $2`, portfolioID, subjectID); err != nil {
		return 0, nil, err
	}
	if _, err := tx.Exec(ctx, `delete from portfolio_positions where portfolio_id = $1 and subject_id = $2`, portfolioID, subjectID); err != nil {
		return 0, nil, err
	}
	if _, err := releaseLock(ctx, tx, portfolioID, subjectID, "position removed", nil); err != nil {
		return 0, nil, err
	}
	var ticket *Ticket
	if tag.RowsAffected() > 0 {
		ticket, err = hold(ctx, tx, "position_remove", label, map[string]any{"portfolio_id": portfolioID, "subject_id": subjectID, "log": logs, "note": note})
		if err != nil {
			return 0, nil, err
		}
	}
	return tag.RowsAffected(), ticket, tx.Commit(ctx)
}

// LogRows lists a portfolio's log, newest first, optionally for one subject,
// each row carrying its subject's ticker so readers need no join of their own.
func LogRows(ctx context.Context, pool *pgxpool.Pool, portfolioID, subjectID string) ([]LogRow, error) {
	var rows []LogRow
	var err error
	if subjectID != "" {
		rows, err = loadRows(ctx, pool, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts desc, id desc`, portfolioID, subjectID)
	} else {
		rows, err = loadRows(ctx, pool, selectLog+` where portfolio_id = $1 order by ts desc, id desc`, portfolioID)
	}
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, r := range rows {
		if !seen[r.SubjectID] {
			seen[r.SubjectID] = true
			ids = append(ids, r.SubjectID)
		}
	}
	infos, err := SubjectInfos(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Ticker = infos[rows[i].SubjectID].Ticker()
	}
	return rows, nil
}

func logf(format string, args ...any) { log.Printf("portfolio: "+format, args...) }
