//go:build devlive

// devfingerprint is the mainnet dry run of a note's fingerprint: it builds the
// memo transaction for the agent's public key with fingerprint.Unsigned and
// asks a mainnet RPC to simulate it (sigVerify false, replaceRecentBlockhash
// true). Nothing is signed and nothing is sent.
//
//	cd core && MANDATE_KEYS_DIR=/path/to/keys go run -tags devlive ./cmd/devfingerprint
//
// Keys folder: solana_rpc_url (never printed), mandate_agent.json (only its
// public key, the last 32 bytes, is used).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/mandate/internal/fingerprint"
)

func main() {
	dir := os.Getenv("MANDATE_KEYS_DIR")
	read := func(n string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read", n)
			os.Exit(1)
		}
		return b
	}
	var kp []byte
	if err := json.Unmarshal(read("mandate_agent.json"), &kp); err != nil || len(kp) != 64 {
		fmt.Fprintln(os.Stderr, "mandate_agent.json is not a 64-byte keypair")
		os.Exit(1)
	}
	var agent wallet.PublicKey
	copy(agent[:], kp[32:])
	for i := range kp {
		kp[i] = 0
	}
	memo := fingerprint.MemoPrefix + strings.Repeat("ab", 32)
	tx, err := fingerprint.Unsigned(agent, memo, wallet.Hash{}, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
	rpc := wallet.NewClient(strings.TrimSpace(string(read("solana_rpc_url"))), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw := tx.Serialize()
	sim, err := rpc.SimulateTransaction(ctx, raw, wallet.SimOptions{SigVerify: false, ReplaceRecentBlockhash: true})
	if err != nil {
		fmt.Fprintln(os.Stderr, "simulate: the RPC did not answer")
		os.Exit(1)
	}
	s := agent.String()
	fmt.Printf("agent %s…%s, memo %d bytes, transaction %d bytes\n", s[:4], s[len(s)-4:], len(memo), len(raw))
	fmt.Printf("simulation err: %s, units %d\n", strings.TrimSpace(string(sim.Err)), sim.UnitsConsumed)
	for _, l := range sim.Logs {
		fmt.Println("  ", l)
	}
}
