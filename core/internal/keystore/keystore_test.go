package keystore

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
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

func TestParseMaster(t *testing.T) {
	raw := master(t)
	b64 := base64.StdEncoding.EncodeToString(raw) // 44 characters
	if len(b64) != 44 {
		t.Fatalf("base64 length %d", len(b64))
	}
	cases := []struct {
		name    string
		content string
		want    []byte
		err     error
	}{
		{"empty", "  \n", nil, ErrAbsent},
		{"base64 with newline", b64 + "\n", raw, nil},
		{"hex", hex.EncodeToString(raw), raw, nil},
		{"raw text of 32 bytes", "placeholder-master-key-32-bytes!", []byte("placeholder-master-key-32-bytes!"), nil},
		{"too short", "short", nil, ErrMasterShort},
	}
	for _, c := range cases {
		got, err := ParseMaster(c.content)
		if !errors.Is(err, c.err) || string(got) != string(c.want) {
			t.Errorf("%s: %v %x", c.name, err, got)
		}
	}
}
