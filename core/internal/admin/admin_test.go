package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/store"
)

func testPool(t *testing.T) *pgxpool.Pool {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `delete from public.settings where key in ('pause_notes', 'pause_propose'); update public.settings set value = 'false' where key = 'kill_switch'`); err != nil {
		t.Fatal(err)
	}
	return pool
}

type fakeEngine struct {
	paused map[string]bool
	down   bool
}

func (f *fakeEngine) Stages(context.Context) (map[string]bool, error) {
	if f.down {
		return nil, errors.New("down")
	}
	return f.paused, nil
}
func (f *fakeEngine) SetStage(_ context.Context, stage string, paused bool) error {
	if f.down {
		return errors.New("down")
	}
	f.paused[stage] = paused
	return nil
}
func (f *fakeEngine) Money(context.Context) (float64, float64, error) { return 0.25, 5, nil }
func (f *fakeEngine) Queue(context.Context) ([]Job, error) {
	return []Job{{Job: "Deep dive", Coin: "JUP", AskedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), StateWords: "Waiting"}}, nil
}

func TestAdmin(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	eng := &fakeEngine{paused: map[string]bool{"portfolio": true}}
	s := &Service{Pool: pool, Engine: eng,
		Who: func(r *http.Request) (string, bool, bool) {
			w := r.Header.Get("X-Test-Who")
			return "WaLL…AAAA", w != "", w == "admin"
		},
		SameOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
		NotesToday: func(context.Context) (float64, float64, error) { return 1.5, 5, nil }}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	do := func(method, path, who, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("X-Test-Who", who)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		return resp.StatusCode, string(raw)
	}
	if c, _ := do("GET", "/api/admin/controls", "", ""); c != 401 {
		t.Fatalf("signed out %d", c)
	}
	if c, _ := do("PUT", "/api/admin/controls/notes", "member", `{"on":false}`); c != 403 {
		t.Fatalf("a plain wallet %d", c)
	}
	state := func() map[string]Part {
		out := map[string]Part{}
		for _, p := range s.Controls(ctx) {
			out[p.Part] = p
		}
		return out
	}
	st := state()
	if !st[Everything].On || !st[Notes].On || !st[Dives].On || st[WalletReview].On || !st[Fixes].On || st[Notes].By != "" {
		t.Fatalf("at first %+v", st)
	}
	// notes off: Mandate's own setting, with who and when
	if c, body := do("PUT", "/api/admin/controls/notes", "admin", `{"on":false}`); c != 200 || !strings.Contains(body, `"part":"notes"`) {
		t.Fatalf("notes off %d %s", c, body)
	}
	if st = state(); st[Notes].On || st[Notes].By != "WaLL…AAAA" || st[Notes].At == nil {
		t.Fatalf("notes %+v", st[Notes])
	}
	var paused bool
	_ = pool.QueryRow(ctx, `select value = 'true'::jsonb from public.settings where key = 'pause_notes'`).Scan(&paused)
	if !paused {
		t.Fatal("pause_notes not set")
	}
	// deep dives off: the engine's stage
	if c, _ := do("PUT", "/api/admin/controls/dives", "admin", `{"on":false}`); c != 200 || !eng.paused["research"] || state()[Dives].On {
		t.Fatalf("dives off %d %v", c, eng.paused)
	}
	// everything off and on again: both sides
	if c, _ := do("PUT", "/api/admin/controls/everything", "admin", `{"on":false}`); c != 200 || !eng.paused["all"] || state()[Everything].On {
		t.Fatalf("everything off %d", c)
	}
	if c, _ := do("PUT", "/api/admin/controls/everything", "admin", `{"on":true}`); c != 200 || eng.paused["all"] || !state()[Everything].On {
		t.Fatalf("everything on %d", c)
	}
	// the engine down: nothing changes, and its parts are not known
	eng.down = true
	if c, _ := do("PUT", "/api/admin/controls/questions", "admin", `{"on":false}`); c != 502 {
		t.Fatalf("engine down %d", c)
	}
	if st = state(); st[Questions].Known || !st[Notes].Known {
		t.Fatalf("known %+v", st)
	}
	eng.down = false
	if c, _ := do("PUT", "/api/admin/controls/nothing", "admin", `{"on":false}`); c != 404 {
		t.Fatalf("unknown part %d", c)
	}
	if c, _ := do("PUT", "/api/admin/controls/notes", "admin", `{}`); c != 400 {
		t.Fatalf("bad body %d", c)
	}
	req, _ := http.NewRequest("PUT", srv.URL+"/api/admin/controls/notes", strings.NewReader(`{"on":true}`))
	req.Header.Set("X-Test-Who", "admin")
	req.Header.Set("Origin", "https://elsewhere.test")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Fatalf("foreign origin %d", resp.StatusCode)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, error, created_at) values ('Tok1111111111111111111111111111111111111111', 'AAA', 'failed', 'gemini 403', now()),
		('Tok1111111111111111111111111111111111111111', 'AAA', 'failed', 'gemini 403', now() - interval '1 minute'), ('Tok2222222222222222222222222222222222222222', '', 'writing', '', now() - interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	q := s.Queue(ctx)
	if len(q) != 3 || q[0].Coin != "AAA" || !q[0].Retry || q[0].StateWords != "Did not finish after 2 tries" || q[1].Coin != "Tok2…2222" || q[1].StateWords != "Being written" || q[2].Job != "Deep dive" {
		t.Fatalf("queue %+v", q)
	}
	if c, body := do("GET", "/api/admin/queue", "admin", ""); c != 200 || !strings.HasPrefix(body, `[{"job":"Note","coin":"AAA"`) {
		t.Fatalf("queue route %d %s", c, body)
	}
	// tried again already, or failed for another reason: it has stopped
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set retried_at = now() where symbol = 'AAA'`); err != nil {
		t.Fatal(err)
	}
	if q = s.Queue(ctx); q[0].Retry || q[0].StateWords != "Stopped after 2 tries" {
		t.Fatalf("stopped %+v", q[0])
	}
	if c, body := do("GET", "/api/admin/costs", "admin", ""); c != 200 || body != `[{"label":"Notes","usd":1.5,"cap_usd":5},{"label":"Deep dives and questions","usd":0.25,"cap_usd":5}]` {
		t.Fatalf("costs %d %s", c, body)
	}
}

func TestHoldingsRules(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `delete from public.settings where key = $1`, RulesKey); err != nil {
		t.Fatal(err)
	}
	holdingrules.Use(nil)
	t.Cleanup(func() {
		holdingrules.Use(nil)
		_, _ = pool.Exec(ctx, `delete from public.settings where key = $1`, RulesKey)
	})
	s := &Service{Pool: pool, Who: func(r *http.Request) (string, bool, bool) { return "WaLL…AAAA", true, true }}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	do := func(method, body string) (int, RulesView, string) {
		req, _ := http.NewRequest(method, srv.URL+"/api/admin/holdings-rules", strings.NewReader(body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		var v RulesView
		_ = json.Unmarshal(raw, &v)
		return resp.StatusCode, v, string(raw)
	}
	if c, v, _ := do("GET", ""); c != 200 || v.Saved || v.Rules != holdingrules.Default || v.Note == "" {
		t.Fatalf("at first %d %+v", c, v)
	}
	// one field changed: the others keep their values
	c, v, _ := do("PUT", `{"min_value": 25}`)
	want := holdingrules.Default
	want.MinUSD = 25
	if c != 200 || !v.Saved || v.Rules != want || v.By != "WaLL…AAAA" || v.At == nil || holdingrules.Current() != want {
		t.Fatalf("saved %d %+v, in force %+v", c, v, holdingrules.Current())
	}
	if r, ok, err := SavedRules(ctx, pool); err != nil || !ok || r != want {
		t.Fatalf("stored %+v %v %v", r, ok, err)
	}
	// refused with its sentence; nothing changes
	if c, _, body := do("PUT", `{"max_coins": 40}`); c != 400 || !strings.Contains(body, "between 1 and 25") || holdingrules.Current() != want {
		t.Fatalf("too many coins %d %s", c, body)
	}
	if c, _, _ := do("PUT", `{"min_value": "ten"}`); c != 400 {
		t.Fatalf("bad body %d", c)
	}
	if c, _, _ := do("PUT", `{"anything": 1}`); c != 400 {
		t.Fatalf("unknown field %d", c)
	}
}
