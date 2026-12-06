package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/mandate/internal/admin"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/fingerprint"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/thesis"
	"github.com/mide-clp/mandate/internal/vault"
	"github.com/mide-clp/mandate/internal/watchset"
)

// The analyst's notes and their fingerprints. They run
// in the core of any install that has the keys (a CoinGecko key, a Gemini
// key for the worker, a Solana RPC and, for fingerprints, the agent's key),
// and on their own in the analyst service (MANDATE_ONLY=analyst), which
// keeps the keyless preview keyless. Settings, from the environment:
//
//	MANDATE_NOTES_DAILY_USD      the notes' daily AI limit in dollars (5.00, at most 10)
//	MANDATE_NOTES_PER_DAY        notes started a day at most (40)
//	MANDATE_NOTES_CG_PER_DAY     CoinGecko calls the notes may make a day (278)
//	MANDATE_NOTES_WALLETS_PER_DAY  signed-in owners' wallets passed a day at most (10; 0 passes none)
//	MANDATE_BATCH_HOUR           the UTC hour each day's batch of the watch set starts (9)
//	MANDATE_BATCH_START          the first batch day, which is also the day the watch set is frozen (2026-12-05)
//
// Notes are started only by the watch set's batches (internal/watchset):
// day 1 is ranks 1 to 20, day 2 ranks 21 to 40, day 3 ranks 41 to 60, each at MANDATE_BATCH_HOUR, never twice. By
// hand: mandate notes batch --day N. And by the owner_notes loop, every
// 15 minutes (notes.OwnerEvery): a note on each judged holding of a wallet
// whose owner opened its Holdings signed in with it in the last 7 days,
// each wallet once a day, at most MANDATE_NOTES_WALLETS_PER_DAY wallets a
// day (internal/notes owners.go).
//	MANDATE_FINGERPRINT          off (default) or on: send each note's memo to Solana
//	MANDATE_FINGERPRINT_CLUSTER  the cluster memos may go to (mainnet-beta)

// notesDailyLimit is the service's ceiling on the notes' daily AI limit.
const notesDailyLimit = 10.0

// followHoldingRules keeps the holdings rules in force in step with what
// an admin wallet saved (public.settings, key holdings_rules), read at
// start and every minute after; with nothing saved they are the
// environment's.
var followRules sync.Once

func followHoldingRules(pool *pgxpool.Pool) {
	followRules.Do(func() {
		load := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if r, ok, err := admin.SavedRules(ctx, pool); err == nil {
				if ok {
					holdingrules.Use(&r)
				} else {
					holdingrules.Use(nil)
				}
			}
		}
		load()
		go func() {
			for range time.Tick(time.Minute) {
				load()
			}
		}()
	})
}

func notesService(st *store.Store, pool *pgxpool.Pool) (*notes.Service, *cg.Client) {
	followHoldingRules(pool)
	counter := fairuse.PGCounter{Pool: pool}
	perDay := notesCGPerDay()
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, st)
	cgc.Allow = func(ctx context.Context) error {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		if _, ok, err := counter.Incr(ctx, day, "notes", "coingecko", perDay); err != nil {
			return err
		} else if !ok {
			return errors.New("the notes' CoinGecko calls for today are used")
		}
		return nil
	}
	daily := 5.0
	if v, err := strconv.ParseFloat(env("NOTES_DAILY_USD", ""), 64); err == nil && v >= 0 {
		daily = min(v, notesDailyLimit)
	}
	chain := &chainread.Live{URLFn: func() string { return keys.Value(keys.SolanaRPC) }}
	measures, reader := notesMeasures(cgc)
	svc := &notes.Service{DB: notes.DB{Pool: pool}, Chain: chain, Market: cgc, Measures: measures, Stables: check.DefaultStables,
		DailyUSD: daily, PerNoteUSD: perNoteUSD(), AllLeft: func(ctx context.Context) (float64, bool) { return aiLeft(ctx, pool) }, PerDay: envInt("NOTES_PER_DAY", 40), OwnersPerDay: ownersPerDay(),
		Ready: func() (bool, string) {
			switch {
			case !cgc.Live():
				return false, "no CoinGecko key; notes are written only on live data"
			case !keys.Has(keys.Gemini):
				return false, "no Gemini key; no note is written"
			}
			return true, ""
		},
		// Stop everything, or the notes switched off by an admin wallet
		Killed: func(ctx context.Context) bool {
			return st.ServicePaused(ctx, "kill_switch") || st.ServicePaused(ctx, "pause_notes")
		},
		ModelInfo: func(ctx context.Context) any { _, mp := st.ActiveModelPolicy(ctx); return mp },
	}
	if reader != nil {
		svc.Reader = reader
	}
	svc.Bring = bringHolding(pool) // a signed-in wallet's researched holdings, read each day, go to the research engine
	// MANDATE_THESIS=on: the thesis engine writes the notes (fact pack,
	// thesis build, the daily predicate check; internal/thesis). Off (the
	// default), notes are written and checked as before.
	if thesisOn() {
		svc.Thesis = &thesis.Service{DB: thesis.DB{Pool: pool}, Notes: svc, CG: cgc, Killed: svc.Killed, Policy: svc.ModelInfo}
	}
	return svc, cgc
}

