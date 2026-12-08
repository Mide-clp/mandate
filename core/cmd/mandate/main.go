// Command mandate is the core server: the API and the hourly check loop.
// Keys are read at each use from the keys folder, a MANDATE_<NAME>_FILE or a
// variable (internal/keys). While a required key is missing it serves only
// the setup screen (setup.go) and reads nothing; once every key is there it
// starts with no restart.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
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
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/live"
	"github.com/mide-clp/mandate/internal/models"
	"github.com/mide-clp/mandate/internal/standing"
	"github.com/mide-clp/mandate/internal/station"
	"github.com/mide-clp/mandate/internal/store"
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

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	time.Local = time.UTC // every time the API writes is UTC
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) >= 2 && os.Args[1] == "health" {
		path := "/api/mode" // the analyst service asks /api/health instead
		if len(os.Args) == 3 {
			path = os.Args[2]
		}
		os.Exit(health(path)) // the container's healthcheck: no database needed
	}

	pool, err := db.ConnectWait(ctx, store.PublicPath(db.DSNFrom("MANDATE_DATABASE_URL", "MANDATE_PGPASSWORD_FILE")), db.Wait())
	if err != nil {
		log.Fatalf("%s: database: %v", app.Name, err)
	}
	defer pool.Close()
	// Every pending migration at start.
	// MigrateWith, not MigrateOnStart: the platform's pre-migration snapshot
	// (v0.10) reads an unqualified schema_migrations and copies only the
	// public schema, while Mandate's tables live in the mandate schema. On an
	// upgrade it stopped the core, and it never held Mandate's data. The
	// platform snapshot does not cover named schemas. Copy DATA_DIR to back up.
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		log.Fatalf("%s: migrations: %v", app.Name, err)
	}
	st := store.New(pool)
	limitProviders(pool)             // ceilings on the Solana RPC and the AI work (limits.go)
	runCommandIfAsked(ctx, pool, st) // mandate notes daily | grade (commands.go)
	if env("ONLY", "") == "analyst" {
		runAnalyst(ctx, pool, st) // the notes alone (compose profile analyst)
		return
	}
	makeKeys()
	if !waitForKeys(ctx) { // the setup screen until every required key is there (setup.go)
		return
	}
	if _, err := st.EnsureModelPolicy(ctx, models.Default()); err != nil {
		log.Fatalf("%s: model policy: %v", app.Name, err)
	}

	cgKey := func() string { return keys.Value(keys.CoinGecko) }
	cgc := cg.New(cgKey, st)
	chain := &chainread.Live{URLFn: func() string { return keys.Value(keys.SolanaRPC) }}
	checkMinutes := envInt("CHECK_MINUTES", 60)
	runner := &check.Runner{Store: st, Chain: chain, CG: cgc,
		Window: time.Duration(checkMinutes) * time.Minute, BreachBudgetUSD: 1.50}

	origins := strings.Split(env("ORIGINS", "http://localhost:8803,http://127.0.0.1:8803,http://localhost:5803"), ",")
	guard := auth.New(keys.Value(keys.Console), auth.PGStore{Pool: pool}, origins...).WithCookieName("mandate_session")
	if env("SECURE_COOKIES", "") == "1" {
		guard.WithSecureCookies(true)
	}
	domain := env("DOMAIN", "localhost:8803")
	wallet, err := auth.NewWalletAuth(guard, auth.WalletConfig{Domain: domain, Name: app.Name, URI: env("URI", "http://"+domain)})
	if err != nil {
		log.Fatalf("%s: wallet sign-in: %v", app.Name, err)
	}

	srv := &api.Server{Store: st, Guard: guard, AdminToken: func() string { return keys.Value(keys.Admin) }, Wallet: wallet, Runner: runner, Chain: chain,
		Limits: fairuse.New(fairuse.PGCounter{Pool: pool}, api.Limits), CheckMinutes: checkMinutes, MaxTeamsPerWallet: 3,
		Mode:          func(ctx context.Context) api.Mode { return mode() },
		InternalToken: func() string { return keys.Value(keys.Internal) },
		WebDir:        env("WEB_DIR", "/app/web"),
		ViewAs:        env("DEV_VIEW_AS", "") == "1", // local testing only (.env.example)
		ViewAsKeep:    strings.FieldsFunc(env("DEV_VIEW_AS_KEEP", ""), func(r rune) bool { return r == ',' || r == ' ' }),
	}
	if srv.ViewAs {
		log.Printf("%s: view as a wallet is on (MANDATE_DEV_VIEW_AS=1): for local testing only, never on a public deployment", app.Name)
	} else if n, err := srv.EndViewAs(ctx); err != nil {
		log.Printf("%s: view as a wallet: could not end the view-only sign-ins: %v", app.Name, err)
	} else if n > 0 {
		log.Printf("%s: view as a wallet is off: ended %d view-only sign-ins", app.Name, n)
	}

	useCheckups(ctx, srv, st, pool)         // the public check-up: routes outside sign-in, fair use from the environment
	useNotes(ctx, srv, st, pool)            // the analyst's notes, while the keys are present
	useCollect(ctx, st, pool)               // the daily collection, only while a CoinGecko key is present
	useSocial(ctx, st, pool)                // Telegram and Discord counts, once a day for coins people have
	useResolve(srv, st, pool)               // the paste box: GET /api/resolve, public with fair use
	dk := useCoins(srv, st, pool)           // the coin door: GET /api/coins/{q}, public, never starts a note
	useCoinResearch(ctx, srv, st, pool, dk) // research engine builder's: GET /api/coin/{q}/research, shared by coin (coinresearch.go)
	useCoinOpens(srv, pool, dk)             // the new coins a visitor opens a day; their own always open (coinopen.go)
	useRecord(srv, st, pool)                // the Record: GET /api/record, public, Mandate's own notes and their 7-day results
	useResearchDoor(srv, pool)              // the research pages' door to the engine: /api/research/
	if rs := useResearch(pool); rs != nil { // the engine's AI spend, counted under the one daily ceiling
		loops.Go(ctx, "ai-spend", func(ctx context.Context) { keepEngineSpend(ctx, pool, rs.SpentToday) })
	}
	useAdmin(srv, st, pool)    // the operator's controls (admin token): /api/admin/
	useWallets(srv, st, pool)  // Holdings: GET /api/wallets/{address}, public, never starts a note
	useSales(srv, pool)        // the prepared sale, parked: mounted only with MANDATE_SALE=on
	useActivity(srv, pool, dk) // Activity: GET /api/activity, public; How it works' facts: GET /api/guide
	useLimits(srv, pool)       // every public route per visitor and per wallet; the AI work's daily ceiling (limits.go)

	loops.Go(ctx, "check", func(ctx context.Context) { checkLoop(ctx, st, runner, time.Duration(checkMinutes)*time.Minute) })
	loops.Go(ctx, "sessions", guard.PruneLoop)
	api.UseRuns(ctx, srv, time.Minute) // investigations: routes and the station loop
	sug := api.UseSuggestions(ctx, srv, cgc.Live, time.Minute)
	standingSvc := &standing.Service{Store: st, CG: cgc, AIOn: func() bool { return keys.Has(keys.Gemini) }, AgentVersion: app.Slug + "/" + app.Version}
	// The closer look is the team's investigation: it reads the team's
	// signers, waiting time and activity and each coin's research, and its
	// decisions drive the suggestions (code still sizes every number).
	standingSvc.ReadTeam = readTeamForReview
	standingSvc.Research = func(ctx context.Context, mint string) (holdings.ConditionsSum, bool) {
		if srv.CoinConditions == nil {
			return holdings.ConditionsSum{}, false
		}
		return srv.CoinConditions(ctx, mint)
	}
	standingSvc.OnSigners = func(ctx context.Context, teamID int64) {
		if err := sug.FollowSigners(ctx, teamID); err != nil {
			log.Printf("signers suggestion: team %d: %v", teamID, err)
		}
	}
	sales := &station.Station{Store: st}
	standingSvc.OnPropose = func(ctx context.Context, teamID, reviewID int64, mint string) {
		if _, err := sales.Reinvestigate(ctx, teamID, mint); err != nil {
			log.Printf("closer look %d: look again: %v", reviewID, err)
		}
	}
	api.RegisterStanding(srv, standingSvc) // vault review, drafted policy, past cases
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
	// on SIGTERM: no new connections, and the requests in flight finish
	// (at most ShutdownDrain; compose's stop_grace_period is a little longer)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), ShutdownDrain)
		defer cancel()
		if err := hs.Shutdown(sctx); err != nil {
			log.Printf("%s: stopped before every request finished: %v", app.Name, err)
		}
	}()
	log.Printf("%s %s listening on %s (%s)", app.Name, app.Version, addr, mode().Reason)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("%s: %v", app.Name, err)
	}
	<-drained // ListenAndServe returns at once on Shutdown; wait for the requests
}

// ShutdownDrain is how long the requests in flight may take to finish
// once Mandate is asked to stop.
const ShutdownDrain = 60 * time.Second

func mode() api.Mode {
	m := api.Mode{Network: "mainnet"}
	switch {
	case len(missingKeys()) > 0:
		return setupMode()
	default:
		m.Mode = "live"
		m.Reason = app.Name + " checks your rules, looks into a broken one and suggests the change; a member proposes and approves it in Squads."
	}
	return m
}

// makeKeys quietly creates, on first start, the keys the app can make for
// itself (the master key that hashes visitors' addresses, and the token the
// worker uses) when they have no value, and says so in the log. It never
// overwrites one.
func makeKeys() {
	for _, k := range []struct{ name, what string }{
		{keys.Master, "master key (hashes visitors' addresses for the daily limits)"},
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
