package api

// The AI services' own caps and switches in the operator's words, for the
// pages that show waiting jobs (13 Oct 2026; the operator saw "$1.96 of
// $2.65 today" in Controls while six signed-off deep dives sat queued behind
// DeepSeek's own $2.00 cap and a switched off Anthropic, and read the raw
// "waiting: agent_research: deepseek/deepseek-flash: service over its own
// cap; anthropic/claude-haiku-5-5: turned off by you"). The words come from
// controls.Blocks; the raw reason stays on each row for the detail.

import (
	"context"
	"strconv"
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/controls"
	"github.com/mide-clp/mandate/research/core/internal/queue"
)

// yourServiceWait is how many of the operator's own jobs (queued by you or
// approved at sign-off) wait because every AI service they may use is at
// its own cap or off, for the top bar and What needs you.
type yourServiceWait struct {
	Count int `json:"count"`
	// Sentence: "6 deep dives wait for an AI service: DeepSeek's cap is
	// reached and Anthropic is off."
	Sentence string `json:"sentence"`
	// Pill: the top bar's few words, "6 wait for AI".
	Pill string `json:"pill"`
	// Fix: "Raise DeepSeek's cap or turn Anthropic on", Until the reset that
	// frees it, if one does.
	Fix   string         `json:"fix"`
	Until string         `json:"until,omitempty"`
	Kinds map[string]int `json:"kinds"`
}

// yourWait reads the operator's queued jobs of the blocked kinds; nil when
// none waits (or the services cannot be read).
func (s *Server) yourWait(ctx context.Context, sb *controls.ServiceBoard) *yourServiceWait {
	if sb == nil || len(sb.Blocks) == 0 {
		return nil
	}
	kinds := make([]string, 0, len(sb.Blocks))
	for k := range sb.Blocks {
		kinds = append(kinds, k)
	}
	rows, err := s.pool.Query(ctx, `select kind, count(*)::int from jobs where status = 'queued' and queued_by = 'you' and kind = any($1) group by kind`, kinds)
	if err != nil {
		return nil
	}
	defer rows.Close()
	w := &yourServiceWait{Kinds: map[string]int{}}
	top, topN := "", 0
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) != nil {
			continue
		}
		w.Kinds[k] = n
		w.Count += n
		if n > topN || (n == topN && k < top) {
			top, topN = k, n
		}
	}
	if w.Count == 0 {
		return nil
	}
	w.Sentence = queue.ServiceWaitSentence(w.Kinds, sb.Blocks)
	w.Pill = strconv.Itoa(w.Count) + " wait for AI"
	if w.Count == 1 {
		w.Pill = "1 waits for AI"
	}
	bl := sb.Blocks[top]
	w.Fix, w.Until = bl.Fix, bl.Until
	return w
}

// jobWaitWords puts a queued job's wait in plain words: its kind's service
// hold when there is one, else its own "waiting: ..." reason read against
// the services now. ok is false when there is nothing to say.
func jobWaitWords(kind, raw string, sb *controls.ServiceBoard) (why, next string, ok bool) {
	if sb != nil && queue.IsWaiting(raw) {
		if _, held := sb.Blocks[kind]; !held {
			if sw, moved := sb.Switches[kind]; moved && queue.ServiceReason(raw) {
				// it waited for a service that is capped or off; another one
				// with room runs it now
				return "It can run now: " + sw.Sentence, "Starts when a researcher is free", true
			}
		}
	}
	if sb != nil {
		if bl, held := sb.Blocks[kind]; held {
			next = "Starts when you " + lowerFirst(bl.Fix)
			if bl.Until != "" {
				next = "Starts at " + bl.Until + ", or when you " + lowerFirst(bl.Fix)
			}
			// the cause alone: Next says when it starts
			why, _, _ := strings.Cut(bl.Sentence, " It starts")
			return why, next, true
		}
	}
	if !queue.IsWaiting(raw) {
		return "", "", false
	}
	provs := map[string]queue.Provider{}
	if sb != nil {
		queue.AddCaps(provs, sb.Services)
	}
	w := queue.ReadWait(raw, provs)
	if w.Resolved {
		return "Was waiting: " + lowerFirst(w.Reason) + ". It can run now.", "Starts when a researcher is free", true
	}
	return "Waiting: " + lowerFirst(w.Reason) + ".", "Tried again on its own", true
}
