package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PlayInvestigation re-sends a recorded investigation (the worker's internal
// exchanges, written by recordInternal during one live run) through the
// internal routes, so replay mode shows a finished investigation without a
// worker or an AI key. The ids the core hands out now (run, sessions, tool
// calls, facts, claims, plans) differ from the recorded ones: each is learned
// by walking the recorded and the new response side by side, and every later
// request is rewritten with the new ids, {fact:N} tokens included.
//
// Exchanges that are not part of the run (polls, heartbeats, other claim
// routes that found nothing) are skipped. It returns the number of exchanges
// sent and stops at the first whose status differs from the recording.
// When there is no queued run to claim, nothing is sent.
func (s *Server) PlayInvestigation(ctx context.Context, r io.Reader) (int, error) {
	return s.PlayStory(ctx, r, Play{})
}

// Play shapes how PlayStory plays a recording: lines left out, exchanges
// written in the same format to send after a recorded line, a hook called
// before each exchange is sent (the sample team's clock) and a mapping for
// the times the recording wrote into requests ("as_of").
type Play struct {
	// Skip are recorded lines, 0-based, that are not sent.
	Skip map[int]bool
	// After are exchanges sent after a recorded line, in the recording's
	// ids: their request ids are rewritten like the recording's, and the
	// ids in their response (as the recording would have answered) are
	// learned from the core's real answer, so later exchanges can name
	// what they made. A {fact:N} the player has not learned is an error.
	After map[int][]Exchange
	// Before is called before each exchange is sent with its time in the
	// recording (an added exchange's own At).
	Before func(at time.Time)
	// AsOf moves every "as_of" time inside a request (nil keeps them).
	AsOf func(time.Time) time.Time
}

// PlayStory plays a recording with play (see PlayInvestigation).
func (s *Server) PlayStory(ctx context.Context, r io.Reader, play Play) (int, error) {
	h := s.Internal()
	if h == nil {
		return 0, fmt.Errorf("Handler must be called before PlayInvestigation")
	}
	p := &player{ids: map[string]map[int64]int64{}, asOf: play.AsOf}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	sent := 0
	started := false
	line := -1
	// send returns true when the claim found nothing queued.
	send := func(ex Exchange, strict bool) (bool, error) {
		path := p.path(ex.Path)
		var body []byte
		if len(ex.Request) > 0 {
			var v any
			if err := json.Unmarshal(ex.Request, &v); err != nil {
				return false, err
			}
			p.missing = nil
			b, err := json.Marshal(p.rewrite(v, ""))
			if err != nil {
				return false, err
			}
			if strict && len(p.missing) > 0 {
				return false, fmt.Errorf("%s %s names facts the recording never fetched: %v", ex.Method, ex.Path, p.missing)
			}
			body = b
		}
		if play.Before != nil {
			play.Before(ex.At)
		}
		req := httptest.NewRequest(ex.Method, path, bytes.NewReader(body)).WithContext(ctx)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		sent++
		if ex.Path == "/internal/runs/claim" && rec.Code == http.StatusNoContent {
			return true, nil // nothing queued: already played, or no breach
		}
		if rec.Code != ex.Status && toolFailedThen(ex, rec.Code) {
			// A tool that failed in the recording answers now (the core has
			// changed since): the worker saw the failure, and a failed answer
			// handed out no ids, so the run plays on as recorded.
			return false, nil
		}
		if rec.Code != ex.Status {
			return false, fmt.Errorf("%s %s: answered %d, recorded %d: %s", ex.Method, path, rec.Code, ex.Status,
				strings.TrimSpace(rec.Body.String()))
		}
		if len(ex.Response) > 0 && rec.Body.Len() > 0 {
			var old, now any
			if json.Unmarshal(ex.Response, &old) == nil && json.Unmarshal(rec.Body.Bytes(), &now) == nil {
				p.learn(ex.Path, old, now, "")
			}
		}
		return false, nil
	}
	for sc.Scan() {
		line++
		if err := ctx.Err(); err != nil {
			return sent, err
		}
		var ex Exchange
		if err := json.Unmarshal(sc.Bytes(), &ex); err != nil {
			return sent, fmt.Errorf("recording line %d: %w", line+1, err)
		}
		if !play.Skip[line] && !skipExchange(ex) {
			if ex.Path == "/internal/runs/claim" && started {
				break // one investigation per recording
			}
			none, err := send(ex, false)
			if err != nil {
				return sent, err
			}
			if none {
				return 0, nil
			}
			if ex.Path == "/internal/runs/claim" {
				started = true
			}
		}
		for _, add := range play.After[line] {
			if !started {
				return sent, fmt.Errorf("an exchange is added at line %d, before the run is claimed", line)
			}
			if _, err := send(add, true); err != nil {
				return sent, fmt.Errorf("added after line %d: %w", line, err)
			}
		}
	}
	return sent, sc.Err()
}

// toolFailedThen reports whether a tool call failed when it was recorded and
// succeeds now.
func toolFailedThen(ex Exchange, now int) bool {
	return strings.HasPrefix(ex.Path, "/internal/tools/") && ex.Status >= 400 && now < 400
}

// skipExchange drops what belongs to the worker's polling rather than to the
// run: controls, heartbeats, and claims that found nothing.
func skipExchange(ex Exchange) bool {
	switch {
	case strings.HasPrefix(ex.Path, "/internal/controls"):
		return true
	case strings.HasSuffix(ex.Path, "/heartbeat"):
		return true
	case strings.HasSuffix(ex.Path, "/claim") && ex.Status == http.StatusNoContent:
		return true
	case strings.HasSuffix(ex.Path, "/claim") && ex.Path != "/internal/runs/claim":
		return true // reviews, drafts and cases are not part of the investigation
	}
	return false
}

type player struct {
	ids     map[string]map[int64]int64 // kind -> recorded id -> new id
	asOf    func(time.Time) time.Time  // moves every "as_of" in a request
	missing []int64                    // {fact:N} tokens the last rewrite could not map
}

func (p *player) set(kind string, old, now int64) {
	if p.ids[kind] == nil {
		p.ids[kind] = map[int64]int64{}
	}
	p.ids[kind][old] = now
}

func (p *player) get(kind string, old int64) (int64, bool) {
	n, ok := p.ids[kind][old]
	return n, ok
}

// pathKinds name the id in a path segment by the segment before it.
var pathKinds = map[string]string{"runs": "run", "sessions": "session", "tool_calls": "tool_call"}

func (p *player) path(raw string) string {
	q := ""
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw, q = raw[:i], raw[i:]
	}
	parts := strings.Split(raw, "/")
	for i := 1; i < len(parts); i++ {
		kind, ok := pathKinds[parts[i-1]]
		if !ok {
			continue
		}
		if n, err := strconv.ParseInt(parts[i], 10, 64); err == nil {
			if m, ok := p.get(kind, n); ok {
				parts[i] = strconv.FormatInt(m, 10)
			}
		}
	}
	return strings.Join(parts, "/") + q
}

