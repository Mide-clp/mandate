package api

import (
	"strings"
	"testing"
)

func TestRecordRoute(t *testing.T) {
	f := setup(t)
	code, out := f.do("GET", "/api/record", "", nil, false)
	counts, _ := out["counts"].(map[string]any)
	grades, _ := out["grades"].([]any)
	if code != 200 || counts == nil || counts["graded"] != float64(0) || grades == nil || len(grades) != 0 {
		t.Fatalf("empty record: %d %v", code, out)
	}
	if s, _ := out["sentence"].(string); !strings.HasPrefix(s, "No advice has been graded yet") {
		t.Fatalf("sentence: %v", out["sentence"])
	}
}
