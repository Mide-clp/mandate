package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/db"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/snapshot"
	"github.com/mide-clp/mandate/internal/store"
)

// The no-keys snapshot (internal/snapshot). On start, a copy with no
// CoinGecko key and no notes of its own loads the snapshot built into the
// binary, read-only; a copy with a key never loads it, and removes one it
// loaded before, so it writes its own notes from its own first day.
//
//	MANDATE_SNAPSHOT  auto (default): load a snapshot of Mandate's own copy;
//	                  on: also load a made-up one (the committed test data);
//	                  off: never load one
//
// A snapshot carries the demo wallet (MANDATE_DEMO_WALLET_FILE, the first)
// as the sample wallet: its latest Holdings read, short form only.
//
// The real export, run in the repository against the running copy:
//
//	make snapshot
//
// which dumps the notes through the running core (snapshot dump) and writes
// them here (snapshot export --from the dump), where the repository's scan
// and pins are.
const snapshotUsage = `mandate snapshot dump [--taken YYYY-MM-DD]                      print this copy's notes as a snapshot, for export
mandate snapshot export [--from FILE|-] [--taken YYYY-MM-DD] DIR   write the snapshot to DIR after the repository's scan
mandate snapshot show                                            say whether this copy shows a snapshot`

// snapshotCommandIfAsked runs mandate snapshot ... and exits, before the
// core migrates or starts anything.
func snapshotCommandIfAsked(ctx context.Context) {
	if len(os.Args) < 2 || os.Args[1] != "snapshot" {
		return
	}
	os.Exit(snapshotCommand(ctx, os.Args[2:], os.Stdin, os.Stdout))
}

func snapshotPool(ctx context.Context) (*pgxpool.Pool, error) {
	return db.ConnectWait(ctx, store.PublicPath(db.DSNFrom("MANDATE_DATABASE_URL", "MANDATE_PGPASSWORD_FILE")), 30*time.Second)
}

func snapshotCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(out, clients.RedactText(err.Error()))
		return 1
	}
	if len(args) == 0 {
		fmt.Fprintln(out, snapshotUsage)
		return 2
	}
	fs := flag.NewFlagSet("snapshot "+args[0], flag.ContinueOnError)
	fs.SetOutput(out)
	taken := fs.String("taken", time.Now().UTC().Format("2006-01-02"), "the day the snapshot is taken (UTC)")
	from := fs.String("from", "", "a dump to export (- for standard input) instead of this copy's database")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	takenOn, err := time.Parse("2006-01-02", *taken)
	if err != nil {
		return fail(errors.New("--taken is a day like 2026-12-11"))
	}
	dump := func() (*snapshot.Snapshot, error) {
		pool, err := snapshotPool(ctx)
		if err != nil {
			return nil, err
		}
		defer pool.Close()
		// the demo wallet as the sample wallet: its holdings and short form, never its address
		demo := ""
		if ws := strings.Fields(strings.ReplaceAll(keys.Value(keys.DemoWallet), ",", " ")); len(ws) > 0 {
			demo = ws[0]
		}
		return snapshot.DumpWith(ctx, pool, takenOn, demo)
	}
	switch args[0] {
	case "show":
		pool, err := snapshotPool(ctx)
		if err != nil {
			return fail(err)
		}
		defer pool.Close()
		i, err := snapshot.State(ctx, pool)
		if err != nil {
			return fail(err)
		}
		if !i.Loaded {
			fmt.Fprintln(out, "This copy shows no snapshot.")
			return 0
		}
		fmt.Fprintln(out, i.Line())
		return 0
	case "dump":
		s, err := dump()
		if err != nil {
			return fail(err)
		}
		if err := json.NewEncoder(out).Encode(s); err != nil {
			return fail(err)
		}
		return 0
	case "export":
		if fs.NArg() != 1 {
			fmt.Fprintln(out, snapshotUsage)
			return 2
		}
		dir, err := filepath.Abs(fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		pins, scan := repoScan(dir)
		if pins == "" || scan == "" {
			return fail(errors.New("run this inside the repository: its scan (scripts/check-scan.sh and scripts/address-pins.txt) checks the snapshot before it is written"))
		}
		var s *snapshot.Snapshot
		switch *from {
		case "":
			s, err = dump()
		default:
			r := in
			if *from != "-" {
				f, err := os.Open(*from)
				if err != nil {
					return fail(err)
				}
				defer f.Close()
				r = f
			}
			s = &snapshot.Snapshot{}
			if err = json.NewDecoder(r).Decode(s); err == nil && s.Format != snapshot.Format {
				err = fmt.Errorf("the dump is format %d; this export writes format %d", s.Format, snapshot.Format)
			}
		}
		if err != nil {
			return fail(err)
		}
		var env []string
		if k := strings.TrimSpace(os.Getenv("SCAN_KEYS")); k != "" {
			env = append(env, "MANDATE_KEYS_DIR="+k)
		}
		rep, err := snapshot.Write(s, dir, snapshot.Options{Pins: pins, Scan: scan, ScanEnv: env, Secrets: secretValues()})
		if err != nil {
			return fail(err)
		}
		sample := "No sample wallet."
		if s.Wallet != nil {
			sample = fmt.Sprintf("The sample wallet %s: %d holdings read %s.", s.Wallet.Short, len(s.Wallet.Holdings), s.Wallet.ReadAt.Format("2 Jan 15:04 UTC"))
		}
		fmt.Fprintf(out, "%s %d notes, %d conditions, %d readings, %d 7-day results, %d facts, %d answers (%d addresses in them replaced), %d coins in the watch set. %s %d files, %d bytes in %s; %d pins in scripts/address-pins.txt.\n",
			s.About, s.Counts.Notes, s.Counts.Conditions, s.Counts.Readings, s.Counts.Results, s.Counts.Facts, s.Counts.Answers, rep.Redacted,
			s.Counts.Coins, sample, rep.Files, rep.Bytes, dir, rep.Pinned)
		return 0
	}
	fmt.Fprintln(out, snapshotUsage)
	return 2
}

