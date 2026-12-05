package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/keys"
)

// setupKeys are the keys the setup screen lists, in its words: the three
// Mandate cannot run without, then the optional agent key.
var setupKeys = []struct {
	name, title, does, what string
	optional                bool
}{
	{keys.SolanaRPC, "Solana connection", "Reads wallets, Squads and their balances.", "The address of your Solana connection", false},
	{keys.CoinGecko, "CoinGecko key", "Prices, pools and holders for every coin.", "Your CoinGecko key", false},
	{keys.Gemini, "Gemini key", "Writes the notes. Code checks every number in them.", "Your Gemini key", false},
	{keys.AgentKey, "The agent's key", "Only for teams that want fixes proposed in their Squads. It can propose and nothing else.", "A new Solana key for the agent, as a key file", true},
}

// missingKeys lists the file names of the required keys that have no value,
// read now.
func missingKeys() []string {
	var out []string
	for _, k := range setupKeys {
		if !k.optional && !keys.Has(k.name) {
			out = append(out, keys.FileNames[k.name])
		}
	}
	return out
}

// setupMode is GET /api/mode while a required key is missing.
func setupMode() api.Mode {
	var ks []api.SetupKey
	for _, k := range setupKeys {
		st := "missing"
		if keys.Has(k.name) {
			st = "added"
		}
		ks = append(ks, api.SetupKey{File: keys.FileNames[k.name], Name: k.title, Does: k.does, What: k.what, Optional: k.optional, State: st})
	}
	return api.Mode{Mode: "setup", Network: "none", Reason: app.Name + " needs its keys before it can start.",
		Setup: &api.SetupMode{Keys: ks, Where: "data/keys", CheckedAt: time.Now().UTC().Truncate(time.Second)}}
}

// waitForKeys serves the setup screen while a required key is missing,
// checking the keys folder every 2 seconds (so "Check again" finds a key
// added a moment ago), and returns true once every
// key is there (false when the server is stopping). It reads nothing from
// Solana or CoinGecko, and the healthcheck's GET /api/mode answers 200.
func waitForKeys(ctx context.Context) bool {
	missing := missingKeys()
	if len(missing) == 0 {
		return true
	}
	log.Printf("%s: waiting for keys in the keys folder: %s", app.Name, strings.Join(missing, ", "))
	addr := env("ADDR", ":8803")
	hs := &http.Server{Addr: addr, Handler: api.SetupHandler(env("WEB_DIR", "/app/web"), setupMode), ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- hs.ListenAndServe() }()
	stop := func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			stop()
			return false
		case err := <-done:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatalf("%s: %v", app.Name, err)
			}
			return false
		case <-t.C:
			if len(missingKeys()) == 0 {
				stop()
				log.Printf("%s: every key is there; starting", app.Name)
				return true
			}
		}
	}
}
