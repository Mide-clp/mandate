// Package clienttest answers the platform clients' HTTP calls from files a
// test writes in its own temporary folder, so a test can drive a client
// without the network. It is for tests only: nothing an app runs imports it.
package clienttest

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

	"github.com/mide-clp/longtail-platform/go/clients"
)

// Header is set to "1" on every response a Files writes, found or not.
const Header = "X-Longtail-Test-File"

// NameHeader carries the file name a request mapped to (on hits and misses
// alike), so a test that fails names the file it needs.
const NameHeader = "X-Longtail-Test-File-Name"

// Files is an http.RoundTripper for tests: it answers every request from
// files in Dir that the test wrote itself, and never touches the network. A
// request is mapped to a file with Name; a file that exists is a 200 with its
// body, an absent one a 404 whose small JSON body names the file. No app
// imports this package: the running apps only ever call the services live.
type Files struct {
	Dir string
	// HashBody makes non-GET requests (POST, PUT, ...) with a body answer
	// from NameBody instead of Name, so JSON-RPC calls that
	// share one URL map to one file per method and params. Off by
	// default, which keeps every existing file name.
	HashBody bool
}

// maxName bounds a file name; longer names keep a readable prefix
// and end in a hash of the full name.
const maxName = 180

// Name is the file file name for req, without the directory.
//
// The scheme:
//
//  1. Start from the host (lower case, port kept) and the URL path.
//  2. Append the query with credential parameters removed, except token=base
//     and token=quote, which are not secrets (clients.IsCredentialParam:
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
// Request bodies are not part of the name; see NameBody and
// Files.HashBody for that.
func Name(req *http.Request) string {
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
	if q := query(u.RawQuery); q != "" {
		b.WriteByte('_')
		b.WriteString(q)
	}
	name := sanitize(b.String())
	if len(name) > maxName {
		sum := sha256.Sum256([]byte(name))
		name = name[:maxName-17] + "-" + hex.EncodeToString(sum[:])[:16]
	}
	if name == "" {
		name = "root"
	}
	return name + ".json"
}

// NameBody is Name with a short hash of body added, for non-GET
// requests (the opt-in Files.HashBody). For GET and HEAD requests,
// and for an empty body, it is exactly Name(req).
//
// The hash:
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
// The hash does not depend on time, map order or the process. A JSON-RPC
// "id" is part of the body, so a test should send a fixed id.
func NameBody(req *http.Request, body []byte) string {
	name := Name(req)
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

// query is the query without credentials, sorted by name then value.
func query(raw string) string {
	if raw == "" {
		return ""
	}
	vals, _ := url.ParseQuery(raw)
	for k := range vals {
		if clients.IsCredentialParam(k) && !keepsParam(k, vals[k]) {
			delete(vals, k)
			continue
		}
		sort.Strings(vals[k])
	}
	return vals.Encode()
}

// keepsParam keeps a parameter whose name is on the credential list
// but whose value cannot be a secret: CoinGecko's onchain OHLCV and trades
// take token=base or token=quote, and without it the two calls would share
// one file. Any other value stays out of the name.
func keepsParam(name string, values []string) bool {
	if !strings.EqualFold(name, "token") || len(values) != 1 {
		return false
	}
	v := strings.ToLower(values[0])
	return v == "base" || v == "quote"
}

func sanitize(s string) string {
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
func (t *Files) RoundTrip(req *http.Request) (*http.Response, error) {
	var reqBody []byte
	if req.Body != nil {
		if t.HashBody {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				req.Body.Close()
				return nil, fmt.Errorf("clienttest: read request body: %w", err)
			}
			reqBody = b
		}
		req.Body.Close()
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	name := Name(req)
	if t.HashBody {
		name = NameBody(req, reqBody)
	}
	h := http.Header{}
	h.Set(Header, "1")
	h.Set(NameHeader, name)
	h.Set("Content-Type", "application/json")
	body, err := os.ReadFile(filepath.Join(t.Dir, name))
	status := http.StatusOK
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("clienttest %s: %w", name, err)
		}
		status = http.StatusNotFound
		body = []byte(fmt.Sprintf(`{"error":"no file","file":%q}`, name))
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

// Client is a platform HTTP client whose every call is answered by t, with no
// rate limit and nothing saved.
func Client(t *Files) *clients.Client { return clients.NewTestClient(t) }

// CoinGecko is the CoinGecko Pro client (no key) answered from dir.
func CoinGecko(dir string) *clients.CoinGecko {
	return clients.NewCoinGeckoPro(Client(&Files{Dir: dir}), "")
}
