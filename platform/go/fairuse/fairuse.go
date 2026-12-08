// Package fairuse shares the service keys (CoinGecko, RPC, AI) fairly among many users.
// It has three parts: a rate for each subject (a token bucket), a daily allowance for each subject, and a round-robin queue.
// The queue makes sure that a burst from one subject does not block the others.
// A subject is the party that is counted: "user:<wallet>" or "team:<id>".
// For anonymous use of a public endpoint, the subject is "ip:<address>".
//
//	l := fairuse.New(fairuse.PGCounter{Pool: pool}, map[string]fairuse.Limit{
//	    "report": {PerMinute: 6, Burst: 3, PerDay: 200, MaxWait: 10 * time.Second},
//	})
//	if err := l.Wait(ctx, "user:"+addr, "report"); err != nil { ... } // *fairuse.LimitError
//
// A refusal is a *LimitError. It holds a plain sentence and the time to try again.
// Middleware changes it into a 429 with Retry-After.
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

// Limit is the permitted use of one resource by one subject.
type Limit struct {
	// PerMinute is the steady rate. 0 means no rate limit.
	PerMinute float64
	// Burst is the number of calls that can go at the same time after a quiet period. The default is 1.
	Burst int
	// PerDay is the allowance for each UTC day. 0 means no daily limit.
	PerDay int
	// MaxWait is the longest time that Wait waits for the rate before it refuses.
	// The default is 0: Wait refuses immediately, as Take does.
	MaxWait time.Duration
}

// LimitError is a refusal. It holds the reason in plain words and the time to try again.
type LimitError struct {
	Subject    string
	Resource   string
	Daily      bool
	RetryAfter time.Duration
	Message    string
}

func (e *LimitError) Error() string { return e.Message }

// IsLimit reports if err is a refusal by a limit.
func IsLimit(err error) bool {
	var le *LimitError
	return errors.As(err, &le)
}

// Counter counts daily use.
// Incr adds one only while the count is below max.
// It returns the new count and reports if it added one.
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

// New returns a limiter. A resource that is not in limits has no limit.
func New(counter Counter, limits map[string]Limit) *Limiter {
	if counter == nil {
		counter = NewMemCounter()
	}
	return &Limiter{counter: counter, limits: limits, now: time.Now, buckets: map[string]*bucket{}}
}

// WithClock sets the clock. Tests use it.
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

// reserve takes a token now, or returns the wait until a token is free.
// It never takes a token that it does not give.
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

// Take uses one call of resource for subject now, or it refuses.
func (l *Limiter) Take(ctx context.Context, subject, resource string) error {
	return l.take(ctx, subject, resource, false)
}

// Wait is Take, but it waits for the rate up to MaxWait before it refuses.
// Wait never waits for the daily allowance.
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

// Used returns the use of resource by subject today, and the allowance.
// The allowance is 0 when the resource has no daily limit.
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

// Middleware puts a limit on an HTTP handler.
// subject gives the party to count. If it returns "", Middleware uses the client IP.
// A refusal is a 429 with Retry-After and {"error": <message>, "retry_after_s": n, "daily": bool}.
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

// ClientIP is the remote address of the request without the port.
// ClientIP does not trust forwarded headers.
// Behind a proxy, wrap the handler in BehindProxy, so RemoteAddr is the address of the visitor.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// BehindProxy sets r.RemoteAddr to the address of the visitor, for ClientIP, limits and logs.
// It does this only for a request from a proxy on the same host.
// Such a request comes from a loopback or private address.
// Docker's published ports send requests from the gateway of the network.
// The visitor is the last X-Forwarded-For entry, which the proxy writes.
// The platform's edge Caddy writes only the address that it sees.
// Use BehindProxy only when the app port is bound to 127.0.0.1 behind that proxy.
// The platform's compose files do this.
// Otherwise, a caller that can reach the port can send any address.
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
