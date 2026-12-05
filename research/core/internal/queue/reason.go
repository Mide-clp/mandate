package queue

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Provider is one AI service as the queue needs it: switched on in
// Settings, and usable now (not in a cooldown).
type Provider struct {
	ID      string
	Enabled bool
	Usable  bool
	// OverCap: at its own daily or monthly cap now; CapWords names that
	// cap after "reached": "its own $2.00 cap for today".
	OverCap  bool
	CapWords string
}

// Wait is a waiting job's reason in plain words, and whether that reason
// still holds. The worker writes the reason as "waiting: <stage>: <what>"
// when it defers a job (db.requeue_job, db.park_job) and leaves it on the
// row until the job runs, so a reason can outlive its cause: the operator
// switches DeepSeek back on and the job still says every AI is off until it
// is tried again. Resolved is true when the cause is gone now.
type Wait struct {
	Reason   string `json:"reason"`   // "DeepSeek is turned off in Settings"
	Resolved bool   `json:"resolved"` // the cause no longer holds
	Since    string `json:"since,omitempty"`
	Parked   bool   `json:"parked"`
	Tries    int    `json:"tries,omitempty"`
}

var (
	reStage    = regexp.MustCompile(`^([a-z_]+): `)
	reItem     = regexp.MustCompile(`(?i)^(anthropic|deepseek|google|gemini)(?:/[^:]+)?: (.+)$`)
	reParked   = regexp.MustCompile(`(?i)parked after (\d+) tries`)
	reLastWhy  = regexp.MustCompile(`(?i)(?:last reason|reason): (.+)$`)
	stageNames = map[string]bool{"classify": true, "agent_research": true, "compile": true, "contrarian": true, "synthesis": true,
		"research": true, "scout": true, "stage": true, "single_shot": true, "thesis_build": true, "book_review": true, "predicate_check": true}
)

// InterruptedWords is how the queue, Activity and the run page say that a
// restart stopped a job and put it back in line (worker/worker/shutdown.py
// writes "interrupted by a restart, picked up again" on the job and its
// sessions). It is not a failure and counts as none.
const InterruptedWords = "Interrupted by a restart, picked up again"

// IsInterrupted reports whether a job's or session's error is the restart
// reason.
func IsInterrupted(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "interrupted by a restart")
}

// ServiceReason reports whether a deferral reason names AI services at
// their own cap or turned off (the words the worker writes when a step's
// list had nothing usable), so another service with room can take it.
func ServiceReason(raw string) bool {
	low := strings.ToLower(raw)
	return IsWaiting(raw) && (strings.Contains(low, "over its own cap") || strings.Contains(low, "turned off by you"))
}

// IsWaiting reports whether a job's error is a deferral reason.
func IsWaiting(raw string) bool { return strings.HasPrefix(strings.TrimSpace(raw), "waiting:") }

// ReadWait turns a "waiting: ..." reason into plain words and checks it
// against the AI services now. provs is keyed by provider id.
func ReadWait(raw string, provs map[string]Provider) Wait {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "waiting:"))
	var w Wait
	if m := reParked.FindStringSubmatch(text); m != nil {
		w.Parked = true
		w.Tries, _ = strconv.Atoi(m[1])
	}
	if strings.HasPrefix(strings.ToLower(text), "parked") {
		w.Parked = true
		if m := reLastWhy.FindStringSubmatch(text); m != nil {
			text = strings.TrimSpace(m[1])
		} else {
			text = ""
		}
	}
	text = strings.TrimPrefix(text, "waiting: ")
	if m := reStage.FindStringSubmatch(text); m != nil && stageNames[m[1]] {
		text = text[len(m[0]):]
	}
	w.Reason, w.Resolved = plainWait(text, provs)
	if w.Parked {
		park := "Parked"
		if w.Tries > 0 {
			park = "Parked after " + strconv.Itoa(w.Tries) + " tries"
		}
		if w.Reason == "" {
			w.Reason = park + "; it runs again when an AI service is back"
		} else {
			w.Reason = park + ": " + lowerFirst(w.Reason)
		}
	}
	if w.Reason == "" {
		w.Reason = "Waiting for an AI service"
	}
	return w
}

func anyUsable(provs map[string]Provider) []string {
	var out []string
	for _, id := range []string{"anthropic", "deepseek", "google"} {
		if p, ok := provs[id]; ok && p.Enabled && p.Usable {
			out = append(out, ProviderName(id))
		}
	}
	for id, p := range provs {
		switch id {
		case "anthropic", "deepseek", "google":
		default:
			if p.Enabled && p.Usable {
				out = append(out, ProviderName(id))
			}
		}
	}
	return out
}

