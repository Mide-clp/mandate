package desk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/notes"
)

func TestStartNote(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := service(pool, time.Now())
	var started []string
	st := &Starter{Desk: s}
	// three collected readings: enough facts for a note (state none, not thin)
	if _, err := pool.Exec(ctx, `insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body)
		values ('hs', 'coingecko', 'u', 'e', 200, now(), 2, '', '{}')`); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"holders", "creator_share", "pool_money"} {
		if _, err := pool.Exec(ctx, `insert into mandate.collect_reading (day, network, address, measure, value, unit, response_hash, json_path, fetched_at)
			values (current_date, 'solana', $1, $2, 1000, 'count', 'hs', 'data.x', now())`, mintA, m); err != nil {
			t.Fatal(err)
		}
	}
	if c, err := s.Coin(ctx, mintA); err != nil || c.State != StateNone {
		t.Fatalf("setup: %v %v", c.State, err)
	}

	// No way to start a note: limit, never none.
	if c, err := st.Start(ctx, mintA); err != nil || c.State != StateLimit || c.Line != StartLine {
		t.Fatalf("no starter: %+v %v", c, err)
	}
	// The day's limits: limit with its line.
	st.StartNote = func(ctx context.Context, tk notes.Token) error { return ErrDayLimit }
	if c, _ := st.Start(ctx, mintA); c.State != StateLimit || c.Line != LimitLine {
		t.Fatalf("day limit: %+v", c)
	}
	// Any other refusal: limit with the neutral line.
	st.StartNote = func(ctx context.Context, tk notes.Token) error { return errors.New("no Gemini key") }
	if c, _ := st.Start(ctx, mintA); c.State != StateLimit || c.Line != StartLine {
		t.Fatalf("refused: %+v", c)
	}
	// Started: the coin reads writing, through the route.
	st.StartNote = func(ctx context.Context, tk notes.Token) error {
		started = append(started, tk.Mint)
		_, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, 'AAA', 'writing', now())`, tk.Mint)
		return err
	}
	srv := httptest.NewServer(st.WithStart(s.Handler()))
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/coin/"+mintA+"/note", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	var c Coin
	_ = json.NewDecoder(resp.Body).Decode(&c)
	resp.Body.Close()
	if resp.StatusCode != 200 || c.State != StateWriting || len(started) != 1 {
		t.Fatalf("started: %d %+v %v", resp.StatusCode, c.State, started)
	}
	// Already being written: not started again.
	if c, _ := st.Start(ctx, mintA); c.State != StateWriting || len(started) != 1 {
		t.Fatalf("again: %+v %v", c.State, started)
	}
	// GET still reaches the desk.
	resp, err = http.Get(srv.URL + "/api/coin/" + mintA)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("get: %v %v", resp, err)
	}
	resp.Body.Close()
}
