package api

import (
	"net/http"
	"strconv"
)

// getMessages is GET /api/messages?limit=: the team's in-app messages
// (F31), newest first, with the unread count.
func (s *Server) getMessages(w http.ResponseWriter, r *http.Request, c Ctx) {
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	ms, unread, err := s.Store.Messages(r.Context(), c.Team.ID, limit)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": ms, "unread": unread})
}

// postMessagesRead is POST /api/messages/read {ids?}: marks the given
// messages read, or every unread one when ids is absent or empty.
func (s *Server) postMessagesRead(w http.ResponseWriter, r *http.Request, c Ctx) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(r, &in); err != nil {
			problem(w, http.StatusBadRequest, "bad_body", "Send {ids: [message ids]} to mark some read, or nothing to mark all read.")
			return
		}
	}
	n, err := s.Store.MarkMessagesRead(r.Context(), c.Team.ID, in.IDs, s.now())
	if err != nil {
		internalError(w, err)
		return
	}
	_, unread, err := s.Store.Messages(r.Context(), c.Team.ID, 1)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"marked": n, "unread": unread})
}
