package portfolio

// The one-line verdict on the asset page (the asset page redesign, 18 Oct
// 2026). The audit found three signals on one asset with nothing settling
// them: the position thesis "holds", the research thesis "broken", the
// report "overvalued, avoid". The core writes the sentence that puts them
// together, as it writes every sentence the console shows:
//
//	"Thesis intact. Research turned: Overvalued, Avoid (15 Oct). Review the position."

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// VerdictInput is what the sentence is made from. LockState is the position
// thesis's state ("" when nothing is locked); ThesisState the standing
// research thesis's (thesis_view.go states, "" when none); Stance and
// Conviction the research thesis's rating; ValueWord the latest report's
// valuation word (undervalued, neutral, overvalued) and ResearchedAt its
// date.
type VerdictInput struct {
	Held         bool
	LockState    string
	BrokenCount  int
	TrippingN    int
	ThesisState  string
	Stance       string
	Conviction   *int
	ValueWord    string
	ResearchedAt *time.Time
}

func verdictWord(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "_", " "))
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// bearishRating is a rating that argues against holding.
func bearishRating(stance string) bool {
	switch strings.ToLower(strings.TrimSpace(stance)) {
	case "avoid", "sell", "reduce", "trim", "exit", "underweight", "short":
		return true
	}
	return false
}

// ratingWords is "Overvalued, Hold (15 Oct)": the valuation word, then the
// rating, then the report's date; "" when the research said neither.
func ratingWords(in VerdictInput) string {
	var parts []string
	if w := verdictWord(in.ValueWord); w != "" {
		parts = append(parts, w)
	}
	if s := verdictWord(in.Stance); s != "" {
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return ""
	}
	out := strings.Join(parts, ", ")
	if in.ResearchedAt != nil {
		out += " (" + in.ResearchedAt.UTC().Format("2 Jan") + ")"
	}
	return out
}

func conditions(n int) string {
	if n == 1 {
		return "1 condition"
	}
	return strconv.Itoa(n) + " conditions"
}

// VerdictLine is the sentence. It leads with the position thesis for a held
// asset (what you bought on), then what the research says now, then the one
// thing to do; for an asset not held it leads with the research thesis.
func VerdictLine(in VerdictInput) string {
	rating := ratingWords(in)
	turned := in.ThesisState == ThesisBroken || bearishRating(in.Stance) || strings.EqualFold(in.ValueWord, "overvalued")
	research := ""
	switch {
	case rating == "" && in.ThesisState == "":
		research = "Not researched yet."
	case rating == "":
		research = "Research gives no rating yet."
	case turned:
		research = "Research turned: " + rating + "."
	default:
		research = "Research rates it " + rating + "."
	}
	if in.Held && in.LockState != "" {
		switch in.LockState {
		case LockBroken:
			lead := "Position thesis broken"
			if in.BrokenCount > 0 {
				lead += ": " + conditions(in.BrokenCount) + " failed"
			}
			return lead + ". " + research + " Close the position, or keep it open with a reason."
		case LockFailing, LockTripping:
			n := in.TrippingN
			if n < 1 {
				n = 1
			}
			return "Position thesis at risk: " + conditions(n) + " failing. " + research + " Watch the next check."
		case LockUnchecked:
			return "Position thesis locked, not checked yet. " + research
		default:
			if turned {
				return "Position thesis intact. " + research + " Review the position."
			}
			return "Position thesis intact. " + research
		}
	}
	if in.Held {
		return "Open position with no thesis locked. " + research + " Lock a thesis to have it checked."
	}
	switch in.ThesisState {
	case ThesisBroken:
		return "Research thesis broken. " + research
	case ThesisTripping:
		return "Research thesis at risk. " + research
	case ThesisActive, ThesisOutOfDate:
		return "Research thesis intact. " + research
	}
	return research
}

// latestValueWord is the newest report's valuation word and date.
func latestValueWord(ctx context.Context, pool *pgxpool.Pool, sid string) (string, *time.Time) {
	var w string
	var at time.Time
	if err := pool.QueryRow(ctx, `select coalesce(value_word, ''), created_at from reports where subject_id = $1 order by created_at desc limit 1`, sid).Scan(&w, &at); err != nil {
		return "", nil
	}
	return w, &at
}

// verdictFor fills the view's verdict line from what the view already read.
func verdictFor(ctx context.Context, pool *pgxpool.Pool, sid string, v *ThesisView, held bool) string {
	in := VerdictInput{Held: held}
	if v.Trade != nil {
		in.LockState = v.Trade.State
		in.BrokenCount = len(v.Trade.Broken)
		for _, c := range v.Trade.Conditions {
			if c.State == "tripping" || c.State == "broken" {
				in.TrippingN++
			}
		}
	}
	cur := v.Current
	if v.Research != nil {
		cur = v.Research
	}
	if cur != nil {
		in.Stance, in.Conviction = cur.Stance, cur.Conviction
		in.ThesisState = ThesisActive
		if cur.Status == "broken" {
			in.ThesisState = ThesisBroken
		} else {
			for _, p := range cur.Predicates {
				if p.State == "tripping" || p.State == "breached" {
					in.ThesisState = ThesisTripping
				}
			}
		}
	}
	in.ValueWord, in.ResearchedAt = latestValueWord(ctx, pool, sid)
	return VerdictLine(in)
}
