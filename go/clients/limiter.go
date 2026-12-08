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
// Examples are the gate's Client, the price history reader and the price refresh.
//
// The CoinGecko Demo key allows 100 calls a minute and 10,000 a month (coingecko.com/en/api/pricing).
// The core makes one call every 3 seconds.
// The worker uses the same key and makes one call every 2 seconds.
//
// SEC EDGAR allows 10 requests a second for each client on sec.gov (sec.gov/os/accessing-edgar-data).
// The core makes 4 a second on each of its two hosts.
// The worker makes 4 a second on each of its own hosts.
// Thus together they stay below the limit.
// The free FMP key has a daily count in the app.
// The interval here makes sure that a burst does not go past its minute limit.
//
// Yahoo's chart JSON is not official.
// The stock theme scan and the stock safety check read daily history from it.
// They make one call every 2 seconds, under the host name "yahoo-history".
// The quote calls of the price loop have their own interval.
// The app counts each call for each day.
//
// The free CoinMarketCap Basic key allows 50 requests a minute (coinmarketcap.com/api/pricing).
// The core is the only caller. It makes one call every 1.5 seconds (40 a minute).
// The app counts its credits separately.
//
// The CoinGecko Pro host (paid key, NewCoinGeckoPro) gets one call every 400 ms for each process.
// This is 150 a minute: a share of the paid plan limit with space for a second process on the same key.
// A test client (NewTestClient) never waits.
var sharedRates = map[string]time.Duration{
	"api.coingecko.com":         3 * time.Second,
	"pro-api.coingecko.com":     400 * time.Millisecond,
	"pro-api.coinmarketcap.com": 1500 * time.Millisecond,
	"www.sec.gov":               250 * time.Millisecond,
	"data.sec.gov":              250 * time.Millisecond,
	"efts.sec.gov":              250 * time.Millisecond,
	"financialmodelingprep.com": time.Second,
	"yahoo-history":             2 * time.Second,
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

// WaitHost blocks until the shared limiter of host gives a turn.
// For a host without a shared limit, it returns immediately.
func WaitHost(ctx context.Context, host string) error {
	if l, ok := sharedLimiter(host); ok {
		return l.Wait(ctx)
	}
	return nil
}