// repoScan finds scripts/address-pins.txt and scripts/check-scan.sh above
// dir, else above the working directory.
func repoScan(dir string) (pins, scan string) {
	wd, _ := os.Getwd()
	for _, start := range []string{dir, wd} {
		for d := start; ; d = filepath.Dir(d) {
			p, s := filepath.Join(d, "scripts", "address-pins.txt"), filepath.Join(d, "scripts", "check-scan.sh")
			if fileExists(p) && fileExists(s) {
				return p, s
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return "", ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// secretValues are this copy's key values, its RPC URL, its demo wallet
// and admin wallets, and every value in its keys folders: none may appear
// in a snapshot.
func secretValues() []string {
	var out []string
	for _, k := range []string{keys.CoinGecko, keys.SolanaRPC, keys.Gemini, keys.Master, keys.AgentKey, keys.Multisig,
		keys.Console, keys.Internal, keys.DemoWallet} {
		out = append(out, strings.Fields(strings.ReplaceAll(keys.Value(k), ",", " "))...)
		if v := keys.Value(k); v != "" {
			out = append(out, v)
		}
	}
	out = append(out, strings.Split(env("ADMIN_WALLETS", ""), ",")...)
	for _, d := range []string{keys.Dir(), os.Getenv("SCAN_KEYS")} {
		if d == "" {
			continue
		}
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			if b, err := os.ReadFile(filepath.Join(d, e.Name())); err == nil && !e.IsDir() {
				out = append(out, strings.TrimSpace(string(b)))
			}
		}
	}
	return out
}

// startSnapshot loads or removes the snapshot as the copy starts. full is
// the core (the analyst service only ever removes one).
func startSnapshot(ctx context.Context, pool *pgxpool.Pool, full bool) {
	if keys.Has(keys.CoinGecko) {
		if ok, err := snapshot.Unload(ctx, pool); err != nil {
			log.Printf("%s: snapshot: could not remove it: %v", app.Name, err)
		} else if ok {
			log.Printf("%s: snapshot: removed; this copy has a CoinGecko key and writes its own notes", app.Name)
		}
		return
	}
	setting := strings.ToLower(env("SNAPSHOT", "auto"))
	switch {
	case !full || setting == "off":
		return
	case strings.EqualFold(env("CORE_NOTES", "on"), "off"):
		log.Printf("%s: snapshot: not loaded; another service writes the notes (MANDATE_CORE_NOTES=off)", app.Name)
		return
	}
	s, err := snapshot.Embedded()
	if err != nil {
		log.Printf("%s: snapshot: %v", app.Name, err)
		return
	}
	if s.Synthetic && setting != "on" {
		return // the committed test data is shown only when asked
	}
	if w, i, err := snapshot.Sample(ctx, pool); err == nil && i.Loaded && (i.TakenOn.Format("2006-01-02") != s.TakenOn || i.About != s.About || (w == nil) != (s.Wallet == nil)) {
		// an older snapshot (or one loaded before it carried a sample wallet): the one in this binary replaces it
		if _, err := snapshot.Unload(ctx, pool); err != nil {
			log.Printf("%s: snapshot: could not replace the one loaded: %v", app.Name, err)
			return
		}
	}
	ok, err := snapshot.Load(ctx, pool, s)
	switch {
	case err != nil:
		log.Printf("%s: snapshot: could not load it: %v", app.Name, err)
	case ok:
		log.Printf("%s: snapshot: loaded (%d notes). %s", app.Name, len(s.Tables.Notes), s.About)
	}
}

// snapState caches whether a snapshot is loaded, for a minute.
var snapState struct {
	sync.Mutex
	at   time.Time
	info snapshot.Info
}

func snapshotInfo(ctx context.Context, pool *pgxpool.Pool) snapshot.Info {
	snapState.Lock()
	defer snapState.Unlock()
	if time.Since(snapState.at) < time.Minute {
		return snapState.info
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	i, err := snapshot.State(cctx, pool)
	if err != nil {
		return snapState.info
	}
	snapState.at, snapState.info = time.Now(), i
	return i
}

// snapshotLoaded says this copy shows a snapshot: it writes no notes and
// runs no batch until it starts with a key.
func snapshotLoaded(pool *pgxpool.Pool) bool {
	return snapshotInfo(context.Background(), pool).Loaded
}

// withSnapshot adds the snapshot to GET /api/mode on a copy with no key.
func withSnapshot(ctx context.Context, pool *pgxpool.Pool, m *api.Mode) {
	if keys.Has(keys.CoinGecko) {
		return
	}
	i := snapshotInfo(ctx, pool)
	if !i.Loaded {
		return
	}
	day, line := i.TakenOn.Format("2006-01-02"), i.Line()
	m.Snapshot, m.SnapshotTakenOn, m.SnapshotLine = true, &day, &line
}
