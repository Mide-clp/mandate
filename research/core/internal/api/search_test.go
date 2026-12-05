package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The shell spec's seeded fixture: subject pepe, bundle b142, run 9f3a2c1,
// candidate c77, plus neighbours that must not match.
func searchFixture() map[string][]searchHit {
	return map[string][]searchHit{
		"subject": {
			shapeHit(searchHit{Kind: "subject", ID: "pepe", Label: "$PEPE", Status: "researched"}, "72"),
			shapeHit(searchHit{Kind: "subject", ID: "wif", Label: "$WIF", Status: "watchlist"}, ""),
			shapeHit(searchHit{Kind: "subject", ID: "pepecoin", Label: "PepeCoin Classic", Status: "scouted"}, ""),
		},
		"bundle": {
			shapeHit(searchHit{Kind: "bundle", ID: "b142", Subject: "$PEPE", Status: "running"}, ""),
			shapeHit(searchHit{Kind: "bundle", ID: "b143", Subject: "$BONK", Status: "failed"}, ""),
		},
		"run": {
			shapeHit(searchHit{Kind: "run", ID: "9f3a2c1e-0000-4000-8000-000000000000", Subject: "$PEPE", Status: "done"}, "onchain"),
			shapeHit(searchHit{Kind: "run", ID: "1b2c3d4e-0000-4000-8000-000000000000", Subject: "$WIF", Status: "running"}, "social"),
		},
		"candidate": {
			shapeHit(searchHit{Kind: "candidate", ID: "c77", Label: "PEPE", Status: "gate failed"}, ""),
			shapeHit(searchHit{Kind: "candidate", ID: "c78", Label: "Bonk Inu", Status: "gate passed"}, ""),
		},
	}
}

func hitKeys(hits []searchHit) string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Kind+":"+h.ID)
	}
	return strings.Join(out, ",")
}

func TestSearchMatching(t *testing.T) {
	fx := searchFixture()
	cases := []struct {
		name, q string
		limit   int
		want    string
	}{
		{"bundle by its id", "b142", 8, "bundle:b142"},
		{"bundle by its label", "#b142", 8, "bundle:b142"},
		{"run by its short hash", "9f3a2c1", 8, "run:9f3a2c1e-0000-4000-8000-000000000000"},
		{"candidate by kind and ticker", "Candidate $PEPE", 8, "candidate:c77"},
		{"every kind, subjects first, then bundles, runs, candidates", "pepe", 8,
			"subject:pepe,subject:pepecoin,bundle:b142,run:9f3a2c1e-0000-4000-8000-000000000000,candidate:c77"},
		{"case does not matter", "PePe", 8,
			"subject:pepe,subject:pepecoin,bundle:b142,run:9f3a2c1e-0000-4000-8000-000000000000,candidate:c77"},
		{"every token must match", "pepe running", 8, "bundle:b142"},
		{"status words match", "gate failed", 8, "candidate:c77"},
		{"tokens match word starts, not the middle of a word", "epe", 8, ""},
		{"a word inside a label matches", "classic", 8, "subject:pepecoin"},
		{"the role is not a searched field", "onchain", 8, ""},
		{"limit cuts in kind order", "pepe", 2, "subject:pepe,subject:pepecoin"},
		{"the dollar form finds a bare ticker", "$bonk", 8, "bundle:b143,candidate:c78"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := hitKeys(pickHits(fx, searchTokens(c.q), c.limit)); got != c.want {
				t.Errorf("q %q:\n got %s\nwant %s", c.q, got, c.want)
			}
		})
	}
}

func TestSearchTokensAndLimit(t *testing.T) {
	tokens := []struct {
		q    string
		want int
	}{{"", 0}, {"p", 0}, {" p ", 0}, {"pe", 1}, {"$P", 1}, {"Candidate $PEPE", 2}, {"  a  b  ", 2}}
	for _, c := range tokens {
		if got := len(searchTokens(c.q)); got != c.want {
			t.Errorf("searchTokens(%q) has %d tokens, want %d", c.q, got, c.want)
		}
	}
	limits := map[string]int{"": 8, "8": 8, "3": 3, "1": 1, "0": 8, "-2": 8, "50": 8, "x": 8}
	for raw, want := range limits {
		if got := searchLimitOf(raw); got != want {
			t.Errorf("searchLimitOf(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestSearchHitShape(t *testing.T) {
	fx := searchFixture()
	b, _ := json.Marshal(fx["subject"][0])
	want := `{"kind":"subject","id":"pepe","label":"$PEPE","subject":"$PEPE","status":"researched","detail":"72/100","href":"/assets/pepe"}`
	if string(b) != want {
		t.Errorf("\n got %s\nwant %s", b, want)
	}
	run := fx["run"][0]
	if run.Label != "9f3a2c1" || run.Detail != "onchain" || run.Href != "/runs/9f3a2c1e-0000-4000-8000-000000000000" {
		t.Errorf("run hit %+v", run)
	}
	cand := fx["candidate"][0]
	if cand.Label != "$PEPE" || cand.Subject != "$PEPE" || cand.Detail != "n/a" || cand.Href != "/ideas?pick=c77" {
		t.Errorf("candidate hit %+v", cand)
	}
	if bundle := fx["bundle"][0]; bundle.Label != "#b142" || bundle.Detail != "n/a" || bundle.Href != "/deep-dives/b142" {
		t.Errorf("bundle hit %+v", bundle)
	}
}

// A q under two characters answers {"hits":[]} without touching the
// database (the server here has no pool).
func TestSearchShortQuery(t *testing.T) {
	s := &Server{}
	for _, q := range []string{"", "p", "%20p%20"} {
		rec := httptest.NewRecorder()
		s.search(rec, httptest.NewRequest(http.MethodGet, "/api/search?q="+q+"&limit=8", nil))
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"hits":[]}` {
			t.Errorf("q %q: %d %s", q, rec.Code, rec.Body.String())
		}
	}
}
