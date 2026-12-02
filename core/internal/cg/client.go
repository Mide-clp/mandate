// Package cg calls CoinGecko for Mandate. Only the core calls CoinGecko
// (ARCHITECTURE section 1). Every answer is handed to a Sink, which stores it
// under the sha256 of its body, so every number can point at the exact answer
// it came from (F1 Stored CoinGecko answers).
//
// Live calls go through the platform's clients.Client (rate limit, retries,
// snapshots) on the Pro host. With no key, calls are answered from a fixtures
// directory by clients.ReplayTransport under clients.ReplayName file names
// (F12 Replay mode). The endpoint wrappers live here until platform changes
// C3 and C6 land upstream (requests/mandate.md).
package cg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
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

// Client is Mandate's CoinGecko client.
type Client struct {
	key      string
	root     string
	live     *clients.Client
	replay   *http.Client
	sink     Sink
	now      func() time.Time
	recorded bool
}

// ErrNoData means CoinGecko answered but had nothing for the subject.
var ErrNoData = errors.New("coingecko has no data for this")

// New returns a live client when key is set, else a replay client reading
// fixturesDir. root overrides the host for tests ("" = Pro host).
func New(key, fixturesDir, root string, sink Sink) *Client {
	if root == "" {
		root = clients.CoinGeckoProRoot
	}
	c := &Client{key: key, root: strings.TrimRight(root, "/"), sink: sink, now: func() time.Time { return time.Now().UTC() }}
	if key != "" {
		c.live = clients.New("")
	} else {
		c.recorded = true
		c.replay = &http.Client{Transport: &clients.ReplayTransport{Dir: fixturesDir}, Timeout: 15 * time.Second}
	}
	return c
}

// NewWithHTTP is for tests: a live client whose requests go to hc.
func NewWithHTTP(key, root string, hc *http.Client, sink Sink) *Client {
	c := &Client{key: key, root: strings.TrimRight(root, "/"), sink: sink, replay: hc, now: func() time.Time { return time.Now().UTC() }}
	return c
}

// Replaying reports whether answers come from fixtures.
func (c *Client) Replaying() bool { return c.recorded }

// SetClock replaces the clock (tests, replay with a fixed date).
func (c *Client) SetClock(now func() time.Time) { c.now = now }

// Get calls path (which starts with /api/v3) with query, stores the answer and
// returns it. endpoint is the documented template recorded with the answer.
func (c *Client) Get(ctx context.Context, endpoint, path string, query url.Values) (Answer, error) {
	u := c.root + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var a Answer
	a.Endpoint = endpoint
	a.URL = clients.SafeURL(u)
	if c.live != nil {
		resp, err := c.live.Do(clients.Fresh(ctx), http.MethodGet, u, map[string]string{"x-cg-pro-api-key": c.key, "accept": "application/json"}, nil)
		if err != nil {
			return a, fmt.Errorf("CoinGecko %s: %s", endpoint, clients.RedactText(err.Error()))
		}
		a.Status, a.Body, a.FetchedAt = resp.Status, resp.Body, resp.FetchedAt.UTC()
	} else {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return a, err
		}
		req.Header.Set("accept", "application/json")
		req.Header.Set("User-Agent", clients.UserAgent)
		if c.key != "" {
			req.Header.Set("x-cg-pro-api-key", c.key)
		}
		resp, err := c.replay.Do(req)
		if err != nil {
			return a, fmt.Errorf("CoinGecko %s: %s", endpoint, clients.RedactText(err.Error()))
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return a, err
		}
		a.Status, a.Body, a.FetchedAt = resp.StatusCode, body, c.now()
		a.Recorded = resp.Header.Get(clients.ReplayHeader) == "1"
		if resp.StatusCode == http.StatusNotFound && a.Recorded {
			return a, fmt.Errorf("CoinGecko %s: no recorded answer for this call", endpoint)
		}
		if resp.StatusCode >= 400 {
			return a, fmt.Errorf("CoinGecko %s answered %d", endpoint, resp.StatusCode)
		}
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
func FixtureName(root, path string, query url.Values) string {
	if root == "" {
		root = clients.CoinGeckoProRoot
	}
	u := strings.TrimRight(root, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	return clients.ReplayName(req)
}
