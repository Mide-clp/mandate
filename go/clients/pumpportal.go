package clients

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"
)

// PumpPortal is the client for PumpPortal's free data streams
// (wss://pumpportal.fun/api/data: subscribeNewToken, subscribeMigration).
// The paid trade streams are never subscribed.
//
// Terms (vendor terms 9; D19 P2; D22): one websocket connection at a time,
// from the host's own address, never through a VPN or proxy. So:
//   - Run holds a process wide slot; a second Run while one is active
//     returns ErrPumpPortalBusy and opens nothing;
//   - within Run, connections are strictly one after another, with a
//     growing backoff between dials (2 s doubling to 5 minutes, reset after
//     a connection that stayed up 2 minutes), because repeated connection
//     attempts earn an hourly ban;
//   - the dialer is a plain net.Dialer: proxy environment variables
//     (HTTP_PROXY, HTTPS_PROXY, ALL_PROXY) are never read.
//
// The message fields are not documented; events are parsed permissively and
// carry the raw message.
type PumpPortal struct {
	cfg  PumpPortalConfig
	gate *Gate
	loop *wsLoop

	open      atomic.Int32 // connections open now (0 or 1)
	maxOpen   atomic.Int32 // the most ever open at once
	dials     atomic.Int64
	messages  atomic.Int64
	unmetered atomic.Int64
}

// PumpPortalURL is the data stream endpoint.
const PumpPortalURL = "wss://pumpportal.fun/api/data"

// ErrPumpPortalBusy is returned by Run when this process already holds the
// one PumpPortal connection.
var ErrPumpPortalBusy = errors.New("pumpportal: a connection is already open in this process")

// pumpPortalSlot is the process wide single connection slot.
var pumpPortalSlot = make(chan struct{}, 1)

// PumpPortalConfig configures the client. With neither stream chosen, both
// are subscribed.
type PumpPortalConfig struct {
	URL         string // default PumpPortalURL
	NewTokens   bool
	Migrations  bool
	OnEvent     func(PPEvent)
	OnState     func(StreamEvent)
	PingEvery   time.Duration // 30 s
	IdleTimeout time.Duration // 120 s with no frame at all ends the connection
	MinBackoff  time.Duration // 2 s
	MaxBackoff  time.Duration // 5 min
	StableAfter time.Duration // 2 min
	MeterEvery  time.Duration // 60 s
}

// PPEvent is one stream message about a token. Kind is new_token
// (txType create), migration (txType migrate), or other.
//
// Fields as seen live on 8 Nov 2026 for a create: signature,
// traderPublicKey, txType, mint, solInPool, tokensInPool, initialBuy,
// solAmount, newTokenBalance, marketCapSol, name, symbol, uri, pool. Pool
// names the launchpad ("pump", "bonk", ...): the new token stream is not
// pump.fun only. A migration message was not seen; its fields are parsed
// the same way and kept raw.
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

// IsPumpFun reports whether the event is from pump.fun's curve (pool "pump").
func (e *PPEvent) IsPumpFun() bool { return e.Pool == "pump" }

// PumpPortal makes the client on this app's gate. Run starts it.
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
	_ = noWait // the backoff is part of the terms: tests shorten it through the config, never skip it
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

// Run holds the one connection until ctx ends. It returns ErrPumpPortalBusy
// at once when another Run in this process holds it.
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
	// The loop returns on ctx without a down call; the session's deferred
	// close has run, so no connection is open.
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
	// onOpen counted the connection only if the dial succeeded.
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

// PumpPortalStats are the client's counters. MaxOpen is the most
// connections ever open at once in this client, which must stay 1.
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
