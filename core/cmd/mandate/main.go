// Command mandate is the core server: the API, the hourly check loop and,
// with no CoinGecko key, replay mode on the fixture set with a seeded demo
// team. Keys are read at each use from the keys folder, a MANDATE_<NAME>_FILE
// or a variable (internal/keys); adding one switches to live with no restart.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/grader"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/keystore"
	"github.com/mide-clp/mandate/internal/live"
	"github.com/mide-clp/mandate/internal/models"
	"github.com/mide-clp/mandate/internal/sample"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
)

func env(name, def string) string {
	if v := strings.TrimSpace(os.Getenv("MANDATE_" + name)); v != "" {
		return v
	}
	return def
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(env(name, "")); err == nil && n > 0 {
		return n
	}
	return def
}

// fixturesDir picks the recorded set when one exists, else the synthetic.
func fixturesDir() (dir, label string) {
	if d := env("FIXTURES", ""); d != "" {
		if strings.Contains(filepath.Base(d), "recorded") {
			return d, "recorded"
		}
		return d, "synthetic"
	}
	if _, err := os.Stat("fixtures/recorded/scenario.json"); err == nil {
		return "fixtures/recorded", "recorded"
	}
	return "fixtures/synthetic", "synthetic"
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	time.Local = time.UTC // every time the API writes is UTC (docs/API.md)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) >= 2 && os.Args[1] == "health" {
		path := "/api/mode" // the analyst service asks /api/watchset instead
		if len(os.Args) == 3 {
			path = os.Args[2]
		}
		os.Exit(health(path)) // the container's healthcheck: no database needed
	}
	snapshotCommandIfAsked(ctx) // mandate snapshot dump | export | show (snapshot.go)

	pool, err := db.ConnectWait(ctx, store.PublicPath(db.DSNFrom("MANDATE_DATABASE_URL", "MANDATE_PGPASSWORD_FILE")), time.Minute)
	if err != nil {
		log.Fatalf("%s: database: %v", app.Name, err)
	}
	defer pool.Close()
	// Every pending migration at start.
	// MigrateWith, not MigrateOnStart: the platform's pre-migration snapshot
	// (v0.10) reads an unqualified schema_migrations and copies only the
	// public schema, while Mandate's tables live in the mandate schema. On an
	// upgrade it stopped the core, and it never held Mandate's data. No
	// snapshot until the platform covers named schemas (requests/mandate.md);
	// back up by copying DATA_DIR.
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		log.Fatalf("%s: migrations: %v", app.Name, err)
	}
	st := store.New(pool)
	runCommandIfAsked(ctx, pool, st) // mandate watchset ... | notes batch ... (commands.go)
	if env("ONLY", "") == "analyst" {
		runAnalyst(ctx, pool, st) // the notes and their fingerprints alone (compose profile analyst)
		return
	}
	makeKeys()
	if _, err := st.SeedModelPolicy(ctx, models.Default()); err != nil {
		log.Fatalf("%s: model policy: %v", app.Name, err)
	}
	startSnapshot(ctx, pool, true) // no key and no notes: Mandate's own notes, read-only (snapshot.go)

	dir, label := fixturesDir()
	cgKey := func() string { return keys.Value(keys.CoinGecko) }
	cgc := cg.New(cgKey, dir, st)
	replaying := cgc.Replaying // decided at each call: a key added later goes live
	chain := &chainread.Switch{Replay: &chainread.Replay{Dir: dir}, UseReplay: replaying,
		Live: &chainread.Live{URLFn: func() string { return keys.Value(keys.SolanaRPC) }}}
	demo := demoSetting()
	st.HideDemo = func() bool { return demo == "off" || (demo == "auto" && !replaying()) }
	checkMinutes := envInt("CHECK_MINUTES", 60)
	runner := &check.Runner{Store: st, Chain: chain, CG: cgc, AgentFor: st.AgentPub,
		Window: time.Duration(checkMinutes) * time.Minute, BreachBudgetUSD: 1.50}

	origins := strings.Split(env("ORIGINS", "http://localhost:8803,http://127.0.0.1:8803,http://localhost:5803"), ",")
	guard := auth.New(keys.Value(keys.Console), auth.PGStore{Pool: pool}, origins...).WithCookieName("mandate_session")
	if admins := env("ADMIN_WALLETS", ""); admins != "" {
		guard.WithAdmins(strings.Split(admins, ",")...)
	}
	if env("SECURE_COOKIES", "") == "1" {
		guard.WithSecureCookies(true)
	}
	domain := env("DOMAIN", "localhost:8803")
	wallet, err := auth.NewWalletAuth(guard, auth.WalletConfig{Domain: domain, Name: app.Name, URI: env("URI", "http://"+domain)})
	if err != nil {
		log.Fatalf("%s: wallet sign-in: %v", app.Name, err)
	}

	srv := &api.Server{Store: st, Guard: guard, Wallet: wallet, Runner: runner, Chain: chain,
		Limits: fairuse.New(fairuse.PGCounter{Pool: pool}, api.Limits), CheckMinutes: checkMinutes, MaxTeamsPerWallet: 3,
		SealKey: func() (keystore.Key, error) {
			m, err := keystore.ParseMaster(keys.Value(keys.Master))
			if err != nil {
				return keystore.Key{}, err
			}
			return keystore.DeriveKey(m, keystore.Info)
		},
		Mode: func(ctx context.Context) api.Mode {
			m := mode(replaying(), dir, label)
			withSnapshot(ctx, pool, &m)
			return m
		},
		InternalToken:  func() string { return keys.Value(keys.Internal) },
		RecordInternal: env("RECORD_INTERNAL", ""),
		WebDir:         env("WEB_DIR", "/app/web"),
	}

	useCheckups(ctx, srv, st, pool, dir) // the public check-up: routes outside sign-in, fair use from the environment
	useNotes(ctx, srv, st, pool, dir)    // the analyst's notes and their fingerprints, while the keys are present
	useCollect(ctx, st, pool)            // the daily collection, only while a CoinGecko key is present
	useResolve(srv, st, pool, dir)       // the paste box: GET /api/resolve, public with fair use
	useCoins(srv, st, pool, dir)         // the coin door: GET /api/coins/{q}, public, never starts a note
	useRecord(srv, st, pool, dir)        // the Record: GET /api/record, public, Mandate's own notes and their 7-day results
	useWallets(srv, st, pool, dir)       // Holdings: GET /api/wallets/{address}, public, never starts a note
	useSales(srv, pool)                  // the prepared sale: POST /api/sales, public; never signs or sends
	useActivity(srv, pool)               // Activity: GET /api/activity, public; How it works' facts: GET /api/guide

	loadDemo := demo == "on" || (demo == "auto" && replaying())
	// The sample team's story (fixtures/sample/story.json): while it is
	// played every team rests from the loops, and after it the sample team
	// keeps the story's clock.
	var sto *story.Story
	if loadDemo {
		if s, err := story.Load(story.Find()); err == nil {
			sto = s
		} else if !errors.Is(err, os.ErrNotExist) {
			log.Printf("%s: sample team's story: %v", app.Name, err)
		}
	}
	var sampleID atomic.Int64
	var playing atomic.Bool
	playing.Store(sto != nil)
	st.Frozen = func(id int64) bool { return playing.Load() || (id != 0 && id == sampleID.Load()) }
	srv.Story, srv.SampleTeam = sto, sampleID.Load
	if loadDemo && sto == nil {
		if err := bootReplay(ctx, st, runner, dir); err != nil {
			log.Printf("%s: demo team: %v", app.Name, err)
		}
	}
	loops.Go(ctx, "check", func(ctx context.Context) { checkLoop(ctx, st, runner, time.Duration(checkMinutes)*time.Minute) })
	loops.Go(ctx, "sessions", guard.PruneLoop)
	stn := api.UseRuns(ctx, srv, time.Minute) // investigations: routes and the station loop
	api.UseProposals(ctx, srv, func() bool { return !replaying() }, time.Minute)
	standingSvc := &standing.Service{Store: st, CG: cgc, AIOn: func() bool { return keys.Has(keys.Gemini) }, AgentVersion: app.Slug + "/" + app.Version}
	api.RegisterStanding(srv, standingSvc) // vault review, drafted policy, replayed cases
	loops.Go(ctx, "review", func(ctx context.Context) { standingSvc.Loop(ctx, 5*time.Minute) })
	grades := &grader.Grader{Store: st}
	loops.Go(ctx, "grades", func(ctx context.Context) {
		grades.Loop(ctx, time.Duration(envInt("GRADE_HOURS", 6))*time.Hour)
	})
	poller := &live.Poller{Store: st, Prices: cgc, Check: func(ctx context.Context, team store.Team, trigger string) error {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		_, err := runner.Run(cctx, team, trigger)
		return err
	}}
	loops.Go(ctx, "live", func(ctx context.Context) {
		poller.Loop(ctx, time.Duration(envInt("LIVE_MINUTES", 5))*time.Minute, func(fn func() error) error {
			return loops.Run(ctx, st.Pool, "live", time.Now, fn)
		})
	})

	loops.Go(ctx, "retention", func(ctx context.Context) { retentionLoop(ctx, st) })

	addr := env("ADDR", ":8803")
	hs := &http.Server{Addr: addr, Handler: publicHandler(srv.Handler()), ReadHeaderTimeout: 10 * time.Second}
	switch {
	case sto != nil:
		// The story always plays from its recorded answers, never live: with
		// keys present a live runner made real calls for every step and kept
		// the port closed for many minutes.
		storyRunner := &check.Runner{Store: st, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, st),
			AgentFor: st.AgentPub, Window: runner.Window, BreachBudgetUSD: runner.BreachBudgetUSD}
		p := &sample.Player{Story: sto, Store: st, Runner: storyRunner, Server: srv, Station: stn}
		team, err := p.Play(ctx)
		if err != nil {
			log.Printf("%s: the sample team's story stopped: %v", app.Name, err)
		} else {
			sampleID.Store(team.ID)
			log.Printf("%s: the sample team %s is ready, on %s", app.Name, team.Name, sto.DayWords())
		}
		playing.Store(false)
	case loadDemo:
		playInvestigation(ctx, srv, stn, dir)
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	log.Printf("%s %s listening on %s (%s)", app.Name, app.Version, addr, mode(replaying(), dir, label).Reason)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("%s: %v", app.Name, err)
	}
}

