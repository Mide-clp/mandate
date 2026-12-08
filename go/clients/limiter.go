package clients

import (
	"context"
	"sync"
	"time"
)

// limiter is a small token bucket: one token for each interval, up to burst.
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

// Wait blocks until a token is available or ctx ends.
// A zero interval never waits.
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

// sharedRates are hosts with a limit for each API key, not for each client.
// All clients in the process use one limiter for each such host.
//
// The CoinGecko Demo key allows 100 calls a minute and 10,000 a month (coingecko.com/en/api/pricing).
// The core makes one call every 3 seconds.
//
// The CoinGecko Pro host (paid key, NewCoinGeckoPro) gets one call every 400 ms for each process.
// This is 150 a minute: a share of the paid plan limit with space for a second process on the same key.
// A test client (NewTestClient) never waits.
var sharedRates = map[string]time.Duration{
	"api.coingecko.com":     3 * time.Second,
	"pro-api.coingecko.com": 400 * time.Millisecond,
}

var (
	sharedMu       sync.Mutex
	sharedLimiters = map[string]*limiter{}
)

func sharedLimiter(host string) (*limiter, bool) {
	r, ok := sharedRates[host]
	if !ok {
		return nil, false
	}
	sharedMu.Lock()
	defer sharedMu.Unlock()
	l, ok := sharedLimiters[host]
	if !ok {
		l = newLimiter(r, 2)
		sharedLimiters[host] = l
	}
	return l, true
}

// SetRate changes the interval between calls for a host.
// If the host already has a limiter, the client builds it again at the next use.
func (c *Client) SetRate(host string, every time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rates[host] = every
	delete(c.limiters, host)
}
