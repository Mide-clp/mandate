// Package keys reads the service's secrets. Each secret is a one-value file
// (mounted as NAME_FILE) or, failing that, an environment variable NAME. A
// file is re-read at every use, because the operator may paste a value in
// while the service runs; surrounding whitespace is trimmed and an empty file
// counts as absent. No function here returns a secret inside an error.
package keys

import (
	"errors"
	"os"
	"strings"
)

// Names of the secrets, without the MANDATE_ prefix.
const (
	CoinGecko = "COINGECKO_API_KEY"
	SolanaRPC = "SOLANA_RPC_URL"
	Gemini    = "GEMINI_API_KEY"
	Master    = "MASTER_KEY"
	AgentKey  = "AGENT_KEY"     // the demo team's keypair JSON (test only)
	Multisig  = "MULTISIG"      // the demo team's multisig address
	Console   = "CONSOLE_TOKEN" // the service operator's admin access
	Internal  = "INTERNAL_TOKEN"
)

// ErrAbsent means the secret is not set, or its file is empty.
var ErrAbsent = errors.New("not set")

func env(name string) string { return os.Getenv("MANDATE_" + name) }

// Path is the file a secret is read from, or "".
func Path(name string) string { return strings.TrimSpace(env(name + "_FILE")) }

// Get returns the secret's current value, trimmed. A missing or empty file
// falls back to the environment variable; both empty is ErrAbsent.
func Get(name string) (string, error) {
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
	if v := strings.TrimSpace(env(name)); v != "" {
		return v, nil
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
