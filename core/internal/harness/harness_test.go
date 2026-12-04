package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	pmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/mandate/internal/store"
)

func freshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("MANDATE_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `drop schema if exists mandate cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MigrateWith(ctx, pool, db.Options{}, pmig.Folder, store.Folder); err != nil {
		t.Fatal(err)
	}
	return pool
}

// Synthetic rows only: made-up ids, names and claims, shaped like the
// harness's psql CSV export (empty unquoted fields are null).
const (
	subA = "aaaaaaaa-0000-0000-0000-000000000001"
	subB = "aaaaaaaa-0000-0000-0000-000000000002"
	repA = "bbbbbbbb-0000-0000-0000-000000000001"
	repB = "bbbbbbbb-0000-0000-0000-000000000002"
	repX = "bbbbbbbb-0000-0000-0000-000000000009"
	thA  = "cccccccc-0000-0000-0000-000000000001"
)

var synthetic = map[string]string{
	"subjects.csv": "id,kind,chain,identifier,name,symbol\n" +
		subA + ",coin,,example-coin,Example Coin,EXC\n" +
		subB + ",token,base,0xexampletoken,Example Token,EXT\n" +
		excluded + ",token,solana,fixture,Fixture,FIX\n",
	"reports.csv": "id,subject_id,created_at,summary,thesis,counter_thesis,confidence,unknowns,risks,direction,horizon_days,score_total,score_version\n" +
		repA + "," + subA + `,2026-10-09 00:18:52.775751+00,"A summary, with a comma",For,Against,0.650,"[""u1""]","[{""risk"":""r1""}]",undervalued,30,61.5,v3` + "\n" +
		repB + "," + subB + ",2026-11-22 22:03:23+00,Another,,,,,,neutral,7,,\n" +
		repX + "," + excluded + ",2026-11-01 00:00:00+00,Fixture,,,,,,neutral,7,,\n",
	"retro_outcomes.csv": "id,report_id,horizon_days,benchmark,excess_return_pct,sources_alive,risks_total,direction_correct,graded_at,risk_grades,price_days,unknown_new_column\n" +
		"1," + repA + ",7,bitcoin,12.5,3,1,t,2026-10-16 00:50:00+00,,7,x\n" +
		"2," + repA + ",30,bitcoin,-4,3,1,f,2026-11-08 00:50:00+00,,30,x\n" +
		"3," + repB + ",7,bitcoin,1,0,0,t,2026-11-29 00:50:00+00,,7,x\n" +
		"4," + repB + ",30,bitcoin,,0,0,,2026-12-04 00:50:00+00,,0,x\n" +
		"5," + repX + ",7,bitcoin,0,0,0,t,2026-11-08 00:50:00+00,,7,x\n",
	"evidence.csv": "id,subject_id,claim,source_url,retrieved_at,reliability\n" +
		"10," + subA + ",A claim,https://example.com/a,2026-10-08T12:00:00Z,high\n",
	"thesis.csv": "id,subject_id,report_id,version,status,stance,headline,body,created_at\n" +
		thA + "," + subA + "," + repA + ",1,active,long,A headline,A body,2026-10-09 01:00:00+00\n",
	"thesis_predicate.csv": "id,thesis_id,predicate_id,kind,claim,spec,severity,state,trip_count,first_trip_at,last_checked_at,last_value,legacy_id\n" +
		"20," + thA + `,p1,hard,Volume holds,"{""metric"":""volume""}",fatal,holding,,,2026-12-03 21:30:28+00,1.2,` + "\n",
	"thesis_event.csv": "id,thesis_id,predicate_id,kind,detail,created_at,legacy_id\n" +
		"30," + thA + ",p1,trip,,2026-11-01 00:00:00+00,\n",
}

func writeFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "harness-2026-12-04")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func count(t *testing.T, pool *pgxpool.Pool, q string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Loads every file, records each SHA-256, drops the excluded test subject,
// and a second load with the same files changes nothing.
func TestLoadIdempotent(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	root := writeFolder(t, synthetic)

	rs, err := LoadAll(ctx, pool, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != len(files) {
		t.Fatalf("results %d, want %d", len(rs), len(files))
	}
	want := map[string]int{"subjects.csv": 2, "reports.csv": 2, "retro_outcomes.csv": 5, "evidence.csv": 1,
		"thesis.csv": 1, "thesis_predicate.csv": 1, "thesis_event.csv": 1}
	for _, r := range rs {
		if !r.Loaded || r.Rows != want[r.File] || len(r.SHA256) != 64 {
			t.Fatalf("%s: %+v, want %d rows loaded", r.File, r, want[r.File])
		}
	}
	if n := count(t, pool, `select count(*) from mandate.harness_subject where id = '`+excluded+`'`); n != 0 {
		t.Fatal("the excluded subject was loaded")
	}
	if n := count(t, pool, `select count(*) from mandate.imports`); n != len(files) {
		t.Fatalf("imports %d", n)
	}
	// Every row says who made it and by when.
	if n := count(t, pool, `select count(*) from mandate.harness_report where made_by = 'harness' and made_before = '`+MadeBefore+`'`); n != 2 {
		t.Fatalf("labelled reports %d", n)
	}
	var summary string
	var unknowns []string
	if err := pool.QueryRow(ctx, `select summary, unknowns from mandate.harness_report where id = $1`, repA).Scan(&summary, &unknowns); err != nil {
		t.Fatal(err)
	}
	if summary != "A summary, with a comma" || len(unknowns) != 1 {
		t.Fatalf("report read back %q %v", summary, unknowns)
	}
	if n := count(t, pool, `select trip_count from mandate.harness_condition`); n != 0 {
		t.Fatal("an empty trip count should be 0")
	}

	again, err := LoadAll(ctx, pool, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range again {
		if r.Loaded || r.Skipped != "already loaded" {
			t.Fatalf("second load of %s: %+v", r.File, r)
		}
	}
	if n := count(t, pool, `select count(*) from mandate.imports`); n != len(files) {
		t.Fatalf("imports after reload %d", n)
	}
}

// A changed file (new SHA-256) replaces its table's rows; the others stay.
func TestLoadChangedFileReplaces(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	root := writeFolder(t, synthetic)
	if _, err := LoadAll(ctx, pool, root); err != nil {
		t.Fatal(err)
	}
	changed := synthetic["evidence.csv"] + "11," + subB + ",Another claim,,,\n"
	if err := os.WriteFile(filepath.Join(root, "harness-2026-12-04", "evidence.csv"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	rs, err := LoadAll(ctx, pool, root)
	if err != nil {
		t.Fatal(err)
	}
	loaded := 0
	for _, r := range rs {
		if r.Loaded {
			loaded++
			if r.File != "evidence.csv" || r.Rows != 2 {
				t.Fatalf("reloaded %+v", r)
			}
		}
	}
	if loaded != 1 {
		t.Fatalf("%d files reloaded, want 1", loaded)
	}
	if n := count(t, pool, `select count(*) from mandate.harness_evidence`); n != 2 {
		t.Fatalf("evidence %d", n)
	}
}

// A file missing a required column loads nothing for that file.
func TestLoadRefusesMissingColumn(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	bad := map[string]string{"subjects.csv": "id,chain\n" + subA + ",\n"}
	_, err := LoadAll(ctx, pool, writeFolder(t, bad))
	if err == nil || !strings.Contains(err.Error(), "kind") {
		t.Fatalf("want a missing kind column, got %v", err)
	}
	if n := count(t, pool, `select count(*) from mandate.imports`); n != 0 {
		t.Fatal("a refused file was recorded")
	}
}

// A report dated on or after 1 December cannot be stored as made before it.
func TestLoadRefusesLateReport(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	late := map[string]string{"reports.csv": "id,subject_id,created_at\n" + repA + "," + subA + ",2026-12-02 00:00:00+00\n"}
	if _, err := LoadAll(ctx, pool, writeFolder(t, late)); err == nil {
		t.Fatal("a report made after 1 December was loaded")
	}
}

// The figures come from the rows: right out of graded, and out of judged.
func TestFigures(t *testing.T) {
	pool := freshPool(t)
	ctx := context.Background()
	if _, err := LoadAll(ctx, pool, writeFolder(t, synthetic)); err != nil {
		t.Fatal(err)
	}
	fs, err := Figures(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	// 7 days: repA right, repB right (repX is the excluded subject's).
	// 30 days: repA wrong, repB with no verdict.
	if fs[0] != (Horizon{Days: 7, Right: 2, Graded: 2, Judged: 2}) || fs[1] != (Horizon{Days: 30, Right: 0, Graded: 2, Judged: 1}) {
		t.Fatalf("figures %+v", fs)
	}
}

func TestLoadAllMissingRoot(t *testing.T) {
	rs, err := LoadAll(context.Background(), nil, filepath.Join(t.TempDir(), "none"))
	if err != nil || rs != nil {
		t.Fatalf("%v %v", rs, err)
	}
}
