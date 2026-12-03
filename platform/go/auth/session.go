package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Session is one signed-in browser as GET /api/session reports it. Subject is
// the wallet address of a wallet sign-in; empty is the operator's token
// sign-in (Role admin) or a session from before wallet sign-in.
type Session struct {
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
	Subject    string
	Role       Role
}

// Store keeps sessions by the SHA-256 of their id; the id itself is only ever
// in the browser's cookie.
type Store interface {
	// Create saves a session for subject (empty for the operator) with role.
	Create(ctx context.Context, hash []byte, subject string, role Role, userAgent string, created, expires time.Time) error
	// Get returns the unexpired session, or nil.
	Get(ctx context.Context, hash []byte, now time.Time) (*Session, error)
	// Touch sets last_used_at on an unexpired session and returns it, or nil
	// when there is none. It never moves expires_at.
	Touch(ctx context.Context, hash []byte, now time.Time) (*Session, error)
	Delete(ctx context.Context, hash []byte) error
	// DeleteSubject deletes every session of subject and returns how many.
	DeleteSubject(ctx context.Context, subject string) (int64, error)
	// Prune deletes expired sessions and returns how many.
	Prune(ctx context.Context, now time.Time) (int64, error)
}

// HashID is what the store keeps for a cookie value.
func HashID(id string) []byte {
	h := sha256.Sum256([]byte(id))
	return h[:]
}

// PGStore is the console_sessions table (migrations 0001 and 0003) and the
// wallet_nonces table (0003).
type PGStore struct{ Pool *pgxpool.Pool }

func (s PGStore) Create(ctx context.Context, hash []byte, subject string, role Role, ua string, created, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `insert into console_sessions (id_hash, created_at, expires_at, last_used_at, user_agent, subject, role)
		values ($1, $2, $3, $2, $4, $5, $6)`, hash, created, expires, ua, subject, string(role))
	return err
}

const sessionCols = `created_at, expires_at, last_used_at, subject, role`

