package portfolio

import (
	"strings"
	"testing"
	"time"
)

// The out of date rules (thesis_stale.go), pure. Fictional figures: a stock
// thesis written 10 Aug holding with a 9.77 mid target, a report on 13 Oct
// calling it overvalued with a value range of 1.67 to 7.23.

func fp(v float64) *float64 { return &v }

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t.UTC()
}

func baseStale() staleInput {
	return staleInput{
		V: staleVersion{ID: "t2", At: day("2026-08-10").Add(23 * time.Hour), Stance: "hold", TargetMid: fp(9.77), Upside: fp(4.9)},
		R: &staleReport{ID: "r9", At: day("2026-10-13").Add(2 * time.Hour), Direction: "overvalued", ValueWord: "overvalued", Benchmark: "SPY",
			Anchor: fp(6.67), LowPct: fp(-75), HighPct: fp(8.4)},
		Now:  day("2026-10-13").Add(12 * time.Hour),
		Days: 45,
	}
}

func rules(s *ThesisStale) string {
	if s == nil {
		return ""
	}
	var out []string
	for _, r := range s.Reasons {
		out = append(out, r.Rule)
	}
	return strings.Join(out, ",")
}

func TestStaleDisagreement(t *testing.T) {
	in := baseStale()
	s := evaluateStale(in)
	if s == nil {
		t.Fatal("a hold thesis against an overvalued report is out of date")
	}
	if rules(s) != "direction,targets" {
		t.Fatalf("rules %q", rules(s))
	}
	if s.Short != "the 13 Oct research disagrees (overvalued vs hold; value 1.67 to 7.23 vs the 9.77 target)" {
		t.Fatalf("short %q", s.Short)
	}
	if s.Sentence != "Out of date: "+s.Short+"; rebuild to refresh." || s.ReportID != "r9" || s.AgeDays != 63 {
		t.Fatalf("sentence %q age %d", s.Sentence, s.AgeDays)
	}
	for _, r := range s.Reasons {
		if strings.ContainsAny(r.Text+r.Short, "\u2013\u2014") {
			t.Fatalf("no dashes: %q", r.Text)
		}
	}
}

func TestStaleNeedsANewerReport(t *testing.T) {
	in := baseStale()
	in.R.At = in.V.At.Add(-time.Hour)
	if s := evaluateStale(in); s != nil {
		t.Fatalf("an older report never makes it out of date: %+v", s)
	}
	in = baseStale()
	in.V.ReportID = "r9"
	if s := evaluateStale(in); s != nil {
		t.Fatalf("the report it was built from never makes it out of date: %+v", s)
	}
	in = baseStale()
	in.R = nil
	if evaluateStale(in) != nil {
		t.Fatal("no report, nothing to compare")
	}
}

func TestStaleAgreementStands(t *testing.T) {
	// avoid against overvalued, no target: agreement.
	in := baseStale()
	in.V.Stance, in.V.TargetMid, in.V.Upside = "avoid", nil, nil
	if s := evaluateStale(in); s != nil {
		t.Fatalf("agreeing research: %+v", s)
	}
	// hold against neutral with the target inside the range.
	in = baseStale()
	in.R.Direction, in.R.ValueWord, in.V.TargetMid = "neutral", "neutral", fp(6.9)
	if s := evaluateStale(in); s != nil {
		t.Fatalf("neutral research with the target in range: %+v", s)
	}
}

func TestStaleDirectionBothWays(t *testing.T) {
	for _, c := range []struct {
		stance, dir string
		want        bool
	}{
		{"accumulate", "overvalued", true}, {"hold", "overvalued", true}, {"trim", "undervalued", true}, {"exit", "undervalued", true},
		{"avoid", "undervalued", true}, {"avoid", "overvalued", false}, {"hold", "undervalued", false}, {"accumulate", "neutral", false},
	} {
		in := baseStale()
		in.V.Stance, in.R.Direction, in.R.ValueWord, in.V.TargetMid, in.V.Upside = c.stance, c.dir, "", nil, nil
		got := evaluateStale(in) != nil
		if got != c.want {
			t.Errorf("%s vs %s: got %v", c.stance, c.dir, got)
		}
	}
}

func TestStaleValuationFlip(t *testing.T) {
	in := baseStale()
	in.V.Stance, in.V.TargetMid, in.V.Upside = "avoid", nil, fp(25)
	in.R.Direction = "neutral"
	s := evaluateStale(in)
	if rules(s) != "valuation" || !strings.Contains(s.Short, "overvalued vs 25% upside") {
		t.Fatalf("upside against an overvalued verdict: %+v", s)
	}
	in.V.Upside = fp(-30)
	in.R.ValueWord = "strongly undervalued"
	if s = evaluateStale(in); rules(s) != "valuation" || !strings.Contains(s.Short, "strongly undervalued vs 30% downside") {
		t.Fatalf("downside against an undervalued verdict: %+v", s)
	}
	in.V.Upside = fp(5)
	if s = evaluateStale(in); s != nil {
		t.Fatalf("a small upside is no verdict: %+v", s)
	}
}

