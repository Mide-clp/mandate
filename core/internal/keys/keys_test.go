package keys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileIsReadAtEachUseTrimmedAndEmptyIsAbsent(t *testing.T) {
	noFolder(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "k")
	t.Setenv("MANDATE_GEMINI_API_KEY_FILE", p)
	t.Setenv("MANDATE_GEMINI_API_KEY", "")
	if Has(Gemini) {
		t.Fatal("missing file should be absent")
	}
	os.WriteFile(p, []byte("\n  \n"), 0o600)
	if Has(Gemini) {
		t.Fatal("empty file should be absent")
	}
	os.WriteFile(p, []byte("  value-one\n"), 0o600)
	if v := Value(Gemini); v != "value-one" {
		t.Fatalf("got %q", v)
	}
	os.WriteFile(p, []byte("value-two"), 0o600)
	if v := Value(Gemini); v != "value-two" {
		t.Fatalf("not re-read: %q", v)
	}
}

// noFolder keeps the tests off any keys folder in the environment.
func noFolder(t *testing.T) {
	t.Setenv("MANDATE_KEYS_DIR", "")
	t.Setenv("KEYS_DIR", "")
}

func TestEnvFallback(t *testing.T) {
	noFolder(t)
	t.Setenv("MANDATE_COINGECKO_API_KEY_FILE", "")
	t.Setenv("MANDATE_COINGECKO_API_KEY", " k ")
	if Value(CoinGecko) != "k" {
		t.Fatal("env fallback")
	}
}

func TestKeysFolderAndEnsure(t *testing.T) {
	noFolder(t)
	dir := t.TempDir()
	t.Setenv("MANDATE_KEYS_DIR", dir)
	t.Setenv("MANDATE_MASTER_KEY_FILE", "")
	t.Setenv("MANDATE_MASTER_KEY", "")
	t.Setenv("MANDATE_COINGECKO_API_KEY_FILE", "")
	t.Setenv("MANDATE_COINGECKO_API_KEY", "")
	os.WriteFile(filepath.Join(dir, "coingecko_api_key"), []byte("placeholder-not-a-key\n"), 0o600)
	if Value(CoinGecko) != "placeholder-not-a-key" {
		t.Fatal("key not read from the keys folder")
	}
	made, err := Ensure(Master)
	if err != nil || !made {
		t.Fatalf("ensure: %v %v", made, err)
	}
	first := Value(Master)
	st, _ := os.Stat(filepath.Join(dir, "mandate_master_key"))
	if len(first) != 64 || st.Mode().Perm() != 0o600 {
		t.Fatalf("made %d chars, mode %v", len(first), st.Mode().Perm())
	}
	if made, _ := Ensure(Master); made || Value(Master) != first {
		t.Fatal("an existing key was replaced")
	}
	// A variable counts as a value: nothing is written.
	t.Setenv("MANDATE_INTERNAL_TOKEN", "placeholder-token")
	if made, _ := Ensure(Internal); made {
		t.Fatal("made a token while the variable is set")
	}
}

// A value pasted into .env (the variable) wins over the key file; an empty
// variable falls back to the file, read again at each use.
func TestVariableWinsOverFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mandate_admin_token")
	if err := os.WriteFile(p, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MANDATE_ADMIN_TOKEN_FILE", p)
	t.Setenv("MANDATE_ADMIN_TOKEN", " from-env ")
	if v := Value(Admin); v != "from-env" {
		t.Fatalf("variable set: %q", v)
	}
	t.Setenv("MANDATE_ADMIN_TOKEN", "")
	if v := Value(Admin); v != "from-file" {
		t.Fatalf("variable empty: %q", v)
	}
	if err := os.WriteFile(p, []byte("rotated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := Value(Admin); v != "rotated" {
		t.Fatalf("file changed: %q", v)
	}
}

// The CoinGecko, RPC and Gemini keys are also read under their plain names;
// the MANDATE_ name wins when both are set. Mandate's own tokens are not.
func TestPlainNames(t *testing.T) {
	t.Setenv("MANDATE_COINGECKO_API_KEY_FILE", "")
	t.Setenv("MANDATE_KEYS_DIR", "")
	t.Setenv("KEYS_DIR", "")
	t.Setenv("MANDATE_COINGECKO_API_KEY", "")
	t.Setenv("COINGECKO_API_KEY", " plain ")
	if v := Value(CoinGecko); v != "plain" {
		t.Fatalf("plain name: %q", v)
	}
	t.Setenv("MANDATE_COINGECKO_API_KEY", "prefixed")
	if v := Value(CoinGecko); v != "prefixed" {
		t.Fatalf("prefixed wins: %q", v)
	}
	t.Setenv("MANDATE_ADMIN_TOKEN_FILE", "")
	t.Setenv("MANDATE_ADMIN_TOKEN", "")
	t.Setenv("ADMIN_TOKEN", "plain-admin")
	if Has(Admin) {
		t.Fatal("ADMIN_TOKEN is not Mandate's admin token")
	}
}
