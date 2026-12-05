package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactURL(t *testing.T) {
	cases := map[string]string{
		"https://mainnet.helius-rpc.com/?api-key=abc123": "https://mainnet.helius-rpc.com/?api-key=REDACTED",
		"https://x.io/v1?chain=sol&apikey=Z9&limit=5":    "https://x.io/v1?chain=sol&apikey=REDACTED&limit=5",
		"https://x.io/v1?access_token=t0k#frag":          "https://x.io/v1?access_token=REDACTED#frag",
		"https://defillama.com/protocol/makina":          "https://defillama.com/protocol/makina",
		`{"url":"https://h.io/?api_key=s3cr3t"}`:         `{"url":"https://h.io/?api_key=REDACTED"}`,
		"https://monkey.example/keyboard?keywords=k":     "https://monkey.example/keyboard?keywords=k",
	}
	for in, want := range cases {
		if got := redactURL(in); got != want {
			t.Errorf("redactURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactRowNested(t *testing.T) {
	const k = "NESTEDKEY0placeholder"
	row := map[string]any{
		"id":          int64(7),
		"source_url":  "https://mainnet.helius-rpc.com/?api-key=" + k,
		"gate_result": map[string]any{"hard": map[string]any{"mint": map[string]any{"source_url": "https://h.io/?api-key=" + k, "error": "decode https://h.io/?api-key=" + k + ": eof"}}},
		"input":       map[string]any{"calls": []any{map[string]any{"args": []any{"https://h.io/?a=1&token=" + k}}}},
		"tags":        []any{"plain", []any{"https://h.io/?apikey=" + k}},
		"report":      `{"u":"https://h.io/?access_token=` + k + `"}`,
	}
	redactRow(row)
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), k) {
		t.Fatalf("nested key survived: %s", b)
	}
	if !strings.Contains(string(b), "api-key=REDACTED") || row["id"] != int64(7) {
		t.Fatalf("redaction changed more than the key: %s", b)
	}
}

func TestWriteJSONRedactsEscapedAmpersand(t *testing.T) {
	const k = "ESCAPEDKEY0placeholder"
	rec := httptest.NewRecorder()
	type resp struct{ URL string }
	writeJSON(rec, http.StatusOK, resp{URL: "https://h.io/?a=1&api-key=" + k})
	if strings.Contains(rec.Body.String(), k) {
		t.Fatalf("writeJSON served the key: %s", rec.Body.String())
	}
	var back resp
	if err := json.Unmarshal(rec.Body.Bytes(), &back); err != nil || back.URL != "https://h.io/?a=1&api-key=REDACTED" {
		t.Fatalf("body %s err %v", rec.Body.String(), err)
	}
}
