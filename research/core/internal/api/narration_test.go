package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/narrate"
	"github.com/mide-clp/mandate/research/platform/go/events"
)

// TestNeedsAgree is the narration skill's agreement rule: GET /api/needs_you
// (decisions) and narrate.CountsFrom's fold over the events must name the
// same open rows. It reads the dev database named by NARRATE_DEV_DSN and
// skips without it.
func TestNeedsAgree(t *testing.T) {
	dsn := os.Getenv("NARRATE_DEV_DSN")
	if dsn == "" {
		t.Skip("NARRATE_DEV_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := New(pool, "", "")
	rows, err := s.decisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var fromQueue []string
	for _, d := range rows {
		fromQueue = append(fromQueue, d.Kind+":"+d.EntityID)
	}
	stored, err := events.Since(ctx, pool, time.Now().Add(-90*24*time.Hour), 200000)
	if err != nil {
		t.Fatal(err)
	}
	var evs []narrate.Event
	for _, e := range stored {
		evs = append(evs, narrate.FromEvent(e))
	}
	var fromEvents []string
	for _, n := range narrate.OpenNeeds(narrate.RenderAll(evs), time.Now()) {
		fromEvents = append(fromEvents, n.Key())
	}
	sort.Strings(fromQueue)
	sort.Strings(fromEvents)
	if strings.Join(fromQueue, ",") != strings.Join(fromEvents, ",") {
		t.Errorf("needs_you %v\nevents    %v", fromQueue, fromEvents)
	}
}

// TestHomeEndpointsDev reads the Home endpoints from the dev database named
// by NARRATE_DEV_DSN (GETs only, nothing is written) and checks each body's
// top-level keys against the skills.
func TestHomeEndpointsDev(t *testing.T) {
	dsn := os.Getenv("NARRATE_DEV_DSN")
	if dsn == "" {
		t.Skip("NARRATE_DEV_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	h := New(pool, "", "").Handler()
	want := map[string][]string{
		"/api/needs_you":           {"rows", "running_bundles", "first_run", "last_decision", "next_expected"},
		"/api/digest":              {"label", "headline", "quiet", "sentences", "footer", "mark", "link", "tiles", "counts"},
		"/api/jobs?envelope=1":     {"rows", "next_expected"},
		"/api/confirm/stop":        {"title", "body", "back_out", "confirm", "running_jobs", "queued_jobs", "spent_today", "spent_today_text"},
		"/api/confirm/resume":      {"title", "body", "back_out", "confirm", "estimate", "daily_remaining"},
		"/api/search?q=pa&limit=3": {"hits"},
	}
	for path, keys := range want {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		for _, k := range keys {
			if _, ok := body[k]; !ok {
				t.Errorf("%s: no %q in %s", path, k, rec.Body.String())
			}
		}
		if testing.Verbose() {
			b := rec.Body.String()
			if len(b) > 1500 {
				b = b[:1500]
			}
			t.Logf("%s\n%s", path, b)
		}
	}
}

func TestProviderPhraseCutReason(t *testing.T) {
	// The worker keeps the first few hundred characters, so Gemini's long quota message arrives without its closing quote.
	reason := "OneShotError: gemini 429: {\n  \"error\": {\n    \"code\": 429,\n    \"message\": \"You exceeded your current quota, please check your plan and billing details. For more information on this error, head to: https://ai.dev/rate-limit. \\n* Quota ex"
	code, phrase := providerPhrase(reason)
	if code != 429 || phrase != "You exceeded your current quota, please check your plan and billing details" {
		t.Fatalf("providerPhrase = %d, %q", code, phrase)
	}
	if got := narrate.Cause(code, phrase); got != "out of quota" {
		t.Fatalf("Cause = %q, want out of quota", got)
	}
}
