package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/queue"
)

// thesisRoutes are the reads and the job triggers for the thesis engine, the
// book review and the fact packs. The work itself runs in the worker (job
// kinds thesis_build, predicate_check, book_review, fact_pack); accept and
// override are plain transactions.
func (a *api) thesisRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/thesis", a.listTheses)
	mux.HandleFunc("GET /api/thesis/history", a.thesisVersions)
	mux.HandleFunc("GET /api/thesis/states", a.thesisStates)
	mux.HandleFunc("GET /api/subjects/{id}/thesis", a.subjectThesis)
	mux.HandleFunc("GET /api/thesis/{id}", a.getThesis)
	mux.HandleFunc("GET /api/thesis/{id}/events", a.thesisEvents)
	mux.HandleFunc("POST /api/thesis/build", a.write(a.buildThesis))
	mux.HandleFunc("POST /api/thesis/{id}/check", a.write(a.checkThesis))
	mux.HandleFunc("POST /api/thesis/{id}/accept", a.write(a.acceptThesis))
	mux.HandleFunc("POST /api/thesis/{id}/reject", a.write(a.rejectThesis))
	mux.HandleFunc("POST /api/thesis/{id}/override", a.write(a.overrideThesis))
	mux.HandleFunc("GET /api/book-review", a.latestBookReview)
	mux.HandleFunc("POST /api/book-review", a.write(a.queueBookReview))
	mux.HandleFunc("GET /api/subjects/{id}/facts", a.subjectFacts)
	mux.HandleFunc("POST /api/subjects/{id}/facts", a.write(a.queueFacts))
}

func (a *api) rowsJSON(w http.ResponseWriter, ctx context.Context, sql string, args ...any) {
	rows, err := a.pool.Query(ctx, sql, args...)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		fail(w, err)
		return
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, out)
}

const thesisListCols = `t.id::text as id, t.subject_id::text as subject_id, t.portfolio_id::text as portfolio_id, t.version, t.status,
	t.stance, t.conviction, t.horizon_months, t.headline, t.confidence, t.created_at, t.superseded_at, t.supersede_reason,
	coalesce(s.symbol, s.name, s.identifier) as ticker,
	(select count(*) from thesis_predicate p where p.thesis_id = t.id) as predicates,
	(select count(*) from thesis_predicate p where p.thesis_id = t.id and p.state = 'tripping') as tripping,
	(select count(*) from thesis_predicate p where p.thesis_id = t.id and p.state = 'breached') as breached`

// listTheses: the standing theses (active and proposed), optionally for one
// subject and one portfolio ("watchlist" for portfolio null).
func (a *api) listTheses(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	subject, port := q.Get("subject"), q.Get("portfolio")
	if subject != "" && !uuidRe.MatchString(subject) {
		id, err := a.subjectRef(r.Context(), subject, "")
		if err != nil {
			fail(w, err)
			return
		}
		subject = id
	}
	portFilter := ""
	if port == "watchlist" {
		portFilter = "watchlist"
	} else if port != "" {
		id, err := a.portfolioID(r.Context(), port)
		if err != nil {
			fail(w, err)
			return
		}
		portFilter = id
	}
	a.rowsJSON(w, r.Context(), `select `+thesisListCols+` from thesis t join subjects s on s.id = t.subject_id
		where t.status in ('active', 'proposed', 'broken')
		  and ($1 = '' or t.subject_id::text = $1)
		  and ($2 = '' or ($2 = 'watchlist' and t.portfolio_id is null) or t.portfolio_id::text = $2)
		order by t.created_at desc`, subject, portFilter)
}

func (a *api) thesisVersions(w http.ResponseWriter, r *http.Request) {
	subject := r.URL.Query().Get("subject")
	id, err := a.subjectRef(r.Context(), subject, "")
	if err != nil {
		fail(w, err)
		return
	}
	a.rowsJSON(w, r.Context(), `select `+thesisListCols+` from thesis t join subjects s on s.id = t.subject_id
		where t.subject_id = $1 order by t.portfolio_id nulls first, t.version desc`, id)
}

