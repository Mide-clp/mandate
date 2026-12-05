// Package api serves Mandate's JSON API (docs/API.md). Every route that
// reads or writes a team's data resolves the team first: a signed-in
// wallet sees the teams whose multisig it is a member of (checked on
// chain), the service operator (admin) may name any team, and anyone may
// read the demo team, whose data is synthetic or recorded. Every query
// below that point carries the team's id.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
)

// Mode is GET /api/mode.
type Mode struct {
	Mode         string  `json:"mode"`
	Reason       string  `json:"reason"`
	DataLabel    string  `json:"data_label"`
	RecordedOn   *string `json:"recorded_on"`
	Banner       *string `json:"banner"`
	Killed       bool    `json:"killed"`
	CheckMinutes int     `json:"check_minutes"`
	SignedIn     bool    `json:"signed_in"`
	Network      string  `json:"network"`
	// Sample is set when the team asked about is the sample team: its
	// day, the story's clock and the banner (see sampleInfo).
	Sample map[string]any `json:"sample"`
	// Checkup is the public check-up's front door: the sample Squads to
	// try it with and the day's allowance (set whether or not signed in).
	Checkup *CheckupMode `json:"checkup"`
	// Snapshot is true on a copy with no keys that shows a snapshot of
	// Mandate's own copy's notes (internal/snapshot): the day it was taken
	// and the line every page showing it says once.
	Snapshot        bool    `json:"snapshot"`
	SnapshotTakenOn *string `json:"snapshot_taken_on"`
	SnapshotLine    *string `json:"snapshot_line"`
}

// CheckupMode is GET /api/mode's checkup block.
type CheckupMode struct {
	SampleSquads *string `json:"sample_squads"`
	SampleVault  *string `json:"sample_vault"`
	PerDay       int     `json:"per_day"`
	// ReadsAddresses is false on a copy with no Solana connection: it
	// checks the sample only, and the front door says so before a paste.
	ReadsAddresses bool `json:"reads_addresses"`
	// SampleWallet says this copy has a demo wallet, opened at
	// GET /api/wallets/sample; its address is never sent.
	SampleWallet bool `json:"sample_wallet"`
}

// Server holds what the routes need.
type Server struct {
	Store  *store.Store
	Guard  *auth.Guard
	Wallet *auth.WalletAuth
	Runner *check.Runner
	Chain  chainread.Reader
	Limits *fairuse.Limiter
	// Mode reports the run mode (without the per-request fields).
	Mode func(ctx context.Context) Mode
	// SealKey derives the key that seals agent keys from the master key
	// file, read at each use.
	SealKey      func() (keystore.Key, error)
	CheckMinutes int
	// MaxTeamsPerWallet bounds how many teams one wallet may register.
	MaxTeamsPerWallet int
	Now               func() time.Time

	// InternalToken returns the worker's bearer token, read at each use.
	InternalToken func() string
	// RecordInternal, when set, is a file every internal exchange is
	// appended to (recording the replayed investigation).
	RecordInternal string
	// WebDir is the built web app (web/build); empty serves no app.
	WebDir string
	// Story is the sample team's story (internal/story) and SampleTeam
	// the team it was played into (0 until it has been). The sample
	// team's responses say so (sample: true) and GET /api/story serves its
	// eleven moments.
	Story      *story.Story
	SampleTeam func() int64

	// Checkups runs the public check-ups (internal/checkup); nil turns
	// the routes off. CheckupFair bounds them; RequesterKey keys the
	// hashes of visitors and maker secrets (derived from the master key,
	// read at each use; a random key for the process when nil).
	Checkups *checkup.Service
	// Coins serves the coin door, GET /api/coins/{q} (internal/coinpage),
	// public and read-only; nil serves none.
	Coins http.Handler
	// NotesHandler serves the analyst's notes (internal/notes), public
	// and outside sign-in like the check-up; nil serves none.
	NotesHandler http.Handler
	// Wallets serves Holdings, GET /api/wallets/{address}
	// (internal/holdings), public and read-only; nil serves none.
	Wallets http.Handler
	// Sales serves the prepared sale, POST /api/sales (internal/sale),
	// public with its own fair use; nil serves none.
	Sales http.Handler
	// HasSampleWallet says Holdings has a demo wallet (GET /api/wallets/sample).
	HasSampleWallet func() bool
	// WatchsetHandler serves GET /api/watchset (internal/watchset), the
	// public list notes are written on; nil serves none.
	WatchsetHandler http.Handler
	// PublicRecord serves the Record of Mandate's own notes, GET
	// /api/record and /api/record/responses/{hash} (internal/callrecord),
	// public and read-only; nil serves none. A team's track record keeps
	// its own address, /api/t/{team}/record.
	PublicRecord http.Handler
	CheckupFair  CheckupFair
	RequesterKey func() []byte
	// Resolve serves GET /api/resolve?q= (internal/resolve), public with
	// its own fair use; nil serves none.
	Resolve http.Handler
	// Activity builds the public GET /api/activity (internal/activity);
	// nil serves none, and a team's event log stays at
	// /api/t/{team}/activity.
	Activity *activity.Feed
	// Guide is the live facts How it works prints, GET /api/guide.
	Guide GuideFacts

	running         sync.Map // team id → struct{}: a check is running
	internalHandler http.Handler
	publicRoutes    []func(*http.ServeMux)
	internalRoutes  []func(*http.ServeMux)
}

