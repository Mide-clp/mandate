package queue

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 10, 11, 20, 8, 0, 0, time.UTC)

func at(min int) time.Time       { return t0.Add(time.Duration(min) * time.Minute) }
func ptr(t time.Time) *time.Time { return &t }

// The operator's evening of 11 Oct, in fictional names: a deep dive running
// for 10 minutes, two older Mandate deep dives, the operator's final review
// queued again at 19:48, and 55 quick screens at priority 1, some still
// carrying the reason they waited for before DeepSeek was switched back on.
func evening() Input {
	in := Input{
		Now:       t0,
		Providers: map[string]Provider{"deepseek": {ID: "deepseek", Enabled: true, Usable: true}, "anthropic": {ID: "anthropic"}, "google": {ID: "google", Enabled: true}},
		Durations: map[string]Typical{"research": {Kind: "research", Seconds: 900, Samples: 20}, "scout": {Kind: "scout", Seconds: 60, Samples: 20},
			"synthesis": {Kind: "synthesis", Seconds: 120, Samples: 1}},
		Env: Env{Lanes: 1},
		Running: []Job{{ID: "run-1", Kind: "research", Subject: "Example Dex", SubjectID: "s1", BundleID: "b1", RunID: "r1", Priority: 2, Status: "running",
			CreatedAt: at(-120), StartedAt: ptr(at(-10)), Role: "onchain", Model: "DeepSeek V4 Pro", CostUSD: "0.0123",
			Steps: []Step{{Key: "project", State: "done"}, {Key: "onchain", State: "running"}}}},
		Queued: []Job{
			{ID: "dd-old", Kind: "research", Subject: "Older Coin", Priority: 2, Status: "queued", CreatedAt: at(-175)},
			{ID: "dd-older", Kind: "research", Subject: "Oldest Coin", Priority: 2, Status: "queued", CreatedAt: at(-180)},
			{ID: "mine", Kind: "synthesis", Subject: "Example Near Dex", BundleID: "b9", Priority: PriorityYou, QueuedBy: ByYou, Trigger: "retry", Status: "queued", CreatedAt: at(-20)},
			{ID: "stale", Kind: "research", Subject: "Stale Reason Coin", Priority: 2, Status: "queued", CreatedAt: at(-60), NotBefore: ptr(at(-5)),
				Error: "waiting: agent_research: every AI in its list is turned off by you"},
			{ID: "later", Kind: "scout", Subject: "Later Coin", Priority: 1, Status: "queued", CreatedAt: at(-600), NotBefore: ptr(at(15)),
				Error: "waiting: classify: deepseek/deepseek-flash: turned off by you; google/gemini-3.8-flash: provider in cooldown"},
			{ID: "held", Kind: "stage", Subject: "Held Step", Priority: 1, Status: "queued", CreatedAt: at(-500), NotBefore: ptr(at(25)),
				Error: "waiting: compile: anthropic/claude: turned off by you"},
			{ID: "mystery", Kind: "mystery", Priority: 9, Status: "queued", CreatedAt: at(-1)},
		},
		Plain: func(raw string) (string, string) { return "Plain: " + raw, "" },
	}
	for i := 0; i < 55; i++ {
		in.Queued = append(in.Queued, Job{ID: "scout-" + Ordinal(i+1), Kind: "scout", Priority: 1, Status: "queued", CreatedAt: at(-1400 + i)})
	}
	return in
}

func TestClaimOrderIsOperatorFirstThenPriorityThenAge(t *testing.T) {
	b := Build(evening())
	var ids []string
	for _, n := range b.Next[:5] {
		ids = append(ids, n.ID)
	}
	want := []string{"mine", "dd-older", "dd-old", "stale", "scout-1st"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("claim order %v, want %v", ids, want)
	}
	for i, n := range b.Next {
		if n.Position != i+1 {
			t.Fatalf("position %d at index %d", n.Position, i)
		}
		if n.ID == "mystery" {
			t.Fatal("a kind the worker does not handle is never in line")
		}
	}
	if b.NextTotal != 59 || b.Counts.Next != 59 || b.WaitTotal != 2 || b.Counts.Running != 1 || b.Counts.Yours != 1 {
		t.Fatalf("counts: next %d/%d waiting %d running %d yours %d", b.NextTotal, b.Counts.Next, b.WaitTotal, b.Counts.Running, b.Counts.Yours)
	}
	if !b.Next[0].YouQueued || b.Next[0].By != "Queued again by you" || !strings.Contains(b.Next[0].Why, "before the desk's own work") {
		t.Fatalf("the operator's row: %+v", b.Next[0].Row)
	}
	if b.Next[0].CanFront {
		t.Fatal("a job already in the operator's lane has no Move to front")
	}
	if !b.Next[1].CanFront {
		t.Fatal("a Mandate job can be moved to the front")
	}
	if !strings.Contains(b.Order.Sentence, "One worker takes one job at a time") || len(b.Order.Rules) == 0 {
		t.Fatalf("order: %+v", b.Order)
	}
}

