// Package github is the core's write client for one repository, built on the
// GitHub REST Git Data API: blobs, trees, commits and refs, then a pull
// request. It is the only place in Mandate that can write to GitHub.
//
// Deliberately absent: there is no call that merges a pull request, and the
// test suite asserts no merge path appears in this package. Refs are only ever
// moved fast-forward. A policy or code change becomes a pull request that a
// person merges in the GitHub UI.
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBase     = "https://api.github.com"
	defaultAttempts = 4
	maxRetryAfter   = 2 * time.Minute
)

// ErrNotFastForward is returned when UpdateRef would move a ref to a commit
// that does not descend from the ref's current commit.
var ErrNotFastForward = errors.New("ref update is not a fast-forward")

// ErrNotFound wraps a 404 from the API.
var ErrNotFound = errors.New("not found")

// APIError is any non-retryable non-2xx reply.
type APIError struct {
	Status  int
	Method  string
	Path    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github: %s %s: status %d: %s", e.Method, e.Path, e.Status, e.Message)
}

func (e *APIError) Is(target error) bool {
	return target == ErrNotFound && e.Status == http.StatusNotFound
}

// Client writes to one repository with one token.
type Client struct {
	Owner string
	Repo  string

	base     string
	token    string
	http     *http.Client
	limiter  *limiter
	attempts int
	sleep    func(context.Context, time.Duration) error
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at another API root, for tests or GHES.
func WithBaseURL(u string) Option { return func(c *Client) { c.base = strings.TrimRight(u, "/") } }

// WithHTTPClient replaces the underlying HTTP client.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithRate sets the token bucket: one request per interval, up to burst.
// A zero interval disables limiting.
func WithRate(interval time.Duration, burst int) Option {
	return func(c *Client) { c.limiter = newLimiter(interval, burst) }
}

// WithAttempts sets how many times a request is tried before giving up.
func WithAttempts(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.attempts = n
		}
	}
}

// New builds a client for owner/repo with an explicit token. The default rate
// is one request per 500ms with a burst of 5, well under GitHub's content
// creation limit of 80 a minute.
func New(owner, repo, token string, opts ...Option) *Client {
	c := &Client{
		Owner:    owner,
		Repo:     repo,
		base:     defaultBase,
		token:    token,
		http:     &http.Client{Timeout: 30 * time.Second},
		limiter:  newLimiter(500*time.Millisecond, 5),
		attempts: defaultAttempts,
		sleep: func(ctx context.Context, d time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
				return nil
			}
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// TokenFromEnv reads the token from the file named by GITHUB_API_TOKEN_FILE
// (the compose secret github_api_token), falling back to GITHUB_API_TOKEN.
// An empty string means no token is configured.
func TokenFromEnv() string {
	if p := os.Getenv("GITHUB_API_TOKEN_FILE"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return strings.TrimSpace(os.Getenv("GITHUB_API_TOKEN"))
}

// NewFromEnv builds a client with TokenFromEnv. It errors when no token is
// present, since every call in this package writes.
func NewFromEnv(owner, repo string, opts ...Option) (*Client, error) {
	tok := TokenFromEnv()
	if tok == "" {
		if p := os.Getenv("GITHUB_API_TOKEN_FILE"); p != "" {
			if _, err := os.Stat(p); err != nil {
				return nil, fmt.Errorf("github: no token: GITHUB_API_TOKEN_FILE names %s, which cannot be read: %v", p, err)
			}
			return nil, fmt.Errorf("github: no token: GITHUB_API_TOKEN_FILE names %s, which is empty; put a token with Contents and Pull requests write access in the secret file it is mounted from", p)
		}
		return nil, errors.New("github: no token: set GITHUB_API_TOKEN_FILE or GITHUB_API_TOKEN")
	}
	return New(owner, repo, tok, opts...), nil
}

func (c *Client) repoPath(rest string) string {
	return "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) + rest
}

// do performs one API call with rate limiting and retries. It retries on 5xx,
// on 429, and on a 403 that carries Retry-After or an exhausted rate limit
// (GitHub's secondary rate limits), honouring Retry-After when present.
func (c *Client) do(ctx context.Context, method, p string, in, out any) (int, error) {
	var body []byte
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = b
	}
	var last error
	for attempt := 0; attempt < c.attempts; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return 0, err
		}
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.base+p, reader)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("User-Agent", "mandate/0.1")
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			last = err
			if err := c.sleep(ctx, backoff(attempt, 0)); err != nil {
				return 0, err
			}
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if retryable(resp) {
			last = &APIError{Status: resp.StatusCode, Method: method, Path: p, Message: apiMessage(b)}
			if err := c.sleep(ctx, backoff(attempt, retryAfter(resp))); err != nil {
				return resp.StatusCode, err
			}
			continue
		}
		if resp.StatusCode >= 400 {
			return resp.StatusCode, &APIError{Status: resp.StatusCode, Method: method, Path: p, Message: apiMessage(b)}
		}
		if out != nil && len(b) > 0 {
			if err := json.Unmarshal(b, out); err != nil {
				return resp.StatusCode, fmt.Errorf("github: decode %s %s: %w", method, p, err)
			}
		}
		return resp.StatusCode, nil
	}
	if last == nil {
		last = errors.New("github: request failed")
	}
	return 0, fmt.Errorf("github: gave up after %d attempts: %w", c.attempts, last)
}

