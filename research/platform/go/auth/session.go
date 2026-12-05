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

// Session is one signed-in browser as GET /api/session reports it.
type Session struct {
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

// Store keeps sessions by the SHA-256 of their id; the id itself is only ever
// in the browser's cookie.
type Store interface {
	Create(ctx context.Context, hash []byte, userAgent string, created, expires time.Time) error
	// Get returns the unexpired session, or nil.
	Get(ctx context.Context, hash []byte, now time.Time) (*Session, error)
	// Touch sets last_used_at on an unexpired session and reports whether
	// there was one. It never moves expires_at.
	Touch(ctx context.Context, hash []byte, now time.Time) (bool, error)
	Delete(ctx context.Context, hash []byte) error
	// Prune deletes expired sessions and returns how many.
	Prune(ctx context.Context, now time.Time) (int64, error)
}

// HashID is what the store keeps for a cookie value.
func HashID(id string) []byte {
	h := sha256.Sum256([]byte(id))
	return h[:]
}

// PGStore is the console_sessions table (migration 0028).
type PGStore struct{ Pool *pgxpool.Pool }

func (s PGStore) Create(ctx context.Context, hash []byte, ua string, created, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `insert into console_sessions (id_hash, created_at, expires_at, last_used_at, user_agent)
		values ($1, $2, $3, $2, $4)`, hash, created, expires, ua)
	return err
}

func (s PGStore) Get(ctx context.Context, hash []byte, now time.Time) (*Session, error) {
	var out Session
	err := s.Pool.QueryRow(ctx, `select created_at, expires_at, last_used_at from console_sessions
		where id_hash = $1 and expires_at > $2`, hash, now).Scan(&out.CreatedAt, &out.ExpiresAt, &out.LastUsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s PGStore) Touch(ctx context.Context, hash []byte, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `update console_sessions set last_used_at = $2 where id_hash = $1 and expires_at > $2`, hash, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s PGStore) Delete(ctx context.Context, hash []byte) error {
	_, err := s.Pool.Exec(ctx, `delete from console_sessions where id_hash = $1`, hash)
	return err
}

func (s PGStore) Prune(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `delete from console_sessions where expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// PruneLoop deletes expired sessions once at start and then once a day.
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
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	WritesEnabled bool       `json:"writes_enabled"`
}

func (g *Guard) state(s *Session) sessionOut {
	out := sessionOut{WritesEnabled: g.Configured()}
	if s != nil {
		out.SignedIn = true
		e, c := s.ExpiresAt.UTC(), s.CreatedAt.UTC()
		out.ExpiresAt, out.CreatedAt = &e, &c
	}
	return out
}

func (g *Guard) getSession(w http.ResponseWriter, r *http.Request) {
	var s *Session
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" && g.store != nil {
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
		writeErr(w, http.StatusUnauthorized, "That token was not right. Check core_token in the keys folder.")
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start a sign-in")
		return
	}
	id := base64.RawURLEncoding.EncodeToString(raw[:])
	ua := r.UserAgent()
	if len(ua) > 200 {
		ua = ua[:200]
	}
	expires := now.Add(SessionTTL)
	if err := g.store.Create(r.Context(), HashID(id), ua, now, expires); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not save the sign-in: the database did not answer")
		return
	}
	// A browser signing in again replaces its old session.
	if old, err := r.Cookie(CookieName); err == nil && old.Value != "" {
		_ = g.store.Delete(r.Context(), HashID(old.Value))
	}
	http.SetCookie(w, sessionCookie(id, int(SessionTTL.Seconds()), expires))
	writeJSON(w, http.StatusOK, g.state(&Session{CreatedAt: now, ExpiresAt: expires, LastUsedAt: now}))
}

// signOut deletes this browser's session and clears the cookie. It works with
// an expired session too; a foreign Origin is refused.
func (g *Guard) signOut(w http.ResponseWriter, r *http.Request) {
	if g.foreignOrigin(r) {
		writeErr(w, http.StatusForbidden, "refused: sign out from the console's own page")
		return
	}
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" && g.store != nil {
		if err := g.store.Delete(r.Context(), HashID(c.Value)); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "could not sign out: the database did not answer")
			return
		}
	}
	http.SetCookie(w, sessionCookie("", -1, time.Unix(0, 0)))
	writeJSON(w, http.StatusOK, g.state(nil))
}

// sessionCookie is HttpOnly (page scripts never read it), SameSite=Strict
// (no other site's page, link or form sends it) and Path=/. It is not Secure:
// the console is plain http on 127.0.0.1, and a Secure cookie would never be
// sent back over http, so signing in could not work. Loopback traffic does
// not leave the machine; if the core is ever served over https, add Secure.
func sessionCookie(value string, maxAge int, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name: CookieName, Value: value, Path: "/", MaxAge: maxAge, Expires: expires.UTC(),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}
