package api

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/mide-clp/mandate/internal/messages"
)

func TestMessagesRoutes(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	for i, st := range []string{"queued", "waiting", "waiting", "running", "held"} {
		if _, err := f.s.FireMessage(ctx, f.teamA.ID, messages.Investigation, "run:7", st, "Investigation 7 is "+st+".", now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	a := f.session(walletA)
	code, out := f.do("GET", "/api/messages", "", a, false)
	list, _ := out["messages"].([]any)
	if code != 200 || len(list) != 2 || out["unread"] != float64(2) {
		t.Fatalf("list: %d %v", code, out)
	}
	first, _ := list[0].(map[string]any)
	if first["sentence"] != "Investigation 7 is held." || first["link"] != "/investigations/7" {
		t.Fatalf("newest first: %v", first)
	}
	// Team B and the scenario's team see none of team A's messages.
	if _, out := f.do("GET", "/api/messages", "", f.session(walletB), false); out["unread"] != float64(0) {
		t.Fatalf("team B: %v", out)
	}
	if _, out := f.do("GET", "/api/messages?team="+strconv.FormatInt(f.team.ID, 10), "", nil, true); out["unread"] != float64(0) {
		t.Fatalf("scenario team: %v", out)
	}
	// Marking read needs a member.
	if code, _ := f.do("POST", "/api/messages/read", "", nil, false); code != 401 {
		t.Fatalf("anonymous mark read: %d", code)
	}
	id := strconv.FormatInt(int64(first["id"].(float64)), 10)
	code, out = f.do("POST", "/api/messages/read", `{"ids":[`+id+`]}`, a, false)
	if code != 200 || out["marked"] != float64(1) || out["unread"] != float64(1) {
		t.Fatalf("mark one: %d %v", code, out)
	}
	code, out = f.do("POST", "/api/messages/read", "", a, false)
	if code != 200 || out["marked"] != float64(1) || out["unread"] != float64(0) {
		t.Fatalf("mark all: %d %v", code, out)
	}
	if code, _ := f.do("POST", "/api/messages/read", `{"ids":"x"}`, a, false); code != 400 {
		t.Fatalf("bad body: %d", code)
	}
}