// thesisOn is MANDATE_THESIS=on, or =facts (the worker then builds fact
// packs only and calls no AI model).
func thesisOn() bool {
	v := strings.ToLower(env("THESIS", "off"))
	return v == "on" || v == "facts"
}

// thesisOf is the notes' thesis engine, or nil when it is off.
func thesisOf(svc *notes.Service) *thesis.Service {
	t, _ := svc.Thesis.(*thesis.Service)
	return t
}

// ownersPerDay is MANDATE_NOTES_WALLETS_PER_DAY: how many signed-in owners'
// wallets are passed a day (notes.DefaultOwnersPerDay; 0 passes none).
func ownersPerDay() int {
	if n, err := strconv.Atoi(env("NOTES_WALLETS_PER_DAY", "")); err == nil && n >= 0 {
		return n
	}
	return notes.DefaultOwnersPerDay
}

// batchStart and batchHour are the batches' first day and UTC hour.
func batchStart() time.Time {
	if t, err := time.Parse("2006-01-02", env("BATCH_START", "")); err == nil {
		return t.UTC()
	}
	return watchset.DefaultStart
}

func batchHour() int {
	if h, err := strconv.Atoi(env("BATCH_HOUR", "")); err == nil && h >= 0 && h <= 23 {
		return h
	}
	return watchset.DefaultHour
}

// batchRunner is the watch set's freezer and batches over the notes.
func batchRunner(pool *pgxpool.Pool, svc *notes.Service, cgc *cg.Client) *watchset.Runner {
	start := batchStart()
	fz := &watchset.Freezer{CG: cgc, Pool: pool, Day: start, Live: cgc.Live}
	return &watchset.Runner{Pool: pool, Freezer: fz, Notes: svc, Start: start, Hour: batchHour()}
}

// notesLoops starts the watch set's batches and the fingerprint loop.
func notesCGPerDay() int { return envInt("NOTES_CG_PER_DAY", 278) }

// notesCallsLeft is how many of the notes' CoinGecko calls remain today.
func notesCallsLeft(pool *pgxpool.Pool) func(context.Context) int {
	counter := fairuse.PGCounter{Pool: pool}
	return func(ctx context.Context) int {
		n, err := counter.Count(ctx, time.Now().UTC().Truncate(24*time.Hour), "notes", "coingecko")
		if err != nil {
			return 0
		}
		return notesCGPerDay() - n
	}
}

// dailyHour is the UTC hour from which the daily check (M5) runs: after the
// day's batch (09:00) and the daily collection (10:00).
func dailyHour() int { return envInt("DAILY_HOUR", 11) }

