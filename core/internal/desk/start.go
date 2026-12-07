package desk

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
)

// StartLine is the one line when a note cannot start for a reason other
// than the day's limits (no key, Stop everything, the AI provider turning
// notes away).
const StartLine = "Mandate could not start the note just now. Try again in a minute."

// PausedLine is the line when notes are switched off (the same words as
// GET /api/status notes_line).
const PausedLine = "Mandate is not writing new notes right now. The notes already written stay as they are."

// ErrDayLimit marks a start refused by the day's limits (the notes' daily
// count or AI allowance): the line is LimitLine.
var ErrDayLimit = notes.ErrDayLimit

// Starter starts notes from the coin desk.
type Starter struct {
	Desk *Service
	// StartNote queues the coin's note; an error wrapping ErrDayLimit is a
	// day's limit. Nil: notes cannot start.
	StartNote func(ctx context.Context, t notes.Token) error
	// Signed is the wallet signed in on the request, or "". Nil: nobody
	// is signed in, and no coin is researched anyway.
	Signed func(r *http.Request) string
}

// AnywayLine is the line when "research it anyway" is asked signed out.
const AnywayLine = "Sign in with a wallet to have this coin researched anyway."

// SignInLine is said to a visitor who asks for a coin's note.
const SignInLine = "Sign in with a wallet to have Mandate research this coin."

// Start starts a coin's note for anyone, inside the backend's limits, and
// returns the coin as it now stands. A coin that has a note, or is being
// written, is returned as it is. One that cannot be researched (dead, not
// found, not on Solana) is returned with that state. When a note cannot
// start, the state is limit (with its line) or thin, never none.
func (s *Starter) Start(ctx context.Context, q string) (Coin, error) {
	return s.start(ctx, q, false)
}

// StartAnyway is Start for a signed-in person who asks for a coin the
// rules leave out for its market: the note starts all the same, inside
// the same limits, and the coin goes to the research engine. A coin
// CoinGecko does not list has nothing to read and stays as it is.
func (s *Starter) StartAnyway(ctx context.Context, q string) (Coin, error) {
	return s.start(ctx, q, true)
}

func (s *Starter) start(ctx context.Context, q string, anyway bool) (Coin, error) {
	c, err := s.Desk.Coin(ctx, q)
	anyway = anyway && c.State == StateDead && c.Rule == holdingrules.NoMarket && c.Mint != ""
	if err != nil || (c.State != StateNone && c.State != StateStopped && !anyway) {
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
		} else if errors.Is(err, notes.ErrPaused) {
			c.Line = PausedLine
		}
		return c, nil
	}
	if anyway && s.Desk.Research != nil {
		s.Desk.Research.Bring(ctx, c.Mint, c.Symbol, research.ViaCoin)
	}
	after, err := s.Desk.Coin(ctx, q)
	if err != nil {
		return c, err
	}
	if after.State == StateNone || (anyway && after.State == StateDead) { // queued and already turned away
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
		// A coin's research is shared by everyone who opens it, so only a
		// signed-in wallet asks for it, inside that wallet's daily count.
		if s.Signed == nil || s.Signed(r) == "" {
			sentence := SignInLine
			if r.URL.Query().Get("anyway") != "" {
				sentence = AnywayLine
			}
			writeStart(w, http.StatusUnauthorized, map[string]string{"error": "sign_in", "sentence": sentence})
			return
		}
		start := s.Start
		if r.URL.Query().Get("anyway") != "" {
			start = s.StartAnyway
		}
		c, err := start(r.Context(), q)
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
