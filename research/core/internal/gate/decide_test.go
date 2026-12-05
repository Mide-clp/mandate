package gate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

func ok() Result        { return Result{Pass: true, Claim: "fine"} }
func bad() Result       { return Result{Pass: false, Claim: "bad"} }
func later() Result     { return retryLater(errString("rpc 503")) }
func missing() Result   { return skipped("no data") }
func noKey() Result     { return unconfigured("no goplus key") }
func goodSoft() Verdict { return Verdict{Soft: map[string]Result{"website_and_social": ok()}} }

type errString string

func (e errString) Error() string { return string(e) }

func TestHardRetryAsksForRetryNotPass(t *testing.T) {
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "mint_authority_revoked": later()}
	v = decide(v, Defaults)
	if v.Passed || !v.Retry || len(v.Waiting) != 1 || !strings.HasPrefix(v.Waiting[0], "mint_authority_revoked") {
		t.Fatalf("want retry on the mint check, got %+v", v)
	}
}

func TestHardSkippedForMissingDataFails(t *testing.T) {
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "pair_age": missing()}
	v = decide(v, Defaults)
	if v.Passed || v.Retry {
		t.Fatalf("a hard check with no data must fail, got %+v", v)
	}
	if len(v.Reasons) == 0 || !strings.Contains(v.Reasons[0], "could not be checked") {
		t.Fatalf("reason should say the check could not run: %v", v.Reasons)
	}
	f := v.failure(Defaults)
	if f["check"] != "pair_age" {
		t.Fatalf("failed_gate row should name pair_age: %v", f)
	}
}

func TestDefiniteFailBeatsRetry(t *testing.T) {
	v := goodSoft()
	v.Hard = map[string]Result{"mint_authority_revoked": later(), "liquidity_usd": bad()}
	v = decide(v, Defaults)
	if v.Passed || v.Retry {
		t.Fatalf("a failed hard check drops the candidate at once, got %+v", v)
	}
}

func TestUnconfiguredHardCheckDoesNotApply(t *testing.T) {
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "goplus_flags": noKey()}
	if v = decide(v, Defaults); !v.Passed {
		t.Fatalf("a check with no key on this install does not apply, got %+v", v)
	}
	// verdicts stored before the flag existed carry only the text
	v.Hard["goplus_flags"] = Result{Skipped: true, Error: "no goplus key"}
	if v = decide(v, Defaults); !v.Passed {
		t.Fatalf("legacy unconfigured text should still not apply, got %+v", v)
	}
}

func TestSkippedSoftCountsAsNotPassed(t *testing.T) {
	v := Verdict{Hard: map[string]Result{"blocklist": ok()},
		Soft: map[string]Result{"website_and_social": ok(), "top10_concentration": missing(), "volume_to_liquidity": later()}}
	v = decide(v, Defaults)
	if v.Passed || v.SoftShare > 0.34 || v.SoftShare < 0.33 {
		t.Fatalf("1 of 3 soft passed, want share 0.33 and a drop, got %+v", v)
	}
}

func TestAllSkippedSoftScoresZero(t *testing.T) {
	v := Verdict{Hard: map[string]Result{"blocklist": ok()},
		Soft: map[string]Result{"website_and_social": missing(), "top10_concentration": later()}}
	v = decide(v, Defaults)
	if v.Passed || v.SoftShare != 0 {
		t.Fatalf("an all skipped soft set scores 0, got %+v", v)
	}
	empty := decide(Verdict{Hard: map[string]Result{"blocklist": ok()}, Soft: map[string]Result{}}, Defaults)
	if empty.Passed || empty.SoftShare != 0 {
		t.Fatalf("an empty soft set scores 0, got %+v", empty)
	}
}

func TestUnconfiguredSoftIsLeftOut(t *testing.T) {
	v := Verdict{Hard: map[string]Result{"blocklist": ok()},
		Soft: map[string]Result{"website_and_social": ok(), "holder_count": unconfigured("no helius key")}}
	if v = decide(v, Defaults); !v.Passed || v.SoftShare != 1 {
		t.Fatalf("a soft check with no key is left out of the share, got %+v", v)
	}
}

