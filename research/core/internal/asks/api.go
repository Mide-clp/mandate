package asks

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	authz "github.com/mide-clp/mandate/research/platform/go/auth"
)

// API serves the asset page's Ask Mandate. Reads are GET and open like
// the rest of the API; every write goes through the guard.
type API struct {
	Pool  *pgxpool.Pool
	Guard *authz.Guard
	Now   func() time.Time
}

// RegisterRoutes adds the ask routes.
func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool, guard *authz.Guard) *API {
	a := &API{Pool: pool, Guard: guard}
	mux.HandleFunc("GET /api/subjects/{id}/asks", a.list)
	mux.HandleFunc("POST /api/subjects/{id}/asks", a.write(a.create))
	mux.HandleFunc("GET /api/asks/{id}", a.one)
	mux.HandleFunc("POST /api/asks/{id}/proposals/{seq}/decide", a.write(a.decide))
	return a
}

func (a *API) write(next http.HandlerFunc) http.HandlerFunc {
	if a.Guard == nil {
		return next
	}
	return a.Guard.Wrap(next)
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now().UTC()
	}
	return time.Now().UTC()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	var r Refusal
	switch {
	case errors.As(err, &r):
		writeJSON(w, r.Code, map[string]any{"error": r.Text})
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Not found: no such asset, question or proposal."})
	default:
		log.Printf("asks api: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Something went wrong reading or writing the questions."})
	}
}

// ListView is GET /api/subjects/{id}/asks: what a question costs now and the
// asset's questions, newest first.
type ListView struct {
	SubjectID string `json:"subject_id"`
	Quote     Quote  `json:"quote"`
	Open      bool   `json:"open"`
	Asks      []*Ask `json:"asks"`
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := a.now()
	asks, err := ListFor(r, a.Pool, id, now)
	if err != nil {
		fail(w, err)
		return
	}
	out := ListView{SubjectID: id, Quote: ReadQuote(r.Context(), a.Pool, now), Asks: asks}
	for _, x := range asks {
		if x.Status == "queued" || x.Status == "running" {
			out.Open = true
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ListFor reads up to 20 questions; an unknown asset is ErrNotFound.
func ListFor(r *http.Request, pool *pgxpool.Pool, id string, now time.Time) ([]*Ask, error) {
	var ok bool
	if err := pool.QueryRow(r.Context(), `select exists (select 1 from subjects where id::text = $1)`, id).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	return List(r.Context(), pool, id, 20, now)
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Send the question as JSON: question, compare_subject_id and fresh."})
		return
	}
	out, err := Create(r.Context(), a.Pool, r.PathValue("id"), in, a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *API) one(w http.ResponseWriter, r *http.Request) {
	x, err := Get(r.Context(), a.Pool, r.PathValue("id"), a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, x)
}

func (a *API) decide(w http.ResponseWriter, r *http.Request) {
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err != nil || seq < 1 {
		fail(w, ErrNotFound)
		return
	}
	var in struct {
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Decide with accept or deny."})
		return
	}
	out, err := Decide(r.Context(), a.Pool, r.PathValue("id"), seq, in.Decision, "you", a.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
