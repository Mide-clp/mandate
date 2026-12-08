package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeKey = "TESTKEY0000placeholder"

func TestSafeURL(t *testing.T) {
	cases := map[string]string{
		"https://mainnet.helius-rpc.com/?api-key=" + fakeKey:                    "https://mainnet.helius-rpc.com/",
		"https://x.io/v1?chain=sol&apikey=" + fakeKey + "&limit=5":              "https://x.io/v1?chain=sol&limit=5",
		"https://x.io/v1?access_token=" + fakeKey + "#frag":                     "https://x.io/v1#frag",
		"https://user:" + fakeKey + "@x.io/a":                                   "https://x.io/a",
		"https://monkey.example/keyboard?keywords=k":                            "https://monkey.example/keyboard?keywords=k",
		"https://api.dexscreener.com/tokens/v1/solana/MINT":                     "https://api.dexscreener.com/tokens/v1/solana/MINT",
		"settings://gate_thresholds":                                            "settings://gate_thresholds",
		"":                                                                      "",
		"https://x.io/?API-KEY=" + fakeKey:                                      "https://x.io/",
		"https://x.io/?Api%2DKey=" + fakeKey + "&a=1":                           "https://x.io/?a=1",
		"not a url ?api-key=" + fakeKey:                                         "not a url ?api-key=REDACTED",
		"https://api.gopluslabs.io/x?contract_addresses=0xabc&token=" + fakeKey: "https://api.gopluslabs.io/x?contract_addresses=0xabc",
	}
	for in, want := range cases {
		if got := SafeURL(in); got != want {
			t.Errorf("SafeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTransportErrorNamesOnlyHost(t *testing.T) {
	c := NewTestClients("")
	// A closed port: the transport error from net/http quotes the URL.
	srv := httptest.NewServer(http.NotFoundHandler())
	u := srv.URL + "/?api-key=" + fakeKey
	srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.HTTP.Do(ctx, http.MethodPost, u, nil, []byte("{}"))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), fakeKey) || strings.Contains(err.Error(), "api-key") {
		t.Fatalf("error leaks the key: %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error should still unwrap to context.Canceled: %v", err)
	}
	if got := safeErr(u, errors.New("boom")).Error(); strings.Contains(got, fakeKey) {
		t.Fatalf("safeErr leaks: %s", got)
	}
	// A real refused connection: net/http's *url.Error quotes the full URL.
	req, _ := http.NewRequest(http.MethodPost, u, nil)
	_, raw := (&http.Client{}).Do(req)
	if raw == nil || !strings.Contains(raw.Error(), fakeKey) {
		t.Fatalf("expected the raw transport error to quote the URL: %v", raw)
	}
	if got := safeErr(u, raw).Error(); strings.Contains(got, fakeKey) || !strings.Contains(got, srv.URL) {
		t.Fatalf("safeErr = %q", got)
	}
}

func TestDecodeErrorAndSnapshotAreKeyFree(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := NewTestClientsKeyed(srv.URL, srv.URL+"/rpc?api-key="+fakeKey, fakeKey, dir)
	_, r, err := c.Solana.Mint(context.Background(), "MINT")
	if err == nil {
		t.Fatal("expected a decode error")
	}
	if strings.Contains(err.Error(), fakeKey) {
		t.Fatalf("decode error leaks the key: %v", err)
	}
	if r == nil || strings.Contains(r.URL, fakeKey) || strings.Contains(r.URL, "api-key") {
		t.Fatalf("Resp.URL leaks the key: %+v", r)
	}
	if got := c.Solana.RPCURL(); got != srv.URL+"/rpc" {
		t.Fatalf("RPCURL = %q", got)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	if len(files) == 0 {
		t.Fatal("no snapshot written")
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), fakeKey) {
			t.Fatalf("snapshot %s leaks the key", f)
		}
		if !strings.HasPrefix(string(b), "# url: "+srv.URL+"/rpc\n") {
			t.Fatalf("snapshot header: %q", strings.SplitN(string(b), "\n", 2)[0])
		}
	}
	// Save itself strips a key even when a caller passes one.
	if _, p, err := (Snapshots{Dir: dir}).Save("https://h.example/?api-key="+fakeKey, []byte("other")); err != nil {
		t.Fatal(err)
	} else if b, _ := os.ReadFile(p); strings.Contains(string(b), fakeKey) {
		t.Fatal("Save wrote the key")
	}
}

func TestRedactValueNested(t *testing.T) {
	in := map[string]any{
		"url": "https://h.io/?api-key=" + fakeKey,
		"a": []any{
			map[string]any{"deep": []any{"x", "https://h.io/?a=1&token=" + fakeKey}},
			[]any{[]any{"https://h.io/?api_key=" + fakeKey}},
		},
		"n":   3.0,
		"raw": []byte(`{"u":"https://h.io/?apikey=` + fakeKey + `"}`),
	}
	out := RedactValue(in)
	if s := strings.Join([]string{toS(out)}, ""); strings.Contains(s, fakeKey) {
		t.Fatalf("nested key survived: %s", s)
	}
}

func toS(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case map[string]any:
		var b strings.Builder
		for _, x := range t {
			b.WriteString(toS(x))
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, x := range t {
			b.WriteString(toS(x))
		}
		return b.String()
	}
	return ""
}

// The RPC URL comes from its key file (SOLANA_RPC_URL_FILE), the plain
// variable only when no file is named, and errors name the host only.
func TestSolanaRPCURLFromItsKeyFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "solana_rpc_url")
	if err := os.WriteFile(f, []byte("https://rpc.example.invalid/made-up-path-key/?api-key="+fakeKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HELIUS_API_KEY", "")
	t.Setenv("SOLANA_RPC_URL", "")
	t.Setenv("SOLANA_RPC_URL_FILE", f)
	if k := KeysFromEnv(); k.SolanaRPC != "https://rpc.example.invalid/made-up-path-key/?api-key="+fakeKey {
		t.Fatal("the RPC URL is not read from its key file")
	}
	t.Setenv("SOLANA_RPC_URL", "https://plain.example.invalid/")
	if k := KeysFromEnv(); k.SolanaRPC != "https://plain.example.invalid/" {
		t.Fatal("the variable (.env) comes before the key file")
	}
	err := safeErr("https://rpc.example.invalid/made-up-path-key/?api-key="+fakeKey, errors.New("connection refused"))
	if strings.Contains(err.Error(), "made-up-path-key") || strings.Contains(err.Error(), fakeKey) {
		t.Fatal("a transport error names more than the host")
	}
}
