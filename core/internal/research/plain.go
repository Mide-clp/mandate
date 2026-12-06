package research

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// What a wallet that is not an admin never reads from the engine: what the
// work cost, which AI model did it, and the engine's own error text.

// DoorTrouble is said in place of the engine's own error.
const (
	DoorTrouble  = "Mandate could not load this just now. Try again in a minute."
	DoorUnfinish = "Mandate could not finish this."
	DoorBusy     = "Mandate is busy. Your answer will appear here."
	DoorNoAsks   = "Mandate cannot take questions just now. Try again later."
)

// hidden are the keys taken out of an answer, at any depth.
var hidden = map[string]bool{
	"budget_usd": true, "spent_usd": true, "left_usd": true, "cap_usd": true, "cap_fresh_usd": true, "estimates": true, "typical": true,
	"model": true, "models": true, "model_policy": true, "prompt_version": true, "agent_version": true, "provider": true,
	"usage": true, "usage_raw": true, "tokens_in": true, "tokens_out": true, "input_tokens": true, "output_tokens": true,
	"transcript": true, "prompt": true, "system_prompt": true, "session_id": true, "worker": true, "attempts": true,
}

// hiddenKey says whether a key is taken out: the listed ones, and any that
// names a cost.
func hiddenKey(k string) bool {
	k = strings.ToLower(k)
	return hidden[k] || strings.Contains(k, "cost")
}

// errorKey says whether a key carries the engine's own error text.
func errorKey(k string) bool {
	switch strings.ToLower(k) {
	case "error", "last_error", "failure", "failed_reason", "stderr", "traceback":
		return true
	}
	return false
}

// plain takes the hidden keys out of v and replaces error text, in place.
func plain(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			switch {
			case hiddenKey(k):
				delete(x, k)
			case k == "fix":
				delete(x, k) // where an admin would change it
			case k == "held":
				if s, ok := val.(string); ok && s != "" {
					x[k] = DoorBusy
				}
			case k == "line" && x["ready"] == false:
				x[k] = DoorNoAsks
			case errorKey(k):
				if s, ok := val.(string); ok && s != "" {
					x[k] = DoorUnfinish
				} else if val != nil && !ok {
					delete(x, k)
				}
			default:
				x[k] = plain(val)
			}
		}
		return x
	case []any:
		for i := range x {
			x[i] = plain(x[i])
		}
		return x
	}
	return v
}

// plainResponse rewrites an engine answer for a wallet that is not an
// admin: a failure becomes one plain sentence, and a JSON answer loses its
// hidden keys. An answer that is not JSON, or too large to read, is not
// passed on.
func plainResponse(resp *http.Response, own map[string]bool) error {
	set := func(code int, v any) {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		b := buf.Bytes()
		resp.Body.Close()
		resp.StatusCode, resp.Status = code, strconv.Itoa(code)+" "+http.StatusText(code)
		resp.Body = io.NopCloser(bytes.NewReader(b))
		resp.ContentLength = int64(len(b))
		resp.Header.Set("Content-Length", strconv.Itoa(len(b)))
		resp.Header.Set("Content-Type", "application/json")
		resp.Header.Del("Content-Encoding")
		resp.Header.Del("ETag")
	}
	switch {
	case resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent:
		return nil
	case resp.StatusCode == http.StatusNotFound:
		set(resp.StatusCode, map[string]string{"error": DoorNothing})
		return nil
	case resp.StatusCode >= 500:
		set(http.StatusBadGateway, map[string]string{"error": DoorTrouble})
		return nil
	}
	const most = 8 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err != nil || len(body) > most || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		set(http.StatusBadGateway, map[string]string{"error": DoorTrouble})
		return nil
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		set(http.StatusBadGateway, map[string]string{"error": DoorTrouble})
		return nil
	}
	if resp.StatusCode >= 400 {
		// a refusal keeps its sentence only when the engine wrote one for
		// the asker (a 4xx with {"error": "..."}); nothing else of it
		msg := DoorTrouble
		if m, ok := v.(map[string]any); ok {
			if s, ok := m["error"].(string); ok && plainSentence(s) {
				msg = s
			}
		}
		set(resp.StatusCode, map[string]string{"error": msg})
		return nil
	}
	// a coin's list of questions: only the asker's own
	if m, ok := v.(map[string]any); ok && own != nil {
		if list, ok := m["asks"].([]any); ok {
			kept := []any{}
			for _, a := range list {
				if am, ok := a.(map[string]any); ok {
					if id, _ := am["id"].(string); own[id] {
						kept = append(kept, a)
					}
				}
			}
			m["asks"] = kept
			if open, ok := m["open"].(bool); ok && open && len(kept) == 0 {
				m["open"] = false
			}
		}
	}
	set(resp.StatusCode, plain(v))
	return nil
}

// plainSentence says whether an engine refusal can be shown: a sentence,
// with nothing of how the engine is built in it.
func plainSentence(s string) bool {
	if len(s) < 8 || len(s) > 240 || !strings.Contains(s, " ") {
		return false
	}
	l := strings.ToLower(s)
	for _, w := range []string{"$", "budget", "cap", "cost", "model", "gemini", "google", "provider", "database", "sql", "queue", "worker",
		"token", "settings", "exception", "error:", "http", "json", "stage", "kill", "operator", "engine"} {
		if strings.Contains(l, w) {
			return false
		}
	}
	return true
}

// askIDOf reads the id of the question an answer to a new question names,
// and puts the answer back to be read again.
func askIDOf(resp *http.Response) string {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	var made struct {
		Ask struct {
			ID string `json:"id"`
		} `json:"ask"`
	}
	_ = json.Unmarshal(body, &made)
	return made.Ask.ID
}
