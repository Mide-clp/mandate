// Command collect is the daily collection (internal/collect) on its own,
// for the compose service "collector" (profile collect): it migrates the
// database, then collects once each UTC day while a CoinGecko key is
// present. With -once it collects today (if not done) and exits.
//
// The key is read at each run from the keys folder or
// MANDATE_COINGECKO_API_KEY_FILE. It is never logged.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/collect"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/usercoins"
)

func main() {
	once := flag.Bool("once", false, "collect today, if not done, and exit")
	flag.Parse()
	log.SetFlags(log.LstdFlags | log.LUTC)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.ConnectWait(ctx, store.PublicPath(db.DSNFrom("MANDATE_DATABASE_URL", "MANDATE_PGPASSWORD_FILE")), time.Minute)
	if err != nil {
		log.Fatalf("collect: database: %v", err)
	}
	defer pool.Close()
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		log.Fatalf("collect: migrations: %v", err)
	}
	c := collect.FromEnv(pool, store.New(pool), func() string { return keys.Value(keys.CoinGecko) })
	c.Logf = log.Printf
	// the watch set in rank order, then every other token with a note
	c.NoteTokens = func(ctx context.Context) ([]string, error) { return usercoins.Mints(ctx, pool) } // coins a person still has
	ready := func() bool { return keys.Has(keys.CoinGecko) }
	if *once {
		if !ready() {
			log.Fatal(collect.ErrNoKey)
		}
		if _, err := c.RunDay(ctx); err != nil {
			log.Fatalf("collect: %v", err)
		}
		return
	}
	if !ready() {
		log.Print(collect.ErrNoKey.Error() + " until one is added")
	}
	c.Loop(ctx, time.Hour, ready)
}
