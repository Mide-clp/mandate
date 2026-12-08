// Package datadir gives the one host folder where an app keeps its data on disk.
// The containers bind-mount this folder.
// Thus the data stays after `docker compose down -v`, rebuilds and upgrades.
// A backup is a copy of this folder, plus pg_dump.
// DATA_DIR names the folder. The default is ./data, which git ignores.
// KEYS_DIR names the keys folder. The default is $DATA_DIR/keys.
// No path outside the repo is necessary.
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

// Dir returns DATA_DIR. The default is "data", relative to the working directory.
func Dir() string {
	if d := strings.TrimSpace(os.Getenv("DATA_DIR")); d != "" {
		return d
	}
	return "data"
}

// KeysDir returns KEYS_DIR. The default is Dir()/keys.
func KeysDir() string {
	if d := strings.TrimSpace(os.Getenv("KEYS_DIR")); d != "" {
		return d
	}
	return filepath.Join(Dir(), "keys")
}

// Path joins elem under Dir().
func Path(elem ...string) string { return filepath.Join(append([]string{Dir()}, elem...)...) }

// Ensure makes the folder elem under Dir() and returns its path.
// Only the owner can read the folder.
func Ensure(elem ...string) (string, error) {
	p := Path(elem...)
	if err := os.MkdirAll(p, 0o700); err != nil {
		return "", fmt.Errorf("data folder %s: %w", p, err)
	}
	return p, nil
}

// ErrEmptyKeyFile tells that a key file exists but is empty.
// An empty file shows that a person will put a value in it, so the app never writes to it.
// The app runs without the key and reads the file again at the next use.
var ErrEmptyKeyFile = errors.New("key file is empty")

// CreateExclusive writes b to a new file at path with mode 600.
// It fails if the file exists.
// It makes the parent folder with owner-only access.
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

// EnsureSecret returns the secret in path.
// On first start it makes the secret: n random bytes, base64 on one line, mode 600.
// It then logs one line with the file name. It never logs the value.
// For an empty file, it does not change the file and returns ErrEmptyKeyFile.
// It removes whitespace at the start and end of the value.
// If the value is valid base64 of n bytes, it returns the decoded bytes.
// Otherwise it returns the value as written, because a person put it there.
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
