package keystore

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

func master(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func key(t *testing.T) Key {
	t.Helper()
	k, err := DeriveKey(master(t), Info)
	if err != nil {
		t.Fatal(err)
	}
	return k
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

func TestDeriveIsStableAndIDIsEightHex(t *testing.T) {
	m := master(t)
	a, _ := DeriveKey(m, Info)
	b, _ := DeriveKey(m, Info)
	c, _ := DeriveKey(m, "another-info")
	if a.ID() != b.ID() || a.ID() == c.ID() || len(a.ID()) != 8 {
		t.Errorf("ids %s %s %s", a.ID(), b.ID(), c.ID())
	}
	if _, err := DeriveKey([]byte("short"), Info); !errors.Is(err, ErrMasterShort) {
		t.Error("short master accepted")
	}
}

func TestSealOpen(t *testing.T) {
	k := key(t)
	s1, _ := Seal(k, []byte("placeholder plaintext"))
	s2, _ := Seal(k, []byte("placeholder plaintext"))
	if string(s1.Bytes) == string(s2.Bytes) {
		t.Error("nonce is not random")
	}
	tampered := Sealed{KeyID: s1.KeyID, Bytes: append([]byte{}, s1.Bytes...)}
	tampered.Bytes[len(tampered.Bytes)-1] ^= 1
	cases := []struct {
		name string
		k    Key
		s    Sealed
		err  error
	}{
		{"opens", k, s1, nil},
		{"other master", key(t), s1, ErrWrongKey},
		{"tampered", k, tampered, ErrSealed},
		{"relabelled", k, Sealed{KeyID: "00000000", Bytes: s1.Bytes}, ErrWrongKey},
		{"too short", k, Sealed{KeyID: k.ID(), Bytes: []byte{1, 2}}, ErrSealed},
	}
	for _, c := range cases {
		pt, err := Open(c.k, c.s)
		if !errors.Is(err, c.err) || (c.err == nil && string(pt) != "placeholder plaintext") {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func keypairJSON(priv ed25519.PrivateKey) []byte {
	n := make([]int, len(priv))
	for i, b := range priv {
		n[i] = int(b)
	}
	out, _ := json.Marshal(n)
	return out
}

func TestGenerateAndImport(t *testing.T) {
	k := key(t)
	pub, s, err := Generate(k)
	if err != nil || s.KeyID != k.ID() {
		t.Fatal(err)
	}
	a, err := OpenAgent(k, s)
	if err != nil || a.Public() != pub {
		t.Fatalf("open %v %s", err, a.Public())
	}
	pk, _ := wallet.ParsePublicKey(pub)
	if !ed25519.Verify(pk[:], []byte("m"), a.Sign([]byte("m"))) {
		t.Error("signature does not verify")
	}

	gpub, gpriv, _ := ed25519.GenerateKey(rand.Reader)
	good := keypairJSON(gpriv)
	bad := append(ed25519.PrivateKey{}, gpriv...)
	bad[40] ^= 1
	cases := []struct {
		name   string
		secret []byte
		err    error
	}{
		{"keypair", good, nil},
		{"with whitespace", append(append([]byte("\n "), good...), '\n'), nil},
		{"63 numbers", []byte(strings.Replace(string(good), "[", "[", 1)[:0] + "[1,2,3]"), ErrImport},
		{"out of range", []byte(strings.Replace(string(good), "[", "[300,", 1)), ErrImport},
		{"not json", []byte("not-a-keypair"), ErrImport},
		{"public half mismatched", keypairJSON(bad), ErrMismatch},
	}
	for _, c := range cases {
		p, s, err := Import(k, c.secret)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if c.err == nil {
			if p != wallet.Base58Encode(gpub) {
				t.Errorf("%s: pub %s", c.name, p)
			}
			if a, err := OpenAgent(k, s); err != nil || a.Public() != p {
				t.Errorf("%s: reopen %v", c.name, err)
			}
		}
	}
}

func TestSecretNeverPrinted(t *testing.T) {
	k := key(t)
	_, gpriv, _ := ed25519.GenerateKey(rand.Reader)
	secret := keypairJSON(gpriv)
	_, s, err := Import(k, secret)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := OpenAgent(k, s)
	js, _ := json.Marshal(a)
	wrapped, _ := json.Marshal(struct{ Key AgentKey }{a})
	outputs := []string{
		a.String(), fmt.Sprint(a), fmt.Sprintf("%v %+v %#v %s %x %q", a, a, a, a, a, a),
		string(js), string(wrapped), k.String(), fmt.Sprintf("%#v %v", k, k),
	}
	forbidden := []string{
		hex.EncodeToString(gpriv), hex.EncodeToString(gpriv.Seed()),
		base64.StdEncoding.EncodeToString(gpriv), wallet.Base58Encode(gpriv),
		strings.Trim(string(secret), "[]")[:40],
		fmt.Sprint([]byte(gpriv.Seed())),
	}
	for _, o := range outputs {
		for _, f := range forbidden {
			if strings.Contains(o, f) {
				t.Fatalf("the secret appears in %q", o)
			}
		}
	}
	// Errors from bad inputs never quote the input.
	marker := "[1,2,SECRETMARKER"
	_, _, err = Import(k, []byte(marker))
	if err == nil || strings.Contains(err.Error(), "SECRETMARKER") {
		t.Errorf("import error %v", err)
	}
	p := filepath.Join(t.TempDir(), "k")
	os.WriteFile(p, []byte("SECRETMARKER"), 0o600)
	if _, err := MasterKey(p); err == nil || strings.Contains(err.Error(), "SECRETMARKER") {
		t.Errorf("master error %v", err)
	}
}
