// Package fairuse shares the service's keys (CoinGecko, RPC, AI) fairly
// among many users: a per-subject rate (a token bucket), a per-subject daily
// allowance, and a round-robin queue so one subject's burst never starves the
// others. A subject is whoever is counted: "user:<wallet>", "team:<id>" or,
// for anonymous use of a public endpoint, "ip:<address>".
//
//	l := fairuse.New(fairuse.PGCounter{Pool: pool}, map[string]fairuse.Limit{
//	    "report": {PerMinute: 6, Burst: 3, PerDay: 200, MaxWait: 10 * time.Second},
//	})
//	if err := l.Wait(ctx, "user:"+addr, "report"); err != nil { ... } // *fairuse.LimitError
//
// A refusal is a *LimitError with a sentence a person can read and the time
// to retry; Middleware turns it into a 429 with Retry-After.
package fairuse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Limit is what one subject may use of one resource.
type Limit struct {
	// PerMinute is the steady rate; 0 means no rate limit.
	PerMinute float64
	// Burst is how many calls may go at once after a quiet spell (default 1).
	Burst int
	// PerDay is the allowance per UTC day; 0 means none.
	PerDay int
	// MaxWait is how long Wait queues for the rate before refusing (default
	// 0: Wait refuses at once like Take).
	MaxWait time.Duration
}

// LimitError is a refusal: the reason in plain words and when to retry.
type LimitError struct {
	Subject    string
	Resource   string
	Daily      bool
	RetryAfter time.Duration
	Message    string
}

func (e *LimitError) Error() string { return e.Message }

// IsLimit reports whether err is a refusal by a limit.
func IsLimit(err error) bool {
	var le *LimitError
	return errors.As(err, &le)
}

// Counter counts daily use. Incr adds one only while the count is below
// max, and reports the count after and whether it was added.
type Counter interface {
	Incr(ctx context.Context, day time.Time, subject, resource string, max int) (count int, ok bool, err error)
	Count(ctx context.Context, day time.Time, subject, resource string) (int, error)
}

// Limiter applies limits per subject and resource.
type Limiter struct {
	counter Counter
	limits  map[string]Limit
	now     func() time.Time

	mu      sync.Mutex
	buckets map[string]*bucket
}

// New returns a limiter. A resource without a limit in limits is not limited.
func New(counter Counter, limits map[string]Limit) *Limiter {
	if counter == nil {
		counter = NewMemCounter()
	}
	return &Limiter{counter: counter, limits: limits, now: time.Now, buckets: map[string]*bucket{}}
}

// WithClock sets the clock (tests).
func (l *Limiter) WithClock(now func() time.Time) *Limiter { l.now = now; return l }

type bucket struct {
	tokens float64
	last   time.Time
}

func (lim Limit) burst() float64 {
	if lim.Burst > 0 {
		return float64(lim.Burst)
	}
	return 1
}

// reserve takes a token now or reports how long until one is free. It never
// takes a token it does not grant.
func (l *Limiter) reserve(key string, lim Limit) time.Duration {
	if lim.PerMinute <= 0 {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: lim.burst(), last: now}
		l.buckets[key] = b
	}
	rate := lim.PerMinute / 60 // tokens per second
	b.tokens = math.Min(lim.burst(), b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return 0
	}
	return time.Duration((1 - b.tokens) / rate * float64(time.Second))
}

// Take uses one call of resource for subject now, or refuses.
func (l *Limiter) Take(ctx context.Context, subject, resource string) error {
	return l.take(ctx, subject, resource, false)
}

// Wait is Take that queues for the rate up to the limit's MaxWait instead of
// refusing at once. The daily allowance is never waited for.
func (l *Limiter) Wait(ctx context.Context, subject, resource string) error {
	return l.take(ctx, subject, resource, true)
}

func (l *Limiter) take(ctx context.Context, subject, resource string, wait bool) error {
	lim, ok := l.limits[resource]
	if !ok {
		return nil
	}
	key := subject + "\x00" + resource
	deadline := l.now().Add(lim.MaxWait)
	for {
		d := l.reserve(key, lim)
		if d == 0 {
			break
		}
		if !wait || l.now().Add(d).After(deadline) {
			return &LimitError{Subject: subject, Resource: resource, RetryAfter: d,
				Message: fmt.Sprintf("Too many %s requests just now. Try again in %s.", resource, humanWait(d))}
		}
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	if lim.PerDay > 0 {
		now := l.now().UTC()
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		_, ok, err := l.counter.Incr(ctx, day, subject, resource, lim.PerDay)
		if err != nil {
			return err
		}
		if !ok {
			reset := day.Add(24 * time.Hour)
			return &LimitError{Subject: subject, Resource: resource, Daily: true, RetryAfter: reset.Sub(now),
				Message: fmt.Sprintf("Today's allowance of %d %s requests is used up. It resets at 00:00 UTC, in %s.", lim.PerDay, resource, humanWait(reset.Sub(now)))}
		}
	}
	return nil
}

// Used is how much of resource subject has used today, and the allowance
// (0 when the resource has none).
func (l *Limiter) Used(ctx context.Context, subject, resource string) (used, allowance int, err error) {
	now := l.now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	used, err = l.counter.Count(ctx, day, subject, resource)
	return used, l.limits[resource].PerDay, err
}

func humanWait(d time.Duration) string {
	switch {
	case d < time.Second:
		return "a moment"
	case d < time.Minute:
		return fmt.Sprintf("%d seconds", int(math.Ceil(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(math.Ceil(d.Minutes())))
	default:
		h := int(d.Hours())
		m := int(d.Minutes()) - 60*h
		if m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	}
}

// Middleware limits an HTTP handler: subject names who is counted (return ""
// to fall back to the client's IP). A refusal is a 429 with Retry-After and
// {"error": <message>, "retry_after_s": n, "daily": bool}.
func Middleware(l *Limiter, resource string, subject func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := ""
		if subject != nil {
			s = subject(r)
		}
		if s == "" {
			s = "ip:" + ClientIP(r)
		}
		if err := l.Wait(r.Context(), s, resource); err != nil {
			var le *LimitError
			if !errors.As(err, &le) {
				http.Error(w, "limit check failed", http.StatusServiceUnavailable)
				return
			}
			secs := int(math.Ceil(le.RetryAfter.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": le.Message, "retry_after_s": secs, "daily": le.Daily})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP is the request's remote address without the port. Behind a
// proxy, wrap the handler in BehindProxy so RemoteAddr is the visitor's;
// forwarded headers are not trusted here.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// BehindProxy makes r.RemoteAddr the visitor's address for everything after
// it (ClientIP, limits, logs) when the request reached the app through a
// proxy on the same host: one from a loopback or private address (Docker's
// published ports arrive from the network's gateway). The visitor is the
// last X-Forwarded-For entry, the one the proxy wrote (the platform's edge
// Caddy writes only the address it saw). Use it only when the app's port is
// bound to 127.0.0.1 behind that proxy, as the platform's compose files do:
// anyone who can reach the port directly could name any address.
func BehindProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := net.ParseIP(ClientIP(r)); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
			if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
				parts := strings.Split(xff[len(xff)-1], ",")
				if v := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); v != nil {
					r2 := r.Clone(r.Context())
					r2.RemoteAddr = net.JoinHostPort(v.String(), "0")
					next.ServeHTTP(w, r2)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
