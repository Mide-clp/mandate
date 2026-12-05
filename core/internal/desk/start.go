package desk

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/notes"
)

// StartLine is the one line when a note cannot start for a reason other
// than the day's limits (no key, Stop everything, the AI provider turning
// notes away).
const StartLine = "Mandate could not start the note just now. Try again in a minute."

// ErrDayLimit marks a start refused by the day's limits (the notes' daily
// count or AI allowance): the line is LimitLine.
var ErrDayLimit = errors.New("the day's note limits are reached")

// Starter starts notes from the coin desk.
type Starter struct {
	Desk *Service
	// StartNote queues the coin's note; an error wrapping ErrDayLimit is a
	// day's limit. Nil: notes cannot start.
	StartNote func(ctx context.Context, t notes.Token) error
}

// Start starts a coin's note for anyone, inside the backend's limits, and
// returns the coin as it now stands. A coin that has a note, or is being
// written, is returned as it is. One that cannot be researched (dead, not
// found, not on Solana) is returned with that state. When a note cannot
// start, the state is limit (with its line) or thin, never none.
func (s *Starter) Start(ctx context.Context, q string) (Coin, error) {
	c, err := s.Desk.Coin(ctx, q)
	if err != nil || c.State != StateNone {
		return c, err
	}
	if s.StartNote == nil {
		c.State, c.Line = StateLimit, StartLine
		return c, nil
	}
	if err := s.StartNote(ctx, notes.Token{Mint: c.Mint, Symbol: c.Symbol, Name: c.Name}); err != nil {
		log.Printf("desk: note on %s not started: %s", orShort(c.Symbol, c.Mint), clients.RedactText(err.Error()))
		c.State, c.Line = StateLimit, StartLine
		if errors.Is(err, ErrDayLimit) {
			c.Line = LimitLine
		}
		return c, nil
	}
	after, err := s.Desk.Coin(ctx, q)
	if err != nil {
		return c, err
	}
	if after.State == StateNone { // queued and already turned away
		after.State, after.Line = StateLimit, StartLine
	}
	return after, nil
}

func orShort(sym, mint string) string {
	if sym != "" {
		return sym
	}
	return notes.ShortAddress(mint)
}

// WithStart adds POST /api/coin/{q}/note to the desk's handler: it starts
// the coin's note and answers the coin as GET /api/coin/{q} does.
func (s *Starter) WithStart(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodPost || !strings.HasPrefix(p, "/api/coin/") || !strings.HasSuffix(p, "/note") {
			h.ServeHTTP(w, r)
			return
		}
		q := strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/note")
		if q == "" || strings.Contains(q, "/") || len(q) > 64 {
			writeStart(w, http.StatusNotFound, map[string]string{"error": "not_found", "sentence": "There is nothing here."})
			return
		}
		c, err := s.Start(r.Context(), q)
		if err != nil {
			log.Printf("desk: start: %s", clients.RedactText(err.Error()))
			writeStart(w, http.StatusInternalServerError, map[string]string{"error": "internal", "sentence": "Mandate could not start the note just now. Try again in a minute."})
			return
		}
		writeStart(w, http.StatusOK, c)
	})
}

func writeStart(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
