package api

import (
	"context"
	"testing"
)

// The status answer says whether new notes and new research can start,
// with the line to print in place of the action when they cannot.
func TestStatusSaysWhatCanStart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if code, out := f.do("GET", "/api/status", "", nil, false); code != 200 || out["notes_open"] != true || out["research_open"] != true ||
		out["notes_line"] != nil || out["research_line"] != nil {
		t.Fatalf("open: %d %v", code, out)
	}
	if _, err := f.pool.Exec(ctx, `insert into public.settings (key, value) values ('pause_notes', 'true'::jsonb)
		on conflict (key) do update set value = excluded.value`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(ctx, `delete from public.settings where key = 'pause_notes'`) })
	if code, out := f.do("GET", "/api/status", "", nil, false); code != 200 || out["notes_open"] != false || out["research_open"] != false ||
		out["notes_line"] != NotesPausedLine || out["research_line"] != ResearchPausedLine {
		t.Fatalf("paused: %d %v", code, out)
	}
}
