package dbtest

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/db"
	"github.com/mide-clp/mandate/research/platform/migrations"
)

// Migrate applies the repository's migration folders to a test database, the
// same folders in the same order as the research core (core/internal/db.Folders):
// the research app's folder, read from disk, where the shared tables live
// then the platform's. Platform tests use it so
// the platform module never imports the research app.
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	root, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	return db.MigrateWith(ctx, pool, db.Options{}, Folders(root)...)
}

// Folders are the migration folders under the repository root.
func Folders(root string) []db.Folder {
	return []db.Folder{
		{FS: os.DirFS(filepath.Join(root, "core", "internal", "db", "migrations")), Dir: "."},
		migrations.Folder,
	}
}

// RepoRoot walks up from the working directory to the repository root (the
// directory holding platform/go.mod).
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "platform", "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("dbtest: repository root not found above the working directory")
		}
		dir = parent
	}
}
