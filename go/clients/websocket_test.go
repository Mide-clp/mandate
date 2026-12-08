package clients

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// wsPeer is the server side of one test connection.
// It writes frames without a mask and reads the masked frames of the client.
type wsPeer struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex
}

func (p *wsPeer) frame(fin bool, op byte, payload []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	b0 := op
	if fin {
		b0 |= 0x80
	}
	hdr := []byte{b0}
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	_, err := p.conn.Write(append(hdr, payload...))
	return err
}

func (p *wsPeer) send(s string) error { return p.frame(true, wsText, []byte(s)) }

// read returns the next client frame without its mask.
// It fails the test if the client did not mask the frame.
func (p *wsPeer) read() (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(p.br, h[:]); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 == 0 {
		return 0, nil, errors.New("client frame not masked")
	}
	n := uint64(h[1] & 0x7F)
	if n == 126 {
		var e [2]byte
		io.ReadFull(p.br, e[:])
		n = uint64(binary.BigEndian.Uint16(e[:]))
	} else if n == 127 {
		var e [8]byte
		io.ReadFull(p.br, e[:])
		n = binary.BigEndian.Uint64(e[:])
	}
	var mask [4]byte
	io.ReadFull(p.br, mask[:])
	b := make([]byte, n)
	if _, err := io.ReadFull(p.br, b); err != nil {
		return 0, nil, err
	}
	for i := range b {
		b[i] ^= mask[i%4]
	}
	return h[0] & 0x0F, b, nil
}

// readText skips control frames and returns the next text message.
func (p *wsPeer) readText() (string, error) {
	for {
		op, b, err := p.read()
		if err != nil {
			return "", err
		}
		switch op {
		case wsText:
			return string(b), nil
		case wsClose:
			return "", io.EOF
		}
	}
}

// wsServer runs handle on each websocket connection; ws() is its ws:// URL.
type wsServer struct {
	*httptest.Server
	conns atomic.Int32
	open  atomic.Int32
	max   atomic.Int32
	mu    sync.Mutex
	dials []time.Time
	paths []string
}

func newWSServer(t *testing.T, handle func(p *wsPeer)) *wsServer {
	t.Helper()
	s := &wsServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.Header.Get("Sec-WebSocket-Version") != "13" {
			http.Error(w, "not a websocket", 400)
			return
		}
		s.mu.Lock()
		s.dials = append(s.dials, time.Now())
		s.paths = append(s.paths, r.URL.RequestURI())
		s.mu.Unlock()
		s.conns.Add(1)
		n := s.open.Add(1)
		defer s.open.Add(-1)
		for {
			m := s.max.Load()
			if n <= m || s.max.CompareAndSwap(m, n) {
				break
			}
		}
		sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + wsGUID))
		hj, _ := w.(http.Hijacker)
		conn, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		brw.Flush()
		handle(&wsPeer{conn: conn, br: brw.Reader})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *wsServer) ws() string { return "ws" + strings.TrimPrefix(s.URL, "http") }

func (s *wsServer) dialTimes() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.dials...)
}

