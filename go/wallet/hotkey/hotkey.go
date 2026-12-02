// Package hotkey is the one place a hot wallet key is loaded and used to
// sign (the MW brief 5.2). It is split from package wallet so that the
// codec, the RPC client and the inspector carry no key code: meme-core
// builds and simulates paper orders unsigned with package wallet, and only
// the executor (and the drills, with in-memory keys) links this package.
// meme/scripts/key-check proves it from every binary's dependency list.
package hotkey

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"io"
	"os"
	"strings"
)

// Signer holds one wallet key (the brief 5.2). It is loaded once at the
// executor's start from the file MEME_WALLET_KEY_FILE names, never from an
// environment value. The type has no exported field; String, GoString,
// Format and MarshalJSON print only "wallet.Signer(<address>)", so a log
// line, an error wrapping it or a panic dump cannot carry the key.
type Signer struct {
	priv ed25519.PrivateKey
	pub  wallet.PublicKey
}

var _ wallet.TxSigner = (*Signer)(nil)

// ErrKeyFileMode is returned for a key file readable by group or others.
var ErrKeyFileMode = errors.New("wallet key file must be mode 600 or stricter")

// Load reads the key file: the JSON array of 64 bytes solana-keygen
// writes (seed then public half). It refuses a file wider than mode 600, a
// key whose public half does not match its seed, and any other format.
// Errors never quote the file's content.
func Load(path string) (*Signer, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("wallet key file: %w", err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%w (it is %o)", ErrKeyFileMode, st.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("wallet key file: %w", err)
	}
	defer zero(b)
	return parseKey(b)
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func parseKey(b []byte) (*Signer, error) {
	s := strings.TrimSpace(string(b))
	if !strings.HasPrefix(s, "[") {
		return nil, errors.New("wallet key file: not a solana-keygen JSON array")
	}
	var ints []int
	if err := json.Unmarshal([]byte(s), &ints); err != nil {
		return nil, errors.New("wallet key file: not a JSON array of bytes")
	}
	if len(ints) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("wallet key file: %d bytes, want 64", len(ints))
	}
	raw := make([]byte, ed25519.PrivateKeySize)
	for i, v := range ints {
		if v < 0 || v > 255 {
			return nil, errors.New("wallet key file: a byte is out of range")
		}
		raw[i] = byte(v)
		ints[i] = 0
	}
	priv := ed25519.NewKeyFromSeed(raw[:ed25519.SeedSize])
	if !bytes.Equal(priv[32:], raw[32:]) {
		zero(raw)
		zero(priv)
		return nil, errors.New("wallet key file: the public half does not match the seed")
	}
	zero(raw)
	sg := &Signer{priv: priv}
	copy(sg.pub[:], priv[32:])
	return sg, nil
}

// NewEphemeral makes a key in memory that is never written anywhere:
// for the tests and the drill stack's never funded wallet.
func NewEphemeral() (*Signer, error) { return newSignerFrom(rand.Reader) }

func newSignerFrom(r io.Reader) (*Signer, error) {
	_, priv, err := ed25519.GenerateKey(r)
	if err != nil {
		return nil, err
	}
	sg := &Signer{priv: priv}
	copy(sg.pub[:], priv[32:])
	return sg, nil
}

// PublicKey is the wallet's address.
func (s *Signer) PublicKey() wallet.PublicKey { return s.pub }

// SelfCheck signs and verifies a fixed message: the key is whole.
func (s *Signer) SelfCheck() error {
	msg := []byte("meme-executor self check")
	if !ed25519.Verify(ed25519.PublicKey(s.pub[:]), msg, ed25519.Sign(s.priv, msg)) {
		return errors.New("wallet key: self check failed")
	}
	return nil
}

// SignTransaction signs the message into the signer's slot among the
// required signers.
func (s *Signer) SignTransaction(tx *wallet.Transaction) (wallet.Signature, error) {
	i := tx.Message.SignerIndex(s.pub)
	if i < 0 {
		return wallet.Signature{}, errors.New("sign: the wallet is not a required signer of this transaction")
	}
	need := int(tx.Message.Header.NumRequiredSignatures)
	for len(tx.Signatures) < need {
		tx.Signatures = append(tx.Signatures, wallet.Signature{})
	}
	var sig wallet.Signature
	copy(sig[:], ed25519.Sign(s.priv, tx.Message.Serialize()))
	tx.Signatures[i] = sig
	return sig, nil
}

func (s Signer) redacted() string { return "wallet.Signer(" + s.pub.String() + ")" }

// String prints the address only.
func (s Signer) String() string { return s.redacted() }

// GoString prints the address only (%#v).
func (s Signer) GoString() string { return s.redacted() }

// Format prints the address only, for every verb.
func (s Signer) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.redacted()) }

// MarshalJSON writes the address only.
func (s Signer) MarshalJSON() ([]byte, error) { return json.Marshal(s.redacted()) }

// MarshalText writes the address only.
func (s Signer) MarshalText() ([]byte, error) { return []byte(s.redacted()), nil }
