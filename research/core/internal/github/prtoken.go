package github

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// The pull request token. The workflow engine's PR stage writes branches,
// commits and pull requests, and must do it with a fine-grained personal
// access token scoped to this one repository, never with the classic token
// github_api_token (which the gate's public reads use, and which can write
// to every repository its owner can).
//
// Key file: github_pr_token in the keys folder, mounted in the core as
// /run/secrets/github_pr_token and named by GITHUB_PR_TOKEN_FILE.
// Minimum permissions (repository access: only this repository):
//
//	Contents       read and write   (blobs, trees, commits, the branch ref)
//	Pull requests  read and write   (open the pull request, add labels)
//	Metadata       read             (granted with any repository permission)
//
// Nothing else: no Administration, no Workflows, no Actions. Mandate
// never merges, and this token is not used for anything but the PR stage.

// PRTokenEnv names the file holding the pull request token.
const PRTokenEnv = "GITHUB_PR_TOKEN_FILE"

// fineGrainedPrefix starts every fine-grained personal access token.
const fineGrainedPrefix = "github_pat_"

// ErrNoPRToken is returned when no usable pull request token is configured.
var ErrNoPRToken = errors.New("github: no fine-grained pull request token")

// PRTokenFromEnv reads the pull request token from the file named by
// GITHUB_PR_TOKEN_FILE. It never falls back to GITHUB_API_TOKEN_FILE or
// GITHUB_API_TOKEN, and it refuses a token that is not fine-grained (a
// classic ghp_ token, an OAuth token), so a missing secret can never be
// papered over with the broad write token. The error is a plain sentence
// for the operator; it never contains the token.
func PRTokenFromEnv() (string, error) {
	p := os.Getenv(PRTokenEnv)
	if p == "" {
		return "", fmt.Errorf("%w: %s is not set; add github_pr_token to the keys folder (a fine-grained token for this repository with Contents and Pull requests read and write) and mount it in the core", ErrNoPRToken, PRTokenEnv)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("%w: %s names %s, which cannot be read", ErrNoPRToken, PRTokenEnv, p)
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" {
		return "", fmt.Errorf("%w: %s is empty; put a fine-grained token for this repository in it", ErrNoPRToken, p)
	}
	if !strings.HasPrefix(tok, fineGrainedPrefix) {
		return "", fmt.Errorf("%w: the token in %s is not a fine-grained token (it does not start with %s); the PR stage refuses a classic or OAuth token", ErrNoPRToken, p, fineGrainedPrefix)
	}
	return tok, nil
}

// NewForPRs builds the client the PR stage uses, from PRTokenFromEnv only.
func NewForPRs(owner, repo string, opts ...Option) (*Client, error) {
	tok, err := PRTokenFromEnv()
	if err != nil {
		return nil, err
	}
	return New(owner, repo, tok, opts...), nil
}
