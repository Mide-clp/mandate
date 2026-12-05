package portfolio

// Soft state for removals. Removing a watchlist row, undoing one log
// line or removing a whole position happens at once, as before, and the rows
// it removed are kept on a book_undo ticket for UndoWindow. POST
// /api/portfolio/undo/{token} puts them back while the window is open, so the
// console can offer an Undo toast instead of a confirm dialog. Once the window
// closes the ticket is simply too late; nothing else has to happen, because
// the rows were already gone. This mirrors the subject undo tickets in
// core/internal/api/undo.go, with the difference that the act lands first and
// the undo compensates, since a book removal has no later "settle" step.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UndoWindow is how long a removal can be taken back.
const UndoWindow = 10 * time.Second

// ErrTooLate is an undo after its window closed, or one already used.
var ErrTooLate = errors.New("too late to undo")

// Ticket is what a removal answers with, so the console can offer Undo.
type Ticket struct {
	Token     string    `json:"undo_token"`
	UndoMS    int64     `json:"undo_ms"`
	UndoUntil time.Time `json:"undo_until"`
}

func newUndoToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// hold writes a ticket inside the removal's transaction and prunes tickets
// older than a day, so the kept rows never outlive their use by much.
func hold(ctx context.Context, tx pgx.Tx, kind, label string, snapshot any) (*Ticket, error) {
	b, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	t := &Ticket{Token: newUndoToken(), UndoMS: UndoWindow.Milliseconds(), UndoUntil: time.Now().Add(UndoWindow).UTC()}
	if _, err := tx.Exec(ctx, `delete from book_undo where acted_at < now() - interval '1 day'`); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into book_undo (token, kind, snapshot, label, undo_until) values ($1, $2, $3, $4, $5)`,
		t.Token, kind, b, label, t.UndoUntil); err != nil {
		return nil, err
	}
	return t, nil
}

// RemoveItem takes a row off a list, honouring the owner rule, and keeps the
// row on an undo ticket.
func RemoveItem(ctx context.Context, pool *pgxpool.Pool, itemID, actor string) (*Ticket, error) {
	if actor == "" {
		actor = "user"
	}
	var t *Ticket
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var owner, label string
		var row json.RawMessage
		err := tx.QueryRow(ctx, `select w.owner, to_jsonb(i), coalesce(s.symbol, s.name, s.identifier, '')
			from watchlist_items i join watchlists w on w.id = i.watchlist_id join subjects s on s.id = i.subject_id
			where i.id = $1 for update of i`, itemID).Scan(&owner, &row, &label)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !CanWrite(owner, actor) {
			return fmt.Errorf("%w: Mandate may not write to a user list", ErrForbidden)
		}
		if _, err := tx.Exec(ctx, `delete from watchlist_items where id = $1`, itemID); err != nil {
			return err
		}
		t, err = hold(ctx, tx, "watch_remove", label, map[string]any{"item": row})
		return err
	})
	return t, err
}

// Undo puts back what a ticket removed, while its window is open.
func Undo(ctx context.Context, pool *pgxpool.Pool, token string) (map[string]any, error) {
	var out map[string]any
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var kind, state, label string
		var snap json.RawMessage
		var until time.Time
		err := tx.QueryRow(ctx, `select kind, state, label, snapshot, undo_until from book_undo where token = $1 for update`, token).
			Scan(&kind, &state, &label, &snap, &until)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: no such undo", ErrNotFound)
		}
		if err != nil {
			return err
		}
		if state != "pending" {
			return fmt.Errorf("%w: it was already undone", ErrTooLate)
		}
		if !time.Now().Before(until) {
			return fmt.Errorf("%w: the change has landed", ErrTooLate)
		}
		switch kind {
		case "watch_remove":
			out, err = undoItem(ctx, tx, snap)
		case "log_undo":
			out, err = undoLog(ctx, tx, snap)
		case "position_remove":
			out, err = undoPosition(ctx, tx, snap)
		default:
			err = fmt.Errorf("unknown undo kind %q", kind)
		}
		if err != nil {
			return err
		}
		out["kind"], out["label"] = kind, label
		_, err = tx.Exec(ctx, `update book_undo set state = 'undone', settled_at = now() where token = $1`, token)
		return err
	})
	return out, err
}

func undoItem(ctx context.Context, tx pgx.Tx, snap json.RawMessage) (map[string]any, error) {
	var s struct {
		Item json.RawMessage `json:"item"`
	}
	if err := json.Unmarshal(snap, &s); err != nil {
		return nil, err
	}
	var listID string
	if err := tx.QueryRow(ctx, `select (jsonb_populate_record(null::watchlist_items, $1)).watchlist_id::text`, s.Item).Scan(&listID); err != nil {
		return nil, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from watchlists where id = $1)`, listID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("%w: the list it was on has been deleted", ErrTooLate)
	}
	tag, err := tx.Exec(ctx, `insert into watchlist_items select * from jsonb_populate_record(null::watchlist_items, $1) on conflict do nothing`, s.Item)
	if err != nil {
		return nil, err
	}
	var id string
	_ = tx.QueryRow(ctx, `select ($1::jsonb)->>'id'`, s.Item).Scan(&id)
	return map[string]any{"item_id": id, "watchlist_id": listID, "restored": tag.RowsAffected() == 1}, nil
}