func TestWebsocketFramesPingAndFragments(t *testing.T) {
	gotPong := make(chan []byte, 1)
	srv := newWSServer(t, func(p *wsPeer) {
		p.frame(true, wsPing, []byte("hi"))
		op, b, err := p.read()
		if err == nil && op == wsPong {
			gotPong <- b
		}
		// One message in three fragments, a 70,000-byte message (64-bit length), then a close.
		p.frame(false, wsText, []byte(`{"a":`))
		p.frame(false, wsCont, []byte(`1`))
		p.frame(true, wsCont, []byte(`}`))
		p.send(strings.Repeat("x", 70000))
		p.frame(true, wsClose, []byte{0x03, 0xE8})
		p.read()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := wsDial(ctx, srv.ws()+"/path?q=1", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, msg, _, err := c.Read()
	if err != nil || string(msg) != `{"a":1}` {
		t.Fatalf("fragmented message %q %v", msg, err)
	}
	if b := <-gotPong; string(b) != "hi" {
		t.Fatalf("pong payload %q", b)
	}
	_, msg, wire, err := c.Read()
	if err != nil || len(msg) != 70000 || wire != 70000+10 {
		t.Fatalf("long message %d wire %d %v", len(msg), wire, err)
	}
	if _, _, _, err := c.Read(); !errors.Is(err, ErrWSClosed) {
		t.Fatalf("want ErrWSClosed, got %v", err)
	}
}

func TestWebsocketDialErrorsNameOnlyTheHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", 401)
	}))
	defer srv.Close()
	u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/?api-key=sekret-key-123"
	_, err := wsDial(context.Background(), u, nil, nil, nil)
	if err == nil || strings.Contains(err.Error(), "sekret") {
		t.Fatalf("error must not carry the key: %v", err)
	}
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 401 {
		t.Fatalf("want a 401 StatusError, got %v", err)
	}
	_, err = wsDial(context.Background(), "ws://127.0.0.1:1/?api-key=sekret-key-123", nil, nil, nil)
	if err == nil || strings.Contains(err.Error(), "sekret") {
		t.Fatalf("dial error must not carry the key: %v", err)
	}
}

