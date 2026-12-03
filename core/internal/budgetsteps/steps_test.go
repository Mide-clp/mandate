package budgetsteps

import (
	"strings"
	"testing"
	"time"
)

var lim = Limits{DailyUSD: 10, CallMaxUSD: 1}

func TestStepOf(t *testing.T) {
	cases := []struct {
		spent float64
		l     Limits
		want  Step
	}{
		{0, lim, Normal},
		{8.99, lim, Normal},
		{9, lim, Slow},
		{9.69, lim, Slow},
		{9.7, lim, WakeOnly},
		{9.99, lim, WakeOnly},
		{10, lim, Off},
		{12, lim, Off},
		{0, Limits{}, Off},
		{9.2, Limits{DailyUSD: 10, SlowPct: 95, WakeOnlyPct: 92}, Slow}, // inverted falls back
		{9.6, Limits{DailyUSD: 10, SlowPct: 95, WakeOnlyPct: 98}, Slow},
	}
	for _, c := range cases {
		if got := StepOf(c.spent, c.l); got != c.want {
			t.Errorf("spent %.2f: %s, want %s", c.spent, got, c.want)
		}
	}
}

func TestEffectsOf(t *testing.T) {
	day := 24 * time.Hour
	cases := []struct {
		s                           Step
		interval                    time.Duration
		sched, wakes, closer, calls bool
	}{
		{Normal, day, true, true, true, true},
		{Slow, 2 * day, true, true, false, true},
		{WakeOnly, 2 * day, false, true, false, true},
		{Off, 2 * day, false, false, false, false},
		{"unknown", 2 * day, false, false, false, false},
	}
	for _, c := range cases {
		e := EffectsOf(c.s, 0)
		if e.Interval != c.interval || e.Scheduled != c.sched || e.Wakes != c.wakes || e.LookCloser != c.closer || e.Calls != c.calls {
			t.Errorf("%s: %+v", c.s, e)
		}
	}
	if Worse(Slow, Normal) != Slow || Worse(Slow, Off) != Off {
		t.Error("Worse")
	}
}

func TestSentence(t *testing.T) {
	cases := map[Step]string{
		Normal:   "Closer looks run on their usual schedule.",
		Slow:     "90% of the daily AI budget is spent, so closer looks run at half their usual pace and go no deeper.",
		WakeOnly: "97% of the daily AI budget is spent, so a closer look runs only when something in the treasury changes.",
		Off:      "The daily AI budget is spent, so no closer look runs until 00:00 UTC.",
	}
	for s, want := range cases {
		if got := Sentence(s, lim); got != want {
			t.Errorf("%s: %q", s, got)
		}
	}
}

func TestReserve(t *testing.T) {
	cases := []struct {
		name   string
		spent  float64
		r      Request
		ok     bool
		step   Step
		reason string
	}{
		{"normal review", 1, Request{CallReview, Scheduled, 0.2}, true, Normal, ""},
		{"crossing into slow reports slow", 8.9, Request{CallReview, Scheduled, 0.2}, true, Slow, ""},
		{"slow allows a scheduled review", 9.1, Request{CallReview, Scheduled, 0.1}, true, Slow, ""},
		{"slow refuses look closer", 9.1, Request{CallLookCloser, "", 0.1}, false, Slow, "go no deeper"},
		{"wake only refuses a scheduled review", 9.8, Request{CallReview, Scheduled, 0.05}, false, WakeOnly, "runs only when something in the treasury changes"},
		{"wake only allows a wake review", 9.8, Request{CallReview, Wake, 0.05}, true, WakeOnly, ""},
		{"wake only refuses a draft", 9.8, Request{CallDraft, "", 0.05}, false, WakeOnly, "Suggested rules wait"},
		{"wake only allows an investigation", 9.8, Request{CallInvestigation, "", 0.05}, true, WakeOnly, ""},
		{"off refuses everything", 10, Request{CallReview, Wake, 0.01}, false, Off, "budget is spent"},
		{"over the line refuses and reads off", 9.8, Request{CallReview, Wake, 0.5}, false, Off, "over the $10.00 daily budget"},
		{"over call max", 1, Request{CallReview, Scheduled, 1.5}, false, Normal, "allowed for one piece of work"},
		{"case may not reach slow", 8.5, Request{CallCase, "", 0.6}, false, Normal, "practice run"},
		{"case under slow", 5, Request{CallCase, "", 0.6}, true, Normal, ""},
		{"unknown call", 1, Request{"chat", "", 0.1}, false, Normal, "not one Mandate makes"},
		{"negative estimate", 1, Request{CallReview, Scheduled, -1}, false, Normal, "not a number"},
	}
	for _, c := range cases {
		got := Reserve(c.spent, lim, c.r)
		if got.Allowed != c.ok || got.Step != c.step || !strings.Contains(got.Reason, c.reason) {
			t.Errorf("%s: %+v", c.name, got)
		}
		if c.ok && got.ReservedUSD != c.r.ProjectedUSD {
			t.Errorf("%s: reserved %v", c.name, got.ReservedUSD)
		}
		for _, w := range []string{"error", "alert", " I "} {
			if strings.Contains(got.Reason, w) {
				t.Errorf("%s: reason uses %q", c.name, w)
			}
		}
	}
}
