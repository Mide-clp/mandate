// Package migrations holds Mandate's own SQL migrations. The core applies
// these and the platform's.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