func retryable(resp *http.Response) bool {
	switch {
	case resp.StatusCode >= 500:
		return true
	case resp.StatusCode == http.StatusTooManyRequests:
		return true
	case resp.StatusCode == http.StatusForbidden:
		if resp.Header.Get("Retry-After") != "" {
			return true
		}
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return true
		}
	}
	return false
}

func retryAfter(resp *http.Response) time.Duration {
	if ra := resp.Header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			d := time.Duration(secs) * time.Second
			if d > maxRetryAfter {
				d = maxRetryAfter
			}
			return d
		}
	}
	if reset := resp.Header.Get("X-RateLimit-Reset"); reset != "" && resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if epoch, err := strconv.ParseInt(reset, 10, 64); err == nil {
			d := time.Until(time.Unix(epoch, 0))
			if d > 0 {
				if d > maxRetryAfter {
					d = maxRetryAfter
				}
				return d
			}
		}
	}
	return 0
}

func backoff(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	return time.Duration(attempt+1) * 2 * time.Second
}

func apiMessage(b []byte) string {
	var m struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &m) == nil && m.Message != "" {
		return m.Message
	}
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// Ref is a git reference and the object it points at.
type Ref struct {
	Ref    string `json:"ref"`
	Object struct {
		SHA  string `json:"sha"`
		Type string `json:"type"`
	} `json:"object"`
}

// SHA is the commit the ref points at.
func (r Ref) SHA() string { return r.Object.SHA }

// normalizeRef returns the ref without the "refs/" prefix. A bare name is a
// branch, so "main" and "improve/run-1" both become "heads/...", while a
// name already under heads/ or tags/ is kept.
func normalizeRef(ref string) string {
	ref = strings.TrimPrefix(ref, "refs/")
	if strings.HasPrefix(ref, "heads/") || strings.HasPrefix(ref, "tags/") {
		return ref
	}
	return "heads/" + ref
}

// GetRef reads a ref. The ref may be "main", "heads/main" or "refs/heads/main".
func (c *Client) GetRef(ctx context.Context, ref string) (Ref, error) {
	var out Ref
	_, err := c.do(ctx, http.MethodGet, c.repoPath("/git/ref/"+normalizeRef(ref)), nil, &out)
	return out, err
}

// CreateBlob stores content and returns its blob SHA.
func (c *Client) CreateBlob(ctx context.Context, content []byte) (string, error) {
	in := map[string]string{
		"content":  base64.StdEncoding.EncodeToString(content),
		"encoding": "base64",
	}
	var out struct {
		SHA string `json:"sha"`
	}
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/git/blobs"), in, &out)
	return out.SHA, err
}

// TreeEntry is one row of a tree request. A nil SHA deletes the path from
// the base tree.
type TreeEntry struct {
	Path string  `json:"path"`
	Mode string  `json:"mode"`
	Type string  `json:"type"`
	SHA  *string `json:"sha"`
}

