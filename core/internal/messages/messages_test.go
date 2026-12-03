package messages

import (
	"strings"
	"testing"
	"time"
)

func TestTenBreachedChecksSendOneMessage(t *testing.T) {
	rule := Rules[ClauseState]
	var st *State
	t0 := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	states := []string{"holding", "tripping", "tripping"}
	for i := 0; i < 10; i++ {
		states = append(states, "breached")
	}
	sent := 0
	for i, s := range states {
		now := t0.Add(time.Duration(i) * time.Hour)
		f := Decide(rule, Observation{Kind: ClauseState, Ref: "line:largest", State: s, Text: "Read 52%."}, st, now)
		if f.ShouldFire {
			sent++
		}
		next := Apply(st, f, now)
		st = &next
	}
	if sent != 1 {
		t.Fatalf("sent %d messages, want 1", sent)
	}
}

func TestDecide(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * time.Minute)
	cases := []struct {
		name   string
		rule   Rule
		state  string
		prev   *State
		fire   bool
		change bool
	}{
		{"first breach fires", Rules[ClauseState], "breached", nil, true, true},
		{"holding is quiet", Rules[ClauseState], "holding", &State{LastState: "breached"}, false, true},
		{"cooldown holds a flap", Rules[ClauseState], "breached", &State{LastState: "holding", LastFiredAt: &recent}, false, true},
		{"proposal filed fires", Rules[ProposalState], "filed", &State{LastState: "drafted"}, true, true},
		{"proposal executed after approved fires", Rules[ProposalState], "executed", &State{LastState: "approved", LastFiredAt: &recent}, true, true},
		{"drafted is quiet", Rules[ProposalState], "drafted", nil, false, true},
		{"investigation waiting fires", Rules[Investigation], "waiting", &State{LastState: "queued"}, true, true},
		{"investigation running is quiet", Rules[Investigation], "running", &State{LastState: "waiting"}, false, true},
		{"same state never fires", Rules[Investigation], "held", &State{LastState: "held"}, false, false},
	}
	for _, c := range cases {
		f := Decide(c.rule, Observation{Kind: c.rule.Kind, Ref: "x:1", State: c.state}, c.prev, now)
		if f.ShouldFire != c.fire || f.StateChange != c.change {
			t.Errorf("%s: fire %v change %v", c.name, f.ShouldFire, f.StateChange)
		}
	}
}

func TestMessageOf(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		obs  Observation
		prev *State
		ok   bool
		link string
	}{
		{"breach opens the line", Observation{Kind: ClauseState, Ref: "line:2", State: "breached", Text: " Read 52%. "}, nil, true, "/policy#line-2"},
		{"filed opens the proposal", Observation{Kind: ProposalState, Ref: "proposal:12", State: "filed", Text: "Filed."}, &State{LastState: "drafted"}, true, "/proposals/12"},
		{"waiting opens the investigation", Observation{Kind: Investigation, Ref: "run:27", State: "waiting", Text: "Waiting."}, nil, true, "/investigations/27"},
		{"unknown ref has no link", Observation{Kind: Investigation, Ref: "other", State: "held", Text: "Held."}, nil, true, ""},
		{"quiet state writes nothing", Observation{Kind: ClauseState, Ref: "line:2", State: "holding"}, nil, false, ""},
	}
	for _, c := range cases {
		m, ok := MessageOf(Decide(Rules[c.obs.Kind], c.obs, c.prev, now))
		if ok != c.ok || m.Link != c.link {
			t.Errorf("%s: ok %v link %q", c.name, ok, m.Link)
		}
		if ok && (m.Sentence != strings.TrimSpace(c.obs.Text) || m.Ref != c.obs.Ref || m.Kind != c.obs.Kind) {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
	if Link("line:1/../x") != "" {
		t.Error("a ref with a path separator must not become a link")
	}
}
