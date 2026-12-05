package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParsePage(t *testing.T) {
	cases := []struct {
		q             string
		limit, offset int
		bad           bool
	}{
		{"", 200, 0, false},
		{"limit=50&offset=100", 50, 100, false},
		{"limit=0", 1, 0, false},
		{"limit=-3", 1, 0, false},
		{"limit=9000", 500, 0, false},
		{"limit=abc", 0, 0, true},
		{"offset=-1", 0, 0, true},
		{"offset=1.5", 0, 0, true},
	}
	for _, c := range cases {
		q, _ := url.ParseQuery(c.q)
		limit, offset, err := parsePage(q)
		if (err != nil) != c.bad {
			t.Errorf("%q: err = %v, want bad %v", c.q, err, c.bad)
			continue
		}
		if !c.bad && (limit != c.limit || offset != c.offset) {
			t.Errorf("%q: got %d,%d want %d,%d", c.q, limit, offset, c.limit, c.offset)
		}
	}
}

// A bad page answers 400 with the usual error shape before the database is touched.
func TestListSubjectsBadPage(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{}).listSubjects(rec, httptest.NewRequest(http.MethodGet, "/api/subjects?offset=-2", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == "" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// The list carries the latest report's own fields beside the best score, and pages.
func TestSubjectsSQLCarriesLatestReport(t *testing.T) {
	for _, col := range []string{"best_score", "reports", "latest_report_id", "latest_score", "latest_confidence", "latest_summary", "latest_rated_at"} {
		if !strings.Contains(subjectsSQL, " as "+col) {
			t.Errorf("subjects query lacks %s", col)
		}
	}
	if !strings.Contains(subjectsSQL, "order by p.created_at desc limit 1") || !strings.Contains(subjectsSQL, "limit $2 offset $3") {
		t.Error("subjects query must take the newest report and page by $2 and $3")
	}
	if !strings.Contains(subjectsCountSQL, "($1 = '' or s.status = $1)") {
		t.Error("the count must use the list's status filter")
	}
}

// Against a migrated database (MANDATE_RESEARCH_TEST_DSN), both queries parse and run read only.
func TestSubjectsSQLRuns(t *testing.T) {
	dsn := os.Getenv("MANDATE_RESEARCH_TEST_DSN")
	if dsn == "" {
		t.Skip("MANDATE_RESEARCH_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := many(ctx, pool, subjectsSQL, "", 5, 0); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := pool.QueryRow(ctx, subjectsCountSQL, "").Scan(&n); err != nil {
		t.Fatal(err)
	}
}
