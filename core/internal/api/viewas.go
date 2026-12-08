package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/notes"
)

// View as a wallet, for local testing only. With MANDATE_DEV_VIEW_AS=1 and
// the admin token as a bearer header, POST /api/operator/view-as
// {"wallet": "<address>"} opens an ordinary signed-in session for that
// wallet and sets its cookie, so the operator can see the signed-in pages as
// that wallet sees them. Without both it answers 404, as if it did not
// exist. Each use is logged.
//
// A session opened this way is view-only: every write it sends (sign, save,
// delete; any method other than GET, HEAD or OPTIONS) answers 403, except
// signing out. Never turn it on for a public deployment.

// ViewOnlyLine is what a view-only session is told when it tries to write.
const ViewOnlyLine = "You are viewing as this wallet, so you can look but not sign, save or delete anything."

// viewAsTTL is how long a view-only session lasts.
const viewAsTTL = 12 * time.Hour

func (s *Server) postViewAs(w http.ResponseWriter, r *http.Request) {
	if !s.ViewAs || !s.Operator(r) {
		w.Header().Set("Cache-Control", "no-store")
		problem(w, http.StatusNotFound, "not_found", NoPageLine)
		return
	}
	var in struct {
		Wallet string `json:"wallet"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		problem(w, http.StatusBadRequest, "bad_request", "Send {\"wallet\": \"<address>\"}.")
		return
	}
	wallet := strings.TrimSpace(in.Wallet)
	if _, err := auth.DecodeAddress(wallet); err != nil {
		problem(w, http.StatusBadRequest, "bad_wallet", "That is not a Solana wallet address.")
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		internalError(w, err)
		return
	}
	id := base64.RawURLEncoding.EncodeToString(raw[:])
	hash := auth.HashID(id)
	now := time.Now().UTC()
	expires := now.Add(viewAsTTL)
	ctx := r.Context()
	// the mark first: a session never exists unmarked, even for a moment
	err := pgx.BeginFunc(ctx, s.Store.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from mandate.view_as_session where expires_at < $1`, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into mandate.view_as_session (id_hash, wallet, created_at, expires_at) values ($1, $2, $3, $4)`,
			hash, wallet, now, expires); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into console_sessions (id_hash, created_at, expires_at, last_used_at, user_agent, subject, role)
			values ($1, $2, $3, $2, 'view-as', $4, 'user')`, hash, now, expires, wallet)
		return err
	})
	if err != nil {
		internalError(w, err)
		return
	}
	log.Printf("view-as: the operator opened a view-only sign-in as wallet %s until %s", notes.ShortAddress(wallet), expires.Format(time.RFC3339))
	http.SetCookie(w, &http.Cookie{
		Name: s.Guard.Cookie(), Value: id, Path: "/", MaxAge: int(viewAsTTL.Seconds()), Expires: expires,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil,
	})
	writeJSON(w, http.StatusOK, map[string]any{"wallet": wallet, "view_only": true, "expires_at": expires})
}

// viewOnly refuses every write from a view-only session, signing out and
// opening another view-as apart. It looks only at writes that carry the session cookie, and refuses
// when it cannot tell.
func (s *Server) viewOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if safeMethod(r.Method) || signOut(r) || r.URL.Path == "/api/operator/view-as" || readOnlyPost(r) || s.Guard == nil {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(s.Guard.Cookie())
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		marked, err := s.viewOnlySession(r.Context(), auth.HashID(c.Value))
		if err != nil {
			problem(w, http.StatusServiceUnavailable, "unavailable", "Mandate could not check your sign-in. Try again in a minute.")
			return
		}
		if marked && s.viewAsKeep(r) {
			log.Printf("view-as: keeping rules on a listed Squads from a view-only sign-in")
			next.ServeHTTP(w, r)
			return
		}
		if marked {
			log.Printf("view-as: refused %s %s from a view-only sign-in", r.Method, r.URL.Path)
			problem(w, http.StatusForbidden, "view_only", ViewOnlyLine)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) viewOnlySession(ctx context.Context, hash []byte) (bool, error) {
	if s.Store == nil || s.Store.Pool == nil {
		return false, nil
	}
	var one int
	err := s.Store.Pool.QueryRow(ctx, `select 1 from mandate.view_as_session where id_hash = $1`, hash).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// viewAsKeep reports whether r keeps rules (POST /api/watch) on a Squads
// listed in ViewAsKeep, named by its address with no share link: the one
// write a view-only sign-in may make, for local testing. The body is read
// and put back for the route.
func (s *Server) viewAsKeep(r *http.Request) bool {
	if !s.ViewAs || len(s.ViewAsKeep) == 0 || r.Method != http.MethodPost || r.URL.Path != "/api/watch" {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(b))
	if err != nil {
		return false
	}
	var in struct {
		Address string `json:"address"`
		Share   string `json:"share"`
	}
	if json.Unmarshal(b, &in) != nil || in.Share != "" {
		return false
	}
	a := strings.TrimSpace(in.Address)
	for _, k := range s.ViewAsKeep {
		if a != "" && a == strings.TrimSpace(k) {
			return true
		}
	}
	return false
}

// readOnlyPost is a POST that changes nothing: the rules preview.
func readOnlyPost(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL.Path == "/api/policy/preview"
}

// ViewOnly reports whether r comes from a view-only sign-in (view-as), so
// a route keeps nothing on its behalf: no checked wallet, no visit.
func (s *Server) ViewOnly(r *http.Request) bool {
	if s.Guard == nil {
		return false
	}
	c, err := r.Cookie(s.Guard.Cookie())
	if err != nil || c.Value == "" {
		return false
	}
	marked, err := s.viewOnlySession(r.Context(), auth.HashID(c.Value))
	return err != nil || marked
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func signOut(r *http.Request) bool {
	return (r.URL.Path == auth.PathSignOut && r.Method == http.MethodPost) ||
		(r.URL.Path == "/api/session" && r.Method == http.MethodDelete)
}

// EndViewAs signs out every view-only session and forgets them; the core
// calls it at start when view-as is off, so none outlives the setting.
func (s *Server) EndViewAs(ctx context.Context) (int64, error) {
	tag, err := s.Store.Pool.Exec(ctx, `delete from console_sessions where id_hash in (select id_hash from mandate.view_as_session)`)
	if err != nil {
		return 0, err
	}
	if _, err := s.Store.Pool.Exec(ctx, `delete from mandate.view_as_session`); err != nil {
		return tag.RowsAffected(), err
	}
	return tag.RowsAffected(), nil
}
