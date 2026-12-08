package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/longtail-platform/go/dbtest"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/migrations"
)

// The console_sessions table on a temporary Postgres (LONGTAIL_TEST_DSN, never the app database).
// The test covers create, read, touch without a longer expiry, expiry, delete and the daily prune.
func TestPGStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := PGStore{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	live, old := HashID("pg-test-live-"+now.String()), HashID("pg-test-old-"+now.String())
	t.Cleanup(func() { _ = s.Delete(ctx, live); _ = s.Delete(ctx, old) })
	if err := s.Create(ctx, live, "", RoleAdmin, "ua", now, now.Add(SessionTTL)); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, old, "", RoleAdmin, "ua", now.Add(-8*24*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, live, now)
	if err != nil || got == nil || !got.ExpiresAt.Equal(now.Add(SessionTTL)) || got.Role != RoleAdmin || got.Subject != "" {
		t.Fatalf("get: %+v %v", got, err)
	}
	if got, _ := s.Get(ctx, old, now); got != nil {
		t.Fatal("an expired session must not be returned")
	}
	later := now.Add(time.Hour)
	if got, err := s.Touch(ctx, live, later); got == nil || err != nil || got.Role != RoleAdmin {
		t.Fatalf("touch: %+v %v", got, err)
	}
	if got, _ := s.Touch(ctx, old, later); got != nil {
		t.Fatal("touching an expired session must return nothing")
	}
	got, _ = s.Get(ctx, live, later)
	if !got.LastUsedAt.Equal(later) || !got.ExpiresAt.Equal(now.Add(SessionTTL)) {
		t.Fatalf("after touch: %+v", got)
	}
	if n, err := s.Prune(ctx, now); err != nil || n < 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	var left int
	_ = pool.QueryRow(ctx, `select count(*) from console_sessions where id_hash = any($1)`, [][]byte{live, old}).Scan(&left)
	if left != 1 {
		t.Fatalf("after prune %d rows", left)
	}
	if err := s.Delete(ctx, live); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, live, now); got != nil {
		t.Fatal("deleted session still there")
	}
}

// Migration 0003 on a database that already has sessions from 0001.
// The old rows all come from the operator token, so they become admin with no subject.
// Then the test covers wallet sessions, the role check, DeleteSubject and the nonce table.
func TestPGWalletSessionsAndNonces(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbtest.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	base, err := migrations.FS.ReadFile("0001_base.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(base)); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	legacy := HashID("pg-test-legacy")
	if _, err := pool.Exec(ctx, `insert into console_sessions (id_hash, expires_at) values ($1, $2)`, legacy, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := dbtest.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := PGStore{Pool: pool}
	got, err := s.Get(ctx, legacy, now)
	if err != nil || got == nil || got.Subject != "" || got.Role != RoleAdmin {
		t.Fatalf("legacy session after 0003: %+v %v", got, err)
	}
	if _, err := pool.Exec(ctx, `insert into console_sessions (id_hash, expires_at, subject) values ($1, $2, 'x')`, HashID("pg-test-default"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var role string
	_ = pool.QueryRow(ctx, `select role from console_sessions where id_hash = $1`, HashID("pg-test-default")).Scan(&role)
	if role != "user" {
		t.Fatalf("default role %q", role)
	}
	if _, err := pool.Exec(ctx, `insert into console_sessions (id_hash, expires_at, role) values ($1, $2, 'root')`, HashID("pg-test-bad"), now.Add(time.Hour)); err == nil {
		t.Fatal("a role other than user or admin must be refused")
	}

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	addr := wallet.Base58Encode(pub)
	a, b := HashID("pg-test-wallet-a"), HashID("pg-test-wallet-b")
	for _, h := range [][]byte{a, b} {
		if err := s.Create(ctx, h, addr, RoleUser, "ua", now, now.Add(SessionTTL)); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Touch(ctx, a, now.Add(time.Minute)); err != nil || got == nil || got.Subject != addr || got.Role != RoleUser {
		t.Fatalf("wallet touch: %+v %v", got, err)
	}

	n := Nonce{Hash: nonceHash("pg-test-nonce"), Address: addr, IssuedAt: now, ExpiresAt: now.Add(NonceTTL)}
	if err := s.PutNonce(ctx, n); err != nil {
		t.Fatal(err)
	}
	other := n
	other.ExpiresAt = n.ExpiresAt.Add(time.Hour)
	if ok, err := s.UseNonce(ctx, other, now); ok || err != nil {
		t.Fatalf("a nonce with another expiry must not be spent: %v %v", ok, err)
	}
	if ok, err := s.UseNonce(ctx, n, now.Add(NonceTTL)); ok || err != nil {
		t.Fatalf("an expired nonce must not be spent: %v %v", ok, err)
	}
	if ok, err := s.UseNonce(ctx, n, now); !ok || err != nil {
		t.Fatalf("use: %v %v", ok, err)
	}
	if ok, _ := s.UseNonce(ctx, n, now); ok {
		t.Fatal("a nonce must be single use")
	}
	var stored []byte
	_ = pool.QueryRow(ctx, `select nonce_hash from wallet_nonces where address = $1`, addr).Scan(&stored)
	if string(stored) != string(nonceHash("pg-test-nonce")) {
		t.Fatal("only the nonce's hash is stored")
	}
	if pruned, err := s.PruneNonces(ctx, now.Add(NonceTTL)); err != nil || pruned != 1 {
		t.Fatalf("prune nonces: %d %v", pruned, err)
	}

	if err := s.PutNonce(ctx, Nonce{Hash: nonceHash("pg-test-nonce-2"), Address: addr, IssuedAt: now, ExpiresAt: now.Add(NonceTTL)}); err != nil {
		t.Fatal(err)
	}
	g := New("", s)
	if removed, err := g.DeleteSubject(ctx, addr); err != nil || removed != 2 {
		t.Fatalf("delete subject: %d %v", removed, err)
	}
	var sessions, nonces int
	_ = pool.QueryRow(ctx, `select count(*) from console_sessions where subject = $1`, addr).Scan(&sessions)
	_ = pool.QueryRow(ctx, `select count(*) from wallet_nonces where address = $1`, addr).Scan(&nonces)
	if sessions != 0 || nonces != 0 {
		t.Fatalf("after delete: %d sessions, %d nonces", sessions, nonces)
	}
	if got, _ := s.Get(ctx, legacy, now); got == nil {
		t.Fatal("deleting a wallet's data must not sign the operator out")
	}
	if _, err := s.DeleteSubject(ctx, ""); err == nil {
		t.Fatal("an empty subject must be refused")
	}
}
