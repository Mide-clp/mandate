// Package hotkey is the only place that loads a hot wallet key and signs with it.
// It is separate from package wallet, so the codec, the RPC client and the inspector have no key code.
// An app builds and simulates unsigned paper orders with package wallet.
// Only the executor links this package. The drills also link it, with keys in memory.
// A key check in each app proves this from the dependency list of each binary.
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

// Signer holds one wallet key.
// The executor loads it one time at start, from the file in MEME_WALLET_KEY_FILE.
// It never loads the key from an environment value.
// The type has no exported field.
// String, GoString, Format and MarshalJSON print only "wallet.Signer(<address>)".
// Thus a log line, a wrapping error or a panic dump cannot show the key.
type Signer struct {
	priv ed25519.PrivateKey
	pub  wallet.PublicKey
}

var _ wallet.TxSigner = (*Signer)(nil)

// ErrKeyFileMode tells that the group or others can read the key file.
var ErrKeyFileMode = errors.New("wallet key file must be mode 600 or stricter")

// Load reads the key file: the JSON array of 64 bytes that solana-keygen writes.
// The array is the seed, then the public half.
// It refuses a file with wider access than mode 600.
// It refuses a key whose public half does not match its seed.
// It refuses all other formats.
// Errors never show the content of the file.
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

// NewEphemeral makes a key in memory and never writes it.
// The tests use it, and so does the drill wallet, which never gets funds.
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

// PublicKey is the address of the wallet.
func (s *Signer) PublicKey() wallet.PublicKey { return s.pub }

// SelfCheck signs and verifies a fixed message, to show that the key is complete.
func (s *Signer) SelfCheck() error {
	msg := []byte("meme-executor self check")
	if !ed25519.Verify(ed25519.PublicKey(s.pub[:]), msg, ed25519.Sign(s.priv, msg)) {
		return errors.New("wallet key: self check failed")
	}
	return nil
}

// SignTransaction signs the message into the slot of this signer in the required signers.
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

// String prints only the address.
func (s Signer) String() string { return s.redacted() }

// GoString prints only the address (%#v).
func (s Signer) GoString() string { return s.redacted() }

// Format prints only the address, for all verbs.
func (s Signer) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.redacted()) }

// MarshalJSON writes only the address.
func (s Signer) MarshalJSON() ([]byte, error) { return json.Marshal(s.redacted()) }

// MarshalText writes only the address.
func (s Signer) MarshalText() ([]byte, error) { return []byte(s.redacted()), nil }
