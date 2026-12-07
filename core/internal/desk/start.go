package desk

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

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
	// Dives is how many new coins for research in depth the wallet has
	// brought today, of its daily number. Nil: not counted.
	Dives func(ctx context.Context, wallet string) (used, of int, ok bool)
	// Did is told of research in depth a wallet started (its Activity).
	Did func(ctx context.Context, wallet, mint, symbol string)
	// Paused says that no new research starts now. Nil: never.
	Paused func(ctx context.Context) bool
	// Progress reads a coin's research in depth as it stands (by address).
	// Nil: no progress is read, and a coin the engine has is not researched
	// again from here.
	Progress func(ctx context.Context, mint, symbol string) (DiveProgress, error)
	Now      func() time.Time
}

func (s *Starter) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Dive is the answer to POST /api/coin/{q}/dive.
type Dive struct {
	State string `json:"state"` // queued, fresh, limit or paused
	Line  string `json:"line"`
	// ResearchedAt is when the coin's latest research in depth was written
	// (set with fresh, and whenever there is one).
	ResearchedAt *time.Time `json:"researched_at"`
	// ResetsAt is when the wallet may ask again (set with limit).
	ResetsAt *time.Time `json:"resets_at"`
	// Progress is the research as it stands; GET /api/coin/{q}/dive answers
	// it alone, for the page to read again while it runs.
	Progress *DiveProgress `json:"progress"`
	// started, mint and symbol say this request started the research (for
	// Starter.Did); never sent.
	started      bool
	mint, symbol string
	// Left and Of are the wallet's new coins for research in depth still
	// open today, of its daily number (GET /api/dives); nil when unknown.
	Left *int `json:"left"`
	Of   *int `json:"of"`
}

// DivesLeft is the answer to GET /api/dives: a signed-in wallet's new coins
// for research in depth still open today, of its daily number.
type DivesLeft struct {
	Left int    `json:"left"`
	Of   int    `json:"of"`
	Line string `json:"line,omitempty"`
}

// DivesUsedLine is said when a wallet has no new coin left today.
const DivesUsedLine = "No more research in depth until 00:00 UTC."

// Left reads the wallet's count (Starter.Dives); ok is false when it
// cannot be read.
func (s *Starter) Left(ctx context.Context, wallet string) (DivesLeft, bool) {
	if s.Dives == nil || wallet == "" {
		return DivesLeft{}, false
	}
	used, of, ok := s.Dives(ctx, wallet)
	if !ok || of <= 0 {
		return DivesLeft{}, false
	}
	d := DivesLeft{Left: max(0, of-used), Of: of}
	if d.Left == 0 {
		d.Line = DivesUsedLine
	}
	return d, true
}

// DivesHandler serves GET /api/dives: 401 signed out.
func (s *Starter) DivesHandler(w http.ResponseWriter, r *http.Request) {
	wallet := ""
	if s.Signed != nil {
		wallet = s.Signed(r)
	}
	if wallet == "" {
		writeStart(w, http.StatusUnauthorized, map[string]string{"error": "sign_in", "sentence": DiveSignInLine})
		return
	}
	d, ok := s.Left(r.Context(), wallet)
	if !ok {
		writeStart(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable", "sentence": "Mandate cannot count your research in depth right now. Try again in a minute."})
		return
	}
	writeStart(w, http.StatusOK, d)
}

// FreshFor is how long a coin's research in depth counts as new: a wallet
// that asks sooner is shown it instead of starting another.
const FreshFor = 72 * time.Hour

// DiveProgress is a coin's research in depth as it stands.
type DiveProgress struct {
	State string `json:"state"` // none, queued, running, done
	Line  string `json:"line"`
	// Steps are the parts of the research in the order the page shows them.
	Steps      []DiveStep `json:"steps"`
	StepsDone  int        `json:"steps_done"`
	StartedAt  *time.Time `json:"started_at"`
	ExpectedBy *time.Time `json:"expected_by"`
	// ResearchedAt is when the latest finished research was written.
	ResearchedAt *time.Time `json:"researched_at"`
}

// DiveStep is one part of the research: waiting, running or done.
type DiveStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	State string `json:"state"`
}

// The lines a request for research in depth answers with.
const (
	DiveSignInLine = "Sign in with a wallet to have Mandate research this coin in depth."
	DivePausedLine = "Mandate is not starting new research right now."
	DiveMineLine   = "No more research in depth until 00:00 UTC."
	DiveFullLine   = "Mandate has taken on all the new coins it researches in a day. Ask again after 00:00 UTC."
	DiveOffLine    = "Mandate could not start the research just now. Try again in a minute."
)

// requester is the research engine when it can say what a request did.
type requester interface {
	Request(ctx context.Context, mint, symbol, via string) string
}

// redoer is the research engine when it can research a coin it has again.
type redoer interface {
	Redo(ctx context.Context, mint string) string
}

