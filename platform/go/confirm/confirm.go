// Package confirm is the second step in front of the trading commits that
// must not happen by a stray click or a replayed request: halting trading,
// raising the trading budget and moving a policy version to live. The dialog
// reads GET /api/confirm/{action}, which issues a token; the commit sends it
// back in the X-Confirm-Token header. A token is random, kept in this
// process only, bound to one action and to the exact values the dialog
// showed, expires after TTL and is spent on first use, right or wrong.
//
// The bearer token still guards every commit; this is not authentication,
// it is proof that the caller read the confirm sentence first.
package confirm

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// Header carries the token on the commit.
const Header = "X-Confirm-Token"

// TTL is how long a token stays good.
const TTL = 5 * time.Minute

// maxLive bounds the map; the oldest tokens go first past it.
const maxLive = 1000

// Actions that need a confirm token.
const (
	Halt   = "halt"
	Budget = "budget"
	Live   = "live"
)

// ErrMissing, ErrInvalid and ErrMismatch say why a commit was refused.
var (
	ErrMissing  = errors.New("no confirm token")
	ErrInvalid  = errors.New("the confirm token is unknown, used or expired")
	ErrMismatch = errors.New("the confirm token was issued for other values")
)

type entry struct {
	action, binding string
	expires         time.Time
}

// Store issues and redeems tokens. The zero value is not usable; use New.
type Store struct {
	mu    sync.Mutex
	items map[string]entry
	ttl   time.Duration
	Now   func() time.Time
}

// New returns a store whose tokens live for ttl (TTL when ttl is zero).
func New(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = TTL
	}
	return &Store{items: map[string]entry{}, ttl: ttl, Now: time.Now}
}

// Issue returns a fresh token for action, bound to binding.
func (s *Store) Issue(action, binding string) (string, time.Time) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("confirm: no randomness: " + err.Error())
	}
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	s.prune(now)
	exp := now.Add(s.ttl)
	s.items[tok] = entry{action: action, binding: binding, expires: exp}
	return tok, exp
}

// Redeem spends the token. It succeeds only for the same action and binding
// before expiry; a token is gone after one call either way.
func (s *Store) Redeem(token, action, binding string) error {
	if token == "" {
		return ErrMissing
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.items[token]
	delete(s.items, token)
	if !ok || e.action != action || !s.Now().Before(e.expires) {
		return ErrInvalid
	}
	if e.binding != binding {
		return ErrMismatch
	}
	return nil
}

func (s *Store) prune(now time.Time) {
	var oldest string
	var oldestAt time.Time
	for k, e := range s.items {
		if !now.Before(e.expires) {
			delete(s.items, k)
			continue
		}
		if oldest == "" || e.expires.Before(oldestAt) {
			oldest, oldestAt = k, e.expires
		}
	}
	if len(s.items) >= maxLive && oldest != "" {
		delete(s.items, oldest)
	}
}
