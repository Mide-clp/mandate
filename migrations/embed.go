// Package migrations is the platform's base migration folder: on an empty
// database it creates the tables the platform's own Go code reads (settings
// with the kill_switch row, loop_runs, api_calls, console_sessions) and
// stream_rows for go/stream. Apps
// apply it before their own folder:
//
//	db.MigrateWith(ctx, pool, db.Options{}, migrations.Folder, app.Folder)
//
// Applied files are recorded in public.platform_schema_migrations, so an
// app's own folder can keep the default schema_migrations table.
package migrations

import (
	"embed"

	"github.com/mide-clp/longtail-platform/go/db"
)

// FS is the folder's .sql files.
//
//go:embed *.sql
var FS embed.FS

// Folder is the platform's base folder for the runner.
var Folder = db.Folder{Name: "platform", FS: FS, Dir: ".", Table: "platform_schema_migrations"}
