package notes

import (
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
		Call: Call{Benchmark: "SOL", Said: "beats", Confidence: 58},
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
	for _, want := range []string{"etf_flows", "news", "benchmark", "no source"} {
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
		Call: CallWith(goodDraft().Call, &tp, &bp)}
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
	tp, bp := 1.0, 100.0
	call := CanonicalCall{Said: "beats", TokenPriceUSD: &tp, BenchPriceUSD: &bp, MovesWithBandPct: map[string]float64{"7": 5, "30": 10}}
	if said, right, ok := Grade(call, 7, 1.2, 100); !ok || said != "beats" || !right {
		t.Error(said, right, ok)
	}
	if said, right, _ := Grade(call, 7, 1.02, 100); said != "moves_with" || right {
		t.Error(said, right)
	}
	if said, _, _ := Grade(call, 30, 0.8, 100); said != "trails" {
		t.Error(said)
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
	if ShortAddress("2QUfAAAAAAAAAAAAzRuR") != "2QUf…zRuR" {
		t.Error(ShortAddress("2QUfAAAAAAAAAAAAzRuR"))
	}
	if WrittenWords(time.Date(2026, 12, 5, 9, 12, 0, 0, time.UTC)) != "Written by Mandate on 5 Dec 2026, 09:12 UTC" {
		t.Error("written words")
	}
}