func undoLog(ctx context.Context, tx pgx.Tx, snap json.RawMessage) (map[string]any, error) {
	var s struct {
		Row json.RawMessage `json:"row"`
	}
	if err := json.Unmarshal(snap, &s); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into position_log select * from jsonb_populate_record(null::position_log, $1)`, s.Row); err != nil {
		return nil, err
	}
	var id int64
	var pid, sid string
	var delta float64
	var ts time.Time
	if err := tx.QueryRow(ctx, `select r.id, r.portfolio_id::text, r.subject_id::text, r.qty_delta::float8, r.ts
		from jsonb_populate_record(null::position_log, $1) r`, s.Row).Scan(&id, &pid, &sid, &delta, &ts); err != nil {
		return nil, err
	}
	// The removal shifted every later line down by this line's delta; shift them back.
	if _, err := tx.Exec(ctx, `update position_log set qty_total = qty_total + $1 where portfolio_id = $2 and subject_id = $3
		and (ts > $4 or (ts = $4 and id > $5))`, delta, pid, sid, ts, id); err != nil {
		return nil, err
	}
	pos, err := rebuildIn(ctx, tx, pid, sid)
	if err != nil {
		return nil, err
	}
	return map[string]any{"log_id": id, "portfolio_id": pid, "subject_id": sid, "position": pos}, nil
}

func undoPosition(ctx context.Context, tx pgx.Tx, snap json.RawMessage) (map[string]any, error) {
	var s struct {
		PortfolioID string          `json:"portfolio_id"`
		SubjectID   string          `json:"subject_id"`
		Log         json.RawMessage `json:"log"`
		Note        json.RawMessage `json:"note"`
	}
	if err := json.Unmarshal(snap, &s); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `insert into position_log select * from jsonb_populate_recordset(null::position_log, $1)`, s.Log)
	if err != nil {
		return nil, err
	}
	if len(s.Note) > 0 && string(s.Note) != "null" {
		if _, err := tx.Exec(ctx, `insert into position_note select * from jsonb_populate_record(null::position_note, $1)
			on conflict (portfolio_id, subject_id) do nothing`, s.Note); err != nil {
			return nil, err
		}
	}
	pos, err := rebuildIn(ctx, tx, s.PortfolioID, s.SubjectID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"portfolio_id": s.PortfolioID, "subject_id": s.SubjectID, "restored_entries": tag.RowsAffected(), "position": pos}, nil
}

func rebuildIn(ctx context.Context, tx pgx.Tx, pid, sid string) (*Position, error) {
	wasOpen := positionOpen(ctx, tx, pid, sid)
	rows, err := loadRows(ctx, tx, selectLog+` where portfolio_id = $1 and subject_id = $2 order by ts, id`, pid, sid)
	if err != nil {
		return nil, err
	}
	pos, err := writePositionCache(ctx, tx, pid, sid, rows)
	if err != nil {
		return nil, err
	}
	return pos, syncLock(ctx, tx, pid, sid, pos, wasOpen)
}
