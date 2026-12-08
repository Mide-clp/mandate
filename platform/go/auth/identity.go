package auth

import (
	"context"
	"errors"
	"net/http"
)

// Role tells what a request can do.
// A user acts only on their own data. An admin is the service operator.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Identity tells who sent a request.
//
//   - The bearer token is the operator: Role admin, Subject empty.
//   - A session from the operator token sign-in (POST /api/session) is also the operator.
//     It has Role admin and an empty Subject.
//   - A wallet session has the wallet's base58 address as Subject, and Role user.
//     A wallet is never admin. Only the operator token gives admin access.
type Identity struct {
	Subject string
	Role    Role
	// Bearer is true when the request has the bearer token and no cookie.
	Bearer bool
}

// IsAdmin reports if the identity is the operator: the token or its session.
func (i Identity) IsAdmin() bool { return i.Role == RoleAdmin }

type identityKey struct{}

// IdentityFrom returns the identity in the request context.
// Identified, RequireUser or RequireAdmin put it there.
func IdentityFrom(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}

// WithIdentity returns ctx with id.
// Tests of handlers behind RequireUser use it.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// identityOf changes a stored session into the identity that it gives.
func (g *Guard) identityOf(s *Session) Identity {
	if s.Subject == "" {
		// A sign-in with the operator token.
		// A session older than wallet sign-in also comes from the token. Migration 0003 marks it admin.
		role := s.Role
		if role != RoleAdmin {
			role = RoleUser
		}
		return Identity{Role: role}
	}
	// A wallet is always a user, whatever role an old session row has.
	return Identity{Subject: s.Subject, Role: RoleUser}
}

// errStore is a failed session lookup, because the database did not answer.
// It is different from the result "no session".
var errStore = errors.New("could not check the sign-in: the database did not answer")

// identify reads the bearer or the session cookie.
// For an anonymous request, it returns false and a nil error.
func (g *Guard) identify(r *http.Request) (Identity, bool, error) {
	if g.TokenMatches(bearerOf(r)) {
		return Identity{Role: RoleAdmin, Bearer: true}, true, nil
	}
	c, err := r.Cookie(g.cookie)
	if err != nil || c.Value == "" || g.store == nil {
		return Identity{}, false, nil
	}
	s, err := g.store.Get(r.Context(), HashID(c.Value), g.now())
	if err != nil {
		return Identity{}, false, errStore
	}
	if s == nil {
		return Identity{}, false, nil
	}
	return g.identityOf(s), true, nil
}

// Identify tells who sent r: the bearer token or a valid session cookie.
// If Identified, RequireUser or RequireAdmin already ran, it reads the identity from the context.
// A failed lookup counts as anonymous.
func (g *Guard) Identify(r *http.Request) (Identity, bool) {
	if id, ok := IdentityFrom(r.Context()); ok {
		return id, true
	}
	id, ok, _ := g.identify(r)
	return id, ok
}

// Identified puts the identity, if any, in the request context.
// It lets all requests through.
// Use it for pages that show more to a signed-in user.
func (g *Guard) Identified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := IdentityFrom(r.Context()); !ok {
			if id, ok, _ := g.identify(r); ok {
				r = r.WithContext(WithIdentity(r.Context(), id))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// require is the body of RequireUser and RequireAdmin.
// The identity must pass want.
// A cookie write must also come from the app's own Origin (the CSRF rule of Check).
// Thus the rule applies also on a mux without the write Middleware.
func (g *Guard) require(want func(Identity) (bool, int, string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := IdentityFrom(r.Context())
			if !ok {
				var err error
				id, ok, err = g.identify(r)
				if err != nil {
					writeErr(w, http.StatusServiceUnavailable, err.Error())
					return
				}
			}
			if !ok {
				writeErr(w, http.StatusUnauthorized, "not signed in: sign in with your wallet")
				return
			}
			if pass, code, msg := want(id); !pass {
				writeErr(w, code, msg)
				return
			}
			if !id.Bearer && !safeMethod(r.Method) && !g.OriginAllowed(r) {
				writeErr(w, http.StatusForbidden, "refused: a signed-in write must come from the app's own page (Origin "+quoteOrNone(r.Header.Get("Origin"))+")")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), id)))
		})
	}
}

// RequireUser lets through a request that a wallet signed in, with any role.
// The handler reads IdentityFrom(ctx).Subject and limits each query to it.
// The bearer token and the operator's session have no wallet, so they get 403.
// Operator routes use RequireAdmin.
func (g *Guard) RequireUser(next http.Handler) http.Handler {
	return g.require(func(id Identity) (bool, int, string) {
		if id.Subject == "" {
			return false, http.StatusForbidden, "this needs a wallet sign-in; the operator token has no wallet"
		}
		return true, 0, ""
	})(next)
}

// RequireAdmin lets through the bearer token and the operator's session.
// It never lets a wallet through.
func (g *Guard) RequireAdmin(next http.Handler) http.Handler {
	return g.require(func(id Identity) (bool, int, string) {
		if !id.IsAdmin() {
			return false, http.StatusForbidden, "this needs admin access"
		}
		return true, 0, ""
	})(next)
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// DeleteSubject deletes all sessions and open sign-in nonces of a wallet.
// The user's "delete my data" uses it. The operator also uses it to stop an abuser.
// It returns the number of deleted sessions.
// It refuses an empty subject, because that subject is the operator.
func (g *Guard) DeleteSubject(ctx context.Context, subject string) (int64, error) {
	if subject == "" {
		return 0, errors.New("auth: DeleteSubject needs a subject")
	}
	if g.store == nil {
		return 0, nil
	}
	n, err := g.store.DeleteSubject(ctx, subject)
	if err != nil {
		return n, err
	}
	if ns, ok := g.store.(NonceStore); ok {
		if _, err := ns.DeleteNonces(ctx, subject); err != nil {
			return n, err
		}
	}
	return n, nil
}
