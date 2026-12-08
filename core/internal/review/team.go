package review

import (
	"fmt"
	"strings"

	"github.com/mide-clp/mandate/internal/memo"
)

// Team is what the review reads about the team itself: who signs, how many
// must approve, the waiting time, and how busy the team has been. Each
// figure is a stored fact read from Solana.
type Team struct {
	// From is the threshold as read, "1 of 2".
	From string `json:"from"`
	// BelowStandard is true when one signer alone can move the treasury;
	// the review then answers on the signers.
	BelowStandard bool  `json:"below_standard"`
	Threshold     *Fact `json:"threshold"`
	Signers       *Fact `json:"signers"`
	TimeLock      *Fact `json:"time_lock"`
	// Activity is how many of the team's own Squads transactions Solana
	// shows in the last 30 days.
	Activity *Fact `json:"activity"`
	// Members are the signers' short keys.
	Members []string `json:"members"`
}

func (t *Team) facts() []*Fact {
	if t == nil {
		return nil
	}
	return []*Fact{t.Threshold, t.Signers, t.TimeLock, t.Activity}
}

// Decisions on the signers.
const (
	SignersPropose = "propose"
	SignersWatch   = "watch"
	SignersDecline = "decline"
)

// SignersAnswer is the review's answer on the signers: propose raising the
// threshold, watch, or decline (suggest no change), with its reasons.
type SignersAnswer struct {
	Decision string  `json:"decision"`
	Why      string  `json:"why"`
	FactIDs  []int64 `json:"fact_ids"`
}

// checkSigners checks the signers answer against the digest. It returns
// the refusal reason ("" when accepted) and the number check.
func checkSigners(a *SignersAnswer, d Digest, facts map[int64]memo.Fact, known []memo.Known) (string, memo.Check) {
	if d.Team == nil || !d.Team.BelowStandard {
		return "", memo.Check{OK: true}
	}
	if a == nil {
		return "The reply gave no answer on the signers.", memo.Check{OK: true}
	}
	chk := memo.CheckNumbers([]memo.Paragraph{{N: 1, Text: a.Why, FactIDs: a.FactIDs}}, facts, known)
	switch a.Decision {
	case SignersPropose, SignersWatch, SignersDecline:
	default:
		return fmt.Sprintf("The signers answer %q is not one of propose, watch or decline.", a.Decision), chk
	}
	if strings.TrimSpace(a.Why) == "" {
		return "The signers answer gives no reason.", chk
	}
	for _, id := range a.FactIDs {
		if _, ok := facts[id]; !ok {
			return fmt.Sprintf("The signers answer cites fact %d, which is not in the digest.", id), chk
		}
	}
	return "", chk
}

// SignersWords is the summary's sentence for a signers decision.
func SignersWords(decision string) string {
	switch decision {
	case SignersPropose:
		return "On the signers, it suggests that more of them approve."
	case SignersWatch:
		return "On the signers, it suggests no change yet and keeps watching."
	case SignersDecline:
		return "On the signers, it suggests no change."
	}
	return ""
}