func (a *api) getThesis(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	rows, err := a.pool.Query(ctx, `select t.id::text as id, t.subject_id::text as subject_id, t.portfolio_id::text as portfolio_id,
		t.report_id::text as report_id, t.version, t.status, t.stance, t.conviction, t.horizon_months, t.headline, t.body,
		t.entry_context, t.fact_hash, t.trigger_hash, t.research_brief, t.sources, t.models, t.confidence, t.valuation,
		t.created_at, t.superseded_at, t.supersede_reason, coalesce(s.symbol, s.name, s.identifier) as ticker
		from thesis t join subjects s on s.id = t.subject_id where t.id = $1`, id)
	if err != nil {
		fail(w, err)
		return
	}
	th, err := pgx.CollectOneRow(rows, pgx.RowToMap)
	if err != nil {
		fail(w, err)
		return
	}
	prows, err := a.pool.Query(ctx, `select predicate_id, kind, claim, spec, severity, state, trip_count, first_trip_at,
		last_checked_at, last_value from thesis_predicate where thesis_id = $1 order by id`, id)
	if err != nil {
		fail(w, err)
		return
	}
	preds, err := pgx.CollectRows(prows, pgx.RowToMap)
	if err != nil {
		fail(w, err)
		return
	}
	if preds == nil {
		preds = []map[string]any{}
	}
	th["predicates"] = preds
	writeJSON(w, http.StatusOK, th)
}

func (a *api) thesisEvents(w http.ResponseWriter, r *http.Request) {
	a.rowsJSON(w, r.Context(), `select id, predicate_id, kind, detail, created_at from thesis_event
		where thesis_id = $1 and ($2 = '' or kind = $2) order by created_at desc, id desc limit 500`, r.PathValue("id"), r.URL.Query().Get("kind"))
}

func (a *api) enqueue(ctx context.Context, kind string, subject map[string]any, subjectID *string, priority int) (string, error) {
	b, _ := json.Marshal(subject)
	var id string
	err := a.pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ($1, $2, $3, $4, 'you') returning id::text`,
		kind, b, priority, subjectID).Scan(&id)
	return id, err
}

// ErrConflict is a write refused by the state it would change: a build
// already open for the asset, a proposed version waiting in the scope, a
// version that is not standing. Answered 409.
var ErrConflict = errors.New("conflict")

// conflict is an ErrConflict that reads as its own sentence.
type conflict string

func (c conflict) Error() string        { return string(c) }
func (c conflict) Is(target error) bool { return target == ErrConflict }

func conflictf(format string, args ...any) error { return conflict(fmt.Sprintf(format, args...)) }

// ThesisBuildRequest is one manual thesis build: for an asset (by id), in a
// scope (PortfolioID, "" for the watchlists), or Build again on a standing
// version (RebuildOf, its id) for that version's own scope.
type ThesisBuildRequest struct {
	SubjectID     string
	PortfolioID   *string // nil: the scope the worker picks (the book holding it, else the watchlists)
	Watchlist     bool    // the watchlists' scope, explicitly
	HorizonMonths int
	UserReason    string
	Force         bool
	RebuildOf     string
	Trigger       string // who asked: asset page, portfolio, portfolio batch
}

// QueueThesisBuild queues a manual thesis build in the operator's lane.
// Manual builds are written active (the legacy behaviour, with the 30 day
// cooldown unless force); Build again on a standing version (RebuildOf)
// builds for that version's own scope from the newest report and writes a
// proposed successor: the version the operator accepted stands until they
// accept the new one. One build at a time per asset.
func QueueThesisBuild(ctx context.Context, pool *pgxpool.Pool, in ThesisBuildRequest) (string, error) {
	sid := in.SubjectID
	var open bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from jobs where kind = 'thesis_build' and subject_id = $1 and status in ('queued', 'running'))`, sid).Scan(&open); err != nil {
		return "", err
	}
	if open {
		return "", conflictf("a thesis build for this asset is already queued or running")
	}
	subj := map[string]any{"subject_id": sid, "horizon_months": max(in.HorizonMonths, 0), "user_reason": in.UserReason, "force": in.Force}
	if in.Trigger != "" {
		subj["trigger"] = in.Trigger
	}
	if in.RebuildOf != "" {
		var tsid, status string
		var pid *string
		var version, horizon int
		err := pool.QueryRow(ctx, `select subject_id::text, portfolio_id::text, status, version, horizon_months from thesis where id = $1`, in.RebuildOf).
			Scan(&tsid, &pid, &status, &version, &horizon)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && tsid != sid) {
			return "", fmt.Errorf("%w: no such thesis for this asset", ErrNotFound)
		}
		if err != nil {
			return "", err
		}
		if status != "active" && status != "broken" {
			return "", conflictf("version %d is %s; only a standing version is rebuilt", version, status)
		}
		var waiting bool
		_ = pool.QueryRow(ctx, `select exists (select 1 from thesis where subject_id = $1 and portfolio_id is not distinct from $2::uuid and status = 'proposed')`, sid, pid).Scan(&waiting)
		if waiting {
			return "", conflictf("a proposed version already waits for you in this scope; accept or reject it first")
		}
		subj["portfolio_id"], subj["status"], subj["force"], subj["reason"], subj["rebuild_of"] = pid, "proposed", true, "out_of_date", in.RebuildOf
		subj["prior_version"] = version
		if in.HorizonMonths == 0 && horizon > 0 {
			subj["horizon_months"] = horizon
		}
		if strings.TrimSpace(in.UserReason) == "" {
			subj["user_reason"] = fmt.Sprintf("version %d is out of date against newer research; rebuild it from the newest report", version)
		}
	}
	// The newest report goes with it, as after a deep dive.
	var rid *string
	_ = pool.QueryRow(ctx, `select id::text from reports where subject_id = $1 order by created_at desc limit 1`, sid).Scan(&rid)
	if rid != nil {
		subj["report_id"] = *rid
	}
	if subj["horizon_months"] == 0 {
		subj["horizon_months"] = 12
	}
	if in.RebuildOf == "" {
		switch {
		case in.Watchlist:
			subj["portfolio_id"] = nil
		case in.PortfolioID != nil:
			subj["portfolio_id"] = *in.PortfolioID
		}
	}
	b, _ := json.Marshal(subj)
	var id string
	err := pool.QueryRow(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ('thesis_build', $1, $2, $3, 'you') returning id::text`,
		b, queue.PriorityYou, sid).Scan(&id)
	return id, err
}

// buildThesis is POST /api/thesis/build (QueueThesisBuild).
func (a *api) buildThesis(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SubjectID     string          `json:"subject_id"`
		Ticker        string          `json:"ticker"`
		PortfolioID   json.RawMessage `json:"portfolio_id"`
		HorizonMonths int             `json:"horizon_months"`
		UserReason    string          `json:"user_reason"`
		Force         bool            `json:"force"`
		RebuildOf     string          `json:"rebuild_of"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	sid := in.SubjectID
	if sid == "" {
		id, err := a.subjectRef(ctx, in.Ticker, "")
		if err != nil {
			fail(w, err)
			return
		}
		sid = id
	}
	req := ThesisBuildRequest{SubjectID: sid, HorizonMonths: in.HorizonMonths, UserReason: in.UserReason, Force: in.Force, RebuildOf: in.RebuildOf}
	if raw := strings.Trim(string(in.PortfolioID), `" `); in.RebuildOf == "" && raw != "" && raw != "null" {
		if raw == "watchlist" {
			req.Watchlist = true
		} else {
			pid, err := a.portfolioID(ctx, raw)
			if err != nil {
				fail(w, err)
				return
			}
			req.PortfolioID = &pid
		}
	}
	id, err := QueueThesisBuild(ctx, a.pool, req)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "kind": "thesis_build", "subject_id": sid})
}