func TestRetryDelayAndGiveUp(t *testing.T) {
	want := []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 40 * time.Minute, 80 * time.Minute, 2 * time.Hour, 2 * time.Hour}
	for i, w := range want {
		if got := RetryDelay(i + 1); got != w {
			t.Fatalf("attempt %d: got %v want %v", i+1, got, w)
		}
	}
	v := goodSoft()
	v.Hard = map[string]Result{"lp_locked_or_burned": later()}
	v = decide(v, Defaults).GiveUp(MaxAttempts)
	if v.Passed || v.Retry || len(v.Reasons) != 1 || !strings.Contains(v.Reasons[0], "after 5 tries") {
		t.Fatalf("give up should drop with a plain reason, got %+v", v)
	}
	if f := v.failure(Defaults); f["check"] != "lp_locked_or_burned" {
		t.Fatalf("failed_gate row should name the check that never ran: %v", f)
	}
}

func TestRejudgeNeverPassesASkippedHardCheck(t *testing.T) {
	v := goodSoft()
	v.Hard = map[string]Result{"blocklist": ok(), "pair_age": Result{Skipped: true, Error: "rpc down"}}
	if Rejudge(v, "MINT", Defaults) {
		t.Fatal("a stored verdict with a skipped hard check must not rejudge as a pass")
	}
	v.Hard["pair_age"] = Result{Pass: false, Value: 20}
	if !Rejudge(v, "MINT", Defaults) {
		t.Fatal("a 20 day pair passes the 14 day floor on rejudge")
	}
}

func TestZeroLiquidityFails(t *testing.T) {
	c, done := fakeServices(t, nil, 0, 30, 100)
	defer done()
	v := Evaluate(context.Background(), cand(), c, Defaults)
	if v.Passed || v.Retry {
		t.Fatalf("zero liquidity must drop, got %+v", v)
	}
	if r := v.Hard["liquidity_usd"]; r.Skipped || r.Pass {
		t.Fatalf("liquidity check should run and fail: %+v", r)
	}
	if r := v.Soft["volume_to_liquidity"]; r.Skipped || r.Pass {
		t.Fatalf("volume to liquidity should fail, not skip, at zero liquidity: %+v", r)
	}
}

func TestNoPairFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("[]")) })
	mux.HandleFunc("/rpc", healthyRPC)
	mux.HandleFunc("/v1/tokens/", healthyRug)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	v := Evaluate(context.Background(), cand(), clients.NewTestClients(srv.URL), Defaults)
	if v.Passed || v.Retry {
		t.Fatalf("no pair must drop, got %+v", v)
	}
	for _, name := range []string{"liquidity_usd", "pair_age"} {
		if r := v.Hard[name]; r.Skipped || r.Pass {
			t.Fatalf("%s should fail with no pair: %+v", name, r)
		}
	}
}

func TestRPCErrorRetriesLater(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/tokens/v1/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"chainId": "solana", "dexId": "raydium", "pairAddress": "PAIR",
			"liquidity": map[string]any{"usd": 250000}, "volume": map[string]any{"h24": 100000},
			"pairCreatedAt": time.Now().Add(-30 * 24 * time.Hour).UnixMilli(),
			"info":          map[string]any{"websites": []map[string]any{{"url": "https://test.example"}}, "socials": []map[string]any{{"type": "twitter", "url": "https://x.com/test"}}}}})
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusForbidden)
	})
	mux.HandleFunc("/v1/tokens/", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "busy", http.StatusForbidden) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	v := Evaluate(context.Background(), cand(), clients.NewTestClients(srv.URL), Defaults)
	if v.Passed || !v.Retry {
		t.Fatalf("RPC errors on hard checks must ask for a retry, got passed=%v retry=%v reasons=%v hard=%+v", v.Passed, v.Retry, v.Reasons, v.Hard)
	}
	for _, name := range []string{"mint_authority_revoked", "freeze_authority_revoked", "lp_locked_or_burned"} {
		if r := v.Hard[name]; !r.Retry {
			t.Fatalf("%s should be retry later: %+v", name, r)
		}
	}
}

func healthyRPC(w http.ResponseWriter, r *http.Request) {
	var req struct{ Method string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	switch req.Method {
	case "getAccountInfo":
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": map[string]any{
			"owner": "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
			"data": map[string]any{"parsed": map[string]any{"type": "mint", "info": map[string]any{
				"mintAuthority": nil, "freezeAuthority": nil, "supply": "1000000", "decimals": 6}}}}}})
	case "getTokenLargestAccounts":
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"value": []map[string]any{
			{"address": "A", "amount": "200000"}}}})
	}
}

func healthyRug(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{"score": 100, "markets": []map[string]any{{"marketType": "raydium", "lp": map[string]any{"lpLockedPct": 100}}}})
}
