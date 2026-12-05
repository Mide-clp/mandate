// Package admin is Running Mandate for the admin wallets: the switches for
// each part of the service, and what the AI work cost today.
//
//	GET /api/admin/controls         every part: {part, label, help, on, by, at}
//	PUT /api/admin/controls/{part}  {on: true|false}
//	GET /api/admin/costs            [{label, usd, cap_usd}]
//
// A part that is off starts no new work; what is running finishes. Every
// route answers 401 signed out and 403 for a wallet that is not an admin's.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
)

// Parts, in the page's order.
const (
	Everything   = "everything"
	Notes        = "notes"
	Dives        = "dives"
	Questions    = "questions"
	WalletReview = "wallet_review"
	Fixes        = "fixes"
)

// Part is one switch.
type Part struct {
	Part  string     `json:"part"`
	Label string     `json:"label"`
	Help  string     `json:"help"`
	On    bool       `json:"on"`
	By    string     `json:"by,omitempty"` // the admin wallet that last switched it, short
	At    *time.Time `json:"at,omitempty"`
	// Known is false when the part's state could not be read (the research
	// engine did not answer); On is then not to be trusted.
	Known bool `json:"known"`
}

var parts = []Part{
	{Part: Everything, Label: "Everything", Help: "Off: nothing new starts anywhere. Checks, notes, research, questions and fixes all wait."},
	{Part: Notes, Label: "Notes", Help: "Writing a coin's note. Off: no new note starts; the daily checks of conditions go on."},
	{Part: Dives, Label: "Deep dives", Help: "Four researchers and the case against, on one coin. Off: no new deep dive starts."},
	{Part: Questions, Label: "Questions", Help: "Answering a signed-in wallet's question about a coin. Off: questions wait."},
	{Part: WalletReview, Label: "Wallet review", Help: "The daily review of a wallet's researched coins. Off: no new review starts."},
	{Part: Fixes, Label: "Fixes", Help: "Proposing a fix in Squads for a broken rule. Off: no new fix is proposed."},
}

// engineStage is the research engine's switch behind a part.
var engineStage = map[string]string{Everything: "all", Dives: "research", Questions: "asks", WalletReview: "portfolio"}

// setting is Mandate's own switch behind a part (true: paused).
var setting = map[string]string{Everything: "kill_switch", Notes: "pause_notes", Fixes: "pause_propose"}

// Engine is the research engine's switches and spending (research.Seam).
type Engine interface {
	// Stages says which of the engine's stages are paused.
	Stages(ctx context.Context) (map[string]bool, error)
	// SetStage pauses or resumes one.
	SetStage(ctx context.Context, stage string, paused bool) error
	// Money is what the engine spent on AI today and its day's limit.
	Money(ctx context.Context) (spent, limit float64, err error)
}

// Cost is one line of today's AI spending.
type Cost struct {
	Label  string   `json:"label"`
	USD    float64  `json:"usd"`
	CapUSD *float64 `json:"cap_usd"`
}

// Service serves the admin routes.
type Service struct {
	Pool *pgxpool.Pool
	// Engine is nil when research is off: its parts read off and cannot
	// be switched.
	Engine Engine
	// Who is the signed-in wallet in short form, and whether it is an
	// admin's.
	Who func(r *http.Request) (short string, signed, admin bool)
	// SameOrigin says whether a change came from Mandate's own pages.
	SameOrigin func(r *http.Request) bool
	// NotesToday is what the notes spent on AI today and their day's limit.
	NotesToday func(ctx context.Context) (spent, limit float64, err error)
}

func (s *Service) paused(ctx context.Context, key string) (bool, error) {
	var on bool
	err := s.Pool.QueryRow(ctx, `select coalesce((select value = 'true'::jsonb from public.settings where key = $1), false)`, key).Scan(&on)
	return on, err
}

