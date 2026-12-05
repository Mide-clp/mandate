package themes

import (
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }

func rulesOf(cs []Change) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Rule)
	}
	return strings.Join(out, ",")
}

// Each change rule, at its line and just short of it.
func TestChangeRules(t *testing.T) {
	base := func() ThemeFacts {
		return ThemeFacts{Name: "[Theme A]", Market: "crypto", Benchmark: "BTC", Status: "active", StatusUnchange: true, Members: 8,
			LeaderID: "coin-a", Leader: "aaa", PrevLeaderID: "coin-a", PrevLeader: "aaa", PrevStage: StageBuilding,
			Basket30: fp(-4), Basket30Ago: fp(-2), Breadth: fp(40), BreadthAgo: fp(35), VolRatio: fp(1.0), VolRatioPrev: fp(1.0)}
	}
	cases := []struct {
		name  string
		edit  func(*ThemeFacts)
		rules string
		line  string
	}{
		{"nothing moved", func(f *ThemeFacts) {}, "", ""},
		{"a new leader", func(f *ThemeFacts) { f.LeaderID, f.Leader = "coin-b", "bbb" }, "leader", "BBB took the lead from AAA."},
		{"the leader gone", func(f *ThemeFacts) { f.LeaderID, f.Leader = "", "" }, "leader", "AAA no longer leads, and no member took its place."},
		{"no leader before is not a change", func(f *ThemeFacts) { f.PrevLeaderID, f.LeaderID = "", "coin-b" }, "", ""},
		{"3 members in and out", func(f *ThemeFacts) {
			f.Joined = []MemberRef{{ID: "c1", Symbol: "c1"}, {ID: "c2", Symbol: "c2"}}
			f.Left = []MemberRef{{ID: "c3", Symbol: "c3"}}
		}, "members", "2 members joined (C1, C2) and 1 member left (C3) in 7 days."},
		{"2 members in is not enough", func(f *ThemeFacts) { f.Joined = []MemberRef{{ID: "c1"}, {ID: "c2"}} }, "", ""},
		{"breadth widened 20 points", func(f *ThemeFacts) { f.Breadth, f.BreadthAgo = fp(55), fp(35) }, "breadth", "Breadth widened from 35% to 55% of members up in 7 days."},
		{"breadth narrowed 25 points", func(f *ThemeFacts) { f.Breadth, f.BreadthAgo = fp(10), fp(35) }, "breadth", "Breadth narrowed from 35% to 10% of members up in 7 days."},
		{"breadth 19 points is not", func(f *ThemeFacts) { f.Breadth, f.BreadthAgo = fp(54), fp(35) }, "", ""},
		{"strength up 15", func(f *ThemeFacts) { f.Basket30, f.Basket30Ago = fp(17), fp(2) }, "strength", "The basket strengthened against BTC: +17% over 30 days, from +2% a week ago."},
		{"strength down 20 against SPY", func(f *ThemeFacts) { f.Benchmark, f.Basket30, f.Basket30Ago = "SPY", fp(-12), fp(8) }, "strength", "The basket weakened against SPY: -12% over 30 days, from +8% a week ago."},
		{"strength 14 is not", func(f *ThemeFacts) { f.Basket30, f.Basket30Ago = fp(16), fp(2) }, "", ""},
		{"share up 25%", func(f *ThemeFacts) { f.ShareChange, f.ShareDays = fp(25), 9 }, "share", "The category's share of the crypto market rose 25% over 9 days."},
		{"share down 24% is not", func(f *ThemeFacts) { f.ShareChange, f.ShareDays = fp(-24), 9 }, "", ""},
		{"volume falls through 0.8", func(f *ThemeFacts) { f.VolRatio, f.VolRatioPrev = fp(0.75), fp(0.82) }, "volume", "Volume fell below 0.8x its month (0.75x): attention is leaving."},
		{"volume rises through 1.5", func(f *ThemeFacts) { f.VolRatio, f.VolRatioPrev = fp(1.6), fp(1.4) }, "volume", "Volume rose past 1.5x its month (1.6x): attention is arriving."},
		{"volume under 0.8 both days is not a crossing", func(f *ThemeFacts) { f.VolRatio, f.VolRatioPrev = fp(0.7), fp(0.75) }, "", ""},
		{"a broken watch condition, status unchanged", func(f *ThemeFacts) {
			f.Conditions = []CondRef{{ID: "v", Claim: "Volume holds up.", Severity: "watch", State: "breached", Last: "0.749"}}
		}, "condition", "\"Volume holds up\" is broken (last read 0.749), and the theme stays active."},
		{"a failing condition on a theme that just changed status is the status's news", func(f *ThemeFacts) {
			f.StatusUnchange = false
			f.Conditions = []CondRef{{ID: "v", Claim: "Volume holds up", Severity: "watch", State: "tripping"}}
		}, "", ""},
		{"a loose condition", func(f *ThemeFacts) {
			f.Conditions = []CondRef{{ID: "b", Claim: "Breadth expands beyond zero", State: "holding", Loose: "It breaks only when breadth is exactly 0%"}}
		}, "unfair", "\"Breadth expands beyond zero\" can hardly fail: it breaks only when breadth is exactly 0%."},
		{"a faulty condition", func(f *ThemeFacts) {
			f.Conditions = []CondRef{{ID: "b", Claim: "Revenue holds", State: "holding", Faulty: "The claim says revenue; it measures volume"}}
		}, "unfair", "\"Revenue holds\" is a faulty condition: the claim says revenue; it measures volume."},
		{"coins missing from the theme", func(f *ThemeFacts) {
			f.Missing, f.MissingCount = []MemberRef{{ID: "c1", Symbol: "one"}, {ID: "c2", Symbol: "two"}}, 2
		}, "missing", "2 coins above $20M in the category are not in the theme: ONE, TWO."},
		{"an old thesis", func(f *ThemeFacts) { f.ThesisAge = new(int); *f.ThesisAge = 31 }, "thesis_age", "The thesis is 31 days old."},
		{"a thesis past half its horizon", func(f *ThemeFacts) {
			f.ThesisAge = new(int)
			*f.ThesisAge = 20
			f.PastHalf, f.HorizonMonths, f.HorizonEnds = true, 1, "13 Nov"
		}, "thesis_age", "The thesis is past half its 1 month horizon (it ends 13 Nov)."},
		{"news at twice its rate", func(f *ThemeFacts) { f.NewsRatio = fp(2.4) }, "news", "News ran 2.4x its usual rate this week."},
		{"news gone quiet", func(f *ThemeFacts) { f.NewsRatio = fp(0.6) }, "news", "News ran at 0.6x its usual rate this week: it has gone quiet."},
		{"news at 1.9x is not", func(f *ThemeFacts) { f.NewsRatio = fp(1.9) }, "", ""},
	}
	for _, c := range cases {
		f := base()
		c.edit(&f)
		cs := Changes(f, StageOf(f))
		if got := rulesOf(cs); got != c.rules {
			t.Errorf("%s: rules %q, want %q (%+v)", c.name, got, c.rules, cs)
			continue
		}
		if c.line != "" && cs[0].Line != c.line {
			t.Errorf("%s:\n got %q\nwant %q", c.name, cs[0].Line, c.line)
		}
	}
}

