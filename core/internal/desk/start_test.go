package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/research"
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
	// Notes switched off: limit with the line that says so.
	st.StartNote = func(ctx context.Context, tk notes.Token) error { return fmt.Errorf("%w: off", notes.ErrPaused) }
	if c, _ := st.Start(ctx, mintA); c.State != StateLimit || c.Line != PausedLine {
		t.Fatalf("paused: %+v", c)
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
	// Signed out: nothing starts, and the page is told to sign in.
	st.Signed = func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") }
	resp, err := http.Post(srv.URL+"/api/coin/"+mintA+"/note", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 || len(started) != 0 {
		t.Fatalf("signed out: %d %v", resp.StatusCode, started)
	}
	// Opening the coin, twice, by anyone, starts nothing either.
	for i := 0; i < 2; i++ {
		if r, err := http.Get(srv.URL + "/api/coin/" + mintA); err != nil || r.StatusCode != 200 {
			t.Fatalf("open: %v %v", r, err)
		} else {
			r.Body.Close()
		}
	}
	var rows int
	if err := pool.QueryRow(ctx, `select count(*) from mandate.analyst_note`).Scan(&rows); err != nil || rows != 0 || len(started) != 0 {
		t.Fatalf("opening the coin started a note: %d rows %v %v", rows, started, err)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/api/coin/"+mintA+"/note", nil)
	req.Header.Set("X-Test-Wallet", "WaLLetA")
	resp, err = http.DefaultClient.Do(req)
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
	// The try ended with no note: stopped, and a new try starts from there.
	s.Stopped = notes.DB{Pool: pool}.Stopped
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set status = 'failed', error = 'gemini 403' where mint = $1`, mintA); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Coin(ctx, mintA); c.State != StateStopped || c.Line != "" {
		t.Fatalf("stopped: %+v %q", c.State, c.Line)
	}
	if c, _ := st.Start(ctx, mintA); c.State != StateWriting || len(started) != 2 {
		t.Fatalf("try again: %+v %v", c.State, started)
	}
}

// "Research it anyway": a signed-in person starts the note on a coin the
// market rule leaves out; signed out it is refused; a coin that is no
// longer listed stays as it is. It writes the note only: research in depth
// starts from Research it now alone.
func TestStartAnyway(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	eng := &askedResearch{says: research.BringQueued}
	s.Research = eng
	three, small := 3, 2100.0
	s.Market = func(ctx context.Context, mint string) (holdingrules.Coin, bool) {
		if mint == mintB {
			return holdingrules.Coin{Mint: mint}, true // not listed
		}
		return holdingrules.Coin{Mint: mint, Listed: true, Trades24h: &three, PoolUSD: &small}, true
	}
	var started []string
	st := &Starter{Desk: s, Signed: func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") }}
	st.StartNote = func(ctx context.Context, tk notes.Token) error {
		started = append(started, tk.Mint)
		_, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, created_at) values ($1, 'AAA', 'writing', now())`, tk.Mint)
		return err
	}
	srv := httptest.NewServer(st.WithStart(s.Handler()))
	defer srv.Close()
	post := func(path, wallet string) (int, Coin) {
		req, _ := http.NewRequest("POST", srv.URL+path, nil)
		req.Header.Set("X-Test-Wallet", wallet)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var c Coin
		_ = json.NewDecoder(resp.Body).Decode(&c)
		return resp.StatusCode, c
	}
	// without "anyway" the coin stays left out
	if code, c := post("/api/coin/"+mintA+"/note", "WaLLetA"); code != 200 || c.State != StateDead || len(started) != 0 {
		t.Fatalf("plain start: %d %s %v", code, c.State, started)
	}
	if code, _ := post("/api/coin/"+mintA+"/note?anyway=1", ""); code != 401 || len(started) != 0 {
		t.Fatalf("signed out: %d %v", code, started)
	}
	if code, c := post("/api/coin/"+mintB+"/note?anyway=1", "WaLLetA"); code != 200 || c.State != StateDead || len(started) != 0 {
		t.Fatalf("not listed: %d %s %v", code, c.State, started)
	}
	if code, c := post("/api/coin/"+mintA+"/note?anyway=1", "WaLLetA"); code != 200 || c.State != StateWriting || len(started) != 1 || started[0] != mintA {
		t.Fatalf("anyway: %d %s %v", code, c.State, started)
	}
	if len(eng.brought) != 0 || len(eng.asked) != 0 {
		t.Fatalf("anyway started research in depth: %v %v", eng.brought, eng.asked)
	}
	// the day's limit says so in one line
	if _, err := pool.Exec(context.Background(), `delete from mandate.analyst_note`); err != nil {
		t.Fatal(err)
	}
	st.StartNote = func(ctx context.Context, tk notes.Token) error { return ErrDayLimit }
	if code, c := post("/api/coin/"+mintA+"/note?anyway=1", "WaLLetA"); code != 200 || c.State != StateLimit || c.Line != LimitLine {
		t.Fatalf("limit: %d %+v", code, c)
	}
}

// askedResearch is a research engine that says what a request did.
type askedResearch struct {
	fakeResearch
	says  string
	asked []string
}

func (f *askedResearch) Request(ctx context.Context, mint, symbol, via string) string {
	f.asked = append(f.asked, mint)
	return f.says
}

