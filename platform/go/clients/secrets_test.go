package clients

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretValueEnvThenFileTrimmedAndReread(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "example_key")
	t.Setenv("EXAMPLE_KEY_FILE", f)
	t.Setenv("EXAMPLE_KEY", "")

	// nothing set: no key
	if v := SecretValue("EXAMPLE_KEY"); v != "" {
		t.Fatalf("nothing: %q", v)
	}
	// an empty file, or a file with only whitespace, counts as missing
	os.WriteFile(f, []byte(" \n\n"), 0o600)
	if v := SecretValue("EXAMPLE_KEY"); v != "" {
		t.Fatalf("empty file: %q", v)
	}
	// a file filled in later: read again at the next use, without surrounding whitespace
	get := SecretFunc("EXAMPLE_KEY")
	os.WriteFile(f, []byte("\tfrom-file\r\n"), 0o600)
	if v := get(); v != "from-file" {
		t.Fatalf("filled file: %q", v)
	}
	os.WriteFile(f, []byte("rotated\n"), 0o600)
	if v := get(); v != "rotated" {
		t.Fatalf("rotated file: %q", v)
	}
	// the variable, when set, wins over the file; an empty or blank one does not
	t.Setenv("EXAMPLE_KEY", "  from-env \n")
	if v := get(); v != "from-env" {
		t.Fatalf("variable over file: %q", v)
	}
	t.Setenv("EXAMPLE_KEY", "  ")
	if v := get(); v != "rotated" {
		t.Fatalf("blank variable: %q", v)
	}
}

func TestCoinGeckoUsesTheKeyFileOnceFilled(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-cg-pro-api-key")
		w.Write([]byte(`{"live":true}`))
	}))
	defer srv.Close()
	keyFile := filepath.Join(t.TempDir(), "coingecko_api_key")
	os.WriteFile(keyFile, nil, 0o600) // the operator has not pasted it yet
	t.Setenv("EXAMPLE_CG_KEY_FILE", keyFile)
	t.Setenv("EXAMPLE_CG_KEY", "")

	g := NewCoinGeckoProFrom(New(""), SecretFunc("EXAMPLE_CG_KEY"))
	g.base = srv.URL
	var out struct{ Live bool }
	if _, err := g.Get(context.Background(), "/ping", &out); err != nil || !out.Live || gotKey != "" {
		t.Fatalf("no key: live=%v key=%q err=%v", out.Live, gotKey, err)
	}
	os.WriteFile(keyFile, []byte("test-key-not-real\n"), 0o600)
	if _, err := g.Get(Fresh(context.Background()), "/ping", &out); err != nil || !out.Live || gotKey != "test-key-not-real" {
		t.Fatalf("key: live=%v key=%q err=%v", out.Live, gotKey, err)
	}
}

func TestSecretRPCURLNeverStoredOrLogged(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":42}`))
	}))
	defer srv.Close()
	rpc := srv.URL + "/fake-path-key-0123456789/"
	f := filepath.Join(t.TempDir(), "solana_rpc_url")
	os.WriteFile(f, []byte(rpc+"\n"), 0o600)
	t.Setenv("SOLANA_RPC_URL_FILE", f)
	t.Setenv("SOLANA_RPC_URL", "")
	t.Setenv("HELIUS_API_KEY_FILE", "")
	t.Setenv("HELIUS_API_KEY", "")

	s := NewSolana(New(""), SolanaRPCURL)
	var n int
	r, err := s.call(context.Background(), "getSlot", nil, &n)
	if err != nil || n != 42 || hits != 1 {
		t.Fatalf("call: n=%d hits=%d err=%v", n, hits, err)
	}
	for name, v := range map[string]string{"RPCURL": s.RPCURL(), "Resp.URL": r.URL, "SafeURL": SafeURL(rpc), "RedactText": RedactText("dial " + rpc + " failed")} {
		if strings.Contains(v, "fake-path-key") {
			t.Fatalf("%s leaks the path key: %s", name, v)
		}
	}
	// an empty file falls back to the public endpoint label
	os.WriteFile(f, nil, 0o600)
	if got := SolanaRPCURL(); got != PublicSolanaRPC {
		t.Fatalf("empty file: %s", got)
	}
}

func TestFearGreed(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.RequestURI()
		if strings.HasPrefix(r.URL.Path, "/api/v3/global/") {
			w.Write([]byte(`{"fear_and_greed":[[1792281600000,44,"fear"],[1792368000000,72,"extreme_greed"],[1]]}`))
			return
		}
		w.Write([]byte(`{"data":{"fear_and_greed_index":{"value":44,"sentiment":"fear"}}}`))
	}))
	defer srv.Close()
	g := NewCoinGeckoPro(New(""), "test-key-not-real")
	g.base = srv.URL
	days, _, err := g.FearGreed(context.Background(), "7")
	if err != nil || gotPath != "/api/v3/global/fear_and_greed_chart?days=7" || len(days) != 2 ||
		days[1].Value != 72 || days[1].Sentiment != "extreme_greed" || days[0].At.UnixMilli() != 1792281600000 {
		t.Fatalf("chart %s %+v %v", gotPath, days, err)
	}
	gl, _, err := g.Global(context.Background())
	if err != nil || gl.Data.FearAndGreedIndex == nil || gl.Data.FearAndGreedIndex.Value != 44 {
		t.Fatalf("global %+v %v", gl, err)
	}
}

func TestSecretValueForTakesThePrefixedThenThePlainName(t *testing.T) {
	dir := t.TempDir()
	pf, f := filepath.Join(dir, "prefixed"), filepath.Join(dir, "plain")
	for _, k := range []string{"APP_EXAMPLE_KEY", "EXAMPLE_KEY", "APP_EXAMPLE_KEY_FILE", "EXAMPLE_KEY_FILE"} {
		t.Setenv(k, "")
	}
	if v := SecretValueFor("APP_", "EXAMPLE_KEY"); v != "" {
		t.Fatalf("nothing set: %q", v)
	}
	os.WriteFile(f, []byte("plain-file\n"), 0o600)
	t.Setenv("EXAMPLE_KEY_FILE", f)
	if v := SecretValueFor("APP_", "EXAMPLE_KEY"); v != "plain-file" {
		t.Fatalf("plain file: %q", v)
	}
	os.WriteFile(pf, []byte("prefixed-file\n"), 0o600)
	t.Setenv("APP_EXAMPLE_KEY_FILE", pf)
	if v := SecretValueFor("APP_", "EXAMPLE_KEY"); v != "prefixed-file" {
		t.Fatalf("prefixed file: %q", v)
	}
	t.Setenv("EXAMPLE_KEY", " plain ")
	if v := SecretValueFor("APP_", "EXAMPLE_KEY"); v != "plain" {
		t.Fatalf("plain variable over files: %q", v)
	}
	t.Setenv("APP_EXAMPLE_KEY", "prefixed")
	if v := SecretValueFor("APP_", "EXAMPLE_KEY"); v != "prefixed" {
		t.Fatalf("prefixed variable first: %q", v)
	}
	if v := SecretValueFor("", "EXAMPLE_KEY"); v != "plain" {
		t.Fatalf("no prefix: %q", v)
	}
}
