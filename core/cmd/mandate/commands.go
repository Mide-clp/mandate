package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/watchset"
)

// The core binary's commands, run where the analyst runs (its keys and
// database), for example:
//
//	docker compose --profile analyst exec analyst /app/mandate watchset freeze
//
//	mandate watchset freeze        freeze the list now (once ever, not before MANDATE_BATCH_START)
//	mandate watchset preview       choose the list from live answers and print it; nothing is frozen
//	mandate watchset show          print the frozen list
//	mandate notes batch --day N    run day N's batch now (1 to 3); never a batch that has run
//	         [--again]             re-ask a day that ran, for coins without a note from the last 24 hours
//	mandate notes one --coin SYM   write a new note now on one coin of the frozen list
//	mandate notes daily            read today every condition not yet read today (M5)
//	mandate notes grade            store the 7-day result of every note that is due (M1); never changes a stored one
const usage = `mandate watchset freeze | preview | show
mandate notes batch --day N [--again]
mandate notes one --coin SYM
mandate notes daily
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
	b := batchRunner(pool, svc, cgc)
	switch args[0] + " " + args[1] {
	case "watchset freeze":
		l, err := b.Freezer.Freeze(ctx)
		if err != nil {
			return fail(err)
		}
		printList(out, l, "Frozen")
		return 0
	case "watchset preview":
		l, err := b.Freezer.Build(ctx)
		if err != nil {
			return fail(err)
		}
		printList(out, l, "Preview, not frozen")
		return 0
	case "watchset show":
		l, err := watchset.Load(ctx, pool)
		if err != nil {
			return fail(err)
		}
		if l == nil {
			fmt.Fprintf(out, "The watch set is not frozen yet. It is frozen at %s.\n", b.StartsAt(1).Format("15:04 UTC on Mon 2 Jan 2006"))
			return 0
		}
		printList(out, l, "Frozen")
		return 0
	case "notes batch":
		fs := flag.NewFlagSet("notes batch", flag.ContinueOnError)
		fs.SetOutput(out)
		day := fs.Int("day", 0, "the batch day, 1 to 3")
		again := fs.Bool("again", false, "re-ask a day that ran, for coins without a note from the last 24 hours")
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		res, err := b.Run(ctx, *day, *again)
		if errors.Is(err, watchset.ErrRan) {
			fmt.Fprintf(out, "Batch %d has already run. Add --again to re-ask its coins that have no note from the last 24 hours.\n", *day)
			return 1
		}
		if err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, res.Sentence())
		return 0
	case "notes one":
		fs := flag.NewFlagSet("notes one", flag.ContinueOnError)
		fs.SetOutput(out)
		sym := fs.String("coin", "", "the coin's ticker on the frozen list")
		if err := fs.Parse(args[2:]); err != nil || *sym == "" {
			return 2
		}
		var t notes.Token
		if err := pool.QueryRow(ctx, `select mint, symbol, name, coin_id from mandate.watchset_coin where upper(symbol) = upper($1) and mint <> '' order by rank limit 1`, *sym).
			Scan(&t.Mint, &t.Symbol, &t.Name, &t.CoinID); err != nil {
			fmt.Fprintf(out, "%s is not on the frozen list.\n", *sym)
			return 1
		}
		if ok, why := svc.CanStart(ctx); !ok {
			fmt.Fprintf(out, "No note can start now: %s.\n", why)
			return 1
		}
		id, err := svc.Ask(ctx, t, "", "")
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "Note %d on %s is being written.\n", id, t.Symbol)
		return 0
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

func printList(w io.Writer, l *watchset.List, title string) {
	fmt.Fprintf(w, "%s: %d coins, %s. %s\n", title, len(l.Coins), l.FrozenAt.Format("2 Jan 2006, 15:04 UTC"), watchset.Rule)
	fmt.Fprintf(w, "From %s (answer %s), mints from %s (answer %s).\n", l.MarketsURL, short(l.MarketsHash), watchset.EPCoinsList, short(l.ListHash))
	for _, c := range l.Coins {
		fmt.Fprintf(w, "%2d  %-10s %-34s %-44s %s\n", c.Rank, c.Symbol, c.CoinID, c.Mint, reading.Display(c.MarketCapUSD, "usd"))
	}
	fmt.Fprintf(w, "Left out, above the 60th kept (%d):\n", len(l.Dropped))
	for _, d := range l.Dropped {
		mc := "no market value"
		if d.MarketCapUSD != nil {
			mc = reading.Display(*d.MarketCapUSD, "usd")
		}
		fmt.Fprintf(w, "  #%s %-10s %-34s %s: %s\n", strconv.Itoa(d.Position), d.Symbol, d.CoinID, mc, d.Reason)
	}
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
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
