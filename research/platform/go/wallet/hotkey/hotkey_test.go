package hotkey

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/platform/go/wallet"
)

func writeKey(t *testing.T, dir string, priv ed25519.PrivateKey, mode os.FileMode) string {
	t.Helper()
	ints := make([]int, len(priv))
	for i, b := range priv {
		ints[i] = int(b)
	}
	js, _ := json.Marshal(ints)
	p := filepath.Join(dir, "meme_wallet_key")
	if err := os.WriteFile(p, js, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestSignerLoadAndNeverPrints: the key loads from a mode 600 solana-keygen
// file only, its public half must match, and no way of printing it carries
// the seed or the secret key in any encoding the tests know.
func TestSignerLoadAndNeverPrints(t *testing.T) {
	dir := t.TempDir() // removed after the test
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	p := writeKey(t, dir, priv, 0o644)
	if _, err := Load(p); !errors.Is(err, ErrKeyFileMode) {
		t.Fatalf("mode 644 accepted: %v", err)
	}
	p = writeKey(t, dir, priv, 0o600)
	sg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := sg.SelfCheck(); err != nil {
		t.Fatal(err)
	}
	var want wallet.PublicKey
	copy(want[:], priv[32:])
	if sg.PublicKey() != want {
		t.Fatal("public key")
	}
	bad := append(ed25519.PrivateKey(nil), priv...)
	bad[40] ^= 1
	p2 := writeKey(t, t.TempDir(), bad, 0o600)
	if _, err := Load(p2); err == nil || strings.Contains(err.Error(), "[") {
		t.Fatalf("mismatched public half: %v", err)
	}
	if err := os.WriteFile(p2, []byte(wallet.Base58Encode(priv)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p2); err == nil || strings.Contains(err.Error(), wallet.Base58Encode(priv)) {
		t.Fatalf("base58 key file: %v", err)
	}

	secrets := []string{wallet.Base58Encode(priv), wallet.Base58Encode(priv[:32]), base64.StdEncoding.EncodeToString(priv),
		base64.StdEncoding.EncodeToString(priv[:32]), fmt.Sprintf("%x", priv[:32]), fmt.Sprint([]byte(priv[:32]))[1:20],
		fmt.Sprintf("%d", priv[0:4])}
	type holder struct {
		S  *Signer
		V  Signer
		Ix interface{}
	}
	h := holder{S: sg, V: *sg, Ix: sg}
	outs := []string{fmt.Sprint(sg), fmt.Sprintf("%v", sg), fmt.Sprintf("%+v", sg), fmt.Sprintf("%#v", sg), fmt.Sprintf("%s", sg),
		fmt.Sprintf("%x", sg), fmt.Sprintf("%v", *sg), fmt.Sprintf("%+v", *sg), fmt.Sprintf("%#v", *sg), fmt.Sprintf("%+v", h),
		fmt.Sprintf("%#v", h), fmt.Errorf("wrapped: %v", sg).Error()}
	js, _ := json.Marshal(h)
	outs = append(outs, string(js))
	for i, o := range outs {
		if !strings.Contains(o, "wallet.Signer(") {
			t.Errorf("output %d does not show the redacted form: %q", i, o)
		}
		for _, s := range secrets {
			if s != "" && strings.Contains(o, s) {
				t.Fatalf("output %d carries key material", i)
			}
		}
	}
}

func TestSignAndVerify(t *testing.T) {
	sg, err := NewEphemeral()
	if err != nil {
		t.Fatal(err)
	}
	w := sg.PublicKey()
	tx, err := wallet.Compile(w, []wallet.Instruction{wallet.SystemTransfer(w, w, 1)}, wallet.Hash{1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sg.SignTransaction(tx); err != nil {
		t.Fatal(err)
	}
	if err := wallet.Verify(tx); err != nil {
		t.Fatal(err)
	}
	other, _ := NewEphemeral()
	if _, err := other.SignTransaction(tx); err == nil {
		t.Fatal("signed a transaction it is not a signer of")
	}
}