// CreateTree builds a tree on top of baseTree: every entry in files becomes
// a blob at its path and every path in deletions is removed. Paths are
// checked against the forbidden list before any blob is uploaded. The
// returned SHA is the new tree. Entries are sent in path order so a request
// is reproducible.
func (c *Client) CreateTree(ctx context.Context, baseTree string, files map[string][]byte, deletions []string) (string, error) {
	paths := make([]string, 0, len(files)+len(deletions))
	for p := range files {
		paths = append(paths, p)
	}
	paths = append(paths, deletions...)
	if err := CheckPaths(paths...); err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New("github: CreateTree: no entries")
	}
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	entries := make([]TreeEntry, 0, len(paths))
	for _, p := range names {
		sha, err := c.CreateBlob(ctx, files[p])
		if err != nil {
			return "", fmt.Errorf("blob %s: %w", p, err)
		}
		s := sha
		entries = append(entries, TreeEntry{Path: p, Mode: "100644", Type: "blob", SHA: &s})
	}
	dels := append([]string(nil), deletions...)
	sort.Strings(dels)
	for _, p := range dels {
		entries = append(entries, TreeEntry{Path: p, Mode: "100644", Type: "blob", SHA: nil})
	}
	in := map[string]any{"tree": entries}
	if baseTree != "" {
		in["base_tree"] = baseTree
	}
	var out struct {
		SHA string `json:"sha"`
	}
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/git/trees"), in, &out)
	return out.SHA, err
}

// Commit is the subset of a git commit object the client reads back.
type Commit struct {
	SHA  string `json:"sha"`
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
}

// GetCommit reads a commit object, mainly for its tree.
func (c *Client) GetCommit(ctx context.Context, sha string) (Commit, error) {
	var out Commit
	_, err := c.do(ctx, http.MethodGet, c.repoPath("/git/commits/"+url.PathEscape(sha)), nil, &out)
	return out, err
}

// CreateCommit creates a commit object for tree with the given parents.
func (c *Client) CreateCommit(ctx context.Context, message, tree string, parents ...string) (string, error) {
	if len(parents) == 0 {
		return "", errors.New("github: CreateCommit: a parent is required")
	}
	in := map[string]any{"message": message, "tree": tree, "parents": parents}
	var out struct {
		SHA string `json:"sha"`
	}
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/git/commits"), in, &out)
	return out.SHA, err
}

// CreateRef creates a new branch (or any ref) at sha.
func (c *Client) CreateRef(ctx context.Context, ref, sha string) error {
	full := "refs/" + normalizeRef(ref)
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/git/refs"), map[string]string{"ref": full, "sha": sha}, nil)
	return err
}

// UpdateRef moves ref to sha, fast-forward only. It compares the current
// commit with sha first and refuses with ErrNotFastForward unless sha is
// ahead of (or identical to) the current commit, then sends the update with
// force false so the server refuses as well if the ref moved in between.
func (c *Client) UpdateRef(ctx context.Context, ref, sha string) error {
	cur, err := c.GetRef(ctx, ref)
	if err != nil {
		return err
	}
	if cur.SHA() == sha {
		return nil
	}
	var cmp struct {
		Status string `json:"status"`
	}
	cmpPath := c.repoPath("/compare/" + url.PathEscape(cur.SHA()) + "..." + url.PathEscape(sha))
	if _, err := c.do(ctx, http.MethodGet, cmpPath, nil, &cmp); err != nil {
		return err
	}
	switch cmp.Status {
	case "ahead", "identical":
	default:
		return fmt.Errorf("%w: %s is %s relative to %s", ErrNotFastForward, sha, cmp.Status, cur.SHA())
	}
	in := map[string]any{"sha": sha, "force": false}
	_, err = c.do(ctx, http.MethodPatch, c.repoPath("/git/refs/"+normalizeRef(ref)), in, nil)
	return err
}

// PullRequest is what OpenPullRequest returns.
type PullRequest struct {
	URL    string `json:"html_url"`
	Number int    `json:"number"`
}

// OpenPullRequest opens a PR from head into base and returns its URL and
// number. It does not merge; nothing in this package does.
func (c *Client) OpenPullRequest(ctx context.Context, base, head, title, body string) (string, int, error) {
	in := map[string]any{"title": title, "head": head, "base": base, "body": body}
	var out PullRequest
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/pulls"), in, &out)
	return out.URL, out.Number, err
}

