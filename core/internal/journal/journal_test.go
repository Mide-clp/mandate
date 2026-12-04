package journal

import (
	"strings"
	"testing"
)

func TestSentences(t *testing.T) {
	ref := Ref{RunID: 27, Line: 2, Name: "No token too big"}
	r26 := Ref{RunID: 26, Line: 2, Name: "No token too big"}
	r25 := Ref{RunID: 25, Line: 2, Name: "No token too big"}
	cases := []struct {
		e    Entry
		kind Kind
		want string
	}{
		{InvestigatedOf(ref, 0.84, "propose"), Investigated, `The agent looked into "No token too big" at an AI cost of $0.84. It chose a fix.`},
		{ProposedOf(ref, 12, "B", "124,000", "ORBT", "USDC"), Proposed, `The agent proposed a fix for "No token too big": sell 124,000 ORBT for USDC. It waits for the signers to approve or reject it in Squads. The agent can never sign or move money.`},
		{DeclinedOf(r26, "The pool is too thin to sell into."), Declined, `The agent looked into "No token too big" and decided to propose nothing: the pool is too thin to sell into. Nothing was proposed.`},
		{EscalatedOf(ref, "The move is market-wide"), Escalated, `The agent looked into "No token too big" and asked the signers to decide, without a fix: the move is market-wide.`},
		{HeldOf(r25, []string{"$1,290,301"}), Held, `The agent stopped looking into "No token too big": its note had 1 number it could not source. Nothing was proposed.`},
		{WaitedForYouOf(ref, 1.2, 1), WaitedForYou, `Looking into "No token too big" waits for you: it is estimated at $1.20, above your approval amount of $1.00.`},
		{WaitedForYouOf(ref, 1.2, 0), WaitedForYou, `Looking into "No token too big" waits for you: it is estimated at $1.20, and you approve every look first.`},
		{SkippedOf(ref, ""), Skipped, `You skipped looking into "No token too big". The rule stays broken.`},
		{SkippedOf(Ref{RunID: 27, Line: 2}, "[Operator Name]"), Skipped, `[Operator Name] skipped looking into this rule. The rule stays broken.`},
		{NotFiledOf(ref, 13, "no agent key is set"), NotFiled, `The fix for "No token too big" was not proposed: no agent key is set. Nothing was signed or moved.`},
		{ApprovedSpendOf(ref, 1.2, "you"), ApprovedSpend, `You approved looking into "No token too big" at an estimated $1.20.`},
	}
	seen := map[Kind]bool{}
	for _, c := range cases {
		if c.e.Kind != c.kind || c.e.Sentence != c.want {
			t.Errorf("%s: %q, want %q", c.kind, c.e.Sentence, c.want)
		}
		if c.e.Detail["line"] != 2 || c.e.RunID == 0 {
			t.Errorf("%s: detail %v run %d", c.kind, c.e.Detail, c.e.RunID)
		}
		for _, banned := range []string{"error", "alert", " I ", "!", "§", "investigation ", "proposal ", "plan ", "memo", "clause", "breach"} {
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
