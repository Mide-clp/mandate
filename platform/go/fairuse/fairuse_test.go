package fairuse

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/dbtest"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func TestRatePerSubject(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	l := New(nil, map[string]Limit{"report": {PerMinute: 6, Burst: 2}}).WithClock(c.now)
	for i := 0; i < 2; i++ {
		if err := l.Take(ctx, "user:a", "report"); err != nil {
			t.Fatalf("burst %d: %v", i, err)
		}
	}
	err := l.Take(ctx, "user:a", "report")
	le, ok := err.(*LimitError)
	if !ok || le.Daily || le.RetryAfter != 10*time.Second || !strings.Contains(le.Message, "Try again in 10 seconds") {
		t.Fatalf("third: %#v", err)
	}
	// The limit has no effect on a different subject.
	if err := l.Take(ctx, "user:b", "report"); err != nil {
		t.Fatal(err)
	}
	c.add(10 * time.Second)
	if err := l.Take(ctx, "user:a", "report"); err != nil {
		t.Fatalf("after refill: %v", err)
	}
	// A resource with no limit.
	for i := 0; i < 100; i++ {
		if err := l.Take(ctx, "user:a", "other"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWaitQueuesWithinMaxWait(t *testing.T) {
	ctx := context.Background()
	l := New(nil, map[string]Limit{"x": {PerMinute: 600, Burst: 1, MaxWait: time.Second}}) // one per 100 ms
	start := time.Now()
	for i := 0; i < 3; i++ {
		if err := l.Wait(ctx, "s", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 150*time.Millisecond {
		t.Fatalf("did not wait: %v", d)
	}
	l2 := New(nil, map[string]Limit{"x": {PerMinute: 1, Burst: 1, MaxWait: 10 * time.Millisecond}})
	l2.Wait(ctx, "s", "x")
	if err := l2.Wait(ctx, "s", "x"); !IsLimit(err) {
		t.Fatalf("beyond MaxWait: %v", err)
	}
}

func testDaily(t *testing.T, counter Counter) {
	ctx := context.Background()
	c := &clock{t: time.Date(2026, 12, 3, 22, 30, 0, 0, time.UTC)}
	l := New(counter, map[string]Limit{"cg": {PerDay: 2}}).WithClock(c.now)
	for i := 0; i < 2; i++ {
		if err := l.Take(ctx, "team:1", "cg"); err != nil {
			t.Fatal(err)
		}
	}
	err := l.Take(ctx, "team:1", "cg")
	le, ok := err.(*LimitError)
	if !ok || !le.Daily || le.RetryAfter != 90*time.Minute || !strings.Contains(le.Message, "allowance of 2 cg requests is used up") {
		t.Fatalf("over allowance: %#v", err)
	}
	if used, allow, _ := l.Used(ctx, "team:1", "cg"); used != 2 || allow != 2 {
		t.Fatalf("used %d of %d", used, allow)
	}
	if err := l.Take(ctx, "team:2", "cg"); err != nil {
		t.Fatalf("another team: %v", err)
	}
	c.add(2 * time.Hour) // next UTC day
	if err := l.Take(ctx, "team:1", "cg"); err != nil {
		t.Fatalf("next day: %v", err)
	}
}

func TestDailyMem(t *testing.T) { testDaily(t, NewMemCounter()) }

func TestDailyPG(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	testDaily(t, PGCounter{Pool: pool})
	// Concurrent takers never go above the allowance.
	l := New(PGCounter{Pool: pool}, map[string]Limit{"race": {PerDay: 5}})
	var wg sync.WaitGroup
	var mu sync.Mutex
	granted := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Take(ctx, "user:r", "race") == nil {
				mu.Lock()
				granted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if granted != 5 {
		t.Fatalf("granted %d of 5", granted)
	}
}

func TestMiddleware429(t *testing.T) {
	l := New(nil, map[string]Limit{"public": {PerMinute: 1, Burst: 1}})
	h := Middleware(l, "public", nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.7:5000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatalf("first %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var body struct {
		Error       string `json:"error"`
		RetryAfterS int    `json:"retry_after_s"`
	}
	json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" || body.RetryAfterS != 60 || body.Error == "" {
		t.Fatalf("second %d %v %+v", w.Code, w.Header(), body)
	}
	// A different IP is a different subject.
	req.RemoteAddr = "192.0.2.8:5000"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatalf("other ip %d", w.Code)
	}
}

func TestQueueTakesSubjectsInTurn(t *testing.T) {
	q := NewQueue(1)
	ctx := context.Background()
	gate := make(chan struct{})
	var mu sync.Mutex
	var order []string
	run := func(name string) func(context.Context) error {
		return func(context.Context) error {
			<-gate
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			return nil
		}
	}
	var wg sync.WaitGroup
	submitted := map[string]int{}
	submit := func(subject, name string) {
		submitted[subject]++
		want := submitted[subject]
		wg.Add(1)
		go func() { defer wg.Done(); q.Do(ctx, subject, run(name)) }()
		for { // until this job is queued or running
			q.mu.Lock()
			n := len(q.lines[subject])
			if subject == "heavy" {
				n += q.running
			}
			q.mu.Unlock()
			if n >= want {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	submit("heavy", "h1") // starts running, blocks on gate
	for _, n := range []string{"h2", "h3", "h4"} {
		submit("heavy", n)
	}
	submit("light", "l1")
	close(gate)
	wg.Wait()
	if got := strings.Join(order, ","); got != "h1,h2,l1,h3,h4" {
		t.Fatalf("order %v: the light subject waited behind the heavy one", order)
	}
}

func TestQueueDropsCancelled(t *testing.T) {
	q := NewQueue(1)
	block := make(chan struct{})
	go q.Do(context.Background(), "a", func(context.Context) error { <-block; return nil })
	time.Sleep(5 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	ran := false
	done := make(chan error)
	go func() { done <- q.Do(ctx, "b", func(context.Context) error { ran = true; return nil }) }()
	time.Sleep(5 * time.Millisecond)
	cancel()
	if err := <-done; err == nil {
		t.Fatal("cancelled job returned nil")
	}
	close(block)
	time.Sleep(10 * time.Millisecond)
	if ran {
		t.Fatal("a cancelled job ran")
	}
}
