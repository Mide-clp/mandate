package api

// The job queue page: what is queued, running and pending, and in plain
// words why a job waits (a retry can sit behind Mandate's own deep dives).
//
//	GET  /api/queue                      the whole queue in plain words (queue.Board): running now with the
//	                                     deep dive's steps and the spend so far, next up in the worker's claim
//	                                     order with a rough start time, waiting with the reason and whether it
//	                                     still holds, the last day's finished and failed, counts, and why the
//	                                     line is in this order
//	GET  /api/queue/jobs/{id}            one job's place in the line ("4th in line, about 30 minutes")
//	POST /api/queue/{id}/front           Move to front: the job joins the operator's lane (priority 3); a job
//	                                     that waits on a reason that no longer holds is due again at once
//	POST /api/queue/{id}/cancel          Cancel a queued job; a job queued again by Try this step again is
//	                                     taken back through the retry's own Undo, so its deep dive goes back too
//	POST /api/queue/actions/{id}/undo    Undo either while the job has not started
//
// Writes need the token (Server.auth) and each writes a row on the tape.
// Every sentence is composed here or in the queue package; the console
// formats figures only. Nothing here calls an AI service, and the worker's
// claim (one job at a time, priority then age) is unchanged.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/queue"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// queueLanes is how many workers claim jobs: one, the worker claims one job
// at a time (worker/worker/main.py). The board raises it when it sees more
// jobs running at once.
const queueLanes = 1

// cancelledByYou is the reason a job cancelled from the queue page carries.
const cancelledByYou = "cancelled by you before it started"

var (
	errQueueGone    = errors.New("It is not in the queue any more: it started, finished or was cancelled.")
	errQueueRunning = errors.New("It is running now, so it cannot be cancelled from the queue. Stop everything in the top bar stops it.")
	errQueueFront   = errors.New("It is at the front already: only older jobs you queued go before it.")
	errQueueUndone  = errors.New("It was taken back already.")
)

func (s *Server) queueRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/queue", s.getQueue)
	mux.HandleFunc("GET /api/queue/jobs/{id}", s.getQueueSpot)
	mux.HandleFunc("POST /api/queue/{id}/front", s.queueFront)
	mux.HandleFunc("POST /api/queue/{id}/cancel", s.queueCancel)
	mux.HandleFunc("POST /api/queue/actions/{id}/undo", s.queueUndo)
}

func plainCause(raw string) (string, string) {
	c, f, _, _ := plainError(raw)
	return c, f
}

func (s *Server) readBoard(ctx context.Context) (queue.Board, error) {
	return queue.ReadBoard(ctx, s.pool, time.Now().UTC(), queueLanes, plainCause)
}

// spotFor is one job's place in the line, or nil when it is not queued or running.
func (s *Server) spotFor(ctx context.Context, jobID string) *queue.Spot {
	if jobID == "" {
		return nil
	}
	b, err := s.readBoard(ctx)
	if err != nil {
		return nil
	}
	return queue.SpotOf(b, jobID)
}

