package messages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const token = "000000:PLACEHOLDER-TEST-TOKEN"

func TestTenBreachedChecksSendOneMessage(t *testing.T) {
	rule := Rules[ClauseState]
	var st *State
	t0 := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	states := []string{"holding", "tripping", "tripping"}
	for i := 0; i < 10; i++ {
		states = append(states, "breached")
	}
	sent := 0
	for i, s := range states {
		now := t0.Add(time.Duration(i) * time.Hour)
		f := Decide(rule, Observation{Kind: ClauseState, Ref: "line:largest", State: s, Text: "Read 52%."}, st, now)
		if f.ShouldFire {
			sent++
		}
		next := Apply(st, f, now)
		st = &next
	}
	if sent != 1 {
		t.Fatalf("sent %d messages, want 1", sent)
	}
}

func TestDecide(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * time.Minute)
	cases := []struct {
		name   string
		rule   Rule
		state  string
		prev   *State
		fire   bool
		change bool
	}{
		{"first breach fires", Rules[ClauseState], "breached", nil, true, true},
		{"holding is quiet", Rules[ClauseState], "holding", &State{LastState: "breached"}, false, true},
		{"cooldown holds a flap", Rules[ClauseState], "breached", &State{LastState: "holding", LastFiredAt: &recent}, false, true},
		{"proposal filed fires", Rules[ProposalState], "filed", &State{LastState: "drafted"}, true, true},
		{"proposal executed after approved fires", Rules[ProposalState], "executed", &State{LastState: "approved", LastFiredAt: &recent}, true, true},
		{"drafted is quiet", Rules[ProposalState], "drafted", nil, false, true},
		{"investigation waiting fires", Rules[Investigation], "waiting", &State{LastState: "queued"}, true, true},
		{"investigation running is quiet", Rules[Investigation], "running", &State{LastState: "waiting"}, false, true},
		{"same state never fires", Rules[Investigation], "held", &State{LastState: "held"}, false, false},
	}
	for _, c := range cases {
		f := Decide(c.rule, Observation{Kind: c.rule.Kind, Ref: "x:1", State: c.state}, c.prev, now)
		if f.ShouldFire != c.fire || f.StateChange != c.change {
			t.Errorf("%s: fire %v change %v", c.name, f.ShouldFire, f.StateChange)
		}
	}
}

func TestTelegramSendAndRetry(t *testing.T) {
	var calls atomic.Int32
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.URL.Path != "/bot"+token+"/sendMessage" {
			t.Errorf("path %s", r.URL.Path)
		}
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	tg := &Telegram{HTTP: srv.Client(), Base: srv.URL, Token: token, Chat: "-100000000"}
	d := tg.Send(context.Background(), Compose("§2 is breached.", "http://localhost/policy", ""))
	if !d.OK || d.Attempts != 2 || calls.Load() != 2 || len(d.Errors) != 1 {
		t.Fatalf("delivery %+v calls %d", d, calls.Load())
	}
	if got["text"] != "§2 is breached.\nhttp://localhost/policy\nData by CoinGecko API" {
		t.Errorf("text %q", got["text"])
	}
}

func TestTelegramFailureKeepsTokenOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	tg := &Telegram{HTTP: srv.Client(), Base: srv.URL, Token: token, Chat: "-100000000"}
	d := tg.Send(context.Background(), "x")
	if d.OK || d.Attempts != 2 || d.Status != 401 {
		t.Fatalf("delivery %+v", d)
	}
	// A transport error quotes the URL with the token in it.
	srv.Close()
	d = tg.Send(context.Background(), "x")
	if d.OK || len(d.Errors) != 2 {
		t.Fatalf("delivery %+v", d)
	}
	for _, e := range d.Errors {
		if strings.Contains(e, token) || strings.Contains(e, "PLACEHOLDER") {
			t.Errorf("token in stored error: %s", e)
		}
	}
}

func TestTelegramOff(t *testing.T) {
	tg := &Telegram{}
	if tg.On() || tg.Status() != "Telegram messages are off: no bot token or chat id is set." {
		t.Errorf("status %q", tg.Status())
	}
	if d := tg.Send(context.Background(), "x"); d.OK || d.Channel != "none" {
		t.Errorf("delivery %+v", d)
	}
}
