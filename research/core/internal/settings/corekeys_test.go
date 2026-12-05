package settings

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The core reads the Gemini key from the file compose mounts (13 Oct 2026):
// with GEMINI_API_KEY_FILE set, Google is asked for its model list and the
// AI services page no longer says the core cannot read a Google key.
func TestCoreReadsTheGeminiKeyFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "gemini_api_key")
	if err := os.WriteFile(f, []byte("placeholder-not-a-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GEMINI_API_KEY_FILE", f)
	ls, _, missing := LiveListers()
	if _, ok := missing["google"]; ok {
		t.Fatalf("google still missing: %v", missing)
	}
	found := false
	for _, l := range ls {
		if g, ok := l.(*Gemini); ok {
			found = g.Key == "placeholder-not-a-key"
		}
	}
	if !found || !KeyMounted("google") {
		t.Fatal("the Gemini lister did not get the key from its file")
	}
	t.Setenv("GEMINI_API_KEY_FILE", filepath.Join(t.TempDir(), "absent"))
	if _, _, missing := LiveListers(); !strings.Contains(missing["google"], "GEMINI_API_KEY_FILE") {
		t.Fatalf("missing words: %v", missing)
	}
}

// docker-compose.yml mounts the gemini_api_key secret into the core with
// GEMINI_API_KEY_FILE, as it does for the worker.
func TestComposeMountsTheGeminiKeyIntoTheCore(t *testing.T) {
	src, err := os.ReadFile("../../../docker-compose.yml")
	if err != nil {
		t.Skip("compose file not checked out here")
	}
	m := regexp.MustCompile(`(?s)\n  core:\n(.*?)\n  worker:\n`).FindSubmatch(src)
	if m == nil {
		t.Fatal("no core service in docker-compose.yml")
	}
	core := string(m[1])
	if !strings.Contains(core, "GEMINI_API_KEY_FILE: /run/secrets/gemini_api_key") {
		t.Fatal("the core has no GEMINI_API_KEY_FILE")
	}
	sec := regexp.MustCompile(`\n    secrets: \[([^\]]*)\]`).FindStringSubmatch(core)
	if sec == nil || !strings.Contains(sec[1], "gemini_api_key") {
		t.Fatalf("the core's secrets do not include gemini_api_key: %v", sec)
	}
	if strings.Contains(core, "ANTHROPIC_API_KEY_FILE") {
		t.Fatal("the Anthropic key stays with the worker only")
	}
}
