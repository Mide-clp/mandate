package auth

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestNoDefaultOrigins(t *testing.T) {
	r := httptest.NewRequest("POST", "/x", nil)
	r.Header.Set("Origin", "http://127.0.0.1:8787")
	if New("t", nil).OriginAllowed(r) {
		t.Fatal("a guard with no origins must allow none")
	}
	if !New("t", nil, "http://127.0.0.1:8787/").OriginAllowed(r) {
		t.Fatal("the app's origin must be allowed")
	}
	r.Header.Set("Origin", "http://localhost:9999")
	if New("t", nil, "http://127.0.0.1:8787").OriginAllowed(r) {
		t.Fatal("another origin must be refused")
	}
}

func TestOriginsFromEnv(t *testing.T) {
	t.Setenv("EXAMPLE_ORIGINS", " http://a.test/ ,,http://b.test")
	got := OriginsFromEnv("EXAMPLE_ORIGINS")
	if len(got) != 2 || got[0] != "http://a.test" || got[1] != "http://b.test" {
		t.Fatalf("got %q", got)
	}
}

func TestCookieName(t *testing.T) {
	if g := New("t", nil); g.Cookie() != CookieName {
		t.Fatalf("default %q", g.Cookie())
	}
	if g := New("t", nil).WithCookieName("example_session"); g.Cookie() != "example_session" || g.sessionCookie(nil, "v", 1, timeZero()).Name != "example_session" {
		t.Fatal("cookie name not applied")
	}
}

func timeZero() (z time.Time) { return }