func TestEstimatesAddUpFromTheRunningJob(t *testing.T) {
	b := Build(evening())
	// the running deep dive usually takes 15 minutes and has run 10: 5 left
	r := b.Running[0]
	if r.ElapsedS != 600 || r.RemainingS == nil || *r.RemainingS != 300 || r.Over {
		t.Fatalf("running: elapsed %d remaining %v over %v", r.ElapsedS, r.RemainingS, r.Over)
	}
	if r.Doing != "Wallet data researcher on DeepSeek V4 Pro" || r.Sentence != "Usually takes about 15 minutes; about 5 minutes left." {
		t.Fatalf("running words: %q / %q", r.Doing, r.Sentence)
	}
	// mine: after the 5 minutes left; the final review has 1 sample, so its default (3 min) stands
	if s := b.Next[0].StartsInS; s == nil || *s != 300 {
		t.Fatalf("first start %v", s)
	}
	if b.Next[0].Place != "Next in line, about 5 minutes" {
		t.Fatalf("place %q", b.Next[0].Place)
	}
	// 4th: 5 + 3 + 15 + 15 = 38 minutes
	if s := b.Next[3].StartsInS; s == nil || *s != 38*60 {
		t.Fatalf("4th start %v", s)
	}
	if b.Next[3].Place != "4th in line, about 40 minutes" {
		t.Fatalf("4th place %q", b.Next[3].Place)
	}
	if b.Head != "1 job running, 59 jobs in line and 2 jobs waiting." {
		t.Fatalf("head %q", b.Head)
	}
	if b.Detail != "Next: final review on Example Near Dex, in about 5 minutes." {
		t.Fatalf("detail %q", b.Detail)
	}
}

func TestOverrunningJobAndTwoLanes(t *testing.T) {
	in := evening()
	in.Running[0].StartedAt = ptr(at(-40))
	b := Build(in)
	if !b.Running[0].Over || b.Running[0].RemainingS != nil || !strings.HasPrefix(b.Running[0].Sentence, "Running longer than usual") {
		t.Fatalf("overrun: %+v", b.Running[0])
	}
	// past its time it is assumed to end soon: a tenth of 15 minutes
	if s := b.Next[0].StartsInS; s == nil || *s != 90 {
		t.Fatalf("start after an overrun %v", s)
	}
	in = evening()
	in.Env.Lanes = 2
	b = Build(in)
	if s := b.Next[0].StartsInS; s == nil || *s != 0 {
		t.Fatalf("a free second lane starts the next job now, got %v", s)
	}
	if b.Next[0].Place != "Next in line, starting shortly" || !strings.HasPrefix(b.Order.Sentence, "2 workers") {
		t.Fatalf("two lanes: %q / %q", b.Next[0].Place, b.Order.Sentence)
	}
}

func TestNothingStartsWhenStoppedSpentOrOff(t *testing.T) {
	for _, env := range []Env{{Stopped: true}, {Budget: "daily"}, {Budget: "monthly"}, {AllOff: true}} {
		in := evening()
		in.Env = env
		b := Build(in)
		if b.Blocked == "" || b.Detail != b.Blocked {
			t.Fatalf("%+v: blocked %q detail %q", env, b.Blocked, b.Detail)
		}
		for _, n := range b.Next {
			if n.StartsInS != nil {
				t.Fatalf("%+v: %s has an estimate while nothing can start", env, n.ID)
			}
			if strings.Contains(n.Place, "about") {
				t.Fatalf("%+v: place %q", env, n.Place)
			}
		}
	}
	in := evening()
	in.Env = Env{AllOff: true}
	in.Queued = append(in.Queued, Job{ID: "pack", Kind: "fact_pack", Priority: 3, QueuedBy: ByYou, Status: "queued", CreatedAt: at(-1)})
	b := Build(in)
	for _, n := range b.Next {
		if n.ID == "pack" && n.StartsInS == nil {
			t.Fatal("a fact refresh calls no AI, so it still gets a start time with every AI service off")
		}
	}
}

