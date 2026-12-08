package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/mandate/internal/api"
	"github.com/mide-clp/mandate/internal/squads"
	"github.com/mide-clp/mandate/internal/teamread"
	"github.com/mide-clp/mandate/internal/vault"
)

// teamRPC answers a team's reads: one multisig account, no transactions and
// no proposals.
type teamRPC struct{ accts map[string][]byte }

func (f *teamRPC) Call(_ context.Context, method string, params any, out any) error {
	var res any
	switch method {
	case "getAccountInfo":
		a := params.([]any)[0].(string)
		if b, ok := f.accts[a]; ok {
			res = map[string]any{"value": map[string]any{"owner": squads.ProgramID.String(), "data": []string{base64.StdEncoding.EncodeToString(b), "base64"}}}
		} else {
			res = map[string]any{"value": nil}
		}
	case "getSignaturesForAddress", "getProgramAccounts":
		res = []any{}
	case "getMultipleAccounts":
		res = map[string]any{"value": []any{nil, nil, nil, nil, nil, nil, nil}}
	default:
		return errors.New("unexpected " + method)
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

// One Squads, read by anyone: its members with what each may do (no
// member is called Mandate's: Mandate holds no key); its vault's activity; an address with no Squads is
// said to be one; a bad address is refused.
func TestSquadsTeamPages(t *testing.T) {
	key := func(name string) wallet.PublicKey {
		return wallet.PublicKey(sha256.Sum256([]byte("squads team test " + name)))
	}
	ms, alice, bob := key("team"), key("alice"), key("bob")
	rpc := &teamRPC{accts: map[string][]byte{
		ms.String(): squads.EncodeMultisig(&squads.Multisig{CreateKey: key("c"), Threshold: 1, TimeLock: 86400,
			Members: []squads.Member{{Key: alice, Permissions: 7}, {Key: bob, Permissions: squads.PermInitiate}}}),
	}}
	srv := &api.Server{Mode: func(context.Context) api.Mode { return api.Mode{Mode: "live"} }}
	rd := &teamread.Reader{RPC: func() vault.Caller { return rpc }}
	useSquadsTeamWith(srv, nil, nil, nil, rd)
	h := srv.Handler()
	get := func(path string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// cold, the members answer at once and the last-signed history follows
	code, m := get("/api/squads/" + ms.String() + "/members")
	if code != http.StatusOK || m["signed_pending"] != true || m["members"].([]any)[0].(map[string]any)["last_signed_words"] != nil {
		t.Fatalf("members, cold: %d %v", code, m)
	}
	code, m = get("/api/squads/" + ms.String() + "/members?signed=wait")
	if code != http.StatusOK || m["signed_pending"] != false {
		t.Fatalf("members: %d %v", code, m)
	}
	if _, warm := get("/api/squads/" + ms.String() + "/members"); warm["signed_pending"] != false ||
		warm["members"].([]any)[0].(map[string]any)["last_signed_words"] != "Not signed in 90 days" {
		t.Fatalf("members, warm: %v", warm)
	}
	if m["sentence"] != "2 members, 1 of whom can approve. 1 must approve a proposal." || m["you_member"] != false {
		t.Fatalf("members: %v", m)
	}
	if m["time_lock_words"] != "Time lock of 1 day: an approved proposal waits 1 day before it can be carried out." {
		t.Fatalf("time lock: %v", m["time_lock_words"])
	}
	rows := m["members"].([]any)
	a0, a1 := rows[0].(map[string]any), rows[1].(map[string]any)
	if a0["permission_words"] != "Proposes, approves and carries out" || a0["last_signed_words"] != "Not signed in 90 days" {
		t.Fatalf("alice: %v", a0)
	}
	if a1["permission_words"] != "Proposes only" {
		t.Fatalf("bob: %v", a1)
	}
	// ?signed=0 (the Overview): the same members, no last-signed history
	if code, q := get("/api/squads/" + ms.String() + "/members?signed=0"); code != http.StatusOK || q["sentence"] != m["sentence"] || q["history_words"] != "" ||
		q["members"].([]any)[0].(map[string]any)["last_signed_words"] != nil || q["members"].([]any)[0].(map[string]any)["last_signed_at"] != nil {
		t.Fatalf("members without history: %d %v", code, q)
	}
	for _, r := range rows {
		for k := range r.(map[string]any) {
			if strings.HasPrefix(k, "agent") {
				t.Fatalf("a member still says %q", k)
			}
		}
	}

	// the Overview asks with ?signed=0: no history is read and no last-signed words are given
	code, quick := get("/api/squads/" + ms.String() + "/members?signed=0")
	if code != http.StatusOK || quick["history_words"] != "" || quick["members"].([]any)[0].(map[string]any)["last_signed_words"] != nil {
		t.Fatalf("members without history: %d %v", code, quick)
	}
	code, vs := get("/api/squads/" + ms.String() + "/vaults")
	if code != http.StatusOK || len(vs["vaults"].([]any)) == 0 {
		t.Fatalf("vaults: %d %v", code, vs)
	}

	code, act := get("/api/squads/" + ms.String() + "/activity")
	if code != http.StatusOK || act["sentence"] != "No transactions in 90 days." || act["complete"] != true || act["next"] != nil {
		t.Fatalf("activity: %d %v", code, act)
	}
	code, ps := get("/api/squads/" + ms.String() + "/proposals/solana")
	if code != http.StatusOK || ps["sentence"] != "This team has no open proposals in Squads." {
		t.Fatalf("proposals: %d %v", code, ps)
	}

	code, no := get("/api/squads/" + key("nobody").String() + "/members")
	if code != http.StatusNotFound || no["error"] != "not_squads" {
		t.Fatalf("not a Squads: %d %v", code, no)
	}
	code, bad := get("/api/squads/not-an-address/members")
	if code != http.StatusBadRequest || bad["error"] != "bad_address" {
		t.Fatalf("bad address: %d %v", code, bad)
	}
}

func TestSquadsTeamWords(t *testing.T) {
	for _, c := range []struct {
		mask uint8
		want string
	}{{7, "Proposes, approves and carries out"}, {2, "Approves only"}, {3, "Proposes and approves"}, {0, "Can do nothing in this Squads"}} {
		if got := permissionWords(c.mask); got != c.want {
			t.Errorf("permissionWords(%d) = %q", c.mask, got)
		}
	}
	if got := membersSentence(3, 2, 2); got != "3 members, 2 of whom can approve. 2 must approve a proposal." {
		t.Errorf("membersSentence = %q", got)
	}
	sym := func(m string) string { return map[string]string{teamread.WSOL: "SOL", "U": "USDC"}[m] }
	if got := movesWords([]teamread.Move{{Mint: teamread.WSOL, Amount: -1}, {Mint: "U", Amount: 142.5}}, false, sym); got != "Swapped 1 SOL for 142.5 USDC" {
		t.Errorf("movesWords = %q", got)
	}
	if got := usdWords(12345.6); got != "$12,346" {
		t.Errorf("usdWords = %q", got)
	}
	if got := usdWords(0.0625); got != "$0.062" {
		t.Errorf("usdWords(0.0625) = %q", got)
	}
	if got := activitySentence(map[string]int{"in": 1, "failed": 1}, &teamread.VaultPage{Complete: true}, true, time.Now()); got != "In 90 days: 1 coming in and 1 that failed." {
		t.Errorf("activitySentence = %q", got)
	}
	if got := proposalWords(3, "A", []string{"B"}, "B"); got != "Proposal 3 · proposed by A · signed by B" {
		t.Errorf("proposalWords = %q", got)
	}
	// a proposal's count reads against the signatures needed, never as a
	// threshold of its own: Orca's waiting proposal under 5 of 9
	for _, c := range []struct {
		have, needed int
		status, want string
		note         any
	}{
		{3, 5, "waiting", "3 of the 5 signatures needed", nil},
		{0, 1, "waiting", "0 of the 1 signature needed", nil},
		{5, 5, "executed", "5 of the 5 signatures needed", nil},
		{3, 5, "executed", "3 signatures, enough when it was approved", "It was approved when fewer signatures were needed; 5 of 9 must approve now."},
	} {
		if got := sigWords(c.have, c.needed, c.status); got != c.want {
			t.Errorf("sigWords(%d, %d, %s) = %q", c.have, c.needed, c.status, got)
		}
		if got := thresholdNote(c.have, c.needed, 9, c.status); got != c.note {
			t.Errorf("thresholdNote(%d, %d, %s) = %v", c.have, c.needed, c.status, got)
		}
	}
}
