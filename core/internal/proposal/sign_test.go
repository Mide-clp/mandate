package proposal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
	"github.com/mide-clp/mandate/internal/guard"
	"github.com/mide-clp/mandate/internal/squads"
)

func filingFor(t *testing.T, agent wallet.PublicKey) (*Filing, *wallet.Message, FilingSpec) {
	ms := newKey(t)
	vault, _, _ := squads.VaultAddress(ms, 0)
	inner, err := BuildTransferMessage(guard.Transfer{Vault: vault, Native: true, Amount: 5, Destination: newKey(t)}, MessageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	spec := FilingSpec{Multisig: ms, TransactionIndex: 2, Agent: agent, Inner: inner}
	f, err := BuildFiling(spec)
	if err != nil {
		t.Fatal(err)
	}
	return f, inner, spec
}

func TestSignFilingWithAnInMemorySigner(t *testing.T) {
	s, err := hotkey.NewEphemeral() // stands in for a team's unsealed key
	if err != nil {
		t.Fatal(err)
	}
	f, inner, spec := filingFor(t, s.PublicKey())
	tx, r, err := SignFiling(f, inner, spec, 0, s)
	if err != nil || !r.OK {
		t.Fatal(r, err)
	}
	if tx.Signatures[0].IsZero() || !f.Tx.Signatures[0].IsZero() {
		t.Fatal("signed copy expected, original untouched")
	}
	// Another team's signer cannot sign this filing.
	other, _ := hotkey.NewEphemeral()
	if _, _, err := SignFiling(f, inner, spec, 0, other); !errors.Is(err, ErrSignerNotAgent) {
		t.Fatal(err)
	}
	// A filing changed after it was built is refused before signing.
	f.Tx.Message.Instructions[len(f.Tx.Message.Instructions)-2].Data[len(f.Tx.Message.Instructions[len(f.Tx.Message.Instructions)-2].Data)-2] ^= 1
	if _, r, err := SignFiling(f, inner, spec, 0, s); err == nil || r.OK {
		t.Fatal("tampered filing signed")
	}
}

func writeKey(t *testing.T, dir string, mode os.FileMode) (string, wallet.PublicKey) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	ints := make([]int, len(priv))
	for i, b := range priv {
		ints[i] = int(b)
	}
	b, _ := json.Marshal(ints)
	p := filepath.Join(dir, "agent.json") // a temp dir, never the repo
	if err := os.WriteFile(p, append([]byte("  "), append(b, '\n')...), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	var k wallet.PublicKey
	copy(k[:], pub)
	return p, k
}

func TestLoadAgentKeyFile(t *testing.T) {
	dir := t.TempDir()
	if s, ok, err := LoadAgentKeyFile("   "); s != nil || ok || err != nil {
		t.Fatal("blank path should be absent")
	}
	p, pub := writeKey(t, dir, 0o600)
	s, ok, err := LoadAgentKeyFile(" " + p + "\n")
	if err != nil || !ok || s.PublicKey() != pub {
		t.Fatal(err)
	}
	// Re-read at each use: a replaced key is picked up.
	p2, pub2 := writeKey(t, dir, 0o600)
	if p2 != p {
		t.Fatal("same path expected")
	}
	if s, _, _ := LoadAgentKeyFile(p); s.PublicKey() != pub2 || pub2 == pub {
		t.Fatal("old key served after the file changed")
	}
	// Too open.
	_ = os.Chmod(p, 0o644)
	if _, _, err := LoadAgentKeyFile(p); !errors.Is(err, hotkey.ErrKeyFileMode) {
		t.Fatal(err)
	}
	// Blank file is absent.
	_ = os.WriteFile(p, []byte(" \n"), 0o600)
	_ = os.Chmod(p, 0o600)
	if s, ok, err := LoadAgentKeyFile(p); s != nil || ok || err != nil {
		t.Fatal("blank file should be absent", err)
	}
	// Missing file at a set path is an error.
	if _, _, err := LoadAgentKeyFile(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file accepted")
	}
	t.Setenv(AgentKeyFileEnv, "")
	if _, ok, err := AgentKeyFromEnv(); ok || err != nil {
		t.Fatal("unset env should be absent")
	}
}
