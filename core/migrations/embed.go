// Package migrations holds Mandate's own SQL migrations, the only folder the
// core applies (PLATFORM-CHANGES D1).
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
