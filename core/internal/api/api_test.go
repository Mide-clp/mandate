package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/seed"
	"github.com/mide-clp/mandate/internal/store"
)

const (
	operatorToken = "test-operator-token-not-a-secret"
	origin        = "http://localhost:8803"
	walletA       = "WaLLetAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // placeholders, not real wallets
	walletB       = "WaLLetBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

type fixture struct {
	t     *testing.T
	s     *store.Store
	h     http.Handler
	demo  store.Team
	teamA store.Team
	teamB store.Team
	pool  *pgxpool.Pool
}

func setup(t *testing.T) *fixture {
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
	for _, q := range []string{`drop schema if exists mandate cascade`, `delete from console_sessions`} {
		_, _ = pool.Exec(ctx, q)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	dir, _ := filepath.Abs("../../../fixtures/synthetic")
	sc, err := seed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	demo, err := seed.Demo(ctx, s, sc)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 10, 5, 0, 0, time.UTC)
	runner := &check.Runner{Store: s, Chain: &chainread.Replay{Dir: dir}, CG: cg.New(func() string { return "" }, dir, s),
		Window: time.Hour, Now: func() time.Time { return now }}
	if _, err := runner.Run(ctx, demo, "boot"); err != nil {
		t.Fatal(err)
	}
	mk := func(name, ms, wallet string) store.Team {
		team, err := s.CreateTeam(ctx, name, ms, 0, wallet, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SetMembers(ctx, team.ID, map[string][]string{wallet: {"initiate", "vote", "execute"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.EnsureTreasury(ctx, team); err != nil {
			t.Fatal(err)
		}
		return team
	}
	teamA := mk("Team A", "MuLtisigAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", walletA)
	teamB := mk("Team B", "MuLtisigBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB", walletB)
	guard := auth.New(operatorToken, auth.PGStore{Pool: pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: s, Guard: guard, Chain: &chainread.Replay{Dir: dir},
		Mode: func(context.Context) Mode { return Mode{Mode: "replay"} }, CheckMinutes: 60}
	return &fixture{t: t, s: s, h: srv.Handler(), demo: demo, teamA: teamA, teamB: teamB, pool: pool}
}

// session makes a wallet session and returns its cookie.
func (f *fixture) session(wallet string) *http.Cookie {
	id := "session-" + wallet
	now := time.Now()
	if err := (auth.PGStore{Pool: f.pool}).Create(context.Background(), auth.HashID(id), wallet, auth.RoleUser, "test", now, now.Add(time.Hour)); err != nil {
		f.t.Fatal(err)
	}
	return &http.Cookie{Name: "mandate_session", Value: id}
}

func (f *fixture) do(method, path, body string, c *http.Cookie, bearer bool) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if c != nil {
		req.AddCookie(c)
		req.Header.Set("Origin", origin)
	}
	if bearer {
		req.Header.Set("Authorization", "Bearer "+operatorToken)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func teamName(out map[string]any) string {
	t, _ := out["team"].(map[string]any)
	n, _ := t["name"].(string)
	return n
}

func TestTeamScoping(t *testing.T) {
	f := setup(t)
	a, b := f.session(walletA), f.session(walletB)
	id := func(t store.Team) string { return itoa(int(t.ID)) }

	// Anonymous: the demo team, read only.
	if code, out := f.do("GET", "/api/me", "", nil, false); code != 200 || teamName(out) != "Example Co-op" || out["access"] != "viewer" {
		t.Fatalf("anonymous me: %d %v", code, out)
	}
	if code, _ := f.do("GET", "/api/treasury", "", nil, false); code != 200 {
		t.Fatalf("anonymous demo treasury: %d", code)
	}
	if code, _ := f.do("GET", "/api/treasury?team="+id(f.teamA), "", nil, false); code != 404 {
		t.Fatalf("anonymous reads team A: %d", code)
	}

	// A member sees their own team by default and never the other.
	if code, out := f.do("GET", "/api/me", "", a, false); code != 200 || teamName(out) != "Team A" || out["access"] != "member" {
		t.Fatalf("A me: %d %v", code, out)
	}
	if code, out := f.do("GET", "/api/treasury?team="+id(f.teamB), "", a, false); code != 404 {
		t.Fatalf("A reads team B: %d %v", code, out)
	}
	// The same through the web app's form, /api/t/{team}/...
	if code, out := f.do("GET", "/api/t/"+id(f.teamA)+"/me", "", a, false); code != 200 || teamName(out) != "Team A" || out["access"] != "member" {
		t.Fatalf("A me via /api/t: %d %v", code, out)
	}
	if code, out := f.do("GET", "/api/t/"+id(f.teamB)+"/treasury", "", a, false); code != 404 {
		t.Fatalf("A reads team B via /api/t: %d %v", code, out)
	}
	if code, out := f.do("GET", "/api/t/"+id(f.demo)+"/treasury", "", nil, false); code != 200 || out["name"] != "Example Co-op" {
		t.Fatalf("anonymous reads the demo team via /api/t: %d %v", code, out)
	}
	if code, _ := f.do("PUT", "/api/t/"+id(f.teamB)+"/kill", `{"on":true}`, a, false); code != 404 {
		t.Fatalf("A stops team B via /api/t: %d", code)
	}
	if code, _ := f.do("PUT", "/api/kill?team="+id(f.teamB), `{"on":true}`, a, false); code != 404 {
		t.Fatalf("A stops team B: %d", code)
	}
	if f.s.Bool(context.Background(), f.teamB.ID, "kill_switch") {
		t.Fatal("team B was stopped by A")
	}

	// A member may change their own team.
	if code, out := f.do("PUT", "/api/kill", `{"on":true}`, a, false); code != 200 || out["killed"] != true {
		t.Fatalf("A stops A: %d %v", code, out)
	}
	if !f.s.Bool(context.Background(), f.teamA.ID, "kill_switch") || f.s.Bool(context.Background(), f.teamB.ID, "kill_switch") {
		t.Fatal("the stop did not land on team A alone")
	}

	// Nobody but members (or the operator) writes the demo team.
	if code, _ := f.do("PUT", "/api/kill?team="+id(f.demo), `{"on":true}`, b, false); code != 404 && code != 403 {
		t.Fatalf("B stops the demo team: %d", code)
	}

	// The operator may name any team.
	if code, out := f.do("GET", "/api/me?team="+id(f.teamB), "", nil, true); code != 200 || teamName(out) != "Team B" || out["access"] != "admin" {
		t.Fatalf("operator me: %d %v", code, out)
	}

	// Facts are scoped: a demo fact is not readable as team A.
	var factID int64
	if err := f.pool.QueryRow(context.Background(), `select id from mandate.fact where team_id = $1 limit 1`, f.demo.ID).Scan(&factID); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.do("GET", "/api/facts/"+itoa(int(factID)), "", nil, false); code != 200 {
		t.Fatalf("demo fact as anonymous: %d", code)
	}
	if code, _ := f.do("GET", "/api/facts/"+itoa(int(factID)), "", a, false); code != 404 {
		t.Fatalf("demo fact as team A: %d", code)
	}

	// Deleting team A removes its data; team B is untouched.
	if code, _ := f.do("DELETE", "/api/team", "", a, false); code != 200 {
		t.Fatalf("A deletes A: %d", code)
	}
	if code, _ := f.do("GET", "/api/me", "", a, false); code != 200 {
		t.Fatalf("A me after delete: %d", code)
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `select count(*) from mandate.team_setting where team_id = $1`, f.teamA.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("team A settings left after delete: %d", n)
	}
	if _, err := f.s.Team(context.Background(), f.teamB.ID); err != nil {
		t.Fatalf("team B gone: %v", err)
	}
}

func TestPolicyRoutes(t *testing.T) {
	f := setup(t)
	code, out := f.do("GET", "/api/policy", "", nil, false)
	if code != 200 {
		t.Fatalf("policy: %d", code)
	}
	lines, _ := out["lines"].([]any)
	if len(lines) != 5 {
		t.Fatalf("lines = %d", len(lines))
	}
	// Preview a clause against the latest check without saving.
	code, out = f.do("POST", "/api/policy/preview", `{"metric":"largest_position_share","op":"lte","threshold":0.6,"unit":"share","severity":"act","consecutive_checks":3}`, nil, true)
	if code != 200 || out["ok"] != true {
		t.Fatalf("preview: %d %v", code, out)
	}
	rd, _ := out["reading"].(map[string]any)
	if rd["display"] != "52.0%" || rd["would_breach"] != false {
		t.Fatalf("preview reading: %v", rd)
	}
	// A bad clause names its problem.
	code, out = f.do("PUT", "/api/policy", `{"monthly_burn_usd":84000,"stable_mints":[],"lines":[{"metric":"runway_months","op":"gte","threshold":9,"unit":"share","severity":"act","consecutive_checks":3}]}`, nil, true)
	if code != 400 || !strings.HasPrefix(out["sentence"].(string), `"Runway": `) {
		t.Fatalf("bad policy: %d %v", code, out)
	}
	// Saving makes a new version.
	code, out = f.do("PUT", "/api/policy", `{"monthly_burn_usd":84000,"stable_mints":[],"lines":[{"line_id":"runway","metric":"runway_months","op":"gte","threshold":9,"unit":"months","severity":"warn","consecutive_checks":3}]}`, nil, true)
	if code != 200 || out["version"] != float64(2) {
		t.Fatalf("save policy: %d %v", code, out)
	}
}

func TestControlLimits(t *testing.T) {
	f := setup(t)
	q := "?team=" + strconv.FormatInt(f.teamB.ID, 10)
	code, out := f.do("GET", "/api/controls"+q, "", nil, true)
	limits, _ := out["limits"].(map[string]any)
	if code != 200 || limits["max_proposal_usd"] != float64(50000) || limits["max_proposals_per_day"] != float64(2) {
		t.Fatalf("defaults: %d %v", code, out["limits"])
	}
	for _, bad := range []string{`{}`, `{"max_proposal_usd":0}`, `{"max_proposals_per_day":11}`, `{"daily_ai_usd":11}`} {
		if code, _ := f.do("PUT", "/api/controls/limits"+q, bad, nil, true); code != 400 {
			t.Fatalf("%s: %d, want 400", bad, code)
		}
	}
	code, out = f.do("PUT", "/api/controls/limits"+q, `{"max_proposal_usd":2500,"max_proposals_per_day":1}`, nil, true)
	limits, _ = out["limits"].(map[string]any)
	if code != 200 || limits["max_proposal_usd"] != float64(2500) || limits["max_proposals_per_day"] != float64(1) || limits["daily_ai_usd"] != float64(5) {
		t.Fatalf("set: %d %v", code, out["limits"])
	}
}
