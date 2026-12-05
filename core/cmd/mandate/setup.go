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

// requiredKeys are the keys Mandate cannot run without, with what each is
// for, in the words of the setup screen.
var requiredKeys = []struct{ name, what string }{
	{keys.CoinGecko, "CoinGecko Pro API key: prices, markets and pools"},
	{keys.SolanaRPC, "Solana mainnet RPC URL: wallets, Squads and fingerprints"},
	{keys.Gemini, "Gemini API key: writes the notes"},
}

// missingKeys lists the required keys that have no value, read now.
func missingKeys() []api.SetupKey {
	var out []api.SetupKey
	for _, k := range requiredKeys {
		if !keys.Has(k.name) {
			out = append(out, api.SetupKey{File: keys.FileNames[k.name], What: k.what})
		}
	}
	return out
}

// setupMode is GET /api/mode while a key is missing.
func setupMode() api.Mode {
	where := "the keys folder: ./data/keys, or the folder KEYS_DIR names in .env"
	return api.Mode{Mode: "setup", Network: "none", Reason: app.Name + " needs its keys before it can start.",
		Setup: &api.SetupMode{Missing: missingKeys(), Where: where}}
}

// waitForKeys serves the setup screen while a required key is missing,
// checking the keys folder every 10 seconds, and returns true once every
// key is there (false when the server is stopping). It reads nothing from
// Solana or CoinGecko, and the healthcheck's GET /api/mode answers 200.
func waitForKeys(ctx context.Context) bool {
	missing := missingKeys()
	if len(missing) == 0 {
		return true
	}
	names := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.File)
	}
	log.Printf("%s: waiting for keys in the keys folder: %s", app.Name, strings.Join(names, ", "))
	addr := env("ADDR", ":8803")
	hs := &http.Server{Addr: addr, Handler: api.SetupHandler(env("WEB_DIR", "/app/web"), setupMode), ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- hs.ListenAndServe() }()
	stop := func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}
	t := time.NewTicker(10 * time.Second)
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
