package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// HeliusLogs is one standard Solana websocket to Helius for logsSubscribe (wallet detection).
// The method allows exactly one address in the mentions filter of each subscription.
// Thus each watched wallet is one subscription. All subscriptions use this one connection.
// It sends a ping every 30 seconds to keep the connection open.
// It connects again with backoff: 1, 2, 4, 8, 16, then 30 s.
// On each new connection, it sends all registered subscriptions again, as HeliusStream does.
//
// Billing is by bytes, as for the enhanced stream (helius.dev/docs/billing/credits).
// Each 0.1 MB of stream data costs 2 credits. Each new connection costs 1 credit.
// The client counts the payload bytes of each message.
// One time each minute, it writes the count as one vendor_usage row.
// The row has endpoint logsSubscribe, units = bytes, and credits = bytes x 20 / 1,000,000.
// Stats().Bytes is the total count since start.
// A caller can record its own share from the differences, for example the desk's detect_ws_bytes.
type HeliusLogs struct {
	cfg   HeliusLogsConfig
	gate  *Gate
	loop  *wsLoop
	mu    sync.Mutex
	conn  *wsConn
	subs  map[int64]*logsSub
	bySrv map[int64]int64
	reqs  map[int64]int64 // request id to local id; -1 is an unsubscribe
	next  int64
	reqID int64

	bytes     atomic.Int64
	unmetered atomic.Int64
	notes     atomic.Int64
	dials     atomic.Int64
	lastSlot  atomic.Uint64
	connected atomic.Bool
}

// LogsNotification is one logsNotification.
// Err is the error of the transaction. It is null for a successful transaction.
// Logs are its log lines as sent.
type LogsNotification struct {
	Sub        int64 // the id Subscribe returned
	Address    string
	Signature  string
	Slot       uint64
	Err        json.RawMessage
	Logs       []string
	Bytes      int
	ReceivedAt time.Time
}

// Failed reports if the transaction failed on chain.
func (n LogsNotification) Failed() bool { return len(n.Err) > 0 && string(n.Err) != "null" }

// HeliusLogsConfig configures a logs stream. Zero durations use the defaults.
// Commitment "" means confirmed.
type HeliusLogsConfig struct {
	URL         string // a ws or wss URL; default HeliusStreamBase with the key
	Commitment  string
	OnLogs      func(LogsNotification)
	OnEvent     func(StreamEvent)
	PingEvery   time.Duration // 30 s
	IdleTimeout time.Duration // 90 s: a quiet wallet sends nothing for long periods, and the pongs keep the connection open
	MinBackoff  time.Duration // 1 s
	MaxBackoff  time.Duration // 30 s
	MeterEvery  time.Duration // 60 s
}

type logsSub struct {
	id      int64
	address string
	server  int64
}

// HeliusLogs makes a logs stream on the Helius stream gate of this app. Run starts it.
func (v *Vendors) HeliusLogs(cfg HeliusLogsConfig) *HeliusLogs {
	if cfg.URL == "" {
		cfg.URL = HeliusStreamBase + "/?api-key=" + url.QueryEscape(v.keys.Helius)
		if b := v.opts.Bases["helius_logs"]; b != "" {
			cfg.URL = b
		}
	}
	return newHeliusLogs(cfg, v.gates["helius.stream"], v.opts.NoWait)
}

func newHeliusLogs(cfg HeliusLogsConfig, g *Gate, noWait bool) *HeliusLogs {
	if cfg.Commitment == "" {
		cfg.Commitment = "confirmed"
	}
	if cfg.PingEvery == 0 {
		cfg.PingEvery = 30 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 90 * time.Second
	}
	if cfg.MinBackoff == 0 {
		cfg.MinBackoff = time.Second
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = 30 * time.Second
	}
	if cfg.MeterEvery == 0 {
		cfg.MeterEvery = time.Minute
	}
	s := &HeliusLogs{cfg: cfg, gate: g, subs: map[int64]*logsSub{}, bySrv: map[int64]int64{}, reqs: map[int64]int64{}}
	s.loop = &wsLoop{URL: cfg.URL, PingEvery: cfg.PingEvery, IdleTimeout: cfg.IdleTimeout, MinBackoff: cfg.MinBackoff,
		MaxBackoff: cfg.MaxBackoff, StableAfter: 2 * time.Minute, NoSleep: noWait,
		OnDial: s.onDial, OnOpen: s.onOpen, OnMessage: s.onMessage, OnDown: s.onDown}
	return s
}

