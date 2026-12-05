package api

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadSchemaCause: a schema that does not parse, or names another app,
// answers the browser a plain sentence and logs the real cause (the parse
// error, the app the file names), so a stale or broken mount reads at once.
func TestReadSchemaCause(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	dir := t.TempDir()
	t.Setenv("PLATFORM_SCHEMAS_DIR", dir)
	path := filepath.Join(dir, "meme.settings.schema.json")

	for _, c := range []struct {
		body, browser, logged string
	}{
		{`{"app": "meme", "groups": [`, "the meme settings schema is not valid JSON for that app", "unexpected end of JSON input"},
		{`{"app": "research"}`, "the meme settings schema names another app", `names app "research", not "meme"`},
	} {
		buf.Reset()
		if err := os.WriteFile(path, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := readSchema("meme")
		if err == nil || err.Error() != c.browser {
			t.Fatalf("%s: error %v, want %q", c.body, err, c.browser)
		}
		if !strings.Contains(buf.String(), c.logged) || !strings.Contains(buf.String(), path) {
			t.Fatalf("%s: log %q does not name the cause %q and the file", c.body, buf.String(), c.logged)
		}
	}
}

// TestRepoSchemaFolder: the folder compose mounts at /platform/schemas
// (./meme/schemas, a folder so a git replace of the file reaches the
// container) holds the desk's schema under the name the core reads.
func TestRepoSchemaFolder(t *testing.T) {
	t.Skip("reads the meme app schema folder, which is not part of this repository")
	t.Setenv("PLATFORM_SCHEMAS_DIR", filepath.Join("..", "..", "..", "meme", "schemas"))
	_, sc, err := readSchema("meme")
	if err != nil {
		t.Fatalf("meme/schemas/meme.settings.schema.json: %v", err)
	}
	if sc.App != "meme" || len(sc.Groups) == 0 {
		t.Fatalf("schema app %q with %d groups", sc.App, len(sc.Groups))
	}
}
