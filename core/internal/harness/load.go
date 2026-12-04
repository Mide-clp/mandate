package harness

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Result says what Load did with one file.
type Result struct {
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Rows    int    `json:"rows"`
	Loaded  bool   `json:"loaded"`  // false: absent, or already loaded with this SHA-256
	Skipped string `json:"skipped"` // why it was not loaded
}

// LoadAll loads every folder named harness-* under root, oldest name first,
// so a later export replaces an earlier one. A missing root loads nothing.
func LoadAll(ctx context.Context, pool *pgxpool.Pool, root string) ([]Result, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "harness-") {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	var out []Result
	for _, d := range dirs {
		rs, err := Load(ctx, pool, filepath.Join(root, d))
		out = append(out, rs...)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// Load loads one export folder. A file already loaded from this folder with
// the same SHA-256 is skipped; one with a new SHA-256 replaces its table's
// rows. Each file loads in its own transaction, with its imports row.
func Load(ctx context.Context, pool *pgxpool.Pool, dir string) ([]Result, error) {
	folder := filepath.Base(dir)
	var out []Result
	for _, f := range files {
		r, err := loadFile(ctx, pool, folder, dir, f)
		out = append(out, r)
		if err != nil {
			return out, fmt.Errorf("%s/%s.csv: %w", folder, f.name, err)
		}
	}
	return out, nil
}

func loadFile(ctx context.Context, pool *pgxpool.Pool, folder, dir string, f file) (Result, error) {
	r := Result{File: f.name + ".csv"}
	b, err := os.ReadFile(filepath.Join(dir, r.File))
	if errors.Is(err, os.ErrNotExist) {
		r.Skipped = "not in the folder"
		return r, nil
	}
	if err != nil {
		return r, err
	}
	sum := sha256.Sum256(b)
	r.SHA256 = hex.EncodeToString(sum[:])
	var seen bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from mandate.imports where folder = $1 and file = $2 and sha256 = $3)`,
		folder, r.File, r.SHA256).Scan(&seen); err != nil {
		return r, err
	}
	if seen {
		r.Skipped = "already loaded"
		return r, nil
	}
	rows, err := parse(b, f)
	if err != nil {
		return r, err
	}
	r.Rows = len(rows)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return r, err
	}
	defer tx.Rollback(ctx)
	var importID int64
	if err := tx.QueryRow(ctx, `insert into mandate.imports (folder, file, sha256, rows) values ($1, $2, $3, $4) returning id`,
		folder, r.File, r.SHA256, r.Rows).Scan(&importID); err != nil {
		return r, err
	}
	if _, err := tx.Exec(ctx, `delete from `+f.table); err != nil {
		return r, err
	}
	q := insertSQL(f)
	batch := &pgx.Batch{}
	for _, row := range rows {
		args := make([]any, 0, len(row)+1)
		args = append(args, row...)
		args = append(args, importID)
		batch.Queue(q, args...)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return r, err
	}
	if err := tx.Commit(ctx); err != nil {
		return r, err
	}
	r.Loaded = true
	return r, nil
}

// parse reads the CSV into one []any per row in f.cols order: a string, or
// nil for an empty field or a column the CSV lacks. Rows naming the excluded
// test subject are dropped.
func parse(b []byte, f file) ([][]any, error) {
	rd := csv.NewReader(strings.NewReader(string(b)))
	rd.FieldsPerRecord = -1
	recs, err := rd.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, errors.New("no header row")
	}
	at := map[string]int{}
	for i, h := range recs[0] {
		at[strings.TrimSpace(h)] = i
	}
	for _, c := range f.cols {
		if _, ok := at[c.name]; !ok && c.required {
			return nil, fmt.Errorf("column %s is missing", c.name)
		}
	}
	var out [][]any
	for n, rec := range recs[1:] {
		if len(rec) != len(recs[0]) {
			return nil, fmt.Errorf("row %d has %d fields, the header %d", n+2, len(rec), len(recs[0]))
		}
		row := make([]any, len(f.cols))
		drop := false
		for i, c := range f.cols {
			j, ok := at[c.name]
			if !ok || rec[j] == "" {
				continue
			}
			row[i] = rec[j]
			if (c.name == "id" || c.name == "subject_id") && c.typ == "uuid" && rec[j] == excluded {
				drop = true
			}
		}
		if !drop {
			out = append(out, row)
		}
	}
	return out, nil
}

func insertSQL(f file) string {
	names := make([]string, 0, len(f.cols)+1)
	vals := make([]string, 0, len(f.cols)+1)
	for i, c := range f.cols {
		names = append(names, c.name)
		v := fmt.Sprintf("cast($%d::text as %s)", i+1, c.typ)
		if c.def != "" {
			v = fmt.Sprintf("coalesce(%s, %s)", v, c.def)
		}
		vals = append(vals, v)
	}
	names = append(names, "import_id")
	vals = append(vals, fmt.Sprintf("$%d", len(f.cols)+1))
	return "insert into " + f.table + " (" + strings.Join(names, ", ") + ") values (" + strings.Join(vals, ", ") + ")"
}
