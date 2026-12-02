package journal

import (
	"strings"
	"testing"
)

func TestSentences(t *testing.T) {
	ref := Ref{RunID: 27, Line: 2}
	cases := []struct {
		e    Entry
		kind Kind
		want string
	}{
		{InvestigatedOf(ref, 0.84, "propose"), Investigated, "The agent investigated §2 in investigation 27 at a cost of $0.84. The memo decides to propose."},
		{ProposedOf(ref, 12, "B", "124,000", "ORBT", "USDC"), Proposed, "The agent proposed plan B for §2 in proposal 12: sell 124,000 ORBT for USDC. It waits for the signers; the agent cannot approve or execute it."},
		{DeclinedOf(Ref{RunID: 26, Line: 2}, "The pool is too thin to sell into."), Declined, "The agent declined to act on §2 in investigation 26: the pool is too thin to sell into. Nothing was signed or sent."},
		{EscalatedOf(ref, "The move is market-wide"), Escalated, "The agent escalated §2 to the signers without a plan in investigation 27: the move is market-wide."},
		{HeldOf(Ref{RunID: 25, Line: 2}, []string{"$1,290,301"}), Held, "Investigation 25 on §2 was held: the memo had 1 number with no source. Nothing was proposed."},
		{WaitedForYouOf(ref, 1.2, 1), WaitedForYou, "Investigation 27 on §2 waits for you: it is estimated at $1.20, above your approval amount of $1.00."},
		{WaitedForYouOf(ref, 1.2, 0), WaitedForYou, "Investigation 27 on §2 waits for you: it is estimated at $1.20, and every investigation asks first."},
		{SkippedOf(ref, ""), Skipped, "You skipped investigation 27 on §2. The clause stays breached."},
		{SkippedOf(ref, "[Operator Name]"), Skipped, "[Operator Name] skipped investigation 27 on §2. The clause stays breached."},
		{NotFiledOf(ref, 13, "no agent key is set"), NotFiled, "Proposal 13 for §2 was not filed: no agent key is set. Nothing was signed or sent."},
		{ApprovedSpendOf(ref, 1.2, "you"), ApprovedSpend, "You approved investigation 27 on §2 at an estimated $1.20."},
	}
	seen := map[Kind]bool{}
	for _, c := range cases {
		if c.e.Kind != c.kind || c.e.Sentence != c.want {
			t.Errorf("%s: %q, want %q", c.kind, c.e.Sentence, c.want)
		}
		if c.e.Detail["line"] != 2 || c.e.RunID == 0 {
			t.Errorf("%s: detail %v run %d", c.kind, c.e.Detail, c.e.RunID)
		}
		for _, banned := range []string{"error", "alert", " I ", "!"} {
			if strings.Contains(c.e.Sentence, banned) {
				t.Errorf("%s: sentence uses %q", c.kind, banned)
			}
		}
		seen[c.kind] = true
	}
	for _, k := range Kinds {
		if !seen[k] {
			t.Errorf("kind %s has no test", k)
		}
	}
}
