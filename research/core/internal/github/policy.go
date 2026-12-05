package github

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// ForbiddenPaths is the patch policy: a patch produced by the
// improve workflow may never touch the secrets directory, the compose files,
// this package, a trader directory, or an env file. The core applies it before
// any blob is created, and codeworker/forbidden.sh mirrors it inside the code
// worker so the hook and the core agree. Keep the two in step.
//
// Rules, on the cleaned repository-relative path:
//
//	secrets/...                  the secret files
//	docker-compose*.yml|yaml     any compose file at the repository root
//	compose*.yml|yaml
//	core/internal/github/...     the write client itself
//	trader or trader/ anywhere   a future trader directory at any depth
//	.env and .env.*              env files at any depth
//
// Absolute paths and paths that escape the repository with ".." are refused
// outright. Bare directory names ("secrets", "trader") are refused as well, so
// a rename or deletion of the directory cannot slip through.
var ErrForbiddenPath = errors.New("path is forbidden by policy")

// Allowed returns nil when a patch may touch p, or an error wrapping
// ErrForbiddenPath that names the rule.
func Allowed(p string) error {
	if strings.TrimSpace(p) == "" {
		return fmt.Errorf("%w: empty path", ErrForbiddenPath)
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return fmt.Errorf("%w: absolute path %q", ErrForbiddenPath, p)
	}
	clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("%w: %q escapes the repository", ErrForbiddenPath, p)
	}
	segs := strings.Split(clean, "/")
	for _, s := range segs {
		if s == ".." {
			return fmt.Errorf("%w: %q escapes the repository", ErrForbiddenPath, p)
		}
		if s == "trader" {
			return fmt.Errorf("%w: %q is under a trader directory", ErrForbiddenPath, p)
		}
	}
	base := segs[len(segs)-1]
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return fmt.Errorf("%w: %q is an env file", ErrForbiddenPath, p)
	}
	switch {
	case clean == "secrets" || strings.HasPrefix(clean, "secrets/"):
		return fmt.Errorf("%w: %q is under secrets/", ErrForbiddenPath, p)
	case clean == "core/internal/github" || strings.HasPrefix(clean, "core/internal/github/"):
		return fmt.Errorf("%w: %q is the GitHub write client", ErrForbiddenPath, p)
	case len(segs) == 1 && isComposeFile(base):
		return fmt.Errorf("%w: %q is a compose file", ErrForbiddenPath, p)
	}
	return nil
}

func isComposeFile(name string) bool {
	if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
		return false
	}
	return strings.HasPrefix(name, "docker-compose") || strings.HasPrefix(name, "compose")
}

// CheckPaths applies Allowed to every path and returns the first refusal.
func CheckPaths(paths ...string) error {
	for _, p := range paths {
		if err := Allowed(p); err != nil {
			return err
		}
	}
	return nil
}
