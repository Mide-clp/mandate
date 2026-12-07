package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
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

	"github.com/mide-clp/mandate/internal/activity"
	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/desk"
	"github.com/mide-clp/mandate/internal/list"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/yours"
)

// Activity follows the wallet in view: the coin steps (notes, checks,
// results) show to everyone viewing it; what the wallet did itself (its
// questions, research in depth it started, its list changes) shows only to
// that wallet signed in: never to someone who enters its address signed out
// or signed in as another wallet.
func TestActivityYoursPrivate(t *testing.T) {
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
	key := func(name string) string {
		return wallet.PublicKey(sha256.Sum256([]byte("activity yours test " + name))).String()
	}
	me, other, mint, mint2 := key("me"), key("other"), key("coin"), key("coin2")
	now := time.Now().UTC().Truncate(time.Second)

	// a coin step: a note on a coin the wallet holds
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_note (mint, symbol, status, sha256, written_at) values ($1, 'JUP', 'ready', md5($1), $2)`,
		mint, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	v := 10.0
	if err := (notes.DB{Pool: pool}).SaveHoldings(ctx, notes.WalletHash(me), notes.ShortAddress(me), now.Add(-3*time.Hour),
		[]notes.Holding{{Rank: 1, Mint: mint, Symbol: "JUP", ValueUSD: &v, Judged: true}}, 0); err != nil {
		t.Fatal(err)
	}
	// what the wallet did: a question, research in depth, a list change
	if _, err := pool.Exec(ctx, `insert into mandate.research_subject (mint, subject_id, item_id, via) values ($1, 'subj-1', 'item-1', 'coin')`, mint); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.research_ask (ask_id, subject_id, wallet_hash, asked_at) values ('ask-1', 'subj-1', $1, $2)`,
		notes.WalletHash(me), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := yours.Record(ctx, pool, me, yours.Dive, mint, "JUP"); err != nil {
		t.Fatal(err)
	}
	ls := &list.Service{Pool: pool, Did: func(ctx context.Context, w, kind, m, sym string) { didYours(ctx, pool, w, kind, m, sym) },
		Coin: func(_ context.Context, q string) (desk.Coin, error) { return desk.Coin{Mint: q, Symbol: "WIF"}, nil }}
	if err := ls.Add(ctx, me, mint2); err != nil {
		t.Fatal(err)
	}
	if err := ls.Remove(ctx, me, mint2); err != nil {
		t.Fatal(err)
	}
	if err := ls.Remove(ctx, me, mint2); err != nil { // not on the list: nothing kept
		t.Fatal(err)
	}

	guard := auth.New("test-operator-token-not-a-secret", auth.PGStore{Pool: pool}, "http://localhost:8803").WithCookieName("mandate_session")
	srv := &api.Server{Store: store.New(pool), Guard: guard, Mode: func(context.Context) api.Mode { return api.Mode{Mode: "live"} },
		Activity: &activity.Feed{Pool: pool}}
	h := srv.Handler()
	cookie := func(id, w string) string {
		if err := (auth.PGStore{Pool: pool}).Create(ctx, auth.HashID(id), w, auth.RoleUser, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return "mandate_session=" + id
	}
	asMe, asOther := cookie("yours-me", me), cookie("yours-other", other)
	read := func(path, c string) activity.Out {
		req := httptest.NewRequest("GET", path, nil)
		if c != "" {
			req.Header.Set("Cookie", c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out activity.Out
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return out
	}
	kinds := func(out activity.Out) map[string]int {
		k := map[string]int{}
		for _, s := range out.Steps {
			k[s.Kind]++
			if s.Kind != activity.KindYours && strings.HasPrefix(s.Lead, "You ") {
				t.Fatalf("a private line outside yours: %+v", s)
			}
		}
		return k
	}

	// the wallet itself, signed in: its address named, or none named
	for _, path := range []string{"/api/activity?wallet=" + me, "/api/activity"} {
		out := read(path, asMe)
		k := kinds(out)
		if k[activity.KindNotes] != 1 || k[activity.KindYours] != 4 || out.Counts[activity.KindYours] != 4 {
			t.Fatalf("%s as the wallet: %v %v", path, k, out.Counts)
		}
		leads := []string{}
		for _, s := range out.Steps {
			if s.Kind == activity.KindYours {
				leads = append(leads, s.Lead)
			}
		}
		want := []string{"You took WIF off your list", "You added WIF to your list", "You had JUP researched in depth", "You asked about JUP"}
		if strings.Join(leads, "|") != strings.Join(want, "|") {
			t.Fatalf("%s leads: %q", path, leads)
		}
		if f := read(path+map[bool]string{true: "&", false: "?"}[strings.Contains(path, "?")]+"f=yours", asMe); len(f.Steps) != 4 {
			t.Fatalf("%s f=yours: %+v", path, f.Steps)
		}
	}
	// its address entered signed out, or by another wallet signed in: the
	// coin steps only
	for _, c := range []string{"", asOther} {
		for _, f := range []string{"", "&f=yours", "&f=all"} {
			out := read("/api/activity?wallet="+me+f, c)
			k := kinds(out)
			if k[activity.KindYours] != 0 || out.Counts[activity.KindYours] != 0 {
				t.Fatalf("viewer %q f %q saw the wallet's own: %v %+v", c, f, out.Counts, out.Steps)
			}
			if f != "&f=yours" && k[activity.KindNotes] != 1 {
				t.Fatalf("viewer %q f %q: no coin step: %v", c, f, k)
			}
		}
	}
	// the other wallet's own Activity shows none of it either
	if k := kinds(read("/api/activity", asOther)); k[activity.KindYours] != 0 {
		t.Fatalf("another wallet's own Activity: %v", k)
	}

	// deleting the wallet's data forgets what it did and whose questions were
	if err := yours.Forget(ctx, pool, me); err != nil {
		t.Fatal(err)
	}
	if evs, err := yours.Of(ctx, pool, me, 10); err != nil || len(evs) != 0 {
		t.Fatalf("after forgetting: %v %v", evs, err)
	}
}
