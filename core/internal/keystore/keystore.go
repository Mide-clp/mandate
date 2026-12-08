// Package keystore reads the service's master key: hex, base64 or raw
// text of at least 32 bytes. Mandate holds no Solana key; the master key
// only derives the key that hashes visitors' addresses for the daily
// limits. It never appears in an error.
package keystore

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// MinMasterBytes is the shortest master key accepted.
const MinMasterBytes = 32

// The errors. Each is a plain sentence and none carries key material.
var (
	ErrAbsent      = errors.New("the master key is not set")
	ErrMasterShort = errors.New("the master key is shorter than 32 bytes in base64, hex or raw form")
)

// ParseMaster decodes a master key value, trimming surrounding whitespace.
// The value may be hex, base64 (standard or URL, padded or not), or raw
// text, and must give at least 32 bytes.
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
