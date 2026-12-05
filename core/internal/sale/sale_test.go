package sale

import (
	"bytes"
	"context"
	"encoding/base64"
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
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/jupiter"
	"github.com/mide-clp/mandate/internal/jupiter/jupitertest"
	"github.com/mide-clp/mandate/internal/notes"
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
	return pool
}

// fakeChain answers the reads a sale makes. It cannot send: Chain has no
// such method.
type fakeChain struct {
	accts  []wallet.TokenAccount
	tables map[wallet.PublicKey][]wallet.PublicKey
	fail   bool
	simErr string
	meta   *wallet.TxMeta
	sims   int
}

func (c *fakeChain) GetTokenAccountsByOwner(ctx context.Context, owner wallet.PublicKey) ([]wallet.TokenAccount, error) {
	if c.fail {
		return nil, errors.New("down")
	}
	return c.accts, nil
}
func (c *fakeChain) GetLatestBlockhash(ctx context.Context) (wallet.Hash, uint64, error) {
	return wallet.Hash{7}, 100, nil
}
func (c *fakeChain) GetAddressLookupTable(ctx context.Context, key wallet.PublicKey) ([]wallet.PublicKey, error) {
	return c.tables[key], nil
}
func (c *fakeChain) GetMinimumBalanceForRentExemption(ctx context.Context, size int) (uint64, error) {
	return 2_039_280, nil
}
func (c *fakeChain) SimulateTransaction(ctx context.Context, tx []byte, o wallet.SimOptions) (*wallet.SimResult, error) {
	c.sims++
	if o.SigVerify {
		return nil, errors.New("a sale is test-run without signatures")
	}
	r := &wallet.SimResult{UnitsConsumed: 180_000}
	if c.simErr != "" {
		r.Err = json.RawMessage(c.simErr)
	}
	return r, nil
}
func (c *fakeChain) GetTransaction(ctx context.Context, sig wallet.Signature) (*wallet.TxMeta, error) {
	return c.meta, nil
}