func (s *HeliusLogs) emit(e StreamEvent) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent(e)
	}
}

// Run keeps the connection open until ctx ends, and meters its bytes.
func (s *HeliusLogs) Run(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(s.cfg.MeterEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				s.meter(ctx)
			}
		}
	}()
	err := s.loop.run(ctx)
	close(done)
	if s.connected.Swap(false) {
		s.mu.Lock()
		s.conn = nil
		s.mu.Unlock()
		s.emit(StreamEvent{Kind: "disconnected", Err: err, LastSlot: s.lastSlot.Load()})
	}
	s.meter(context.Background())
	return err
}

func (s *HeliusLogs) meter(ctx context.Context) {
	b := s.unmetered.Swap(0)
	if b == 0 || s.gate == nil {
		return
	}
	credits := float64(b) * 20 / 1_000_000
	s.gate.quota.add(0, credits)
	s.gate.record(ctx, "logsSubscribe", "ok", int(b), credits, 0)
}

func (s *HeliusLogs) onDial() {
	s.dials.Add(1)
	if s.gate != nil {
		s.gate.quota.add(1, 1)
		s.gate.record(context.Background(), "ws/connect", "ok", 1, 1, 0)
	}
}

func (s *HeliusLogs) onOpen(c *wsConn) error {
	s.mu.Lock()
	s.conn = c
	s.bySrv = map[int64]int64{}
	s.reqs = map[int64]int64{}
	subs := make([]*logsSub, 0, len(s.subs))
	for _, sub := range s.subs {
		sub.server = 0
		subs = append(subs, sub)
	}
	s.mu.Unlock()
	s.connected.Store(true)
	s.emit(StreamEvent{Kind: "connected", LastSlot: s.lastSlot.Load()})
	for _, sub := range subs {
		if err := s.send(sub); err != nil {
			return err
		}
	}
	return nil
}

func (s *HeliusLogs) onDown(err error, attempt int, wait time.Duration) {
	s.mu.Lock()
	s.conn = nil
	s.mu.Unlock()
	s.connected.Store(false)
	s.emit(StreamEvent{Kind: "disconnected", Err: err, LastSlot: s.lastSlot.Load(), Attempt: attempt, Wait: wait})
}

func (s *HeliusLogs) send(sub *logsSub) error {
	s.mu.Lock()
	c := s.conn
	if c == nil {
		s.mu.Unlock()
		return nil
	}
	s.reqID++
	id := s.reqID
	s.reqs[id] = sub.id
	s.mu.Unlock()
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "logsSubscribe",
		"params": []any{map[string]any{"mentions": []string{sub.address}}, map[string]any{"commitment": s.cfg.Commitment}}})
	if err != nil {
		return err
	}
	return c.WriteText(b)
}

// ErrLogsAddress tells that the address is empty.
var ErrLogsAddress = errors.New("logsSubscribe: one non empty address per subscription")

// Subscribe registers a subscription for one address. If the stream is connected, it sends it now.
// It sends the subscription again on each new connection until Unsubscribe.
// The returned id does not change across reconnects.
func (s *HeliusLogs) Subscribe(address string) (int64, error) {
	if address == "" {
		return 0, ErrLogsAddress
	}
	s.mu.Lock()
	s.next++
	sub := &logsSub{id: s.next, address: address}
	s.subs[sub.id] = sub
	s.mu.Unlock()
	return sub.id, s.send(sub)
}

// Unsubscribe drops a subscription.
// If the server confirmed the subscription, it sends logsUnsubscribe.
// If the subscription waits for its reply, it unsubscribes when the reply arrives.
func (s *HeliusLogs) Unsubscribe(id int64) error {
	s.mu.Lock()
	sub, ok := s.subs[id]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	delete(s.subs, id)
	server, c := sub.server, s.conn
	if server != 0 {
		delete(s.bySrv, server)
	}
	s.mu.Unlock()
	if server == 0 || c == nil {
		return nil
	}
	return s.sendUnsub(c, server)
}

