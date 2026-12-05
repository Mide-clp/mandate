package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitHub is a small in-memory Git Data server: refs, blobs, trees,
// commits, compare, pulls and labels. It is enough to drive the client
// through the whole "create branch, commit files, open PR" sequence.
type fakeGitHub struct {
	mu      sync.Mutex
	refs    map[string]string // "heads/main" -> commit sha
	blobs   map[string]string // sha -> content (base64)
	trees   map[string]map[string]string
	commits map[string]fakeCommit
	parents map[string]string // commit -> first parent, for ancestry
	pulls   []map[string]any
	labels  map[int][]string
	calls   []string
	seq     int

	// fail lets a test script responses: path suffix -> queue of status codes.
	fail map[string][]fakeReply
}

type fakeReply struct {
	status  int
	headers map[string]string
}

type fakeCommit struct {
	Tree    string
	Parents []string
	Message string
}

func newFake() *fakeGitHub {
	f := &fakeGitHub{
		refs:    map[string]string{},
		blobs:   map[string]string{},
		trees:   map[string]map[string]string{},
		commits: map[string]fakeCommit{},
		parents: map[string]string{},
		labels:  map[int][]string{},
		fail:    map[string][]fakeReply{},
	}
	root := f.newSHA("tree")
	f.trees[root] = map[string]string{"README.md": "blob0"}
	c0 := f.newSHA("commit")
	f.commits[c0] = fakeCommit{Tree: root, Message: "init"}
	f.refs["heads/main"] = c0
	f.refs["heads/reports"] = c0
	return f
}

func (f *fakeGitHub) newSHA(kind string) string {
	f.seq++
	return fmt.Sprintf("%s%04d%s", kind, f.seq, strings.Repeat("0", 40-len(kind)-4))
}

