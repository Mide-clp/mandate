package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
)

// The switcher's wallets: a signed-in wallet's own first, then the wallets
// it opened, newest first, with names, values and teams; signed out, sign
// in; another wallet never sees them; deleting your data forgets them.
func TestMyWallets(t *testing.T) {
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, `drop schema if exists mandate cascade`)
	_, _ = pool.Exec(ctx, `delete from console_sessions`)
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	me, other := "MeWa11et"+strings.Repeat("A", 36), "OtherWa11et"+strings.Repeat("B", 33)
	key := func(name string) string {
		return wallet.PublicKey(sha256.Sum256([]byte("my wallets test " + name))).String()
	}
	a, b := key("a"), key("b")
	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803").WithCookieName("mandate_session")
	srv := &api.Server{Store: st, Guard: guard, Mode: func(context.Context) api.Mode { return api.Mode{Mode: "live"} },
		Wallets: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) })}
	forgot := false
	srv.Forget = func(context.Context, string) error { forgot = true; return nil }
	hs := &holdings.Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}}}
	myWallets(srv, st, pool, hs)
	h := srv.Handler()
	now := time.Now()
	cookie := func(id, w string) string {
		if err := (auth.PGStore{Pool: pool}).Create(ctx, auth.HashID(id), w, auth.RoleUser, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return "mandate_session=" + id
	}
	asMe, asOther := cookie("mine-session", me), cookie("other-session", other)
	do := func(method, path, body, c string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "http://localhost:8803")
		if c != "" {
			req.Header.Set("Cookie", c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, out := do("GET", "/api/me/wallets", "", ""); code != 401 || out["error"] != "sign_in" {
		t.Fatalf("signed out: %d %v", code, out)
	}
	// opening two wallets signed in keeps them; signed out keeps nothing
	do("GET", "/api/wallets/"+a, "", asMe)
	time.Sleep(10 * time.Millisecond)
	do("GET", "/api/wallets/"+b, "", asMe)
	do("GET", "/api/wallets/"+a, "", "")
	// a team's vault, opened from its Squads, is not kept as a checked wallet
	vault := wallet.PublicKey(sha256.Sum256([]byte("my wallets test vault"))).String()
	if _, err := pool.Exec(ctx, `insert into mandate.team (name, multisig, created_by) values ('T', 'MuLtisigVault' || repeat('1', 31), 'test')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.treasury (team_id, name, multisig, vault) select id, 'T', multisig, $1 from mandate.team where name = 'T'`, vault); err != nil {
		t.Fatal(err)
	}
	do("GET", "/api/wallets/"+vault, "", asMe)
	var kept int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.user_wallet where address = $1`, vault).Scan(&kept)
	if kept != 0 {
		t.Fatal("a team's vault was kept as a checked wallet")
	}
	v := 1500.5
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(b), "b…", now, []notes.Holding{{Rank: 1, Mint: "m", Symbol: "M", ValueUSD: &v}}, 0); err != nil {
		t.Fatal(err)
	}
	// a read wallet holding nothing is worth $0
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(a), "a…", now, nil, 0); err != nil {
		t.Fatal(err)
	}
	if code, out := do("PUT", "/api/me/wallets/"+a, `{"name": "  Cold   store "}`, asMe); code != 200 || out["name"] != "Cold store" {
		t.Fatalf("name: %d %v", code, out)
	}
	code, out := do("GET", "/api/me/wallets", "", asMe)
	own, _ := out["own"].(map[string]any)
	ws, _ := out["checked"].([]any)
	if code != 200 || own["address"] != me || len(ws) != 2 {
		t.Fatalf("wallets: %d %v", code, out)
	}
	first, second := ws[0].(map[string]any), ws[1].(map[string]any)
	if first["address"] != b || first["value_usd"] != 1500.5 || first["needs"] != 0.0 || second["address"] != a || second["name"] != "Cold store" || second["value_usd"] != 0.0 {
		t.Fatalf("order and fields: %v", ws)
	}
	if teams, _ := out["teams"].([]any); teams == nil {
		t.Fatalf("teams: %v", out)
	}
	if _, out := do("GET", "/api/me/wallets", "", asOther); len(out["checked"].([]any)) != 0 {
		t.Fatalf("another wallet saw them: %v", out)
	}
	if code, _ := do("PUT", "/api/me/wallets/"+a, `{"name": "`+strings.Repeat("x", MyNameMax+1)+`"}`, asMe); code != 400 {
		t.Fatalf("a long name: %d", code)
	}
	if code, _ := do("DELETE", "/api/me/wallets/"+b, "", asMe); code != 204 {
		t.Fatalf("forget: %d", code)
	}
	if _, out := do("GET", "/api/me/wallets", "", asMe); len(out["checked"].([]any)) != 1 {
		t.Fatalf("after forgetting: %v", out)
	}
	// a sale pattern each: deleting my data leaves none of mine, the other's stays
	for _, w := range []string{me, other} {
		if _, err := pool.Exec(ctx, `insert into mandate.wallet_pattern (wallet_hash, found_at, body) values ($1, now(), '{}')`, notes.WalletHash(w)); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := do("DELETE", "/api/me", "", asMe); code != 200 || !forgot {
		t.Fatalf("delete my data: %d %v %v", code, out, forgot)
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.user_wallet`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d checked wallets left after deleting my data", n)
	}
	_ = pool.QueryRow(ctx, `select count(*) from mandate.wallet_pattern where wallet_hash = $1`, notes.WalletHash(me)).Scan(&n)
	if n != 0 {
		t.Fatalf("%d sale patterns left after deleting my data", n)
	}
	_ = pool.QueryRow(ctx, `select count(*) from mandate.wallet_pattern where wallet_hash = $1`, notes.WalletHash(other)).Scan(&n)
	if n != 1 {
		t.Fatalf("another wallet's sale pattern: %d rows", n)
	}
}
