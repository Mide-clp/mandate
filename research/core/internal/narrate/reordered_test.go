package narrate

import (
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// The queue page's rows (api/queue.go): Move to front and its Undo, and Undo
// of a cancel, read as plain sentences on the tape.
func TestReorderedSentences(t *testing.T) {
	at := time.Date(2026, 10, 11, 20, 10, 0, 0, time.UTC)
	ev := func(action, place string) Event {
		return Event{TS: at, Actor: events.ActorYou, Verb: events.Reordered, Entity: "job", EntityID: "8a6f2c1e-0000-0000-0000-000000000000",
			Payload: map[string]any{"subject": "Example Near Dex", "what": "the final review", "action": action, "place": place}}
	}
	cases := map[string]string{
		"front":    "You moved the final review on Example Near Dex to the front of the queue",
		"back":     "You put the final review on Example Near Dex back where it was in the queue",
		"restored": "You put the final review on Example Near Dex back in the queue",
	}
	for action, want := range cases {
		r := Render(ev(action, "was 4th in line, now next in line"))
		if !strings.HasPrefix(r.Sentence, want) {
			t.Errorf("%s: %q", action, r.Sentence)
		}
		if strings.ContainsAny(r.Sentence, "\u2014\u2013") {
			t.Errorf("%s: a dash in %q", action, r.Sentence)
		}
	}
	if r := Render(ev("front", "was 4th in line, now next in line")); !strings.Contains(r.Sentence, "was 4th in line, now next in line") {
		t.Errorf("the place is the outcome: %q", r.Sentence)
	}
	if Surface[events.Reordered] != "moved" || Priority[events.Reordered] {
		t.Error("reordered reads as moved and stays off the Priority tab")
	}
}