func (f *fakeGitHub) isAncestor(old, cur string) bool {
	for cur != "" {
		if cur == old {
			return true
		}
		cur = f.parents[cur]
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	for suffix, q := range f.fail {
		if strings.HasSuffix(r.URL.Path, suffix) && len(q) > 0 {
			rep := q[0]
			f.fail[suffix] = q[1:]
			for k, v := range rep.headers {
				w.Header().Set(k, v)
			}
			writeJSON(w, rep.status, map[string]string{"message": "scripted failure"})
			return
		}
	}
	if r.Header.Get("Authorization") != "Bearer test-token" {
		writeJSON(w, 401, map[string]string{"message": "bad credentials"})
		return
	}
	const prefix = "/repos/owner/repo"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeJSON(w, 404, map[string]string{"message": "wrong repo"})
		return
	}
	p := strings.TrimPrefix(r.URL.Path, prefix)
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	switch {
	case r.Method == "GET" && strings.HasPrefix(p, "/git/ref/"):
		ref := strings.TrimPrefix(p, "/git/ref/")
		sha, ok := f.refs[ref]
		if !ok {
			writeJSON(w, 404, map[string]string{"message": "Not Found"})
			return
		}
		writeJSON(w, 200, map[string]any{"ref": "refs/" + ref, "object": map[string]string{"sha": sha, "type": "commit"}})
	case r.Method == "POST" && p == "/git/blobs":
		sha := f.newSHA("blob")
		f.blobs[sha] = body["content"].(string)
		writeJSON(w, 201, map[string]string{"sha": sha})
	case r.Method == "POST" && p == "/git/trees":
		tree := map[string]string{}
		if base, ok := body["base_tree"].(string); ok {
			for k, v := range f.trees[base] {
				tree[k] = v
			}
		}
		for _, e := range body["tree"].([]any) {
			ent := e.(map[string]any)
			path := ent["path"].(string)
			if ent["sha"] == nil {
				delete(tree, path)
				continue
			}
			tree[path] = ent["sha"].(string)
		}
		sha := f.newSHA("tree")
		f.trees[sha] = tree
		writeJSON(w, 201, map[string]string{"sha": sha})
	case r.Method == "GET" && strings.HasPrefix(p, "/git/commits/"):
		sha := strings.TrimPrefix(p, "/git/commits/")
		c, ok := f.commits[sha]
		if !ok {
			writeJSON(w, 404, map[string]string{"message": "Not Found"})
			return
		}
		writeJSON(w, 200, map[string]any{"sha": sha, "tree": map[string]string{"sha": c.Tree}})
	case r.Method == "POST" && p == "/git/commits":
		var parents []string
		for _, x := range body["parents"].([]any) {
			parents = append(parents, x.(string))
		}
		sha := f.newSHA("commit")
		f.commits[sha] = fakeCommit{Tree: body["tree"].(string), Parents: parents, Message: body["message"].(string)}
		if len(parents) > 0 {
			f.parents[sha] = parents[0]
		}
		writeJSON(w, 201, map[string]string{"sha": sha})
	case r.Method == "POST" && p == "/git/refs":
		ref := strings.TrimPrefix(body["ref"].(string), "refs/")
		if _, exists := f.refs[ref]; exists {
			writeJSON(w, 422, map[string]string{"message": "Reference already exists"})
			return
		}
		f.refs[ref] = body["sha"].(string)
		writeJSON(w, 201, map[string]any{"ref": "refs/" + ref})
	case r.Method == "PATCH" && strings.HasPrefix(p, "/git/refs/"):
		ref := strings.TrimPrefix(p, "/git/refs/")
		cur, ok := f.refs[ref]
		if !ok {
			writeJSON(w, 404, map[string]string{"message": "Not Found"})
			return
		}
		sha := body["sha"].(string)
		if force, _ := body["force"].(bool); force {
			writeJSON(w, 422, map[string]string{"message": "force is never allowed in this test"})
			return
		}
		if !f.isAncestor(cur, sha) {
			writeJSON(w, 422, map[string]string{"message": "Update is not a fast forward"})
			return
		}
		f.refs[ref] = sha
		writeJSON(w, 200, map[string]any{"ref": "refs/" + ref, "object": map[string]string{"sha": sha}})
	case r.Method == "GET" && strings.HasPrefix(p, "/compare/"):
		parts := strings.SplitN(strings.TrimPrefix(p, "/compare/"), "...", 2)
		status := "diverged"
		switch {
		case parts[0] == parts[1]:
			status = "identical"
		case f.isAncestor(parts[0], parts[1]):
			status = "ahead"
		case f.isAncestor(parts[1], parts[0]):
			status = "behind"
		}
		writeJSON(w, 200, map[string]string{"status": status})
	case r.Method == "POST" && p == "/pulls":
		f.pulls = append(f.pulls, body)
		n := len(f.pulls)
		writeJSON(w, 201, map[string]any{"number": n, "html_url": fmt.Sprintf("https://github.com/owner/repo/pull/%d", n)})
	case r.Method == "POST" && strings.HasPrefix(p, "/issues/") && strings.HasSuffix(p, "/labels"):
		var n int
		fmt.Sscanf(strings.TrimPrefix(p, "/issues/"), "%d/labels", &n)
		for _, l := range body["labels"].([]any) {
			f.labels[n] = append(f.labels[n], l.(string))
		}
		writeJSON(w, 200, []any{})
	default:
		writeJSON(w, 404, map[string]string{"message": "no route " + r.Method + " " + p})
	}
}

func newTestClient(t *testing.T, f *fakeGitHub) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New("owner", "repo", "test-token", WithBaseURL(srv.URL), WithRate(0, 1), WithHTTPClient(srv.Client()))
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c, srv
}

