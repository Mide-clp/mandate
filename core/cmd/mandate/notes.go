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
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/loops"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/app"
	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/fingerprint"
	"github.com/mide-clp/mandate/internal/keys"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// The analyst's notes and their fingerprints (PLAN-v3 M3, M4, M6). They run
// in the core of any install that has the keys (a CoinGecko key, a Gemini
// key for the worker, a Solana RPC and, for fingerprints, the agent's key),
// and on their own in the analyst service (MANDATE_ONLY=analyst), which
// keeps the keyless preview keyless. Settings, from the environment:
//
//	MANDATE_NOTES_DAILY_USD      the notes' daily AI limit in dollars (5.00, at most 10)
//	MANDATE_NOTES_PER_DAY        notes started a day at most (40)
//	MANDATE_NOTES_CG_PER_DAY     CoinGecko calls the notes may make a day (330)
//	MANDATE_NOTES_MINUTES        minutes between passes over the wallets (30)
//	MANDATE_DEMO_WALLET_FILE     the wallet whose holdings get notes (several: separated by spaces)
//	MANDATE_FINGERPRINT          off (default) or on: send each note's memo to Solana
//	MANDATE_FINGERPRINT_CLUSTER  the cluster memos may go to (mainnet-beta)

// notesDailyLimit is the service's ceiling on the notes' daily AI limit.
const notesDailyLimit = 10.0

func notesService(st *store.Store, pool *pgxpool.Pool, dir string) *notes.Service {
	counter := fairuse.PGCounter{Pool: pool}
	perDay := envInt("NOTES_CG_PER_DAY", 330)
	cgc := cg.New(func() string { return keys.Value(keys.CoinGecko) }, dir, st)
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
		DailyUSD: daily, PerDay: envInt("NOTES_PER_DAY", 40),
		Wallets: func() []string { return strings.Fields(strings.ReplaceAll(keys.Value(keys.DemoWallet), ",", " ")) },
		Ready: func() (bool, string) {
			switch {
			case cgc.Replaying():
				return false, "no CoinGecko key; notes are written only on live data"
			case !keys.Has(keys.Gemini):
				return false, "no Gemini key; no note is written"
			}
			return true, ""
		},
		Killed:    func(ctx context.Context) bool { return st.ServicePaused(ctx, "kill_switch") },
		ModelInfo: func(ctx context.Context) any { _, mp := st.ActiveModelPolicy(ctx); return mp },
	}
	if reader != nil {
		svc.Reader = reader
	}
	return svc
}

// notesLoops starts the pass over the wallets and the fingerprint loop.
func notesLoops(ctx context.Context, pool *pgxpool.Pool, svc *notes.Service) {
	every := time.Duration(envInt("NOTES_MINUTES", 30)) * time.Minute
	loops.Go(ctx, "notes", func(ctx context.Context) {
		for {
			_ = loops.Run(ctx, pool, "notes", time.Now, func() error {
				pctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
				defer cancel()
				_, err := svc.Pass(pctx, false)
				if err != nil {
					log.Printf("notes: %s", clients.RedactText(err.Error()))
				}
				return err
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(every):
			}
		}
	})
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
	rpc := wallet.NewClient(u, &http.Client{Timeout: 20 * time.Second})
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
	dir, _ := fixturesDir()
	svc := notesService(st, pool, dir)
	notesLoops(ctx, pool, svc)
	internal := http.NewServeMux()
	svc.Internal(internal)
	internal.HandleFunc("GET /internal/controls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		killed := st.ServicePaused(r.Context(), "kill_switch")
		_, _ = w.Write([]byte(`{"killed":` + strconv.FormatBool(killed) + `,"investigate_paused":false,"budget_left_usd":null}`))
	})
	top := http.NewServeMux()
	top.Handle("/internal/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := keys.Value(keys.Internal)
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if want == "" || !ok || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			http.Error(w, `{"error":"internal_only"}`, http.StatusUnauthorized)
			return
		}
		internal.ServeHTTP(w, r)
	}))
	top.Handle("/api/notes/", svc.Handler())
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
// outside sign-in), the worker's routes and the loops. With no keys the
// loops say why once and wait.
func useNotes(ctx context.Context, srv *api.Server, st *store.Store, pool *pgxpool.Pool, dir string) {
	svc := notesService(st, pool, dir)
	srv.AddInternal(svc.Internal)
	srv.NotesHandler = svc.Handler()
	notesLoops(ctx, pool, svc)
}
