// Package datadir is where an app keeps everything that matters on disk:
// one host folder, bind-mounted into the containers, so data survives
// `docker compose down -v`, rebuilds and upgrades, and a backup is a copy of
// one folder (plus pg_dump). DATA_DIR names it (default ./data, gitignored);
// KEYS_DIR names the keys folder (default $DATA_DIR/keys). Nothing here
// assumes a path outside the repo.
package datadir

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Dir is DATA_DIR, or "data" (relative to the working directory).
func Dir() string {
	if d := strings.TrimSpace(os.Getenv("DATA_DIR")); d != "" {
		return d
	}
	return "data"
}

// KeysDir is KEYS_DIR, or Dir()/keys.
func KeysDir() string {
	if d := strings.TrimSpace(os.Getenv("KEYS_DIR")); d != "" {
		return d
	}
	return filepath.Join(Dir(), "keys")
}

// Path joins elem under Dir().
func Path(elem ...string) string { return filepath.Join(append([]string{Dir()}, elem...)...) }

// Ensure creates the folder elem under Dir() (owner only) and returns it.
func Ensure(elem ...string) (string, error) {
	p := Path(elem...)
	if err := os.MkdirAll(p, 0o700); err != nil {
		return "", fmt.Errorf("data folder %s: %w", p, err)
	}
	return p, nil
}

// ErrEmptyKeyFile is a key file that exists but is empty: someone is about
// to put a value in it, so it is never overwritten. The app runs as if the
// key were absent and reads the file again at the next use.
var ErrEmptyKeyFile = errors.New("key file is empty")

// CreateExclusive writes b to a new file at path with mode 600, failing if
// the file exists; the parent folder is created owner-only.
func CreateExclusive(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// EnsureSecret returns the secret in path, creating it on first start: n
// random bytes, written base64 on one line, mode 600. Creating it logs one
// line naming the file, never the value. A file that exists but is empty is
// left alone and ErrEmptyKeyFile returned. Surrounding whitespace is
// trimmed; the value is decoded from base64 when it is valid base64 of n
// bytes, otherwise returned as written (a value someone put there).
func EnsureSecret(path string, n int, log *slog.Logger) ([]byte, bool, error) {
	if log == nil {
		log = slog.Default()
	}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		v := strings.TrimSpace(string(b))
		if v == "" {
			return nil, false, ErrEmptyKeyFile
		}
		if raw, derr := base64.StdEncoding.DecodeString(v); derr == nil && len(raw) == n {
			return raw, false, nil
		}
		return []byte(v), false, nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, false, fmt.Errorf("key file %s: %w", filepath.Base(path), err)
	}
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return nil, false, err
	}
	if err := CreateExclusive(path, []byte(base64.StdEncoding.EncodeToString(raw)+"\n")); err != nil {
		if errors.Is(err, fs.ErrExist) { // another process made it first
			return EnsureSecret(path, n, log)
		}
		return nil, false, fmt.Errorf("key file %s: %w", filepath.Base(path), err)
	}
	log.Info("created a new secret key on first start", "file", filepath.Base(path))
	return raw, true, nil
}