func TestProposeChangeSequence(t *testing.T) {
	cases := []struct {
		name      string
		change    Change
		wantErr   error
		noCalls   bool
		wantFiles []string // paths expected in the branch tree after the commit
		wantGone  []string
		wantCalls []string // ordered method+path suffixes that must appear in order
	}{
		{
			name: "create branch, commit two files and a deletion, open PR with labels",
			change: Change{
				Base: "main", Branch: "improve/run-1", Message: "Tune the scorer",
				Title: "Tune the scorer", Body: "brief\n\nplan\n\ntest log", Labels: []string{"improve", "eval-passed"},
				Files:     map[string][]byte{"core/internal/scoring/weights.go": []byte("package scoring\n"), "docs/notes.md": []byte("notes")},
				Deletions: []string{"README.md"},
			},
			wantFiles: []string{"core/internal/scoring/weights.go", "docs/notes.md"},
			wantGone:  []string{"README.md"},
			wantCalls: []string{
				"GET /repos/owner/repo/git/ref/heads/main",
				"POST /repos/owner/repo/git/refs",
				"POST /repos/owner/repo/git/blobs",
				"POST /repos/owner/repo/git/blobs",
				"POST /repos/owner/repo/git/trees",
				"POST /repos/owner/repo/git/commits",
				"GET /repos/owner/repo/compare/",
				"PATCH /repos/owner/repo/git/refs/heads/improve/run-1",
				"POST /repos/owner/repo/pulls",
				"POST /repos/owner/repo/issues/1/labels",
			},
		},
		{
			name: "forbidden path is refused before any request",
			change: Change{
				Base: "main", Branch: "improve/run-2", Title: "x", Body: "y",
				Files: map[string][]byte{"secrets/github_token": []byte("nope")},
			},
			wantErr: ErrForbiddenPath,
			noCalls: true,
		},
		{
			name: "forbidden deletion is refused before any request",
			change: Change{
				Base: "main", Branch: "improve/run-3", Title: "x", Body: "y",
				Files:     map[string][]byte{"docs/ok.md": []byte("fine")},
				Deletions: []string{"docker-compose.yml"},
			},
			wantErr: ErrForbiddenPath,
			noCalls: true,
		},
		{
			name: "missing base branch",
			change: Change{
				Base: "nope", Branch: "improve/run-4", Title: "x", Body: "y",
				Files: map[string][]byte{"docs/ok.md": []byte("fine")},
			},
			wantErr: ErrNotFound,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake()
			c, _ := newTestClient(t, f)
			pr, sha, err := c.ProposeChange(context.Background(), tc.change)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("want %v, got %v", tc.wantErr, err)
				}
				if tc.noCalls && len(f.calls) != 0 {
					t.Fatalf("expected no API calls, got %v", f.calls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if pr.Number != 1 || !strings.HasSuffix(pr.URL, "/pull/1") {
				t.Fatalf("unexpected PR %+v", pr)
			}
			if f.refs["heads/"+tc.change.Branch] != sha {
				t.Fatalf("branch not at new commit: %s vs %s", f.refs["heads/"+tc.change.Branch], sha)
			}
			if f.refs["heads/main"] != f.refs["heads/reports"] {
				t.Fatal("base branch moved")
			}
			tree := f.trees[f.commits[sha].Tree]
			for _, p := range tc.wantFiles {
				if _, ok := tree[p]; !ok {
					t.Errorf("tree missing %s: %v", p, tree)
				}
			}
			for _, p := range tc.wantGone {
				if _, ok := tree[p]; ok {
					t.Errorf("tree still has %s", p)
				}
			}
			if got := f.pulls[0]["base"]; got != tc.change.Base {
				t.Errorf("PR base %v", got)
			}
			if got := f.pulls[0]["head"]; got != tc.change.Branch {
				t.Errorf("PR head %v", got)
			}
			if strings.Join(f.labels[1], ",") != strings.Join(tc.change.Labels, ",") {
				t.Errorf("labels %v", f.labels[1])
			}
			assertCallOrder(t, f.calls, tc.wantCalls)
		})
	}
}

func assertCallOrder(t *testing.T, got, want []string) {
	t.Helper()
	i := 0
	for _, g := range got {
		if i < len(want) && strings.HasPrefix(g, want[i]) {
			i++
		}
	}
	if i != len(want) {
		t.Fatalf("call order: matched %d of %d expected calls\nwant %v\ngot  %v", i, len(want), want, got)
	}
}

func TestUpdateRefFastForwardOnly(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(f *fakeGitHub) (ref, target string)
		wantErr error
		patched bool
	}{
		{
			name: "descendant is accepted",
			setup: func(f *fakeGitHub) (string, string) {
				head := f.refs["heads/main"]
				c := f.newSHA("commit")
				f.commits[c] = fakeCommit{Tree: f.commits[head].Tree, Parents: []string{head}}
				f.parents[c] = head
				return "main", c
			},
			patched: true,
		},
		{
			name: "identical is a no-op",
			setup: func(f *fakeGitHub) (string, string) {
				return "main", f.refs["heads/main"]
			},
		},
		{
			name: "diverged commit is refused before PATCH",
			setup: func(f *fakeGitHub) (string, string) {
				c := f.newSHA("commit")
				f.commits[c] = fakeCommit{Tree: f.commits[f.refs["heads/main"]].Tree}
				return "main", c
			},
			wantErr: ErrNotFastForward,
		},
		{
			name: "ancestor (behind) is refused before PATCH",
			setup: func(f *fakeGitHub) (string, string) {
				head := f.refs["heads/main"]
				c := f.newSHA("commit")
				f.commits[c] = fakeCommit{Tree: f.commits[head].Tree, Parents: []string{head}}
				f.parents[c] = head
				f.refs["heads/main"] = c
				return "main", head
			},
			wantErr: ErrNotFastForward,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake()
			ref, target := tc.setup(f)
			before := f.refs["heads/"+ref]
			c, _ := newTestClient(t, f)
			err := c.UpdateRef(context.Background(), ref, target)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("want %v, got %v", tc.wantErr, err)
				}
				if f.refs["heads/"+ref] != before {
					t.Fatal("ref moved despite refusal")
				}
				for _, call := range f.calls {
					if strings.HasPrefix(call, "PATCH") {
						t.Fatalf("PATCH was sent: %v", f.calls)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if f.refs["heads/"+ref] != target {
				t.Fatalf("ref at %s, want %s", f.refs["heads/"+ref], target)
			}
			sawPatch := false
			for _, call := range f.calls {
				if strings.HasPrefix(call, "PATCH") {
					sawPatch = true
				}
			}
			if sawPatch != tc.patched {
				t.Fatalf("patched=%v, want %v: %v", sawPatch, tc.patched, f.calls)
			}
		})
	}
}

