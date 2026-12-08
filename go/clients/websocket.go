package clients

// A small RFC 6455 websocket client for the two streams: Helius transactionSubscribe and PumpPortal.
// It asks for no extensions.
// Thus all frames arrive without compression, and the byte count is the billed count.
//
// It dials directly: net.Dialer, then TLS for wss.
// It never reads HTTP_PROXY, HTTPS_PROXY or ALL_PROXY, and never uses an http.Transport.
// PumpPortal's terms require this: one connection from the host's own address, with no proxy.
// The code is here, not in a module, so the dependency lists of the apps do not change.

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	wsText   = 0x1
	wsBinary = 0x2
	wsClose  = 0x8
	wsPing   = 0x9
	wsPong   = 0xA
	wsCont   = 0x0
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// ErrWSClosed tells that the peer closed the connection. Read returns it.
var ErrWSClosed = errors.New("websocket closed")

// wsDialer opens the TCP connection. The default is a direct net.Dialer.
type wsDialer func(ctx context.Context, network, addr string) (net.Conn, error)

func directDial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	return d.DialContext(ctx, network, addr)
}

// wsConn is one client connection.
// Reads occur on one goroutine.
// Writes can come from many goroutines, and the connection sends them one at a time.
type wsConn struct {
	conn      net.Conn
	br        *bufio.Reader
	wmu       sync.Mutex
	readLimit int
	onPong    func()
}

