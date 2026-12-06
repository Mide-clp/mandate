// Package admin is Running Mandate for the admin wallets: the switches for
// each part of the service, and what the AI work cost today.
//
//	GET /api/admin/controls         every part: {part, label, help, on, by, at}
//	PUT /api/admin/controls/{part}  {on: true|false}
//	GET /api/admin/costs            [{label, usd, cap_usd}]
//	GET /api/admin/queue            [{job, coin, asked_at, state_words, retry}]
//	GET /api/admin/holdings-rules   {rules, saved, by, at}
//	PUT /api/admin/holdings-rules   {min_value, min_trades_24h, min_pool_usd, max_coins}
//
// A part that is off starts no new work; what is running finishes. Every
// route answers 401 signed out and 403 for a wallet that is not an admin's.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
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
	// Queue is the engine's work that is running or waiting.
	Queue(ctx context.Context) ([]Job, error)
}

// Job is one piece of work that is running, waiting, or was turned away
// today.
type Job struct {
	Job        string    `json:"job"`  // "Note", "Deep dive", "Question"
	Coin       string    `json:"coin"` // its ticker, else its short address
	AskedAt    time.Time `json:"asked_at"`
	StateWords string    `json:"state_words"`
	// Retry: it did not finish and Mandate tries it again by itself (the
	// page says so in its own line, so StateWords never does).
	Retry bool `json:"retry"`
}

// Queue is the work in hand: notes being written and those turned away
// today (they are tried again once the AI provider takes calls), then the
// research engine's running and waiting work. Newest first.
func (s *Service) Queue(ctx context.Context) []Job {
	out := []Job{}
	rows, err := s.Pool.Query(ctx, `select distinct on (mint) symbol, mint, status, created_at,
			coalesce(error, ''), retried_at is not null, retry_note_id is not null,
			count(*) filter (where status = 'failed') over (partition by mint) as tries
		from mandate.analyst_note
		where status = 'writing' or (status = 'failed' and created_at >= date_trunc('day', now() at time zone 'utc') at time zone 'utc')
		order by mint, created_at desc`)
	if err == nil {
		for rows.Next() {
			var sym, mint, status string
			var at time.Time
			var errText string
			var retried, isRetry bool
			var tries int
			if rows.Scan(&sym, &mint, &status, &at, &errText, &retried, &isRetry, &tries) != nil {
				continue
			}
			j := Job{Job: "Note", Coin: sym, AskedAt: at, StateWords: "Being written"}
			if j.Coin == "" {
				j.Coin = short(mint)
			}
			if status == "failed" {
				// one the AI provider turned away is tried once more today,
				// once notes can be written; any other, or one already
				// tried again, is not
				if notes.Refused(errText) && !retried && !isRetry {
					j.StateWords, j.Retry = fmt.Sprintf("Did not finish after %s", triesWords(tries)), true
				} else {
					j.StateWords = fmt.Sprintf("Stopped after %s", triesWords(tries))
				}
			}
			out = append(out, j)
		}
		rows.Close()
	}
	if s.Engine != nil {
		if jobs, err := s.Engine.Queue(ctx); err == nil {
			out = append(out, jobs...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AskedAt.After(out[j].AskedAt) })
	return out
}

func triesWords(n int) string {
	if n == 1 {
		return "1 try"
	}
	return fmt.Sprintf("%d tries", n)
}

func short(a string) string {
	if len(a) <= 9 {
		return a
	}
	return a[:4] + "…" + a[len(a)-4:]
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

// RulesKey is the saved holdings rules' key in public.settings.
const RulesKey = "holdings_rules"

// SavedRules reads the holdings rules an admin wallet saved; ok false when
// none are.
func SavedRules(ctx context.Context, pool *pgxpool.Pool) (holdingrules.Rules, bool, error) {
	var raw []byte
	err := pool.QueryRow(ctx, `select value from public.settings where key = $1`, RulesKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return holdingrules.Rules{}, false, nil
	}
	if err != nil {
		return holdingrules.Rules{}, false, err
	}
	var r holdingrules.Rules
	if json.Unmarshal(raw, &r) != nil || r.Check() != nil {
		return holdingrules.Rules{}, false, nil
	}
	return r, true, nil
}

// RulesView is GET /api/admin/holdings-rules.
type RulesView struct {
	Rules holdingrules.Rules `json:"rules"`
	// Saved is false while the rules are the ones the service started with.
	Saved bool       `json:"saved"`
	By    string     `json:"by,omitempty"`
	At    *time.Time `json:"at,omitempty"`
	// Note says when a change reaches a wallet.
	Note string `json:"note"`
}

// RulesNote is when changed rules reach a wallet.
const RulesNote = "New rules apply the next time Mandate reads a wallet; a wallet read in the last 24 hours keeps its rows until then."

func (s *Service) rulesView(ctx context.Context) RulesView {
	out := RulesView{Rules: holdingrules.Current(), Note: RulesNote}
	if r, ok, err := SavedRules(ctx, s.Pool); err == nil && ok {
		out.Rules, out.Saved = r, true
		var by string
		var at time.Time
		if s.Pool.QueryRow(ctx, `select by, at from mandate.admin_event where part = $1 order by at desc, id desc limit 1`, RulesKey).Scan(&by, &at) == nil {
			out.By, out.At = by, &at
		}
	}
	return out
}

// SaveRules saves the holdings rules and puts them in force here; other
// processes follow within a minute.
func (s *Service) SaveRules(ctx context.Context, r holdingrules.Rules, by string) error {
	if err := r.Check(); err != nil {
		return badRules{err.Error()}
	}
	raw, _ := json.Marshal(r)
	if _, err := s.Pool.Exec(ctx, `insert into public.settings (key, value) values ($1, $2::jsonb)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, RulesKey, string(raw)); err != nil {
		return fmt.Errorf("%w: %v", errSave, err)
	}
	holdingrules.Use(&r)
	_, err := s.Pool.Exec(ctx, `insert into mandate.admin_event (part, is_on, by) values ($1, true, $2)`, RulesKey, by)
	return err
}

var errSave = errors.New("not saved")

// badRules is rules that cannot be saved, with the sentence that says why.
type badRules struct{ sentence string }

func (b badRules) Error() string { return b.sentence }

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
	mux.HandleFunc("GET /api/admin/queue", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, s.Queue(r.Context()))
	})
	mux.HandleFunc("GET /api/admin/holdings-rules", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, s.rulesView(r.Context()))
	})
	mux.HandleFunc("PUT /api/admin/holdings-rules", func(w http.ResponseWriter, r *http.Request) {
		if s.SameOrigin != nil && !s.SameOrigin(r) {
			say(w, http.StatusForbidden, "foreign", "This request did not come from Mandate's pages.")
			return
		}
		in := holdingrules.Current() // a field left out keeps its value
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			say(w, http.StatusBadRequest, "bad_body", "Send min_value, min_trades_24h, min_pool_usd and max_coins as numbers.")
			return
		}
		short, _, _ := s.Who(r)
		var bad badRules
		switch err := s.SaveRules(r.Context(), in, short); {
		case err == nil:
			write(w, http.StatusOK, s.rulesView(r.Context()))
		case errors.As(err, &bad):
			say(w, http.StatusBadRequest, "bad_rules", bad.sentence)
		default:
			log.Printf("admin: rules: %s", clients.RedactText(err.Error()))
			say(w, http.StatusInternalServerError, "internal", "The rules were not saved. Try again in a minute.")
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