func (s *Server) getQueue(w http.ResponseWriter, r *http.Request) {
	b, err := s.readBoard(r.Context())
	if err != nil {
		writeDBErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) getQueueSpot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	sp := s.spotFor(r.Context(), id)
	if sp == nil {
		writeErr(w, http.StatusNotFound, "That job is not queued or running.")
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

// queuedJob is the part of a jobs row the actions read and keep.
type queuedJob struct {
	ID, Kind, Status, Subject, SubjectID, QueuedBy, Error string
	Priority                                              int
	NotBefore, ParkedAt                                   *time.Time
	CreatedAt                                             time.Time
}

func (j queuedJob) what() string { return "the " + queue.Word(j.Kind, 1) }

// on is "the quick screen on Example Coin".
func (j queuedJob) on() string {
	if j.Subject == "" {
		return j.what()
	}
	return j.what() + " on " + j.Subject
}

func lockQueued(ctx context.Context, tx pgx.Tx, id string) (queuedJob, error) {
	var j queuedJob
	var subj []byte
	var name string
	err := tx.QueryRow(ctx, `select j.id::text, j.kind, j.status, j.subject, coalesce(j.subject_id::text, ''), coalesce(j.queued_by, ''),
		coalesce(j.error, ''), j.priority, j.not_before, j.parked_at, j.created_at,
		coalesce((select coalesce(s.name, s.symbol, s.identifier) from subjects s where s.id = j.subject_id), '')
		from jobs j where j.id = $1 for update of j`, id).
		Scan(&j.ID, &j.Kind, &j.Status, &subj, &j.SubjectID, &j.QueuedBy, &j.Error, &j.Priority, &j.NotBefore, &j.ParkedAt, &j.CreatedAt, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, errRetryNotFound
	}
	j.Subject = name
	if j.Subject == "" {
		j.Subject = queue.SubjectWords(subj)
	}
	return j, err
}

// queueAnswer is what an action returns: the toast's sentence, the job's
// place now, and the undo handle (7 s on the console, the house undo window).
type queueAnswer struct {
	JobID    string      `json:"job_id"`
	ActionID string      `json:"action_id,omitempty"`
	UndoMs   int         `json:"undo_ms,omitempty"`
	Message  string      `json:"message"`
	Spot     *queue.Spot `json:"spot,omitempty"`
}

func (s *Server) queueFront(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	before := s.spotFor(ctx, id)
	var j queuedJob
	var actionID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if j, err = lockQueued(ctx, tx, id); err != nil {
			return err
		}
		if j.Status != "queued" {
			return errQueueGone
		}
		now := time.Now()
		waiting := (j.NotBefore != nil && j.NotBefore.After(now)) || j.ParkedAt != nil
		if j.Priority >= queue.PriorityYou && !waiting {
			return errQueueFront
		}
		prev, _ := json.Marshal(map[string]any{"priority": j.Priority, "queued_by": nilIfEmpty(j.QueuedBy), "not_before": j.NotBefore,
			"parked_at": j.ParkedAt, "error": nilIfEmpty(j.Error)})
		// A waiting job is due again at once, and an old waiting reason goes
		// (it may be stale: the operator switched the AI back on). If the
		// reason still holds, the worker defers it again and writes it anew.
		if _, err := tx.Exec(ctx, `update jobs set priority = greatest(priority, $2), queued_by = 'you',
			not_before = case when $3 then null else not_before end,
			parked_at = case when $3 then null else parked_at end,
			error = case when error like 'waiting:%' then null else error end
			where id = $1`, id, queue.PriorityYou, waiting); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `insert into queue_actions (job_id, action, prev) values ($1, 'front', $2) returning id::text`, id, prev).Scan(&actionID)
	})
	if err != nil {
		writeQueueErr(w, err)
		return
	}
	spot := s.spotFor(ctx, id)
	place := ""
	if spot != nil {
		place = spot.Words
	}
	msg := "Moved " + j.on() + " to the front"
	if place != "" {
		msg += ": " + lowerFirst(place)
	}
	msg += "."
	if s.killState(ctx) {
		msg += " Everything is stopped, so it starts when you resume."
	}
	was := ""
	if before != nil {
		was = before.Words
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, events.Reordered, "queue.front", "job", id, map[string]any{
		"subject": j.Subject, "subject_id": j.SubjectID, "job_id": id, "kind": j.Kind, "what": j.what(), "action": "front",
		"place": placeClause(was, place), "action_id": actionID})
	writeJSON(w, http.StatusOK, queueAnswer{JobID: id, ActionID: actionID, UndoMs: int(undoWindow / time.Millisecond), Message: msg, Spot: spot})
}

