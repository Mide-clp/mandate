package notes

import (
	"math"
	"strings"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }
func str(s string) *string   { return &s }

var testMeasures = []Measure{
	{ID: "holders_change_7d", Label: "change in holders over 7 days", Unit: "percent"},
	{ID: "top10_share", Label: "share held by the 10 largest holders", Unit: "share"},
	{ID: "pool_money", Label: "money in the token's trading pools", Unit: "usd"},
	{ID: "volume_vs_30d_average", Label: "24-hour trading against its 30-day average", Unit: "ratio"},
	{ID: "mint_authority", Label: "whether new tokens can still be made", Unit: "word"},
}

func TestState(t *testing.T) {
	cases := []struct {
		c    Condition
		unit string
		r    *Reading
		want string
	}{
		{Condition{Op: "lte", Limit: f64(0.45)}, "share", &Reading{Value: f64(0.418)}, Close},
		{Condition{Op: "lte", Limit: f64(0.45)}, "share", &Reading{Value: f64(0.30)}, Holds},
		{Condition{Op: "lte", Limit: f64(3)}, "percent", &Reading{Value: f64(4.4)}, Broken},
		{Condition{Op: "gte", Limit: f64(0)}, "percent", &Reading{Value: f64(0.4)}, Close},
		{Condition{Op: "gte", Limit: f64(0)}, "percent", &Reading{Value: f64(6.2)}, Holds},
		{Condition{Op: "gte", Limit: f64(1)}, "ratio", &Reading{Why: "no pool"}, Unknown},
		{Condition{Op: "eq", LimitText: "none"}, "word", &Reading{Text: str("none")}, Holds},
		{Condition{Op: "eq", LimitText: "none"}, "word", &Reading{Text: str("live")}, Broken},
		{Condition{Op: "eq", LimitText: "none"}, "word", nil, Unknown},
	}
	for i, c := range cases {
		if got, _ := State(c.c, c.unit, c.r); got != c.want {
			t.Errorf("case %d: %s, want %s", i, got, c.want)
		}
	}
}

func TestVerdict(t *testing.T) {
	if got := Verdict([]string{Holds, Holds, Close, Holds, Holds}, make([]string, 5)); got != "All 5 conditions hold. One is close to its limit." {
		t.Error(got)
	}
	got := Verdict([]string{Broken, Holds, Holds, Unknown}, []string{"Holders stays below 3.0%", "", "", ""})
	if got != "One of 4 conditions is broken: holders stays below 3.0%. Two hold. One could not be checked." {
		t.Error(got)
	}
	if got := Verdict([]string{Holds, Holds, Unknown}, make([]string, 3)); got != "Two of 3 conditions hold. One could not be checked." {
		t.Error(got)
	}
}

func goodDraft() Draft {
	return Draft{
		CaseFor:     "Holders grew {fact:1} in 7 days and pools hold {fact:3}.",
		CaseAgainst: "The 10 largest holders keep {fact:2} of supply, so a few wallets can move it.",
		Conditions: []Condition{
			{Measure: "holders_change_7d", Op: "gte", Limit: f64(0), Why: "Growth is the case."},
			{Measure: "top10_share", Op: "lte", Limit: f64(0.45), Why: "Now {fact:2}; above 45% few wallets decide."},
			{Measure: "pool_money", Op: "gte", Limit: f64(20000000), Why: "Pools hold {fact:3}."},
			{Measure: "mint_authority", Op: "eq", LimitText: "none", Why: "No one can make more."},
		},
		Call: Call{Benchmark: "SOL", Said: "ahead", Confidence: 58},
	}
}

func testFacts() map[int64]Fact {
	return map[int64]Fact{
		1: {ID: 1, Measure: "holders_change_7d", Value: f64(6.2), Unit: "percent", Display: "6.2%"},
		2: {ID: 2, Measure: "top10_share", Value: f64(0.418), Unit: "share", Display: "41.8%"},
		3: {ID: 3, Measure: "pool_money", Value: f64(24600000), Unit: "usd", Display: "$24,600,000"},
		4: {ID: 4, Measure: "mint_authority", Text: str("none"), Display: "none"},
	}
}

