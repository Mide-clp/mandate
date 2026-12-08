package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/loops"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

// suggestionRoutes serves a team's suggested changes. Mandate holds no key
// and is not a member of the team's Squads: it suggests the change, and a
// member proposes and approves it in Squads.
//
//	GET  /api/suggestions               the team's suggestions, newest first
//	GET  /api/suggestions/{id}          one suggestion
//	POST /api/suggestions/{id}/dismiss  a member dismisses an open one
type suggestionRoutes struct {
	s   *Server
	sug *suggest.Suggester
}

// UseSuggestions wires the routes and, when tickEvery is positive, a loop
// that writes new suggestions and marks done the ones Solana shows carried
// out. live gates new suggestions (a CoinGecko key is in place).
func UseSuggestions(ctx context.Context, s *Server, live func() bool, tickEvery time.Duration) *suggest.Suggester {
	g := &suggest.Suggester{Store: s.Store, Now: s.Now}
	sr := &suggestionRoutes{s: s, sug: g}
	s.AddPublic(sr.public)
	if tickEvery > 0 {
		loops.Go(ctx, "suggestions", func(ctx context.Context) {
			t := time.NewTicker(tickEvery)
			defer t.Stop()
			for {
				var err error
				if live == nil || live() {
					err = g.Tick(ctx)
				} else {
					err = g.Settle(ctx, 0)
				}
				if err != nil {
					log.Printf("suggestions: %v", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		})
	}
	return g
}

func (sr *suggestionRoutes) public(mux *http.ServeMux) {
	s := sr.s
	mux.HandleFunc("GET /api/suggestions", s.read(sr.list))
	mux.HandleFunc("GET /api/looked-into", s.read(sr.lookedInto))
	mux.HandleFunc("GET /api/suggestions/{id}", s.read(sr.get))
	mux.HandleFunc("POST /api/suggestions/{id}/dismiss", s.write(sr.dismiss))
}

// suggestionView is a suggestion as the Suggested change card reads it.
func suggestionView(g store.SuggestionRow, tr store.Treasury) map[string]any {
	var card suggest.Card
	_ = json.Unmarshal(g.Card, &card)
	if card.Values == nil {
		card.Values = []suggest.Value{}
	}
	if card.Steps == nil {
		card.Steps = []string{}
	}
	var rule, ruleNo any
	if card.Rule != "" {
		rule, ruleNo = card.Rule, card.RuleNo
	}
	why := card.Reading
	if card.Rule != "" {
		why = "The rule: " + card.Rule + " " + card.Reading
	}
	if card.After != "" {
		why += " " + card.After
	}
	now, target := card.Now, card.Target
	if now == "" && card.From != "" {
		now = card.From // a threshold suggestion stored before the short figures
	}
	if target == "" && g.Kind == "threshold" {
		for _, v := range card.Values {
			if v.Label == "Threshold" {
				target = v.Value
			}
		}
	}
	evidence := g.Evidence
	if evidence == nil {
		evidence = []int64{}
	}
	var squadsURL any
	if tr.Multisig != "" {
		squadsURL = suggest.SquadsURL(tr.Multisig)
	}
	var investigation any
	if card.Why != nil {
		srcs := card.Why.Sources
		if srcs == nil {
			srcs = []suggest.Source{}
		}
		investigation = map[string]any{"heading": suggest.WhyHeading, "text": card.Why.Text, "sources": srcs,
			"at": card.Why.At, "at_words": card.Why.AtWords, "decision": card.Why.Decision}
	}
	return map[string]any{
		"id": g.ID, "kind": g.Kind, "state": g.Status, "state_words": stateWords(g), "title": g.Title,
		"why": map[string]any{"rule": rule, "rule_number": ruleNo, "reading": card.Reading, "after": nilIfEmpty(card.After), "sentence": why, "fact_ids": evidence,
			"now": nilIfEmpty(now), "target": nilIfEmpty(target), "investigation": investigation},
		"values": card.Values, "steps": card.Steps, "squads_url": squadsURL, "line": suggest.Line,
		"created_at": g.CreatedAt, "ended_at": g.EndedAt, "ended_by": g.EndedBy,
	}
}

func stateWords(g store.SuggestionRow) string {
	at := ""
	if g.EndedAt != nil {
		at = reading.When(*g.EndedAt) + " UTC"
	}
	switch g.Status {
	case "done":
		return "Done: Solana shows the change (" + at + ")."
	case "dismissed":
		if g.EndedBy != nil && *g.EndedBy == suggest.ByMandate {
			return "Withdrawn on " + at + ": Mandate looked into it and suggests no change."
		}
		who := "a member"
		if g.EndedBy != nil && *g.EndedBy != "" && *g.EndedBy != "operator" {
			who = shortKey(*g.EndedBy)
		}
		return "Dismissed by " + who + " on " + at + "."
	}
	return "Open"
}

func shortKey(k string) string {
	if len(k) <= 10 {
		return k
	}
	return k[:4] + "…" + k[len(k)-4:]
}

func (sr *suggestionRoutes) list(w http.ResponseWriter, r *http.Request, c Ctx) {
	gs, err := sr.s.Store.Suggestions(r.Context(), c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	tr, _ := sr.s.Store.TreasuryOf(r.Context(), c.Team.ID)
	out := make([]map[string]any, 0, len(gs))
	for _, g := range gs {
		out = append(out, suggestionView(g, tr))
	}
	writeJSON(w, http.StatusOK, out)
}

func suggestionID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return 0, false
	}
	return id, true
}

func (sr *suggestionRoutes) one(w http.ResponseWriter, r *http.Request, c Ctx, id int64) {
	g, err := sr.s.Store.Suggestion(r.Context(), c.Team.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	tr, _ := sr.s.Store.TreasuryOf(r.Context(), c.Team.ID)
	writeJSON(w, http.StatusOK, suggestionView(g, tr))
}

func (sr *suggestionRoutes) get(w http.ResponseWriter, r *http.Request, c Ctx) {
	if id, ok := suggestionID(w, r); ok {
		sr.one(w, r, c, id)
	}
}

func (sr *suggestionRoutes) dismiss(w http.ResponseWriter, r *http.Request, c Ctx) {
	id, ok := suggestionID(w, r)
	if !ok {
		return
	}
	err := sr.sug.Dismiss(r.Context(), c.Team.ID, id, by(c))
	switch {
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, "not_found", "There is nothing here.")
		return
	case errors.Is(err, store.ErrNotOpen):
		problem(w, http.StatusConflict, "not_open", "This suggestion is already done or dismissed.")
		return
	case err != nil:
		internalError(w, err)
		return
	}
	sr.one(w, r, c, id)
}
