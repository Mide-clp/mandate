// Package app holds the product's name and identifiers in one place, so a
// rename is one change here (plus the module path in go.mod, the binary name
// and the compose project, which are plain variables in the Makefile and .env).
package app

const (
	// Name is the display name shown in every sentence and page title.
	Name = "Steward"
	// Slug is the lower-case identifier used in the User-Agent, the
	// database schema prefix in logs and file names.
	Slug = "steward"
	// Version is the build version reported by /healthz and the User-Agent.
	Version = "0.1.0"
)

// UserAgent is sent to every outside service (PLATFORM-CHANGES U5).
func UserAgent() string { return Slug + "/" + Version }
