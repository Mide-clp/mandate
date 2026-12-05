package queue

import (
	"strings"
	"testing"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

// The 13 Oct morning in fictional names: six signed-off deep dives wait
// because DeepSeek reached its own cap and Anthropic is off. The queue holds
// them like a paused stage and says why in plain words, keeping the raw
// reason for the detail.
func TestServiceHeldRows(t *testing.T) {
	raw := "waiting: agent_research: deepseek/deepseek-flash: service over its own cap; anthropic/claude-haiku-5-5: turned off by you"
	in := evening()
	in.Queued = nil
	for i := 0; i < 6; i++ {
		in.Queued = append(in.Queued, Job{ID: "dd" + string(rune('a'+i)), Kind: "research", Subject: "Example Coin", Priority: PriorityYou, QueuedBy: ByYou,
			Status: "queued", CreatedAt: at(-60 + i), NotBefore: ptr(at(10)), Error: raw})
	}
	in.Queued = append(in.Queued, Job{ID: "sc", Kind: "scout", Subject: "Free Coin", Priority: 1, Status: "queued", CreatedAt: at(-5)})
	in.Env.Services = map[string]controls.Block{"research": {Kind: "research", Stage: "research", Capped: []string{"deepseek"}, Off: []string{"anthropic"},
		Pill: "DeepSeek's cap is reached and Anthropic is off", Until: "00:00 UTC (1:00 pm NZ)",
		Sentence: "Waiting for an AI service: DeepSeek reached its own $2.00 cap for today and Anthropic is turned off. It starts at 00:00 UTC (1:00 pm NZ), or when you raise the cap or turn Anthropic on."}}
	b := Build(in)
	if len(b.Next) != 1 || b.Next[0].ID != "sc" {
		t.Fatalf("only the scout is due: %+v", b.Next)
	}
	if len(b.Waiting) != 6 {
		t.Fatalf("waiting %d", len(b.Waiting))
	}
	w := b.Waiting[0]
	if !w.Held || !w.Service || w.Stage != "Deep research" || w.Raw != raw || w.Until != "00:00 UTC (1:00 pm NZ)" {
		t.Fatalf("row %+v", w)
	}
	if w.Reason != "Waiting for an AI service: DeepSeek's cap is reached and Anthropic is off" || !strings.HasPrefix(w.Sentence, "Waiting for an AI service: DeepSeek reached its own $2.00 cap for today") {
		t.Fatalf("words %q / %q", w.Reason, w.Sentence)
	}
	if b.ServiceWait != "6 deep dives wait for an AI service: DeepSeek's cap is reached and Anthropic is off." {
		t.Fatalf("service wait %q", b.ServiceWait)
	}
}

// A raw over-cap reason in plain words, and resolved once the cap is raised.
func TestReadWaitOverCap(t *testing.T) {
	raw := "waiting: agent_research: deepseek/deepseek-flash: service over its own cap; anthropic/claude-haiku-5-5: turned off by you"
	now := map[string]Provider{"deepseek": {ID: "deepseek", Enabled: true, Usable: true, OverCap: true, CapWords: "its own $2.00 cap for today"}, "anthropic": {ID: "anthropic"}}
	w := ReadWait(raw, now)
	if w.Reason != "DeepSeek reached its own $2.00 cap for today and Anthropic is turned off in Settings" || w.Resolved {
		t.Fatalf("%q %v", w.Reason, w.Resolved)
	}
	raised := map[string]Provider{"deepseek": {ID: "deepseek", Enabled: true, Usable: true}, "anthropic": {ID: "anthropic"}}
	w = ReadWait(raw, raised)
	if !w.Resolved || w.Reason != "DeepSeek was at its own cap (it has room now) and Anthropic was turned off in Settings" {
		t.Fatalf("%q %v", w.Reason, w.Resolved)
	}
}

func TestServiceWaitSentence(t *testing.T) {
	bl := map[string]controls.Block{"research": {Pill: "DeepSeek's cap is reached"}, "synthesis": {Pill: "Gemini is off"}}
	if got := ServiceWaitSentence(map[string]int{"research": 1}, bl); got != "1 deep dive waits for an AI service: DeepSeek's cap is reached." {
		t.Fatal(got)
	}
	if got := ServiceWaitSentence(map[string]int{"research": 2, "synthesis": 3}, bl); got != "3 final reviews and 2 deep dives wait for an AI service: Gemini is off." {
		t.Fatal(got)
	}
	if ServiceWaitSentence(nil, bl) != "" {
		t.Fatal("nothing waits")
	}
}
