package coinresearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestKeepSendsTheCoinsUsersStillHave(t *testing.T) {
	var got struct {
		SubjectIDs []string `json:"subject_ids"`
	}
	var auth, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, auth = r.Method+" "+r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"kept":1}`))
	}))
	defer srv.Close()
	e := &Engine{BaseURL: srv.URL, Token: func() string { return "t0k" }}
	if err := e.Keep(context.Background(), []string{"s1"}); err != nil {
		t.Fatal(err)
	}
	if method != "PUT /api/kept-subjects" || auth != "Bearer t0k" || len(got.SubjectIDs) != 1 || got.SubjectIDs[0] != "s1" {
		t.Fatalf("%s %s %+v", method, auth, got)
	}
	// none kept is sent as an empty list, not left out
	if err := e.Keep(context.Background(), nil); err != nil || got.SubjectIDs == nil || len(got.SubjectIDs) != 0 {
		t.Fatalf("empty: %v %+v", err, got)
	}
	if err := (&Engine{BaseURL: srv.URL}).Keep(context.Background(), nil); err == nil {
		t.Fatal("no token must not write")
	}
}
