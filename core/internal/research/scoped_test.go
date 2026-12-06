package research

import (
	"net/url"
	"testing"
)

func TestScoped(t *testing.T) {
	for _, c := range []struct {
		rest, query string
		want        bool
	}{
		{"subjects", "", false}, {"subjects", "wallet=w", true},
		{"bundles", "", false}, {"bundles", "subject_id=s", true},
		{"evidence", "", false}, {"evidence", "run_id=r", true}, {"evidence", "subject_id=s", true}, {"evidence", "wallet=w", false},
		{"reports", "", false}, {"reports", "subject_id=s", true}, {"reports", "wallet=w", false},
		{"runs", "subject_id=s", false}, {"thesis", "subject_id=s", false},
		{"subjects/abc/identity", "", true},
	} {
		q, _ := url.ParseQuery(c.query)
		if got := Scoped(c.rest, q); got != c.want {
			t.Errorf("%s?%s: %v", c.rest, c.query, got)
		}
	}
}
