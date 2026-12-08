package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/auth"

	"github.com/mide-clp/mandate/internal/chainread"
	"github.com/mide-clp/mandate/internal/check"
	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/testkit"
)

// Synthetic addresses only: none of these is a real Squads or wallet.
// They are built here so the address scan sees no address in this file.
var (
	watchMultisig = "SquadsWATCH" + strings.Repeat("x", 32)
	watchVault    = "VauLtWATCH" + strings.Repeat("x", 33)
	walletC       = "WaLLetC" + strings.Repeat("C", 36)
	mintORBT      = "MintORBT" + strings.Repeat("x", 35)
	mintUSDC      = "MintUSDC" + strings.Repeat("x", 35)
)

// fakeSquads answers Treasury for one made-up Squads; nothing touches a
// real chain.
type fakeSquads struct {
	chainread.Reader
	members []chainread.Member
}

func (f *fakeSquads) Treasury(_ context.Context, multisig string, vi uint8) (*chainread.Treasury, error) {
	if multisig != watchMultisig {
		return &chainread.Treasury{Multisig: multisig, Status: "not_found"}, nil
	}
	return &chainread.Treasury{Multisig: multisig, Vault: watchVault, VaultIndex: vi, Threshold: 2, Status: "ok", Members: f.members}, nil
}

func ptrF(v float64) *float64 { return &v }

func figure(v float64, unit string) *checkup.Figure {
	return &checkup.Figure{Value: ptrF(v), Unit: unit, Display: unit}
}

