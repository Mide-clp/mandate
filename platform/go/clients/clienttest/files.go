// Package clienttest answers the HTTP calls of the platform clients from files.
// A test writes the files in its own temporary folder.
// Thus a test can use a client without the network.
// It is only for tests. No app code imports it.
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

// Header is "1" on each response that a Files writes, for a found file and a missing file.
const Header = "X-Longtail-Test-File"

// NameHeader holds the file name for the request, for a found file and a missing file.
// Thus a failed test names the file that it needs.
const NameHeader = "X-Longtail-Test-File-Name"

// Files is an http.RoundTripper for tests.
// It answers each request from files in Dir that the test wrote. It never uses the network.
// Name gives the file for a request.
// A file that exists gives a 200 with its body.
// A missing file gives a 404 with a small JSON body that names the file.
// No app imports this package. The apps always call the live services.
type Files struct {
	Dir string
	// HashBody makes non-GET requests with a body (POST, PUT, ...) use NameBody, not Name.
	// Thus JSON-RPC calls on one URL get one file for each method and params.
	// It is off by default, so the file names do not change.
	HashBody bool
}

// maxName is the maximum length of a file name.
// A longer name keeps a readable prefix and ends with a hash of the full name.
const maxName = 180

// Name returns the file name for req, without the directory.
//
// The scheme:
//
//  1. Start with the host (lower case, with the port) and the URL path.
//  2. Append the query without credential parameters (clients.IsCredentialParam: api-key, key, token and similar).
//     Keep token=base and token=quote, because they are not secrets.
//     Sort the parameters by name, then by value, as url.Values.Encode writes them.
//  3. For a method other than GET, put the method and an underscore first ("POST_...").
//  4. Replace each run of characters outside [A-Za-z0-9.-] with one underscore.
//     Remove underscores at the two ends.
//  5. If the result is longer than 180 bytes, keep the first 163 bytes.
//     Then add "-" and the first 16 hex digits of the SHA-256 of the full name.
//  6. Append ".json".
//
// For example, GET https://pro-api.coingecko.com/api/v3/coins/markets?vs_currency=usd&ids=a,b
// gives "pro-api.coingecko.com_api_v3_coins_markets_ids_a_2Cb_vs_currency_usd.json".
// The name does not include the request body. For the body, see NameBody and Files.HashBody.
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

// NameBody is Name with a short hash of body, for non-GET requests (with Files.HashBody).
// For GET and HEAD requests, and for an empty body, it is exactly Name(req).
//
// The hash:
//
//  1. If body is valid JSON, put it in canonical form first.
//     Decode it and keep numbers as written (json.Decoder.UseNumber).
//     Encode it again with encoding/json, which sorts object keys and removes extra whitespace.
//     Thus {"id":1, "method":"m"} and {"method":"m","id":1} give the same hash.
//     For other bodies, hash the raw bytes.
//  2. Take the first 12 hex digits of the SHA-256 of those bytes.
//  3. Insert "_body-" and the digits before ".json".
//
// For example, a JSON-RPC POST to https://rpc.example.test/ gives "POST_rpc.example.test_body-<12 hex>.json".
// Each method and params give one name.
// The hash does not depend on time, map order or the process.
// A JSON-RPC "id" is part of the body, so a test must send a fixed id.
func NameBody(req *http.Request, body []byte) string {
	name := Name(req)
	if req.Method == "" || req.Method == http.MethodGet || req.Method == http.MethodHead || len(body) == 0 {
		return name
	}
	sum := sha256.Sum256(canonicalBody(body))
	return strings.TrimSuffix(name, ".json") + "_body-" + hex.EncodeToString(sum[:])[:12] + ".json"
}

// canonicalBody encodes body again with sorted keys when it is one JSON value.
// Otherwise it returns body without change.
func canonicalBody(body []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return body
	}
	if _, err := dec.Token(); err != io.EOF {
		return body // data after the value: not one JSON value
	}
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}

// query returns the query without credentials, sorted by name, then by value.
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

// keepsParam keeps a parameter with a credential name but a value that cannot be a secret.
// CoinGecko's onchain OHLCV and trades take token=base or token=quote.
// Without this parameter, the two calls use the same file.
// The name never includes other values.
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

// RoundTrip answers req from Dir. It never uses the network.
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

// Client is a platform HTTP client. t answers all its calls.
// It has no rate limit and saves nothing.
func Client(t *Files) *clients.Client { return clients.NewTestClient(t) }

// CoinGecko is the CoinGecko Pro client (no key), with answers from dir.
func CoinGecko(dir string) *clients.CoinGecko {
	return clients.NewCoinGeckoPro(Client(&Files{Dir: dir}), "")
}