func TestStaleWaitingReasons(t *testing.T) {
	b := Build(evening())
	var stale *NextRow
	for i := range b.Next {
		if b.Next[i].ID == "stale" {
			stale = &b.Next[i]
		}
	}
	if stale == nil {
		t.Fatal("a job whose wait is over is in line")
	}
	if stale.WasWaiting != "Was waiting: every AI it can use was turned off in Settings; DeepSeek is on now. Ready now." {
		t.Fatalf("was waiting %q", stale.WasWaiting)
	}
	if len(b.Waiting) != 2 || b.Waiting[0].ID != "later" || b.Waiting[1].ID != "held" {
		t.Fatalf("waiting rows %+v", b.Waiting)
	}
	later := b.Waiting[0]
	if !later.Resolved || later.Reason != "DeepSeek (on now) was turned off in Settings; Gemini was paused after errors" {
		t.Fatalf("later: %v %q", later.Resolved, later.Reason)
	}
	if !strings.Contains(later.Sentence, "so it can run now. It is tried again at 20:23 UTC; Move to front tries it sooner.") {
		t.Fatalf("later sentence %q", later.Sentence)
	}
	held := b.Waiting[1]
	if held.Resolved || held.Reason != "Anthropic is turned off in Settings" || held.Sentence != "Anthropic is turned off in Settings. It is tried again at 20:33 UTC." {
		t.Fatalf("held: %v %q %q", held.Resolved, held.Reason, held.Sentence)
	}
}

func TestReadWait(t *testing.T) {
	off := map[string]Provider{"deepseek": {ID: "deepseek"}, "google": {ID: "google", Enabled: true, Usable: false}}
	cases := []struct {
		raw, reason string
		resolved    bool
		provs       map[string]Provider
	}{
		{"waiting: agent_research: every AI in its list is turned off by you", "Every AI it can use is turned off in Settings", false, off},
		{"waiting: anthropic: turned off by you", "Anthropic is turned off in Settings", false, off},
		{"waiting: classify: google/gemini-3.8-flash: provider in cooldown", "Gemini is paused after errors", false, off},
		{"waiting: classify: google/gemini-3.8-flash: provider in cooldown",
			"Gemini (back now) was paused after errors", true, map[string]Provider{"google": {Enabled: true, Usable: true}}},
		{"waiting: classify: deepseek/x: no key mounted", "DeepSeek has no API key", false, off},
		{"waiting: parked after 36 tries; it runs again when an AI service is released or switched on. Last reason: classify: deepseek/x: turned off by you",
			"Parked after 36 tries: DeepSeek is turned off in Settings", false, off},
		{"waiting: back in the queue after an AI service came back", "Back in the queue after an AI service came back", true, off},
		{"waiting: provider outage", "An AI service was down", false, off},
		{"waiting: something new", "Something new", false, off},
	}
	for _, c := range cases {
		w := ReadWait(c.raw, c.provs)
		if w.Reason != c.reason || w.Resolved != c.resolved {
			t.Errorf("%q: got %q %v, want %q %v", c.raw, w.Reason, w.Resolved, c.reason, c.resolved)
		}
	}
}

func TestRecentRowsAndRetryLinks(t *testing.T) {
	in := evening()
	in.Recent = []Job{
		{ID: "f1", Kind: "research", BundleID: "b7", Status: "failed", Error: "Timed out", CreatedAt: at(-90), StartedAt: ptr(at(-60)), FinishedAt: ptr(at(-30))},
		{ID: "f2", Kind: "scout", RunID: "r7", Status: "failed", Error: "boom", CreatedAt: at(-90), FinishedAt: ptr(at(-31))},
		{ID: "f3", Kind: "fact_pack", Status: "failed", Error: "boom", CreatedAt: at(-90), FinishedAt: ptr(at(-32))},
		{ID: "d1", Kind: "scout", Status: "done", CreatedAt: at(-90), FinishedAt: ptr(at(-33)), SubjectID: "s5"},
		{ID: "c1", Kind: "scout", Status: "cancelled", Error: "cancelled by you before it started", CreatedAt: at(-90), FinishedAt: ptr(at(-34))},
	}
	b := Build(in)
	if b.Counts.Failed != 3 || b.Counts.Done != 1 || b.Counts.Cancelled != 1 {
		t.Fatalf("counts %+v", b.Counts)
	}
	if r := b.Recent[0].Retry; r == nil || r.Target != "bundle" || r.ID != "b7" {
		t.Fatalf("deep dive retry %+v", r)
	}
	if r := b.Recent[1].Retry; r == nil || r.Target != "run" || r.ID != "r7" {
		t.Fatalf("scout retry %+v", r)
	}
	if b.Recent[2].Retry != nil {
		t.Fatal("a fact refresh has no Try this step again")
	}
	if b.Recent[0].Cause != "Plain: Timed out" || *b.Recent[0].TookS != 1800 {
		t.Fatalf("cause %q took %v", b.Recent[0].Cause, b.Recent[0].TookS)
	}
	if b.Recent[3].Links.Asset != "/assets/s5" || b.Recent[4].Cause != "Cancelled by you before it started" {
		t.Fatalf("links %+v cause %q", b.Recent[3].Links, b.Recent[4].Cause)
	}
}

