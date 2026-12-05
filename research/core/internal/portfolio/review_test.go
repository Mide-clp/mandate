package portfolio

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// The daily portfolio review's rules, in code: when a position is
// escalated to a deep dive and why, its status word, the sentences it
// writes, and the ideas' filters and ranking. Synthetic numbers only.

var defaultKnobs = ReviewKnobs{ResearchDays: 30, MovePct: 10, DailyDives: 2, IdeasDaily: 5, MinStockMcap: 2e9, MinCryptoMcap: 1e8}

func ptrF(v float64) *float64 { return &v }
func ptrI(v int) *int         { return &v }

func freshFacts() PositionFacts {
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	return PositionFacts{Ticker: "TSTA", Kind: "stock", LastReport: &at, ResearchAge: ptrI(13), ThesisState: ThesisActive,
		Conditions: []CondRef{{Claim: "Margins hold", State: "holding"}}, MovePct: ptrF(1.2), Price: ptrF(50)}
}

func TestEscalateRulesInOrder(t *testing.T) {
	cases := []struct {
		name   string
		mut    func(f *PositionFacts)
		reason string
	}{
		{"nothing new", func(f *PositionFacts) {}, ""},
		{"no research yet", func(f *PositionFacts) { f.LastReport, f.ResearchAge = nil, nil }, EscNoResearch},
		// one locked thesis per trade: a held asset's broken, tripping or out
		// of date thesis is never a reason to research again
		{"a broken thesis does not escalate", func(f *PositionFacts) { f.ThesisState = ThesisBroken }, ""},
		{"a broken locked trade does not escalate", func(f *PositionFacts) {
			f.ThesisState, f.Locked, f.BrokenBy = ThesisBroken, true, []string{"Margins hold"}
			f.Conditions[0].State = "breached"
		}, ""},
		{"a tripping condition does not escalate", func(f *PositionFacts) { f.Conditions[0].State = "tripping" }, ""},
		{"a failed condition does not escalate", func(f *PositionFacts) { f.Conditions[0].State = "breached" }, ""},
		{"out of date does not escalate", func(f *PositionFacts) { f.ThesisState, f.Stale = ThesisOutOfDate, "the 13 Oct research disagrees" }, ""},
		{"a broken thesis with a large move still escalates for the move", func(f *PositionFacts) {
			f.ThesisState = ThesisBroken
			f.MovePct = ptrF(-30)
		}, EscLargeMove},
		{"a material filing since the research", func(f *PositionFacts) {
			f.FilingSince = &FilingRef{Form: "10-Q", Filed: time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), Material: true}
		}, EscFiling},
		{"a large move down", func(f *PositionFacts) { f.MovePct = ptrF(-10) }, EscLargeMove},
		{"a move under the knob", func(f *PositionFacts) { f.MovePct = ptrF(9.9) }, ""},
		{"old research", func(f *PositionFacts) { f.ResearchAge = ptrI(31) }, EscResearchOld},
		{"research exactly at the knob", func(f *PositionFacts) { f.ResearchAge = ptrI(30) }, ""},
		{"a deep dive already open", func(f *PositionFacts) { f.LastReport, f.OpenDive = nil, true }, ""},
		{"a currency never escalates", func(f *PositionFacts) { f.Kind, f.LastReport = "fx", nil }, ""},
	}
	for _, c := range cases {
		f := freshFacts()
		f.Conditions = []CondRef{{Claim: "Margins hold", State: "holding"}}
		c.mut(&f)
		got, detail := Escalate(f, defaultKnobs)
		if got != c.reason {
			t.Errorf("%s: %q (%s), want %q", c.name, got, detail, c.reason)
		}
		if got != "" && detail == "" {
			t.Errorf("%s: no detail", c.name)
		}
	}
	// the knobs move the lines
	f := freshFacts()
	f.MovePct = ptrF(6)
	if r, _ := Escalate(f, ReviewKnobs{MovePct: 5, ResearchDays: 30}); r != EscLargeMove {
		t.Fatalf("move knob: %q", r)
	}
	f = freshFacts()
	if r, _ := Escalate(f, ReviewKnobs{MovePct: 10, ResearchDays: 7}); r != EscResearchOld {
		t.Fatalf("research days knob: %q", r)
	}
}