// Limits used by the routes (fair use, PRODUCT-PRINCIPLES).
var Limits = map[string]fairuse.Limit{
	"check":    {PerMinute: 2, Burst: 2, PerDay: 48},
	"register": {PerMinute: 1, Burst: 1, PerDay: 5},
	"key":      {PerMinute: 1, Burst: 2, PerDay: 10},
	// "Check this every hour": reading a Squads' members, and the agent's
	// key polled each minute while a team waits for it.
	"watch":    {PerMinute: 6, Burst: 6, PerDay: 200},
	"agentkey": {PerMinute: 3, Burst: 3, PerDay: 2000},
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Problem is every 4xx and 5xx body.
type Problem struct {
	Error    string `json:"error"`
	Sentence string `json:"sentence"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, code int, key, sentence string) {
	writeJSON(w, code, Problem{Error: key, Sentence: sentence})
}

// internalError logs nothing secret: the error text from the store is not
// shown to the browser.
func internalError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return
	}
	problem(w, http.StatusInternalServerError, "internal", "Mandate could not do that just now. Try again in a minute.")
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Access is what the caller may do with the resolved team.
type Access int

const (
	// Viewer may read (the demo team, for anyone).
	Viewer Access = iota
	// Member is a wallet that is a member of the team's multisig.
	Member
	// Admin is the service operator.
	Admin
)

// Ctx is the resolved caller and team of one request.
type Ctx struct {
	Team     store.Team
	Access   Access
	Subject  string // wallet address, "" for the operator or anonymous
	SignedIn bool
}

// CanWrite reports whether the caller may change the team.
func (c Ctx) CanWrite() bool { return c.Access >= Member }

// resolve finds the team a request is about. The team is named by the
// X-Mandate-Team header or ?team=; without it, a member's first team, else
// the demo team.
func (s *Server) resolve(r *http.Request) (Ctx, int, Problem) {
	ctx := r.Context()
	var c Ctx
	id, ok := s.Guard.Identify(r)
	c.SignedIn = ok
	if ok {
		c.Subject = id.Subject
	}
	want := strings.TrimSpace(r.Header.Get("X-Mandate-Team"))
	if want == "" {
		want = r.URL.Query().Get("team")
	}
	var wantID int64
	if want != "" {
		n, err := strconv.ParseInt(want, 10, 64)
		if err != nil || n <= 0 {
			return c, http.StatusBadRequest, Problem{"bad_team", "The team must be a number."}
		}
		wantID = n
	}
	if ok && id.IsAdmin() {
		if wantID > 0 {
			t, err := s.Store.Team(ctx, wantID)
			if err != nil {
				return c, http.StatusNotFound, Problem{"no_team", "There is no such team."}
			}
			c.Team, c.Access = t, Admin
			return c, 0, Problem{}
		}
	}
	if ok && id.Subject != "" {
		teams, err := s.Store.TeamsForWallet(ctx, id.Subject)
		if err != nil {
			return c, http.StatusInternalServerError, Problem{"internal", "Could not read your teams."}
		}
		for _, t := range teams {
			if wantID == 0 || t.ID == wantID {
				c.Team, c.Access = t, Member
				if id.IsAdmin() {
					c.Access = Admin
				}
				return c, 0, Problem{}
			}
		}
	}
	demo, err := s.demoTeam(ctx)
	if err != nil {
		if ok {
			return c, http.StatusNotFound, Problem{"no_team", "You are not a member of a team on Mandate yet. Connect your Squads to start."}
		}
		return c, http.StatusUnauthorized, Problem{"signed_out", "Sign in with a wallet that can sign for your Squads."}
	}
	if wantID != 0 && wantID != demo.ID {
		return c, http.StatusNotFound, Problem{"no_team", "There is no such team, or you are not a member of it."}
	}
	c.Team, c.Access = demo, Viewer
	if ok && id.IsAdmin() {
		c.Access = Admin
	}
	return c, 0, Problem{}
}

func (s *Server) demoTeam(ctx context.Context) (store.Team, error) {
	var id int64
	err := s.Store.Pool.QueryRow(ctx, `select id from mandate.team where is_demo and status = 'active' order by id limit 1`).Scan(&id)
	if err != nil {
		return store.Team{}, store.ErrNotFound
	}
	return s.Store.Team(ctx, id)
}

type teamHandler func(w http.ResponseWriter, r *http.Request, c Ctx)

// read wraps a route that reads a team's data.
func (s *Server) read(h teamHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, code, p := s.resolve(r)
		if code != 0 {
			writeJSON(w, code, p)
			return
		}
		s.sampleHeader(w, c.Team.ID)
		h(w, r, c)
	}
}

// write wraps a route that changes a team's data: a member or the operator.
func (s *Server) write(h teamHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, code, p := s.resolve(r)
		if code != 0 {
			writeJSON(w, code, p)
			return
		}
		if !c.CanWrite() {
			if !c.SignedIn {
				problem(w, http.StatusUnauthorized, "signed_out", "Sign in with a wallet that can sign for this team to change it.")
				return
			}
			problem(w, http.StatusForbidden, "not_member", "Only members of this team's Squads can change it.")
			return
		}
		h(w, r, c)
	}
}

func by(c Ctx) string {
	if c.Subject != "" {
		return c.Subject
	}
	return "operator"
}

// Handler is the whole API with the platform's write guard in front.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.Guard.RegisterRoutes(mux)
	if s.Wallet != nil {
		s.Wallet.RegisterRoutes(mux)
	}
	mux.HandleFunc("GET /api/mode", s.getMode)
	mux.HandleFunc("GET /api/me", s.getMe)
	mux.HandleFunc("DELETE /api/me", s.deleteMe)
	mux.HandleFunc("POST /api/teams", s.registerTeam)
	mux.HandleFunc("DELETE /api/team", s.write(s.deleteTeam))
	mux.HandleFunc("GET /api/team/agent", s.read(s.getAgent))
	mux.HandleFunc("PUT /api/team/agent", s.write(s.putAgent))
	s.watchRoutes(mux)

	mux.HandleFunc("GET /api/treasury", s.read(s.getTreasury))
	mux.HandleFunc("POST /api/treasury/refresh", s.write(s.postCheck))
	mux.HandleFunc("GET /api/vault", s.read(s.getVault))
	mux.HandleFunc("POST /api/vault/refresh", s.write(s.postCheck))
	mux.HandleFunc("GET /api/vault/snapshots", s.read(s.getVaultSnapshots))
	mux.HandleFunc("GET /api/policy", s.read(s.getPolicy))
	mux.HandleFunc("PUT /api/policy", s.write(s.putPolicy))
	mux.HandleFunc("POST /api/policy/preview", s.read(s.previewLine))
	mux.HandleFunc("GET /api/policy/metrics", s.getMetrics)
	mux.HandleFunc("GET /api/policy/lines/{line_id}", s.read(s.getLine))
	mux.HandleFunc("GET /api/checks", s.read(s.getChecks))
	mux.HandleFunc("POST /api/checks", s.write(s.postCheck))
	mux.HandleFunc("GET /api/facts/{id}", s.read(s.getFact))
	mux.HandleFunc("GET /api/responses/{hash}", s.read(s.getResponse))

	mux.HandleFunc("GET /api/activity", s.read(s.getActivity))
	mux.HandleFunc("GET /api/events", s.read(s.getEvents))
	mux.HandleFunc("GET /api/controls", s.read(s.getControls))
	mux.HandleFunc("GET /api/controls/log", s.read(s.getControlLog))
	mux.HandleFunc("GET /api/problems", s.read(s.getProblems))
	mux.HandleFunc("PUT /api/controls/{part}", s.write(s.putControl))
	mux.HandleFunc("GET /api/kill", s.read(s.getKill))
	mux.HandleFunc("PUT /api/kill", s.write(s.putKill))
	mux.HandleFunc("GET /api/messages", s.read(s.getMessages))
	mux.HandleFunc("POST /api/messages/read", s.write(s.postMessagesRead))
	mux.HandleFunc("GET /api/record", s.read(s.getRecord))
	mux.HandleFunc("GET /api/story", s.read(s.getStory))
	for _, reg := range s.publicRoutes {
		reg(mux)
	}
	if s.WebDir != "" {
		mux.Handle("GET /", s.web(s.WebDir))
	}

	internal := http.NewServeMux()
	for _, reg := range s.internalRoutes {
		reg(internal)
	}
	var ih http.Handler = internal
	if s.RecordInternal != "" {
		ih = recordInternal(s.RecordInternal, internal)
	}
	s.internalHandler = ih
	top := http.NewServeMux()
	top.Handle("/internal/", s.internalAuth(ih))
	// The public check-up has no sign-in, so it sits outside the write
	// guard (fair use bounds it instead).
	cu := s.checkupHandler()
	top.Handle("/api/checkups", cu)
	top.Handle("/api/checkups/", cu)
	top.Handle("/api/shares/", cu)
	if s.Resolve != nil {
		top.Handle("/api/resolve", s.Resolve)
	}
	if s.NotesHandler != nil {
		top.Handle("/api/notes/", s.NotesHandler)
	}
	if s.Coins != nil {
		top.Handle("/api/coins/", s.Coins)
	}
	if s.WatchsetHandler != nil {
		top.Handle("/api/watchset", s.WatchsetHandler)
	}
	if s.Wallets != nil {
		top.Handle("/api/wallets/", s.Wallets)
	}
	if s.Sales != nil {
		top.Handle("/api/sales", s.Sales)
		top.Handle("/api/sales/", s.Sales)
	}
	if s.Activity != nil {
		top.HandleFunc("/api/activity", s.getPublicActivity)
	}
	top.HandleFunc("/api/guide", s.getGuide)
	if s.PublicRecord != nil {
		top.Handle("/api/record", s.PublicRecord)
		top.Handle("/api/record/responses/", s.PublicRecord)
	}
	top.Handle("/", teamScoped(s.Guard.Middleware(mux)))
	return top
}

// Route groups add their routes here (one file per group) before Handler
// is called: AddPublic for /api routes behind the write guard, AddInternal
// for the worker's /internal routes behind the internal token.
func (s *Server) AddPublic(reg func(*http.ServeMux)) { s.publicRoutes = append(s.publicRoutes, reg) }
func (s *Server) AddInternal(reg func(*http.ServeMux)) {
	s.internalRoutes = append(s.internalRoutes, reg)
}

// internalAuth lets through the worker's bearer token, read from its key
// file at each request; with no token set, every internal call is refused.
func (s *Server) internalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := ""
		if s.InternalToken != nil {
			want = s.InternalToken()
		}
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if want == "" || !ok || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			problem(w, http.StatusUnauthorized, "internal_only", "This address is for Mandate's own worker.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) getMode(w http.ResponseWriter, r *http.Request) {
	m := s.Mode(r.Context())
	_, m.SignedIn = s.Guard.Identify(r)
	m.CheckMinutes = s.CheckMinutes
	m.Killed = s.Store.ServicePaused(r.Context(), "kill_switch")
	if s.Checkups != nil {
		m.Checkup = &CheckupMode{PerDay: s.CheckupFair.PerDay, ReadsAddresses: s.Checkups.ReadsAddresses()}
		if sm := s.Checkups.Sample; sm != nil {
			m.Checkup.SampleSquads, m.Checkup.SampleVault = &sm.Multisig, &sm.Vault
		}
		m.Checkup.SampleWallet = s.HasSampleWallet != nil && s.HasSampleWallet()
	}
	if c, code, _ := s.resolve(r); code == 0 {
		if !m.Killed {
			m.Killed = s.Store.Bool(r.Context(), c.Team.ID, "kill_switch")
		}
		if info := s.sampleInfo(c.Team.ID); info != nil {
			m.Sample = info
			b := s.Story.Team.SampleBanner
			m.Banner = &b
		}
	}
	writeJSON(w, http.StatusOK, m)
}

type teamOut struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	IsDemo bool   `json:"is_demo"`
	// Sample is true for the sample team: the web writes its dates, never
	// "today", and uses this name everywhere.
	Sample bool `json:"sample"`
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	id, ok := s.Guard.Identify(r)
	out := map[string]any{"signed_in": ok, "subject": nil, "role": nil, "teams": []teamOut{}, "team": nil, "access": "viewer"}
	if ok {
		if id.Subject != "" {
			out["subject"] = id.Subject
		}
		out["role"] = string(id.Role)
		if id.Subject != "" {
			teams, err := s.Store.TeamsForWallet(r.Context(), id.Subject)
			if err != nil {
				internalError(w, err)
				return
			}
			var ts []teamOut
			for _, t := range teams {
				ts = append(ts, teamOut{t.ID, t.Name, t.IsDemo, s.isSample(t.ID)})
			}
			if ts != nil {
				out["teams"] = ts
			}
		}
	}
	if c, code, _ := s.resolve(r); code == 0 {
		out["team"] = teamOut{c.Team.ID, c.Team.Name, c.Team.IsDemo, s.isSample(c.Team.ID)}
		out["access"] = map[Access]string{Viewer: "viewer", Member: "member", Admin: "admin"}[c.Access]
	}
	writeJSON(w, http.StatusOK, out)
}

// deleteMe signs the wallet out everywhere and forgets its sign-in
// records. Team data is deleted with DELETE /api/team.
func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request) {
	id, ok := s.Guard.Identify(r)
	if !ok || id.Subject == "" {
		problem(w, http.StatusUnauthorized, "signed_out", "Sign in with your wallet first.")
		return
	}
	if _, err := s.Guard.DeleteSubject(r.Context(), id.Subject); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sentence": "Your sessions and sign-in records are deleted."})
}

// Internal is the worker's routes without the token check, for the replay
// player inside the core. Call Handler first.
func (s *Server) Internal() http.Handler { return s.internalHandler }
