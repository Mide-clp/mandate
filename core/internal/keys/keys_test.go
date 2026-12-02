package keys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileIsReadAtEachUseTrimmedAndEmptyIsAbsent(t *testing.T) {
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

func TestEnvFallback(t *testing.T) {
	t.Setenv("MANDATE_COINGECKO_API_KEY_FILE", "")
	t.Setenv("MANDATE_COINGECKO_API_KEY", " k ")
	if Value(CoinGecko) != "k" {
		t.Fatal("env fallback")
	}
}