// Controls reads every part.
func (s *Service) Controls(ctx context.Context) []Part {
	out := make([]Part, len(parts))
	copy(out, parts)
	var stages map[string]bool
	engineOK := false
	if s.Engine != nil {
		if got, err := s.Engine.Stages(ctx); err == nil {
			stages, engineOK = got, true
		}
	}
	for i := range out {
		p := &out[i]
		p.On, p.Known = true, true
		if key, ok := setting[p.Part]; ok {
			off, err := s.paused(ctx, key)
			if err != nil {
				p.Known = false
			}
			p.On = !off
		}
		if st, ok := engineStage[p.Part]; ok && p.Part != Everything {
			switch {
			case s.Engine == nil:
				p.On = false
			case !engineOK:
				p.Known = false
			default:
				p.On = !stages[st]
			}
		}
		var by string
		var at time.Time
		err := s.Pool.QueryRow(ctx, `select by, at from mandate.admin_event where part = $1 order by at desc, id desc limit 1`, p.Part).Scan(&by, &at)
		if err == nil {
			p.By, p.At = by, &at
		} else if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("admin: %s", clients.RedactText(err.Error()))
		}
	}
	return out
}

// ErrUnknown is a part that does not exist; ErrEngine is the research
// engine not taking the change.
var (
	ErrUnknown = errors.New("no such part")
	ErrEngine  = errors.New("the research engine did not take the change")
)

// Set switches a part on or off and records who did.
func (s *Service) Set(ctx context.Context, part string, on bool, by string) error {
	key, mine := setting[part]
	st, engine := engineStage[part]
	if !mine && !engine {
		return ErrUnknown
	}
	if engine && s.Engine == nil && part != Everything {
		return ErrEngine
	}
	// the engine first: if it does not answer, nothing has changed
	if engine && s.Engine != nil {
		if err := s.Engine.SetStage(ctx, st, !on); err != nil {
			log.Printf("admin: %s: %s", part, clients.RedactText(err.Error()))
			return ErrEngine
		}
	}
	if mine {
		if _, err := s.Pool.Exec(ctx, `insert into public.settings (key, value) values ($1, $2::jsonb)
			on conflict (key) do update set value = excluded.value, updated_at = now()`, key, map[bool]string{true: "true", false: "false"}[!on]); err != nil {
			return err
		}
	}
	_, err := s.Pool.Exec(ctx, `insert into mandate.admin_event (part, is_on, by) values ($1, $2, $3)`, part, on, by)
	return err
}

// Costs is today's AI spending, one line a kind of work.
func (s *Service) Costs(ctx context.Context) []Cost {
	out := []Cost{}
	if s.NotesToday != nil {
		if spent, limit, err := s.NotesToday(ctx); err == nil {
			out = append(out, Cost{Label: "Notes", USD: spent, CapUSD: &limit})
		}
	}
	if s.Engine != nil {
		if spent, limit, err := s.Engine.Money(ctx); err == nil {
			out = append(out, Cost{Label: "Deep dives and questions", USD: spent, CapUSD: &limit})
		}
	}
	return out
}

// Handler serves /api/admin/.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/admin/controls", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, map[string]any{"parts": s.Controls(r.Context())})
	})
	mux.HandleFunc("PUT /api/admin/controls/{part}", func(w http.ResponseWriter, r *http.Request) {
		if s.SameOrigin != nil && !s.SameOrigin(r) {
			say(w, http.StatusForbidden, "foreign", "This request did not come from Mandate's pages.")
			return
		}
		var in struct {
			On *bool `json:"on"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.On == nil {
			say(w, http.StatusBadRequest, "bad_body", "Send {on: true} or {on: false}.")
			return
		}
		short, _, _ := s.Who(r)
		switch err := s.Set(r.Context(), r.PathValue("part"), *in.On, short); {
		case errors.Is(err, ErrUnknown):
			say(w, http.StatusNotFound, "not_found", "There is no such part.")
		case errors.Is(err, ErrEngine):
			say(w, http.StatusBadGateway, "engine", "Mandate could not reach its research just now, so nothing was changed. Try again in a minute.")
		case err != nil:
			log.Printf("admin: %s", clients.RedactText(err.Error()))
			say(w, http.StatusInternalServerError, "internal", "The change was not saved. Try again in a minute.")
		default:
			write(w, http.StatusOK, map[string]any{"parts": s.Controls(r.Context())})
		}
	})
	mux.HandleFunc("GET /api/admin/costs", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, s.Costs(r.Context()))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, signed, admin := s.Who(r)
		switch {
		case !signed:
			say(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet to do this.")
		case !admin:
			say(w, http.StatusForbidden, "not_admin", "This is open to admin wallets only.")
		default:
			mux.ServeHTTP(w, r)
		}
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func say(w http.ResponseWriter, code int, key, sentence string) {
	write(w, code, map[string]string{"error": key, "sentence": sentence})
}