func (s *HeliusLogs) sendUnsub(c *wsConn, server int64) error {
	s.mu.Lock()
	s.reqID++
	id := s.reqID
	s.reqs[id] = -1
	s.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "logsUnsubscribe", "params": []any{server}})
	return c.WriteText(b)
}

func (s *HeliusLogs) onMessage(msg []byte) {
	n := int64(len(msg))
	s.bytes.Add(n)
	s.unmetered.Add(n)
	now := time.Now().UTC()
	var m streamMsg
	if err := json.Unmarshal(msg, &m); err != nil {
		s.emit(StreamEvent{Kind: "notice", Detail: "undecodable message: " + RedactText(trim(msg))})
		return
	}
	switch {
	case m.Method == "logsNotification" && m.Params != nil:
		var r struct {
			Context struct {
				Slot uint64 `json:"slot"`
			} `json:"context"`
			Value struct {
				Signature string          `json:"signature"`
				Err       json.RawMessage `json:"err"`
				Logs      []string        `json:"logs"`
			} `json:"value"`
		}
		json.Unmarshal(m.Params.Result, &r)
		if r.Context.Slot > s.lastSlot.Load() {
			s.lastSlot.Store(r.Context.Slot)
		}
		s.notes.Add(1)
		s.mu.Lock()
		local, ok := s.bySrv[m.Params.Subscription]
		var addr string
		if ok {
			if sub := s.subs[local]; sub != nil {
				addr = sub.address
			}
		}
		s.mu.Unlock()
		if !ok {
			return // a subscription that the client drops; its bytes are counted
		}
		if s.cfg.OnLogs != nil {
			s.cfg.OnLogs(LogsNotification{Sub: local, Address: addr, Signature: r.Value.Signature, Slot: r.Context.Slot,
				Err: r.Value.Err, Logs: r.Value.Logs, Bytes: len(msg), ReceivedAt: now})
		}
	case m.ID != nil:
		s.mu.Lock()
		local, ok := s.reqs[*m.ID]
		delete(s.reqs, *m.ID)
		s.mu.Unlock()
		if !ok || local < 0 {
			return
		}
		if m.Error != nil {
			s.mu.Lock()
			delete(s.subs, local)
			s.mu.Unlock()
			s.emit(StreamEvent{Kind: "sub_error", Sub: local, Err: &RPCError{Method: "logsSubscribe", Code: m.Error.Code, Message: RedactText(m.Error.Message)}})
			return
		}
		var server int64
		if err := json.Unmarshal(m.Result, &server); err != nil {
			s.emit(StreamEvent{Kind: "sub_error", Sub: local, Err: fmt.Errorf("logsSubscribe: reply %s", RedactText(trim(m.Result)))})
			return
		}
		s.mu.Lock()
		sub, live := s.subs[local]
		if live {
			sub.server = server
			s.bySrv[server] = local
		}
		c := s.conn
		s.mu.Unlock()
		if !live {
			if c != nil {
				s.sendUnsub(c, server)
			}
			return
		}
		s.emit(StreamEvent{Kind: "subscribed", Sub: local, ServerSub: server})
	default:
		s.emit(StreamEvent{Kind: "notice", Detail: RedactText(trim(msg))})
	}
}

// LogsStats are the counters of a logs stream.
type LogsStats struct {
	Connected     bool
	Dials         int64
	Bytes         int64 // payload bytes received, all time
	Notifications int64
	LastSlot      uint64
	Subscriptions int
}

// Stats returns the counters.
func (s *HeliusLogs) Stats() LogsStats {
	s.mu.Lock()
	n := len(s.subs)
	s.mu.Unlock()
	return LogsStats{Connected: s.connected.Load(), Dials: s.dials.Load(), Bytes: s.bytes.Load(),
		Notifications: s.notes.Load(), LastSlot: s.lastSlot.Load(), Subscriptions: n}
}
