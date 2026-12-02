package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// HeliusStream is one websocket to Helius's enhanced endpoint for
// transactionSubscribe (Developer plan and up). It keeps the connection with
// a ping every 30 seconds (the docs ask for one a minute against a 10 minute
// inactivity timer), reconnects with backoff (1, 2, 4, 8, 16, then 30 s;
// brief 11), and re-issues every registered subscription on each new
// connection, because Helius does not replay missed messages. Each
// reconnect is reported with the last slot seen, so the caller can record
// the gap and backfill it.
//
// Billing is by bytes: 2 credits per 0.1 MB of uncompressed streamed data
// and 1 credit per connection opened (helius.dev/docs/billing/credits, 8 Nov
// 2026). The client counts the payload bytes of every message it receives
// (no compression is negotiated) and meters them once a minute as one
// vendor_usage row: units = bytes, credits = bytes x 20 / 1,000,000.
type HeliusStream struct {
	cfg   HeliusStreamConfig
	url   string // keyed
	gate  *Gate
	loop  *wsLoop
	mu    sync.Mutex
	conn  *wsConn
	subs  map[int64]*streamSub
	bySrv map[int64]int64 // server subscription id to local id
	reqs  map[int64]int64 // request id to local id (subscribe); negative local id: an unsubscribe
	next  int64
	reqID int64

	bytes     atomic.Int64 // all time
	unmetered atomic.Int64 // since the last meter row
	notes     atomic.Int64
	dials     atomic.Int64
	lastSlot  atomic.Uint64
	connected atomic.Bool
}

// HeliusStreamBase is the enhanced websocket endpoint.
const HeliusStreamBase = "wss://mainnet.helius-rpc.com"

// HeliusMaxFilterAddresses is the documented cap across accountInclude,
// accountExclude and accountRequired.
const HeliusMaxFilterAddresses = 50000

// TxFilter is transactionSubscribe's filter.
type TxFilter struct {
	AccountInclude  []string `json:"accountInclude,omitempty"`
	AccountExclude  []string `json:"accountExclude,omitempty"`
	AccountRequired []string `json:"accountRequired,omitempty"`
	Vote            *bool    `json:"vote,omitempty"`
	Failed          *bool    `json:"failed,omitempty"`
	Signature       string   `json:"signature,omitempty"`
}

// TxOptions are transactionSubscribe's options.
type TxOptions struct {
	Commitment                     string `json:"commitment,omitempty"`
	Encoding                       string `json:"encoding,omitempty"`
	TransactionDetails             string `json:"transactionDetails,omitempty"`
	ShowRewards                    *bool  `json:"showRewards,omitempty"`
	MaxSupportedTransactionVersion *int   `json:"maxSupportedTransactionVersion,omitempty"`
}

// DeskTxFilter is brief 7.1's filter: the curve and pool accounts, no vote
// and no failed transactions.
func DeskTxFilter(accounts []string) TxFilter {
	f := false
	return TxFilter{AccountInclude: accounts, Vote: &f, Failed: &f}
}

// DeskTxOptions are brief 7.1's options: confirmed, base64, full details,
// no rewards, transaction versions up to 1.
func DeskTxOptions() TxOptions {
	f, v := false, 1
	return TxOptions{Commitment: "confirmed", Encoding: "base64", TransactionDetails: "full", ShowRewards: &f, MaxSupportedTransactionVersion: &v}
}

// TxNotification is one transactionNotification. Result is params.result as
// received (signature, slot, and the transaction with its meta); decoding
// it is the desk's decoder's work.
type TxNotification struct {
	Sub        int64 // the id Subscribe returned
	Signature  string
	Slot       uint64
	Result     json.RawMessage
	Bytes      int // the message's payload size, the billed figure
	ReceivedAt time.Time
}

// StreamEvent reports a stream's state: connected, disconnected (with the
// error, the last slot seen and the wait before the next dial), subscribed
// (a server id for a local one), sub_error (the vendor refused a
// subscription; it is dropped), and notice (any other message the client
// does not act on).
type StreamEvent struct {
	Kind      string
	At        time.Time
	Err       error
	LastSlot  uint64
	Attempt   int
	Wait      time.Duration
	Sub       int64
	ServerSub int64
	Detail    string
}

