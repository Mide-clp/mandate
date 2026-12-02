package clients

import (
	"context"
	"sync"
	"time"
)

// limiter is a minimal token bucket: one token per interval, up to burst.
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

// sharedRates are hosts whose limit belongs to an API key, not to a client:
// every client in the process (the gate's Client, the price history reader
// and the price refresh in internal/prices) takes its turn from one limiter
// per host. CoinGecko's Demo key allows 100 calls a minute and 10,000 a month
// (coingecko.com/en/api/pricing, 11 Oct 2026); the core keeps to one call
// every 3 seconds and the worker, which shares the key, to one every 2.
//
// SEC EDGAR allows 10 requests a second per client across sec.gov
// (sec.gov/os/accessing-edgar-data); the core keeps to 4 a second on each of
// its two hosts, the worker to 4 a second on each of its own, so the two
// together stay under the ceiling. FMP's free key is counted per day
// (internal/quota), and spaced here so a burst never trips its minute limit.
//
// Yahoo's chart JSON is unofficial: the stock theme scan and the stock
// safety check read daily history from it at one call every 2 seconds,
// under the pseudo host "yahoo-history" (the price loop's quote calls keep
// their own pace), and count each call per day (package quota).
//
// CoinMarketCap's free Basic key allows 50 requests a minute
// (coinmarketcap.com/api/pricing, 20 Oct 2026); the core, its only caller,
// keeps to one call every 1.5 seconds (40 a minute). Its credits are counted
// apart (core/internal/cmc).
//
// CoinGecko's Pro host (paid key, NewCoinGeckoPro) is spaced at one call
// every 400 ms per process (150 a minute), a share of the paid plan's
// per-minute limit that leaves room for a second process on the same key.
// Replayed calls (ReplayTransport) never wait.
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

// WaitHost blocks until host's process-wide limiter gives a turn. Hosts
// without a shared limit return at once.
func WaitHost(ctx context.Context, host string) error {
	if l, ok := sharedLimiter(host); ok {
		return l.Wait(ctx)
	}
	return nil
}
