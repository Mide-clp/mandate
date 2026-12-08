// Package keys reads the service's secrets. Each secret is the environment
// variable MANDATE_NAME (a value pasted into .env; the CoinGecko, Solana RPC and
// Gemini keys also under their plain names, COINGECKO_API_KEY and so on) or, when that is empty, a
// one-value file (named by NAME_FILE, else its usual name in the keys folder
// MANDATE_KEYS_DIR). A file is re-read at every use, because the operator may paste a value in
// while the service runs; surrounding whitespace is trimmed and an empty file
// counts as absent. No function here returns a secret inside an error.
package keys

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Names of the secrets, without the MANDATE_ prefix.
const (
	CoinGecko = "COINGECKO_API_KEY"
	SolanaRPC = "SOLANA_RPC_URL"
	Gemini    = "GEMINI_API_KEY"
	Master    = "MASTER_KEY"
	Console   = "CONSOLE_TOKEN" // the service operator's admin access
	Internal  = "INTERNAL_TOKEN"
	Research  = "RESEARCH_TOKEN" // the research engine's write token (internal/research)
	// Admin is the operator's token for the admin API (curl only): its
	// variable or its file, never made by the app.
	Admin = "ADMIN_TOKEN"
)

// plain are the keys also read under their plain names (COINGECKO_API_KEY,
// after MANDATE_COINGECKO_API_KEY), the names the other apps use.
var plain = map[string]bool{CoinGecko: true, SolanaRPC: true, Gemini: true}

// ErrAbsent means the secret is not set, or its file is empty.
var ErrAbsent = errors.New("not set")

func env(name string) string { return os.Getenv("MANDATE_" + name) }

// FileNames are the secrets' file names in the keys folder (the names the
// README tells a developer to use).
var FileNames = map[string]string{
	CoinGecko: "coingecko_api_key",
	SolanaRPC: "solana_rpc_url",
	Gemini:    "gemini_api_key",
	Master:    "mandate_master_key",
	Console:   "mandate_console_token",
	Internal:  "internal_token",
	Research:  "research_core_token",
	Admin:     "mandate_admin_token",
}

// FileValue is a secret read from its file only (no variable), trimmed;
// "" when the file is missing or empty.
func FileValue(name string) string {
	p := Path(name)
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Dir is the keys folder, or "".
func Dir() string {
	if d := strings.TrimSpace(os.Getenv("MANDATE_KEYS_DIR")); d != "" {
		return d
	}
	return strings.TrimSpace(os.Getenv("KEYS_DIR")) // the platform's name (datadir.KeysDir)
}

// Path is the file a secret is read from, or "": NAME_FILE when set, else
// its file in the keys folder.
func Path(name string) string {
	if p := strings.TrimSpace(env(name + "_FILE")); p != "" {
		return p
	}
	if d, f := Dir(), FileNames[name]; d != "" && f != "" {
		return filepath.Join(d, f)
	}
	return ""
}

// Ensure makes a secret the app can make for itself: when it has no value
// (no file content, no variable), 32 random bytes are written as hex to its
// file with mode 0600. It never overwrites a value. It reports whether it
// made one.
func Ensure(name string) (bool, error) {
	if Has(name) {
		return false, nil
	}
	p := Path(name)
	if p == "" {
		return false, errors.New("no file is configured for " + name)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return false, errors.New("the folder for " + name + " could not be made")
	}
	// O_EXCL, unless the file exists empty: never replace a value.
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		if Has(name) {
			return false, nil
		}
		f, err = os.OpenFile(p, os.O_WRONLY|os.O_TRUNC, 0o600)
	}
	if err != nil {
		return false, errors.New("the file for " + name + " could not be written")
	}
	defer f.Close()
	if _, err := f.WriteString(hex.EncodeToString(b) + "\n"); err != nil {
		return false, errors.New("the file for " + name + " could not be written")
	}
	return true, nil
}

// Get returns the secret's current value, trimmed: the variable when it is
// set, else the file. An empty variable or a missing or empty file counts as
// absent; both absent is ErrAbsent.
func Get(name string) (string, error) {
	if v := strings.TrimSpace(env(name)); v != "" {
		return v, nil
	}
	if plain[name] {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v, nil
		}
	}
	if p := Path(name); p != "" {
		b, err := os.ReadFile(p)
		if err == nil {
			if v := strings.TrimSpace(string(b)); v != "" {
				return v, nil
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("the file for " + name + " could not be read")
		}
	}
	return "", ErrAbsent
}

// Has reports whether the secret currently has a value.
func Has(name string) bool {
	_, err := Get(name)
	return err == nil
}

// Value returns the secret or "".
func Value(name string) string {
	v, _ := Get(name)
	return v
}
