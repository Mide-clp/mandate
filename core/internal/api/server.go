// Package api serves Mandate's JSON API. Every route that
// reads or writes a team's data resolves the team first: a signed-in
// wallet sees the teams whose multisig it is a member of (checked on
// chain) and the service operator (admin) may name any team. Every query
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
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/store"
)

// Mode is GET /api/mode.
type Mode struct {
	// Mode is setup (keys are missing: every page shows the setup screen),
	// watch_only, watch_and_memo or live.
	Mode         string `json:"mode"`
	Reason       string `json:"reason"`
	Killed       bool   `json:"killed"`
	CheckMinutes int    `json:"check_minutes"`
	SignedIn     bool   `json:"signed_in"`
	Network      string `json:"network"`
	// Setup is set in setup mode: the keys missing and where they go.
	Setup *SetupMode `json:"setup"`
	// Checkup is the public check-up's front door (set whether or not
	// signed in).
	Checkup *CheckupMode `json:"checkup"`
}

// SetupMode is the setup screen: every key a copy reads, whether it is there,
// and where the files go.
type SetupMode struct {
	Keys []SetupKey `json:"keys"`
	// Where is the keys folder, in words.
	Where string `json:"where"`
	// CheckedAt is when the keys folder was last read.
	CheckedAt time.Time `json:"checked_at"`
}

// SetupKey is one key: its file name, its name and what it does, in the
// setup screen's words, whether it may be left out, and whether it is there
// (added or missing; Mandate does not try a key before it starts).
type SetupKey struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Does     string `json:"does"`
	What     string `json:"what"`
	Optional bool   `json:"optional"`
	State    string `json:"state"`
}

// CheckupMode is GET /api/mode's checkup block.
type CheckupMode struct {
	PerDay int `json:"-"` // never sent: a person is not shown how the limits work
	// ReadsAddresses is false while the copy cannot read Solana.
	ReadsAddresses bool `json:"reads_addresses"`
}

// Server holds what the routes need.
type Server struct {
	Store  *store.Store
	Guard  *auth.Guard
	Wallet *auth.WalletAuth
	Runner *check.Runner
	Chain  chainread.Reader
	Limits *fairuse.Limiter
	// Visitors bounds every public request per visitor and per signed-in
	// wallet (VisitorLimits, visitors.go); nil bounds none.
	Visitors *fairuse.Limiter
	// AIAllow and AIDone gate the worker's AI work (AIGate); nil lets
	// every claim through.
	AIAllow func(context.Context) bool
	AIDone  func(context.Context)
	// Mode reports the run mode (without the per-request fields).
	Mode         func(ctx context.Context) Mode
	CheckMinutes int
	// MaxTeamsPerWallet bounds how many teams one wallet may register.
	MaxTeamsPerWallet int
	Now               func() time.Time

	// InternalToken returns the worker's bearer token, read at each use.
	InternalToken func() string
	// WebDir is the built web app (web/build); empty serves no app.
	WebDir string

	// Checkups runs the public check-ups (internal/checkup); nil turns
	// the routes off. CheckupFair bounds them; RequesterKey keys the
	// hashes of visitors and maker secrets (derived from the master key,
	// read at each use; a random key for the process when nil).
	Checkups *checkup.Service
	// Coins serves the coin door, GET /api/coins/{q} (internal/coinpage),
	// public and read-only; nil serves none.
	Coins http.Handler
	// Desk serves the coin desk, GET /api/coin/{q}, /api/changed and
	// /api/search (internal/desk), public and read-only; nil serves none.
	Desk http.Handler
	// NotesHandler serves the analyst's notes (internal/notes), public
	// and outside sign-in like the check-up; nil serves none.
	NotesHandler http.Handler
	// Wallets serves Holdings, GET /api/wallets/{address}
	// (internal/holdings), public and read-only; nil serves none.
	Wallets http.Handler
	// List serves /api/list (internal/list), a signed-in wallet's own list.
	List http.Handler
	// CoinConditions is the coin research's count of every condition on a
	// coin, as its page shows it; ok false when it has none. Nil: none.
	CoinConditions func(ctx context.Context, mint string) (holdings.ConditionsSum, bool)
	// Forget removes what Mandate keeps for a wallet beyond its sessions
	// and sign-in records (its list), for DELETE /api/me. Nil: nothing more.
	Forget func(ctx context.Context, wallet string) error
	// Admin serves /api/admin/ (internal/admin), for the operator (admin token).
	Admin http.Handler
	// ViewAs turns on POST /api/operator/view-as (MANDATE_DEV_VIEW_AS=1, for
	// local testing only): with the admin token too, it opens a view-only
	// sign-in as any wallet (viewas.go). Off, the route answers 404.
	ViewAs bool
	// OwnCoins are the coins the signed-in wallet brought when address is
	// that wallet (its list, asks, research, team treasury); nil otherwise.
	OwnCoins func(r *http.Request, address string) []string
	// ViewAsKeep are the Squads addresses (MANDATE_DEV_VIEW_AS_KEEP, local
	// testing only) a view-only sign-in may keep rules on with POST
	// /api/watch, as the member it views as; every other write stays refused.
	ViewAsKeep []string
	// CheckupKind says what an address to check is (resolve's kinds:
	// squads, wallet, mint) and, for a Squads, its multisig; an error is
	// Solana's. Set, a check-up runs on a Squads only. Nil: on any address.
	CheckupKind func(ctx context.Context, address string) (kind, multisig string, err error)
	// CheckedSquads is told of each Squads a signed-in wallet checks (its
	// own list, GET /api/me/squads).
	CheckedSquads func(ctx context.Context, wallet, multisig string)
	// AdminToken is the operator's admin token, read from its file at each
	// admin request; "" (or nil) closes every admin path.
	AdminToken func() string
	// LastCheck is when the coins' conditions were last checked (nil: not
	// yet); DailyHour is the hour (UTC) the daily check starts. For
	// GET /api/status.
	LastCheck func(ctx context.Context) *time.Time
	DailyHour int
	// Research serves /api/research/, the door to the research engine
	// (internal/research.Door); nil: research is off.
	Research http.Handler
	// Sales serves the prepared sale, POST /api/sales (internal/sale),
	// public with its own fair use; nil serves none.
	Sales http.Handler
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

	running        sync.Map // team id → struct{}: a check is running
	publicRoutes   []func(*http.ServeMux)
	internalRoutes []func(*http.ServeMux)
}

