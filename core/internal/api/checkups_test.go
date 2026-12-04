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
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/story"
	"github.com/mide-clp/mandate/internal/vault"
)

// deadRPC is a Solana that never answers.
type deadRPC struct{}

func (deadRPC) Call(context.Context, string, any, any) error { return errors.New("connection refused") }

type checkupFixture struct {
	t   *testing.T
	s   *store.Store
	srv *Server
	h   http.Handler
	sm  *checkup.Sample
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
	st, err := story.Load("../../../fixtures/sample/story.json")
	if err != nil {
		t.Fatal(err)
	}
	sm, err := checkup.LoadSample(st, "../../..", s)
	if err != nil {
		t.Fatal(err)
	}
	svc := &checkup.Service{Store: s, Sample: sm, Queue: fairuse.NewQueue(2), CG: cg.New(func() string { return "" }, "", s),
		RPC: func() vault.Caller { return deadRPC{} }}
	srv := &Server{Store: s, Guard: auth.New(operatorToken, auth.PGStore{Pool: pool}, origin).WithCookieName("mandate_session"),
		Mode: func(context.Context) Mode { return Mode{Mode: "replay"} }, Checkups: svc,
		CheckupFair: CheckupFair{PerDay: 2, Reuse: 0}, RequesterKey: func() []byte { return []byte("test requester key, not a secret") }}
	return &checkupFixture{t: t, s: s, srv: srv, h: srv.Handler(), sm: sm}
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

	// No sign-in, no Origin: a check-up of the sample Squads starts.
	rec, out := f.do("POST", "/api/checkups", `{"address": "`+f.sm.Multisig+`"}`, nil)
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
	if v["status"] != "ready" || rep == nil || rep["sample"] != true || rep["kind"] != "squads" || v["mine"] != false {
		t.Fatalf("view %v", v)
	}
	reads, _ := v["reads"].([]any)
	if len(reads) != 5 || reads[4].(map[string]any)["state"] != "done" {
		t.Fatalf("reads %v", reads)
	}
	// A figure opens its fact.
	money := rep["money"].(map[string]any)
	total := money["total"].(map[string]any)
	fid := int(total["fact_ids"].([]any)[0].(float64))
	if rec, fact := f.do("GET", "/api/checkups/"+id+"/facts/"+itoa(fid), "", nil); rec.Code != 200 || fact["name"] != "total_usd" {
		t.Fatalf("fact %d %v", rec.Code, fact)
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
	if rec.Code != 200 || out["id"] != "" || out["shared"] != true || strings.Contains(body, id) || strings.Contains(body, f.sm.Multisig) || strings.Contains(body, f.sm.Vault) {
		t.Fatalf("shared %d %s", rec.Code, body)
	}
	if rec.Header().Get("X-Robots-Tag") == "" {
		t.Fatal("no X-Robots-Tag on a shared report")
	}
	if rec, fact := f.do("GET", "/api/shares/"+token+"/facts/"+itoa(fid), "", nil); rec.Code != 200 || fact["name"] != "total_usd" {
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

	// Nothing to read again on a finished sample.
	if rec, _ := f.do("POST", "/api/checkups/"+id+"/retry?part=money", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("retry %d", rec.Code)
	}
	// Not an address.
	if rec, out := f.do("POST", "/api/checkups", `{"address": "hello"}`, nil); rec.Code != 400 || out["sentence"] != checkup.ErrAddress.Error() {
		t.Fatalf("bad address %d %v", rec.Code, out)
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
		if v["status"] != "could_not_finish" || v["error"] != "failed" || !strings.Contains(v["sentence"].(string), "Solana did not answer") {
			t.Fatalf("failed %v", v)
		}
	}
	failedID := out["id"].(string)
	if rec, _ := f.do("POST", "/api/checkups/"+failedID+"/retry", "", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("retry failed %d", rec.Code)
	}
	f.wait(failedID)

	// A copy with no Solana connection: the sample only, said before and
	// after a paste; nothing started or counted, and never Solana's fault.
	f.srv.Checkups.Connected = func() bool { return false }
	if rec, out := f.do("POST", "/api/checkups", `{"address": "`+other+`"}`, nil); rec.Code != http.StatusServiceUnavailable || out["error"] != "sample_only" ||
		out["sentence"] != checkup.HeadlineSampleOnly+" "+checkup.SentenceSampleOnly {
		t.Fatalf("sample only %d %v", rec.Code, out)
	}
	if rec, _ := f.do("POST", "/api/checkups/"+failedID+"/retry", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("sample only retry %d", rec.Code)
	}
	if rec, _ := f.do("POST", "/api/checkups", `{"address": "`+f.sm.Multisig+`"}`, nil); rec.Code != http.StatusAccepted && rec.Code != http.StatusCreated {
		t.Fatalf("the sample still opens %d", rec.Code)
	}
	if _, m := f.do("GET", "/api/mode", "", nil); m["checkup"].(map[string]any)["reads_addresses"] != false {
		t.Fatalf("mode %v", m["checkup"])
	}
	f.srv.Checkups.Connected = nil

	// Ten a day (two here), counted per visitor; then the limit.
	req := httptest.NewRequest("POST", "/api/checkups", nil)
	who := f.srv.requester(req)
	for i := range 2 {
		if _, err := f.s.CreateCheckup(context.Background(), synthAddress("counted "+itoa(i)), nil, who, ""); err != nil {
			t.Fatal(err)
		}
	}
	rec, out = f.do("POST", "/api/checkups", `{"address": "`+other+`"}`, nil)
	if rec.Code != http.StatusTooManyRequests || out["error"] != "limit" || !strings.Contains(out["sentence"].(string), "after 00:00 UTC") || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("limit %d %v", rec.Code, out)
	}
	// The sample is never counted.
	if rec, _ := f.do("POST", "/api/checkups", `{"address": "`+f.sm.Vault+`"}`, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("sample after the limit %d", rec.Code)
	}

	// /api/mode names the sample Squads for the front door.
	_, mode := f.do("GET", "/api/mode", "", nil)
	if c, _ := mode["checkup"].(map[string]any); c == nil || c["sample_squads"] != f.sm.Multisig || c["per_day"].(float64) != 2 {
		t.Fatalf("mode %v", mode["checkup"])
	}
}