func TestWatchFlow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	chain := &fakeSquads{Reader: &testkit.Chain{}, members: []chainread.Member{
		{Address: walletA, Permissions: []string{"initiate", "vote", "execute"}},
		{Address: walletC, Permissions: []string{"vote"}},
	}}
	guard := auth.New(operatorToken, auth.PGStore{Pool: f.pool}, origin).WithCookieName("mandate_session")
	srv := &Server{Store: f.s, Guard: guard, Chain: chain, Mode: func(context.Context) Mode { return Mode{Mode: "live"} }, CheckMinutes: 60,
		MaxTeamsPerWallet: 3}
	h := srv.Handler()
	do := func(method, path, body string, c *http.Cookie) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if c != nil {
			req.AddCookie(c)
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// a finished check-up of the Squads: 52.0% in one token, 11.4 months
	ms, vi := watchMultisig, 0
	rep := checkup.Report{Version: 1, Address: watchMultisig, Kind: checkup.KindSquads, Multisig: &ms, Vault: watchVault, VaultIndex: &vi,
		AsOfWords: "5 Dec 2026, 09:00 UTC",
		Money: checkup.Money{Total: figure(1000, "usd"), Stables: figure(310, "usd"), Limit: figure(0.4, "share"),
			Largest: &checkup.Largest{Symbol: "ORBT", Share: figure(0.52, "share"), Above: true},
			Holdings: []checkup.Holding{
				{Mint: mintORBT, Symbol: "ORBT", Value: figure(520, "usd"), DaysToSell: figure(2.4, "days")},
				{Mint: mintUSDC, Symbol: "USDC", Stable: true, Value: figure(310, "usd")},
			}},
		Runway: checkup.Runway{Known: true, Months: figure(11.4, "months"), Minimum: figure(9, "months"), MonthlySpend: figure(27, "usd")},
	}
	cu, err := f.s.CreateCheckup(ctx, watchMultisig, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.FinishCheckup(ctx, cu.ID, rep); err != nil {
		t.Fatal(err)
	}

	// signed out: the kind and the short address, nothing about members
	code, out := do("GET", "/api/watch/"+watchMultisig+"?checkup="+cu.ID, "", nil)
	if code != 200 || out["kind"] != "squads" || out["signed_in"] != false || out["member"] != nil {
		t.Fatalf("signed out: %d %v", code, out)
	}

	b := f.session(walletB)
	// a wallet that is not a member
	code, out = do("GET", "/api/watch/"+watchMultisig+"?checkup="+cu.ID, "", b)
	if code != 200 || out["member"] != false || len(out["rules"].([]any)) != 0 {
		t.Fatalf("not a member: %d %v", code, out)
	}
	code, out = do("POST", "/api/watch", `{"address":"`+watchMultisig+`","checkup":"`+cu.ID+`","rules":[{"id":"largest","limit":40}]}`, b)
	if code != 403 || out["error"] != "not_member" {
		t.Fatalf("not a member saving: %d %v", code, out)
	}

	// a member: the suggested rules with where each stands
	a := f.session(walletA)
	code, out = do("GET", "/api/watch/"+watchMultisig+"?checkup="+cu.ID, "", a)
	if code != 200 || out["member"] != true || out["members"] != float64(2) {
		t.Fatalf("member: %d %v", code, out)
	}
	states := map[string]string{}
	for _, x := range out["rules"].([]any) {
		r := x.(map[string]any)
		states[r["id"].(string)] = r["state"].(string)
	}
	want := map[string]string{"largest": "out", "runway": "holds", "stables": "holds", "exit": "holds", "authority": "not_checked"}
	for k, v := range want {
		if states[k] != v {
			t.Fatalf("rule %s: %q, want %q (%v)", k, states[k], v, states)
		}
	}

	// a limit outside what the core allows is refused
	code, out = do("POST", "/api/watch", `{"address":"`+watchMultisig+`","checkup":"`+cu.ID+`","rules":[{"id":"largest","limit":140}]}`, a)
	if code != 400 || out["error"] != "bad_limit" {
		t.Fatalf("bad limit: %d %v", code, out)
	}

	// keep three rules, the largest share at 50%: still outside at 52.0%
	code, out = do("POST", "/api/watch", `{"address":"`+watchMultisig+`","checkup":"`+cu.ID+`","rules":[{"id":"largest","limit":50},{"id":"runway","limit":9},{"id":"authority","limit":0}]}`, a)
	if code != 201 || out["rules"] != float64(3) || len(out["outside"].([]any)) != 1 {
		t.Fatalf("save: %d %v", code, out)
	}
	team := out["team"].(map[string]any)
	_ = team["id"].(float64)
	if _, ok := out["agent"]; ok {
		t.Fatal("Mandate holds no key, so no agent is sent")
	}
	pol, err := f.s.ActivePolicy(ctx, int64(team["id"].(float64)))
	if err != nil || len(pol.Lines) != 3 || !slices.Contains(pol.StableMints, check.DefaultStables[0]) || !slices.Contains(pol.StableMints, check.DefaultStables[1]) {
		t.Fatalf("policy: %v %+v", err, pol)
	}
	for _, l := range pol.Lines {
		if l.LineID == "largest" && (l.Threshold != 0.5 || l.Sentence != "No single token is more than 50% of the treasury.") {
			t.Fatalf("largest line: %+v", l)
		}
	}

	// again: already watched
	code, out = do("POST", "/api/watch", `{"address":"`+watchMultisig+`","checkup":"`+cu.ID+`","rules":[{"id":"largest","limit":40}]}`, a)
	if code != 409 || out["error"] != "watched" {
		t.Fatalf("twice: %d %v", code, out)
	}

	// a plain wallet's check-up says wallet, so the page sends it to Holdings
	wrep := checkup.Report{Version: 1, Address: walletB, Kind: checkup.KindWallet, Vault: walletB}
	wc, _ := f.s.CreateCheckup(ctx, walletB, nil, "", "")
	_ = f.s.FinishCheckup(ctx, wc.ID, wrep)
	if code, out := do("GET", "/api/watch/"+walletB+"?checkup="+wc.ID, "", nil); code != 200 || out["kind"] != "wallet" {
		t.Fatalf("wallet: %d %v", code, out)
	}
}
