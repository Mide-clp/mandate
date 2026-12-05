package proposal

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
	"github.com/mide-clp/mandate/internal/guard"
)

// Signer signs a filing for one team's agent key. It is the platform's
// wallet.TxSigner: the core passes a per-team signer it opened from the
// sealed key in the database, or the file signer below. The
// proposal package never loads a key on its own.
type Signer = wallet.TxSigner

// ErrSignerNotAgent is returned when the signer is not the filing's agent.
var ErrSignerNotAgent = errors.New("proposal: the signer is not the filing's agent key")

// SignFiling signs the filing only if the outer check passes on the exact
// transaction about to be signed and the signer is the agent the filing
// names. It returns a signed copy; f is not changed. The check result is
// returned either way, for guard_result.
func SignFiling(f *Filing, inner *wallet.Message, spec FilingSpec, maxComputeUnitPrice uint64, s Signer) (*wallet.Transaction, guard.Result, error) {
	if f == nil || f.Tx == nil || s == nil {
		return nil, guard.Result{}, errors.New("proposal: nothing to sign")
	}
	if s.PublicKey() != spec.Agent {
		return nil, guard.Result{}, ErrSignerNotAgent
	}
	// Work on a decoded copy of the wire bytes, so what is checked is what
	// is signed.
	tx, err := wallet.DecodeTransaction(f.Tx.Serialize())
	if err != nil {
		return nil, guard.Result{}, err
	}
	r := guard.CheckOuter(tx, inner, spec.GuardFiling(maxComputeUnitPrice))
	if !r.OK {
		return nil, r, fmt.Errorf("proposal: outer check refused: %s", r.Reason)
	}
	if _, err := s.SignTransaction(tx); err != nil {
		return nil, r, err
	}
	if err := wallet.Verify(tx); err != nil {
		return nil, r, err
	}
	return tx, r, nil
}

// AgentKeyFileEnv names the agent's key file (a solana-keygen JSON array),
// used for note fingerprints. Teams' keys are sealed in the database.
const AgentKeyFileEnv = "MANDATE_AGENT_KEY_FILE"

// LoadAgentKeyFile reads the key file now (call it at each use, so a
// replaced or removed file takes effect without a restart). A blank path or
// a blank file is absent (ok false, no error). A file readable by group or
// others is refused, as hotkey.Load does; a missing file at a set path is
// an error.
func LoadAgentKeyFile(path string) (*hotkey.Signer, bool, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, false, nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, false, fmt.Errorf("agent key file: %w", err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, false, fmt.Errorf("%w (it is %o)", hotkey.ErrKeyFileMode, st.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("agent key file: %w", err)
	}
	blank := len(bytes.TrimSpace(b)) == 0
	for i := range b {
		b[i] = 0
	}
	if blank {
		return nil, false, nil
	}
	s, err := hotkey.Load(path) // checks the mode again, parses, zeroes its copy
	if err != nil {
		return nil, false, err
	}
	return s, true, nil
}

// AgentKeyFromEnv is LoadAgentKeyFile on MANDATE_AGENT_KEY_FILE.
func AgentKeyFromEnv() (*hotkey.Signer, bool, error) {
	return LoadAgentKeyFile(os.Getenv(AgentKeyFileEnv))
}