func TestStageWords(t *testing.T) {
	cases := []struct {
		name string
		f    ThemeFacts
		want string
	}{
		{"a candidate", ThemeFacts{Status: "candidate"}, StageEmerging},
		{"a proposal", ThemeFacts{Status: "proposed", Basket30: fp(40), Breadth: fp(90)}, StageEmerging},
		{"active and broad, ahead of its benchmark", ThemeFacts{Status: "active", Basket30: fp(5), Breadth: fp(60)}, StageLeading},
		{"active, ahead but narrow", ThemeFacts{Status: "active", Basket30: fp(5), Breadth: fp(50)}, StageBuilding},
		{"active, broad but behind", ThemeFacts{Status: "active", Basket30: fp(-1), Breadth: fp(80)}, StageBuilding},
		{"active with no numbers yet", ThemeFacts{Status: "active"}, StageBuilding},
		{"active and rolling over", ThemeFacts{Status: "active", Basket30: fp(5), Breadth: fp(60), RollingOver: true}, StageFading},
		{"weakening", ThemeFacts{Status: "weakening", Basket30: fp(5), Breadth: fp(60)}, StageFading},
		{"invalidated", ThemeFacts{Status: "invalidated"}, StageEnded},
		{"closed", ThemeFacts{Status: "expired"}, StageEnded},
		{"dismissed", ThemeFacts{Status: "dismissed"}, StageEnded},
	}
	for _, c := range cases {
		if got := StageOf(c.f); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	for s, w := range map[string]string{StageEmerging: "Emerging", StageBuilding: "Building", StageLeading: "Leading", StageFading: "Fading", StageEnded: "Ended"} {
		if StageWordOf(s) != w {
			t.Errorf("%s says %q", s, StageWordOf(s))
		}
	}
}

func TestRollingOver(t *testing.T) {
	for _, c := range []struct {
		b30  []float64
		want bool
		fell int
	}{
		{[]float64{20, 18, 15, 13, 10, 8}, true, 5},
		{[]float64{20, 18, 19, 13, 10, 8}, true, 4},
		{[]float64{20, 18, 19, 21, 10, 8}, false, 3},
		{[]float64{8, 7, 6, 5, 4, 9}, false, 4}, // fell on 4 days but ends higher than it started
		{[]float64{20, 18, 15}, false, 0},
	} {
		got, fell := RollingOver(c.b30)
		if got != c.want || fell != c.fell {
			t.Errorf("%v: %v %d, want %v %d", c.b30, got, fell, c.want, c.fell)
		}
	}
}

func TestRebuildReason(t *testing.T) {
	active := ThemeFacts{Status: "active", ThesisID: "th", PrevStage: StageBuilding, LeaderID: "a", PrevLeaderID: "a"}
	if r, _ := RebuildReason(active, StageBuilding); r != "" {
		t.Fatalf("nothing to rebuild: %s", r)
	}
	if r, why := RebuildReason(active, StageFading); r != "fading" || why != "the theme turned Fading (from Building)" {
		t.Fatalf("fading: %s %s", r, why)
	}
	f := active
	f.PrevStage = StageFading
	if r, _ := RebuildReason(f, StageFading); r != "" {
		t.Fatal("still fading is not a turn")
	}
	f = active
	f.LeaderID, f.Leader, f.PrevLeader = "b", "bbb", "aaa"
	if r, why := RebuildReason(f, StageBuilding); r != "leader" || why != "BBB took the lead from AAA" {
		t.Fatalf("leader: %s %s", r, why)
	}
	f = active
	f.Conditions = []CondRef{{Claim: "Breadth expands", Loose: "It breaks only at exactly 0%"}}
	if r, _ := RebuildReason(f, StageBuilding); r != "unfair" {
		t.Fatalf("loose: %s", r)
	}
	f.ProposedWaits = true
	if r, _ := RebuildReason(f, StageBuilding); r != "" {
		t.Fatal("never while a proposal waits")
	}
	f.ProposedWaits, f.Status = false, "proposed"
	if r, _ := RebuildReason(f, StageEmerging); r != "" {
		t.Fatal("only an adopted theme is rebuilt")
	}
}

func TestChangeLine(t *testing.T) {
	if ChangeLine(nil) != "Nothing material changed today." {
		t.Fatal(ChangeLine(nil))
	}
	cs := []Change{{Line: "A moved."}, {Line: "B moved."}, {Line: "C moved."}, {Line: "D moved."}}
	if got := ChangeLine(cs); got != "A moved; B moved; and 2 more changes." {
		t.Fatal(got)
	}
}
