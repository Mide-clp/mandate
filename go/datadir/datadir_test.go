package datadir

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirs(t *testing.T) {
	t.Setenv("DATA_DIR", "")
	t.Setenv("KEYS_DIR", "")
	if Dir() != "data" || KeysDir() != filepath.Join("data", "keys") {
		t.Fatalf("defaults %s %s", Dir(), KeysDir())
	}
	root := t.TempDir()
	t.Setenv("DATA_DIR", " "+root+" ")
	if KeysDir() != filepath.Join(root, "keys") {
		t.Fatalf("keys under data: %s", KeysDir())
	}
	t.Setenv("KEYS_DIR", "/elsewhere/keys")
	if KeysDir() != "/elsewhere/keys" {
		t.Fatal(KeysDir())
	}
	p, err := Ensure("editions", "2026")
	if st, serr := os.Stat(p); err != nil || serr != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
		t.Fatalf("ensure %s %v %v", p, err, serr)
	}
}

func TestEnsureSecret(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	path := filepath.Join(t.TempDir(), "keys", "master_key")

	v, created, err := EnsureSecret(path, 32, log)
	if err != nil || !created || len(v) != 32 {
		t.Fatalf("create: %d %v %v", len(v), created, err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", st.Mode().Perm())
	}
	written, _ := os.ReadFile(path)
	if strings.Contains(logs.String(), strings.TrimSpace(string(written))) || !strings.Contains(logs.String(), "master_key") {
		t.Fatalf("log must name the file and never the value: %s", logs.String())
	}
	again, created, err := EnsureSecret(path, 32, log)
	if err != nil || created || !bytes.Equal(again, v) {
		t.Fatal("second start must reuse the key")
	}

	// An empty file is a placeholder. The function never writes to it.
	empty := filepath.Join(t.TempDir(), "pasting")
	os.WriteFile(empty, []byte("\n"), 0o600)
	if _, _, err := EnsureSecret(empty, 32, log); !errors.Is(err, ErrEmptyKeyFile) {
		t.Fatalf("empty: %v", err)
	}
	if b, _ := os.ReadFile(empty); string(b) != "\n" {
		t.Fatal("empty file was overwritten")
	}
	// A value that a person wrote is returned without surrounding whitespace.
	own := filepath.Join(t.TempDir(), "own")
	os.WriteFile(own, []byte("  hand-written-value \n"), 0o600)
	if b, _, _ := EnsureSecret(own, 32, log); string(b) != "hand-written-value" {
		t.Fatalf("own %q", b)
	}
}
