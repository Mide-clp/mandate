package notes

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, kind, sentence string) {
	writeJSON(w, code, map[string]string{"error": kind, "sentence": sentence})
}

func oops(w http.ResponseWriter, err error) {
	log.Printf("notes: %v", err)
	problem(w, http.StatusInternalServerError, "internal", "Mandate could not read its notes. Try again in a minute.")
}

func address(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	a := r.PathValue(name)
	if _, err := wallet.ParsePublicKey(a); err != nil {
		problem(w, http.StatusBadRequest, "bad_address", "That is not a whole Solana address. Paste all of it.")
		return "", false
	}
	return a, true
}

// Public adds the read routes, open to every visitor (no sign-in):
//
//	GET /api/notes/tokens/{mint}      a coin's note from the last 24 hours, or the writing state
//	GET /api/notes/wallets/{address}  a wallet's holdings as last read, each with its note
func (s *Service) Public(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/notes/tokens/{mint}", func(w http.ResponseWriter, r *http.Request) {
		mint, ok := address(w, r, "mint")
		if !ok {
			return
		}
		out, err := s.Coin(r.Context(), mint)
		if err != nil {
			oops(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/notes/wallets/{address}", func(w http.ResponseWriter, r *http.Request) {
		a, ok := address(w, r, "address")
		if !ok {
			return
		}
		out, err := s.Wallet(r.Context(), a)
		if err != nil {
			oops(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
}

// Handler is the public routes on their own mux, for mounting outside
// sign-in.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	s.Public(mux)
	return mux
}

func read(r *http.Request, v any) error {
	err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// Internal adds the worker's routes (behind the internal token):
//
//	POST /internal/notes/claim         the oldest note waiting for words, with the measure list and its facts
//	POST /internal/notes/{id}/answer   the writer's draft; the review and number check reply
//	POST /internal/notes/costs         one AI cost row of a note
func (s *Service) Internal(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/notes/claim", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if s.Thesis != nil || (s.Killed != nil && s.Killed(ctx)) {
			// with the thesis pipeline on, notes get their words from it
			w.WriteHeader(http.StatusNoContent)
			return
		}
		left := s.BudgetLeft(ctx)
		if left <= 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		n, err := s.DB.Claim(ctx, s.now())
		if errors.Is(err, ErrNotFound) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			oops(w, err)
			return
		}
		// this note's own room: the day's limit and the note's cap
		if left = s.NoteLeft(ctx, n.ID); left <= 0 {
			_ = s.DB.Fail(ctx, n.ID, "failed", "Stopped at the note's AI limit.", nil, "")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		facts, err := s.DB.Facts(ctx, n.FactIDs)
		if err != nil {
			oops(w, err)
			return
		}
		var fl, unread []map[string]any
		for _, id := range n.FactIDs {
			f, ok := facts[id]
			if !ok {
				continue
			}
			if f.Value == nil && f.Text == nil {
				unread = append(unread, map[string]any{"measure": f.Measure, "why": f.Formula})
				continue
			}
			fl = append(fl, map[string]any{"id": f.ID, "measure": f.Measure, "label": f.Label, "value": f.Value, "text": f.Text,
				"unit": f.Unit, "display": f.Display, "as_of": f.AsOf})
		}
		var mp any
		if s.ModelInfo != nil {
			mp = s.ModelInfo(ctx)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"note":     map[string]any{"id": n.ID, "token": n.Token, "attempt": n.Attempts, "model_policy": mp},
			"measures": s.Measures(), "facts": fl, "unread": unread, "benchmark": BenchmarkFor(n.Token), "saids": Saids,
			"horizon_days": HorizonDays, "band_points": BandPoints,
			"min_conditions": MinConditions, "max_conditions": MaxConditions, "budget_left_usd": left,
		})
	})
	mux.HandleFunc("POST /internal/notes/{id}/answer", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			problem(w, http.StatusBadRequest, "bad_id", "The id is a number.")
			return
		}
		var in struct {
			Draft
			Model   string `json:"model"`
			Attempt int    `json:"attempt"`
			Error   string `json:"error"`
		}
		if err := read(r, &in); err != nil {
			problem(w, http.StatusBadRequest, "bad_body", "Send case_for, case_against, conditions, call, model and attempt.")
			return
		}
		res, err := s.Answer(r.Context(), id, in.Draft, in.Model, in.Attempt, in.Error)
		switch {
		case errors.Is(err, ErrNotFound):
			problem(w, http.StatusNotFound, "not_found", "There is no such note.")
		case errors.Is(err, ErrNotWriting):
			problem(w, http.StatusConflict, "not_writing", "This note is not waiting for words.")
		case err != nil:
			oops(w, err)
		default:
			writeJSON(w, http.StatusOK, res)
		}
	})
	mux.HandleFunc("POST /internal/notes/costs", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			NoteID    *int64  `json:"note_id"`
			Role      string  `json:"role"`
			Model     string  `json:"model"`
			TokensIn  int     `json:"tokens_in"`
			TokensOut int     `json:"tokens_out"`
			USD       float64 `json:"usd"`
		}
		if err := read(r, &in); err != nil || in.Role == "" || in.USD < 0 || in.USD > 100 {
			problem(w, http.StatusBadRequest, "bad_cost", "A cost names its role and is from $0 to $100.")
			return
		}
		if err := s.DB.AddCost(r.Context(), in.NoteID, in.Role, in.Model, in.TokensIn, in.TokensOut, in.USD); err != nil {
			oops(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}
