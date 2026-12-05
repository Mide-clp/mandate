package trading_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/db"
	"github.com/mide-clp/mandate/research/core/internal/trading"
	"github.com/mide-clp/mandate/research/core/internal/trading/policy"
	"github.com/mide-clp/mandate/research/core/internal/trading/promoter"
	authz "github.com/mide-clp/mandate/research/platform/go/auth"
	"github.com/mide-clp/mandate/research/platform/go/clients"
	"github.com/mide-clp/mandate/research/platform/go/confirm"
)

// testLockKey serialises these tests against other packages' tests that
// share MANDATE_RESEARCH_TEST_DSN, since the halt settings and the active policy
// are global rows.
const testLockKey int64 = 0x7472616465 // "trade"

// testPool connects to MANDATE_RESEARCH_TEST_DSN, refuses the live database, migrates
// and holds the test lock until cleanup. Skipped without a DSN.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Config().ConnConfig.Database == "research" {
		pool.Close()
		t.Fatal("refusing to run against the database named research")
	}
	if _, err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		t.Fatal(err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_lock($1)`, testLockKey); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `select pg_advisory_unlock($1)`, testLockKey)
		conn.Release()
		pool.Close()
	})
	setFlag(t, pool, "trading_halt", false)
	setFlag(t, pool, "kill_switch", false)
	return pool
}

func setFlag(t *testing.T, pool *pgxpool.Pool, key string, on bool) {
	t.Helper()
	v := "false"
	if on {
		v = "true"
	}
	if _, err := pool.Exec(context.Background(), `insert into settings (key, value) values ($1, $2::jsonb)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, key, v); err != nil {
		t.Fatal(err)
	}
}

func uniq() string { return strings.ReplaceAll(time.Now().UTC().Format("150405.000000000"), ".", "") }

// fakeMint is 44 characters, shaped like a Solana mint; it is not a real one.
func fakeMint() string {
	m := "TeSTmint" + uniq()
	for len(m) < 44 {
		m += "x"
	}
	return m[:44]
}

// scoredReport inserts a tradeable subject with a scored report and returns
// the subject and report ids.
func scoredReport(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	ctx := context.Background()
	var subj, job, report string
	if err := pool.QueryRow(ctx, `insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', $1, $2, 'researched') returning id::text`,
		fakeMint(), "Test Token "+uniq()).Scan(&subj); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into jobs (kind, subject, subject_id) values ('research', '{}', $1) returning id::text`, subj).Scan(&job); err != nil {
		t.Fatal(err)
	}
	var run string
	if err := pool.QueryRow(ctx, `insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), $1, 'done', 'm', 'p', $2) returning id::text`,
		job, subj).Scan(&run); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into reports (subject_id, run_id, score_total, confidence, scored_at) values ($1, $2, 80, 0.8, now()) returning id::text`,
		subj, run).Scan(&report); err != nil {
		t.Fatal(err)
	}
	return subj, report
}

func TestPGPolicySeedAndInsert(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	pv, err := trading.ActivePolicy(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if !pv.Active || pv.Mode != "paper" {
		t.Fatalf("active policy %+v", pv)
	}
	// From the defaults, so repeated runs on one database stay valid.
	p := policy.DefaultParams()
	p.MaxPositionSOL = p.MaxPositionSOL / 2
	next, err := trading.InsertPolicyVersion(ctx, pool, policy.Latest, p, "test", "halve the position cap")
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == pv.ID || next.Mode != "paper" || !next.Active {
		t.Fatalf("new version %+v", next)
	}
	again, _ := trading.ActivePolicy(ctx, pool)
	if again.ID != next.ID || again.Params.MaxPositionSOL != p.MaxPositionSOL {
		t.Fatalf("the new version is not the active one: %+v", again)
	}
	var actives int
	_ = pool.QueryRow(ctx, `select count(*) from policy_versions where active`).Scan(&actives)
	if actives != 1 {
		t.Fatalf("%d active versions", actives)
	}
	bad := p
	bad.MaxExposureSOL = bad.MaxPositionSOL / 2
	if _, err := trading.InsertPolicyVersion(ctx, pool, policy.Latest, bad, "test", ""); err == nil {
		t.Fatal("exposure under the position cap must be refused")
	}
}

func TestPGHaltReadsKillSwitch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	check := func(want bool, reason string) {
		t.Helper()
		on, err := trading.Halted(ctx, pool)
		if err != nil {
			t.Fatal(err)
		}
		h, _ := trading.ReadHalt(ctx, pool)
		if on != want || h.Reason() != reason {
			t.Fatalf("halted %v (%q), want %v (%q)", on, h.Reason(), want, reason)
		}
	}
	check(false, "")
	setFlag(t, pool, "kill_switch", true)
	check(true, "the kill switch is on")
	setFlag(t, pool, "kill_switch", false)
	if err := trading.SetHalt(ctx, pool, true, "You", "test"); err != nil {
		t.Fatal(err)
	}
	check(true, "trading halt is on")
	var verb, actor string
	if err := pool.QueryRow(ctx, `select coalesce(verb, ''), actor from events where topic = 'trading.halt' order by seq desc limit 1`).Scan(&verb, &actor); err != nil {
		t.Fatal(err)
	}
	if verb != "stopped" || actor != "You" {
		t.Fatalf("halt event verb %q actor %q", verb, actor)
	}
	if err := trading.SetHalt(ctx, pool, false, "You", "test"); err != nil {
		t.Fatal(err)
	}
	check(false, "")
}

