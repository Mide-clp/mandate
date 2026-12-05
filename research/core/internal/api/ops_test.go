package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadBackupStatus(t *testing.T) {
	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	path := filepath.Join(dir, "status.json")

	if st := ReadBackupStatus(path, now); st.Present || !st.Stale {
		t.Fatalf("missing file: %+v", st)
	}
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"ok":true,"finished_at":"2026-10-11T02:00:05Z","dump_file":"mandate-20261011T020000Z.dump","dump_bytes":2048,"workspace_bytes":4096,"total_bytes":6144,"kept":14}`)
	st := ReadBackupStatus(path, now)
	if !st.Present || !st.OK || st.Stale || st.AgeSeconds == nil || *st.AgeSeconds != 35995 || st.TotalBytes != 6144 {
		t.Fatalf("fresh backup: %+v", st)
	}
	if st := ReadBackupStatus(path, now.Add(48*time.Hour)); !st.Stale {
		t.Fatalf("two days old should be stale: %+v", st)
	}
	write(`{"ok":false,"finished_at":"2026-10-11T02:00:05Z","error":"pg_dump failed"}`)
	if st := ReadBackupStatus(path, now); !st.Stale || st.Error != "pg_dump failed" {
		t.Fatalf("failed backup: %+v", st)
	}
	write(`not json`)
	if st := ReadBackupStatus(path, now); st.Present || !st.Stale || st.Note == "" {
		t.Fatalf("garbage: %+v", st)
	}
}
