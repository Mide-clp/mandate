package api

import (
	"log"
	"net/http"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// getPublicActivity is GET /api/activity?f=all|notes|checks|results (S22):
// what Mandate did on the coins it has notes on, newest first, public and
// read-only. A team's own event log keeps its address, /api/t/{team}/activity.
func (s *Server) getPublicActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		problem(w, http.StatusMethodNotAllowed, "method", "Activity can only be read.")
		return
	}
	out, err := s.Activity.Build(r.Context(), r.URL.Query().Get("f"))
	if err != nil {
		log.Printf("activity: %s", clients.RedactText(err.Error()))
		problem(w, http.StatusInternalServerError, "internal", "Mandate could not list what it did just now. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
