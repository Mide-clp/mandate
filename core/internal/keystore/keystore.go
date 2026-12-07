// Package keystore reads the service's master key: hex, base64 or raw
// text of at least 32 bytes. Mandate holds no Solana key; the master key
// only derives the key that hashes visitors' addresses for the daily
// limits. It is read from its file at each use, so the operator can replace
// it while the service runs, and it never appears in an error.
package keystore

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// MinMasterBytes is the shortest master key accepted.
const MinMasterBytes = 32

// The errors. Each is a plain sentence and none carries key material.
var (
	ErrAbsent      = errors.New("the master key is not set: its file is missing or empty")
	ErrMasterShort = errors.New("the master key is shorter than 32 bytes in base64, hex or raw form")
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
