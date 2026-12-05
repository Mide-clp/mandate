package portfolio

import (
	"testing"
	"time"
)

// Every pair of position thesis state and research rating gets one plain
// sentence that settles them, leading with what you bought on.
func TestVerdictLine(t *testing.T) {
	at := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	two := 2
	for _, c := range []struct {
		name string
		in   VerdictInput
		want string
	}{
		{"held, intact, research agrees", VerdictInput{Held: true, LockState: LockHolding, ThesisState: ThesisActive, Stance: "hold", Conviction: &two, ValueWord: "undervalued", ResearchedAt: &at},
			"Position thesis intact. Research rates it Undervalued, Hold (15 Oct)."},
		{"held, intact, research turned", VerdictInput{Held: true, LockState: LockHolding, ThesisState: ThesisBroken, Stance: "avoid", ValueWord: "overvalued", ResearchedAt: &at},
			"Position thesis intact. Research turned: Overvalued, Avoid (15 Oct). Review the position."},
		{"held, intact, valuation turned only", VerdictInput{Held: true, LockState: LockHolding, ThesisState: ThesisActive, Stance: "hold", ValueWord: "overvalued", ResearchedAt: &at},
			"Position thesis intact. Research turned: Overvalued, Hold (15 Oct). Review the position."},
		{"held, broken", VerdictInput{Held: true, LockState: LockBroken, BrokenCount: 1, ThesisState: ThesisActive, Stance: "hold", ValueWord: "undervalued", ResearchedAt: &at},
			"Position thesis broken: 1 condition failed. Research rates it Undervalued, Hold (15 Oct). Close the position, or keep it open with a reason."},
		{"held, broken, research turned too", VerdictInput{Held: true, LockState: LockBroken, BrokenCount: 2, ThesisState: ThesisBroken, Stance: "exit", ResearchedAt: &at},
			"Position thesis broken: 2 conditions failed. Research turned: Exit (15 Oct). Close the position, or keep it open with a reason."},
		{"held, at risk", VerdictInput{Held: true, LockState: LockTripping, TrippingN: 1, Stance: "accumulate", ValueWord: "neutral"},
			"Position thesis at risk: 1 condition failing. Research rates it Neutral, Accumulate. Watch the next check."},
		{"held, failing", VerdictInput{Held: true, LockState: LockFailing, TrippingN: 2, Stance: "trim"},
			"Position thesis at risk: 2 conditions failing. Research turned: Trim. Watch the next check."},
		{"held, unchecked", VerdictInput{Held: true, LockState: LockUnchecked, Stance: "hold"},
			"Position thesis locked, not checked yet. Research rates it Hold."},
		{"held, no lock", VerdictInput{Held: true, Stance: "hold", ValueWord: "undervalued"},
			"Open position with no thesis locked. Research rates it Undervalued, Hold. Lock a thesis to have it checked."},
		{"watchlist, intact", VerdictInput{ThesisState: ThesisActive, Stance: "accumulate", ValueWord: "undervalued", ResearchedAt: &at},
			"Research thesis intact. Research rates it Undervalued, Accumulate (15 Oct)."},
		{"watchlist, at risk", VerdictInput{ThesisState: ThesisTripping, Stance: "hold"},
			"Research thesis at risk. Research rates it Hold."},
		{"watchlist, broken", VerdictInput{ThesisState: ThesisBroken, Stance: "avoid"},
			"Research thesis broken. Research turned: Avoid."},
		{"researched, no thesis", VerdictInput{ValueWord: "neutral", ResearchedAt: &at},
			"Research rates it Neutral (15 Oct)."},
		{"idea", VerdictInput{}, "Not researched yet."},
	} {
		if got := VerdictLine(c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