func (a *api) checkThesis(w http.ResponseWriter, r *http.Request) {
	var sid string
	if err := a.pool.QueryRow(r.Context(), `select subject_id::text from thesis where id = $1`, r.PathValue("id")).Scan(&sid); err != nil {
		fail(w, err)
		return
	}
	id, err := a.enqueue(r.Context(), "predicate_check", map[string]any{"subject_id": sid, "thesis_id": r.PathValue("id")}, &sid, queue.PriorityYou)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "kind": "predicate_check"})
}

// AcceptThesis makes a proposed version the active one, superseding the
// current active version for the same subject and portfolio.
func AcceptThesis(ctx context.Context, tx pgx.Tx, id string) error {
	var sid, status string
	var pid *string
	var version int
	if err := tx.QueryRow(ctx, `select subject_id::text, portfolio_id::text, status, version from thesis where id = $1 for update`, id).Scan(&sid, &pid, &status, &version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "proposed" {
		return fmt.Errorf("thesis is %s; only a proposed thesis can be accepted", status)
	}
	rows, err := tx.Query(ctx, `update thesis set status = 'superseded', superseded_at = now(), supersede_reason = 'accepted a newer proposal'
		where subject_id = $1 and portfolio_id is not distinct from $2::uuid and status = 'active' returning id::text`, sid, pid)
	if err != nil {
		return err
	}
	var old []string
	for rows.Next() {
		var o string
		if rows.Scan(&o) == nil {
			old = append(old, o)
		}
	}
	rows.Close()
	for _, o := range old {
		d, _ := json.Marshal(map[string]any{"reason": "accepted a newer proposal", "superseded_by_version": version})
		if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'superseded', $2)`, o, d); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update thesis set status = 'active' where id = $1`, id); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into thesis_event (thesis_id, kind, detail) values ($1, 'accepted', '{}')`, id)
	return err
}

func (a *api) acceptThesis(w http.ResponseWriter, r *http.Request) {
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error { return AcceptThesis(r.Context(), tx, r.PathValue("id")) })
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			fail(w, err)
			return
		}
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thesis_id": r.PathValue("id"), "status": "active"})
}

// OverrideBreach is thesis_store.override_breach: the breach row stays, the
// predicate returns to holding with a cleared streak, a broken thesis
// returns to active, and the invalidated stamp goes back to what it was.
func OverrideBreach(ctx context.Context, tx pgx.Tx, thesisID, predicateID, reason string) (map[string]any, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("an override needs a reason")
	}
	var sid, status string
	if err := tx.QueryRow(ctx, `select subject_id::text, status from thesis where id = $1 for update`, thesisID).Scan(&sid, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var detail map[string]any
	var raw []byte
	err := tx.QueryRow(ctx, `select detail from thesis_event where thesis_id = $1 and predicate_id = $2 and kind = 'breach'
		order by created_at desc, id desc limit 1`, thesisID, predicateID).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	_ = json.Unmarshal(raw, &detail)
	severity, _ := detail["severity"].(string)
	if severity == "" {
		severity = "watch"
	}
	var restored any
	if flipped, _ := detail["invalidation_flag_flipped"].(bool); severity == "fatal" && flipped {
		prior, _ := detail["prior_manual_invalidation"].(float64)
		restored = int(prior)
		if _, err := tx.Exec(ctx, `update subjects set invalidated = $2, updated_at = now() where id = $1`, sid, prior != 0); err != nil {
			return nil, err
		}
	}
	if status == "broken" {
		if _, err := tx.Exec(ctx, `update thesis set status = 'active' where id = $1`, thesisID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update thesis_predicate set state = 'holding', trip_count = 0, first_trip_at = null where thesis_id = $1 and predicate_id = $2`, thesisID, predicateID); err != nil {
		return nil, err
	}
	out := map[string]any{"reason": reason, "overrode_breach_on": detail["breached_on"], "how_met": detail["how_met"],
		"severity": severity, "manual_invalidation_restored_to": restored}
	b, _ := json.Marshal(out)
	if _, err := tx.Exec(ctx, `insert into thesis_event (thesis_id, predicate_id, kind, detail) values ($1, $2, 'override', $3)`, thesisID, predicateID, b); err != nil {
		return nil, err
	}
	out["thesis_id"], out["predicate_id"] = thesisID, predicateID
	return out, nil
}

