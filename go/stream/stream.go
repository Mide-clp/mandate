// Package stream is a small server-sent event stream that any app can use.
// An app emits a row: a topic and a JSON payload.
// Each connected browser gets the row as an SSE message. The message id is the row's sequence number.
// A browser that connects again with Last-Event-ID (or ?since=N) gets all rows after that id.
//
//	s := stream.New(stream.PGStore{Pool: pool})   // or stream.NewMemStore(1000)
//	mux.Handle("GET /api/stream", s.Handler(stream.Options{}))
//	s.Emit(ctx, "fill.recorded", map[string]any{"id": 7})
//
// The stream stores each row before it sends it, so a replay never misses a row.
// Rows from a different process on the same PGStore arrive within PollEvery.
package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Row struct {
	ID    int64           `json:"id"`
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data"`
	At    time.Time       `json:"at"`
}

// Store keeps rows in emit order.
type Store interface {
	// Append stores a row and returns it with its ID and time.
	Append(ctx context.Context, topic string, data json.RawMessage) (Row, error)
	// After returns up to limit rows with ID > id, oldest first.
	After(ctx context.Context, id int64, limit int) ([]Row, error)
	// Last returns the ID of the newest row, or 0 if there are no rows.
	Last(ctx context.Context) (int64, error)
}

// Stream sends rows to all connected handlers.
type Stream struct {
	store Store
	mu    sync.Mutex
	subs  map[chan struct{}]struct{}
}

func New(store Store) *Stream {
	return &Stream{store: store, subs: map[chan struct{}]struct{}{}}
}

// Emit stores a row with data as JSON and wakes each handler.
func (s *Stream) Emit(ctx context.Context, topic string, data any) (Row, error) {
	if topic == "" {
		return Row{}, fmt.Errorf("stream: empty topic")
	}
	b, err := json.Marshal(data)
	if err != nil {
		return Row{}, fmt.Errorf("stream: marshal %s: %w", topic, err)
	}
	row, err := s.store.Append(ctx, topic, b)
	if err != nil {
		return Row{}, err
	}
	s.wake()
	return row, nil
}

func (s *Stream) wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (s *Stream) subscribe() (chan struct{}, func()) {
	c := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs[c] = struct{}{}
	s.mu.Unlock()
	return c, func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
	}
}

// Options configure a handler. Zero values use the defaults.
type Options struct {
	// Backlog is the number of rows that a new connection gets first.
	// A new connection has no Last-Event-ID and no ?since.
	// The default is 200. A negative value sends no rows.
	Backlog int
	// Render changes a row into the JSON of the message. If Render is nil, the message holds the Row.
	Render func(Row) any
	// PollEvery is the interval between store reads without a wake.
	// These reads find rows from other processes. The default is 1 s.
	PollEvery time.Duration
	// Heartbeat is the interval between keepalive comments. The default is 20 s.
	Heartbeat time.Duration
	// Retry is the reconnect delay that the browser gets. The default is 2 s.
	Retry time.Duration
}

func (o Options) withDefaults() Options {
	if o.Backlog == 0 {
		o.Backlog = 200
	}
	if o.Render == nil {
		o.Render = func(r Row) any { return r }
	}
	if o.PollEvery <= 0 {
		o.PollEvery = time.Second
	}
	if o.Heartbeat <= 0 {
		o.Heartbeat = 20 * time.Second
	}
	if o.Retry <= 0 {
		o.Retry = 2 * time.Second
	}
	return o
}

// Handler serves the stream as text/event-stream.
// Last-Event-ID has priority over ?since=N.
// If the request has neither, the handler first sends the last Backlog rows.
// ?topic=a,b sends only those topics.
// A prefix that ends in "." matches all topics below it, for example "fill.".
// Each message has "id: <ID>", "event: <topic>" and "data: <JSON>".
func (s *Stream) Handler(opt Options) http.HandlerFunc {
	opt = opt.withDefaults()
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		since, err := start(ctx, s.store, r, opt.Backlog)
		if err != nil {
			http.Error(w, "stream: "+err.Error(), http.StatusInternalServerError)
			return
		}
		match := topicFilter(r.URL.Query().Get("topic"))
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		rc := http.NewResponseController(w)
		fmt.Fprintf(w, "retry: %d\n\n", opt.Retry.Milliseconds())
		_ = rc.Flush()

		wake, unsubscribe := s.subscribe()
		defer unsubscribe()
		poll := time.NewTicker(opt.PollEvery)
		defer poll.Stop()
		heartbeat := time.NewTicker(opt.Heartbeat)
		defer heartbeat.Stop()
		for {
			for {
				batch, err := s.store.After(ctx, since, 500)
				if err != nil {
					return
				}
				for _, row := range batch {
					since = row.ID
					if !match(row.Topic) {
						continue
					}
					b, err := json.Marshal(opt.Render(row))
					if err != nil {
						continue
					}
					fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", row.ID, row.Topic, b)
				}
				if len(batch) > 0 {
					if err := rc.Flush(); err != nil {
						return
					}
				}
				if len(batch) < 500 {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-poll.C:
			case <-heartbeat.C:
				fmt.Fprint(w, ": keepalive\n\n")
				if err := rc.Flush(); err != nil {
					return
				}
			}
		}
	}
}

func start(ctx context.Context, st Store, r *http.Request, backlog int) (int64, error) {
	for _, v := range []string{r.Header.Get("Last-Event-ID"), r.URL.Query().Get("since")} {
		if v == "" {
			continue
		}
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			return n, nil
		}
	}
	last, err := st.Last(ctx)
	if err != nil {
		return 0, err
	}
	if backlog < 0 {
		return last, nil
	}
	return max(last-int64(backlog), 0), nil
}

func topicFilter(q string) func(string) bool {
	var exact, prefix []string
	for _, t := range strings.Split(q, ",") {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		if strings.HasSuffix(t, ".") {
			prefix = append(prefix, t)
		} else {
			exact = append(exact, t)
		}
	}
	if len(exact)+len(prefix) == 0 {
		return func(string) bool { return true }
	}
	return func(topic string) bool {
		for _, t := range exact {
			if topic == t {
				return true
			}
		}
		for _, p := range prefix {
			if strings.HasPrefix(topic, p) {
				return true
			}
		}
		return false
	}
}
