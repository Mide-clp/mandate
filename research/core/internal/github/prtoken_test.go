package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Placeholders only: neither string is a real token.
const (
	fakeFineGrained = "github_pat_TESTONLY_placeholder"
	fakeClassic     = "ghp_TESTONLY_placeholder"
)

func writeSecret(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "github_pr_token")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPRTokenNeverFallsBackToClassic(t *testing.T) {
	classic := writeSecret(t, fakeClassic)
	t.Setenv("GITHUB_API_TOKEN_FILE", classic)
	t.Setenv("GITHUB_API_TOKEN", fakeClassic)
	t.Setenv(PRTokenEnv, "")
	if _, err := NewForPRs("o", "r"); !errors.Is(err, ErrNoPRToken) || !strings.Contains(err.Error(), PRTokenEnv) {
		t.Fatalf("no PR token must refuse even with the classic token present, got %v", err)
	}
	cases := map[string]string{
		"classic token in the PR file": fakeClassic + "\n",
		"empty PR file":                "  \n",
		"oauth token":                  "gho_TESTONLY",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(PRTokenEnv, writeSecret(t, content))
			_, err := PRTokenFromEnv()
			if !errors.Is(err, ErrNoPRToken) {
				t.Fatalf("want ErrNoPRToken, got %v", err)
			}
			if strings.Contains(err.Error(), "TESTONLY") {
				t.Fatalf("the error must not carry the token: %v", err)
			}
		})
	}
	t.Setenv(PRTokenEnv, filepath.Join(t.TempDir(), "missing"))
	if _, err := PRTokenFromEnv(); !errors.Is(err, ErrNoPRToken) {
		t.Fatalf("unreadable file: %v", err)
	}
}

// TestPRClientSendsFineGrainedToken checks the client built for the PR stage
// authenticates with the fine-grained token, against a local server.
func TestPRClientSendsFineGrainedToken(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ref":"refs/heads/main","object":{"sha":"abc","type":"commit"}}`))
	}))
	defer srv.Close()
	t.Setenv("GITHUB_API_TOKEN", fakeClassic)
	t.Setenv(PRTokenEnv, writeSecret(t, " "+fakeFineGrained+"\n"))
	c, err := NewForPRs("o", "r", WithBaseURL(srv.URL), WithRate(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetRef(context.Background(), "main"); err != nil {
		t.Fatal(err)
	}
	if got != "Bearer "+fakeFineGrained {
		t.Fatalf("authorization %q", got)
	}
}
