package feeds

import (
	"context"
	"testing"
	"time"
)

type fakeSource struct {
	name   string
	events []Event
}

func (f *fakeSource) Name() string                          { return f.name }
func (f *fakeSource) Interval() time.Duration               { return time.Hour }
func (f *fakeSource) Poll(context.Context) ([]Event, error) { return f.events, nil }

func TestDailyCapStopsNewFindsButKeepsSightings(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	cleanup := func() {
		_, _ = pool.Exec(ctx, `delete from candidates where 'dexscreener' = any(feeds) and identifier like 'CapTest%'`)
		_, _ = pool.Exec(ctx, `delete from feed_daily where feed = 'dexscreener'`)
		_, _ = pool.Exec(ctx, `delete from settings where key = 'feed_dexscreener_daily_cap'`)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `insert into settings (key, value) values ('feed_dexscreener_daily_cap', '2')`); err != nil {
		t.Fatal(err)
	}
	ev := func(id string) Event {
		return Event{Feed: "dexscreener", Kind: "token", Chain: "solana", Identifier: id, SeenAt: time.Now(), Signals: map[string]float64{}, Links: map[string]string{}}
	}
	src := &fakeSource{name: "dexscreener", events: []Event{ev("CapTestA"), ev("CapTestB"), ev("CapTestC")}}
	if n := PollOnce(ctx, pool, src); n != 2 {
		t.Fatalf("two new finds fit under the cap of 2, got %d", n)
	}
	src.events = []Event{ev("CapTestA"), ev("CapTestD")}
	if n := PollOnce(ctx, pool, src); n != 1 {
		t.Fatalf("a known find is still seen past the cap, a new one is not: %d", n)
	}
	var seen int
	var count int
	_ = pool.QueryRow(ctx, `select seen_count from candidates where identifier = 'CapTestA'`).Scan(&seen)
	_ = pool.QueryRow(ctx, `select count(*) from candidates where identifier like 'CapTest%'`).Scan(&count)
	if seen != 2 || count != 2 {
		t.Fatalf("seen_count %d (want 2), candidates %d (want 2)", seen, count)
	}
}
