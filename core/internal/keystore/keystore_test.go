package keystore

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func master(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMasterKeyFile(t *testing.T) {
	raw := master(t)
	b64 := base64.StdEncoding.EncodeToString(raw) // 44 characters
	if len(b64) != 44 {
		t.Fatalf("base64 length %d", len(b64))
	}
	cases := []struct {
		name    string
		content *string
		want    []byte
		err     error
	}{
		{"missing file", nil, nil, ErrAbsent},
		{"empty file", ptr("  \n"), nil, ErrAbsent},
		{"base64 with newline", ptr(b64 + "\n"), raw, nil},
		{"hex", ptr(hex.EncodeToString(raw)), raw, nil},
		{"raw text of 32 bytes", ptr("placeholder-master-key-32-bytes!"), []byte("placeholder-master-key-32-bytes!"), nil},
		{"too short", ptr("short"), nil, ErrMasterShort},
	}
	for _, c := range cases {
		p := filepath.Join(t.TempDir(), "mandate_master_key")
		if c.content != nil {
			os.WriteFile(p, []byte(*c.content), 0o600)
		}
		got, err := MasterKey(p)
		if !errors.Is(err, c.err) || string(got) != string(c.want) {
			t.Errorf("%s: %v %x", c.name, err, got)
		}
	}
	// Re-read at each use.
	p := filepath.Join(t.TempDir(), "k")
	os.WriteFile(p, []byte(b64), 0o600)
	a, _ := MasterKey(p)
	other := base64.StdEncoding.EncodeToString(master(t))
	os.WriteFile(p, []byte(other), 0o600)
	b, _ := MasterKey(p)
	if string(a) == string(b) {
		t.Error("the file was not re-read")
	}
}

func ptr(s string) *string { return &s }
