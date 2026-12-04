// Package cg calls CoinGecko for Mandate. Only the core calls CoinGecko
// (ARCHITECTURE section 1). Every answer is handed to a Sink, which stores it
// under the sha256 of its body, so every number can point at the exact answer
// it came from (F1 Stored CoinGecko answers).
//
// Transport, rate limit, retries and replay are the platform's
// clients.CoinGecko (v0.2: Pro host, generic Get, ReplayTransport). This
// package adds what Mandate needs on top: the answer store and parsers that
// turn each number into a Draft fact naming its JSON path.
//
// The key is read at every call (keys.CoinGecko): with a key the call is live;
// without one it is answered from the fixtures directory (F12 Replay mode).
package cg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Answer is one stored CoinGecko reply.
type Answer struct {
	Endpoint  string // the template, e.g. /onchain/networks/solana/tokens/{address}/pools
	URL       string // key-free URL actually called
	Status    int
	Body      []byte
	Hash      string // sha256 of Body
	FetchedAt time.Time
	Recorded  bool // served from fixtures
}

// Sink stores each answer. The core's fact store implements it.
type Sink interface {
	SaveAnswer(ctx context.Context, a Answer) error
}

// ErrNoData means CoinGecko answered but had nothing for the subject.
var ErrNoData = errors.New("CoinGecko has no data for this")

// ErrAllowanceUsed is what an Allow returns when the day's calls are used.
var ErrAllowanceUsed = errors.New("the CoinGecko calls allowed for today are used")

// ErrNoSource means there is no key and no recordings to answer from.
var ErrNoSource = errors.New("there is no CoinGecko key and no recorded answers")

// Client is Mandate's CoinGecko client.
type Client struct {
	keyFn       func() string
	fixturesDir string
	sink        Sink
	now         func() time.Time
	base        *clients.Client // shared limiter and snapshots for live calls

	mu      sync.Mutex
	liveKey string
	live    *clients.CoinGecko
	replay  *clients.CoinGecko
	test    *clients.CoinGecko // tests: a fixed client

	// Allow, when set, is asked before every live call; an error stops the
	// call (a daily allowance, such as the check-ups' own). Answers from
	// recordings are never counted.
	Allow func(ctx context.Context) error
}

// New returns a client. keyFn is called at every request; "" means replay
// from fixturesDir.
func New(keyFn func() string, fixturesDir string, sink Sink) *Client {
	return &Client{keyFn: keyFn, fixturesDir: fixturesDir, sink: sink,
		now: func() time.Time { return time.Now().UTC() }, base: clients.New("")}
}

// NewForTest returns a client whose calls all go to g (an httptest-backed
// platform client).
func NewForTest(g *clients.CoinGecko, sink Sink) *Client {
	return &Client{keyFn: func() string { return "test" }, sink: sink, test: g,
		now: func() time.Time { return time.Now().UTC() }}
}

// SetClock replaces the clock used for replayed answers' fetch time.
func (c *Client) SetClock(now func() time.Time) { c.now = now }

// Replaying reports whether the next call would be answered from fixtures.
func (c *Client) Replaying() bool { return c.test == nil && c.keyFn() == "" }

func (c *Client) pick() (*clients.CoinGecko, bool, error) {
	if c.test != nil {
		return c.test, false, nil
	}
	key := c.keyFn()
	c.mu.Lock()
	defer c.mu.Unlock()
	if key != "" {
		if c.live == nil || c.liveKey != key {
			c.live = clients.NewCoinGeckoPro(c.base, key)
			c.liveKey = key
		}
		return c.live, false, nil
	}
	if c.fixturesDir == "" {
		return nil, true, ErrNoSource
	}
	if c.replay == nil {
		c.replay = clients.NewCoinGeckoProReplay(c.base, "", c.fixturesDir)
	}
	return c.replay, true, nil
}

// Key reads the key's plan and monthly use (or key.json when replaying).
func (c *Client) Key(ctx context.Context) (clients.KeyUsage, bool, error) {
	g, replay, err := c.pick()
	if err != nil {
		return clients.KeyUsage{}, replay, err
	}
	u, err := g.Key(ctx)
	if err != nil {
		return u, replay, errors.New(clients.RedactText(err.Error()))
	}
	return u, replay, nil
}

// Get calls path (below the host, starting /api/v3) with query, stores the
// answer and returns it. endpoint is the documented template.
func (c *Client) Get(ctx context.Context, endpoint, path string, query url.Values) (Answer, error) {
	pq := path
	if len(query) > 0 {
		pq += "?" + query.Encode()
	}
	a := Answer{Endpoint: endpoint, URL: clients.SafeURL(clients.CoinGeckoProRoot + pq)}
	g, replay, err := c.pick()
	if err != nil {
		return a, err
	}
	if !replay && c.Allow != nil {
		if err := c.Allow(ctx); err != nil {
			return a, err
		}
	}
	var raw json.RawMessage
	resp, err := g.Get(clients.Fresh(ctx), pq, &raw)
	if err != nil {
		if resp != nil {
			a.Status = resp.Status
		}
		if errors.Is(err, clients.ErrNoFixture) {
			return a, fmt.Errorf("CoinGecko %s: no recorded answer for this call", endpoint)
		}
		return a, fmt.Errorf("CoinGecko %s did not answer: %s", endpoint, clients.RedactText(err.Error()))
	}
	a.Status, a.Body, a.Recorded = resp.Status, resp.Body, resp.Replay || replay
	if a.Status == 0 {
		a.Status = http.StatusOK
	}
	a.FetchedAt = resp.FetchedAt.UTC()
	if a.FetchedAt.IsZero() || a.Recorded {
		a.FetchedAt = c.now()
	}
	if resp.URL != "" {
		a.URL = clients.SafeURL(resp.URL)
	}
	sum := sha256.Sum256(a.Body)
	a.Hash = hex.EncodeToString(sum[:])
	if c.sink != nil {
		if err := c.sink.SaveAnswer(ctx, a); err != nil {
			return a, fmt.Errorf("store CoinGecko answer: %w", err)
		}
	}
	return a, nil
}

// FixtureName is the file name a recording of this call must have.
func FixtureName(path string, query url.Values) string {
	u := clients.CoinGeckoProRoot + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	return clients.ReplayName(req)
}

// TrimHost strips the host from a stored URL for display.
func TrimHost(u string) string {
	return strings.TrimPrefix(u, clients.CoinGeckoProRoot)
}
