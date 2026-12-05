package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/db"
	pcontrols "github.com/mide-clp/mandate/research/platform/go/controls"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// POST /api/kill and POST /api/resume sit beside PUT
// /api/settings/kill_switch, and all three write the one settings row that
// controls.Halted, the platform's Killed and platform.get_kill_switch() read,
// so the switch stops every app whichever way it was thrown.
func TestKillRoutesWriteTheOneRow(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pcontrols.SetKill(ctx, pool, false) }()
	h := New(pool, "tok", "/nonexistent").Handler()
	call := func(method, path, body string) int {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	// resume needs the platform's confirm: the token GET
	// /api/confirm/platform.resume issues, sent back as {"confirm": token}
	resume := func() int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/confirm/platform.resume", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var c struct {
			Token string `json:"token"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &c) != nil || c.Token == "" {
			t.Fatalf("confirm platform.resume: %d %s", rec.Code, rec.Body.String())
		}
		return call(http.MethodPost, "/api/resume", `{"confirm": "`+c.Token+`"}`)
	}
	state := func() (row string, halted, killed, platform bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `select coalesce((select value::text from settings where key = 'kill_switch'), 'none')`).Scan(&row); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `select platform.get_kill_switch()`).Scan(&platform); err != nil {
			t.Fatal(err)
		}
		var rows int
		if err := pool.QueryRow(ctx, `select count(*) from settings where key = 'kill_switch'`).Scan(&rows); err != nil || rows != 1 {
			t.Fatalf("kill_switch rows %d %v", rows, err)
		}
		return row, controls.Halted(ctx, pool), pcontrols.Killed(ctx, pool), platform
	}
	expect := func(step string, on bool) {
		t.Helper()
		row, halted, killed, platform := state()
		want := "false"
		if on {
			want = "true"
		}
		if row != want || halted != on || killed != on || platform != on {
			t.Fatalf("%s: row %s, Halted %v, Killed %v, platform.get_kill_switch %v; want %v", step, row, halted, killed, platform, on)
		}
	}

	if c := resume(); c != http.StatusOK {
		t.Fatalf("resume: %d", c)
	}
	expect("resume", false)
	if c := call(http.MethodPost, "/api/kill", ""); c != http.StatusOK {
		t.Fatalf("kill: %d", c)
	}
	expect("POST /api/kill", true)
	if c := call(http.MethodPut, "/api/settings/kill_switch", `{"value": false}`); c != http.StatusOK {
		t.Fatalf("put false: %d", c)
	}
	expect("PUT false", false)
	if c := call(http.MethodPut, "/api/settings/kill_switch", `{"value": true}`); c != http.StatusOK {
		t.Fatalf("put true: %d", c)
	}
	expect("PUT true", true)
	if c := call(http.MethodPost, "/api/resume", ""); c != http.StatusPreconditionRequired {
		t.Fatalf("resume without the confirm: %d, want 428", c)
	}
	if c := call(http.MethodPost, "/api/resume", `{"confirm": "not-a-token"}`); c != http.StatusConflict {
		t.Fatalf("resume with a wrong confirm: %d, want 409", c)
	}
	expect("refused resume", true)
	if c := resume(); c != http.StatusOK {
		t.Fatalf("resume: %d", c)
	}
	expect("POST /api/resume", false)

	// a write needs the bearer
	req := httptest.NewRequest(http.MethodPost, "/api/kill", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatal("POST /api/kill without the bearer was allowed")
	}
	expect("unauthorised kill", false)
}
