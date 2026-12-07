package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/longtail-platform/go/db"
	"github.com/mide-clp/longtail-platform/go/fairuse"
	"github.com/mide-clp/longtail-platform/go/wallet"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/vault"
)

// deadRPC is a Solana that never answers.
// walletRPC answers as Solana would for one plain wallet holding SOL and
// USDC; every other address gets "connection refused". No network.
type walletRPC struct{ wallet string }

func (f walletRPC) Call(_ context.Context, method string, params any, out any) error {
	ps, _ := params.([]any)
	first, _ := ps[0].(string)
	if first != f.wallet {
		return errors.New("connection refused")
	}
	var res any
	switch method {
	case "getAccountInfo":
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": nil}
	case "getBalance":
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": 2_500_000_000}
	case "getSignaturesForAddress":
		res = []any{}
	case "getTokenAccountsByOwner":
		vals := []any{}
		if prog, _ := ps[1].(map[string]any); prog["programId"] == wallet.TokenProgram.String() {
			vals = append(vals, map[string]any{"pubkey": synthAddress("usdc account"), "account": map[string]any{"data": map[string]any{
				"parsed": map[string]any{"info": map[string]any{"mint": check.DefaultStables[0], "owner": first,
					"tokenAmount": map[string]any{"amount": "12000000000", "decimals": 6}}}}}})
		}
		res = map[string]any{"context": map[string]any{"slot": 100}, "value": vals}
	default:
		return errors.New("no answer for " + method)
	}
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

type checkupFixture struct {
	t   *testing.T
	s   *store.Store
	srv *Server
	h   http.Handler
	// wallet is the one address the fake Solana answers for.
	wallet string
}

func checkupSetup(t *testing.T) *checkupFixture {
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
	_, _ = pool.Exec(ctx, `drop schema if exists mandate cascade`)
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	w := synthAddress("wallet")
	svc := &checkup.Service{Store: s, Queue: fairuse.NewQueue(2), CG: cg.New(func() string { return "" }, s),
		RPC: func() vault.Caller { return walletRPC{wallet: w} }}
	srv := &Server{Store: s, Guard: auth.New(operatorToken, auth.PGStore{Pool: pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "live"} }, Checkups: svc,
		CheckupFair: CheckupFair{PerDay: 3, Reuse: 0}, RequesterKey: func() []byte { return []byte("test requester key, not a secret") }}
	return &checkupFixture{t: t, s: s, srv: srv, h: srv.Handler(), wallet: w}
}

func (f *checkupFixture) do(method, path, body string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

// wait polls a check-up until it is no longer working.
func (f *checkupFixture) wait(id string) map[string]any {
	f.t.Helper()
	for range 200 {
		_, out := f.do("GET", "/api/checkups/"+id, "", nil)
		if out["status"] != "working" {
			return out
		}
		time.Sleep(25 * time.Millisecond)
	}
	f.t.Fatal("the check-up did not finish")
	return nil
}

func synthAddress(name string) string {
	return wallet.PublicKey(sha256.Sum256([]byte("mandate api checkup test " + name))).String()
}

func TestCheckupRoutes(t *testing.T) {
	f := checkupSetup(t)

	// No sign-in, no Origin: a check-up of a wallet starts.
	rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`", "monthly_spend": 1000}`, nil)
	if rec.Code != http.StatusAccepted || out["maker_secret"] == "" || len(out["id"].(string)) < 22 {
		t.Fatalf("start: %d %v", rec.Code, out)
	}
	if rec.Header().Get("X-Robots-Tag") == "" {
		t.Fatal("no X-Robots-Tag")
	}
	id, secret := out["id"].(string), out["maker_secret"].(string)
	maker := map[string]string{MakerHeader: secret}
	v := f.wait(id)
	rep, _ := v["report"].(map[string]any)
	if v["status"] != "ready" || rep == nil || rep["kind"] != "wallet" || v["mine"] != false {
		t.Fatalf("view %v", v)
	}
	reads, _ := v["reads"].([]any)
	if len(reads) != 5 || reads[4].(map[string]any)["state"] != "done" {
		t.Fatalf("reads %v", reads)
	}
	// A number opens its fact.
	money := rep["money"].(map[string]any)
	amount := money["holdings"].([]any)[0].(map[string]any)["amount"].(map[string]any)
	fid := int(amount["fact_ids"].([]any)[0].(float64))
	_, want := f.do("GET", "/api/checkups/"+id+"/facts/"+itoa(fid), "", nil)
	if want["name"] == nil || want["name"] == "" {
		t.Fatalf("fact %v", want)
	}

	// Sharing is the maker's alone, and makes a separate token.
	if rec, _ := f.do("POST", "/api/checkups/"+id+"/share", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("share without the maker secret: %d", rec.Code)
	}
	if rec, _ := f.do("POST", "/api/checkups/"+id+"/share", "", map[string]string{MakerHeader: secret, "Origin": "https://elsewhere.example"}); rec.Code != http.StatusForbidden {
		t.Fatalf("share from another page: %d", rec.Code)
	}
	rec, sh := f.do("POST", "/api/checkups/"+id+"/share", "", maker)
	token, _ := sh["token"].(string)
	if rec.Code != http.StatusCreated || token == "" || token == id || sh["path"] != "/r/"+token {
		t.Fatalf("share %d %v", rec.Code, sh)
	}
	// The shared report: read-only, no link back, the addresses short.
	for range 2 {
		rec, out = f.do("GET", "/api/shares/"+token, "", nil)
	}
	body := rec.Body.String()
	if rec.Code != 200 || out["id"] != "" || out["shared"] != true || strings.Contains(body, id) || strings.Contains(body, f.wallet) {
		t.Fatalf("shared %d %s", rec.Code, body)
	}
	if rec.Header().Get("X-Robots-Tag") == "" {
		t.Fatal("no X-Robots-Tag on a shared report")
	}
	if rec, fact := f.do("GET", "/api/shares/"+token+"/facts/"+itoa(fid), "", nil); rec.Code != 200 || fact["name"] != want["name"] {
		t.Fatalf("shared fact %d %v", rec.Code, fact)
	}
	// The maker sees the views.
	_, v = f.do("GET", "/api/checkups/"+id, "", maker)
	if v["mine"] != true || v["share"].(map[string]any)["views"].(float64) != 2 {
		t.Fatalf("maker view %v", v["share"])
	}
	// Stop sharing: the link stops working at once.
	if rec, _ := f.do("DELETE", "/api/checkups/"+id+"/share", "", maker); rec.Code != 200 {
		t.Fatalf("stop sharing %d", rec.Code)
	}
	if rec, out := f.do("GET", "/api/shares/"+token, "", nil); rec.Code != 404 || out["error"] != "no_share" {
		t.Fatalf("stopped share %d %v", rec.Code, out)
	}

	// Nothing to read again on a finished check-up.
	if rec, _ := f.do("POST", "/api/checkups/"+id+"/retry?part=money", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retry %d", rec.Code)
	}
	// Not an address.
	if rec, out := f.do("POST", "/api/checkups", `{"address": "hello"}`, nil); rec.Code != 400 || out["sentence"] != checkup.ErrAddress.Error() {
		t.Fatalf("bad address %d %v", rec.Code, out)
	}
	// a whole address that is Solana's own: its own code and sentence
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+strings.Repeat("1", 32)+`"}`, nil); rec.Code != 400 || out["error"] != "not_checked" || out["sentence"] != checkup.ErrNotChecked.Error() {
		t.Fatalf("the all-ones address: %d %v", rec.Code, out)
	}
	if rec, _ := f.do("GET", "/api/checkups/nope", "", nil); rec.Code != 404 {
		t.Fatalf("no check-up %d", rec.Code)
	}

	// Solana does not answer: could not finish, failed, not counted; it
	// can be read again.
	other := synthAddress("other")
	for range 3 {
		rec, out = f.do("POST", "/api/checkups", `{"address": "`+other+`"}`, nil)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("failed ones are not counted: %d %v", rec.Code, out)
		}
		v = f.wait(out["id"].(string))
		if v["status"] != "could_not_finish" || v["error"] != "failed" || !strings.Contains(v["sentence"].(string), "could not finish") {
			t.Fatalf("failed %v", v)
		}
	}
	failedID := out["id"].(string)
	if rec, _ := f.do("POST", "/api/checkups/"+failedID+"/retry", "", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("retry failed %d", rec.Code)
	}
	f.wait(failedID)

	// A copy with no Solana connection: said before and after a paste;
	// nothing started or counted, and never Solana's fault.
	f.srv.Checkups.Connected = func() bool { return false }
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+other+`"}`, nil); rec.Code != http.StatusServiceUnavailable || out["error"] != "unavailable" ||
		out["sentence"] != "Check-ups are not available right now. Try again later." {
		t.Fatalf("not reading %d %v", rec.Code, out)
	}
	if rec, _ := f.do("POST", "/api/checkups/"+failedID+"/retry", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("not reading retry %d", rec.Code)
	}
	if _, m := f.do("GET", "/api/mode", "", nil); m["checkup"].(map[string]any)["reads_addresses"] != false {
		t.Fatalf("mode %v", m["checkup"])
	}
	f.srv.Checkups.Connected = nil

	// Ten a day (three here), counted per visitor; then the limit.
	req := httptest.NewRequest("POST", "/api/checkups", nil)
	who := f.srv.requester(req)
	for i := range 2 {
		if _, err := f.s.CreateCheckup(context.Background(), synthAddress("counted "+itoa(i)), nil, who, ""); err != nil {
			t.Fatal(err)
		}
	}
	rec, out = f.do("POST", "/api/checkups", `{"address": "`+other+`"}`, nil)
	if rec.Code != http.StatusTooManyRequests || out["error"] != "limit" || !strings.HasPrefix(out["sentence"].(string), "No more check-ups until 00:00 UTC.") || out["daily"] != true || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("limit %d %v", rec.Code, out)
	}

	// a limit never hides a result that exists: the address's newest
	// check-up comes with the refusal, and on its own read
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil); rec.Code != http.StatusTooManyRequests ||
		out["latest"] == nil || out["latest"].(map[string]any)["id"] == "" || out["latest"].(map[string]any)["address"] != f.wallet {
		t.Fatalf("limit with a result: %d %v", rec.Code, out)
	}
	if rec, out := f.do("GET", "/api/checkups/latest?address="+f.wallet, "", nil); rec.Code != 200 || out["id"] == "" || out["at"] == nil || out["status"] != "ready" {
		t.Fatalf("latest: %d %v", rec.Code, out)
	}
	if rec, out := f.do("GET", "/api/checkups/latest?address="+synthAddress("never checked"), "", nil); rec.Code != 404 || out["error"] != "none" {
		t.Fatalf("latest of an address never checked: %d %v", rec.Code, out)
	}
	// a signed-in wallet has its own day's count, any wallet; the operator's
	// admin token has none
	ctx := context.Background()
	admin, member := synthAddress("admin wallet"), synthAddress("member wallet")
	adminToken := strings.Repeat("k", AdminTokenMin)
	f.srv.AdminToken = func() string { return adminToken }
	session := func(id, w string) map[string]string {
		now := time.Now()
		if err := (auth.PGStore{Pool: f.s.Pool}).Create(ctx, auth.HashID(id), w, auth.RoleUser, "test", now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return map[string]string{"Cookie": "mandate_session=" + id}
	}
	asMember, asAdmin := session("checkup-member", member), session("checkup-admin", admin)
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+synthAddress("member's own")+`"}`, asMember); rec.Code != http.StatusAccepted {
		t.Fatalf("a signed-in wallet's own count: %d %v", rec.Code, out)
	}
	for i := range 3 {
		if _, err := f.s.CreateCheckup(ctx, synthAddress("admin "+itoa(i)), nil, f.srv.keyed("checkup requester", "wallet\x00"+admin), ""); err != nil {
			t.Fatal(err)
		}
	}
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+synthAddress("admin's fourth")+`"}`, asAdmin); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("a once-admin wallet past three: %d %v", rec.Code, out)
	}
	asAdmin["Authorization"] = "Bearer " + adminToken
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+synthAddress("admin's fifth")+`"}`, asAdmin); rec.Code != http.StatusAccepted {
		t.Fatalf("the admin token past three: %d %v", rec.Code, out)
	}

	// /api/mode never carries the day's limit: no one is shown how it works.
	_, mode := f.do("GET", "/api/mode", "", nil)
	if c, _ := mode["checkup"].(map[string]any); c == nil || c["per_day"] != nil {
		t.Fatalf("mode %v", mode["checkup"])
	}
}

