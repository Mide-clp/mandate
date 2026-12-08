package api

import (
	"strings"
	"testing"

	"github.com/mide-clp/mandate/internal/monitor"
	"github.com/mide-clp/mandate/internal/store"
)

// A rule outside its limit carries its own suggestion or says why there is
// none; a rule within its limit carries neither.
func TestRuleSuggestionOrWhyNot(t *testing.T) {
	small, big := 0.06, 5000.0
	id := int64(7)
	cases := []struct {
		state string
		br    *store.OpenBreachRow
		total *float64
		id    any
		why   string
	}{
		{monitor.Breached, &store.OpenBreachRow{ProposalID: &id}, &big, int64(7), ""},
		{monitor.Breached, &store.OpenBreachRow{Station: "breached"}, &small, nil, "too little for a sale"},
		{monitor.Breached, &store.OpenBreachRow{Station: "investigated"}, &big, nil, "working one out"},
		{monitor.Breached, &store.OpenBreachRow{Station: "sized"}, &big, nil, "no sale fits"},
		{monitor.Tripping, nil, &big, nil, "3 checks in a row"},
		{"ok", nil, &big, nil, ""},
	}
	for _, c := range cases {
		gotID, gotWhy := suggestionOf(store.Line{State: c.state, ConsecutiveChecks: 3}, c.br, c.total)
		why, _ := gotWhy.(string)
		if gotID != c.id || (c.why == "" && gotWhy != nil) || (c.why != "" && !strings.Contains(why, c.why)) {
			t.Errorf("%s %+v: %v %v", c.state, c.br, gotID, gotWhy)
		}
	}
}