// AddLabels attaches labels to a pull request (or issue) by number.
func (c *Client) AddLabels(ctx context.Context, number int, labels ...string) error {
	if len(labels) == 0 {
		return nil
	}
	in := map[string][]string{"labels": labels}
	_, err := c.do(ctx, http.MethodPost, c.repoPath("/issues/"+strconv.Itoa(number)+"/labels"), in, nil)
	return err
}

// CommitFiles writes files (and deletions) as one commit on top of branch
// and fast-forwards the branch to it. It is the atomic multi-file commit the
// publisher and the PR stage share. The branch must exist.
func (c *Client) CommitFiles(ctx context.Context, branch, message string, files map[string][]byte, deletions []string) (string, error) {
	paths := make([]string, 0, len(files)+len(deletions))
	for p := range files {
		paths = append(paths, p)
	}
	paths = append(paths, deletions...)
	if err := CheckPaths(paths...); err != nil {
		return "", err
	}
	head, err := c.GetRef(ctx, branch)
	if err != nil {
		return "", fmt.Errorf("branch %s: %w", branch, err)
	}
	parent, err := c.GetCommit(ctx, head.SHA())
	if err != nil {
		return "", err
	}
	tree, err := c.CreateTree(ctx, parent.Tree.SHA, files, deletions)
	if err != nil {
		return "", err
	}
	sha, err := c.CreateCommit(ctx, message, tree, head.SHA())
	if err != nil {
		return "", err
	}
	if err := c.UpdateRef(ctx, branch, sha); err != nil {
		return "", err
	}
	return sha, nil
}

// PutFile commits one file on branch: the report store's write. It returns
// the new commit SHA.
func (c *Client) PutFile(ctx context.Context, branch, p string, content []byte, message string) (string, error) {
	return c.CommitFiles(ctx, branch, message, map[string][]byte{p: content}, nil)
}

// Change is a proposed pull request: files to write and delete on a new
// branch cut from Base, and the PR's title, body and labels.
type Change struct {
	Base      string
	Branch    string
	Message   string
	Title     string
	Body      string
	Labels    []string
	Files     map[string][]byte
	Deletions []string
}

// ProposeChange is the PR path: it refuses any forbidden path before touching
// the network, creates Branch from Base, commits Files and Deletions on it,
// opens the pull request and labels it. The commit SHA is returned with the
// PR so a caller can record both.
func (c *Client) ProposeChange(ctx context.Context, ch Change) (PullRequest, string, error) {
	paths := make([]string, 0, len(ch.Files)+len(ch.Deletions))
	for p := range ch.Files {
		paths = append(paths, p)
	}
	paths = append(paths, ch.Deletions...)
	if err := CheckPaths(paths...); err != nil {
		return PullRequest{}, "", err
	}
	if len(paths) == 0 {
		return PullRequest{}, "", errors.New("github: ProposeChange: no files")
	}
	if ch.Base == "" || ch.Branch == "" || ch.Branch == ch.Base {
		return PullRequest{}, "", errors.New("github: ProposeChange: base and a distinct branch are required")
	}
	base, err := c.GetRef(ctx, ch.Base)
	if err != nil {
		return PullRequest{}, "", fmt.Errorf("base %s: %w", ch.Base, err)
	}
	if err := c.CreateRef(ctx, ch.Branch, base.SHA()); err != nil {
		return PullRequest{}, "", fmt.Errorf("branch %s: %w", ch.Branch, err)
	}
	sha, err := c.CommitFiles(ctx, ch.Branch, ch.Message, ch.Files, ch.Deletions)
	if err != nil {
		return PullRequest{}, "", err
	}
	u, n, err := c.OpenPullRequest(ctx, ch.Base, ch.Branch, ch.Title, ch.Body)
	if err != nil {
		return PullRequest{}, sha, err
	}
	pr := PullRequest{URL: u, Number: n}
	if err := c.AddLabels(ctx, n, ch.Labels...); err != nil {
		return pr, sha, err
	}
	return pr, sha, nil
}