// Limits used by the routes (fair use).
var Limits = map[string]fairuse.Limit{
	"check":    {PerMinute: 2, Burst: 2, PerDay: 48},
	"register": {PerMinute: 1, Burst: 1, PerDay: 5},
	// "Check this every hour": reading a Squads' members.
	"watch": {PerMinute: 6, Burst: 6, PerDay: 200},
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
	// Viewer may read.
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
// X-Mandate-Team header or ?team=; without it, a member's first team.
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
	if !ok {
		return c, http.StatusUnauthorized, Problem{"signed_out", "Sign in with a wallet that can sign for your Squads."}
	}
	if wantID != 0 {
		return c, http.StatusNotFound, Problem{"no_team", "There is no such team, or you are not a member of it."}
	}
	return c, http.StatusNotFound, Problem{"no_team", "You are not a member of a team on Mandate yet. Connect your Squads to start."}
}

type teamHandler func(w http.ResponseWriter, r *http.Request, c Ctx)

// operatorRead lets the operator's own checks (the admin token, with curl;
// the app never sends it) read the team a GET names (X-Mandate-Team,
// ?team= or /api/t/{team}/). Read only: no change is ever made this way.
func (s *Server) operatorRead(r *http.Request) (Ctx, bool) {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !s.Operator(r) {
		return Ctx{}, false
	}
	want := strings.TrimSpace(r.Header.Get("X-Mandate-Team"))
	if want == "" {
		want = r.URL.Query().Get("team")
	}
	n, err := strconv.ParseInt(want, 10, 64)
	if err != nil || n <= 0 {
		return Ctx{}, false
	}
	t, err := s.Store.Team(r.Context(), n)
	if err != nil {
		return Ctx{}, false
	}
	return Ctx{Team: t, Access: Admin}, true
}