func (a *api) overrideThesis(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PredicateID string `json:"predicate_id"`
		Reason      string `json:"reason"`
	}
	if err := decode(r, &in); err != nil || in.PredicateID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {predicate_id, reason}")
		return
	}
	var out map[string]any
	err := pgx.BeginFunc(r.Context(), a.pool, func(tx pgx.Tx) error {
		var err error
		out, err = OverrideBreach(r.Context(), tx, r.PathValue("id"), in.PredicateID, in.Reason)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			fail(w, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) latestBookReview(w http.ResponseWriter, r *http.Request) {
	pid, ok := a.portfolioParam(w, r)
	if !ok {
		return
	}
	var id string
	var payload json.RawMessage
	err := a.pool.QueryRow(r.Context(), `select id::text, payload from book_reviews where portfolio_id = $1 order by created_at desc limit 1`, pid).Scan(&id, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(payload)
}

func (a *api) queueBookReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PortfolioID  json.RawMessage `json:"portfolio_id"`
		WithResearch *bool           `json:"with_research"`
	}
	_ = decode(r, &in)
	pid, err := a.portfolioID(r.Context(), strings.Trim(string(in.PortfolioID), `"`))
	if err != nil {
		fail(w, err)
		return
	}
	subj := map[string]any{"portfolio_id": pid}
	if in.WithResearch != nil {
		subj["with_research"] = *in.WithResearch
	}
	id, err := a.enqueue(r.Context(), "book_review", subj, nil, queue.PriorityYou)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "kind": "book_review", "portfolio_id": pid})
}

func (a *api) subjectFacts(w http.ResponseWriter, r *http.Request) {
	rows, err := a.pool.Query(r.Context(), `select subject_id::text as subject_id, fact_pack, fact_hash, trigger_hash, built_at,
		build_seconds, coverage, failures from subject_facts where subject_id = $1`, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	row, err := pgx.CollectOneRow(rows, pgx.RowToMap)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	runs, _ := a.pool.Query(r.Context(), `select id, fact_hash, trigger_hash, built_at, changed, diff from fact_pack_runs where subject_id = $1 order by built_at desc limit 20`, r.PathValue("id"))
	if hist, err := pgx.CollectRows(runs, pgx.RowToMap); err == nil {
		row["runs"] = hist
	}
	writeJSON(w, http.StatusOK, row)
}

func (a *api) queueFacts(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	id, err := a.enqueue(r.Context(), "fact_pack", map[string]any{"subject_id": sid, "reason": "on demand"}, &sid, queue.PriorityYou)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "kind": "fact_pack"})
}
