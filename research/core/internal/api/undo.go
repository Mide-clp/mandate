package api

// Home's rung 1 verbs and Later. PUT /api/subjects/{id}/status holds the
// change as a pending ticket and returns {undo_token, undo_ms, undo_until};
// the subject changes only when the window closes (or a second rung 1
// action closes it early), and POST /api/undo/{token} cancels it inside the
// window. POST /api/needs_you/later hides a row from the queue for
// laterFor without deciding it, so the digest still counts it.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/platform/go/events"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

const (
	undoWindow = 7000 * time.Millisecond
	laterFor   = 4 * time.Hour
)

func (s *Server) undoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/undo/{token}", s.undo)
	mux.HandleFunc("POST /api/needs_you/later", s.later)
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// holdSubjectStatus records the pending ticket after closing any other open
// one, since only one undo toast is live at a time.
func (s *Server) holdSubjectStatus(w http.ResponseWriter, r *http.Request, id, from, to, reason string) {
	ctx := r.Context()
	s.SettleUndo(ctx, true)
	token := newToken()
	window := undoWindow
	if n := knobs.Int(ctx, s.pool, "undo_window_seconds"); n > 0 {
		window = time.Duration(n) * time.Second // Settings: time to undo Watch or Reject
	}
	// Watch also puts the coin on Mandate picks when the ticket settles, at
	// the price it has now, the moment Watch was pressed.
	var pick portfolio.Entry
	var list map[string]any
	if to == "watchlist" {
		pick = portfolio.QuoteEntry(ctx, s.pool, s.quoter(), id, time.Now())
		list = s.pickPreview(ctx, id, pick)
	}
	until := time.Now().Add(window).UTC()
	if _, err := s.pool.Exec(ctx, `insert into undo_tickets (token, subject_id, from_status, to_status, reason, undo_until,
		pick_price, pick_price_at, pick_source)
		values ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, ''))`, token, id, from, to, reason, until, pick.Price, pick.At, pick.Source); err != nil {
		writeDBErr(w, err)
		return
	}
	out := map[string]any{"id": id, "from": from, "to": to,
		"undo_token": token, "undo_ms": window.Milliseconds(), "undo_until": until}
	if list != nil {
		out["list"] = list
	}
	writeJSON(w, http.StatusOK, out)
}

// pickPreview is what the Watch answer says about Mandate picks: its name,
// whether the coin is on it already (then it keeps its first entry price),
// and the price the new row will carry.
func (s *Server) pickPreview(ctx context.Context, subjectID string, e portfolio.Entry) map[string]any {
	var listID, name string
	var on bool
	if err := s.pool.QueryRow(ctx, `select w.id::text, w.name, exists(select 1 from watchlist_items i where i.watchlist_id = w.id and i.subject_id = $1)
		from watchlists w where w.owner = 'mandate' and w.purpose is null`, subjectID).Scan(&listID, &name, &on); err != nil {
		name = portfolio.MandateListName
	}
	return map[string]any{"id": listID, "name": name, "already_on": on, "entry_price": e.Price, "entry_source": e.Source}
}

// SettleUndo applies every pending ticket whose window has closed, or every
// pending ticket when all is true. Each ticket settles in one transaction:
// the subject change, its subject_events row and, for Watch, the Mandate
// picks row (idempotent, its id written back on the ticket), so a watched
// coin is never left off the list and an undone one never lands on it. The
// tape row follows the commit.
func (s *Server) SettleUndo(ctx context.Context, all bool) {
	rows, err := s.pool.Query(ctx, `select token from undo_tickets where state = 'pending' and ($1 or undo_until <= now()) order by acted_at`, all)
	if err != nil {
		log.Printf("undo: settle: %v", err)
		return
	}
	var tokens []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tokens = append(tokens, t)
		}
	}
	rows.Close()
	for _, token := range tokens {
		if err := s.settleOne(ctx, token); err != nil {
			log.Printf("undo: settle %s: %v", token[:8], err)
		}
	}
}