// read wraps a route that reads a team's data.
func (s *Server) read(h teamHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, ok := s.operatorRead(r); ok {
			h(w, r, c)
			return
		}
		c, code, p := s.resolve(r)
		if code != 0 {
			writeJSON(w, code, p)
			return
		}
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
	s.watchRoutes(mux)
	s.squadsRoutes(mux)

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
	mux.HandleFunc("GET /api/record", s.read(s.getRecord))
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
	var ih http.Handler = AIGate(s.AIAllow, s.AIDone, internal)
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
	if s.Desk != nil {
		top.Handle("/api/coin/", s.Desk)
		top.Handle("/api/changed", s.Desk)
		top.Handle("/api/search", s.Desk)
	}
	if s.Wallets != nil {
		top.Handle("/api/wallets/", s.Wallets)
	}
	if s.Research != nil {
		top.Handle("/api/research/", s.Research)
	}
	if s.Admin != nil {
		top.Handle("/api/admin/", s.Admin)
	}
	if s.List != nil {
		top.Handle("/api/list", s.List)
		top.Handle("/api/list/", s.List)
	}
	if s.Sales != nil {
		top.Handle("/api/sales", s.Sales)
		top.Handle("/api/sales/", s.Sales)
	}
	if s.Activity != nil {
		top.HandleFunc("/api/activity", s.getPublicActivity)
	}
	top.HandleFunc("/api/guide", s.getGuide)
	top.HandleFunc("/api/status", s.getStatus)
	if s.PublicRecord != nil {
		top.Handle("/api/record", s.PublicRecord)
		top.Handle("/api/record/responses/", s.PublicRecord)
	}
	top.HandleFunc("POST /api/operator/view-as", s.postViewAs)
	top.Handle("/", teamScoped(s.Guard.Middleware(mux)))
	return s.visitors(s.adminGate(s.viewOnly(top)))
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
			problem(w, http.StatusUnauthorized, "internal_only", "There is nothing here.")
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
	}
	if c, code, _ := s.resolve(r); code == 0 {
		if !m.Killed {
			m.Killed = s.Store.Bool(r.Context(), c.Team.ID, "kill_switch")
		}
	}
	writeJSON(w, http.StatusOK, m)
}

type teamOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Multisig is the team's Squads address: its pages are /check/{multisig}.
	Multisig string `json:"multisig"`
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
				ts = append(ts, teamOut{t.ID, t.Name, t.Multisig})
			}
			if ts != nil {
				out["teams"] = ts
			}
		}
	}
	if c, code, _ := s.resolve(r); code == 0 {
		out["team"] = teamOut{c.Team.ID, c.Team.Name, c.Team.Multisig}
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
	// the wallet's own list goes with it
	if s.Forget != nil {
		if err := s.Forget(r.Context(), id.Subject); err != nil {
			internalError(w, err)
			return
		}
	}
	if _, err := s.Guard.DeleteSubject(r.Context(), id.Subject); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sentence": "Your sessions, your sign-in records, the coins on your list and the wallets you checked are deleted."})
}

// Status is GET /api/status: whether Mandate is running, when it last
// checked the coins' conditions and when it checks next, and whether a new
// note can be started now (notes_line says so in words when it cannot).
// Open to anyone.
type Status struct {
	Running   bool   `json:"running"`
	NotesOpen bool   `json:"notes_open"`
	NotesLine string `json:"notes_line,omitempty"`
	// ResearchOpen says whether research in depth can be asked for now
	// (POST /api/coin/{q}/dive); research_line says so when it cannot.
	ResearchOpen bool       `json:"research_open"`
	ResearchLine string     `json:"research_line,omitempty"`
	LastCheckAt  *time.Time `json:"last_check_at"`
	NextCheckAt  time.Time  `json:"next_check_at"`
}

// NotesPausedLine is what a reader is told while no new note is started.
const NotesPausedLine = "Mandate is not writing new notes right now. The notes already written stay as they are."

// ResearchPausedLine is what a reader is told while no new research in
// depth starts (the same words as the dive's paused line).
const ResearchPausedLine = "Mandate is not starting new research right now."

func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		problem(w, http.StatusMethodNotAllowed, "method", "There is nothing here.")
		return
	}
	now := time.Now().UTC()
	out := Status{Running: !s.Store.ServicePaused(r.Context(), "kill_switch"), NextCheckAt: nextCheck(now, s.DailyHour)}
	if s.LastCheck != nil {
		out.LastCheckAt = s.LastCheck(r.Context())
	}
	if out.NotesOpen = out.Running && !s.Store.ServicePaused(r.Context(), "pause_notes"); !out.NotesOpen {
		out.NotesLine = NotesPausedLine
	}
	// new research in depth has its own switch (cmd/mandate wires the dive's pause)
	if out.ResearchOpen = out.Running && !s.Store.ServicePaused(r.Context(), "pause_dives"); !out.ResearchOpen {
		out.ResearchLine = ResearchPausedLine
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// nextCheck is the next daily check after now: today's at hour:00 UTC, or
// tomorrow's once that has passed.
func nextCheck(now time.Time, hour int) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.Add(24 * time.Hour)
	}
	return t
}