func mode(replay bool, dir, label string) api.Mode {
	m := api.Mode{Network: "mainnet"}
	switch {
	case replay:
		m.Mode, m.Network = "replay", "none"
		m.DataLabel = label
		m.Reason = app.Name + " runs on synthetic data."
		b := "Synthetic data. Nothing here is live; nothing is signed or sent."
		if label == "recorded" {
			on := recordedOn(dir)
			m.RecordedOn = &on
			b = "Recorded on " + on + ". Prices are CoinGecko's answers from that day; the treasury is made up. Nothing here is live; nothing is signed or sent."
			m.Reason = app.Name + " runs on CoinGecko answers recorded on " + on + "."
		}
		m.Banner = &b
	case !keys.Has(keys.Gemini):
		m.Mode, m.DataLabel = "watch_only", "live"
		m.Reason = app.Name + " checks the policy; investigations are not running on this service."
	case env("PROPOSE", "") != "on":
		m.Mode, m.DataLabel = "watch_and_memo", "live"
		m.Reason = app.Name + " checks the policy and investigates breaches. Filing proposals is off."
	default:
		m.Mode, m.DataLabel = "live", "live"
		m.Reason = app.Name + " checks, investigates and files proposals for the signers to decide."
	}
	return m
}

// makeKeys quietly creates, on first start, the keys the app can make for
// itself (the master key that seals each team's agent key, and the token the
// worker uses) when they have no value, and says so in the log. It never
// overwrites one.
func makeKeys() {
	for _, k := range []struct{ name, what string }{
		{keys.Master, "master key (seals each team's agent key)"},
		{keys.Internal, "worker token"},
	} {
		made, err := keys.Ensure(k.name)
		switch {
		case err != nil:
			log.Printf("%s: could not create the %s: %v", app.Name, k.what, err)
		case made:
			log.Printf("%s: created the %s in %s", app.Name, k.what, keys.Path(k.name))
		}
	}
}

