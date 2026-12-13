package research

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mide-clp/mandate/internal/notes"
)

// A coin's daily note is checked every day. When one of its conditions
// goes from holding to broken, the engine is told, and it researches the
// coin again inside its own limits (how many a day, how long since the
// coin's last research, never a coin's first research). The new research
// keeps the earlier conclusions unless a fact newer than the earlier
// research supports a change. Nothing here starts research itself, and the
// note is left as it was written.

// reasonNoteBreak is the engine's name for research started again because a
// condition of the coin's note broke.
const reasonNoteBreak = "note_condition_broken"

// SendBreaks tells the engine which note conditions are broken now, the
// whole set each time, so one that holds again is taken back. Only coins
// the engine was sent are named. It returns how many were sent.
func (s *Seam) SendBreaks(ctx context.Context, breaks []notes.Break) (int, error) {
	if s == nil || s.token() == "" {
		return 0, ErrOff
	}
	rows, err := s.cfg.Pool.Query(ctx, `select mint, subject_id from mandate.research_subject`)
	if err != nil {
		return 0, err
	}
	subject := map[string]string{}
	for rows.Next() {
		var mint, id string
		if err := rows.Scan(&mint, &id); err != nil {
			rows.Close()
			return 0, err
		}
		subject[mint] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	type broken struct {
		SubjectID   string    `json:"subject_id"`
		ConditionID int64     `json:"condition_id"`
		Sentence    string    `json:"sentence"`
		Limit       string    `json:"limit"`
		Reading     string    `json:"reading"`
		BrokeAt     time.Time `json:"broke_at"`
	}
	set := []broken{}
	for _, b := range breaks {
		if id := subject[b.Mint]; id != "" && strings.TrimSpace(b.Sentence) != "" {
			set = append(set, broken{id, b.ConditionID, b.Sentence, b.Limit, b.Number, b.BrokeAt.UTC()})
		}
	}
	if err := s.call(ctx, writeTimeout, http.MethodPut, "/api/note-breaks", map[string]any{"broken": set}, nil, http.StatusOK); err != nil {
		return 0, err
	}
	return len(set), nil
}

// Again says a coin was researched again because a condition of its note
// broke, and what came of it, in one or two plain sentences.
type Again struct {
	At   time.Time `json:"at"`
	Line string    `json:"line"`
}

// againRow is one row of the engine's log of research started again.
type againRow struct {
	Reason     string     `json:"reason"`
	Outcome    *string    `json:"outcome"`
	FinishedAt *time.Time `json:"finished_at"`
	Detail     struct {
		Sentence string `json:"sentence"`
	} `json:"detail"`
	OutcomeDetail *struct {
		Changes []againChange `json:"changes"`
	} `json:"outcome_detail"`
}

type againChange struct {
	What      string `json:"what"`
	Was       string `json:"was"`
	Now       string `json:"now"`
	Benchmark string `json:"benchmark"`
	Facts     []struct {
		Claim string `json:"claim"`
	} `json:"facts"`
}

// again reads the newest finished research that was started again on a coin
// because a condition of its note broke; nil when there is none.
func (s *Seam) again(ctx context.Context, subject, sym string) *Again {
	var rows []againRow
	if err := s.call(ctx, readTimeout, http.MethodGet, "/api/rerearch?subject_id="+url.QueryEscape(subject), nil, &rows, http.StatusOK); err != nil {
		return nil
	}
	for _, r := range rows { // newest first
		if r.Reason == reasonNoteBreak && r.Outcome != nil && r.FinishedAt != nil {
			return &Again{At: r.FinishedAt.UTC(), Line: againLine(r, sym)}
		}
	}
	return nil
}

// viewWords are the engine's three calls in the page's words.
var viewWords = map[string]string{"undervalued": "ahead of", "overvalued": "behind", "neutral": "level with"}

// againLine is the line the coin page shows: when, which condition, and
// what changed with the new fact it rests on, or that nothing changed.
func againLine(r againRow, sym string) string {
	if sym == "" {
		sym = "this coin"
	}
	at := r.FinishedAt.UTC()
	s := fmt.Sprintf("Mandate researched %s again on %s at %s UTC because a condition broke", sym, at.Format("2 Jan"), at.Format("15:04"))
	if c := tidySentence(r.Detail.Sentence, 140); c != "" {
		s += ": " + c
	}
	s += "."
	if *r.Outcome != "changed" || r.OutcomeDetail == nil || len(r.OutcomeDetail.Changes) == 0 {
		return s + " Nothing changed."
	}
	// the call first, then the value, then what would end the view
	ch := r.OutcomeDetail.Changes[0]
	for _, want := range []string{"conditions", "fair_value", "call"} {
		for _, c := range r.OutcomeDetail.Changes {
			if c.What == want {
				ch = c
			}
		}
	}
	bench := notes.BenchName(ch.Benchmark)
	switch {
	case ch.What == "call" && viewWords[ch.Was] != "" && viewWords[ch.Now] != "":
		s += fmt.Sprintf(" The longer view changed from %s %s to %s %s", viewWords[ch.Was], bench, viewWords[ch.Now], bench)
	case ch.What == "fair_value" && ch.Was != "" && ch.Now != "":
		s += fmt.Sprintf(" The price Mandate expects in its middle case changed from %s to %s", ch.Was, ch.Now)
	default:
		s += " What would end the longer view changed"
	}
	if len(ch.Facts) > 0 {
		if f := tidySentence(ch.Facts[0].Claim, 180); f != "" {
			return s + ", because of a new fact: " + f + "."
		}
	}
	return s + "."
}

// tidySentence is an engine sentence ready to sit inside the page's own:
// one line, no closing claim names, no full stop, at most max characters.
func tidySentence(t string, max int) string {
	t = strings.Join(strings.Fields(t), " ")
	t = strings.TrimSpace(claimIDs.ReplaceAllString(t, "$1"))
	t = strings.TrimRight(t, ". ")
	if utf8.RuneCountInString(t) > max {
		r := []rune(t)
		t = strings.TrimRight(string(r[:max]), " ,;:") + "…"
	}
	return t
}