// A job a restart put back in line keeps its place and says so, with no
// "trying again after an error" cause.
func TestInterruptedJobKeepsItsPlace(t *testing.T) {
	in := evening()
	in.Queued = append(in.Queued, Job{ID: "int", Kind: "research", Subject: "Interrupted Coin", Priority: 2, Status: "queued", CreatedAt: at(-178),
		Error: "interrupted by a restart, picked up again"})
	b := Build(in)
	var row *NextRow
	for i := range b.Next {
		if b.Next[i].ID == "int" {
			row = &b.Next[i]
		}
	}
	if row == nil || !row.Interrupted || row.Cause != "" || row.WasWaiting != InterruptedWords+". It keeps its place in line." {
		t.Fatalf("interrupted row %+v", row)
	}
	// created 178 minutes ago, between the 175 and 180 minute deep dives: its old place
	var before, after int
	for _, n := range b.Next {
		switch n.ID {
		case "dd-older":
			before = n.Position
		case "dd-old":
			after = n.Position
		}
	}
	if !(before < row.Position && row.Position < after) {
		t.Fatalf("place %d, want between %d and %d", row.Position, before, after)
	}
	if !IsInterrupted("Interrupted by a restart, picked up again") || IsInterrupted("waiting: x") {
		t.Fatal("IsInterrupted")
	}
}

func TestSpot(t *testing.T) {
	b := Build(evening())
	if s := SpotOf(b, "dd-old"); s == nil || s.State != "next" || s.Position != 3 || s.Ahead != 2 || !strings.HasPrefix(s.Words, "3rd in line, about") {
		t.Fatalf("spot %+v", s)
	}
	if s := SpotOf(b, "run-1"); s == nil || s.State != "running" {
		t.Fatalf("running spot %+v", s)
	}
	if s := SpotOf(b, "held"); s == nil || s.State != "waiting" || s.Words != "Waiting: Anthropic is turned off in Settings; tried again at 20:33 UTC" {
		t.Fatalf("waiting spot %+v", s)
	}
	if SpotOf(b, "nope") != nil {
		t.Fatal("a job not in the queue has no spot")
	}
}

func TestWords(t *testing.T) {
	cases := map[string]string{"1": "1st", "2": "2nd", "3": "3rd", "4": "4th", "11": "11th", "12": "12th", "13": "13th", "21": "21st", "102": "102nd"}
	for n, w := range cases {
		var i int
		for _, c := range n {
			i = i*10 + int(c-'0')
		}
		if Ordinal(i) != w {
			t.Errorf("Ordinal(%d) = %s", i, Ordinal(i))
		}
	}
	durs := map[time.Duration]string{30 * time.Second: "under a minute", 70 * time.Second: "about a minute", 4 * time.Minute: "about 4 minutes",
		28 * time.Minute: "about 30 minutes", 38 * time.Minute: "about 40 minutes", 65 * time.Minute: "about 65 minutes", 2 * time.Hour: "about 2 hours", 150 * time.Minute: "about 2.5 hours"}
	for d, w := range durs {
		if About(d) != w {
			t.Errorf("About(%s) = %q, want %q", d, About(d), w)
		}
	}
	if Word("synthesis", 1) != "final review" || Word("scout", 2) != "quick screens" || Title("predicate_check") != "Thesis rule check" || Word("new_kind", 2) != "new kinds" {
		t.Fatal("job words")
	}
}

// TestWordsMatchTheConsole keeps this map and the console's copy/jobs.ts equal.
func TestWordsMatchTheConsole(t *testing.T) {
	src, err := os.ReadFile("../../../console/app/src/lib/copy/jobs.ts")
	if err != nil {
		t.Skipf("console tree not beside the core: %v", err)
	}
	q := `(?:'([^']*)'|"([^"]*)")`
	re := regexp.MustCompile(`(\w+): \[` + q + `, ` + q + `\]`)
	seen := 0
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		seen++
		one, many := m[2]+m[3], m[4]+m[5]
		w, ok := words[m[1]]
		if !ok {
			t.Errorf("console word %q is missing here", m[1])
			continue
		}
		if w[0] != one || w[1] != many {
			t.Errorf("%s: core %v, console [%s %s]", m[1], w, one, many)
		}
	}
	if seen != len(words) {
		t.Errorf("console has %d words, core %d", seen, len(words))
	}
}