func TestPrepare(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mint := jupitertest.JUP.String()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	var nid, broken, holds int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, name, status, written_at) values ($1, 'jup', 'Jupiter', 'ready', $2) returning id`,
		mint, now.Add(-72*time.Hour)).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	cond := func(n int) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
			values ($1, $2, 'holders', 'lte', 100, 'count', 'Holders stay at or below 100') returning id`, nid, n).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	broken, holds = cond(1), cond(2)
	exec(`insert into mandate.analyst_reading (condition_id, value, state, read_at) values ($1, 120, 'broken', $2), ($3, 50, 'holds', $2)`, broken, now.Add(-time.Hour), holds)

	// the wallet: a synthetic address (the recordings' user), holding 50,000 JUP
	who := jupitertest.Vault()
	src, _ := wallet.AssociatedTokenAddress(who, jupitertest.JUP, wallet.TokenProgram)
	_, sw := jupitertest.Parsed(t, jupitertest.JupDirect)
	_, tabs := jupitertest.Tables(sw)
	chain := &fakeChain{accts: []wallet.TokenAccount{{Account: src, Mint: jupitertest.JUP, Program: wallet.TokenProgram, Raw: 50_000_000_000, Decimals: 6}}, tables: tabs}
	jup := &jupitertest.Server{T: t, Route: map[string]string{"40": jupitertest.JupDirect}}
	js := httptest.NewServer(jup)
	defer js.Close()

	svc := &Service{Pool: pool, Notes: notes.DB{Pool: pool}, Jupiter: &jupiter.Client{BaseURL: js.URL},
		Chain: func() Chain { return chain }, Now: func() time.Time { return now }}
	req := Request{Wallet: who.String(), Mint: mint, Condition: broken}

	// No pool check yet.
	s, err := svc.Prepare(ctx, req, true)
	if err != nil || s.State != StateNoPool {
		t.Fatalf("no pool: %v %+v", err, s)
	}
	// The daily collection's pool reading, with its stored answer.
	exec(`insert into mandate.response (hash, source, url, endpoint, status, fetched_at, bytes, path, body) values
		('hp', 'coingecko', 'https://x/pools/multi/p', '/onchain/networks/{network}/pools/multi/{addresses}', 200, $1, 2, '',
		'{"data":[{"attributes":{"name":"JUP / USDC","address":"Tok2222222222222222222222222222222222222222"}}]}')`, now.Add(-2*time.Hour))
	exec(`insert into mandate.collect_reading (day, network, address, measure, pool, value, unit, response_hash, json_path, fetched_at)
		values ($1, 'solana', $2, 'pool_money', 'Tok2222222222222222222222222222222222222222', 25000000, 'usd', 'hp', 'data[0].attributes.reserve_in_usd', $3)`,
		now.Truncate(24*time.Hour), mint, now.Add(-2*time.Hour))

	// The owner: the unsigned transaction, inspected.
	s, err = svc.Prepare(ctx, req, true)
	if err != nil || s.State != StateReady {
		t.Fatalf("ready: %v %+v (refusal %+v)", err, s, s.Refusal)
	}
	if s.Transaction == "" || !s.All || s.Sells.Display != "50,000 JUP" || s.Pools.Display != "1 pool, found by Jupiter" {
		t.Fatalf("the sheet: %+v %+v %+v", s, s.Sells, s.Pools)
	}
	if s.Drop.PoolName != "JUP / USDC" || !strings.HasPrefix(s.Drop.Display, "Drops the price about") || s.Drop.Source.Answer != "/api/coins/"+mint+"/responses/hp" {
		t.Fatalf("the drop: %+v", s.Drop)
	}
	if s.Least.Display != "11,221.18 USDC" || s.Fee.AccountLamports == 0 || !strings.HasPrefix(s.Fee.Display, "About ") {
		t.Fatalf("least and fee: %+v %+v", s.Least, s.Fee)
	}
	if s.ExpiresAt == nil || s.ExpiresAt.Sub(*s.PreparedAt) != LastsFor || chain.sims != 1 {
		t.Fatalf("times or test run: %+v %d", s, chain.sims)
	}
	raw, _ := base64.StdEncoding.DecodeString(s.Transaction)
	tx, err := wallet.DecodeTransaction(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Message.FeePayer() != who || len(tx.Signatures) != 1 || !tx.Signatures[0].IsZero() {
		t.Fatalf("the transaction is not the wallet's, unsigned: %+v", tx.Signatures)
	}

	// Not the owner (a visitor, or the sample wallet): the numbers, no transaction.
	s, err = svc.Prepare(ctx, req, false)
	if err != nil || s.State != StateSample || !s.Sample || s.Transaction != "" || s.Sells == nil {
		t.Fatalf("sample: %v %+v", err, s)
	}
	svc.Demo = func() []string { return []string{who.String()} }
	s, err = svc.Prepare(ctx, Request{Wallet: "sample", Mint: mint, Condition: broken}, true)
	if err != nil || s.State != StateSample || s.Transaction != "" || strings.Contains(s.Wallet, who.String()) {
		t.Fatalf("the sample wallet: %v %+v", err, s)
	}
	// No wallet at all.
	if s, _ = svc.Prepare(ctx, Request{Mint: mint, Condition: broken}, false); s.State != StateSignIn || s.Sells != nil {
		t.Fatalf("sign in: %+v", s)
	}
	// A condition within its limit.
	if s, _ = svc.Prepare(ctx, Request{Wallet: who.String(), Mint: mint, Condition: holds}, true); s.State != StateNotBroken {
		t.Fatalf("not broken: %+v", s)
	}
	// Another coin's condition.
	if _, err = svc.Prepare(ctx, Request{Wallet: who.String(), Mint: jupitertest.USDC.String(), Condition: broken}, true); !errors.Is(err, ErrNoCondition) {
		t.Fatalf("another coin: %v", err)
	}
	// The wallet does not hold it.
	chain.accts = nil
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateNotHeld {
		t.Fatalf("not held: %+v", s)
	}
	chain.accts = []wallet.TokenAccount{{Account: src, Mint: jupitertest.JUP, Program: wallet.TokenProgram, Raw: 50_000_000_000, Decimals: 6}}
	// Solana down.
	chain.fail = true
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateSolana {
		t.Fatalf("solana: %+v", s)
	}
	chain.fail = false
	// The test run fails: refused, no transaction.
	chain.simErr = `{"InstructionError":[3,{"Custom":6001}]}`
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateRefused || s.Transaction != "" || s.Refusal == nil {
		t.Fatalf("simulation: %+v", s)
	}
	chain.simErr = ""
	// Jupiter finds no pools.
	jup.Route = map[string]string{}
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateNoRoute {
		t.Fatalf("no route: %+v", s)
	}
	// Jupiter not answering.
	svc.Jupiter = &jupiter.Client{BaseURL: "http://127.0.0.1:1"}
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateJupiter {
		t.Fatalf("jupiter: %+v", s)
	}
	// No connection to Solana.
	svc.Chain = nil
	if s, _ = svc.Prepare(ctx, req, true); s.State != StateSampleOnly {
		t.Fatalf("sample only: %+v", s)
	}
}

// The handler: the transaction only for the wallet signed in.
func TestHandlerOwnerOnly(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	mint := jupitertest.JUP.String()
	var nid, cid int64
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_note (mint, symbol, status) values ($1, 'JUP', 'ready') returning id`, mint).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into mandate.analyst_condition (note_id, n, measure, op, limit_value, unit, sentence)
		values ($1, 1, 'holders', 'lte', 1, 'count', 'x') returning id`, nid).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into mandate.analyst_reading (condition_id, value, state, read_at) values ($1, 2, 'broken', now())`, cid); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Pool: pool, Notes: notes.DB{Pool: pool}} // no Solana: every wallet gets sample_only
	who := jupitertest.Vault().String()
	h := svc.Handler(func(r *http.Request) string { return r.Header.Get("X-Test-Wallet") }, nil, nil)
	post := func(body string, signed string) (int, Sale) {
		r := httptest.NewRequest("POST", "/api/sales", bytes.NewBufferString(body))
		r.Header.Set("X-Test-Wallet", signed)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var s Sale
		_ = json.Unmarshal(w.Body.Bytes(), &s)
		return w.Code, s
	}
	body := `{"wallet":"` + who + `","mint":"` + mint + `","condition":` + itoa(cid) + `}`
	if code, s := post(body, ""); code != 200 || !s.Sample || s.State != StateSampleOnly {
		t.Fatalf("visitor: %d %+v", code, s)
	}
	if code, s := post(body, who); code != 200 || s.Sample {
		t.Fatalf("owner: %d %+v", code, s)
	}
	if code, _ := post(`{"wallet":"nope","mint":"`+mint+`","condition":1}`, ""); code != 400 {
		t.Fatalf("a bad wallet: %d", code)
	}
	if code, _ := post(`{"wallet":"`+who+`","mint":"`+mint+`","condition":999999}`, ""); code != 404 {
		t.Fatalf("an unknown condition: %d", code)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
