package clients

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// credentialNames are the query parameters that hold a credential.
// Helius takes its key as ?api-key=.
// The other names are common, so a URL with one of them must never go into a store or log without change.
var credentialNames = map[string]bool{
	"api-key": true, "apikey": true, "api_key": true, "key": true, "token": true, "secret": true,
	"access_token": true, "access-token": true, "accesstoken": true, "client_secret": true, "client-secret": true,
	"auth": true, "password": true, "x-api-key": true,
	// CoinGecko's query-string auth. The client sends the header instead.
	"x_cg_pro_api_key": true, "x_cg_demo_api_key": true,
}

// credentialInText finds the same parameters in free text.
// Use it for error messages and other text that is not one URL.
// The separator can be the JSON escape of an ampersand (backslash, "u0026").
// encoding/json writes this escape, and stored JSON text can hold it.
var credentialInText = regexp.MustCompile(`(?i)((?:[?&]|\\u0026)(?:x_cg_(?:pro|demo)_api_key|api[-_]?key|x-api-key|key|token|secret|access[-_]?token|accesstoken|client[-_]?secret|auth|password)=)[^&#\s"'\\]+`)

// IsCredentialParam reports if a query parameter name holds a credential.
func IsCredentialParam(name string) bool { return credentialNames[strings.ToLower(name)] }

// SafeURL returns u without credential query parameters and without userinfo.
// The other parameters keep their order.
// Only this form of a URL can go into a store (evidence, snapshots, gate results) or a log.
func SafeURL(u string) string {
	if h, ok := secretURLHost(u); ok {
		return h
	}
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

// HostOnly returns scheme://host of u.
// A transport or decode error can show this much and no more.
func HostOnly(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return "(unparseable url)"
	}
	return p.Scheme + "://" + p.Host
}

// RedactText replaces each credential query value in free text.
func RedactText(s string) string {
	s = credentialInText.ReplaceAllString(s, "${1}REDACTED")
	secretURLs.Range(func(k, v any) bool {
		s = strings.ReplaceAll(s, k.(string), v.(string))
		return true
	})
	return s
}

// secretURLs maps a registered secret URL (without its query) to its replacement label: scheme://host/(redacted).
var secretURLs sync.Map

// RegisterSecretURL marks u as a URL with a key in its query, path or user info.
// After this, SafeURL of each URL below it gives only scheme://host/(redacted).
// RedactText of each text that holds it gives the same.
// RPC providers often put the key in the path, and SafeURL alone keeps the path.
func RegisterSecretURL(u string) {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil || p.Host == "" {
		return
	}
	base := strings.TrimRight(p.Scheme+"://"+p.Host+p.EscapedPath(), "/")
	if p.EscapedPath() == "" || p.EscapedPath() == "/" {
		return // no path to hide; SafeURL already removes query keys by name
	}
	secretURLs.Store(base, p.Scheme+"://"+p.Host+"/(redacted)")
}

func secretURLHost(u string) (string, bool) {
	var out string
	secretURLs.Range(func(k, v any) bool {
		if strings.HasPrefix(u, k.(string)) {
			out = v.(string)
			return false
		}
		return true
	})
	return out, out != ""
}

// hostError is a transport error that names only the host.
// It unwraps to the cause, so errors.Is(err, context.Canceled) works.
type hostError struct {
	msg   string
	cause error
}

func (e *hostError) Error() string { return e.msg }
func (e *hostError) Unwrap() error { return e.cause }

// safeErr changes a transport error so that it names only the host.
// net/http wraps failures in *url.Error, and its message shows the full URL.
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

// RedactValue goes through a decoded JSON value (maps and slices at all depths).
// It redacts each string in the value.
// It also covers strings that hold JSON, because the pattern works on the raw text.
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