// wsDial connects to rawURL (ws or wss).
// Errors name only the host, so a key in the query never goes into a log.
func wsDial(ctx context.Context, rawURL string, header http.Header, dial wsDialer, tlsConf *tls.Config) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("websocket: bad url %s", HostOnly(rawURL))
	}
	host := HostOnly(rawURL)
	secure := false
	switch u.Scheme {
	case "wss":
		secure = true
	case "ws":
	default:
		return nil, fmt.Errorf("websocket: scheme %q in %s", u.Scheme, host)
	}
	addr := u.Host
	if u.Port() == "" {
		if secure {
			addr = net.JoinHostPort(u.Hostname(), "443")
		} else {
			addr = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	if dial == nil {
		dial = directDial
	}
	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, &hostError{msg: fmt.Sprintf("websocket dial %s: %s", host, RedactText(err.Error())), cause: err}
	}
	if secure {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if tlsConf != nil {
			cfg = tlsConf.Clone()
		}
		if cfg.ServerName == "" {
			cfg.ServerName = u.Hostname()
		}
		cfg.NextProtos = []string{"http/1.1"}
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, &hostError{msg: fmt.Sprintf("websocket tls %s: %s", host, RedactText(err.Error())), cause: err}
		}
		conn = tc
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(20 * time.Second))
	}
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes)
	path := u.RequestURI()
	var b strings.Builder
	fmt.Fprintf(&b, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n", path, u.Host)
	fmt.Fprintf(&b, "Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\nUser-Agent: %s\r\n", key, UserAgent)
	for k, vs := range header {
		for _, v := range vs {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	if _, err := io.WriteString(conn, b.String()); err != nil {
		conn.Close()
		return nil, &hostError{msg: fmt.Sprintf("websocket handshake %s: %s", host, RedactText(err.Error())), cause: err}
	}
	br := bufio.NewReaderSize(conn, 64<<10)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		conn.Close()
		return nil, &hostError{msg: fmt.Sprintf("websocket handshake %s: %s", host, RedactText(err.Error())), cause: err}
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		conn.Close()
		return nil, &StatusError{Vendor: host, Endpoint: "websocket", Status: resp.StatusCode, Body: RedactText(strings.TrimSpace(string(body)))}
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") ||
		resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		conn.Close()
		return nil, fmt.Errorf("websocket handshake %s: bad upgrade reply", host)
	}
	if ext := resp.Header.Get("Sec-WebSocket-Extensions"); ext != "" {
		conn.Close()
		return nil, fmt.Errorf("websocket handshake %s: unasked extension %q", host, ext)
	}
	conn.SetDeadline(time.Time{})
	return &wsConn{conn: conn, br: br, readLimit: 16 << 20}, nil
}

// write sends one frame with a mask. A client must mask its frames.
func (c *wsConn) write(op byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	hdr := make([]byte, 0, 14)
	hdr = append(hdr, 0x80|op)
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	hdr = append(hdr, mask[:]...)
	buf := make([]byte, len(hdr)+n)
	copy(buf, hdr)
	for i := 0; i < n; i++ {
		buf[len(hdr)+i] = payload[i] ^ mask[i%4]
	}
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(buf)
	return err
}

// WriteText sends one text message.
func (c *wsConn) WriteText(b []byte) error { return c.write(wsText, b) }

// Ping sends a ping control frame.
func (c *wsConn) Ping() error { return c.write(wsPing, nil) }

// SetReadDeadline sets the time limit of the next Read.
func (c *wsConn) SetReadDeadline(t time.Time) error { return c.conn.SetReadDeadline(t) }

// Read returns the next data message (text or binary).
// It answers pings and records pongs while it reads.
// wire is the size of the message on the wire, with the frame headers.
func (c *wsConn) Read() (op byte, msg []byte, wire int, err error) {
	var buf []byte
	var msgOp byte
	for {
		fin, fop, payload, n, err := c.readFrame()
		wire += n
		if err != nil {
			return 0, nil, wire, err
		}
		switch fop {
		case wsPing:
			if err := c.write(wsPong, payload); err != nil {
				return 0, nil, wire, err
			}
			continue
		case wsPong:
			if c.onPong != nil {
				c.onPong()
			}
			continue
		case wsClose:
			c.write(wsClose, payload)
			code := 0
			if len(payload) >= 2 {
				code = int(binary.BigEndian.Uint16(payload))
			}
			return 0, nil, wire, fmt.Errorf("%w (code %d)", ErrWSClosed, code)
		case wsText, wsBinary:
			if msgOp != 0 {
				return 0, nil, wire, errors.New("websocket: new message inside a fragmented one")
			}
			msgOp = fop
		case wsCont:
			if msgOp == 0 {
				return 0, nil, wire, errors.New("websocket: continuation without a message")
			}
		default:
			return 0, nil, wire, fmt.Errorf("websocket: unknown opcode %d", fop)
		}
		if len(buf)+len(payload) > c.readLimit {
			return 0, nil, wire, fmt.Errorf("websocket: message over %d bytes", c.readLimit)
		}
		buf = append(buf, payload...)
		if fin {
			return msgOp, buf, wire, nil
		}
	}
}

func (c *wsConn) readFrame() (fin bool, op byte, payload []byte, wire int, err error) {
	var h [2]byte
	if _, err = io.ReadFull(c.br, h[:]); err != nil {
		return
	}
	wire = 2
	fin = h[0]&0x80 != 0
	if h[0]&0x70 != 0 {
		err = errors.New("websocket: reserved bits set")
		return
	}
	op = h[0] & 0x0F
	masked := h[1]&0x80 != 0
	n := uint64(h[1] & 0x7F)
	switch n {
	case 126:
		var e [2]byte
		if _, err = io.ReadFull(c.br, e[:]); err != nil {
			return
		}
		wire += 2
		n = uint64(binary.BigEndian.Uint16(e[:]))
	case 127:
		var e [8]byte
		if _, err = io.ReadFull(c.br, e[:]); err != nil {
			return
		}
		wire += 8
		n = binary.BigEndian.Uint64(e[:])
	}
	if op >= 0x8 && (n > 125 || !fin) {
		err = errors.New("websocket: bad control frame")
		return
	}
	if n > uint64(c.readLimit) {
		err = fmt.Errorf("websocket: frame over %d bytes", c.readLimit)
		return
	}
	var mask [4]byte
	if masked {
		// A server must not mask. Accept a mask anyway, because it costs nothing.
		if _, err = io.ReadFull(c.br, mask[:]); err != nil {
			return
		}
		wire += 4
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(c.br, payload); err != nil {
		return
	}
	wire += int(n)
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return
}

// Close sends a normal close frame and closes the connection.
func (c *wsConn) Close() error {
	c.write(wsClose, []byte{0x03, 0xE8})
	return c.conn.Close()
}

// wsLoop keeps one connection open at a time.
// It dials, runs until the connection ends, waits a growing backoff, and dials again.
// It stops when ctx ends.
type wsLoop struct {
	URL         string
	Header      http.Header
	Dial        wsDialer
	TLS         *tls.Config
	PingEvery   time.Duration // interval between ping frames (0: no pings)
	IdleTimeout time.Duration // a period with no frame ends the connection
	MinBackoff  time.Duration
	MaxBackoff  time.Duration
	StableAfter time.Duration // a connection that stays up this long resets the backoff
	NoSleep     bool          // tests
	// OnDial runs before each dial attempt, for meters and counters.
	OnDial func()
	// OnOpen runs on a new connection before reads start, for example to subscribe.
	OnOpen func(c *wsConn) error
	// OnMessage gets each data message and its payload size.
	OnMessage func(msg []byte)
	// OnDown runs when a connection ends or a dial fails.
	// It gets the wait before the next attempt.
	OnDown func(err error, attempt int, wait time.Duration)
}

func (l *wsLoop) run(ctx context.Context) error {
	attempt := 0
	for {
		if l.OnDial != nil {
			l.OnDial()
		}
		started := time.Now()
		err := l.session(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if l.StableAfter > 0 && time.Since(started) >= l.StableAfter {
			attempt = 0
		}
		wait := l.MinBackoff << attempt
		if wait <= 0 || wait > l.MaxBackoff {
			wait = l.MaxBackoff
		}
		attempt++
		if l.OnDown != nil {
			l.OnDown(err, attempt, wait)
		}
		if l.NoSleep {
			wait = time.Millisecond
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

func (l *wsLoop) session(ctx context.Context) error {
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	c, err := wsDial(dctx, l.URL, l.Header, l.Dial, l.TLS)
	cancel()
	if err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			c.Close()
		case <-done:
		}
	}()
	defer c.Close()
	if l.OnOpen != nil {
		if err := l.OnOpen(c); err != nil {
			return err
		}
	}
	if l.PingEvery > 0 {
		go func() {
			t := time.NewTicker(l.PingEvery)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					if err := c.Ping(); err != nil {
						c.conn.Close()
						return
					}
				}
			}
		}()
	}
	for {
		if l.IdleTimeout > 0 {
			c.SetReadDeadline(time.Now().Add(l.IdleTimeout))
		}
		_, msg, _, err := c.Read()
		if err != nil {
			return err
		}
		if l.OnMessage != nil {
			l.OnMessage(msg)
		}
	}
}