func TestReviewPasses(t *testing.T) {
	probs, check := Review(goodDraft(), testMeasures, testFacts())
	if len(probs) != 0 || !check.OK {
		t.Fatalf("%v %+v", probs, check)
	}
}

func TestReviewRefuses(t *testing.T) {
	d := goodDraft()
	d.Conditions[0].Measure = "etf_flows"
	d.CaseAgainst = "Recent news of a partnership could fade; the price is $3.10."
	d.Conditions = d.Conditions[:3]
	d.Call.Benchmark = "DOGE"
	probs, check := Review(d, testMeasures, testFacts())
	all := strings.Join(probs, " | ")
	for _, want := range []string{"etf_flows", "news", "against SOL only", "no source"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	if check.OK {
		t.Error("the typed $3.10 should fail the number check")
	}
	d = goodDraft()
	d.Conditions = d.Conditions[:2]
	if probs, _ := Review(d, testMeasures, testFacts()); len(probs) == 0 {
		t.Error("two conditions should be refused")
	}
	d = goodDraft()
	d.CaseFor = "Holders grew {fact:99}."
	if probs, _ := Review(d, testMeasures, testFacts()); len(probs) == 0 {
		t.Error("a fact not the note's own should be refused")
	}
}

func TestCanonicalIsStable(t *testing.T) {
	tp := Fact{ID: 7, Value: f64(0.41)}
	bp := Fact{ID: 8, Value: f64(150)}
	c := Canonical{Version: "mandate note v1", Token: Token{Mint: "Mint111", Symbol: "JUP"}, WrittenAt: time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC).Format(time.RFC3339),
		Call: CallWith(goodDraft().Call, "SOL", &tp, &bp, time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC))}
	a, ha, _ := c.Encode()
	b, hb, _ := c.Encode()
	if string(a) != string(b) || ha != hb || len(ha) != 64 {
		t.Fatal("canonical bytes differ")
	}
	if strings.Contains(string(a), "wallet") {
		t.Error("the canonical note names a wallet")
	}
}

func TestGrade(t *testing.T) {
	tp, sp := 1.0, 100.0
	written := time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)
	call := CallWith(Call{Said: Ahead}, "SOL", &Fact{ID: 1, Value: &tp}, &Fact{ID: 2, Value: &sp}, written)
	if call.Benchmark != "SOL" || call.HorizonDays != 7 || call.BandPoints != 5 || !strings.Contains(call.Rule, "5 percentage points") ||
		call.GradeSentence != "Right if it ends the week more than 5% ahead of SOL's move. Checked on 12 December." || call.GradedOn != "2026-12-12" {
		t.Fatalf("%+v", call)
	}
	cases := []struct {
		token, sol float64
		said       string
		gap        float64
	}{
		{1.20, 100, Ahead, 20},  // +20% against 0%
		{1.05, 100, Within, 5},  // exactly 5 points is within
		{1.10, 105, Within, 5},  // +10% against +5%
		{1.02, 110, Behind, -8}, // +2% against +10%
		{0.80, 100, Behind, -20},
		{0.97, 99, Within, -2},
	}
	for i, c := range cases {
		said, gap, right, ok := Grade(call, c.token, c.sol)
		if !ok || said != c.said || math.Abs(gap-c.gap) > 1e-9 || right != (c.said == Ahead) {
			t.Errorf("case %d: %s %v %v %v", i, said, gap, right, ok)
		}
	}
	if _, _, _, ok := Grade(CanonicalCall{Said: Ahead}, 1, 1); ok {
		t.Error("a call with no starting prices cannot be graded")
	}
	if SaidWords(Within, "SOL") != "Ends the week within 5% of SOL's move, up or down" || SaidWords(Behind, "SOL") != "Ends the week more than 5% behind SOL's move" || SaidWords(Ahead, "BTC") != "Ends the week more than 5% ahead of Bitcoin's move" {
		t.Error(SaidWords(Within, "SOL"))
	}
	if GradeSentence(Within, "BTC", written) != "Right if it ends the week within 5% of Bitcoin's move, up or down. Checked on 12 December." ||
		GradeSentence(Behind, "SOL", time.Date(2026, 12, 7, 23, 59, 0, 0, time.UTC)) != "Right if it ends the week more than 5% behind SOL's move. Checked on 14 December." {
		t.Error(GradeSentence(Within, "BTC", written))
	}
	// SOL itself is judged against BTC; every other token against SOL
	if BenchmarkFor(Token{Mint: WSOL}) != "BTC" || BenchmarkFor(Token{CoinID: "solana"}) != "BTC" || BenchmarkFor(Token{Mint: "JUP"}) != "SOL" {
		t.Error("benchmarks")
	}
	sol := testFacts()
	sol[9] = Fact{ID: 9, Measure: "benchmark_BTC", Value: f64(90000), Unit: "usd", Display: "$90,000"}
	d := goodDraft()
	d.Call.Benchmark = "SOL"
	if probs, _ := Review(d, testMeasures, sol); len(probs) != 1 || !strings.Contains(probs[0], "against BTC only") {
		t.Error(probs)
	}
	d.Call.Benchmark = "BTC"
	if probs, _ := Review(d, testMeasures, testFacts()); len(probs) != 1 || !strings.Contains(probs[0], "against SOL only") {
		t.Error(probs)
	}
}