func TestPGVetoCancelsQueuedBuy(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	subj, report := scoredReport(t, pool)
	pv, _ := trading.ActivePolicy(ctx, pool)
	if _, err := pool.Exec(ctx, `update subjects set status = 'promoted' where id = $1`, subj); err != nil {
		t.Fatal(err)
	}
	var auth, order string
	if err := pool.QueryRow(ctx, `insert into authorizations (policy_version_id, policy_code, report_id, subject_id, decision, manual, mode, size_sol)
		values ($1, 'v1', $2, $3, 'promote', true, 'paper', 0.05) returning id::text`, pv.ID, report, subj).Scan(&auth); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into orders (authorization_id, side, venue, mode, mint, amount_in, amount_in_sol)
		values ($1, 'buy', 'paper', 'paper', 'm', 50000000, 0.05) returning id::text`, auth).Scan(&order); err != nil {
		t.Fatal(err)
	}
	res, err := trading.Veto(ctx, pool, auth, "test", "changed my mind")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res["cancelled_orders"].(int64); n != 1 || res["exit_order_id"] != nil {
		t.Fatalf("veto result %v", res)
	}
	var status, decision, subjStatus, verb string
	_ = pool.QueryRow(ctx, `select status from orders where id = $1`, order).Scan(&status)
	_ = pool.QueryRow(ctx, `select decision from authorizations where id = $1`, auth).Scan(&decision)
	_ = pool.QueryRow(ctx, `select status from subjects where id = $1`, subj).Scan(&subjStatus)
	_ = pool.QueryRow(ctx, `select coalesce(verb, '') from events where topic = 'trading.vetoed' and entity_id = $1`, auth).Scan(&verb)
	if status != "cancelled" || decision != "veto" || subjStatus != "dropped" || verb != "vetoed" {
		t.Fatalf("order %s, decision %s, subject %s, verb %q", status, decision, subjStatus, verb)
	}
}

// TestPGPromoterPausesOnHalt: under the trading halt and under the kill
// switch a pass returns before Jupiter is asked anything; with neither on,
// the same pass reaches Jupiter (an httptest server answering 400, so no
// decision is written and nothing leaves the machine).
func TestPGPromoterPausesOnHalt(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	_, report := scoredReport(t, pool)
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "test server", http.StatusBadRequest)
	}))
	defer srv.Close()
	jup := clients.NewTestJupiter(srv.URL, "")
	for _, key := range []string{"trading_halt", "kill_switch"} {
		setFlag(t, pool, key, true)
		n, err := promoter.Once(ctx, pool, jup, map[string]time.Time{})
		if err != nil || n != 0 || hits.Load() != 0 {
			t.Fatalf("%s on: n %d, err %v, jupiter hits %d", key, n, err, hits.Load())
		}
		setFlag(t, pool, key, false)
	}
	retry := map[string]time.Time{}
	if _, err := promoter.Once(ctx, pool, jup, retry); err != nil {
		t.Fatal(err)
	}
	if hits.Load() == 0 {
		t.Fatal("with no halt the pass must reach Jupiter")
	}
	if _, waiting := retry[report]; !waiting {
		t.Fatal("a Jupiter failure must leave the report for a retry")
	}
	var rows int
	_ = pool.QueryRow(ctx, `select count(*) from authorizations where report_id = $1`, report).Scan(&rows)
	if rows != 0 {
		t.Fatalf("%d authorizations written on a network failure", rows)
	}
}

func TestPGSetModeLiveRefusedBeforeGate(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	pv, _ := trading.ActivePolicy(ctx, pool)
	if _, report, err := trading.SetMode(ctx, pool, "live", "test", ""); err == nil || report == nil || report.Passed {
		t.Fatalf("live must be refused before the paper gate: err %v report %+v", err, report)
	}
	again, _ := trading.ActivePolicy(ctx, pool)
	if again.ID != pv.ID || again.Mode != "paper" || again.LiveSince != nil {
		t.Fatalf("mode changed: %+v", again)
	}
}

// do sends one request through the trading routes with the bearer token.
func do(t *testing.T, h http.Handler, method, path, confirmToken, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	if confirmToken != "" {
		req.Header.Set(confirm.Header, confirmToken)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestPGConfirmFlows(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := confirm.New(time.Minute)
	mux := http.NewServeMux()
	trading.RegisterRoutes(mux, pool, authz.Bearer("test-token"), store)

	// Halt: refused without a token, accepted with one, the token single use.
	code, out := do(t, mux, "PUT", "/api/trading/halt", "", `{"value": true}`)
	if code != http.StatusPreconditionRequired || !strings.Contains(out["error"].(string), "/api/confirm/halt") {
		t.Fatalf("halt without token: %d %v", code, out)
	}
	body, err := trading.ConfirmHalt(ctx, pool, store)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := body["confirm_token"].(string)
	if tok == "" || body["title"] != "Halt trading now?" {
		t.Fatalf("halt confirm %v", body)
	}
	if code, out = do(t, mux, "PUT", "/api/trading/halt", tok, `{"value": true}`); code != http.StatusOK {
		t.Fatalf("halt with token: %d %v", code, out)
	}
	if code, _ = do(t, mux, "PUT", "/api/trading/halt", tok, `{"value": true}`); code != http.StatusPreconditionRequired {
		t.Fatalf("a spent token must be refused, got %d", code)
	}
	if code, _ = do(t, mux, "PUT", "/api/trading/halt", "", `{"value": false}`); code != http.StatusOK {
		t.Fatalf("lifting the halt needs no token, got %d", code)
	}

	// Budget: raising a cap needs a token bound to the exact caps.
	pv, _ := trading.ActivePolicy(ctx, pool)
	raised := pv.Params.MaxPositionSOL + 0.01
	exposure := pv.Params.MaxExposureSOL
	if exposure < raised {
		exposure = raised
	}
	params := map[string]any{"max_position_sol": raised, "max_exposure_sol": exposure}
	pb, _ := json.Marshal(map[string]any{"params": params, "note": "raise"})
	code, out = do(t, mux, "POST", "/api/trading/policy/versions", "", string(pb))
	if code != http.StatusPreconditionRequired || !strings.Contains(out["confirm"].(string), "/api/confirm/budget?") {
		t.Fatalf("raise without token: %d %v", code, out)
	}
	wrong, err := trading.ConfirmBudget(ctx, pool, store, url.Values{"max_position_sol": {"999"}, "max_exposure_sol": {"999"}})
	if err != nil {
		t.Fatal(err)
	}
	if code, out = do(t, mux, "POST", "/api/trading/policy/versions", wrong["confirm_token"].(string), string(pb)); code != http.StatusPreconditionRequired ||
		!strings.Contains(out["error"].(string), "other values") {
		t.Fatalf("a token for other caps must be refused: %d %v", code, out)
	}
	cq, _ := url.ParseQuery(strings.TrimPrefix(out["confirm"].(string), "/api/confirm/budget?"))
	right, err := trading.ConfirmBudget(ctx, pool, store, cq)
	if err != nil {
		t.Fatal(err)
	}
	if rs, _ := right["raised"].([]string); len(rs) == 0 {
		t.Fatalf("budget confirm names no raised cap: %v", right)
	}
	if code, out = do(t, mux, "POST", "/api/trading/policy/versions", right["confirm_token"].(string), string(pb)); code != http.StatusCreated {
		t.Fatalf("raise with token: %d %v", code, out)
	}
	lower, _ := json.Marshal(map[string]any{"params": map[string]any{"max_position_sol": raised / 2}, "note": "lower"})
	if code, out = do(t, mux, "POST", "/api/trading/policy/versions", "", string(lower)); code != http.StatusCreated {
		t.Fatalf("lowering a cap needs no token: %d %v", code, out)
	}

	// Live: refused without a token; the confirm issues none before the gate
	// passes; a token bound to the version still cannot pass the gate.
	if code, _ = do(t, mux, "PUT", "/api/trading/policy/mode", "", `{"mode": "live"}`); code != http.StatusPreconditionRequired {
		t.Fatalf("live without token: %d", code)
	}
	live, err := trading.ConfirmLive(ctx, pool, store)
	if err != nil {
		t.Fatal(err)
	}
	if live["passed"] != false || live["confirm_token"] != nil {
		t.Fatalf("live confirm before the gate: %v", live)
	}
	pv, _ = trading.ActivePolicy(ctx, pool)
	forced, _ := store.Issue(confirm.Live, pv.ID)
	if code, out = do(t, mux, "PUT", "/api/trading/policy/mode", forced, `{"mode": "live"}`); code != http.StatusConflict {
		t.Fatalf("a confirmed live move must still fail the paper gate: %d %v", code, out)
	}
	if code, _ = do(t, mux, "PUT", "/api/trading/policy/mode", "", `{"mode": "paper"}`); code != http.StatusOK {
		t.Fatalf("paper needs no token, got %d", code)
	}
	after, _ := trading.ActivePolicy(ctx, pool)
	if after.Mode != "paper" {
		t.Fatalf("mode is %s", after.Mode)
	}
}

// goodJupiter answers like Jupiter for a healthy token: deep liquidity, many
// holders, authorities off, a small price impact. Nothing leaves the machine.
func goodJupiter(t *testing.T) *clients.Jupiter {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tokens/v2/search":
			q := r.URL.Query().Get("query")
			w.Write([]byte(`[{"id":"` + q + `","name":"Test Token","symbol":"TT","decimals":6,"holderCount":50000,"liquidity":5000000,"organicScore":90,` +
				`"usdPrice":0.01,"audit":{"mintAuthorityDisabled":true,"freezeAuthorityDisabled":true,"topHoldersPercentage":10,"isSus":false}}]`))
		case "/price/v3":
			w.Write([]byte(`{"` + clients.SOLMint + `":{"usdPrice":200,"blockId":1,"decimals":9}}`))
		case "/swap/v2/order":
			amt := r.URL.Query().Get("amount")
			w.Write([]byte(`{"requestId":"req-test","inAmount":"` + amt + `","outAmount":"1000000","otherAmountThreshold":"990000","slippageBps":100,` +
				`"priceImpactPct":"0.1","routePlan":[{"swapInfo":{"label":"Test"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return clients.NewTestJupiter(srv.URL, "")
}

// promptableReport is a scored report the policy would buy (its direction
// unstated: policy v1's direction gate passes only an empty or long word).
func promptableReport(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	return scoredReport(t, pool)
}

// TestPGPromoterPromptsInsteadOfBuying: no paper buy on an AI score alone.
// A report the policy would promote becomes a prompt with a needs_you
// notification; no order, no promoted subject. Accept buys through the
// operator's own manual authorization; Dismiss and expiry close it unbought.
func TestPGPromoterPromptsInsteadOfBuying(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if _, err := trading.InsertPolicyVersion(ctx, pool, policy.Latest, policy.DefaultParams(), "test", "prompt test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update orders set status = 'cancelled' where status in ('queued', 'claimed', 'submitted')`); err != nil {
		t.Fatal(err)
	}
	jup := goodJupiter(t)
	subj, report := promptableReport(t, pool)
	if _, err := promoter.Once(ctx, pool, jup, map[string]time.Time{}); err != nil {
		t.Fatal(err)
	}
	var auth, decision, status, subjStatus string
	var orders int
	if err := pool.QueryRow(ctx, `select id::text, decision, coalesce(prompt_status, '') from authorizations where report_id = $1 and not manual`, report).
		Scan(&auth, &decision, &status); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `select count(*) from orders where authorization_id = $1`, auth).Scan(&orders)
	_ = pool.QueryRow(ctx, `select status from subjects where id = $1`, subj).Scan(&subjStatus)
	if decision != "prompt" || status != "open" || orders != 0 || subjStatus != "researched" {
		t.Fatalf("decision %s, prompt %s, orders %d, subject %s", decision, status, orders, subjStatus)
	}
	var sev, title string
	if err := pool.QueryRow(ctx, `select severity, title from notifications where dedupe_key = $1 and resolved_at is null`, trading.PromptKey(auth)).
		Scan(&sev, &title); err != nil {
		t.Fatalf("no open prompt notification: %v", err)
	}
	if sev != "needs_you" || !strings.Contains(title, "accept or dismiss") {
		t.Fatalf("notification %s %q", sev, title)
	}

	out, err := trading.AcceptPrompt(ctx, pool, jup, auth, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Decision.Promote() || out.OrderID == "" {
		t.Fatalf("accept must buy through the manual path: %+v", out.Decision)
	}
	var link string
	_ = pool.QueryRow(ctx, `select prompt_status, coalesce(prompt_authorization_id::text, '') from authorizations where id = $1`, auth).Scan(&status, &link)
	if status != "accepted" || link != out.AuthorizationID {
		t.Fatalf("prompt %s linked %s want %s", status, link, out.AuthorizationID)
	}
	if open := notifyOpen(t, pool, trading.PromptKey(auth)); open {
		t.Fatal("the prompt's notification must resolve on accept")
	}
	if _, err := trading.AcceptPrompt(ctx, pool, jup, auth, "test"); !errors.Is(err, trading.ErrPromptClosed) {
		t.Fatalf("a second accept must be refused, got %v", err)
	}
	_, _ = pool.Exec(ctx, `update orders set status = 'cancelled' where id = $1`, out.OrderID)

	// dismiss
	_, report2 := promptableReport(t, pool)
	if _, err := promoter.Once(ctx, pool, jup, map[string]time.Time{}); err != nil {
		t.Fatal(err)
	}
	var auth2 string
	_ = pool.QueryRow(ctx, `select id::text from authorizations where report_id = $1 and not manual`, report2).Scan(&auth2)
	if err := trading.DismissPrompt(ctx, pool, auth2, "test", "not now"); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `select prompt_status from authorizations where id = $1`, auth2).Scan(&status)
	if status != "dismissed" || notifyOpen(t, pool, trading.PromptKey(auth2)) {
		t.Fatalf("dismissed prompt %s", status)
	}

	// expiry
	_, report3 := promptableReport(t, pool)
	if _, err := promoter.Once(ctx, pool, jup, map[string]time.Time{}); err != nil {
		t.Fatal(err)
	}
	var auth3 string
	_ = pool.QueryRow(ctx, `select id::text from authorizations where report_id = $1 and not manual`, report3).Scan(&auth3)
	if n, err := trading.ExpirePrompts(ctx, pool, time.Now().Add(trading.PromptTTL+time.Hour)); err != nil || n < 1 {
		t.Fatalf("expired %d: %v", n, err)
	}
	_ = pool.QueryRow(ctx, `select prompt_status from authorizations where id = $1`, auth3).Scan(&status)
	if status != "expired" || notifyOpen(t, pool, trading.PromptKey(auth3)) {
		t.Fatalf("expired prompt %s", status)
	}
	var buys int
	_ = pool.QueryRow(ctx, `select count(*) from orders o join authorizations a on a.id = o.authorization_id where not a.manual and o.created_at > now() - interval '1 hour'`).Scan(&buys)
	if buys != 0 {
		t.Fatalf("%d buy orders from automatic decisions", buys)
	}
}

func notifyOpen(t *testing.T, pool *pgxpool.Pool, key string) bool {
	t.Helper()
	var open bool
	if err := pool.QueryRow(context.Background(), `select exists (select 1 from notifications where dedupe_key = $1 and resolved_at is null)`, key).Scan(&open); err != nil {
		t.Fatal(err)
	}
	return open
}
