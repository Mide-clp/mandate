package narrate

import (
	"testing"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/events"
)

// The sign-off and pause rows (migration 0032), as the tape prints them.
func TestSignoffAndPauseRows(t *testing.T) {
	ts := "2026-10-12T14:02:00Z"
	cases := []struct {
		name string
		ev   Event
		want string
	}{
		{"waits", ev(events.Gated, "Scout", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "priority": 2.0, "cost_usd": 0.84, "signoff": "waiting"}),
			"$PEPE waits for research approval (screen rating high, about $0.84 to research) · 14:02"},
		{"waits typical", ev(events.Gated, "Scout", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "priority": 2.0, "cost_usd": 0.132, "cost_max_usd": 0.84, "cost_typical": true, "signoff": "waiting"}),
			"$PEPE waits for research approval (screen rating high, usually about $0.13 to research, at most $0.84) · 14:02"},
		{"waits unpriced", ev(events.Gated, "Scout", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "priority": 3.0, "signoff": "waiting"}),
			"$PEPE waits for research approval (screen rating very high) · 14:02"},
		{"approved", ev(events.Approved, "You", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "cost_usd": 0.84, "signoff": "approved"}),
			"You approved a deep dive on $PEPE (about $0.84, queued first) · 14:02"},
		{"rejected", ev(events.Rejected, "You", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "signoff": "rejected"}),
			"You turned down a deep dive on $PEPE (stays listed as passed) · 14:02"},
		{"reopened", ev(events.Gated, "You", "candidate", "c1", ts, map[string]any{"subject": "$PEPE", "signoff": "reopened"}),
			"You sent $PEPE back to wait for research approval · 14:02"},
		{"paused", ev(events.Paused, "You", "controls", "research", ts, map[string]any{"stage": "research", "label": "Deep research", "queued": 3.0, "behind": "3 deep research jobs queued"}),
			"You paused Deep research (running sessions finish; 3 deep research jobs queued wait) · 14:02"},
		{"paused find", ev(events.Paused, "You", "controls", "find", ts, map[string]any{"stage": "find", "label": "Find new"}),
			"You paused Find new (no data source is checked) · 14:02"},
		{"paused all", ev(events.Paused, "You", "controls", "all", ts, map[string]any{"stage": "all", "label": "Everything", "queued": 0.0}),
			"You paused everything (running sessions finish) · 14:02"},
		{"budget held", ev(events.Paused, "Budget", "controls", "scout", ts, map[string]any{"stage": "scout", "label": "Scouting", "reason": "budget",
			"budget_usd": 0.1, "spent_usd": 0.1004, "resets_at": "2026-10-13T00:00:00Z"}),
			"Budget held Scouting (reached its $0.10 for today; waits until 00:00 UTC (1:00 pm NZ)) · 14:02"},
		{"moved after a cap", ev(events.Switched, "Budget", "controls", "research", ts, map[string]any{"stage": "research", "label": "Deep research",
			"reason": "cap", "from": []any{"deepseek"}, "from_names": []any{"DeepSeek"}, "off": []any{"anthropic"}, "to": "google",
			"to_model_name": "Gemini 3.8 Flash", "auto": true}),
			"Budget moved Deep research to Gemini 3.8 Flash (DeepSeek reached its cap; Anthropic is off) · 14:02"},
		{"moved within the list", ev(events.Switched, "", "controls", "scout", ts, map[string]any{"stage": "scout", "label": "Scouting",
			"from_names": []any{"DeepSeek"}, "to": "google", "to_model_name": "Gemini 3.8 Flash"}),
			"Budget moved Scouting to Gemini 3.8 Flash (DeepSeek reached its cap) · 14:02"},
		{"budget stopped", ev(events.Paused, "Budget", "controls", "research", ts, map[string]any{"stage": "research", "label": "Deep research", "reason": "budget",
			"budget_usd": 1.7, "spent_usd": 2.06, "resets_at": "2026-10-13T00:00:00Z", "stopped": true}),
			"Budget paused Deep research (reached its $1.70 for today; resume it in Controls) · 14:02"},
		{"resumed", ev(events.Resumed, "You", "controls", "research", ts, map[string]any{"stage": "research", "label": "Deep research", "queued": 3.0, "behind": "3 deep research jobs queued"}),
			"You resumed Deep research (3 deep research jobs queued can start) · 14:02"},
	}
	for _, c := range cases {
		if got := Render(c.ev).Text(); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// A section resumed from Controls is not Mandate resumed: the budget
// row Budget opened stays open.
func TestControlsResumeLeavesTheBudgetRowOpen(t *testing.T) {
	rows := RenderAll([]Event{
		ev(events.Stopped, "Budget", "settings", "kill_switch", "2026-10-12T13:00:00Z", map[string]any{"cap_usd": 10.0, "spent_usd": 10.04}),
		ev(events.Resumed, "You", "controls", "research", "2026-10-12T13:30:00Z", map[string]any{"stage": "research", "label": "Deep research"}),
	})
	open := OpenNeeds(rows, time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC))
	if len(open) != 1 || open[0].Kind != "budget" {
		t.Fatalf("open %+v", open)
	}
}

func TestMoneyHasTwoDecimals(t *testing.T) {
	for in, want := range map[float64]string{0.132: "$0.13", 0.84: "$0.84", 2.5: "$2.50", 0.0042: "$0.004"} {
		if got := Money(in); got != want {
			t.Errorf("Money(%v) = %q, want %q", in, got, want)
		}
	}
}