// HeliusStreamConfig configures a stream. Zero durations take the defaults.
type HeliusStreamConfig struct {
	URL         string // a ws or wss URL; default HeliusStreamBase with the key
	OnTx        func(TxNotification)
	OnEvent     func(StreamEvent)
	PingEvery   time.Duration // 30 s
	IdleTimeout time.Duration // 60 s with no frame at all ends the connection
	MinBackoff  time.Duration // 1 s
	MaxBackoff  time.Duration // 30 s
	MeterEvery  time.Duration // 60 s
}

type streamSub struct {
	id     int64
	filter TxFilter
	opts   TxOptions
	server int64
}

// HeliusStream makes a stream on this app's Helius gate. Run starts it.
func (v *Vendors) HeliusStream(cfg HeliusStreamConfig) *HeliusStream {
	if cfg.URL == "" {
		cfg.URL = HeliusStreamBase + "/?api-key=" + url.QueryEscape(v.keys.Helius)
		if b := v.opts.Bases["helius_stream"]; b != "" {
			cfg.URL = b
		}
	}
	return newHeliusStream(cfg, v.gates["helius.stream"], v.opts.NoWait)
}

func newHeliusStream(cfg HeliusStreamConfig, g *Gate, noWait bool) *HeliusStream {
	if cfg.PingEvery == 0 {
		cfg.PingEvery = 30 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 60 * time.Second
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
	s := &HeliusStream{cfg: cfg, url: cfg.URL, gate: g, subs: map[int64]*streamSub{}, bySrv: map[int64]int64{}, reqs: map[int64]int64{}}
	s.loop = &wsLoop{URL: cfg.URL, PingEvery: cfg.PingEvery, IdleTimeout: cfg.IdleTimeout, MinBackoff: cfg.MinBackoff,
		MaxBackoff: cfg.MaxBackoff, StableAfter: 2 * time.Minute, NoSleep: noWait,
		OnDial: s.onDial, OnOpen: s.onOpen, OnMessage: s.onMessage, OnDown: s.onDown}
	return s
}

func (s *HeliusStream) emit(e StreamEvent) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	if s.cfg.OnEvent != nil {
		s.cfg.OnEvent(e)
	}
}

// Run holds the stream open until ctx ends, and meters its bytes.
func (s *HeliusStream) Run(ctx context.Context) error {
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

func (s *HeliusStream) meter(ctx context.Context) {
	b := s.unmetered.Swap(0)
	if b == 0 || s.gate == nil {
		return
	}
	credits := float64(b) * 20 / 1_000_000
	s.gate.quota.add(0, credits)
	s.gate.record(ctx, "transactionSubscribe", "ok", int(b), credits, 0)
}

func (s *HeliusStream) onDial() {
	s.dials.Add(1)
	if s.gate != nil {
		s.gate.quota.add(1, 1)
		s.gate.record(context.Background(), "ws/connect", "ok", 1, 1, 0)
	}
}

func (s *HeliusStream) onOpen(c *wsConn) error {
	s.mu.Lock()
	s.conn = c
	s.bySrv = map[int64]int64{}
	s.reqs = map[int64]int64{}
	subs := make([]*streamSub, 0, len(s.subs))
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

func (s *HeliusStream) onDown(err error, attempt int, wait time.Duration) {
	s.mu.Lock()
	s.conn = nil
	s.mu.Unlock()
	s.connected.Store(false)
	s.emit(StreamEvent{Kind: "disconnected", Err: err, LastSlot: s.lastSlot.Load(), Attempt: attempt, Wait: wait})
}

func (s *HeliusStream) send(sub *streamSub) error {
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
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "transactionSubscribe", "params": []any{sub.filter, sub.opts}})
	if err != nil {
		return err
	}
	return c.WriteText(b)
}