// kindOf names the kind of id held under key, inside a value whose parent
// key is parent. "" means the key holds no id.
func kindOf(parent, key string) string {
	switch key {
	case "fact_ids":
		return "fact"
	case "id":
		switch parent {
		case "run":
			return "run"
		case "sessions":
			return "session"
		case "facts":
			return "fact"
		case "plans":
			return "plan"
		case "claims":
			return "claim"
		}
		return ""
	}
	if k, ok := strings.CutSuffix(key, "_id"); ok {
		return k
	}
	return ""
}

var replayFact = regexp.MustCompile(`\{fact:(\d+)\}`)

// rewrite returns v with every recorded id replaced by the new one.
func (p *player) rewrite(v any, parent string) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			kind := kindOf(parent, k)
			switch {
			case kind != "" && isNumber(e):
				out[k] = p.mapNum(kind, e)
			case kind != "" && isNumberList(e):
				list := e.([]any)
				nl := make([]any, len(list))
				for i, n := range list {
					nl[i] = p.mapNum(kind, n)
				}
				out[k] = nl
			case k == "as_of" && p.asOf != nil:
				out[k] = e
				if str, ok := e.(string); ok {
					if t, err := time.Parse(time.RFC3339Nano, str); err == nil {
						out[k] = p.asOf(t).UTC().Format(time.RFC3339Nano)
					}
				}
			default:
				out[k] = p.rewrite(e, k)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = p.rewrite(e, parent)
		}
		return out
	case string:
		return replayFact.ReplaceAllStringFunc(x, func(t string) string {
			n, _ := strconv.ParseInt(replayFact.FindStringSubmatch(t)[1], 10, 64)
			if m, ok := p.get("fact", n); ok {
				return "{fact:" + strconv.FormatInt(m, 10) + "}"
			}
			p.missing = append(p.missing, n)
			return t
		})
	}
	return v
}

func (p *player) mapNum(kind string, v any) any {
	f, _ := v.(float64)
	if m, ok := p.get(kind, int64(f)); ok {
		return float64(m)
	}
	return v
}

// learn walks a recorded response and the new one together and records
// every id pair it meets.
func (p *player) learn(path string, old, now any, parent string) {
	switch o := old.(type) {
	case map[string]any:
		n, ok := now.(map[string]any)
		if !ok {
			return
		}
		for k, ov := range o {
			nv, ok := n[k]
			if !ok {
				continue
			}
			kind := kindOf(parent, k)
			if k == "id" && parent == "" && strings.HasPrefix(path, "/internal/tool_calls") {
				kind = "tool_call"
			}
			if k == "kept" {
				kind = "claim"
			}
			switch {
			case kind != "" && isNumber(ov) && isNumber(nv):
				p.set(kind, int64(ov.(float64)), int64(nv.(float64)))
			case kind != "" && isNumberList(ov) && isNumberList(nv):
				ol, nl := ov.([]any), nv.([]any)
				for i := 0; i < len(ol) && i < len(nl); i++ {
					p.set(kind, int64(ol[i].(float64)), int64(nl[i].(float64)))
				}
			default:
				p.learn(path, ov, nv, k)
			}
		}
	case []any:
		n, ok := now.([]any)
		if !ok {
			return
		}
		for i := 0; i < len(o) && i < len(n); i++ {
			p.learn(path, o[i], n[i], parent)
		}
	}
}

func isNumber(v any) bool { _, ok := v.(float64); return ok }

func isNumberList(v any) bool {
	l, ok := v.([]any)
	if !ok || len(l) == 0 {
		return false
	}
	for _, e := range l {
		if !isNumber(e) {
			return false
		}
	}
	return true
}