// demoSetting is MANDATE_DEMO: auto (the demo team only on recorded data,
// the default), on or off.
func demoSetting() string {
	switch v := strings.ToLower(env("DEMO", "auto")); v {
	case "on", "off":
		return v
	}
	return "auto"
}

func recordedOn(dir string) string {
	if b, err := os.ReadFile(filepath.Join(dir, "recorded_on.txt")); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	return "an earlier date"
}

// bootReplay seeds the demo team and, on a fresh database, runs three
// checks an hour apart at the scenario's time so the Policy page opens on
// a breached clause, as recorded.
func bootReplay(ctx context.Context, st *store.Store, r *check.Runner, dir string) error {
	sc, err := seed.Load(dir)
	if err != nil {
		return err
	}
	team, err := seed.Demo(ctx, st, sc)
	if err != nil {
		return err
	}
	if sc.Agent != "" && st.AgentPub(ctx, team.ID) == "" {
		if err := st.PutAgentKey(ctx, store.AgentKeyRow{TeamID: team.ID, Pubkey: sc.Agent, KeyID: "synthetic", Source: "demo"}); err != nil {
			return err
		}
	}
	if last, err := st.LastCheck(ctx, team.ID); err != nil || last != nil {
		return err
	}
	asof, err := time.Parse(time.RFC3339, sc.Asof)
	if err != nil {
		asof = time.Now().UTC()
	}
	back := *r
	for i := 2; i >= 0; i-- {
		at := asof.Add(-time.Duration(i) * time.Hour)
		back.Now = func() time.Time { return at }
		if _, err := back.Run(ctx, team, "boot"); err != nil {
			return err
		}
	}
	return nil
}

