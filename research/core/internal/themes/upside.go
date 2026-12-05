package themes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/portfolio"
	"github.com/mide-clp/mandate/research/core/internal/validated"
)

// The theme upside pick (migration 0059): once a day, after the review,
// one job of kind theme_upside per adopted theme. The worker ranks the
// members in code and makes at most one cheap AI call per theme a day for
// the reasoning (worker/worker/themes/upside.py); it is paid from the Themes
// budget, and the theme page shows the result as Best upside now. Nothing is
// bought or queued from it: the page's actions are the operator's.

// UpsideKind is the job kind.
const UpsideKind = "theme_upside"

// queueUpside queues today's upside pick for every adopted theme that has
// none queued or run since midnight UTC, while the Themes budget has room.
// Returns how many it queued, and why none could be when that is the answer.
func queueUpside(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, string, error) {
	rows, err := pool.Query(ctx, `select t.id::text, t.subject_id::text from themes t
		where t.adopted_at is not null and t.status in ('active', 'weakening')
		  and not exists (select 1 from jobs j where j.kind = $1 and j.subject->>'theme_id' = t.id::text and j.created_at >= $2)
		order by t.adopted_at`, UpsideKind, Day(now))
	if err != nil {
		return 0, "", err
	}
	type due struct{ id, sid string }
	var want []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.sid); err != nil {
			rows.Close()
			return 0, "", err
		}
		want = append(want, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(want) == 0 {
		return 0, "", err
	}
	if why := themesHeld(ctx, pool, now); why != "" {
		return 0, "upside picks wait: " + why, nil
	}
	n := 0
	for _, d := range want {
		b, _ := json.Marshal(map[string]any{"theme_id": d.id, "reason": "daily theme review"})
		if _, err := pool.Exec(ctx, `insert into jobs (kind, subject, priority, subject_id, queued_by) values ($1, $2, 1, $3, 'mandate')`,
			UpsideKind, b, d.sid); err != nil {
			return n, "", err
		}
		n++
	}
	return n, "", nil
}

// UpsidePick is one theme's latest upside row as the theme page reads it.
type UpsidePick struct {
	ThemeID     string          `json:"theme_id"`
	Day         string          `json:"day"`
	Status      string          `json:"status"`
	Picks       json.RawMessage `json:"picks"`
	Ranked      json.RawMessage `json:"ranked"`
	Reasoning   json.RawMessage `json:"reasoning"`
	PreviousTop *string         `json:"previous_top"`
	Model       *string         `json:"model"`
	CostUSD     *float64        `json:"cost_usd"`
	Error       *string         `json:"error"`
	CreatedAt   time.Time       `json:"created_at"`
	ReasonedAt  *time.Time      `json:"reasoned_at"`
}

// ErrNoUpside is a theme with no upside row yet.
var ErrNoUpside = errors.New("no upside pick for this theme yet")

// LatestUpside reads the newest upside row of a theme, named by its id or
// its slug (the theme page's address).
func LatestUpside(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, themeID string) (*UpsidePick, error) {
	var u UpsidePick
	var day time.Time
	err := q.QueryRow(ctx, `select theme_id::text, day, status, picks, ranked, coalesce(reasoning, 'null'::jsonb), previous_top, model, cost_usd::float8,
			error, created_at, reasoned_at
		from theme_upside_picks where theme_id = (select id from themes where id::text = $1 or slug = $1 limit 1)
		order by day desc limit 1`, themeID).Scan(&u.ThemeID, &day, &u.Status, &u.Picks, &u.Ranked,
		&u.Reasoning, &u.PreviousTop, &u.Model, &u.CostUSD, &u.Error, &u.CreatedAt, &u.ReasonedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoUpside
	}
	if err != nil {
		return nil, err
	}
	u.Day = day.Format("2006-01-02")
	return &u, nil
}

func registerUpsideRoutes(mux *http.ServeMux, a *handler) {
	mux.HandleFunc("GET /api/themes/{id}/upside", a.upside)
	mux.HandleFunc("POST /api/themes/{id}/upside/research", a.write(a.upsideResearch))
}

// upside is GET /api/themes/{id}/upside: the newest pick with every
// member's figures and the reasoning. A theme with none yet answers 200
// with pick null, so the page can say when the first one comes.
func (a *handler) upside(w http.ResponseWriter, r *http.Request) {
	u, err := LatestUpside(r.Context(), a.pool, r.PathValue("id"))
	if errors.Is(err, ErrNoUpside) {
		writeJSON(w, http.StatusOK, map[string]any{"theme_id": r.PathValue("id"), "pick": nil,
			"line": "No upside pick yet: the first comes after the next daily theme review, for an adopted theme."})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"theme_id": u.ThemeID, "pick": u})
}

// upsideResearch is Research this on a pick: the operator's own deep dive
// of the picked member (portfolio.QueueDeepDive, trigger theme_upside), only
// for a subject the theme's newest pick names and only while it is
// validated, as every member of an adopted theme is.
func (a *handler) upsideResearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		SubjectID string `json:"subject_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SubjectID == "" {
		writeErr(w, http.StatusBadRequest, "body must be {subject_id: string}")
		return
	}
	u, err := LatestUpside(ctx, a.pool, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "This theme has no upside pick to research.")
		return
	}
	var picks []struct {
		SubjectID string `json:"subject_id"`
	}
	_ = json.Unmarshal(u.Picks, &picks)
	named := false
	for _, p := range picks {
		named = named || p.SubjectID == in.SubjectID
	}
	if !named {
		writeErr(w, http.StatusBadRequest, "That asset is not one of this theme's picks.")
		return
	}
	if !validated.Is(ctx, a.pool, in.SubjectID) {
		writeErr(w, http.StatusConflict, "That asset is no longer validated (its theme was closed or it left the theme).")
		return
	}
	res, err := portfolio.QueueDeepDive(ctx, a.pool, in.SubjectID, UpsideKind, "user")
	switch {
	case errors.Is(err, portfolio.ErrAlreadyQueued):
		writeJSON(w, http.StatusOK, map[string]any{"job": res.Job, "existing": true, "line": "A deep dive of it is already queued."})
	case errors.Is(err, portfolio.ErrKillSwitch):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		fail(w, fmt.Errorf("research: %w", err))
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"job": res.Job, "existing": false, "line": "Deep dive queued."})
	}
}