func scanSession(row pgx.Row) (*Session, error) {
	var out Session
	var role string
	err := row.Scan(&out.CreatedAt, &out.ExpiresAt, &out.LastUsedAt, &out.Subject, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.Role = Role(role)
	return &out, nil
}

func (s PGStore) Get(ctx context.Context, hash []byte, now time.Time) (*Session, error) {
	return scanSession(s.Pool.QueryRow(ctx, `select `+sessionCols+` from console_sessions
		where id_hash = $1 and expires_at > $2`, hash, now))
}

func (s PGStore) Touch(ctx context.Context, hash []byte, now time.Time) (*Session, error) {
	return scanSession(s.Pool.QueryRow(ctx, `update console_sessions set last_used_at = $2
		where id_hash = $1 and expires_at > $2 returning `+sessionCols, hash, now))
}

func (s PGStore) Delete(ctx context.Context, hash []byte) error {
	_, err := s.Pool.Exec(ctx, `delete from console_sessions where id_hash = $1`, hash)
	return err
}

func (s PGStore) DeleteSubject(ctx context.Context, subject string) (int64, error) {
	if subject == "" {
		return 0, errors.New("auth: DeleteSubject needs a subject")
	}
	tag, err := s.Pool.Exec(ctx, `delete from console_sessions where subject = $1`, subject)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s PGStore) Prune(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `delete from console_sessions where expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s PGStore) PutNonce(ctx context.Context, n Nonce) error {
	_, err := s.Pool.Exec(ctx, `insert into wallet_nonces (nonce_hash, address, issued_at, expires_at)
		values ($1, $2, $3, $4)`, n.Hash, n.Address, n.IssuedAt, n.ExpiresAt)
	return err
}

func (s PGStore) UseNonce(ctx context.Context, n Nonce, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `update wallet_nonces set used_at = $5
		where nonce_hash = $1 and address = $2 and issued_at = $3 and expires_at = $4
		  and used_at is null and expires_at > $5`, n.Hash, n.Address, n.IssuedAt, n.ExpiresAt, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s PGStore) DeleteNonces(ctx context.Context, address string) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `delete from wallet_nonces where address = $1`, address)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s PGStore) PruneNonces(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `delete from wallet_nonces where expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// PruneLoop deletes expired sessions (and expired sign-in nonces) once at start and then once a day.
func (g *Guard) PruneLoop(ctx context.Context) {
	if g.store == nil {
		return
	}
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if n, err := g.store.Prune(ctx, g.now()); err != nil {
			log.Printf("sessions: prune: %v", err)
		} else if n > 0 {
			log.Printf("sessions: removed %d expired sign-in(s)", n)
		}
		if ns, ok := g.store.(NonceStore); ok {
			if _, err := ns.PruneNonces(ctx, g.now()); err != nil {
				log.Printf("sessions: prune nonces: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RegisterRoutes mounts GET, POST and DELETE /api/session.
func (g *Guard) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", g.getSession)
	mux.HandleFunc("POST /api/session", g.signIn)
	mux.HandleFunc("DELETE /api/session", g.signOut)
}

type sessionOut struct {
	SignedIn      bool       `json:"signed_in"`
	Subject       string     `json:"subject,omitempty"`
	Role          Role       `json:"role,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	WritesEnabled bool       `json:"writes_enabled"`
}

func (g *Guard) state(s *Session) sessionOut {
	out := sessionOut{WritesEnabled: g.Configured()}
	if s != nil {
		out.SignedIn = true
		id := g.identityOf(s)
		out.Subject, out.Role = id.Subject, id.Role
		e, c := s.ExpiresAt.UTC(), s.CreatedAt.UTC()
		out.ExpiresAt, out.CreatedAt = &e, &c
	}
	return out
}

func (g *Guard) getSession(w http.ResponseWriter, r *http.Request) {
	var s *Session
	if c, err := r.Cookie(g.cookie); err == nil && c.Value != "" && g.store != nil {
		got, err := g.store.Get(r.Context(), HashID(c.Value), g.now())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, "could not check the sign-in: the database did not answer")
			return
		}
		s = got
	}
	writeJSON(w, http.StatusOK, g.state(s))
}

// signIn checks the token and, when it is right, starts a 7 day session. The
// token is never logged or echoed; failures are counted (5 a minute, then
// 429 until the window frees).
func (g *Guard) signIn(w http.ResponseWriter, r *http.Request) {
	if !g.Configured() || g.store == nil {
		writeErr(w, http.StatusServiceUnavailable, "no API token configured; signing in is disabled")
		return
	}
	if g.foreignOrigin(r) {
		writeErr(w, http.StatusForbidden, "refused: sign in from the console's own page")
		return
	}
	now := g.now()
	if blocked, wait := g.limit.blocked(now); blocked {
		secs := int(wait.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, http.StatusTooManyRequests, "too many wrong tokens in a minute; try again in "+strconv.Itoa(secs)+" s")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "body must be {token: string}")
		return
	}
	if !g.TokenMatches(in.Token) {
		g.limit.fail(now)
		writeErr(w, http.StatusUnauthorized, "That token was not right. Check secrets/core_token.")
		return
	}
	// The operator's session: no wallet, role admin. A browser signing in
	// again replaces its old session.
	if sess := g.startSession(w, r, "", RoleAdmin, now); sess != nil {
		writeJSON(w, http.StatusOK, g.state(sess))
	}
}

// signOut deletes this browser's session (operator or wallet) and clears the
// cookie. It works with an expired session too; a foreign Origin is refused.
// POST /auth/signout is the same handler.
func (g *Guard) signOut(w http.ResponseWriter, r *http.Request) {
	if g.foreignOrigin(r) {
		writeErr(w, http.StatusForbidden, "refused: sign out from the console's own page")
		return
	}
	if c, err := r.Cookie(g.cookie); err == nil && c.Value != "" && g.store != nil {
		if err := g.store.Delete(r.Context(), HashID(c.Value)); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "could not sign out: the database did not answer")
			return
		}
	}
	http.SetCookie(w, g.sessionCookie(r, "", -1, time.Unix(0, 0)))
	writeJSON(w, http.StatusOK, g.state(nil))
}

// sessionCookie is HttpOnly (page scripts never read it), SameSite=Strict
// (no other site's page, link or form sends it) and Path=/. It is Secure when
// the request came over TLS or the app set WithSecureCookies(true) (an app
// behind a TLS-terminating proxy). It is not Secure by default because a
// console on plain http://127.0.0.1 would never get a Secure cookie back.
func (g *Guard) sessionCookie(r *http.Request, value string, maxAge int, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name: g.cookie, Value: value, Path: "/", MaxAge: maxAge, Expires: expires.UTC(),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: g.secure || (r != nil && r.TLS != nil),
	}
}

// newSessionID is 32 random bytes, base64url: the cookie value.
func newSessionID() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// startSession saves a session for subject and role, replaces this browser's
// old session and sets the cookie. It writes the error reply itself and
// returns nil when it could not.
func (g *Guard) startSession(w http.ResponseWriter, r *http.Request, subject string, role Role, now time.Time) *Session {
	id, err := newSessionID()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start a sign-in")
		return nil
	}
	ua := r.UserAgent()
	if len(ua) > 200 {
		ua = ua[:200]
	}
	expires := now.Add(SessionTTL)
	if err := g.store.Create(r.Context(), HashID(id), subject, role, ua, now, expires); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not save the sign-in: the database did not answer")
		return nil
	}
	if old, err := r.Cookie(g.cookie); err == nil && old.Value != "" {
		_ = g.store.Delete(r.Context(), HashID(old.Value))
	}
	http.SetCookie(w, g.sessionCookie(r, id, int(SessionTTL.Seconds()), expires))
	return &Session{CreatedAt: now, ExpiresAt: expires, LastUsedAt: now, Subject: subject, Role: role}
}
