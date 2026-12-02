package clients

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ReplayHeader is set to "1" on every response a ReplayTransport writes,
// found or not, so a caller can tell a fixture from a live reply.
const ReplayHeader = "X-Longtail-Replay"

// ReplayNameHeader carries the fixture file name a replayed request mapped
// to (on hits and misses alike), so a missing fixture names the file to record.
const ReplayNameHeader = "X-Longtail-Replay-Name"

// ErrNoFixture is returned (wrapped, with the file name) when a replayed
// request has no fixture file.
var ErrNoFixture = errors.New("replay: no fixture")

// ReplayTransport is an http.RoundTripper that answers every request from a
// fixtures directory instead of the network. A request is mapped to a file
// with ReplayName; a file that exists is returned as a 200 with its body, a
// file that is absent as a 404 whose body is a small JSON error. Both carry
// ReplayHeader: 1 and ReplayNameHeader. Client.Do turns the 404 into an
// error wrapping ErrNoFixture.
//
// Fixtures are for development and tests: record them from a test or
// synthetic account, never from production data, and keep vendor bodies out
// of the repository unless they are synthetic.
type ReplayTransport struct {
	Dir string
}

// replayMaxName bounds a fixture name; longer names keep a readable prefix
// and end in a hash of the full name.
const replayMaxName = 180

// ReplayName is the fixture file name for req, without the directory.
//
// The scheme, so apps can record fixtures under the same names:
//
//  1. Start from the host (lower case, port kept) and the URL path.
//  2. Append the query with credential parameters removed (IsCredentialParam:
//     api-key, key, token and the like) and the rest sorted by name, then by
//     value, as url.Values.Encode writes it.
//  3. Prefix the method and an underscore for anything but GET
//     ("POST_...").
//  4. Replace every run of characters outside [A-Za-z0-9.-] with a single
//     underscore, and trim underscores at both ends.
//  5. If the result is longer than 180 bytes, keep the first 163 and add
//     "-" and the first 16 hex digits of the SHA-256 of the full name.
//  6. Append ".json".
//
// For example GET https://pro-api.coingecko.com/api/v3/coins/markets?vs_currency=usd&ids=a,b
// maps to "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json".
// Request bodies are not part of the name.
func ReplayName(req *http.Request) string {
	u := req.URL
	var b strings.Builder
	if req.Method != "" && req.Method != http.MethodGet {
		b.WriteString(strings.ToUpper(req.Method))
		b.WriteByte('_')
	}
	host := u.Host
	if host == "" {
		host = req.Host
	}
	b.WriteString(strings.ToLower(host))
	b.WriteString(u.EscapedPath())
	if q := replayQuery(u.RawQuery); q != "" {
		b.WriteByte('_')
		b.WriteString(q)
	}
	name := sanitizeReplay(b.String())
	if len(name) > replayMaxName {
		sum := sha256.Sum256([]byte(name))
		name = name[:replayMaxName-17] + "-" + hex.EncodeToString(sum[:])[:16]
	}
	if name == "" {
		name = "root"
	}
	return name + ".json"
}

// replayQuery is the query without credentials, sorted by name then value.
func replayQuery(raw string) string {
	if raw == "" {
		return ""
	}
	vals, _ := url.ParseQuery(raw)
	for k := range vals {
		if IsCredentialParam(k) {
			delete(vals, k)
			continue
		}
		sort.Strings(vals[k])
	}
	return vals.Encode()
}

func sanitizeReplay(s string) string {
	var b strings.Builder
	under := false
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-'
		if ok {
			b.WriteRune(r)
			under = false
			continue
		}
		if !under {
			b.WriteByte('_')
			under = true
		}
	}
	return strings.Trim(b.String(), "_")
}

// RoundTrip answers req from Dir. It never touches the network.
func (t *ReplayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		req.Body.Close()
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	name := ReplayName(req)
	h := http.Header{}
	h.Set(ReplayHeader, "1")
	h.Set(ReplayNameHeader, name)
	h.Set("Content-Type", "application/json")
	body, err := os.ReadFile(filepath.Join(t.Dir, name))
	status := http.StatusOK
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("replay %s: %w", name, err)
		}
		status = http.StatusNotFound
		body = []byte(fmt.Sprintf(`{"error":"no fixture","fixture":%q}`, name))
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}, nil
}

// newReplayClient is a Client that answers from dir: no host limiter (no
// vendor is called), no snapshot directory (a fixture is not evidence), its
// own memo, and the User-Agent override of base when given.
func newReplayClient(base *Client, dir string) *Client {
	c := New("")
	c.http = &http.Client{Transport: &ReplayTransport{Dir: dir}, Timeout: 15 * time.Second}
	c.noLimit = true
	if base != nil {
		c.UserAgent = base.UserAgent
	}
	return c
}