func TestPutFileOnReportsBranch(t *testing.T) {
	f := newFake()
	c, _ := newTestClient(t, f)
	sha, err := c.PutFile(context.Background(), "reports", "reports/sol/abc/report.md", []byte("# report"), "Publish report abc")
	if err != nil {
		t.Fatal(err)
	}
	if f.refs["heads/reports"] != sha {
		t.Fatal("reports branch not advanced")
	}
	if _, ok := f.trees[f.commits[sha].Tree]["reports/sol/abc/report.md"]; !ok {
		t.Fatal("file missing from tree")
	}
	if _, ok := f.trees[f.commits[sha].Tree]["README.md"]; !ok {
		t.Fatal("base tree contents were dropped")
	}
	if f.refs["heads/main"] == sha {
		t.Fatal("main must never receive report commits")
	}
	// A second write chains on the first.
	sha2, err := c.PutFile(context.Background(), "reports", "reports/sol/abc/evidence.json", []byte("{}"), "Publish evidence abc")
	if err != nil {
		t.Fatal(err)
	}
	if f.parents[sha2] != sha {
		t.Fatal("second commit does not descend from the first")
	}
}

func TestRetries(t *testing.T) {
	cases := []struct {
		name     string
		replies  []fakeReply
		attempts int
		wantOK   bool
		wantCall int
	}{
		{name: "5xx then success", replies: []fakeReply{{status: 502}, {status: 503}}, attempts: 4, wantOK: true, wantCall: 3},
		{name: "secondary limit with Retry-After then success", replies: []fakeReply{{status: 403, headers: map[string]string{"Retry-After": "1"}}}, attempts: 4, wantOK: true, wantCall: 2},
		{name: "429 then success", replies: []fakeReply{{status: 429, headers: map[string]string{"Retry-After": "1"}}}, attempts: 4, wantOK: true, wantCall: 2},
		{name: "plain 403 is not retried", replies: []fakeReply{{status: 403}}, attempts: 4, wantOK: false, wantCall: 1},
		{name: "gives up after attempts", replies: []fakeReply{{status: 500}, {status: 500}, {status: 500}}, attempts: 3, wantOK: false, wantCall: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake()
			f.fail["/git/ref/heads/main"] = tc.replies
			c, _ := newTestClient(t, f)
			c.attempts = tc.attempts
			var slept []time.Duration
			c.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
			_, err := c.GetRef(context.Background(), "main")
			if (err == nil) != tc.wantOK {
				t.Fatalf("ok=%v, err=%v", tc.wantOK, err)
			}
			if len(f.calls) != tc.wantCall {
				t.Fatalf("calls=%d, want %d: %v", len(f.calls), tc.wantCall, f.calls)
			}
			for i, r := range tc.replies {
				if r.headers["Retry-After"] != "" && i < len(slept) && slept[i] != time.Second {
					t.Fatalf("Retry-After not honoured: slept %v", slept[i])
				}
			}
		})
	}
}

func TestTokenFromEnvFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "github_api_token")
	if err := os.WriteFile(p, []byte("  file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_API_TOKEN_FILE", p)
	t.Setenv("GITHUB_API_TOKEN", "env-token")
	if got := TokenFromEnv(); got != "file-token" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("GITHUB_API_TOKEN_FILE", "")
	if got := TokenFromEnv(); got != "env-token" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("GITHUB_API_TOKEN", "")
	if _, err := NewFromEnv("o", "r"); err == nil {
		t.Fatal("expected an error without a token")
	}
}

