package clients

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	// HashBody makes non-GET requests (POST, PUT, ...) with a body answer
	// from ReplayNameBody instead of ReplayName, so JSON-RPC calls that
	// share one URL map to one fixture per method and params. Off by
	// default, which keeps every existing fixture name.
	HashBody bool
}

// replayMaxName bounds a fixture name; longer names keep a readable prefix
// and end in a hash of the full name.
const replayMaxName = 180

// ReplayName is the fixture file name for req, without the directory.
//
// The scheme, so apps can record fixtures under the same names:
//
//  1. Start from the host (lower case, port kept) and the URL path.
//  2. Append the query with credential parameters removed, except token=base
//     and token=quote, which are not secrets (IsCredentialParam:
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
// Request bodies are not part of the name; see ReplayNameBody and
// ReplayTransport.HashBody for that.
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

// ReplayNameBody is ReplayName with a short hash of body added, for non-GET
// requests (the opt-in ReplayTransport.HashBody). For GET and HEAD requests,
// and for an empty body, it is exactly ReplayName(req).
//
// The hash, so apps can record fixtures under the same names:
//
//  1. If body is valid JSON it is canonicalised first: decoded with numbers
//     kept as written (json.Decoder.UseNumber) and encoded again with
//     encoding/json, which sorts object keys and drops insignificant
//     whitespace. {"id":1, "method":"m"} and {"method":"m","id":1} hash
//     alike. Any other body is hashed as its raw bytes.
//  2. Take the first 12 hex digits of the SHA-256 of those bytes.
//  3. Insert "_body-" and the digits before ".json".
//
// For example a JSON-RPC POST to https://rpc.example.test/ maps to
// "POST_rpc.example.test_body-<12 hex>.json", one name per method and params.
// The hash does not depend on time, map order or the process, so a fixture
// recorded once replays forever. Note a JSON-RPC "id" is part of the body:
// callers that number requests should send a fixed id when replaying.
func ReplayNameBody(req *http.Request, body []byte) string {
	name := ReplayName(req)
	if req.Method == "" || req.Method == http.MethodGet || req.Method == http.MethodHead || len(body) == 0 {
		return name
	}
	sum := sha256.Sum256(canonicalBody(body))
	return strings.TrimSuffix(name, ".json") + "_body-" + hex.EncodeToString(sum[:])[:12] + ".json"
}

// canonicalBody is body re-encoded with sorted keys when it is one JSON
// value, else body unchanged.
func canonicalBody(body []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return body
	}
	if _, err := dec.Token(); err != io.EOF {
		return body // trailing data: not a single JSON value
	}
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}

// replayQuery is the query without credentials, sorted by name then value.
func replayQuery(raw string) string {
	if raw == "" {
		return ""
	}
	vals, _ := url.ParseQuery(raw)
	for k := range vals {
		if IsCredentialParam(k) && !replayKeepsParam(k, vals[k]) {
			delete(vals, k)
			continue
		}
		sort.Strings(vals[k])
	}
	return vals.Encode()
}

// replayKeepsParam keeps a parameter whose name is on the credential list
// but whose value cannot be a secret: CoinGecko's onchain OHLCV and trades
// take token=base or token=quote, and without it the two calls would share
// one fixture. Any other value stays out of the name.
func replayKeepsParam(name string, values []string) bool {
	if !strings.EqualFold(name, "token") || len(values) != 1 {
		return false
	}
	v := strings.ToLower(values[0])
	return v == "base" || v == "quote"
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
	var reqBody []byte
	if req.Body != nil {
		if t.HashBody {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				req.Body.Close()
				return nil, fmt.Errorf("replay: read request body: %w", err)
			}
			reqBody = b
		}
		req.Body.Close()
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	name := ReplayName(req)
	if t.HashBody {
		name = ReplayNameBody(req, reqBody)
	}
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

// NewReplayClient is a Client that answers every request from dir with a
// ReplayTransport (names from ReplayName): no host limiter (no vendor is
// called), no snapshot directory (a fixture is not evidence), its own memo,
// and the User-Agent override of base when given (base may be nil).
func NewReplayClient(base *Client, dir string) *Client {
	return NewReplayClientWith(base, &ReplayTransport{Dir: dir})
}

// NewReplayClientWith is NewReplayClient with a ReplayTransport the caller
// configured, for example with HashBody set for JSON-RPC fixtures.
func NewReplayClientWith(base *Client, rt *ReplayTransport) *Client {
	c := New("")
	c.http = &http.Client{Transport: rt, Timeout: 15 * time.Second}
	c.noLimit = true
	if base != nil {
		c.UserAgent = base.UserAgent
	}
	return c
}