// Research in depth is asked for by a signed-in person only, starts
// nothing while research is switched off, and says in words what the
// engine did with the coin.
func TestStartDive(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	f := &askedResearch{says: "queued"}
	s.Research = f
	paused, signed := false, ""
	st := &Starter{Desk: s, Signed: func(*http.Request) string { return signed }, Paused: func(context.Context) bool { return paused }}
	h := st.WithStart(http.NotFoundHandler())
	post := func() (int, map[string]string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/coin/"+mintA+"/dive", nil))
		out := map[string]string{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, out := post(); code != 401 || out["error"] != "sign_in" || out["sentence"] != DiveSignInLine || len(f.asked) != 0 {
		t.Fatalf("signed out: %d %v %v", code, out, f.asked)
	}
	signed = "wallet"
	paused = true
	if code, out := post(); code != 200 || out["state"] != "paused" || out["line"] != DivePausedLine || len(f.asked) != 0 {
		t.Fatalf("paused: %d %v %v", code, out, f.asked)
	}
	paused = false
	for says, want := range map[string][2]string{
		"queued": {"queued", "Mandate has started researching"},
		"have":   {"queued", "Mandate is already researching"},
		"limit":  {"limit", DiveMineLine},
		"full":   {"limit", DiveFullLine},
		"off":    {"limit", DiveOffLine},
	} {
		f.says = says
		if code, out := post(); code != 200 || out["state"] != want[0] || !strings.HasPrefix(out["line"], want[1]) {
			t.Fatalf("%s: %d %v", says, code, out)
		}
	}
	if len(f.asked) != 5 || f.asked[0] != mintA {
		t.Fatalf("asked: %v", f.asked)
	}
}

// redoResearch is a research engine that has the coin and can research it
// again.
type redoResearch struct {
	askedResearch
	redo   string
	redone int
}

func (f *redoResearch) Redo(ctx context.Context, mint string) string {
	f.redone++
	return f.redo
}

// A coin researched in the last three days answers fresh with its date and
// starts nothing; an older one is researched again; a used share answers
// limit with the time it resets; one running answers queued with its
// progress and uses no share.
func TestStartDiveFreshAgainAndLimit(t *testing.T) {
	pool := testPool(t)
	now := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)
	s := service(pool, now)
	f := &redoResearch{askedResearch: askedResearch{says: "have"}, redo: "queued"}
	s.Research = f
	at := now.Add(-30 * time.Hour)
	prog := DiveProgress{State: "done", Steps: []DiveStep{}, ResearchedAt: &at}
	st := &Starter{Desk: s, Signed: func(*http.Request) string { return "wallet" }, Now: func() time.Time { return now },
		Progress: func(context.Context, string, string) (DiveProgress, error) { return prog, nil }}
	h := st.WithStart(http.NotFoundHandler())
	call := func(method string) (int, Dive) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/coin/"+mintA+"/dive", nil))
		var d Dive
		if method == "GET" {
			var p DiveProgress
			_ = json.Unmarshal(rec.Body.Bytes(), &p)
			d.Progress = &p
		} else {
			_ = json.Unmarshal(rec.Body.Bytes(), &d)
		}
		return rec.Code, d
	}
	if code, d := call("POST"); code != 200 || d.State != "fresh" || d.ResearchedAt == nil || !strings.Contains(d.Line, "is up to date") || strings.Contains(d.Line, "6 Dec") || f.redone != 0 || len(f.asked) != 0 {
		t.Fatalf("fresh: %d %+v", code, d)
	}
	at = now.Add(-80 * time.Hour)
	if code, d := call("POST"); code != 200 || d.State != "queued" || !strings.HasPrefix(d.Line, "Mandate has started researching") || f.redone != 1 {
		t.Fatalf("again: %d %+v (redone %d)", code, d, f.redone)
	}
	f.redo = "limit"
	if code, d := call("POST"); code != 200 || d.State != "limit" || d.Line != DiveMineLine || d.ResetsAt == nil || !d.ResetsAt.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("limit: %d %+v", code, d)
	}
	prog.State = "running"
	if code, d := call("POST"); code != 200 || d.State != "queued" || d.Progress == nil || d.Progress.State != "running" || f.redone != 2 {
		t.Fatalf("running: %d %+v (redone %d)", code, d, f.redone)
	}
	if code, d := call("GET"); code != 200 || d.Progress.State != "running" {
		t.Fatalf("progress: %d %+v", code, d.Progress)
	}
}

// A signed-in wallet's research in depth left today: on GET /api/dives and
// on every dive answer; signed out, sign in.
func TestDivesLeft(t *testing.T) {
	pool := testPool(t)
	s := service(pool, time.Now())
	s.Research = &askedResearch{says: "queued"}
	signed, used := "", 1
	st := &Starter{Desk: s, Signed: func(*http.Request) string { return signed },
		Dives: func(ctx context.Context, w string) (int, int, bool) { return used, 3, true }}
	get := func() (int, map[string]any) {
		rec := httptest.NewRecorder()
		st.DivesHandler(rec, httptest.NewRequest("GET", "/api/dives", nil))
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, out := get(); code != 401 || out["error"] != "sign_in" {
		t.Fatalf("signed out: %d %v", code, out)
	}
	signed = "wallet"
	if code, out := get(); code != 200 || out["left"] != 2.0 || out["of"] != 3.0 || out["line"] != nil {
		t.Fatalf("one used: %d %v", code, out)
	}
	used = 4
	if code, out := get(); code != 200 || out["left"] != 0.0 || out["line"] != DivesUsedLine {
		t.Fatalf("all used: %d %v", code, out)
	}
	used = 1
	rec := httptest.NewRecorder()
	st.WithStart(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest("POST", "/api/coin/"+mintA+"/dive", nil))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out["left"] != 2.0 || out["of"] != 3.0 {
		t.Fatalf("dive answer: %d %v", rec.Code, out)
	}
}