// A check-up is of a Squads team: a wallet or a coin is pointed to its own
// page and counts nothing; when Solana cannot be read the line says so.
func TestCheckupSquadsOnly(t *testing.T) {
	f := checkupSetup(t)
	var said string
	var kindErr error
	f.srv.CheckupKind = func(context.Context, string) (string, string, error) { return said, "MuLtisig", kindErr }
	var saved []string
	f.srv.CheckedSquads = func(_ context.Context, w, ms string) { saved = append(saved, w+"/"+ms) }
	for kind, want := range map[string]string{"wallet": "wallet", "mint": "coin"} {
		said = kind
		rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil)
		if rec.Code != http.StatusBadRequest || out["error"] != want || out["address"] != f.wallet {
			t.Fatalf("%s: %d %v", kind, rec.Code, out)
		}
	}
	said, kindErr = "", errors.New("rpc down")
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil); rec.Code != http.StatusBadGateway || out["sentence"] != SolanaDownLine {
		t.Fatalf("solana down: %d %v", rec.Code, out)
	}
	said, kindErr = "", checkup.ErrVaultRead
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil); rec.Code != http.StatusBadGateway || out["sentence"] != checkup.ErrVaultRead.Error() {
		t.Fatalf("vault read: %d %v", rec.Code, out)
	}
	said, kindErr = "vault", nil
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil); rec.Code != http.StatusBadRequest || out["error"] != "no_team" || out["sentence"] != NoTeamLine {
		t.Fatalf("vault with no team: %d %v", rec.Code, out)
	}
	said, kindErr = "squads", nil
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.wallet+`"}`, nil); rec.Code != http.StatusAccepted || len(saved) != 0 {
		t.Fatalf("a Squads signed out: %d %v %v", rec.Code, out, saved)
	}
}
