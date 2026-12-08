package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/store"
)

// memberRPC answers the member reads: every multisig whose members include
// the key asked for, at the place asked.
type memberRPC struct {
	mu    sync.Mutex
	accts map[string][]byte
	calls int
	down  bool
}

func (f *memberRPC) Call(_ context.Context, method string, params any, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.down || method != "getProgramAccounts" {
		return errors.New("fake RPC: down")
	}
	ps := params.([]any)
	opts := ps[1].(map[string]any)
	var off int
	var who string
	for _, x := range opts["filters"].([]any) {
		mc := x.(map[string]any)["memcmp"].(map[string]any)
		if o := mc["offset"].(int); o > 0 {
			off, who = o, mc["bytes"].(string)
		}
	}
	res := []any{}
	for k, data := range f.accts {
		if off+32 <= len(data) && wallet.Base58Encode(data[off:off+32]) == who {
			res = append(res, map[string]any{"pubkey": k, "account": map[string]any{"data": []string{base64.StdEncoding.EncodeToString(data), "base64"}}})
		}
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

// Your Squads: the Squads the signed-in wallet is a member of are found on
// Solana and listed; a vault's address saves its Squads with a name; a
// saved one is renamed and removed, a member's is never removed; a wallet
// or a vault with no team is refused with what it is; another wallet sees
// none of it; deleting your data forgets them.
func TestMySquads(t *testing.T) {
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
	key := func(name string) wallet.PublicKey {
		return wallet.PublicKey(sha256.Sum256([]byte("my squads test " + name)))
	}
	me, other := key("me"), key("other")
	team := key("team")   // me is its second member
	saved := key("saved") // a Squads me only checked
	vault0, _, _ := squads.VaultAddress(saved, 0)
	rc := key("rent")
	rpc := &memberRPC{accts: map[string][]byte{
		team.String(): squads.EncodeMultisig(&squads.Multisig{CreateKey: key("c1"), Threshold: 2, RentCollector: &rc,
			Members: []squads.Member{{Key: key("someone"), Permissions: 7}, {Key: me, Permissions: 7}}}),
		saved.String(): squads.EncodeMultisig(&squads.Multisig{CreateKey: key("c2"), Threshold: 1, Members: []squads.Member{{Key: other, Permissions: 7}}}),
	}}
	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803").WithCookieName("mandate_session")
	srv := &api.Server{Store: st, Guard: guard, Mode: func(context.Context) api.Mode { return api.Mode{Mode: "live"} }}
	forgot := false
	srv.Forget = func(context.Context, string) error { forgot = true; return nil }
	srv.CheckupKind = func(_ context.Context, a string) (string, string, error) {
		switch a {
		case vault0.String(), saved.String():
			return "squads", saved.String(), nil
		case key("lonely vault").String():
			return "vault", a, nil
		case key("busy vault").String():
			return "", "", checkup.ErrVaultRead
		}
		return "wallet", a, nil
	}
	hs := &holdings.Service{Notes: &notes.Service{DB: notes.DB{Pool: pool}}}
	mySquadsWith(srv, st, pool, hs, func() squads.Caller { return rpc })
	h := srv.Handler()
	now := time.Now()
	cookie := func(id string, w wallet.PublicKey) string {
		if err := (auth.PGStore{Pool: pool}).Create(ctx, auth.HashID(id), w.String(), auth.RoleUser, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return "mandate_session=" + id
	}
	asMe, asOther := cookie("me-session", me), cookie("other-session", other)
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
	list := func(c string) []map[string]any {
		t.Helper()
		code, out := do("GET", "/api/me/squads", "", c)
		if code != 200 {
			t.Fatalf("list: %d %v", code, out)
		}
		var rows []map[string]any
		for _, x := range out["squads"].([]any) {
			rows = append(rows, x.(map[string]any))
		}
		return rows
	}

	if code, out := do("GET", "/api/me/squads", "", ""); code != 401 || out["error"] != "sign_in" {
		t.Fatalf("signed out: %d %v", code, out)
	}
	// the member's Squads, found on Solana (its rent collector moves the members along)
	rows := list(asMe)
	if len(rows) != 1 || rows[0]["multisig"] != team.String() || rows[0]["member"] != true || rows[0]["saved"] != false {
		t.Fatalf("member: %v", rows)
	}
	calls := rpc.calls
	list(asMe)
	if rpc.calls != calls {
		t.Fatalf("asked Solana again within %s", memberScanEvery)
	}
	// a vault's address saves its Squads, with a name
	if code, out := do("PUT", "/api/me/squads/"+vault0.String(), `{"name":"  Grants   fund "}`, asMe); code != 200 || out["multisig"] != saved.String() || out["name"] != "Grants fund" {
		t.Fatalf("save: %d %v", code, out)
	}
	rows = list(asMe)
	if len(rows) != 2 || rows[1]["multisig"] != saved.String() || rows[1]["name"] != "Grants fund" || rows[1]["vault"] != vault0.String() {
		t.Fatalf("saved: %v", rows)
	}
	// with its newest check-up
	if _, err := pool.Exec(ctx, `insert into mandate.checkup (id, address, kind, status, report, finished_at) values
		('cccccccccccccccccccccccccc', $1, 'squads', 'ready', '{"verdict":{"sentence":"2 of 4 parts need work.","need_work":2}}', now())`, saved.String()); err != nil {
		t.Fatal(err)
	}
	rows = list(asMe)
	if cu, _ := rows[1]["checkup"].(map[string]any); cu == nil || cu["sentence"] != "2 of 4 parts need work." || cu["need_work"] != float64(2) {
		t.Fatalf("check-up: %v", rows[1])
	}
	// renamed with no read
	if code, out := do("PUT", "/api/me/squads/"+saved.String(), `{"name":"Grants"}`, asMe); code != 200 || out["name"] != "Grants" {
		t.Fatalf("rename: %d %v", code, out)
	}
	// refused with what the address is
	for a, want := range map[string]string{key("a wallet").String(): "wallet", key("lonely vault").String(): "no_team", key("busy vault").String(): "solana", "nope": "bad_address"} {
		if code, out := do("PUT", "/api/me/squads/"+a, `{"name":""}`, asMe); code < 400 || out["error"] != want {
			t.Fatalf("%s: %d %v", want, code, out)
		}
	}
	if code, out := do("PUT", "/api/me/squads/"+saved.String(), `{"name":"`+strings.Repeat("x", MyNameMax+1)+`"}`, asMe); code != 400 || out["error"] != "bad_name" {
		t.Fatalf("long name: %d %v", code, out)
	}
	// another wallet sees none of mine: only its own member Squads
	if rows := list(asOther); len(rows) != 1 || rows[0]["multisig"] != saved.String() || rows[0]["name"] != "" {
		t.Fatalf("other: %v", rows)
	}
	// hiding a member's Squads is only this wallet's: it stays in the list with hidden
	hidden := func(c string) bool {
		for _, r := range list(c) {
			if r["multisig"] == team.String() {
				return r["hidden"] == true
			}
		}
		t.Fatalf("the team left the list")
		return false
	}
	if code, _ := do("POST", "/api/me/squads/"+team.String()+"/hidden", "", ""); code != 401 {
		t.Fatalf("hide signed out: %d", code)
	}
	if code, out := do("POST", "/api/me/squads/"+team.String()+"/hidden", "", asMe); code != 200 || out["hidden"] != true || !hidden(asMe) {
		t.Fatalf("hide: %d %v", code, out)
	}
	if code, _ := do("DELETE", "/api/me/squads/"+team.String()+"/hidden", "", asMe); code != 200 || hidden(asMe) {
		t.Fatalf("show: %d", code)
	}
	if code, _ := do("PUT", "/api/me/squads/"+team.String()+"/hidden", `{"hidden":true}`, asMe); code != 204 || !hidden(asMe) {
		t.Fatalf("put hidden: %d", code)
	}
	if code, _ := do("PUT", "/api/me/squads/"+team.String()+"/hidden", `{}`, asMe); code != 400 {
		t.Fatalf("put without hidden: %d", code)
	}
	if code, out := do("POST", "/api/me/squads/"+key("not mine").String()+"/hidden", "", asMe); code != 404 || out["error"] != "not_yours" {
		t.Fatalf("not in the list: %d %v", code, out)
	}
	if code, _ := do("PUT", "/api/me/squads/"+team.String()+"/hidden", `{"hidden":false}`, asMe); code != 204 || hidden(asMe) {
		t.Fatalf("put shown: %d", code)
	}
	// a member's Squads stays; a saved one goes
	if code, out := do("DELETE", "/api/me/squads/"+team.String(), "", asMe); code != 409 || out["error"] != "member" {
		t.Fatalf("remove member's: %d %v", code, out)
	}
	if code, _ := do("DELETE", "/api/me/squads/"+saved.String(), "", asMe); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if rows := list(asMe); len(rows) != 1 || rows[0]["multisig"] != team.String() {
		t.Fatalf("after remove: %v", rows)
	}
	// Solana down at the first look: an empty list, never an error
	rpc.down = true
	third := cookie("third-session", key("third"))
	if code, out := do("GET", "/api/me/squads", "", third); code != 200 || len(out["squads"].([]any)) != 0 || out["looked_at"] != nil {
		t.Fatalf("down: %d %v", code, out)
	}
	if err := srv.Forget(ctx, me.String()); err != nil || !forgot {
		t.Fatalf("forget: %v %v", err, forgot)
	}
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from mandate.user_squads where owner_hash = $1`, notes.WalletHash(me.String())).Scan(&n)
	if n != 0 {
		t.Fatalf("forgotten: %d left", n)
	}
}
