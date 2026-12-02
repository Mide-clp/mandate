package memo

import (
	"slices"
	"testing"
)

func f(v float64) *float64 { return &v }
func i64(v int64) *int64   { return &v }

var facts = map[int64]Fact{
	101: {Value: f(0.5204), Unit: "share", Display: "52.0%"},
	102: {Value: f(1290300), Unit: "usd", Display: "$1,290,300"},
	103: {Value: f(2481300), Unit: "usd", Display: "$2,481,300"},
	104: {Value: f(0.4803), Unit: "usd", Display: "$0.4803"},
	105: {Value: f(11.225), Unit: "months", Display: "11.2 months"},
	106: {Value: f(-0.173), Unit: "share", Display: "-17.3%"},
	107: {Value: f(2686445), Unit: "tokens", Display: "2,686,445"},
}

var known = []Known{{Value: 0.4, Unit: "share"}, {Value: 0.02, Unit: "share"}, {Value: 0.10, Unit: "share"}}

func para(n int, text string, ids ...int64) Paragraph {
	return Paragraph{N: n, Heading: "Finding", Text: text, FactIDs: ids}
}

func TestCheckNumbers(t *testing.T) {
	good := "On 13 December 2026 at 10:02 UTC, §2 read 52%, above the 40% ceiling, on 3 checks in a row. " +
		"ORBT is worth $1,290,300 of the $2,481,300 vault ({fact:101}) at $0.4803. Runway is 11.2 months. " +
		"The 30-day change is -17.3%. Plan 2 is step 1 of 3 and sells 2% of pool depth, under 10% of 24-hour volume. " +
		"The vault holds 2,686,445 ORBT; F35 and USDC2 are names. About $1.3M is in ORBT."
	cases := []struct {
		name      string
		text      string
		unsourced []string
	}{
		{"every figure sourced", good, nil},
		{"one changed digit in dollars", "ORBT is worth $1,290,301.", []string{"$1,290,301"}},
		{"one changed digit in a share", "The position is 53% of the vault.", []string{"53%"}},
		{"one changed digit in a price", "ORBT trades at $0.4813.", []string{"$0.4813"}},
		{"too precise to match", "The position is 52.4% of the vault.", []string{"52.4%"}},
		{"percent never matches dollars", "It moved 2,481,300%.", []string{"2,481,300%"}},
		{"unknown fact token", "See {fact:999}.", []string{"{fact:999}"}},
		{"bare number with no fact", "Selling would take 47 days.", []string{"47"}},
		{"small counts skipped", "It broke on 3 checks of 5 and paragraph 4 says so.", nil},
		{"year skipped", "Since 2025 the pool has grown.", nil},
	}
	for _, c := range cases {
		res := CheckNumbers([]Paragraph{para(1, c.text, 101, 102, 103, 104, 105, 106, 107)}, facts, known)
		got := []string{}
		for _, u := range res.Unsourced {
			got = append(got, u.Text)
		}
		want := c.unsourced
		if want == nil {
			want = []string{}
		}
		if !slices.Equal(got, want) || res.OK != (len(want) == 0) {
			t.Errorf("%s: unsourced %v, want %v (checked %d)", c.name, got, want, res.Checked)
		}
	}
}

func TestOnlyCitedFactsCount(t *testing.T) {
	// 11.2 months is a fact the run fetched, but no paragraph cites it.
	res := CheckNumbers([]Paragraph{para(2, "Runway is 11.2 months.", 101)}, facts, nil)
	if res.OK || res.Unsourced[0].Paragraph != 2 {
		t.Errorf("uncited fact accepted: %+v", res)
	}
	if res.Sentence() != "1 number in the memo has no source: 11.2 in paragraph 2." {
		t.Errorf("sentence %q", res.Sentence())
	}
	// A token in another paragraph cites it for the whole memo.
	res = CheckNumbers([]Paragraph{para(1, "{fact:105}"), para(2, "Runway is 11.2 months.")}, facts, nil)
	if !res.OK || res.Checked != 2 {
		t.Errorf("token cite not used: %+v", res)
	}
}

func TestValidate(t *testing.T) {
	plans := []PlanRef{{ID: 7, WithinCaps: false}, {ID: 8, WithinCaps: true}}
	ps := []Paragraph{para(1, "text")}
	cases := []struct {
		name string
		m    Memo
		want []string
	}{
		{"propose a sized plan", Memo{Decision: Propose, Headline: "h", Paragraphs: ps, PlanID: i64(8)}, []string{}},
		{"decline", Memo{Decision: Decline, Headline: "h", Paragraphs: ps}, []string{}},
		{"escalate", Memo{Decision: Escalate, Headline: "h", Paragraphs: ps}, []string{}},
		{"unknown decision", Memo{Decision: "buy", Headline: "h", Paragraphs: ps}, []string{`The decision "buy" is not one of propose, decline or escalate.`}},
		{"propose without plan", Memo{Decision: Propose, Headline: "h", Paragraphs: ps}, []string{"A memo that proposes must name one of the plans the code sized."}},
		{"plan not computed", Memo{Decision: Propose, Headline: "h", Paragraphs: ps, PlanID: i64(99)}, []string{"Plan 99 was not sized for this investigation."}},
		{"plan outside caps", Memo{Decision: Propose, Headline: "h", Paragraphs: ps, PlanID: i64(7)}, []string{"Plan 7 is outside the caps and cannot be proposed."}},
		{"empty", Memo{Decision: Decline}, []string{"The memo has no headline.", "The memo has no paragraphs."}},
	}
	for _, c := range cases {
		if got := Validate(c.m, plans); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
