package api

import (
	"testing"
	"time"
)

func TestPlainError(t *testing.T) {
	cases := map[string]string{
		"[Errno -2] Name or service not known": "Could not find the server's address",
		"[Errno 111] Connection refused":       "The server refused the connection",
		`OneShotError: anthropic 400: {"type":"error","error":{"message":"Your credit balance is too low"}}`: "Anthropic is out of credit",
		`api.deepseek.com 402: {"error":{"message":"Insufficient Balance"}}`:                                 "DeepSeek is out of credit",
		"waiting: classify: deepseek/deepseek-flash: provider in cooldown":                                   "Every AI service it can use is paused or has no key",
		"no JSON object in the final answer (final answer truncated at 8000 tokens)":                         "The AI's answer ran out of room before the result",
		`api.deepseek.com 400: {"error":{"message":"Prompt must contain the word 'json'"}}`:                  "DeepSeek rejected the request",
		"something odd": "Stopped with an error we do not recognise",
		"anthropic: ResultError: Claude Code returned an error result: Credit balance is too low (exit code: 1)": "Anthropic is out of credit",
		"interrupted by a restart, picked up again":                                                              "Interrupted by a restart, picked up again",
		"lost: the worker stopped responding":                                                                    "The worker stopped responding in the middle of the session",
		"worker lost (reaped)":                                                                                   "The worker stopped in the middle of the session",
		// the worker's call limits (worker/worker/calls.py), 11 Oct 2026
		"the AI service did not answer in 75 s (google gemini-3.8-flash, tried twice)":             "Gemini did not answer in 75 s",
		"the AI service did not answer in 90 s":                                                    "The AI service did not answer in 90 s",
		"waiting: the AI service did not answer in 75 s (deepseek deepseek-flash, tried twice)":    "DeepSeek did not answer in 75 s",
		"the AI service dropped the connection before it answered (deepseek deepseek-flash): boom": "The AI service dropped the connection before it answered",
	}
	for in, want := range cases {
		if got, _, _, _ := plainError(in); got != want {
			t.Errorf("plainError(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWaitingFor(t *testing.T) {
	p, nk := waitingFor("waiting: classify: deepseek/deepseek-flash: provider in cooldown; google/gemini-3.8-flash: no key mounted; anthropic/claude-haiku-5-5: provider in cooldown")
	if len(p) != 2 || p[0] != "deepseek" || p[1] != "anthropic" || len(nk) != 1 || nk[0] != "google" {
		t.Fatalf("got %v %v", p, nk)
	}
}

func TestActivityLede(t *testing.T) {
	q := activityQueue{Waiting: 63}
	l := activityLede(false, []session{{Kind: "scout"}}, q, []string{"Anthropic", "DeepSeek"}, []string{"out of credit", "out of credit"}, nil)
	if l.Count != 1 || l.Head != "Running: 1 quick screen." || l.Detail != "63 jobs wait for an AI service; Anthropic and DeepSeek are out of credit." {
		t.Fatalf("running lede: %+v", l)
	}
	l = activityLede(false, nil, activityQueue{Waiting: 65}, []string{"Anthropic", "DeepSeek"}, []string{"out of credit", "out of credit"}, []string{"Gemini"})
	if l.Count != 65 || l.Head != "jobs wait for an AI service." || l.Detail != "Nothing is running; Anthropic and DeepSeek are out of credit, Gemini has no key." {
		t.Fatalf("waiting lede: %+v", l)
	}
	l = activityLede(false, nil, activityQueue{}, nil, nil, nil)
	if l.Count != 0 || l.Head != "Nothing is running or queued." {
		t.Fatalf("idle lede: %+v", l)
	}
	_ = time.Now
}
