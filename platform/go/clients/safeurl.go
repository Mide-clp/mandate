package clients

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// credentialNames are the query parameters that carry a credential. Helius
// takes its key as ?api-key=, and the others are common enough that a URL
// carrying one must never be stored or logged as is.
var credentialNames = map[string]bool{
	"api-key": true, "apikey": true, "api_key": true, "key": true, "token": true, "secret": true,
	"access_token": true, "access-token": true, "accesstoken": true, "client_secret": true, "client-secret": true,
	"auth": true, "password": true, "x-api-key": true,
	// CoinGecko's query-string auth (the client sends the header instead).
	"x_cg_pro_api_key": true, "x_cg_demo_api_key": true,
}

// credentialInText matches the same parameters inside free text, for error
// messages and anything else that is not a single parseable URL. The
// separator may be the JSON escape of an ampersand (backslash, "u0026"),
// which encoding/json writes and the stored JSON text can carry.
var credentialInText = regexp.MustCompile(`(?i)((?:[?&]|\\u0026)(?:x_cg_(?:pro|demo)_api_key|api[-_]?key|x-api-key|key|token|secret|access[-_]?token|accesstoken|client[-_]?secret|auth|password)=)[^&#\s"'\\]+`)

// IsCredentialParam reports whether a query parameter name carries a credential.
func IsCredentialParam(name string) bool { return credentialNames[strings.ToLower(name)] }

// SafeURL is u with every credential query parameter and any userinfo
// removed; the other parameters keep their order. It is the only form of a
// URL that may be stored (evidence, snapshots, gate results) or logged.
func SafeURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Scheme == "" {
		return RedactText(u)
	}
	p.User = nil
	if p.RawQuery != "" {
		kept := make([]string, 0, 4)
		for _, part := range strings.Split(p.RawQuery, "&") {
			name := part
			if i := strings.IndexByte(part, '='); i >= 0 {
				name = part[:i]
			}
			if n, err := url.QueryUnescape(name); err == nil {
				name = n
			}
			if part == "" || IsCredentialParam(name) {
				continue
			}
			kept = append(kept, part)
		}
		p.RawQuery = strings.Join(kept, "&")
	}
	p.ForceQuery = false
	return p.String()
}

// HostOnly is scheme://host of u, the most a transport or decode error may carry.
func HostOnly(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return "(unparseable url)"
	}
	return p.Scheme + "://" + p.Host
}

// RedactText replaces any credential query value inside free text.
func RedactText(s string) string { return credentialInText.ReplaceAllString(s, "${1}REDACTED") }

// hostError is a transport error that names only the host; it still
// unwraps to the cause so errors.Is(err, context.Canceled) keeps working.
type hostError struct {
	msg   string
	cause error
}

func (e *hostError) Error() string { return e.msg }
func (e *hostError) Unwrap() error { return e.cause }

// safeErr rewrites a transport error so it names only the host: net/http
// wraps failures in *url.Error, whose message quotes the full URL.
func safeErr(u string, err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return &hostError{msg: fmt.Sprintf("%s %s: %s", ue.Op, HostOnly(u), RedactText(ue.Err.Error())), cause: ue.Err}
	}
	return &hostError{msg: fmt.Sprintf("%s: %s", HostOnly(u), RedactText(err.Error())), cause: err}
}

// RedactValue walks a decoded JSON value (maps and slices at any depth)
// and redacts every string in it. Strings that hold JSON themselves are
// covered too, because the pattern works on the raw text.
func RedactValue(v any) any {
	switch t := v.(type) {
	case string:
		return RedactText(t)
	case map[string]any:
		for k, x := range t {
			t[k] = RedactValue(x)
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = RedactValue(x)
		}
		return t
	case []map[string]any:
		for _, m := range t {
			RedactValue(m)
		}
		return t
	case []string:
		for i, x := range t {
			t[i] = RedactText(x)
		}
		return t
	case []byte:
		return []byte(RedactText(string(t)))
	case json.RawMessage:
		return json.RawMessage(RedactText(string(t)))
	default:
		return v
	}
}
