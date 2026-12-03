// Command mandate is the core server: the API, the hourly check loop and,
// with no CoinGecko key, replay mode on the fixture set with a seeded demo
// team. Keys are read from MANDATE_<NAME>_FILE at each use (internal/keys).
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
	"github.com/mide-clp/mandate/internal/seed"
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

	pool, err := db.ConnectTo(ctx, store.PublicPath(db.DSNFrom("MANDATE_DATABASE_URL", "MANDATE_PGPASSWORD_FILE")))
	if err != nil {
		log.Fatalf("%s: database: %v", app.Name, err)
	}
	defer pool.Close()
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		log.Fatalf("%s: migrations: %v", app.Name, err)
	}
	st := store.New(pool)
	if _, err := st.SeedModelPolicy(ctx, models.Default()); err != nil {
		log.Fatalf("%s: model policy: %v", app.Name, err)
	}

	dir, label := fixturesDir()
	cgKey := func() string { return keys.Value(keys.CoinGecko) }
	cgc := cg.New(cgKey, dir, st)
	replay := cgc.Replaying()
	var chain chainread.Reader
	if replay {
		chain = &chainread.Replay{Dir: dir}
	} else {
		chain = &chainread.Live{URLFn: func() string { return keys.Value(keys.SolanaRPC) }}
	}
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
		Mode:           func(ctx context.Context) api.Mode { return mode(replay, dir, label) },
		InternalToken:  func() string { return keys.Value(keys.Internal) },
		RecordInternal: env("RECORD_INTERNAL", ""),
	}

	if replay {
		if err := bootReplay(ctx, st, runner, dir); err != nil {
			log.Printf("%s: replay boot: %v", app.Name, err)
		}
	}
	loops.Go(ctx, "check", func(ctx context.Context) { checkLoop(ctx, st, runner, time.Duration(checkMinutes)*time.Minute) })
	loops.Go(ctx, "sessions", guard.PruneLoop)
	stn := api.UseRuns(ctx, srv, time.Minute) // investigations: routes and the station loop
	api.UseProposals(ctx, srv, !replay, time.Minute)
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

	addr := env("ADDR", ":8803")
	hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	if replay {
		playInvestigation(ctx, srv, stn, dir)
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	log.Printf("%s %s listening on %s (%s)", app.Name, app.Version, addr, mode(replay, dir, label).Reason)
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
		m.Reason = "No CoinGecko key is set, so " + app.Name + " runs on synthetic data."
		b := "Synthetic data. Nothing here is live; nothing is signed or sent."
		if label == "recorded" {
			on := recordedOn(dir)
			m.RecordedOn = &on
			b = "Recorded on " + on + ". Prices are CoinGecko's answers from that day; the vault is made up. Nothing here is live; nothing is signed or sent."
			m.Reason = "No CoinGecko key is set, so " + app.Name + " replays answers recorded on " + on + "."
		}
		m.Banner = &b
	case !keys.Has(keys.Gemini):
		m.Mode, m.DataLabel = "watch_only", "live"
		m.Reason = "There is no AI key, so " + app.Name + " checks the policy but does not investigate."
	case env("PROPOSE", "") != "on":
		m.Mode, m.DataLabel = "watch_and_memo", "live"
		m.Reason = app.Name + " checks the policy and investigates breaches. Filing proposals is off."
	default:
		m.Mode, m.DataLabel = "live", "live"
		m.Reason = app.Name + " checks, investigates and files proposals for the signers to decide."
	}
	return m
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