// plainWait reads the reason text after the stage name.
func plainWait(text string, provs map[string]Provider) (string, bool) {
	low := strings.ToLower(text)
	switch {
	case text == "":
		return "", false
	case strings.Contains(low, "back in the queue after an ai service came back"):
		return "Back in the queue after an AI service came back", true
	case strings.Contains(low, "every ai in its list is turned off"):
		if on := anyUsable(provs); len(on) > 0 {
			return "Every AI it can use was turned off in Settings; " + andList(on) + " " + isAre(len(on)) + " on now", true
		}
		return "Every AI it can use is turned off in Settings", false
	case strings.Contains(low, "provider outage"):
		return "An AI service was down", len(anyUsable(provs)) > 0
	}
	// "deepseek/deepseek-flash: turned off by you; google/gemini-3.8-flash: provider in cooldown; ..."
	var off, paused, noKey, capped []string
	resolved := false
	seen := map[string]bool{}
	matched := false
	for _, part := range strings.Split(text, ";") {
		m := reItem.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			continue
		}
		matched = true
		id := providerID(m[1])
		if seen[id] {
			continue
		}
		seen[id] = true
		name := ProviderName(id)
		what := strings.ToLower(m[2])
		p := provs[id]
		switch {
		case strings.Contains(what, "turned off"):
			if p.Enabled && p.Usable {
				resolved = true
				off = append(off, name+" (on now)")
			} else {
				off = append(off, name)
			}
		case strings.Contains(what, "cooldown") || strings.Contains(what, "paused"):
			if p.Enabled && p.Usable {
				resolved = true
				paused = append(paused, name+" (back now)")
			} else {
				paused = append(paused, name)
			}
		case strings.Contains(what, "no key"):
			noKey = append(noKey, name)
		case strings.Contains(what, "over its own cap"):
			switch {
			case p.OverCap && p.CapWords != "":
				capped = append(capped, name+" reached "+p.CapWords)
			case p.OverCap:
				capped = append(capped, name+" reached its own cap")
			case p.ID != "" && p.Enabled:
				resolved = true
				capped = append(capped, name+" was at its own cap (it has room now)")
			default:
				capped = append(capped, name+" reached its own cap")
			}
		default:
			off = append(off, name+" ("+strings.TrimSpace(m[2])+")")
		}
	}
	if !matched {
		return capFirst(strings.TrimSuffix(text, ".")), false
	}
	var parts []string
	offPart := ""
	if len(off) > 0 {
		offPart = andList(off) + " " + wasWere(len(off), resolved) + " turned off in Settings"
	}
	if len(capped) > 0 {
		c := andList(capped)
		if offPart != "" {
			c += " and " + offPart
			offPart = ""
		}
		parts = append(parts, c)
	}
	if offPart != "" {
		parts = append(parts, offPart)
	}
	if len(paused) > 0 {
		parts = append(parts, andList(paused)+" "+wasWere(len(paused), resolved)+" paused after errors")
	}
	if len(noKey) > 0 {
		parts = append(parts, andList(noKey)+" "+hasHave(len(noKey))+" no API key")
	}
	return capFirst(strings.Join(parts, "; ")), resolved
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func hasHave(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

// wasWere keeps the tense honest: once one of them is back, the reason is
// history ("was turned off"); while it holds, it is now ("is turned off").
func wasWere(n int, past bool) string {
	switch {
	case past && n == 1:
		return "was"
	case past:
		return "were"
	case n == 1:
		return "is"
	}
	return "are"
}

// About is a duration as the queue says it: "under a minute", "about 4
// minutes", "about 30 minutes", "about 2 hours".
func About(d time.Duration) string {
	switch {
	case d < 50*time.Second:
		return "under a minute"
	case d < 90*time.Second:
		return "about a minute"
	case d < 10*time.Minute:
		return "about " + strconv.Itoa(int((d+30*time.Second)/time.Minute)) + " minutes"
	case d < 85*time.Minute:
		m := int((d + 150*time.Second) / (5 * time.Minute) * 5)
		return "about " + strconv.Itoa(m) + " minutes"
	}
	h := float64(d) / float64(time.Hour)
	half := float64(int(h*2+0.5)) / 2
	if half == float64(int(half)) {
		if int(half) == 1 {
			return "about an hour"
		}
		return "about " + strconv.Itoa(int(half)) + " hours"
	}
	return "about " + strconv.FormatFloat(half, 'f', 1, 64) + " hours"
}

// Clock is a time as the console prints one in a sentence: 20:31 UTC.
func Clock(t time.Time) string { return t.UTC().Format("15:04") + " UTC" }
