// Package migrations holds the platform's migrations folder,
// applied after the research app's folder and recorded in
// platform.schema_migrations. The research folder goes first because the
// platform's files change the shared tables, which live in public.
package migrations

import (
	"embed"

	"github.com/mide-clp/mandate/research/platform/go/db"
)

// FS is the folder's .sql files.
//
//go:embed *.sql
var FS embed.FS

// Folder is the platform's folder for the runner.
var Folder = db.Folder{Name: "platform", FS: FS, Dir: ".", Schema: "platform", Table: "platform.schema_migrations"}