func (s *Server) settleOne(ctx context.Context, token string) error {
	type settled struct {
		id, from, to, reason, name string
		at                         time.Time
		pick                       portfolio.Entry
		pickItem                   string
		pickNew                    bool
	}
	var t settled
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var price *float64
		var priceAt *time.Time
		var source string
		err := tx.QueryRow(ctx, `update undo_tickets set state = 'final', settled_at = now()
			where token = $1 and state = 'pending'
			returning subject_id::text, from_status, to_status, reason, acted_at, pick_price::float8, pick_price_at, coalesce(pick_source, '')`, token).
			Scan(&t.id, &t.from, &t.to, &t.reason, &t.at, &price, &priceAt, &source)
		if err != nil {
			return err // pgx.ErrNoRows: undone or settled by another pass
		}
		t.pick = portfolio.Entry{Price: price, At: priceAt, Source: source}
		if err := tx.QueryRow(ctx, `update subjects set status = $1, updated_at = now() where id = $2
			returning coalesce(name, identifier, '')`, t.to, t.id).Scan(&t.name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into subject_events (subject_id, from_status, to_status, reason, actor, ts)
			values ($1, $2, $3, $4, 'console', $5)`, t.id, t.from, t.to, t.reason, t.at); err != nil {
			return err
		}
		if t.to != "watchlist" {
			return nil
		}
		if t.pickItem, t.pickNew, err = portfolio.AddPick(ctx, tx, t.id, "user", t.pick, ""); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update undo_tickets set pick_item_id = $2 where token = $1`, token, t.pickItem)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	payload := map[string]any{"from": t.from, "to": t.to, "reason": t.reason, "actor": "console",
		"subject": t.name, "stage": t.to, "note": t.reason, "acted_at": t.at}
	if t.pickItem != "" {
		payload["list"], payload["list_item_id"], payload["list_added"] = portfolio.MandateListName, t.pickItem, t.pickNew
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, events.VerbFor("subject.status", payload), "subject.status", "subject", t.id, payload)
	return nil
}

// UndoLoop settles closed windows every 250 ms so a ticket never outlives
// its undo_until by more than that.
func (s *Server) UndoLoop(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SettleUndo(ctx, false)
		}
	}
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var id, to string
	err := s.pool.QueryRow(ctx, `update undo_tickets set state = 'undone', settled_at = now()
		where token = $1 and state = 'pending' and undo_until > now() returning subject_id::text, to_status`,
		r.PathValue("token")).Scan(&id, &to)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "undone": to})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		writeDBErr(w, err)
		return
	}
	var state string
	var acted time.Time
	if err := s.pool.QueryRow(ctx, `select subject_id::text, to_status, state, acted_at from undo_tickets where token = $1`,
		r.PathValue("token")).Scan(&id, &to, &state, &acted); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusConflict, map[string]any{"error": "too late to undo", "id": id, "to": to, "state": state, "acted_at": acted})
}

func (s *Server) later(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string `json:"kind"`
		EntityID string `json:"entity_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Kind == "" || in.EntityID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {kind, entity_id}")
		return
	}
	later := laterFor
	if n := knobs.Int(r.Context(), s.pool, "later_hours"); n > 0 {
		later = time.Duration(n) * time.Hour // Settings: Not now hides a row for
	}
	until := time.Now().Add(later).UTC()
	if _, err := s.pool.Exec(r.Context(), `insert into needs_later (kind, entity_id, until) values ($1, $2, $3)
		on conflict (kind, entity_id) do update set until = excluded.until, created_at = now()`, in.Kind, in.EntityID, until); err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": in.Kind, "entity_id": in.EntityID, "until": until})
}

// queueRows drops the rows the operator put off with Later and the subjects
// whose Promote or Veto is still inside its undo window.
func (s *Server) queueRows(ctx context.Context, rows []decision) []decision {
	hidden := map[string]bool{}
	if rs, err := s.pool.Query(ctx, `select kind || ':' || entity_id from needs_later where until > now()
		union all select 'promote:' || subject_id::text from undo_tickets where state = 'pending'`); err == nil {
		for rs.Next() {
			var k string
			if rs.Scan(&k) == nil {
				hidden[k] = true
			}
		}
		rs.Close()
	}
	out := rows[:0:0]
	for _, d := range rows {
		if !hidden[d.Kind+":"+d.EntityID] {
			out = append(out, d)
		}
	}
	return out
}
