// Package vault reads the treasury from the chain: the Squads multisig (its
// members, threshold and the agent key's permissions), the vault's balances
// and a mint's authorities. Every call returns the RPC's raw reply so the
// core can keep it in its fact store.
package vault

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Caller is the JSON-RPC surface the readers need. *wallet.Client
// satisfies it; tests use a fake or an httptest server.
type Caller interface {
	Call(ctx context.Context, method string, params any, out any) error
}

// Raw is one RPC exchange as it happened: the method, the parameters sent
// and the body the RPC answered with (the whole JSON-RPC envelope when the
// client was made by NewClient; otherwise a reconstructed envelope around
// the result, and Reconstructed is true).
type Raw struct {
	Method        string          `json:"method"`
	Params        json.RawMessage `json:"params"`
	Body          []byte          `json:"-"`
	Slot          uint64          `json:"slot"`
	At            time.Time       `json:"at"`
	Reconstructed bool            `json:"reconstructed"`
}

type sinkKey struct{}

type sink struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (s *sink) add(b []byte) {
	s.mu.Lock()
	s.bodies = append(s.bodies, b)
	s.mu.Unlock()
}

func (s *sink) last() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bodies) == 0 {
		return nil
	}
	return s.bodies[len(s.bodies)-1]
}

// capture is an http.RoundTripper that copies each reply body into the
// sink the request's context carries.
type capture struct{ base http.RoundTripper }

func (c capture) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := allowRPC(req.Context()); err != nil {
		return nil, err
	}
	resp, err := c.base.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	s, _ := req.Context().Value(sinkKey{}).(*sink)
	if s == nil {
		return resp, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	s.add(b)
	resp.Body = io.NopCloser(bytes.NewReader(b))
	return resp, nil
}

// NewClient makes the platform's wallet RPC client with a transport that
// keeps each raw reply body for the readers. A nil hc uses a 20 s timeout
// and the environment's proxy, as wallet.NewClient does. The URL may carry
// an API key; the wallet client scrubs it from errors and Raw never holds
// the URL.
func NewClient(rpcURL string, hc *http.Client) *wallet.Client {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	}
	base := hc.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	c := *hc
	c.Transport = capture{base: base}
	return wallet.NewClient(rpcURL, &c)
}

// call makes one request and returns its result and raw exchange.
func call(ctx context.Context, c Caller, now func() time.Time, method string, params []any) (json.RawMessage, Raw, error) {
	s := &sink{}
	var result json.RawMessage
	err := c.Call(context.WithValue(ctx, sinkKey{}, s), method, params, &result)
	p, _ := json.Marshal(params)
	r := Raw{Method: method, Params: p, At: now().UTC(), Body: s.last()}
	if r.Body == nil && err == nil {
		r.Body, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "result": result})
		r.Reconstructed = true
	}
	var slot struct {
		Context *struct {
			Slot uint64 `json:"slot"`
		} `json:"context"`
	}
	if err == nil && json.Unmarshal(result, &slot) == nil && slot.Context != nil {
		r.Slot = slot.Context.Slot
	}
	return result, r, err
}
