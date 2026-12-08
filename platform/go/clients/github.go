package clients

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"time"
)

type GitHub struct {
	c     *Client
	token string
	base  string
}

func (g *GitHub) root() string {
	if g.base != "" {
		return g.base
	}
	return "https://api.github.com"
}

var repoRe = regexp.MustCompile(`github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)`)

// ParseRepo gets owner and repo from a GitHub URL. It returns false if it cannot.
func ParseRepo(u string) (owner, repo string, ok bool) {
	m := repoRe.FindStringSubmatch(u)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func (g *GitHub) headers() map[string]string {
	h := map[string]string{"Accept": "application/vnd.github+json"}
	if g.token != "" {
		h["Authorization"] = "Bearer " + g.token
	}
	return h
}

type GHCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Author struct {
			Date  string `json:"date"`
			Email string `json:"email"`
		} `json:"author"`
	} `json:"commit"`
}

type GHRelease struct {
	TagName     string `json:"tag_name"`
	PublishedAt string `json:"published_at"`
}

func (g *GitHub) CommitsSince(ctx context.Context, owner, repo string, since time.Time) ([]GHCommit, *Resp, error) {
	var out []GHCommit
	u := fmt.Sprintf("%s/repos/%s/%s/commits?per_page=100&since=%s",
		g.root(), url.PathEscape(owner), url.PathEscape(repo), since.UTC().Format(time.RFC3339))
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}

func (g *GitHub) Releases(ctx context.Context, owner, repo string) ([]GHRelease, *Resp, error) {
	var out []GHRelease
	u := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=5", g.root(), url.PathEscape(owner), url.PathEscape(repo))
	r, err := g.c.GetJSON(ctx, u, g.headers(), &out)
	return out, r, err
}
