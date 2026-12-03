package api

import (
	"strconv"
	"testing"
)

// Controls show the live move, the trading account and the expiry; PUT
// limits sets the first two and refuses a malformed address.
func TestControlLiveAndTradingAccount(t *testing.T) {
	f := setup(t)
	q := "?team=" + strconv.FormatInt(f.teamA.ID, 10)
	code, out := f.do("GET", "/api/controls"+q, "", nil, true)
	limits, _ := out["limits"].(map[string]any)
	if code != 200 || limits["live_move_pct"] != float64(8) || limits["trading_account"] != nil || limits["expiry_hours"] != float64(72) || limits["live_sentence"] == "" {
		t.Fatalf("defaults: %d %v", code, limits)
	}
	for _, bad := range []string{`{"live_move_pct":-1}`, `{"live_move_pct":51}`, `{"trading_account":"short"}`,
		`{"trading_account":"0OIl0OIl0OIl0OIl0OIl0OIl0OIl0OIl0OIl"}`, `{"trading_account":"TradingAccount1111111111111111111111111111111111"}`} {
		if code, _ := f.do("PUT", "/api/controls/limits"+q, bad, nil, true); code != 400 {
			t.Fatalf("%s: %d, want 400", bad, code)
		}
	}
	acct := "TradingAccount11111111111111111111111111111" // placeholder, base58 shape only
	code, out = f.do("PUT", "/api/controls/limits"+q, `{"live_move_pct":12.5,"trading_account":"`+acct+`"}`, nil, true)
	limits, _ = out["limits"].(map[string]any)
	if code != 200 || limits["live_move_pct"] != 12.5 || limits["trading_account"] != acct {
		t.Fatalf("set: %d %v", code, out)
	}
	code, out = f.do("PUT", "/api/controls/limits"+q, `{"live_move_pct":0,"trading_account":""}`, nil, true)
	limits, _ = out["limits"].(map[string]any)
	if code != 200 || limits["live_move_pct"] != float64(0) || limits["trading_account"] != nil {
		t.Fatalf("clear: %d %v", code, out)
	}
	if s, _ := limits["live_sentence"].(string); s != "Early checks are off: a sharp price move waits for the next hourly check." {
		t.Fatalf("off sentence: %q", s)
	}
}