func TestReviewStatusWords(t *testing.T) {
	f := freshFacts()
	if s := ReviewStatus(f, ""); s != "steady" {
		t.Fatal(s)
	}
	for _, r := range []string{EscBroken, EscFiling, EscLargeMove} {
		if s := ReviewStatus(f, r); s != "attention" {
			t.Fatalf("%s: %s", r, s)
		}
	}
	for _, r := range []string{EscNoResearch, EscOutOfDate, EscResearchOld, EscTripping} {
		if s := ReviewStatus(f, r); s != "watch" {
			t.Fatalf("%s: %s", r, s)
		}
	}
	f.Conditions[0].State = "breached"
	if s := ReviewStatus(f, EscTripping); s != "attention" {
		t.Fatal(s)
	}
	f = freshFacts()
	f.ThesisState = ThesisProposed
	if s := ReviewStatus(f, ""); s != "watch" {
		t.Fatal(s)
	}
	// with no escalation, the thesis state still says how it stands
	f = freshFacts()
	f.ThesisState = ThesisBroken
	if s := ReviewStatus(f, ""); s != "attention" {
		t.Fatal(s)
	}
	f = freshFacts()
	f.Conditions[0].State = "tripping"
	if s := ReviewStatus(f, ""); s != "watch" {
		t.Fatal(s)
	}
}

// A broken trade thesis asks for the exit, never for more research.
func TestBrokenTradeActionPromptsTheExit(t *testing.T) {
	f := freshFacts()
	f.ThesisState, f.Locked, f.BrokenBy = ThesisBroken, true, []string{"Gross margin stays above 40%."}
	want := "The trade thesis is broken: Gross margin stays above 40% failed two checks in a row. Close the position from the book when you choose; nothing closes on its own."
	for _, reason := range []string{"", EscLargeMove} {
		if a := ActionLine(f, reason, false, false); a != want {
			t.Fatalf("%q: %q", reason, a)
		}
	}
	research := regexp.MustCompile(`(?i)research|deep dive|rebuil`)
	f.ThesisState = ThesisTripping
	f.Conditions[0].State = "tripping"
	for _, st := range []string{ThesisTripping, ThesisOutOfDate} {
		f.ThesisState = st
		if a := ActionLine(f, "", false, false); research.MatchString(strings.ReplaceAll(a, "Newer research", "")) || !strings.Contains(a, "locked conditions") {
			t.Fatalf("%s: %q", st, a)
		}
	}
	g := freshFacts()
	g.Locked = true
	if a := ActionLine(g, EscLargeMove, true, false); a != "Deep dive queued (a large move); its thesis comes back as a proposal to compare with the locked one." {
		t.Fatal(a)
	}
}

// advice is the wording a research note never uses.
var advice = regexp.MustCompile(`(?i)\b(buy|sell|add to|trim|take profit|accumulate|exit the position)\b`)

