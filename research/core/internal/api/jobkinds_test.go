package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The core's list and the worker's must be the same set.
func TestJobKindsMatchTheWorker(t *testing.T) {
	src, err := os.ReadFile("../../../worker/worker/db.py")
	if err != nil {
		t.Skip("worker tree not checked out here")
	}
	m := regexp.MustCompile(`(?s)KNOWN_KINDS = \((.*?)\)`).FindSubmatch(src)
	if m == nil {
		t.Fatal("KNOWN_KINDS not found in worker/worker/db.py")
	}
	var worker []string
	for _, q := range regexp.MustCompile(`"([a-z_]+)"`).FindAllSubmatch(m[1], -1) {
		worker = append(worker, string(q[1]))
	}
	core := append([]string(nil), JobKinds...)
	sort.Strings(worker)
	sort.Strings(core)
	if strings.Join(worker, ",") != strings.Join(core, ",") {
		t.Fatalf("worker kinds %v, core kinds %v", worker, core)
	}
}

func TestCreateJobRefusesUnknownKinds(t *testing.T) {
	s := &Server{}
	for _, body := range []string{`{"kind":"retroo","subject":{}}`, `{"kind":"gate","subject":{}}`} {
		w := httptest.NewRecorder()
		s.createJob(w, httptest.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "unknown job kind") {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
}
