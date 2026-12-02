// Package events writes harness events and streams them over SSE from the
// table by sequence, so a client that reconnects with Last-Event-ID loses
// nothing. A one-second poll on an indexed sequence is enough for one
// operator; LISTEN and NOTIFY is the upgrade when workers multiply.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Emit writes one event, deriving the verb from the topic (VerbFor) and the
// actor from the payload's "actor" key when it names the console. Callers
// that know their actor and verb use EmitAs.
func Emit(ctx context.Context, pool *pgxpool.Pool, topic, entity, entityID string, payload map[string]any) {
	actor := ActorHarness
	if a, _ := payload["actor"].(string); a == "console" {
		actor = ActorYou
	}
	EmitAs(ctx, pool, actor, VerbFor(topic, payload), topic, entity, entityID, payload)
}

// Event is one row of the events table.
type Event struct {
	Seq      int64           `json:"seq"`
	TS       time.Time       `json:"ts"`
	Topic    string          `json:"topic"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entity_id"`
	Actor    string          `json:"actor"`
	Verb     Verb            `json:"verb"`
	Payload  json.RawMessage `json:"payload"`
}

const selectEvent = `select seq, ts, topic, entity, entity_id, actor, coalesce(verb, ''), payload from events`

func scanEvents(rows interface {
	Next() bool
	Scan(dest ...any) error
	Close()
}) ([]Event, error) {
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Seq, &e.TS, &e.Topic, &e.Entity, &e.EntityID, &e.Actor, &e.Verb, &e.Payload); err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

// Apps whose rows a reader may ask for (P1d's app column). The research
// app's readers default to research, so another app's rows never reach its
// tape, digest or narration unless a route asks for them by name.
const (
	AppResearch = "research"
	AppMeme     = "meme"
	AppAll      = "all"
)

// ParseApp reads an ?app= value: empty is research; research, meme and all
// are accepted.
func ParseApp(v string) (string, error) {
	switch v {
	case "":
		return AppResearch, nil
	case AppResearch, AppMeme, AppAll:
		return v, nil
	}
	return "", fmt.Errorf("app must be research, meme or all")
}

// AppWhere is the condition for one app's rows on a table with the app
// column, aliased or not ("" for none); all has no condition (true). app
// must come from ParseApp or the constants, never from a client unchecked.
func AppWhere(alias, app string) string {
	col := "app"
	if alias != "" {
		col = alias + ".app"
	}
	switch app {
	case AppAll:
		return "true"
	case AppMeme:
		return col + " = 'meme'"
	}
	return col + " = 'research'"
}

func fetch(ctx context.Context, pool *pgxpool.Pool, since int64, limit int) ([]Event, error) {
	return fetchApp(ctx, pool, AppResearch, since, limit)
}

func fetchApp(ctx context.Context, pool *pgxpool.Pool, app string, since int64, limit int) ([]Event, error) {
	rows, err := pool.Query(ctx, selectEvent+` where seq > $1 and `+AppWhere("", app)+` order by seq limit $2`, since, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// Since returns the research app's verbed events after a time, oldest first.
func Since(ctx context.Context, pool *pgxpool.Pool, since time.Time, limit int) ([]Event, error) {
	rows, err := pool.Query(ctx, selectEvent+` where ts > $1 and verb is not null and app = 'research' order by ts, seq limit $2`, since, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// Latest returns the research app's newest verbed events, oldest first.
func Latest(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Event, error) {
	rows, err := pool.Query(ctx, `select * from (`+selectEvent+` where verb is not null and app = 'research' order by seq desc limit $1) x order by seq`, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// Handler serves GET /api/events?since=N&app= as text/event-stream (app research
// by default, meme or all; P1d). With since
// absent it starts from the last 200 events. Last-Event-ID wins over since.
// render turns each row into the JSON the stream carries, so the sentence
// the console shows is composed in one place; nil streams the bare row.
// Broadcast messages (the read marker) interleave as named events.
func Handler(pool *pgxpool.Pool, render func(Event) any) http.HandlerFunc {
	if render == nil {
		render = func(e Event) any { return e }
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		app, err := ParseApp(r.URL.Query().Get("app"))
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		since := int64(-1)
		if v := r.Header.Get("Last-Event-ID"); v != "" {
			since, _ = strconv.ParseInt(v, 10, 64)
		} else if v := r.URL.Query().Get("since"); v != "" {
			since, _ = strconv.ParseInt(v, 10, 64)
		}
		if since < 0 {
			_ = pool.QueryRow(ctx, `select coalesce(max(seq), 0) - 200 from events where `+AppWhere("", app)).Scan(&since)
			if since < 0 {
				since = 0
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		rc := http.NewResponseController(w)
		fmt.Fprintf(w, "retry: 2000\n\n")
		_ = rc.Flush()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		heartbeat := time.NewTicker(20 * time.Second)
		defer heartbeat.Stop()
		msgs, unsubscribe := subscribe()
		defer unsubscribe()
		for {
			batch, err := fetchApp(ctx, pool, app, since, 500)
			if err != nil {
				return
			}
			for _, e := range batch {
				b, _ := json.Marshal(render(e))
				fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.Seq, b)
				since = e.Seq
			}
			if len(batch) > 0 {
				if err := rc.Flush(); err != nil {
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case m := <-msgs:
				if m.Name != "" {
					b, _ := json.Marshal(m.Data)
					fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Name, b)
					_ = rc.Flush()
				}
			case <-heartbeat.C:
				fmt.Fprintf(w, ": keepalive\n\n")
				_ = rc.Flush()
			case <-tick.C:
			}
		}
	}
}
