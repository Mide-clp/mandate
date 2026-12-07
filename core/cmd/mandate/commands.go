package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/store"
)

// The core binary's commands, run where the analyst runs (its keys and
// database), for example:
//
//	docker compose --profile analyst exec analyst /app/mandate notes daily
//
//	mandate notes daily            read today every condition not yet read today, on coins a person still has
//	mandate notes grade            store the 7-day result of every note that is due; never changes a stored one
const usage = `mandate notes daily
mandate notes grade`

// command runs one command and returns the exit code.
func command(ctx context.Context, pool *pgxpool.Pool, st *store.Store, args []string, out io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(out, clients.RedactText(err.Error()))
		return 1
	}
	if len(args) < 2 {
		fmt.Fprintln(out, usage)
		return 2
	}
	svc, cgc := notesService(st, pool)
	switch args[0] + " " + args[1] {
	case "notes grade":
		res, err := noteGrader(pool, cgc).Pass(ctx)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "7-day results: %s.\n", res)
		return 0
	case "notes daily":
		res, err := svc.DailyCheck(ctx, notesCallsLeft(pool))
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "Daily check: %s.\n", res)
		return 0
	}
	fmt.Fprintln(out, usage)
	return 2
}

// runCommandIfAsked runs a command when the binary is given one, and exits.
func runCommandIfAsked(ctx context.Context, pool *pgxpool.Pool, st *store.Store) {
	if len(os.Args) < 2 {
		return
	}
	code := command(ctx, pool, st, os.Args[1:], os.Stdout)
	pool.Close()
	os.Exit(code)
}