// TestNoMergeCall is the guarantee from deep dives 8 and 10: the write client
// has no merge call. It scans every non-test source file in the package for a
// merge API path.
func TestNoMergeCall(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{"/" + "merge", "merge" + "s/", "merge_method", "MergePull"}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		n++
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src := strings.ToLower(string(b))
		for _, f := range forbidden {
			if strings.Contains(src, strings.ToLower(f)) {
				t.Errorf("%s contains %q: the write client must never merge", name, f)
			}
		}
	}
	if n == 0 {
		t.Fatal("no source files scanned")
	}
}

func TestAllowed(t *testing.T) {
	cases := []struct {
		path string
		ok   bool
	}{
		{"core/internal/scoring/weights.go", true},
		{"docs/notes/build-notes.md", true},
		{"worker/prompts/scout.md", true},
		{"README.md", true},
		{"codeworker/entrypoint.sh", true},
		{"core/internal/githubx/x.go", true},
		{"docs/compose-notes.md", true},
		{"worker/config/docker-compose-notes.txt", true},
		{"environment.go", true},
		{".envrc", true},
		{"secrets", false},
		{"secrets/github_token", false},
		{"./secrets/github_token", false},
		{"secrets/nested/deeper", false},
		{"docker-compose.yml", false},
		{"docker-compose.yaml", false},
		{"docker-compose.override.yml", false},
		{"docker-compose.codeworker.yml", false},
		{"compose.yml", false},
		{"compose.prod.yaml", false},
		{"core/internal/github", false},
		{"core/internal/github/client.go", false},
		{"core/internal/github/policy.go", false},
		{"trader", false},
		{"trader/main.go", false},
		{"core/internal/trader/exec.go", false},
		{".env", false},
		{".env.local", false},
		{"worker/.env", false},
		{"worker/.env.production", false},
		{"", false},
		{"/etc/passwd", false},
		{"../outside", false},
		{"docs/../../outside", false},
		{"docs/../secrets/x", false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			err := Allowed(tc.path)
			if tc.ok && err != nil {
				t.Fatalf("want allowed, got %v", err)
			}
			if !tc.ok {
				if err == nil {
					t.Fatal("want refusal, got nil")
				}
				if !errors.Is(err, ErrForbiddenPath) {
					t.Fatalf("error does not wrap ErrForbiddenPath: %v", err)
				}
			}
		})
	}
}

// TestForbiddenShellMirror runs codeworker/forbidden.sh against the same
// table so the hook in the code worker and the core cannot drift apart.
func TestForbiddenShellMirror(t *testing.T) {
	script := filepath.Join("..", "..", "..", "codeworker", "forbidden.sh")
	if _, err := os.Stat(script); err != nil {
		t.Skip("codeworker/forbidden.sh not present")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	paths := []string{
		"core/internal/scoring/weights.go", "docs/notes/build-notes.md", "README.md",
		"core/internal/githubx/x.go", "docs/compose-notes.md", "environment.go", ".envrc",
		"secrets", "secrets/github_token", "secrets/nested/deeper",
		"docker-compose.yml", "docker-compose.override.yml", "compose.yml", "compose.prod.yaml",
		"core/internal/github", "core/internal/github/client.go",
		"trader", "trader/main.go", "core/internal/trader/exec.go",
		".env", ".env.local", "worker/.env", "worker/.env.production",
		"/etc/passwd", "../outside", "docs/../secrets/x",
	}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			cmd := exec.Command("bash", script)
			cmd.Stdin = strings.NewReader(p + "\n")
			out, err := cmd.CombinedOutput()
			shellForbids := err != nil
			if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() != 1 {
				t.Fatalf("script failed: %v: %s", err, out)
			}
			goForbids := Allowed(p) != nil
			if shellForbids != goForbids {
				t.Fatalf("shell=%v go=%v: %s", shellForbids, goForbids, out)
			}
		})
	}
}

func TestNormalizeRef(t *testing.T) {
	cases := map[string]string{
		"main":                 "heads/main",
		"improve/run-1":        "heads/improve/run-1",
		"heads/main":           "heads/main",
		"refs/heads/main":      "heads/main",
		"tags/v1":              "tags/v1",
		"refs/tags/v1":         "tags/v1",
		"refs/heads/a/b/c":     "heads/a/b/c",
		"release/2026/october": "heads/release/2026/october",
	}
	for in, want := range cases {
		if got := normalizeRef(in); got != want {
			t.Errorf("normalizeRef(%q) = %q, want %q", in, got, want)
		}
	}
}
