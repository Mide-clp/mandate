package portfolio

import (
	"strings"
	"testing"
)

// The one state rule the asset page and the stage chips share.
func TestDeriveThesisState(t *testing.T) {
	cases := []struct {
		name string
		f    thesisFacts
		want string
	}{
		{"proposed wins", thesisFacts{Kind: "coin", Listed: true, Current: "active", Proposed: true}, ThesisProposed},
		{"broken", thesisFacts{Kind: "coin", Listed: true, Current: "broken"}, ThesisBroken},
		{"tripping", thesisFacts{Kind: "stock", Listed: true, Current: "active", Tripping: 1}, ThesisTripping},
		{"breached on an active one", thesisFacts{Kind: "stock", Listed: true, Current: "active", Breached: 1}, ThesisTripping},
		{"active", thesisFacts{Kind: "stock", Listed: true, Current: "active", Build: "failed"}, ThesisActive},
		{"building", thesisFacts{Kind: "stock", Listed: true, Build: "queued"}, ThesisBuilding},
		{"running", thesisFacts{Kind: "stock", Listed: true, Build: "running"}, ThesisBuilding},
		{"failed", thesisFacts{Kind: "stock", Listed: true, Build: "failed"}, ThesisFailed},
		{"none", thesisFacts{Kind: "token", Listed: true, Researched: true}, ThesisNone},
		{"held but not listed", thesisFacts{Kind: "stock", InBook: true}, ThesisNone},
		{"unlisted", thesisFacts{Kind: "token"}, ThesisUnlisted},
		{"cash", thesisFacts{Kind: "cash", Listed: true}, ThesisNotApplicable},
		{"theme", thesisFacts{Kind: "theme", Current: "active"}, ThesisNotApplicable},
	}
	for _, c := range cases {
		if got := deriveThesisState(c.f); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	if ThesisWord(ThesisUnlisted) != "No thesis" || ThesisWord(ThesisTripping) != "Thesis at risk" {
		t.Fatal("chip words")
	}
}

// A failed build in plain words, from the run's own offences.
func TestBuildFailWords(t *testing.T) {
	freeze := "the compile pass could not produce a thesis that passes validation, so nothing was written"
	off := []string{"predicate gross_margin_below_30: metric 'fund.gross_margin' was marked UNAVAILABLE TODAY in the fact pack"}
	if w := buildFailWords(freeze, off); !strings.Contains(w, "cannot read today") {
		t.Fatalf("unreadable figures: %q", w)
	}
	if w := buildFailWords(freeze, []string{"headline is empty"}); !strings.Contains(w, "failed our own checks twice") {
		t.Fatalf("plain freeze: %q", w)
	}
	if w := buildFailWords("", nil); w == "" {
		t.Fatal("empty error needs words")
	}
	if w := buildFailWords(strings.Repeat("x", 400), nil); len(w) > 210 {
		t.Fatalf("long error not cut: %d", len(w))
	}
}
