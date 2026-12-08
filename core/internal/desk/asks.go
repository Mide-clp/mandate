package desk

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/research"
)

// Question bounds, in characters.
const (
	MinQuestion = 3
	MaxQuestion = 400
)

// Asker puts a signed-in person's question about a coin to the research
// engine: POST /api/coin/{q}/asks {question}. The answer appears among the
// coin's asks on GET /api/coin/{q}.
type Asker struct {
	Desk *Service
	// Ask is the research engine's ask (research.Seam.Ask); nil: closed.
	Ask func(ctx context.Context, mint, question, wallet string) error
	// Signed is the wallet signed in on the request, or "".
	Signed func(r *http.Request) string
}

// WithAsks adds POST /api/coin/{q}/asks to h.
func (a *Asker) WithAsks(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodPost || !strings.HasPrefix(p, "/api/coin/") || !strings.HasSuffix(p, "/asks") {
			h.ServeHTTP(w, r)
			return
		}
		q := strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/asks")
		if q == "" || strings.Contains(q, "/") || len(q) > 64 {
			writeStart(w, http.StatusNotFound, line("not_found", "There is nothing here."))
			return
		}
		if a.Signed == nil || a.Signed(r) == "" {
			writeStart(w, http.StatusUnauthorized, line("sign_in", "Sign in with your wallet to ask about a coin."))
			return
		}
		var in struct {
			Question string `json:"question"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			writeStart(w, http.StatusBadRequest, line("bad_body", "Send the question as {\"question\": \"...\"}."))
			return
		}
		qs := strings.TrimSpace(in.Question)
		if n := utf8.RuneCountInString(qs); n < MinQuestion || n > MaxQuestion {
			writeStart(w, http.StatusBadRequest, line("bad_question", "Ask in one question of up to 400 characters."))
			return
		}
		ctx := r.Context()
		c, err := a.Desk.Coin(ctx, q)
		if err != nil {
			log.Printf("desk: ask: %s", clients.RedactText(err.Error()))
			writeStart(w, http.StatusInternalServerError, line("internal", "Mandate could not take the question just now. Try again in a minute."))
			return
		}
		switch c.State {
		case StateNotFound, StateNotSolana:
			writeStart(w, http.StatusNotFound, line("not_found", "Mandate cannot find that coin."))
			return
		case StateDead:
			writeStart(w, http.StatusConflict, line("not_researched", c.Line))
			return
		}
		sym := orShort(c.Symbol, c.Mint)
		if a.Ask == nil {
			writeStart(w, http.StatusServiceUnavailable, line("closed", "Mandate is not taking questions right now."))
			return
		}
		err = a.Ask(ctx, c.Mint, qs, a.Signed(r))
		var ref research.Refused
		switch {
		case err == nil:
		case errors.Is(err, research.ErrNotSent):
			writeStart(w, http.StatusConflict, line("not_yet", "Mandate is still researching "+sym+". Ask again once its research is ready."))
			return
		case errors.Is(err, research.ErrOff):
			writeStart(w, http.StatusServiceUnavailable, line("closed", "Mandate is not taking questions right now."))
			return
		case errors.Is(err, research.ErrCap):
			writeStart(w, http.StatusTooManyRequests, line("limit", "Mandate has taken all the new coins it can today. Ask about "+sym+" after 00:00 UTC."))
			return
		case errors.As(err, &ref) && ref.Code == http.StatusTooManyRequests:
			log.Printf("desk: ask on %s refused: %s", sym, clients.RedactText(err.Error()))
			writeStart(w, http.StatusTooManyRequests, line("limit", "You've reached today's limit for questions. More at 00:00 UTC."))
			return
		default:
			log.Printf("desk: ask on %s: %s", sym, clients.RedactText(err.Error()))
			writeStart(w, http.StatusServiceUnavailable, line("unavailable", "Mandate cannot answer questions right now. Try again later."))
			return
		}
		after, err := a.Desk.Coin(ctx, q)
		if err != nil {
			after = c
		}
		writeStart(w, http.StatusCreated, after)
	})
}

func line(kind, sentence string) map[string]string {
	return map[string]string{"error": kind, "sentence": sentence}
}
