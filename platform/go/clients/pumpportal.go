package clients

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"
)

// PumpPortal is the client for the free data streams of PumpPortal.
// The endpoint is wss://pumpportal.fun/api/data, with subscribeNewToken and subscribeMigration.
// The client never subscribes to the paid trade streams.
//
// The vendor terms allow one websocket connection at a time.
// The connection must come from the host's own address, never through a VPN or proxy. Thus:
//   - Run holds one slot for the process.
//     A second Run while one is active returns ErrPumpPortalBusy and opens nothing.
//   - In Run, connections occur strictly one after the other.
//     The backoff between dials starts at 2 s and doubles up to 5 minutes.
//     It starts again after a connection that stays up for 2 minutes.
//     Many connection attempts cause a ban of one hour.
//   - The dialer is a plain net.Dialer.
//     It never reads the proxy environment variables (HTTP_PROXY, HTTPS_PROXY, ALL_PROXY).
//
// The message fields have no documentation.
// The client parses events with few rules and keeps the raw message.
type PumpPortal struct {
	cfg  PumpPortalConfig
	gate *Gate
	loop *wsLoop

	open      atomic.Int32 // connections open now (0 or 1)
	maxOpen   atomic.Int32 // the maximum number open at the same time
	dials     atomic.Int64
	messages  atomic.Int64
	unmetered atomic.Int64
}

// PumpPortalURL is the data stream endpoint.
const PumpPortalURL = "wss://pumpportal.fun/api/data"

// ErrPumpPortalBusy tells that this process already holds the one PumpPortal connection.
// Run returns it.
var ErrPumpPortalBusy = errors.New("pumpportal: a connection is already open in this process")

// pumpPortalSlot is the one connection slot of the process.
var pumpPortalSlot = make(chan struct{}, 1)

// PumpPortalConfig configures the client.
// If the config selects no stream, the client subscribes to the two streams.
type PumpPortalConfig struct {
	URL         string // default PumpPortalURL
	NewTokens   bool
	Migrations  bool
	OnEvent     func(PPEvent)
	OnState     func(StreamEvent)
	PingEvery   time.Duration // 30 s
	IdleTimeout time.Duration // 120 s with no frame ends the connection
	MinBackoff  time.Duration // 2 s
	MaxBackoff  time.Duration // 5 min
	StableAfter time.Duration // 2 min
	MeterEvery  time.Duration // 60 s
}

// PPEvent is one stream message about a token.
// Kind is new_token (txType create), migration (txType migrate) or other.
//
// The live fields of a create are signature, traderPublicKey, txType, mint, solInPool, tokensInPool,
// initialBuy, solAmount, newTokenBalance, marketCapSol, name, symbol, uri and pool.
// pool names the launchpad ("pump", "bonk", ...).
// Thus the new token stream is not only pump.fun.
// No migration message is recorded. The client parses its fields the same way and keeps them raw.
type PPEvent struct {
	Kind            string          `json:"-"`
	TxType          string          `json:"txType"`
	Signature       string          `json:"signature"`
	Mint            string          `json:"mint"`
	Trader          string          `json:"traderPublicKey"`
	Pool            string          `json:"pool"`
	Name            string          `json:"name"`
	Symbol          string          `json:"symbol"`
	URI             string          `json:"uri"`
	InitialBuy      *float64        `json:"initialBuy"`
	SolAmount       *float64        `json:"solAmount"`
	SolInPool       *float64        `json:"solInPool"`
	TokensInPool    *float64        `json:"tokensInPool"`
	NewTokenBalance *float64        `json:"newTokenBalance"`
	MarketCapSol    *float64        `json:"marketCapSol"`
	ReceivedAt      time.Time       `json:"-"`
	Raw             json.RawMessage `json:"-"`
}

// IsPumpFun reports if the event is from the pump.fun curve (pool "pump").
func (e *PPEvent) IsPumpFun() bool { return e.Pool == "pump" }

// PumpPortal makes the client on the gate of this app. Run starts it.
func (v *Vendors) PumpPortal(cfg PumpPortalConfig) *PumpPortal {
	return newPumpPortal(cfg, v.gates["pumpportal.stream"], v.opts.NoWait)
}

