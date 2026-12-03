// Package clients holds the rate-limited HTTP client every external service
// goes through, the snapshot store, and one small client per service.
package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Resp is what a fetch returns: the body, its hash and where it was saved.
type Resp struct {
	URL       string
	Status    int
	Body      []byte
	Hash      string
	Path      string
	FetchedAt time.Time
	// Replay is true when the body came from a fixture (ReplayTransport),
	// not from the network.
	Replay bool
}

// Snapshots keeps fetched bodies under their hash so evidence outlives the source.
type Snapshots struct {
	Dir string
}

// Save writes the body under its hash. The header names the key-free URL;
// callers pass SafeURL already, and Save applies it again so no path can
// write a credential to disk.
func (s Snapshots) Save(u string, body []byte) (hash, path string, err error) {
	u = SafeURL(u)
	sum := sha256.Sum256(body)
	hash = hex.EncodeToString(sum[:])
	if s.Dir == "" {
		return hash, "", nil
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return hash, "", err
	}
	path = filepath.Join(s.Dir, hash+".txt")
	if _, statErr := os.Stat(path); statErr == nil {
		return hash, path, nil
	}
	header := fmt.Sprintf("# url: %s\n# fetched_at: %s\n\n", u, time.Now().UTC().Format(time.RFC3339))
	return hash, path, os.WriteFile(path, append([]byte(header), body...), 0o644)
}

// UserAgent is the User-Agent every client in this package sends (Client.Do,
// the gated vendor transport, Jupiter, Jito and the websocket handshake).
// Apps set it once at start, before the first request, to name themselves:
//
//	clients.UserAgent = "tare/0.1"
//
// A Client's own UserAgent field, or VendorOptions.UserAgent, overrides it
// for that client only.
var UserAgent = "longtail-platform"

// userAgentOr is override when set, else the package UserAgent.
func userAgentOr(override string) string {
	if override != "" {
		return override
	}
	return UserAgent
}

// Client rate-limits per host, retries on 429 and 5xx, and snapshots bodies.
type Client struct {
	// UserAgent overrides the package UserAgent for this client; "" uses it.
	UserAgent string

	http      *http.Client
	snapshots Snapshots
	mu        sync.Mutex
	limiters  map[string]*limiter
	rates     map[string]time.Duration
	cache     sync.Map // url -> *Resp, per-process memo for one gate run; cleared by callers
	noLimit   bool
}

func New(snapshotDir string) *Client {
	return &Client{
		http:      &http.Client{Timeout: 15 * time.Second},
		snapshots: Snapshots{Dir: snapshotDir},
		limiters:  map[string]*limiter{},
		rates: map[string]time.Duration{
			"api.dexscreener.com": 300 * time.Millisecond, // 200 a minute, under the documented 300
			// api.coingecko.com is limited per key across the process: sharedRates in limiter.go
			"api.llama.fi":                time.Second,
			"api.rugcheck.xyz":            2 * time.Second,
			"api.gopluslabs.io":           time.Second,
			"api.github.com":              time.Second,
			"api.mainnet-beta.solana.com": 400 * time.Millisecond,
			"mainnet.helius-rpc.com":      150 * time.Millisecond,
			// GeckoTerminal's free API allows about 30 calls a minute and
			// answers bursts with 429; one call every 4 seconds stays at half.
			"api.geckoterminal.com":     4 * time.Second,
			"api.binance.com":           2 * time.Second,
			"api.exchange.coinbase.com": 2 * time.Second,
			"www.okx.com":               2 * time.Second,
			// GDELT answers faster calls with "limit requests to one every 5
			// seconds"; 7 seconds keeps every call more than 6 apart.
			"api.gdeltproject.org": 7 * time.Second,
		},
	}
}

