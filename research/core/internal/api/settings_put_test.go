package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/platform/go/dbtest"
)

// The generic PUT /api/settings/{key} refuses keys that are not settings
// and sends the typed ones through their validation and the history.
func TestLegacySettingRoute(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	h := New(pool, "tok", "/nonexistent").Handler()
	put := func(key, body string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/settings/"+key, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := put("no_such_setting", `{"value": 1}`); c != http.StatusUnprocessableEntity {
		t.Fatalf("unknown key: %d", c)
	}
	if c := put("daily_budget_usd", `{"value": 0}`); c != http.StatusUnprocessableEntity {
		t.Fatalf("zero budget: %d", c)
	}
	if c := put("daily_budget_usd", `{"value": 25}`); c != http.StatusOK {
		t.Fatalf("budget: %d", c)
	}
	var daily float64
	_ = pool.QueryRow(ctx, `select daily_usd::float8 from budgets where id = 1`).Scan(&daily)
	if daily != 25 {
		t.Fatalf("budgets row %v", daily)
	}
	if c := put("research_max_turns", `{"value": 0}`); c != http.StatusUnprocessableEntity {
		t.Fatalf("knob range: %d", c)
	}
	if c := put("kill_switch", `{"value": false}`); c != http.StatusOK {
		t.Fatalf("kill switch: %d", c)
	}
}
