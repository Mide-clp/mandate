// Package keystore seals each team's agent key at rest. A 32-byte key is
// derived from the service's master key with HKDF-SHA256 (info
// "mandate-agent-key-v1"); an agent key's 64-byte secret is sealed with
// AES-256-GCM under it, with a random nonce, and labelled with a key id
// (the first 8 hex characters of the sha256 of the derived key) so a sealed
// key names the master key it needs.
//
// The master key is read from its file at each use, so the operator can
// replace it while the service runs. The secret never appears in an error,
// a String, a %v or a JSON output: AgentKey prints only its public key.
//
// New for Mandate (no harness source). Standard library only, plus the
// platform's base58 encoding.
package keystore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

// Info is the HKDF info string for agent keys.
const Info = "mandate-agent-key-v1"

// MinMasterBytes is the shortest master key accepted.
const MinMasterBytes = 32

const nonceSize = 12

// The errors. Each is a plain sentence and none carries key material.
var (
	ErrAbsent      = errors.New("the master key is not set: its file is missing or empty")
	ErrMasterShort = errors.New("the master key is shorter than 32 bytes in base64, hex or raw form")
	ErrWrongKey    = errors.New("the sealed key was sealed under a different master key")
	ErrSealed      = errors.New("the sealed key could not be opened: it is damaged or the master key is wrong")
	ErrImport      = errors.New("the key could not be imported: it must be a Solana keypair, a JSON array of 64 numbers from 0 to 255")
	ErrMismatch    = errors.New("the key could not be imported: its second half is not the public key of its first half")
)

// MasterKey reads the master key from its file, trimming surrounding
// whitespace. The value may be hex, base64 (standard or URL, padded or not),
// or raw text, and must give at least 32 bytes.
func MasterKey(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrAbsent
		}
		return nil, fmt.Errorf("the master key file could not be read (%s)", describe(err))
	}
	return ParseMaster(string(b))
}

// ParseMaster decodes a master key value as MasterKey does.
func ParseMaster(v string) ([]byte, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, ErrAbsent
	}
	// Hex first: 64 hex characters are also valid base64.
	if b, err := hex.DecodeString(v); err == nil && len(b) >= MinMasterBytes {
		return b, nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(v); err == nil && len(b) >= MinMasterBytes {
			return b, nil
		}
	}
	if len(v) >= MinMasterBytes {
		return []byte(v), nil
	}
	return nil, ErrMasterShort
}

// describe names a file problem without the path's contents.
func describe(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "permission denied"
	default:
		return "the file is not readable"
	}
}

// Key is a derived sealing key.
type Key struct {
	b  []byte
	id string
}

// DeriveKey derives the 32-byte sealing key from the master key.
func DeriveKey(master []byte, info string) (Key, error) {
	if len(master) < MinMasterBytes {
		return Key{}, ErrMasterShort
	}
	b, err := hkdf.Key(sha256.New, master, nil, info, 32)
	if err != nil {
		return Key{}, errors.New("the sealing key could not be derived")
	}
	sum := sha256.Sum256(b)
	return Key{b: b, id: hex.EncodeToString(sum[:])[:8]}, nil
}

// ID is the key id: the first 8 hex characters of the sha256 of the key.
func (k Key) ID() string { return k.id }

// String prints only the key id.
func (k Key) String() string { return "sealing key " + k.id }

// GoString prints only the key id.
func (k Key) GoString() string { return k.String() }

// Sealed is a sealed secret: the key id it needs and nonce || ciphertext.
type Sealed struct {
	KeyID string `json:"key_id"`
	Bytes []byte `json:"sealed"`
}

func (k Key) aead() (cipher.AEAD, error) {
	if len(k.b) != 32 {
		return nil, errors.New("the sealing key is not set")
	}
	blk, err := aes.NewCipher(k.b)
	if err != nil {
		return nil, errors.New("the sealing key is not usable")
	}
	return cipher.NewGCM(blk)
}