// StartDive asks for research in depth on a coin, whether or not it has
// its note, for a signed-in person and inside that wallet's daily share.
// A coin being researched now answers queued and uses no share; one
// researched in the last FreshFor answers fresh with its date; an older one
// is researched again. ok is false for a text that is no coin on Solana.
func (s *Starter) StartDive(ctx context.Context, q string) (d Dive, ok bool, err error) {
	c, err := s.Desk.Coin(ctx, q)
	if err != nil || c.Mint == "" {
		return d, false, err
	}
	name := orShort(c.Symbol, c.Mint)
	now := s.now()
	p := s.progress(ctx, c.Mint, c.Symbol)
	answer := func(state, line string) Dive {
		d := Dive{State: state, Line: line, Progress: p}
		if p != nil {
			d.ResearchedAt = p.ResearchedAt
		}
		return d
	}
	limit := func(line string) Dive {
		d := answer("limit", line)
		reset := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
		d.ResetsAt = &reset
		return d
	}
	if p != nil && (p.State == "queued" || p.State == "running") {
		return answer("queued", "Mandate is already researching "+name+" in depth. It shows on this page when it is done."), true, nil
	}
	if p != nil && p.ResearchedAt != nil && now.Sub(*p.ResearchedAt) < FreshFor {
		return answer("fresh", "Mandate researched "+name+" in depth on "+p.ResearchedAt.UTC().Format("2 Jan at 15:04 UTC")+
			". It researches a coin again after three days, or sooner when its facts change."), true, nil
	}
	if s.Paused != nil && s.Paused(ctx) {
		return answer("paused", DivePausedLine), true, nil
	}
	rq, can := s.Desk.Research.(requester)
	if !can {
		return answer("limit", DiveOffLine), true, nil
	}
	got := rq.Request(ctx, c.Mint, c.Symbol, research.ViaCoin)
	if got == research.BringHave && p != nil {
		// the engine has the coin, and nothing is running or new: research
		// it again (a coin still on its way answers off, and stays have)
		if rd, can := s.Desk.Research.(redoer); can {
			if again := rd.Redo(ctx, c.Mint); again != research.BringOff {
				got = again
			}
		}
	}
	switch got {
	case research.BringQueued:
		p = s.progress(ctx, c.Mint, c.Symbol)
		d := answer("queued", "Mandate has started researching "+name+" in depth. It shows on this page when it is done.")
		d.started, d.mint, d.symbol = true, c.Mint, c.Symbol
		return d, true, nil
	case research.BringHave:
		return answer("queued", "Mandate is already researching "+name+" in depth. It shows on this page when it is done."), true, nil
	case research.BringLimit:
		return limit(DiveMineLine), true, nil
	case research.BringFull:
		return limit(DiveFullLine), true, nil
	}
	return answer("limit", DiveOffLine), true, nil
}

// progress is the coin's research as it stands, or nil when it cannot be read.
func (s *Starter) progress(ctx context.Context, mint, symbol string) *DiveProgress {
	if s.Progress == nil {
		return nil
	}
	p, err := s.Progress(ctx, mint, symbol)
	if err != nil {
		log.Printf("desk: dive progress on %s: %s", orShort(symbol, mint), clients.RedactText(err.Error()))
		return nil
	}
	return &p
}

// DiveNow answers GET /api/coin/{q}/dive: the coin's research as it stands.
func (s *Starter) DiveNow(ctx context.Context, q string) (p DiveProgress, ok bool, err error) {
	c, err := s.Desk.Coin(ctx, q)
	if err != nil || c.Mint == "" {
		return p, false, err
	}
	if s.Progress == nil {
		return DiveProgress{State: "none", Steps: []DiveStep{}}, true, nil
	}
	p, err = s.Progress(ctx, c.Mint, c.Symbol)
	return p, err == nil, err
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
// the coin's note and answers the coin as GET /api/coin/{q} does. It also
// adds POST /api/coin/{q}/dive (StartDive).
func (s *Starter) WithStart(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method == http.MethodPost && strings.HasPrefix(p, "/api/coin/") && strings.HasSuffix(p, "/dive") {
			s.dive(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/dive"))
			return
		}
		if r.Method == http.MethodGet && strings.HasPrefix(p, "/api/coin/") && strings.HasSuffix(p, "/dive") {
			s.diveNow(w, r, strings.TrimSuffix(strings.TrimPrefix(p, "/api/coin/"), "/dive"))
			return
		}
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

// dive is POST /api/coin/{q}/dive.
func (s *Starter) dive(w http.ResponseWriter, r *http.Request, q string) {
	if q == "" || strings.Contains(q, "/") || len(q) > 64 {
		writeStart(w, http.StatusNotFound, map[string]string{"error": "not_found", "sentence": "There is nothing here."})
		return
	}
	if s.Signed == nil || s.Signed(r) == "" {
		writeStart(w, http.StatusUnauthorized, map[string]string{"error": "sign_in", "sentence": DiveSignInLine})
		return
	}
	d, ok, err := s.StartDive(r.Context(), q)
	switch {
	case err != nil:
		log.Printf("desk: dive: %s", clients.RedactText(err.Error()))
		writeStart(w, http.StatusInternalServerError, map[string]string{"error": "internal", "sentence": DiveOffLine})
	case !ok:
		writeStart(w, http.StatusNotFound, map[string]string{"error": "not_found", "sentence": "Mandate knows no coin on Solana by that name or address."})
	default:
		if d.started && s.Did != nil {
			s.Did(r.Context(), s.Signed(r), d.mint, d.symbol)
		}
		if c, ok := s.Left(r.Context(), s.Signed(r)); ok {
			d.Left, d.Of = &c.Left, &c.Of
		}
		writeStart(w, http.StatusOK, d)
	}
}

func (s *Starter) diveNow(w http.ResponseWriter, r *http.Request, q string) {
	if q == "" || strings.Contains(q, "/") || len(q) > 64 {
		writeStart(w, http.StatusNotFound, map[string]string{"error": "not_found", "sentence": "There is nothing here."})
		return
	}
	p, ok, err := s.DiveNow(r.Context(), q)
	switch {
	case err != nil:
		log.Printf("desk: dive progress: %s", clients.RedactText(err.Error()))
		writeStart(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable", "sentence": "Mandate cannot show the research's progress right now. Try again in a minute."})
	case !ok:
		writeStart(w, http.StatusNotFound, map[string]string{"error": "not_found", "sentence": "Mandate knows no coin on Solana by that name or address."})
	default:
		writeStart(w, http.StatusOK, p)
	}
}

func writeStart(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