func (c *Client) limiter(host string) *limiter {
	if !c.noLimit {
		if l, ok := sharedLimiter(host); ok {
			return l
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if l, ok := c.limiters[host]; ok {
		return l
	}
	r, ok := c.rates[host]
	if !ok {
		r = time.Second
	}
	if c.noLimit {
		r = 0
	}
	burst := 2
	if host == "api.geckoterminal.com" || host == "api.gdeltproject.org" {
		burst = 1 // it answers even a short burst with 429
	}
	l := newLimiter(r, burst)
	c.limiters[host] = l
	return l
}

// ResetMemo drops the per-run memo so the next gate run refetches.
func (c *Client) ResetMemo() { c.cache = sync.Map{} }

type freshKey struct{}

// Fresh marks ctx so its GETs neither read nor fill the per-run memo, for
// callers that keep their own time-limited cache (the token safety check).
func Fresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

type onceKey struct{}

// Once marks ctx so its request is tried one time only: no retry inside the
// call after a 429, a 5xx or a timeout. GDELT counts every retry against its
// one call in 5 seconds, so the theme news read retries hours later instead.
func Once(ctx context.Context) context.Context { return context.WithValue(ctx, onceKey{}, true) }

func tries(ctx context.Context) int {
	if once, _ := ctx.Value(onceKey{}).(bool); once {
		return 1
	}
	return 3
}

type noSnapshotKey struct{}

// NoSnapshot marks ctx so its responses are not written to the snapshot
// store: for whole-market listings (an exchange's every pair, CoinGecko's
// coin list) that run to megabytes a day and whose content the feed keeps
// in its own tables instead. The body's hash is still computed.
func NoSnapshot(ctx context.Context) context.Context {
	return context.WithValue(ctx, noSnapshotKey{}, true)
}

func memoOK(ctx context.Context, method string) bool {
	fresh, _ := ctx.Value(freshKey{}).(bool)
	return method == http.MethodGet && !fresh
}

// Do performs a request with rate limiting, retry and snapshotting. GETs are
// memoised for the life of the memo so one gate run fetches each URL once.
func (c *Client) Do(ctx context.Context, method, u string, headers map[string]string, body []byte) (*Resp, error) {
	if memoOK(ctx, method) {
		if v, ok := c.cache.Load(u); ok {
			return v.(*Resp), nil
		}
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return nil, fmt.Errorf("bad url %s", HostOnly(u))
	}
	safe := SafeURL(u)
	var last error
	n := tries(ctx)
	for attempt := 0; attempt < n; attempt++ {
		if err := c.limiter(parsed.Host).Wait(ctx); err != nil {
			return nil, err
		}
		var reader io.Reader
		if body != nil {
			reader = strings.NewReader(string(body))
		}
		req, err := http.NewRequestWithContext(ctx, method, u, reader)
		if err != nil {
			return nil, safeErr(u, err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", userAgentOr(c.UserAgent))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			last = safeErr(u, err)
			if attempt+1 >= n {
				break
			}
			select {
			case <-ctx.Done():
				return nil, last
			case <-time.After(time.Duration(attempt+1) * time.Second):
			}
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("%s: status %d", parsed.Host, resp.StatusCode)
			if attempt+1 >= n {
				break
			}
			wait := time.Duration(attempt+1) * 2 * time.Second
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil && secs > 0 && secs <= 60 {
					wait = time.Duration(secs) * time.Second
				}
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		var hash, path string
		if skip, _ := ctx.Value(noSnapshotKey{}).(bool); skip {
			hash, _, _ = Snapshots{}.Save(safe, b)
		} else {
			hash, path, _ = c.snapshots.Save(safe, b)
		}
		replay := resp.Header.Get(ReplayHeader) != ""
		out := &Resp{URL: safe, Status: resp.StatusCode, Body: b, Hash: hash, Path: path, FetchedAt: time.Now().UTC(), Replay: replay}
		if replay && resp.StatusCode == http.StatusNotFound {
			return out, fmt.Errorf("%w: %s", ErrNoFixture, resp.Header.Get(ReplayNameHeader))
		}
		if resp.StatusCode >= 400 {
			return out, fmt.Errorf("%s: status %d", parsed.Host, resp.StatusCode)
		}
		if memoOK(ctx, method) {
			c.cache.Store(u, out)
		}
		return out, nil
	}
	if last == nil {
		last = errors.New("request failed")
	}
	return nil, last
}

// GetJSON fetches and decodes into out.
func (c *Client) GetJSON(ctx context.Context, u string, headers map[string]string, out any) (*Resp, error) {
	r, err := c.Do(ctx, http.MethodGet, u, headers, nil)
	if err != nil {
		return r, err
	}
	if out != nil {
		if err := json.Unmarshal(r.Body, out); err != nil {
			return r, fmt.Errorf("decode %s: %w", HostOnly(u), err)
		}
	}
	return r, nil
}

// PostJSON posts a JSON body and decodes the reply.
func (c *Client) PostJSON(ctx context.Context, u string, headers map[string]string, in any, out any) (*Resp, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	r, err := c.Do(ctx, http.MethodPost, u, headers, b)
	if err != nil {
		return r, err
	}
	if out != nil {
		if err := json.Unmarshal(r.Body, out); err != nil {
			return r, fmt.Errorf("decode %s: %w", HostOnly(u), err)
		}
	}
	return r, nil
}

// Keys are the optional per-service credentials, read from secret files.
type Keys struct {
	CoinGecko    string
	Helius       string
	GoPlusKey    string
	GoPlusSecret string
	GitHub       string
	SolanaRPC    string
}

func secret(envName string) string { return SecretValue(envName) }

// SecretValue reads a secret now: the file named by <envName>_FILE, then
// the variable <envName>. Surrounding whitespace and newlines are trimmed,
// and an empty or unreadable file counts as absent (the plain variable is
// tried next). Call it at each use, not once at start: the operator may
// fill in or replace a key file while the app runs.
func SecretValue(envName string) string {
	if p := strings.TrimSpace(os.Getenv(envName + "_FILE")); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			if v := strings.TrimSpace(string(b)); v != "" {
				return v
			}
		}
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// SecretFunc returns a function that calls SecretValue(envName) each time.
func SecretFunc(envName string) func() string {
	return func() string { return SecretValue(envName) }
}

// PublicSolanaRPC is the keyless mainnet endpoint (slow, rate-limited).
const PublicSolanaRPC = "https://api.mainnet-beta.solana.com"

// SolanaRPCURL reads SOLANA_RPC_URL_FILE, then SOLANA_RPC_URL, now; with
// neither, a Helius URL when HELIUS_API_KEY(_FILE) is set, else the public
// endpoint. A configured URL usually carries a key (in its query or its
// path), so it is registered as secret: SafeURL and RedactText reduce it to
// its host wherever it would be stored or logged.
func SolanaRPCURL() string {
	u := SecretValue("SOLANA_RPC_URL")
	if u == "" {
		if h := SecretValue("HELIUS_API_KEY"); h != "" {
			u = "https://mainnet.helius-rpc.com/?api-key=" + h
		} else {
			return PublicSolanaRPC
		}
	}
	RegisterSecretURL(u)
	return u
}

func KeysFromEnv() Keys {
	k := Keys{
		CoinGecko:    secret("COINGECKO_API_KEY"),
		Helius:       secret("HELIUS_API_KEY"),
		GoPlusKey:    secret("GOPLUS_APP_KEY"),
		GoPlusSecret: secret("GOPLUS_APP_SECRET"),
		GitHub:       secret("GITHUB_API_TOKEN"),
		SolanaRPC:    SolanaRPCURL(),
	}
	return k
}

// Clients bundles every service client behind one HTTP client.
type Clients struct {
	HTTP        *Client
	Keys        Keys
	DexScreener *DexScreener
	CoinGecko   *CoinGecko
	DefiLlama   *DefiLlama
	Gecko       *GeckoTerminal
	Exchanges   *Exchanges
	RugCheck    *RugCheck
	GoPlus      *GoPlus
	GitHub      *GitHub
	Solana      *Solana
	GDELT       *GDELT
}

func NewClients(snapshotDir string) *Clients {
	h := New(snapshotDir)
	k := KeysFromEnv()
	return &Clients{
		HTTP: h, Keys: k,
		DexScreener: &DexScreener{c: h},
		CoinGecko:   &CoinGecko{c: h, key: k.CoinGecko, keyFn: SecretFunc("COINGECKO_API_KEY")},
		DefiLlama:   &DefiLlama{c: h},
		Gecko:       &GeckoTerminal{c: h},
		Exchanges:   &Exchanges{c: h},
		RugCheck:    &RugCheck{c: h},
		GoPlus:      &GoPlus{c: h, key: k.GoPlusKey, secret: k.GoPlusSecret},
		GitHub:      &GitHub{c: h, token: k.GitHub},
		Solana:      &Solana{c: h, rpc: k.SolanaRPC, rpcFn: SolanaRPCURL, helius: k.Helius},
		GDELT:       &GDELT{c: h},
	}
}