func TestStaleSupersededFigures(t *testing.T) {
	in := baseStale()
	in.Days = 90 // the age rule apart
	in.V.Stance, in.V.TargetMid, in.V.Upside = "avoid", nil, nil
	in.R.Cited = []staleFiling{{Form: "10-Q", Filed: day("2026-08-13"), Accession: "0000000001-26-000001"}, {Form: "4", Filed: day("2026-09-01")},
		{Form: "10-K", Filed: day("2026-03-01")}}
	s := evaluateStale(in)
	if rules(s) != "filings" || s.Short != "the 13 Oct research disagrees (newer 10-Q)" {
		t.Fatalf("a cited 10-Q filed after the thesis: %+v", s)
	}
	if !strings.Contains(s.Reasons[0].Text, "the 10-Q filed 13 Aug, after this version was written on 10 Aug") {
		t.Fatalf("text %q", s.Reasons[0].Text)
	}
	// a cited filing of unknown form, dated after: counts, named as a filing
	in.R.Cited = []staleFiling{{Filed: day("2026-09-14")}}
	if s = evaluateStale(in); rules(s) != "filings" || !strings.Contains(s.Reasons[0].Text, "the SEC filing filed 14 Sep") {
		t.Fatalf("unknown form: %+v", s)
	}
	// filed on the thesis's own day: not newer
	in.R.Cited = []staleFiling{{Form: "8-K", Filed: day("2026-08-10")}}
	if s = evaluateStale(in); s != nil {
		t.Fatalf("same day filing: %+v", s)
	}
}

func TestStaleAgeWithMaterialFilings(t *testing.T) {
	in := baseStale()
	in.V.Stance, in.V.TargetMid, in.V.Upside = "avoid", nil, nil // agrees
	in.Filings = []staleFiling{{Form: "8-K", Items: "2.02,9.01", Filed: day("2026-08-13"), Accession: "a1"}, {Form: "8-K", Items: "8.01", Filed: day("2026-09-01"), Accession: "a2"}}
	s := evaluateStale(in)
	if rules(s) != "age_filings" || !strings.HasPrefix(s.Short, "written 63 days ago, 8-K since") {
		t.Fatalf("old with a results 8-K since: %+v", s)
	}
	if !strings.Contains(s.Reasons[0].Text, "the 8-K (results) filed 13 Aug came after it") {
		t.Fatalf("text %q", s.Reasons[0].Text)
	}
	// younger than the knob: not on age
	in.Days = 90
	if s = evaluateStale(in); s != nil {
		t.Fatalf("younger than the limit: %+v", s)
	}
	// old, but only an 8-K without results since
	in.Days = 45
	in.Filings = in.Filings[1:]
	if s = evaluateStale(in); s != nil {
		t.Fatalf("no material filing: %+v", s)
	}
	// the default when the knob reads zero
	in.Days = 0
	in.Filings = []staleFiling{{Form: "10-Q", Filed: day("2026-08-13"), Accession: "q"}}
	if s = evaluateStale(in); rules(s) != "age_filings" {
		t.Fatalf("default 45 days: %+v", s)
	}
}

func TestEDGARNamesCitedFilings(t *testing.T) {
	url := "https://www.sec.gov/Archives/edgar/data/1234567/000119312526349288/fict-20260630.htm"
	if a := accessionOf(url); a != "0001193125-26-349288" {
		t.Fatalf("accession %q", a)
	}
	if accessionOf("https://ir.fictional.example/x") != "" {
		t.Fatal("not an archive url")
	}
	cited := []staleFiling{{Accession: "0001193125-26-349288"}, {Accession: "0001193125-26-349288", Filed: day("2026-08-13")}, {Filed: day("2026-09-01")}}
	got := withEDGAR(cited, []staleFiling{{Form: "10-Q", Filed: day("2026-08-13"), Accession: "0001193125-26-349288"}})
	if len(got) != 2 || got[0].Form != "10-Q" || !got[0].Filed.Equal(day("2026-08-13")) {
		t.Fatalf("named %+v", got)
	}
}

func TestStaleStateRanks(t *testing.T) {
	if deriveThesisState(thesisFacts{Kind: "stock", Listed: true, Current: "active", Stale: true, Tripping: 1}) != ThesisOutOfDate {
		t.Fatal("out of date over tripping")
	}
	if deriveThesisState(thesisFacts{Kind: "stock", Listed: true, Current: "broken", Stale: true}) != ThesisBroken {
		t.Fatal("broken over out of date")
	}
	if deriveThesisState(thesisFacts{Kind: "stock", Listed: true, Current: "active", Stale: true, Proposed: true}) != ThesisProposed {
		t.Fatal("a proposed successor over out of date")
	}
	if ThesisWord(ThesisOutOfDate) != "Thesis out of date" {
		t.Fatal("chip word")
	}
}