// playInvestigation opens the run for the demo team's breach and plays the
// investigation recorded live with Gemini (investigation.jsonl), once: on a
// database where it has been played there is no queued run left to claim.
func playInvestigation(ctx context.Context, srv *api.Server, st *station.Station, dir string) {
	f, err := os.Open(filepath.Join(dir, "investigation.jsonl"))
	if err != nil {
		return // no recorded investigation in this set
	}
	defer f.Close()
	if _, err := st.Tick(ctx); err != nil {
		log.Printf("%s: replayed investigation: %v", app.Name, err)
		return
	}
	n, err := srv.PlayInvestigation(ctx, f)
	if err != nil {
		log.Printf("%s: replayed investigation stopped after %d calls: %v", app.Name, n, err)
		return
	}
	if n > 0 {
		log.Printf("%s: replayed the recorded investigation (%d calls)", app.Name, n)
	}
}

// retentionLoop prunes, once a day, readings and saved answers older than
// store.RetentionDays that back no proposal.
func retentionLoop(ctx context.Context, st *store.Store) {
	for {
		_ = loops.Run(ctx, st.Pool, "retention", time.Now, func() error {
			p, err := st.Prune(ctx, time.Now().AddDate(0, 0, -store.RetentionDays))
			if err == nil && (p.Readings > 0 || p.Answers > 0) {
				log.Printf("%s: retention removed %d readings and %d saved answers older than %d days", app.Name, p.Readings, p.Answers, store.RetentionDays)
			}
			return err
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

// checkLoop checks every active team once per interval.
func checkLoop(ctx context.Context, st *store.Store, r *check.Runner, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		teams, err := st.ActiveTeams(ctx)
		if err != nil {
			log.Printf("check loop: %v", err)
			continue
		}
		for _, team := range teams {
			_ = loops.Run(ctx, st.Pool, "check", time.Now, func() error {
				cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
				defer cancel()
				_, err := r.Run(cctx, team, "scheduled")
				return err
			})
		}
	}
}

// health asks this container's API for path: 0 when it answers 200.
func health(path string) int {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://127.0.0.1:8803" + path)
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