func newPumpPortal(cfg PumpPortalConfig, g *Gate, noWait bool) *PumpPortal {
	if cfg.URL == "" {
		cfg.URL = PumpPortalURL
	}
	if !cfg.NewTokens && !cfg.Migrations {
		cfg.NewTokens, cfg.Migrations = true, true
	}
	if cfg.PingEvery == 0 {
		cfg.PingEvery = 30 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 120 * time.Second
	}
	if cfg.MinBackoff == 0 {
		cfg.MinBackoff = 2 * time.Second
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = 5 * time.Minute
	}
	if cfg.StableAfter == 0 {
		cfg.StableAfter = 2 * time.Minute
	}
	if cfg.MeterEvery == 0 {
		cfg.MeterEvery = time.Minute
	}
	p := &PumpPortal{cfg: cfg, gate: g}
	p.loop = &wsLoop{URL: cfg.URL, Dial: directDial, PingEvery: cfg.PingEvery, IdleTimeout: cfg.IdleTimeout,
		MinBackoff: cfg.MinBackoff, MaxBackoff: cfg.MaxBackoff, StableAfter: cfg.StableAfter, NoSleep: false,
		OnDial: p.onDial, OnOpen: p.onOpen, OnMessage: p.onMessage, OnDown: p.onDown}
	_ = noWait // the terms require the backoff; tests make it shorter through the config, but never skip it
	return p
}

func (p *PumpPortal) state(e StreamEvent) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	if p.cfg.OnState != nil {
		p.cfg.OnState(e)
	}
}

// Run holds the one connection until ctx ends.
// It returns ErrPumpPortalBusy immediately when a different Run in this process holds the connection.
func (p *PumpPortal) Run(ctx context.Context) error {
	select {
	case pumpPortalSlot <- struct{}{}:
	default:
		return ErrPumpPortalBusy
	}
	defer func() { <-pumpPortalSlot }()
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(p.cfg.MeterEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				p.meter(ctx)
			}
		}
	}()
	err := p.loop.run(ctx)
	close(done)
	// The loop returns on ctx without a down call.
	// The deferred close of the session has run, so no connection is open.
	if p.open.Load() > 0 {
		p.open.Add(-1)
		p.state(StreamEvent{Kind: "disconnected", Err: err})
	}
	p.meter(context.Background())
	return err
}

func (p *PumpPortal) meter(ctx context.Context) {
	n := p.unmetered.Swap(0)
	if n == 0 || p.gate == nil {
		return
	}
	p.gate.quota.add(n, 0)
	p.gate.record(ctx, "messages", "ok", int(n), 0, 0)
}

func (p *PumpPortal) onDial() {
	p.dials.Add(1)
	if p.gate != nil {
		p.gate.record(context.Background(), "ws/connect", "ok", 1, 0, 0)
	}
}

func (p *PumpPortal) onOpen(c *wsConn) error {
	n := p.open.Add(1)
	for {
		m := p.maxOpen.Load()
		if n <= m || p.maxOpen.CompareAndSwap(m, n) {
			break
		}
	}
	p.state(StreamEvent{Kind: "connected"})
	if p.cfg.NewTokens {
		if err := c.WriteText([]byte(`{"method":"subscribeNewToken"}`)); err != nil {
			return err
		}
	}
	if p.cfg.Migrations {
		if err := c.WriteText([]byte(`{"method":"subscribeMigration"}`)); err != nil {
			return err
		}
	}
	return nil
}

func (p *PumpPortal) onDown(err error, attempt int, wait time.Duration) {
	// onOpen counts the connection only if the dial succeeds.
	if p.open.Load() > 0 {
		p.open.Add(-1)
	}
	p.state(StreamEvent{Kind: "disconnected", Err: err, Attempt: attempt, Wait: wait})
}

func (p *PumpPortal) onMessage(msg []byte) {
	p.messages.Add(1)
	p.unmetered.Add(1)
	var e PPEvent
	if err := json.Unmarshal(msg, &e); err != nil || (e.Mint == "" && e.TxType == "") {
		p.state(StreamEvent{Kind: "notice", Detail: RedactText(trim(msg))})
		return
	}
	switch strings.ToLower(e.TxType) {
	case "create":
		e.Kind = "new_token"
	case "migrate", "migration":
		e.Kind = "migration"
	default:
		e.Kind = "other"
	}
	e.ReceivedAt = time.Now().UTC()
	e.Raw = append(json.RawMessage(nil), msg...)
	if p.cfg.OnEvent != nil {
		p.cfg.OnEvent(e)
	}
}

// PumpPortalStats are the counters of the client.
// MaxOpen is the maximum number of connections open at the same time. It must stay 1.
type PumpPortalStats struct {
	Open     int
	MaxOpen  int
	Dials    int64
	Messages int64
}

// Stats returns the counters.
func (p *PumpPortal) Stats() PumpPortalStats {
	return PumpPortalStats{Open: int(p.open.Load()), MaxOpen: int(p.maxOpen.Load()), Dials: p.dials.Load(), Messages: p.messages.Load()}
}
