package research

import (
	"encoding/json"
	"testing"
)

func TestAskLineSaysHowLong(t *testing.T) {
	var l askList
	raw := `{"asks":[
		{"id":"a1","question":"Q?","status":"queued","created_at":"2026-12-08T18:13:00Z"},
		{"id":"a2","question":"Q?","status":"queued","created_at":"2026-12-08T18:13:00Z","held":"Waiting for an AI service.","retry_at":"2026-12-08T18:15:00Z"},
		{"id":"a3","question":"Q?","status":"queued","created_at":"2026-12-08T18:13:00Z","held":"Mandate has answered all the questions it can today, so it waits until 00:00 UTC."},
		{"id":"a5","question":"Q?","status":"queued","created_at":"2026-12-08T18:13:00Z","held":"Parked after 3 tries: waiting for an AI service."},
		{"id":"a4","question":"Q?","status":"done","created_at":"2026-12-08T18:13:00Z","answer":{"answer":"A."}}]}`
	if err := json.Unmarshal([]byte(raw), &l); err != nil {
		t.Fatal(err)
	}
	got := mapAsks(l)
	want := []string{
		AskWorkingLine,
		"Mandate was busy, so it tries again at 18:15 UTC.",
		"Mandate has answered all the questions it can today, so it waits until 00:00 UTC.",
		AskBusyLine,
		"",
	}
	for i, w := range want {
		if got[i].Line != w {
			t.Errorf("%s: %q, want %q", got[i].ID, got[i].Line, w)
		}
	}
	if got[1].RetryAt == nil || got[0].RetryAt != nil {
		t.Errorf("retry_at: %v %v", got[0].RetryAt, got[1].RetryAt)
	}
}
