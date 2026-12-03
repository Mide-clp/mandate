package hotkey

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/datadir"
)

func TestEnsureCreatesOnceAndLogsOnlyTheAddress(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	path := filepath.Join(t.TempDir(), "keys", "publisher.json")

	s, created, err := Ensure(path, log)
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", st.Mode().Perm())
	}
	out := logs.String()
	if !strings.Contains(out, s.PublicKey().String()) || !strings.Contains(out, "publisher.json") {
		t.Fatalf("log must carry the file and address: %s", out)
	}
	file, _ := os.ReadFile(path)
	if strings.Contains(out, "[") || strings.Contains(out, string(file[:20])) {
		t.Fatalf("log carries key material: %s", out)
	}
	// the file is what solana-keygen writes, and loads back to the same key
	again, created, err := Ensure(path, log)
	if err != nil || created || again.PublicKey() != s.PublicKey() {
		t.Fatalf("reuse: %v %v", created, err)
	}
	if l, err := Load(path); err != nil || l.PublicKey() != s.PublicKey() {
		t.Fatalf("load: %v", err)
	}
}

func TestEnsureLeavesAnEmptyFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pasting.json")
	os.WriteFile(path, nil, 0o600)
	if _, _, err := Ensure(path, nil); !errors.Is(err, datadir.ErrEmptyKeyFile) {
		t.Fatalf("empty: %v", err)
	}
	if st, _ := os.Stat(path); st.Size() != 0 {
		t.Fatal("empty key file was overwritten")
	}
}