func TestSentencesAreResearchNotes(t *testing.T) {
	f := freshFacts()
	f.TargetLow, f.TargetMid, f.TargetHigh = ptrF(45), ptrF(60), ptrF(75)
	f.Conditions = []CondRef{{Claim: "Gross margin stays above 40%.", State: "tripping", NewTrip: true}, {Claim: "Cash lasts", State: "holding"}}
	f.Filings = []FilingRef{{Form: "8-K", Items: "2.02,9.01", Filed: time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC), Material: true}}
	f.FactsMoved = []string{"revenue ttm", "shares out"}
	lines := ChangeLines(f)
	all := strings.Join(lines, " ")
	for _, want := range []string{"Price $50.00, up 1.2% on the day; 20% below the thesis's mid target of $60.00.",
		"1 of 2 thesis conditions hold; \"Gross margin stays above 40%\" is at risk since yesterday.",
		"New SEC filing: the 8-K with results filed 13 Oct.", "The data snapshot moved on revenue ttm and shares out.", "The newest research is 13 days old."} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %q", want, all)
		}
	}
	f.Price = ptrF(80)
	if l := ChangeLines(f)[0]; !strings.Contains(l, "above the thesis's high target of $75.00") {
		t.Fatal(l)
	}
	dash := regexp.MustCompile("[\u2013\u2014]")
	for _, reason := range []string{"", EscNoResearch, EscBroken, EscTripping, EscOutOfDate, EscFiling, EscLargeMove, EscResearchOld} {
		for _, st := range []string{ThesisActive, ThesisNone, ThesisProposed, ThesisFailed, ThesisBroken, ThesisTripping, ThesisOutOfDate} {
			g := freshFacts()
			g.ThesisState = st
			for _, q := range []bool{false, true} {
				a := ActionLine(g, reason, q, !q)
				if a == "" || advice.MatchString(a) || dash.MatchString(a) {
					t.Fatalf("action %q (%s, %s)", a, reason, st)
				}
			}
		}
	}
	if a := ActionLine(freshFacts(), EscNoResearch, true, false); a != "Deep dive queued (no research yet); the case and thesis are rebuilt from its report." {
		t.Fatal(a)
	}
	if a := ActionLine(freshFacts(), EscLargeMove, false, true); a != "Deep dive wanted (a large move); it waits for room in a following day's research." {
		t.Fatal(a)
	}
	if dash.MatchString(all) || advice.MatchString(all) {
		t.Fatalf("changes %q", all)
	}
	r := &ReviewResult{Positions: 8, Statuses: map[string]int{"steady": 6, "watch": 1, "attention": 1}, Escalated: 1, Waiting: 2, Ideas: 3}
	if l := reviewLine(r); l != "Daily portfolio review: 8 positions (6 steady, 1 to watch, 1 needing attention); 1 deep dive queued, 2 waiting for the following days; 3 new ideas in Portfolio ideas." {
		t.Fatal(l)
	}
}

func stockIdea(key string, mcap float64) IdeaCandidate {
	return IdeaCandidate{Key: key, Market: "stocks", Symbol: strings.TrimPrefix(key, "us:"), SourceSubjectID: "s1", SourceTicker: "TSTA",
		Sources: []string{"theme"}, Relations: []string{"in the theme Synthetic power (adopted)"}, MarketCap: ptrF(mcap), Price: ptrF(40), DollarVolume: ptrF(5e7)}
}

func TestIdeaFilters(t *testing.T) {
	fl := IdeaFloors{MinStockMcap: 2e9, MinCryptoMcap: 1e8, MinStockPrice: 5, MinStockDollarVolume: 5e6, MinVolToMcap: 0.02, Blocklist: []string{"BADCO"}}
	ok := stockIdea("us:MIDCO", 3e9)
	if pass, why := FilterIdea(ok, fl); !pass {
		t.Fatal(why)
	}
	cases := []struct {
		name string
		mut  func(c *IdeaCandidate)
		why  string
	}{
		{"small cap", func(c *IdeaCandidate) { c.MarketCap = ptrF(1.5e9) }, "below the market cap floor"},
		{"size unknown", func(c *IdeaCandidate) { c.MarketCap = nil }, "size not known"},
		{"penny stock", func(c *IdeaCandidate) { c.Price = ptrF(3) }, "below the price floor"},
		{"thinly traded", func(c *IdeaCandidate) { c.DollarVolume = ptrF(1e6) }, "too little trading"},
		{"an ETF", func(c *IdeaCandidate) { c.Key = "us:SMH" }, "an ETF"},
		{"held already", func(c *IdeaCandidate) { c.Held = true }, "already held"},
		{"rejected by you", func(c *IdeaCandidate) { c.Rejected = true }, "rejected"},
		{"blocklisted", func(c *IdeaCandidate) { c.Key, c.Symbol = "us:BADCO", "BADCO" }, "on the blocklist"},
	}
	for _, c := range cases {
		x := stockIdea("us:MIDCO", 3e9)
		c.mut(&x)
		if pass, why := FilterIdea(x, fl); pass || why != c.why {
			t.Errorf("%s: %v %q", c.name, pass, why)
		}
	}
	coin := IdeaCandidate{Key: "synthcoin", Market: "crypto", MarketCap: ptrF(6e8), Volume: ptrF(3e7)}
	if pass, why := FilterIdea(coin, fl); !pass {
		t.Fatal(why)
	}
	coin.MarketCap = ptrF(8e7)
	if pass, _ := FilterIdea(coin, fl); pass {
		t.Fatal("an $80M coin is under the crypto floor")
	}
	coin.MarketCap, coin.Volume = ptrF(6e8), ptrF(1e6)
	if pass, why := FilterIdea(coin, fl); pass || why != "too little trading for its size" {
		t.Fatal(why)
	}
	coin.Volume, coin.Stable = ptrF(3e7), true
	if pass, why := FilterIdea(coin, fl); pass || why != "a stablecoin" {
		t.Fatal(why)
	}
}