func notesLoops(ctx context.Context, pool *pgxpool.Pool, svc *notes.Service, b *watchset.Runner) {
	loops.Go(ctx, "daily", func(ctx context.Context) {
		for {
			if time.Now().UTC().Hour() >= dailyHour() {
				_ = loops.Run(ctx, pool, "daily", time.Now, func() error {
					dctx, cancel := context.WithTimeout(ctx, time.Hour)
					defer cancel()
					th := thesisOf(svc)
					if th == nil {
						res, err := svc.DailyCheck(dctx, notesCallsLeft(pool))
						if err != nil {
							log.Printf("notes: daily check: %s", clients.RedactText(err.Error()))
						} else if res.Conditions > 0 {
							log.Printf("notes: daily check: %s", res)
						}
						return nil
					}
					if n, err := th.QueueDaily(dctx); err != nil {
						log.Printf("thesis: daily check: %s", clients.RedactText(err.Error()))
					} else if n > 0 {
						log.Printf("thesis: daily check queued for %d coins", n)
					}
					return nil
				})
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Minute):
			}
		}
	})
	loops.Go(ctx, "batches", func(ctx context.Context) {
		for {
			var wait time.Duration
			_ = loops.Run(ctx, pool, "batches", time.Now, func() error {
				bctx, cancel := context.WithTimeout(ctx, time.Hour)
				defer cancel()
				wait = b.Tick(bctx)
				return nil
			})
			if wait <= 0 {
				wait = time.Minute
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	})
	// signed-in owners' wallets (notes.PassOwners): every OwnerEvery, within
	// its caps. With no keys, canQueue says no and the
	// pass records why, so Holdings tells the owner.
	loops.Go(ctx, "owner_notes", func(ctx context.Context) {
		for {
			_ = loops.Run(ctx, pool, "owner_notes", time.Now, func() error {
				octx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				if n, err := svc.PassOwners(octx); err != nil {
					log.Printf("notes: signed-in wallets: %s", clients.RedactText(err.Error()))
				} else if n > 0 {
					log.Printf("notes: signed-in wallets: %d notes started", n)
				}
				return nil
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(notes.OwnerEvery):
			}
		}
	})
	// today's notes the AI provider turned away, tried again once it answers
	// again (retry.go), and one log line per batch whose notes failed
	retryLoop(ctx, pool, svc)
	// the 7-day results, through the notes' CoinGecko client
	if c, ok := b.Freezer.CG.(*cg.Client); ok && c != nil {
		gradeLoop(ctx, pool, noteGrader(pool, c))
	}
	fl := &fingerprint.Loop{Pool: pool, On: func() bool { return strings.EqualFold(env("FINGERPRINT", "off"), "on") },
		Sender: fingerprintSender, Cluster: env("FINGERPRINT_CLUSTER", fingerprint.Mainnet), MaxPerPass: 12}
	loops.Go(ctx, "fingerprint", func(ctx context.Context) {
		for {
			if err := fl.Pass(ctx); err != nil {
				log.Printf("fingerprint: %s", clients.RedactText(err.Error()))
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	})
}

// fingerprintSender loads the agent's key and the RPC at each pass, so a
// key or URL added later is used without a restart. No key file: nil.
func fingerprintSender(ctx context.Context) (*fingerprint.Sender, string, error) {
	path := keys.Path(keys.AgentKey)
	if path == "" {
		return nil, "", nil
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}
	signer, err := hotkey.Load(path)
	if err != nil {
		return nil, "", err
	}
	if err := signer.SelfCheck(); err != nil {
		return nil, "", err
	}
	u := keys.Value(keys.SolanaRPC)
	if u == "" {
		u = chainread.PublicRPC
	}
	rpc := vault.NewClient(u, &http.Client{Timeout: 20 * time.Second})
	var g string
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := rpc.Call(cctx, "getGenesisHash", []any{}, &g); err != nil {
		return nil, "", errors.New(clients.RedactText(err.Error()))
	}
	cluster, err := fingerprint.ClusterOf(g, u)
	if err != nil {
		return nil, "", err
	}
	return &fingerprint.Sender{RPC: rpc, Signer: signer}, cluster, nil
}

// runAnalyst is the analyst service (MANDATE_ONLY=analyst): the notes, their
// worker routes and their fingerprints, and nothing else of the core. It
// serves on the compose network only.
func runAnalyst(ctx context.Context, pool *pgxpool.Pool, st *store.Store) {
	if _, err := keys.Ensure(keys.Internal); err != nil {
		log.Printf("%s: the worker token: %v", app.Name, err)
	}
	svc, cgc := notesService(st, pool)
	notesLoops(ctx, pool, svc, batchRunner(pool, svc, cgc))
	internal := http.NewServeMux()
	svc.Internal(internal)
	if th := thesisOf(svc); th != nil {
		th.Internal(internal)
	}
	internal.HandleFunc("GET /internal/controls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		killed := st.ServicePaused(r.Context(), "kill_switch")
		_, _ = w.Write([]byte(`{"killed":` + strconv.FormatBool(killed) + `,"investigate_paused":false,"budget_left_usd":null}`))
	})
	gated := gateAI(pool, internal)
	top := http.NewServeMux()
	top.Handle("/internal/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := keys.Value(keys.Internal)
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if want == "" || !ok || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			http.Error(w, `{"error":"internal_only"}`, http.StatusUnauthorized)
			return
		}
		gated.ServeHTTP(w, r)
	}))
	top.Handle("/api/notes/", svc.Handler())
	// the container's healthcheck: the service answers and reaches its database
	top.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, `{"ok":false}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	addr := env("ADDR", ":8803")
	hs := &http.Server{Addr: addr, Handler: top, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	log.Printf("%s %s analyst service listening on %s", app.Name, app.Version, addr)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("%s: %v", app.Name, err)
	}
}

// useNotes adds the notes to the full core: the read routes (public,
// outside sign-in), the worker's routes and the loops. The fixed list of
// coins the daily notes are written on is never served: a person sees
// only the notes and their results. With no keys the loops say why once and
// wait; the watch set is frozen only from live answers.
func useNotes(ctx context.Context, srv *api.Server, st *store.Store, pool *pgxpool.Pool) {
	svc, cgc := notesService(st, pool)
	srv.AddInternal(svc.Internal)
	if th := thesisOf(svc); th != nil {
		srv.AddInternal(th.Internal)
	}
	srv.NotesHandler = svc.Handler()
	// MANDATE_CORE_NOTES=off: the pages only; the batches and fingerprints
	// run in the analyst service (compose profile analyst) instead.
	if strings.EqualFold(env("CORE_NOTES", "on"), "off") {
		log.Printf("%s: notes: batches and fingerprints run elsewhere (MANDATE_CORE_NOTES=off)", app.Name)
		return
	}
	notesLoops(ctx, pool, svc, batchRunner(pool, svc, cgc))
}

// perNoteUSD is MANDATE_NOTE_MAX_USD: the most one note may cost in AI
// calls (notes.DefaultPerNoteUSD, 0.06).
func perNoteUSD() float64 {
	if v, err := strconv.ParseFloat(env("NOTE_MAX_USD", ""), 64); err == nil && v > 0 {
		return v
	}
	return notes.DefaultPerNoteUSD
}