// Subscribe registers a subscription and sends it now if connected; it is
// re-sent on every new connection until Unsubscribe. The returned id is
// stable across reconnects. A second subscribe for the same accounts is a
// duplicate on Helius's side (the docs say so); the caller's watch set
// manager subscribes the new set, then unsubscribes the old.
func (s *HeliusStream) Subscribe(f TxFilter, o TxOptions) (int64, error) {
	if n := len(f.AccountInclude) + len(f.AccountExclude) + len(f.AccountRequired); n > HeliusMaxFilterAddresses {
		return 0, fmt.Errorf("transactionSubscribe: %d addresses over the %d cap", n, HeliusMaxFilterAddresses)
	}
	s.mu.Lock()
	s.next++
	sub := &streamSub{id: s.next, filter: f, opts: o}
	s.subs[sub.id] = sub
	s.mu.Unlock()
	return sub.id, s.send(sub)
}

// Unsubscribe drops a subscription and, when the server has confirmed it,
// sends transactionUnsubscribe. A subscription still waiting for its reply
// is unsubscribed when the reply arrives.
func (s *HeliusStream) Unsubscribe(id int64) error {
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

func (s *HeliusStream) sendUnsub(c *wsConn, server int64) error {
	s.mu.Lock()
	s.reqID++
	id := s.reqID
	s.reqs[id] = -1
	s.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "transactionUnsubscribe", "params": []any{server}})
	return c.WriteText(b)
}

type streamMsg struct {
	ID     *int64          `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Params *struct {
		Subscription int64           `json:"subscription"`
		Result       json.RawMessage `json:"result"`
	} `json:"params"`
}

func (s *HeliusStream) onMessage(msg []byte) {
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
	case m.Method == "transactionNotification" && m.Params != nil:
		var head struct {
			Signature string `json:"signature"`
			Slot      uint64 `json:"slot"`
		}
		json.Unmarshal(m.Params.Result, &head)
		if head.Slot > s.lastSlot.Load() {
			s.lastSlot.Store(head.Slot)
		}
		s.notes.Add(1)
		s.mu.Lock()
		local, ok := s.bySrv[m.Params.Subscription]
		s.mu.Unlock()
		if !ok {
			return // a subscription being dropped; its bytes are counted
		}
		if s.cfg.OnTx != nil {
			s.cfg.OnTx(TxNotification{Sub: local, Signature: head.Signature, Slot: head.Slot, Result: m.Params.Result, Bytes: len(msg), ReceivedAt: now})
		}
	case m.ID != nil:
		s.mu.Lock()
		local, ok := s.reqs[*m.ID]
		delete(s.reqs, *m.ID)
		s.mu.Unlock()
		if !ok || local < 0 {
			return // an unsubscribe reply, or one from a closed connection
		}
		if m.Error != nil {
			s.mu.Lock()
			delete(s.subs, local)
			s.mu.Unlock()
			s.emit(StreamEvent{Kind: "sub_error", Sub: local, Err: &RPCError{Method: "transactionSubscribe", Code: m.Error.Code, Message: RedactText(m.Error.Message)}})
			return
		}
		var server int64
		if err := json.Unmarshal(m.Result, &server); err != nil {
			s.emit(StreamEvent{Kind: "sub_error", Sub: local, Err: fmt.Errorf("transactionSubscribe: reply %s", RedactText(trim(m.Result)))})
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

// StreamStats are a stream's counters.
type StreamStats struct {
	Connected     bool
	Dials         int64
	Bytes         int64 // payload bytes received, all time
	Notifications int64
	LastSlot      uint64
	Subscriptions int
}

// Stats returns the counters.
func (s *HeliusStream) Stats() StreamStats {
	s.mu.Lock()
	n := len(s.subs)
	s.mu.Unlock()
	return StreamStats{Connected: s.connected.Load(), Dials: s.dials.Load(), Bytes: s.bytes.Load(),
		Notifications: s.notes.Load(), LastSlot: s.lastSlot.Load(), Subscriptions: n}
}
