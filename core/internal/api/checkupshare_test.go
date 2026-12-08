package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/auth"
	"github.com/mide-clp/mandate/internal/checkup"
)

// A member of the kept team a check-up is of can share it and stop sharing
// it, though another browser ran it; a signed-in wallet that is not a member,
// and a visitor signed out, cannot.
func TestCheckupShareForAMember(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	cu, err := f.s.CreateCheckup(ctx, f.teamA.Multisig, nil, "", "someone-elses-browser")
	if err != nil {
		t.Fatal(err)
	}
	_ = f.s.CheckupKind(ctx, cu.ID, checkup.KindSquads)
	ms := f.teamA.Multisig
	if err := f.s.FinishCheckup(ctx, cu.ID, checkup.Report{Version: 1, Address: f.teamA.Multisig, Kind: checkup.KindSquads, Multisig: &ms}); err != nil {
		t.Fatal(err)
	}
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: f.s, Guard: guard, Mode: func(context.Context) Mode { return Mode{Mode: "live"} }, Checkups: &checkup.Service{Store: f.s}}
	h := srv.Handler()
	call := func(method string, c *http.Cookie) (int, string) {
		req := httptest.NewRequest(method, "/api/checkups/"+cu.ID+map[bool]string{true: "/share", false: ""}[method != "GET"], strings.NewReader(""))
		if c != nil {
			req.AddCookie(c)
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	a, b := f.session(walletA), f.session(walletB)
	if code, body := call("GET", a); code != 200 || !strings.Contains(body, `"can_share":true`) || !strings.Contains(body, `"mine":false`) {
		t.Fatalf("member reads: %d %s", code, body)
	}
	if code, body := call("GET", b); code != 200 || !strings.Contains(body, `"can_share":false`) {
		t.Fatalf("not a member reads: %d %s", code, body)
	}
	if code, _ := call("POST", b); code != http.StatusForbidden {
		t.Fatalf("not a member shares: %d", code)
	}
	if code, _ := call("POST", nil); code != http.StatusForbidden {
		t.Fatalf("signed out shares: %d", code)
	}
	if code, body := call("POST", a); code != http.StatusCreated || !strings.Contains(body, `"/r/`) {
		t.Fatalf("member shares: %d %s", code, body)
	}
	if code, _ := call("DELETE", a); code != 200 {
		t.Fatalf("member stops sharing: %d", code)
	}
}