// Seal seals plaintext under k with a random nonce. The key id is bound as
// additional data, so a sealed value cannot be relabelled.
func Seal(k Key, plaintext []byte) (Sealed, error) {
	g, err := k.aead()
	if err != nil {
		return Sealed{}, err
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return Sealed{}, errors.New("no random nonce could be made")
	}
	out := g.Seal(nonce, nonce, plaintext, []byte(Info+"|"+k.id))
	return Sealed{KeyID: k.id, Bytes: out}, nil
}

// Open opens a sealed value under k.
func Open(k Key, s Sealed) ([]byte, error) {
	if s.KeyID != k.id {
		return nil, ErrWrongKey
	}
	g, err := k.aead()
	if err != nil {
		return nil, err
	}
	if len(s.Bytes) < nonceSize+g.Overhead() {
		return nil, ErrSealed
	}
	pt, err := g.Open(nil, s.Bytes[:nonceSize], s.Bytes[nonceSize:], []byte(Info+"|"+k.id))
	if err != nil {
		return nil, ErrSealed
	}
	return pt, nil
}

// AgentKey is an opened agent key. It prints, logs and marshals as its
// public key only.
type AgentKey struct {
	priv ed25519.PrivateKey
}

// Public is the base58 public key.
func (a AgentKey) Public() string {
	if len(a.priv) != ed25519.PrivateKeySize {
		return ""
	}
	return wallet.Base58Encode(a.priv.Public().(ed25519.PublicKey))
}

// Sign signs a message with the agent key.
func (a AgentKey) Sign(msg []byte) []byte {
	if len(a.priv) != ed25519.PrivateKeySize {
		return nil
	}
	return ed25519.Sign(a.priv, msg)
}

// String prints the public key only.
func (a AgentKey) String() string { return "agent key " + a.Public() }

// GoString prints the public key only.
func (a AgentKey) GoString() string { return a.String() }

// Format prints the public key only, whatever the verb.
func (a AgentKey) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(a.String())) }

// MarshalJSON writes the public key only.
func (a AgentKey) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"public_key": a.Public()})
}

// Generate makes a new ed25519 keypair and returns its base58 public key
// and the sealed 64-byte secret.
func Generate(k Key) (string, Sealed, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", Sealed{}, errors.New("no new key could be made")
	}
	s, err := Seal(k, priv)
	clear(priv)
	if err != nil {
		return "", Sealed{}, err
	}
	return wallet.Base58Encode(pub), s, nil
}

// Import accepts a Solana keypair file's contents (a JSON array of 64
// numbers: the 32-byte seed then the public key), checks that the public
// key belongs to the seed, and returns the base58 public key and the sealed
// secret.
func Import(k Key, secret []byte) (string, Sealed, error) {
	priv, err := parseKeypair(secret)
	if err != nil {
		return "", Sealed{}, err
	}
	defer clear(priv)
	s, err := Seal(k, priv)
	if err != nil {
		return "", Sealed{}, err
	}
	return wallet.Base58Encode(priv.Public().(ed25519.PublicKey)), s, nil
}

// parseKeypair reads the JSON array without letting a parser's message,
// which can quote the input, reach an error.
func parseKeypair(secret []byte) (ed25519.PrivateKey, error) {
	var nums []int
	if json.Unmarshal(bytes.TrimSpace(secret), &nums) != nil || len(nums) != ed25519.PrivateKeySize {
		return nil, ErrImport
	}
	b := make([]byte, ed25519.PrivateKeySize)
	for i, n := range nums {
		if n < 0 || n > 255 {
			clear(b)
			return nil, ErrImport
		}
		b[i] = byte(n)
	}
	clear(nums)
	priv := ed25519.NewKeyFromSeed(b[:ed25519.SeedSize])
	ok := bytes.Equal(priv[ed25519.SeedSize:], b[ed25519.SeedSize:])
	clear(b)
	if !ok {
		clear(priv)
		return nil, ErrMismatch
	}
	return priv, nil
}

// OpenAgent opens a sealed agent key.
func OpenAgent(k Key, s Sealed) (AgentKey, error) {
	b, err := Open(k, s)
	if err != nil {
		return AgentKey{}, err
	}
	if len(b) != ed25519.PrivateKeySize {
		clear(b)
		return AgentKey{}, ErrSealed
	}
	return AgentKey{priv: ed25519.PrivateKey(b)}, nil
}
