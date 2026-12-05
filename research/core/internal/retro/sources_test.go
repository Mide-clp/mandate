package retro

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestCheckSources(t *testing.T) {
	var fetches int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&fetches, 1)
		switch r.URL.Path {
		case "/same":
			_, _ = w.Write([]byte("stable body"))
		case "/changed":
			_, _ = w.Write([]byte("new body"))
		case "/gone":
			http.NotFound(w, r)
		case "/first":
			_, _ = w.Write([]byte("first seen"))
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	svc := clients.NewTestClients(srv.URL)
	store := newMemStore()
	store.sources = []Source{
		{EvidenceID: 1, URL: srv.URL + "/same", BaselineHash: sha("stable body")},
		{EvidenceID: 2, URL: srv.URL + "/same", BaselineHash: sha("stable body")}, // same URL, fetched once
		{EvidenceID: 3, URL: srv.URL + "/changed", BaselineHash: sha("old body")},
		{EvidenceID: 4, URL: srv.URL + "/gone", BaselineHash: sha("whatever")},
		{EvidenceID: 5, URL: srv.URL + "/first"}, // no stored hash: first check sets the baseline
	}
	ctx := context.Background()
	now := day0.Add(time.Hour)
	n, err := CheckSourcesWith(ctx, store, svc.HTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Fatalf("want 5 rows recorded, got %d", n)
	}
	if got := atomic.LoadInt32(&fetches); got != 4 {
		t.Errorf("want 4 fetches (one per distinct URL), got %d", got)
	}
	want := map[int64]string{1: "alive", 2: "alive", 3: "changed", 4: "gone", 5: "alive"}
	for _, c := range store.checks {
		if c.Status != want[c.EvidenceID] {
			t.Errorf("evidence %d: want %s got %s", c.EvidenceID, want[c.EvidenceID], c.Status)
		}
		if c.EvidenceID == 3 && c.Hash != sha("new body") {
			t.Errorf("changed row must carry the new hash")
		}
		if c.EvidenceID == 4 && c.HTTPStatus != 404 {
			t.Errorf("gone row must carry the status, got %d", c.HTTPStatus)
		}
	}

	// The same day again: everything is already checked, nothing fetched.
	atomic.StoreInt32(&fetches, 0)
	n, err = CheckSourcesWith(ctx, store, svc.HTTP, now.Add(6*time.Hour))
	if err != nil || n != 0 || atomic.LoadInt32(&fetches) != 0 {
		t.Errorf("same day must be a no-op: n=%d fetches=%d err=%v", n, fetches, err)
	}

	// Next day: evidence 5's baseline is its first hash, and the memo was
	// reset so bodies are refetched.
	n, err = CheckSourcesWith(ctx, store, svc.HTTP, now.AddDate(0, 0, 1))
	if err != nil || n != 5 {
		t.Fatalf("next day: n=%d err=%v", n, err)
	}
	if atomic.LoadInt32(&fetches) != 4 {
		t.Errorf("next day must refetch each URL once, got %d", fetches)
	}
	last := store.checks[len(store.checks)-1]
	if last.EvidenceID != 5 || last.Status != "alive" {
		t.Errorf("evidence 5 against its own first hash must be alive: %+v", last)
	}
}
