package github

import (
	"context"
	"sync"
	"time"
)

// limiter is a minimal token bucket: one token per interval, up to burst.
// It mirrors core/internal/clients/limiter.go, which is unexported there.
type limiter struct {
	mu       sync.Mutex
	interval time.Duration
	burst    int
	tokens   float64
	last     time.Time
}

func newLimiter(interval time.Duration, burst int) *limiter {
	return &limiter{interval: interval, burst: burst, tokens: float64(burst), last: time.Now()}
}

// Wait blocks until a token is available or ctx ends. A zero interval never waits.
func (l *limiter) Wait(ctx context.Context) error {
	if l.interval <= 0 {
		return nil
	}
	for {
		l.mu.Lock()
		now := time.Now()
		l.tokens += now.Sub(l.last).Seconds() / l.interval.Seconds()
		if l.tokens > float64(l.burst) {
			l.tokens = float64(l.burst)
		}
		l.last = now
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return nil
		}
		wait := time.Duration((1 - l.tokens) * float64(l.interval))
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}
