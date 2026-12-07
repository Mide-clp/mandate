package fingerprint

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

// ValidatorURLEnv names the LOCAL test validator (make test-fingerprint).
const ValidatorURLEnv = "MANDATE_VALIDATOR_URL"

const validatorDB = "mandate_fingerprint"

// localRPC refuses anything but a loopback validator with a private genesis.
func localRPC(t *testing.T, raw string) *wallet.Client {
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatalf("refusing: %s must be a loopback validator", ValidatorURLEnv)
	}
	c := wallet.NewClient(raw, nil)
	var g string
	if err := c.Call(context.Background(), "getGenesisHash", []any{}, &g); err != nil {
		t.Fatalf("the validator does not answer: %v", err)
	}
	if n, ok := Genesis[g]; ok {
		t.Fatalf("refusing: this RPC is %s", n)
	}
	if cl, err := ClusterOf(g, raw); err != nil || cl != Localnet {
		t.Fatalf("refusing: %s %v", cl, err)
	}
	return c
}

func ownDB(t *testing.T, dsn string) *pgxpool.Pool {
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	_, _ = admin.Exec(ctx, `drop database if exists `+validatorDB+` with (force)`)
	if _, err := admin.Exec(ctx, `create database `+validatorDB); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(dsn)
	u.Path = "/" + validatorDB
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), `drop database if exists `+validatorDB+` with (force)`)
	})
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	return pool
}

func airdrop(t *testing.T, c *wallet.Client, to wallet.PublicKey, lamports uint64) {
	ctx := context.Background()
	var sig string
	if err := c.Call(ctx, "requestAirdrop", []any{to.String(), lamports}, &sig); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if b, err := c.GetBalance(ctx, to); err == nil && b >= lamports {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("the airdrop did not land")
}

func addNote(t *testing.T, pool *pgxpool.Pool, sha string) int64 {
	var id int64
	err := pool.QueryRow(context.Background(), `insert into mandate.analyst_note (mint, symbol, status, canonical, sha256, written_at)
		values ('Tok1111111111111111111111111111111111111111', 'AAA', 'ready', '{}', $1, now()) returning id`, sha).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestValidatorFingerprint sends a note's memo on a LOCAL test validator
// with an ephemeral key made in memory: the memo lands, its signature and
// slot are stored, a second pass sends nothing, and an unfunded key is
// refused below 0.005 SOL.
func TestValidatorFingerprint(t *testing.T) {
	rpcURL := os.Getenv(ValidatorURLEnv)
	if rpcURL == "" {
		t.Skip(ValidatorURLEnv + " not set (make test-fingerprint)")
	}
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Fatal("MANDATE_TEST_DSN is needed beside " + ValidatorURLEnv)
	}
	ctx := context.Background()
	rpc := localRPC(t, rpcURL)
	pool := ownDB(t, dsn)

	// An unfunded key: refused, nothing sent.
	poor, _ := hotkey.NewEphemeral()
	sha := strings.Repeat("ab", 32)
	id := addNote(t, pool, sha)
	loop := &Loop{Pool: pool, On: func() bool { return true }, Cluster: Localnet,
		Sender: func(context.Context) (*Sender, string, error) {
			return &Sender{RPC: rpc, Signer: poor, Poll: time.Second}, Localnet, nil
		}}
	if err := loop.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	_ = pool.QueryRow(ctx, `select fingerprint_state from mandate.analyst_note where id = $1`, id).Scan(&state)
	if state != "" || !strings.Contains(loop.said, "under 0.005 SOL") {
		t.Fatalf("an unfunded key: state %q, said %q", state, loop.said)
	}
	t.Logf("validator: unfunded key refused: %s", loop.said)

	// The agent's key, funded.
	agent, _ := hotkey.NewEphemeral()
	airdrop(t, rpc, agent.PublicKey(), 1_000_000_000)
	loop.Sender = func(context.Context) (*Sender, string, error) {
		return &Sender{RPC: rpc, Signer: agent, Poll: time.Second}, Localnet, nil
	}
	loop.said = ""
	if err := loop.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	var sig, memo string
	var slot int64
	_ = pool.QueryRow(ctx, `select fingerprint_state, coalesce(fingerprint_signature, ''), coalesce(fingerprint_memo, ''),
		coalesce(fingerprint_slot, 0) from mandate.analyst_note where id = $1`, id).Scan(&state, &sig, &memo, &slot)
	if state != "landed" || sig == "" || slot == 0 || memo != MemoPrefix+sha {
		t.Fatalf("after the pass: state %q sig %q memo %q slot %d", state, sig, memo, slot)
	}
	s, _ := wallet.ParseSignature(sig)
	meta, err := rpc.GetTransaction(ctx, s)
	if err != nil || meta == nil || meta.Message == nil {
		t.Fatalf("the transaction: %v", err)
	}
	ixs, _ := meta.Message.Decompile(nil)
	memos := 0
	for _, ix := range ixs {
		switch ix.ProgramID {
		case wallet.MemoProgram:
			memos++
			if string(ix.Data) != memo {
				t.Fatalf("the memo on chain reads %q", ix.Data)
			}
		case wallet.ComputeBudgetProgram:
		default:
			t.Fatalf("an instruction for %s", ix.ProgramID)
		}
	}
	if memos != 1 || meta.Message.FeePayer() != agent.PublicKey() || meta.Message.Header.NumRequiredSignatures != 1 {
		t.Fatalf("memos %d, fee payer %s", memos, meta.Message.FeePayer())
	}
	units := uint64(0)
	if meta.ComputeUnits != nil {
		units = *meta.ComputeUnits
	}
	t.Logf("validator: note %d memo %q landed in slot %d, signature %s, fee %d lamports, %d compute units, %d bytes",
		id, memo, slot, sig, meta.Fee, units, len(meta.Message.Serialize())+1+64)

	// A second pass sends nothing more for the same note.
	if err := loop.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	sigs, err := rpc.GetSignaturesForAddress(ctx, agent.PublicKey(), "", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(sigs) != 2 { // the airdrop that funded it, and one memo
		t.Fatalf("%d transactions on Mandate's key, want 2 (the airdrop and one memo)", len(sigs))
	}

	// A crash after recording but before landing: the stored signature is
	// settled from Solana on the next pass, never sent twice.
	id2 := addNote(t, pool, strings.Repeat("cd", 32))
	snd := &Sender{RPC: rpc, Signer: agent, Poll: time.Second}
	m2, _ := MemoFor(strings.Repeat("cd", 32))
	tx, last, err := snd.Build(ctx, m2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update mandate.analyst_note set fingerprint_state = 'sending', fingerprint_memo = $2,
		fingerprint_signature = $3, fingerprint_last_valid = $4 where id = $1`, id2, m2, tx.ID().String(), int64(last)); err != nil {
		t.Fatal(err)
	}
	if _, err := rpc.SendTransaction(ctx, tx.Serialize()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30 && state != "landed"; i++ {
		time.Sleep(time.Second)
		_ = loop.Pass(ctx)
		_ = pool.QueryRow(ctx, `select fingerprint_state from mandate.analyst_note where id = $1`, id2).Scan(&state)
	}
	if state != "landed" {
		t.Fatalf("the memo in flight was not settled: %q", state)
	}
	sigs, _ = rpc.GetSignaturesForAddress(ctx, agent.PublicKey(), "", "", 10)
	if len(sigs) != 2 {
		t.Fatalf("%d transactions from Mandate's key, want 2 (one per note)", len(sigs))
	}
	t.Logf("validator: a memo in flight at a crash was settled from Solana; 2 notes, 2 memos")
}