func TestBrokenAtWriting(t *testing.T) {
	// a 4 Dec test note (BET) was written with all 4 conditions broken
	d := goodDraft()
	d.Conditions[0] = Condition{Measure: "holders_change_7d", Op: "gte", Limit: f64(10), Why: "Growth is the case."} // today 6.2%
	d.Conditions[2] = Condition{Measure: "pool_money", Op: "gte", Limit: f64(30000000), Why: "Pools hold {fact:3}."} // today $24.6 million
	probs, _ := Review(d, testMeasures, testFacts())
	all := strings.Join(probs, " | ")
	if !strings.Contains(all, "Condition 1 is already broken today") || !strings.Contains(all, "Condition 3 is already broken today") ||
		!strings.Contains(all, "6.2%") || strings.Contains(all, "Condition 2 is") {
		t.Fatal(all)
	}
	// close to its limit is fine: top10 at 41.8% against a limit of 45%
	if probs := AtWriting(goodDraft(), testMeasures, testFacts()); len(probs) != 0 {
		t.Fatal(probs)
	}
	// a measure with no number today cannot be a condition
	d = goodDraft()
	d.Conditions[0] = Condition{Measure: "volume_vs_30d_average", Op: "gte", Limit: f64(0.5), Why: "Trading holds up."}
	facts := testFacts()
	facts[5] = Fact{ID: 5, Measure: "volume_vs_30d_average", Unit: "ratio", Display: "not known", Formula: "Could not be read: CoinGecko returned no pool"}
	if probs := AtWriting(d, testMeasures, facts); len(probs) != 1 || !strings.Contains(probs[0], "cannot be checked today (CoinGecko returned no pool)") {
		t.Fatal(probs)
	}
	// a word condition that is broken: new tokens can still be made
	d = goodDraft()
	facts = testFacts()
	facts[4] = Fact{ID: 4, Measure: "mint_authority", Text: str("live"), Display: "live"}
	if probs := AtWriting(d, testMeasures, facts); len(probs) != 1 || !strings.Contains(probs[0], "Condition 4 is already broken today: no one can make new tokens") {
		t.Fatal(probs)
	}
}

func TestSentenceAndWords(t *testing.T) {
	s := Sentence(testMeasures[1], Condition{Op: "lte", Limit: f64(0.45)})
	if s != "Share held by the 10 largest holders stays at or below 45.0%" {
		t.Error(s)
	}
	if s := Sentence(testMeasures[4], Condition{Op: "eq", LimitText: "none"}); s != "No one can make new tokens" {
		t.Error(s)
	}
	if ShortAddress("AbcdAAAAAAAAAAAAwxyz") != "Abcd…wxyz" {
		t.Error(ShortAddress("AbcdAAAAAAAAAAAAwxyz"))
	}
	if WrittenWords(time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)) != "Written by Mandate on 5 Dec 2026, 09:12 UTC" {
		t.Error("written words")
	}
}