func testVendors(t *testing.T, meter Meter, bases map[string]string) *Vendors {
	t.Helper()
	v, err := NewVendors(VendorKeys{Jupiter: "jup-key", Helius: "hel-key-123", SolanaTracker: "st-key"},
		VendorOptions{App: AppMeme, Meter: meter, Bases: bases, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

type usageLog struct {
	mu sync.Mutex
	us []Usage
}

func (l *usageLog) Record(_ context.Context, u Usage) {
	l.mu.Lock()
	l.us = append(l.us, u)
	l.mu.Unlock()
}
func (l *usageLog) all() []Usage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Usage(nil), l.us...)
}

func TestHeliusStreamSubscribesNotifiesAndResubscribesAfterADrop(t *testing.T) {
	var subscribes atomic.Int32
	var unsubs atomic.Int32
	var pings atomic.Int32
	var gotParams atomic.Value
	srv := newWSServer(t, func(p *wsPeer) {
		conn := subscribes.Load()
		for {
			op, b, err := p.read()
			if err != nil {
				return
			}
			if op == wsPing {
				pings.Add(1)
				p.frame(true, wsPong, b)
				continue
			}
			if op != wsText {
				continue
			}
			var req struct {
				ID     int64             `json:"id"`
				Method string            `json:"method"`
				Params []json.RawMessage `json:"params"`
			}
			json.Unmarshal(b, &req)
			switch req.Method {
			case "transactionSubscribe":
				n := subscribes.Add(1)
				gotParams.Store(string(b))
				srvID := 100 + n
				p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":` + itoa(int64(srvID)) + `}`)
				p.send(`{"jsonrpc":"2.0","method":"transactionNotification","params":{"subscription":` + itoa(int64(srvID)) +
					`,"result":{"signature":"Sig` + itoa(int64(n)) + `","slot":` + itoa(int64(500+n)) + `,"transaction":{"transaction":["AAAA","base64"],"meta":{}}}}}`)
				if conn == 0 {
					// The first connection drops after one notification.
					time.Sleep(50 * time.Millisecond)
					return
				}
			case "transactionUnsubscribe":
				unsubs.Add(1)
				p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"result":true}`)
			}
		}
	})
	log := &usageLog{}
	v := testVendors(t, log, nil)
	var mu sync.Mutex
	var txs []TxNotification
	var events []StreamEvent
	s := v.HeliusStream(HeliusStreamConfig{URL: srv.ws() + "/?api-key=hel-key-123", PingEvery: 30 * time.Millisecond,
		MinBackoff: 10 * time.Millisecond, MaxBackoff: 20 * time.Millisecond, MeterEvery: time.Hour,
		OnTx:    func(n TxNotification) { mu.Lock(); txs = append(txs, n); mu.Unlock() },
		OnEvent: func(e StreamEvent) { mu.Lock(); events = append(events, e); mu.Unlock() }})
	id, err := s.Subscribe(DeskTxFilter([]string{"CurveA", "PoolB"}), DeskTxOptions())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(txs)
		mu.Unlock()
		if n >= 2 && pings.Load() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.Unsubscribe(id); err != nil {
		t.Fatal(err)
	}
	for time.Now().Before(deadline) && unsubs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(txs) < 2 || txs[0].Sub != id || txs[1].Sub != id || txs[0].Signature != "Sig1" || txs[1].Slot != 502 {
		t.Fatalf("notifications %+v", txs)
	}
	if subscribes.Load() < 2 || srv.conns.Load() < 2 {
		t.Fatalf("no resubscribe after the drop: subscribes %d conns %d", subscribes.Load(), srv.conns.Load())
	}
	if srv.max.Load() != 1 {
		t.Fatalf("more than one connection at once: %d", srv.max.Load())
	}
	if unsubs.Load() != 1 {
		t.Fatalf("unsubscribe not sent: %d", unsubs.Load())
	}
	if pings.Load() == 0 {
		t.Fatal("no ping sent")
	}
	var params []any
	var req struct {
		Params []any `json:"params"`
	}
	json.Unmarshal([]byte(gotParams.Load().(string)), &req)
	params = req.Params
	f, _ := json.Marshal(params[0])
	o, _ := json.Marshal(params[1])
	if string(f) != `{"accountInclude":["CurveA","PoolB"],"failed":false,"vote":false}` {
		t.Fatalf("filter %s", f)
	}
	if string(o) != `{"commitment":"confirmed","encoding":"base64","maxSupportedTransactionVersion":1,"showRewards":false,"transactionDetails":"full"}` {
		t.Fatalf("options %s", o)
	}
	var disc *StreamEvent
	for i := range events {
		if events[i].Kind == "disconnected" && events[i].Attempt > 0 {
			disc = &events[i]
			break
		}
	}
	if disc == nil || disc.LastSlot != 501 {
		t.Fatalf("the drop must report the last slot seen: %+v", events)
	}
	st := s.Stats()
	if st.Connected || st.Bytes == 0 || st.Notifications < 2 {
		t.Fatalf("stats %+v", st)
	}
	// Run meters the bytes when it stops: one row, units = bytes, credits = bytes x 20 / 1e6.
	var streamRow *Usage
	connects := 0
	for _, u := range log.all() {
		if u.Endpoint == "transactionSubscribe" {
			u := u
			streamRow = &u
		}
		if u.Endpoint == "ws/connect" {
			connects++
		}
	}
	if streamRow == nil || int64(streamRow.Units) != st.Bytes || streamRow.Credits != float64(st.Bytes)*20/1e6 || streamRow.Vendor != VendorHelius {
		t.Fatalf("stream meter row %+v, bytes %d", streamRow, st.Bytes)
	}
	if connects < 2 {
		t.Fatalf("each dial is metered (1 credit): %d", connects)
	}
	if q := v.Quota(VendorHelius).Usage(); q.DayCredits < float64(connects) {
		t.Fatalf("quota %+v", q)
	}
}

func TestHeliusStreamDropsARefusedSubscription(t *testing.T) {
	srv := newWSServer(t, func(p *wsPeer) {
		for {
			msg, err := p.readText()
			if err != nil {
				return
			}
			var req struct {
				ID int64 `json:"id"`
			}
			json.Unmarshal([]byte(msg), &req)
			p.send(`{"jsonrpc":"2.0","id":` + itoa(req.ID) + `,"error":{"code":-32600,"message":"transactionSubscribe is not available on the free plan"}}`)
		}
	})
	v := testVendors(t, nil, nil)
	got := make(chan StreamEvent, 4)
	s := v.HeliusStream(HeliusStreamConfig{URL: srv.ws(), OnEvent: func(e StreamEvent) {
		if e.Kind == "sub_error" {
			got <- e
		}
	}})
	id, _ := s.Subscribe(DeskTxFilter([]string{"A"}), DeskTxOptions())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go s.Run(ctx)
	select {
	case e := <-got:
		var re *RPCError
		if e.Sub != id || !errors.As(e.Err, &re) || re.Code != -32600 {
			t.Fatalf("event %+v", e)
		}
	case <-ctx.Done():
		t.Fatal("no sub_error event")
	}
	if s.Stats().Subscriptions != 0 {
		t.Fatal("a refused subscription must be dropped, not re-sent forever")
	}
}

func TestHeliusStreamRefusesAnOversizedFilter(t *testing.T) {
	v := testVendors(t, nil, nil)
	s := v.HeliusStream(HeliusStreamConfig{URL: "ws://127.0.0.1:1"})
	if _, err := s.Subscribe(TxFilter{AccountInclude: make([]string, HeliusMaxFilterAddresses+1)}, DeskTxOptions()); err == nil {
		t.Fatal("a filter over 50,000 addresses must be refused")
	}
}

func TestPumpPortalOneDirectConnectionWithGrowingBackoff(t *testing.T) {
	// The client must not use a proxy from the environment. These values point to no server.
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1")
	var subs sync.Map
	srv := newWSServer(t, func(p *wsPeer) {
		for i := 0; i < 2; i++ {
			msg, err := p.readText()
			if err != nil {
				return
			}
			subs.Store(msg, true)
		}
		p.send(`{"message":"Successfully subscribed to token creation events."}`)
		p.send(`{"signature":"S1","traderPublicKey":"W1","txType":"create","mint":"M1pump","solInPool":1.5,"tokensInPool":9.9e8,` +
			`"initialBuy":3e7,"solAmount":1,"newTokenBalance":3e7,"marketCapSol":30,"name":"N","symbol":"S","uri":"https://example.com/m.json","pool":"pump"}`)
		p.send(`{"signature":"S2","mint":"M2pump","txType":"migrate","pool":"pump-amm"}`)
		// Then close the connection, so the client must connect again.
	})
	var mu sync.Mutex
	var evs []PPEvent
	v := testVendors(t, nil, nil)
	p := v.PumpPortal(PumpPortalConfig{URL: srv.ws() + "/api/data", MinBackoff: 40 * time.Millisecond, MaxBackoff: time.Second,
		OnEvent: func(e PPEvent) { mu.Lock(); evs = append(evs, e); mu.Unlock() }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	// A second Run in the same process opens nothing.
	time.Sleep(20 * time.Millisecond)
	other := v.PumpPortal(PumpPortalConfig{URL: srv.ws()})
	if err := other.Run(ctx); !errors.Is(err, ErrPumpPortalBusy) {
		t.Fatalf("second Run: want ErrPumpPortalBusy, got %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(srv.dialTimes()) < 4 {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	dials := srv.dialTimes()
	if len(dials) < 4 {
		t.Fatalf("expected reconnects through the proxy-free dialer, got %d dials", len(dials))
	}
	if srv.max.Load() != 1 || p.Stats().MaxOpen != 1 {
		t.Fatalf("more than one connection at once: server %d client %d", srv.max.Load(), p.Stats().MaxOpen)
	}
	g1, g2, g3 := dials[1].Sub(dials[0]), dials[2].Sub(dials[1]), dials[3].Sub(dials[2])
	if !(g2 > g1 && g3 > g2) || g1 < 40*time.Millisecond {
		t.Fatalf("backoff must grow: %v %v %v", g1, g2, g3)
	}
	if _, ok := subs.Load(`{"method":"subscribeNewToken"}`); !ok {
		t.Fatal("subscribeNewToken not sent")
	}
	if _, ok := subs.Load(`{"method":"subscribeMigration"}`); !ok {
		t.Fatal("subscribeMigration not sent")
	}
	if p.Stats().Open != 0 {
		t.Fatalf("no connection may stay open after Run: %+v", p.Stats())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(evs) < 2 || evs[0].Kind != "new_token" || !evs[0].IsPumpFun() || evs[0].SolInPool == nil || *evs[0].SolInPool != 1.5 ||
		evs[1].Kind != "migration" || len(evs[0].Raw) == 0 {
		t.Fatalf("events %+v", evs)
	}
	// The slot is free again.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel2()
	if err := other.Run(ctx2); errors.Is(err, ErrPumpPortalBusy) {
		t.Fatal("the slot must be released when Run returns")
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
