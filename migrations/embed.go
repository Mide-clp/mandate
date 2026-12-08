// Package migrations is the base migration folder of the platform.
// It makes the tables that the platform Go code reads.
// These are settings (with the kill_switch row), loop_runs, api_calls and console_sessions.
// It also makes stream_rows for go/stream.
// Apps apply it before their own folder:
//
//	db.MigrateWith(ctx, pool, db.Options{}, migrations.Folder, app.Folder)
//
// The runner records the applied files in public.platform_schema_migrations.
// Thus the app's own folder can use the default schema_migrations table.
package migrations

import (
	"embed"

	"github.com/mide-clp/longtail-platform/go/db"
)

// FS holds the .sql files of the folder.
//
//go:embed *.sql
var FS embed.FS

// Folder is the platform's base folder for the runner.
var Folder = db.Folder{Name: "platform", FS: FS, Dir: ".", Table: "platform_schema_migrations"}
