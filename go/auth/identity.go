package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Role is what a request may do: a user acts on their own things, an admin
// is the service operator.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Identity is who a request is.
//
//   - The bearer token is the operator: Role admin, Subject empty.
//   - A session from the operator's token sign-in (POST /api/session) is the
//     operator too: Role admin, Subject empty.
//   - A wallet session: Subject is the wallet's base58 address; Role is admin
//     when the address is in the app's admin set (WithAdmins) at the time of
//     the request, else user. Taking an address out of the set takes its
//     admin access away at once, without waiting for its sessions to expire.
type Identity struct {
	Subject string
	Role    Role
	// Bearer is true when the request carried the bearer token (no cookie).
	Bearer bool
}

// IsAdmin reports whether the identity is the operator or an admin wallet.
func (i Identity) IsAdmin() bool { return i.Role == RoleAdmin }

type identityKey struct{}

// IdentityFrom returns the identity Identified, RequireUser or RequireAdmin
// put in the request's context.
func IdentityFrom(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}

// WithIdentity returns ctx carrying id (tests of handlers behind
// RequireUser use it).
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// WithAdmins sets the wallet addresses that are admins besides the bearer
// token (the app's own list, for example from an environment variable).
// Calling it again replaces the set.
func (g *Guard) WithAdmins(addresses ...string) *Guard {
	g.admins = map[string]bool{}
	for _, a := range addresses {
		if a = strings.TrimSpace(a); a != "" {
			g.admins[a] = true
		}
	}
	return g
}

// IsAdminWallet reports whether address is in the admin set.
func (g *Guard) IsAdminWallet(address string) bool { return address != "" && g.admins[address] }

// identityOf turns a stored session into the identity it grants now.
func (g *Guard) identityOf(s *Session) Identity {
	if s.Subject == "" {
		// The operator's token sign-in (or a session from before wallets,
		// which only the token could create; migration 0003 marks those admin).
		role := s.Role
		if role != RoleAdmin {
			role = RoleUser
		}
		return Identity{Role: role}
	}
	if g.IsAdminWallet(s.Subject) {
		return Identity{Subject: s.Subject, Role: RoleAdmin}
	}
	return Identity{Subject: s.Subject, Role: RoleUser}
}

// errStore is a session lookup that failed (the database did not answer), as
// opposed to no session.
var errStore = errors.New("could not check the sign-in: the database did not answer")

// identify reads the bearer or the session cookie. It returns false with a
// nil error when the request is anonymous.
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

// Identify reports who r is: the bearer token, or a live session cookie. A
// request that already went through Identified, RequireUser or RequireAdmin
// is answered from its context. A failed lookup reads as anonymous.
func (g *Guard) Identify(r *http.Request) (Identity, bool) {
	if id, ok := IdentityFrom(r.Context()); ok {
		return id, true
	}
	id, ok, _ := g.identify(r)
	return id, ok
}

// Identified puts the identity, when there is one, in the request's context
// and lets every request through (pages that show more to a signed-in user).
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

// require is RequireUser and RequireAdmin: an identity that passes want, and
// for a write signed by cookie, the console's own Origin (the CSRF rule of
// Check, so these hold even on a mux the write Middleware does not wrap).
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

// RequireUser lets through a request signed in with a wallet (any role): the
// handler reads IdentityFrom(ctx).Subject and scopes every query to it. The
// bearer token and the operator's token session have no wallet, so they are
// refused here (403); operator routes use RequireAdmin.
func (g *Guard) RequireUser(next http.Handler) http.Handler {
	return g.require(func(id Identity) (bool, int, string) {
		if id.Subject == "" {
			return false, http.StatusForbidden, "this needs a wallet sign-in; the operator token has no wallet"
		}
		return true, 0, ""
	})(next)
}

// RequireAdmin lets through the bearer token, the operator's token session
// and a wallet in the admin set.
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

// DeleteSubject deletes every session of a wallet (the user's "delete my
// data", or the operator revoking an abuser) and its outstanding sign-in
// nonces. It returns how many sessions were removed. An empty subject is
// refused: it would sign the operator out.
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
