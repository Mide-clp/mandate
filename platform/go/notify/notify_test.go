package notify

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The closed list in kinds.go and the check constraint agree: the newest
// migration that sets notifications_kind_check owns the list. The
// notifications table belongs to an app, so the test reads the app's
// migrations folder named by LONGTAIL_APP_MIGRATIONS and skips without it.
func TestKindsMatchSchema(t *testing.T) {
	dir := os.Getenv("LONGTAIL_APP_MIGRATIONS")
	if dir == "" {
		t.Skip("LONGTAIL_APP_MIGRATIONS not set (notifications is an app table)")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations in %s: %v", dir, err)
	}
	sort.Strings(files)
	sql, all := "", ""
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all += string(b)
		if i := strings.Index(string(b), "add constraint notifications_kind_check"); i >= 0 {
			sql = string(b)[i:]
		}
	}
	i := strings.Index(sql, "kind in (")
	if i < 0 {
		t.Fatal("no kind check constraint")
	}
	rest := sql[i+len("kind in ("):]
	j := strings.Index(rest, "))")
	var schema, code []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(rest[:j], -1) {
		schema = append(schema, m[1])
	}
	for _, k := range Kinds {
		code = append(code, string(k.Kind))
	}
	sort.Strings(schema)
	sort.Strings(code)
	if strings.Join(schema, ",") != strings.Join(code, ",") {
		t.Errorf("schema %v\ncode   %v", schema, code)
	}
	// a notification_prefs seed (in any migration) lists every kind too
	for _, k := range Kinds {
		if !strings.Contains(all, "('"+string(k.Kind)+"', ") {
			t.Errorf("notification_prefs seed lacks %s", k.Kind)
		}
	}
}

func TestEveryKindHasWords(t *testing.T) {
	seen := map[Kind]bool{}
	for _, k := range Kinds {
		if seen[k.Kind] {
			t.Errorf("%s listed twice", k.Kind)
		}
		seen[k.Kind] = true
		if k.Label == "" || k.Group == "" || !ValidSeverity(string(k.Severity)) {
			t.Errorf("%s: label %q group %q severity %q", k.Kind, k.Label, k.Group, k.Severity)
		}
		for _, s := range []string{k.Label, k.Help} {
			if strings.ContainsAny(s, "\u2013\u2014") {
				t.Errorf("%s: a dash in %q", k.Kind, s)
			}
		}
	}
}

func TestAlertMapping(t *testing.T) {
	for _, c := range []struct {
		rule, event string
		want        Kind
	}{
		{"price_vs_entry", "", PriceMove}, {"liquidity_change", "", PriceMove}, {"predicate_breach", "", ThesisBroken},
		{"rerearch_result", "", ThesisResult}, {"exit_logged", "", PositionExited}, {"new_contradiction", "", Contradiction},
		{"", "budget_threshold", BudgetThreshold}, {"", "provider_paused", ProviderPaused}, {"", "portfolio_review", PortfolioReview},
		{"", "", OtherAlert}, {"holder_change", "", OtherAlert},
	} {
		if got := KindOfAlert(c.rule, c.event); got != c.want {
			t.Errorf("%q %q: %s, want %s", c.rule, c.event, got, c.want)
		}
	}
	for s, want := range map[string]Severity{"fatal": NeedsYou, "act": NeedsYou, "structural": WorthKnowing, "watch": WorthKnowing, "": WorthKnowing} {
		if got := SeverityOfAlert(s); got != want {
			t.Errorf("%q: %s", s, got)
		}
	}
}

func TestParseFilter(t *testing.T) {
	f, err := ParseFilter(url.Values{"bell": {"1"}})
	if err != nil || f.State != "unread" || f.Limit != 20 || strings.Join(f.Severities, ",") != "needs_you,worth_knowing" {
		t.Fatalf("bell: %+v %v", f, err)
	}
	f, err = ParseFilter(url.Values{"severity": {"fyi,needs_you"}, "kind": {"job_failed"}, "before": {"40"}, "from": {"2026-10-01"}, "to": {"2026-10-02"}})
	if err != nil || len(f.Severities) != 2 || f.Before != 40 || f.From == nil || f.To.Sub(*f.From).Hours() != 48 {
		t.Fatalf("filters: %+v %v", f, err)
	}
	for _, bad := range []url.Values{{"severity": {"loud"}}, {"kind": {"nope"}}, {"state": {"gone"}}, {"before": {"x"}}, {"from": {"yesterday"}}} {
		if _, err := ParseFilter(bad); err == nil {
			t.Errorf("%v: accepted", bad)
		}
	}
	where, args := Filter{Severities: []string{"fyi"}, State: "unread", List: "w"}.where("n")
	if len(args) != 2 || !strings.Contains(where, "$2") || !strings.Contains(where, "read_at is null") {
		t.Fatalf("where: %s %v", where, args)
	}
}
