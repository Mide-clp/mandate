package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/suggest"
)

// lookedIntoWords is the Rules line for an investigation that suggested no
// change.
func lookedIntoWords(decision, reason string) string {
	reason = strings.TrimSpace(reason)
	if reason != "" && !strings.HasSuffix(reason, ".") {
		reason += "."
	}
	switch decision {
	case "watch":
		return "Mandate looked into it and suggests no change yet: " + reason + " It keeps watching."
	case "escalate":
		return "Mandate looked into it and asks the members to decide: " + reason
	}
	return "Mandate looked into it and suggests no change: " + reason
}

// lookedInto lists what Mandate looked into and chose not to suggest a
// change for, newest reasons per rule, for the Rules page:
//
//	GET /api/looked-into
func (sr *suggestionRoutes) lookedInto(w http.ResponseWriter, r *http.Request, c Ctx) {
	ctx := r.Context()
	out := []map[string]any{}
	item := func(kind, decision string, ruleNo any, rule string, why *suggest.Why) {
		srcs := why.Sources
		if srcs == nil {
			srcs = []suggest.Source{}
		}
		out = append(out, map[string]any{"kind": kind, "decision": decision, "rule_number": ruleNo, "rule": rule,
			"reason": why.Text, "sentence": lookedIntoWords(decision, why.Text), "sources": srcs, "at": why.At, "at_words": why.AtWords})
	}
	if v, err := sr.s.Store.LatestSignersVerdict(ctx, c.Team.ID); err == nil && v.Decision != "propose" {
		why, err := sr.sug.WhyOf(ctx, c.Team.ID, v.Why, v.FactIDs, v.At, v.Decision, fmt.Sprintf("review:%d", v.ReviewID))
		if err != nil {
			internalError(w, err)
			return
		}
		item("signers", v.Decision, nil, fmt.Sprintf("%s signers must approve, so one signer alone can move the treasury.", v.From), why)
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		internalError(w, err)
		return
	}
	runs, err := sr.s.Store.DeclinedRuns(ctx, c.Team.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, d := range runs {
		line, err := sr.s.Store.LineByID(ctx, c.Team.ID, d.LineID)
		if err != nil {
			continue
		}
		why, err := sr.sug.WhyOf(ctx, c.Team.ID, d.Headline, d.FactIDs, d.At, d.Decision, fmt.Sprintf("run:%d", d.RunID))
		if err != nil {
			internalError(w, err)
			return
		}
		rule := line.Sentence
		if rule == "" {
			rule = reading.Clause(line.Metric, line.Op, line.Threshold, line.Unit)
		}
		item("sale", d.Decision, line.Number, rule, why)
	}
	writeJSON(w, http.StatusOK, out)
}