// placeClause is the tape's outcome for a move: "was 4th in line, now next in line".
func placeClause(was, now string) string {
	short := func(p string) string {
		if i := strings.Index(p, ","); i > 0 {
			p = p[:i]
		}
		return lowerFirst(p)
	}
	switch {
	case was != "" && now != "":
		return "was " + short(was) + ", now " + short(now)
	case now != "":
		return "now " + short(now)
	}
	return ""
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Server) queueCancel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	// A job Try this step again queued is taken back by the retry's own Undo,
	// which also puts its deep dive (or candidate) back the way it was.
	var retryID string
	_ = s.pool.QueryRow(ctx, `select r.id::text from step_retries r join jobs j on j.id = r.job_id
		where r.job_id = $1 and r.undone_at is null and j.status = 'queued' and j.started_at is null
		order by r.created_at desc limit 1`, id).Scan(&retryID)
	if retryID != "" {
		out, err := s.undoStep(ctx, retryID)
		if err != nil {
			writeRetryErr(w, err, nil)
			return
		}
		msg, _ := out["message"].(string)
		writeJSON(w, http.StatusOK, queueAnswer{JobID: id, Message: msg + " Try this step again queues it once more."})
		return
	}
	var j queuedJob
	var actionID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if j, err = lockQueued(ctx, tx, id); err != nil {
			return err
		}
		switch j.Status {
		case "queued":
		case "running":
			return errQueueRunning
		default:
			return errQueueGone
		}
		prev, _ := json.Marshal(map[string]any{"status": j.Status, "error": nilIfEmpty(j.Error)})
		if _, err := tx.Exec(ctx, `update jobs set status = 'cancelled', finished_at = now(), error = $2 where id = $1`, id, cancelledByYou); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `insert into queue_actions (job_id, action, prev) values ($1, 'cancel', $2) returning id::text`, id, prev).Scan(&actionID)
	})
	if err != nil {
		writeQueueErr(w, err)
		return
	}
	events.EmitAs(ctx, s.pool, events.ActorYou, events.Cancelled, "queue.cancelled", "job", id, map[string]any{
		"subject": j.Subject, "subject_id": j.SubjectID, "job_id": id, "kind": j.Kind, "reason": cancelledByYou,
		"queued_min": int(time.Since(j.CreatedAt).Minutes()), "action_id": actionID})
	writeJSON(w, http.StatusOK, queueAnswer{JobID: id, ActionID: actionID, UndoMs: int(undoWindow / time.Millisecond),
		Message: "Cancelled the queued " + strings.TrimPrefix(j.on(), "the ") + "."})
}

func (s *Server) queueUndo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	if !reUUID.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	var j queuedJob
	var action string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var jobID string
		var prev []byte
		var undone *time.Time
		err := tx.QueryRow(ctx, `select job_id::text, action, prev, undone_at from queue_actions where id = $1 for update`, id).
			Scan(&jobID, &action, &prev, &undone)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRetryNotFound
		}
		if err != nil {
			return err
		}
		if undone != nil {
			return errQueueUndone
		}
		if j, err = lockQueued(ctx, tx, jobID); err != nil {
			return err
		}
		var tag interface{ RowsAffected() int64 }
		if action == "front" {
			tag, err = tx.Exec(ctx, `update jobs set priority = coalesce(($2::jsonb->>'priority')::int, priority), queued_by = $2::jsonb->>'queued_by',
				not_before = ($2::jsonb->>'not_before')::timestamptz, parked_at = ($2::jsonb->>'parked_at')::timestamptz,
				error = coalesce($2::jsonb->>'error', error)
				where id = $1 and status = 'queued' and started_at is null`, jobID, prev)
		} else {
			tag, err = tx.Exec(ctx, `update jobs set status = 'queued', finished_at = null, error = $2::jsonb->>'error'
				where id = $1 and status = 'cancelled' and error = $3`, jobID, prev, cancelledByYou)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errRetryTooLate
		}
		_, err = tx.Exec(ctx, `update queue_actions set undone_at = now() where id = $1`, id)
		return err
	})
	if err != nil {
		writeQueueErr(w, err)
		return
	}
	spot := s.spotFor(ctx, j.ID)
	place := ""
	if spot != nil {
		place = spot.Words
	}
	tapeAction, msg := "back", "Moved "+j.on()+" back where it was"
	if action == "cancel" {
		tapeAction, msg = "restored", "Cancel undone. "+capFirst(j.on())+" is queued again"
	}
	if place != "" {
		msg += ": " + lowerFirst(place)
	}
	msg += "."
	events.EmitAs(ctx, s.pool, events.ActorYou, events.Reordered, "queue.undone", "job", j.ID, map[string]any{
		"subject": j.Subject, "subject_id": j.SubjectID, "job_id": j.ID, "kind": j.Kind, "what": j.what(), "action": tapeAction,
		"place": placeClause("", place), "action_id": id})
	writeJSON(w, http.StatusOK, queueAnswer{JobID: j.ID, Message: msg, Spot: spot})
}

func writeQueueErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errRetryNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, errQueueGone), errors.Is(err, errQueueRunning), errors.Is(err, errQueueFront),
		errors.Is(err, errQueueUndone), errors.Is(err, errRetryTooLate):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeDBErr(w, err)
	}
}
