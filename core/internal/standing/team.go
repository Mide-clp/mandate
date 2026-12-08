package standing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mide-clp/mandate/internal/holdings"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/review"
	"github.com/mide-clp/mandate/internal/store"
)

// TeamRead is what Solana shows of the team beside the treasury row: the
// waiting time and how many of its own Squads transactions it signed in
// the last 30 days.
type TeamRead struct {
	TimeLockSeconds uint32
	Activity30d     int
	// ActivityKnown is false when the transactions could not all be read.
	ActivityKnown bool
	At            time.Time
}

// ActivityDays is how far back the team's activity is counted.
const ActivityDays = 30

// belowStandard is the treasury's threshold as "1 of 2" when one signer
// alone can move it, else "".
func belowStandard(tr store.Treasury) string {
	if tr.Status != "ok" || tr.Threshold != 1 || tr.Signers() < 2 {
		return ""
	}
	return fmt.Sprintf("%d of %d", tr.Threshold, tr.Signers())
}

// signersMark is the mark a later wake compares: the threshold when one
// signer alone can move the treasury.
func (s *Service) signersMark(ctx context.Context, teamID int64) string {
	tr, err := s.Store.TreasuryOf(ctx, teamID)
	if err != nil {
		return ""
	}
	return belowStandard(tr)
}

// teamBlock reads the team's own facts and stores each as a fact the
// review may cite. A part Solana could not give is left out.
func (s *Service) teamBlock(ctx context.Context, teamID int64) (*review.Team, error) {
	tr, err := s.Store.TreasuryOf(ctx, teamID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if tr.Status != "ok" || tr.Multisig == "" {
		return nil, nil
	}
	sc := store.Scope{TeamID: teamID}
	at := s.now()
	if tr.ReadAt != nil {
		at = tr.ReadAt.UTC()
	}
	ids := []int64{}
	chain := func(name, label string, v *float64, text *string, unit string, when time.Time) (int64, error) {
		id, err := s.Store.AddChain(ctx, sc, store.ChainFact{Name: name, Label: label, Subject: tr.Multisig, SubjectLabel: "the team", Unit: unit,
			Value: v, Text: text, At: when})
		if err == nil {
			ids = append(ids, id)
		}
		return id, err
	}
	signers := tr.Signers()
	th, sg := float64(tr.Threshold), float64(signers)
	thID, err := chain("threshold", "Signers who must approve", &th, nil, "count", at)
	if err != nil {
		return nil, err
	}
	sgID, err := chain("signers", "Members who can approve", &sg, nil, "count", at)
	if err != nil {
		return nil, err
	}
	var lockID, actID int64
	if s.ReadTeam != nil {
		rd, err := s.ReadTeam(ctx, tr.Multisig)
		if err == nil {
			when := rd.At.UTC()
			if when.IsZero() {
				when = s.now()
			}
			if rd.TimeLockSeconds == 0 {
				none := "no waiting time"
				lockID, err = chain("time_lock", "Waiting time before money moves", nil, &none, "hours", when)
			} else {
				h := float64(rd.TimeLockSeconds) / 3600
				lockID, err = chain("time_lock", "Waiting time before money moves", &h, nil, "hours", when)
			}
			if err != nil {
				return nil, err
			}
			if rd.ActivityKnown {
				n := float64(rd.Activity30d)
				if actID, err = chain("squads_transactions_30d", fmt.Sprintf("Squads transactions in the last %d days", ActivityDays), &n, nil, "count", when); err != nil {
					return nil, err
				}
			}
		}
	}
	facts, err := s.Store.ToolFacts(ctx, teamID, ids)
	if err != nil {
		return nil, err
	}
	get := func(id int64) *review.Fact {
		if f, ok := facts[id]; ok {
			return toFact(f)
		}
		return nil
	}
	t := &review.Team{From: fmt.Sprintf("%d of %d", tr.Threshold, signers), BelowStandard: belowStandard(tr) != "",
		Threshold: get(thID), Signers: get(sgID), TimeLock: get(lockID), Activity: get(actID), Members: []string{}}
	var ms []struct {
		Address     string   `json:"address"`
		Permissions []string `json:"permissions"`
	}
	_ = json.Unmarshal(tr.Members, &ms)
	for _, m := range ms {
		for _, p := range m.Permissions {
			if p == "vote" {
				t.Members = append(t.Members, notes.ShortAddress(m.Address))
				break
			}
		}
	}
	return t, nil
}

// researchWords is what Mandate's research says of a coin, in words with
// no figures.
func researchWords(c holdings.ConditionsSum, ok bool) string {
	if !ok || c.Total == 0 {
		return "Mandate has not researched this coin yet."
	}
	switch c.Worst() {
	case notes.Broken:
		return "Mandate's research on this coin: a condition it watches is broken."
	case notes.Close:
		return "Mandate's research on this coin: a condition it watches is close to its limit."
	case notes.Holds:
		return "Mandate's research on this coin: every condition it watches holds."
	}
	return "Mandate's research on this coin has not checked its conditions yet."
}
