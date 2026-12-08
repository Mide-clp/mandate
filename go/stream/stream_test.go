package stream

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/dbtest"
)

func TestMemStoreRing(t *testing.T) {
	ctx := context.Background()
	m := NewMemStore(3)
	for i := 0; i < 5; i++ {
		if _, err := m.Append(ctx, "t", []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	rows, _ := m.After(ctx, 0, 10)
	if len(rows) != 3 || rows[0].ID != 3 || rows[2].ID != 5 {
		t.Fatalf("rows %+v", rows)
	}
	rows, _ = m.After(ctx, 4, 10)
	if len(rows) != 1 || rows[0].ID != 5 {
		t.Fatalf("after 4: %+v", rows)
	}
	if last, _ := m.Last(ctx); last != 5 {
		t.Fatalf("last %d", last)
	}
}

func TestTopicFilter(t *testing.T) {
	f := topicFilter("fill., kill")
	for topic, want := range map[string]bool{"fill.recorded": true, "kill": true, "killer": false, "other": false} {
		if f(topic) != want {
			t.Fatalf("%s: want %v", topic, want)
		}
	}
	if !topicFilter("")("anything") {
		t.Fatal("empty filter keeps everything")
	}
}

// sse reads messages from one connection on a goroutine.
// Each message is its "id|event|data" lines, joined by "|".
// The goroutine makes sure that no buffered message is lost between reads.
type sse struct{ msgs chan string }

func open(t *testing.T, srv *httptest.Server, path, lastID string) *sse {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // runs before srv.Close and stops the handler
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	s := &sse{msgs: make(chan string, 100)}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		var cur []string
		for sc.Scan() {
			if line := sc.Text(); line != "" {
				cur = append(cur, line)
				continue
			}
			if len(cur) > 0 && strings.HasPrefix(cur[0], "id: ") {
				s.msgs <- strings.Join(cur, "|")
			}
			cur = nil
		}
	}()
	return s
}

func (s *sse) next(t *testing.T, n int) []string {
	t.Helper()
	var out []string
	for len(out) < n {
		select {
		case m := <-s.msgs:
			out = append(out, m)
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out with %v", out)
		}
	}
	return out
}

func exercise(t *testing.T, s *Stream) {
	ctx := context.Background()
	srv := httptest.NewServer(s.Handler(Options{PollEvery: 50 * time.Millisecond}))
	t.Cleanup(srv.Close)
	first, _ := s.Emit(ctx, "fill.recorded", map[string]int{"n": 1})
	s.Emit(ctx, "other", map[string]int{"n": 2})

	// A new connection gets the backlog, then live rows.
	live := open(t, srv, "/", "")
	if got := live.next(t, 2); !strings.Contains(got[0], `"n":1`) || !strings.Contains(got[1], "event: other") {
		t.Fatalf("backlog %v", got)
	}
	s.Emit(ctx, "fill.recorded", map[string]int{"n": 3})
	if got := live.next(t, 1); !strings.Contains(got[0], `"n":3`) {
		t.Fatalf("live %v", got)
	}

	// A reconnect with Last-Event-ID gets only the later rows, with the topic filter.
	again := open(t, srv, "/?topic=fill.", itoa(first.ID))
	if got := again.next(t, 1); !strings.Contains(got[0], `"n":3`) || !strings.Contains(got[0], "event: fill.recorded") {
		t.Fatalf("replay %v", got)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestStreamMem(t *testing.T) { exercise(t, New(NewMemStore(100))) }

func TestStreamPG(t *testing.T) {
	dsn := dbtest.Fresh(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	exercise(t, New(PGStore{Pool: pool}))
}

// A reader never sees a row while a lower id is not committed.
// Thus its cursor cannot move past a row that commits late.
func TestPGStoreCommitsInIDOrder(t *testing.T) {
	dsn := dbtest.Fresh(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := PGStore{Pool: pool}
	inserted, release := make(chan struct{}), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce) // runs before pool.Close, so a failed check never leaves a transaction open
	first := make(chan error, 1)
	go func() {
		_, err := s.append(ctx, "t", json.RawMessage(`1`), func() { close(inserted); <-release })
		first <- err
	}()
	<-inserted
	second := make(chan error, 1)
	go func() { _, err := s.Append(ctx, "t", json.RawMessage(`2`)); second <- err }()
	time.Sleep(300 * time.Millisecond) // without the lock, the second writer commits in this time
	seen, err := s.After(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 0 {
		t.Fatalf("a reader saw %d row(s) while id 1 was uncommitted; its cursor would skip id 1", len(seen))
	}
	releaseOnce()
	for _, ch := range []chan error{first, second} {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.After(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID >= all[1].ID || string(all[0].Data) != "1" {
		t.Fatalf("want rows 1 then 2, got %+v", all)
	}
}

func TestEmitNeedsATopic(t *testing.T) {
	if _, err := New(NewMemStore(1)).Emit(context.Background(), "", 1); err == nil {
		t.Fatal("empty topic accepted")
	}
}
