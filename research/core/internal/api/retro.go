package api

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/retro"
	"github.com/mide-clp/mandate/research/platform/go/loops"
)

// retroRunTimeout bounds one manual pass.
const retroRunTimeout = 30 * time.Minute

// retroState is the one manual retro pass that may run at a time.
type retroState struct {
	mu      sync.Mutex
	running bool
	started time.Time
	// run is the pass; tests replace it. Default: retro.RunOnce on the
	// live market, recorded in loop_runs as the daily pass is.
	run func(ctx context.Context, now time.Time) error
}

func (s *Server) retroRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/retro/run", s.retroRun)
}

// retroRun starts one retro pass now (snapshots, source checks, grading
// with the risk grader), the same pass as the daily 00:50 one; the token is
// required like every write. It answers at once: 202 when started, 409
// when a manual pass is already running. The pass calls data services
// only, never an AI service.
func (s *Server) retroRun(w http.ResponseWriter, r *http.Request) {
	st := &s.retro
	st.mu.Lock()
	if st.running {
		started := st.started
		st.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": "a retro pass is already running", "started_at": started})
		return
	}
	run := st.run
	if run == nil {
		if s.clients == nil {
			st.mu.Unlock()
			writeErr(w, http.StatusServiceUnavailable, "no data services configured for the retro")
			return
		}
		pool, svc := s.pool, s.clients
		run = func(ctx context.Context, now time.Time) error {
			return loops.Run(ctx, pool, retro.LoopName, loops.Now, func() error {
				retro.RunOnce(ctx, retro.NewPGStore(pool), retro.NewLiveMarket(svc), svc.HTTP, now)
				return nil
			})
		}
	}
	now := time.Now().UTC()
	st.running, st.started = true, now
	st.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), retroRunTimeout)
		defer cancel()
		defer func() {
			st.mu.Lock()
			st.running = false
			st.mu.Unlock()
		}()
		if err := run(ctx, now); err != nil {
			log.Printf("retro: manual pass: %v", err)
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true, "started_at": now})
}