func TestIdeaRanking(t *testing.T) {
	a := stockIdea("us:AAA", 3e9) // theme only: 3
	b := stockIdea("us:BBB", 9e9) // theme and industry and strong: 3 + 2.5 + 2
	b.Sources = []string{"theme", "industry"}
	b.Rel30 = ptrF(25)
	c := stockIdea("us:CCC", 5e9) // theme, research favourable and undervalued: 3 + 2 + 1
	c.Favourable, c.ValueGap = true, ptrF(20)
	c.Sources = []string{"theme", "research"}
	d := stockIdea("us:DDD", 4e9) // theme, weak, weakening theme: 3 - 2 - 0.5
	d.Rel30, d.ThemeStatus = ptrF(-40), "weakening"
	e := stockIdea("us:EEE", 8e9) // same score as a, larger: before a
	if ScoreIdea(b) != 7.5 || ScoreIdea(c) != 6 || ScoreIdea(a) != 3 || ScoreIdea(d) != 0.5 {
		t.Fatalf("scores %v %v %v %v", ScoreIdea(b), ScoreIdea(c), ScoreIdea(a), ScoreIdea(d))
	}
	got := RankIdeas([]IdeaCandidate{a, d, c, e, b}, 4, 0)
	var keys []string
	for _, x := range got {
		keys = append(keys, x.Key)
	}
	if strings.Join(keys, ",") != "us:BBB,us:CCC,us:EEE,us:AAA" {
		t.Fatalf("order %v", keys)
	}
	// at most two from one position while another has candidates
	x := stockIdea("us:XXX", 3e9)
	x.SourceSubjectID, x.SourceTicker = "s2", "TSTB"
	got = RankIdeas([]IdeaCandidate{a, b, c, e, x}, 3, 2)
	keys = keys[:0]
	for _, y := range got {
		keys = append(keys, y.Key)
	}
	if strings.Join(keys, ",") != "us:BBB,us:CCC,us:XXX" {
		t.Fatalf("per source %v", keys)
	}
	r := IdeaReason(b)
	if r != "Similar to TSTA: in the theme Synthetic power (adopted); 25% ahead of SPY over 30 days; market cap $9.0B." || advice.MatchString(r) {
		t.Fatal(r)
	}
}

// The daily review says what a failed locked condition read, and a faulty
// one is "faulty condition, not counted", never "failed" (migration 0046).
func TestReviewLinesCarryFiguresAndFaultyConditions(t *testing.T) {
	f := freshFacts()
	f.Locked = true
	f.Conditions = []CondRef{
		{Claim: "Fees stay above $3M.", State: "breached", Figures: "protocol fees over 30 days read $2.4M on 17 Oct 21:32, 20% below the floor"},
		{Claim: "Price holds", State: "holding"},
		{Claim: "Revenue stays above $400M.", State: "faulty", Faulty: "The claim says revenue; it measures total value locked",
			Figures: "total value locked read $347.5M on 16 Oct 22:11, 13.1% below the floor"},
	}
	all := strings.Join(ChangeLines(f), " ")
	for _, want := range []string{
		`1 of 2 locked conditions hold; "Fees stay above $3M" failed (protocol fees over 30 days read $2.4M on 17 Oct 21:32, 20% below the floor).`,
		`"Revenue stays above $400M": faulty condition, not counted (The claim says revenue; it measures total value locked); total value locked read $347.5M on 16 Oct 22:11, 13.1% below the floor.`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %q", want, all)
		}
	}
	if strings.Contains(all, `"Revenue stays above $400M" failed`) {
		t.Fatalf("a faulty condition read as failed: %q", all)
	}
}
