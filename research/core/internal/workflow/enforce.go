package workflow

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/core/internal/github"
)

// Research-before-code enforcement, none of it by prompt. Stage order is
// data (depends_on and requires in improve.yaml); this file holds the
// validators the driver applies to stage outputs and inputs: the brief, the
// plan, the evidence cross-check against tool calls, the per-stage tool
// allowlist and the forbidden path policy on a patch.

// ErrValidation marks an output that fails its stage's validator. A stage
// run that fails validation fails; it is not retried, since the same output
// would fail again.
var ErrValidation = errors.New("validation failed")

// MinBriefSources is the fewest cited sources a research brief may carry.
const MinBriefSources = 3

// Source is one cited source of a brief.
type Source struct {
	URL         string `json:"url"`
	RetrievedAt string `json:"retrieved_at"`
	Excerpt     string `json:"excerpt"`
}

// Brief is the research stage's output as the validators read it.
type Brief struct {
	Summary  string   `json:"summary"`
	Findings []string `json:"findings"`
	Sources  []Source `json:"sources"`
}

// Plan is the plan stage's output as the validators read it.
type Plan struct {
	Summary            string   `json:"summary"`
	CodeMap            []string `json:"code_map"`
	Tests              []string `json:"tests"`
	CompletionCriteria []string `json:"completion_criteria"`
}

// ValidateBrief checks a research brief: at least MinBriefSources sources,
// each with an absolute http(s) URL, a parseable retrieval time and a
// non-empty excerpt, and no duplicate URL.
func ValidateBrief(out map[string]any) (Brief, error) {
	var b Brief
	if out == nil {
		return b, fmt.Errorf("%w: brief is empty", ErrValidation)
	}
	b.Summary, _ = out["summary"].(string)
	if strings.TrimSpace(b.Summary) == "" {
		return b, fmt.Errorf("%w: brief has no summary", ErrValidation)
	}
	for _, f := range toList(out["findings"]) {
		if s, ok := f.(string); ok && strings.TrimSpace(s) != "" {
			b.Findings = append(b.Findings, s)
		}
	}
	seen := map[string]bool{}
	for i, raw := range toList(out["sources"]) {
		m, ok := raw.(map[string]any)
		if !ok {
			return b, fmt.Errorf("%w: source %d is not an object", ErrValidation, i)
		}
		s := Source{URL: str(m["url"]), RetrievedAt: str(m["retrieved_at"]), Excerpt: str(m["excerpt"])}
		u, err := url.Parse(s.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return b, fmt.Errorf("%w: source %d has no absolute http url (%q)", ErrValidation, i, s.URL)
		}
		if _, err := parseTime(s.RetrievedAt); err != nil {
			return b, fmt.Errorf("%w: source %d retrieved_at %q is not a time", ErrValidation, i, s.RetrievedAt)
		}
		if strings.TrimSpace(s.Excerpt) == "" {
			return b, fmt.Errorf("%w: source %d (%s) has no excerpt", ErrValidation, i, s.URL)
		}
		key := normaliseURL(s.URL)
		if seen[key] {
			return b, fmt.Errorf("%w: source %s is cited twice", ErrValidation, s.URL)
		}
		seen[key] = true
		b.Sources = append(b.Sources, s)
	}
	if len(b.Sources) < MinBriefSources {
		return b, fmt.Errorf("%w: brief cites %d source(s), at least %d required", ErrValidation, len(b.Sources), MinBriefSources)
	}
	return b, nil
}

// ValidatePlan checks a plan: a non-empty code map, tests and completion
// criteria, and no forbidden path in the code map.
func ValidatePlan(out map[string]any) (Plan, error) {
	var p Plan
	if out == nil {
		return p, fmt.Errorf("%w: plan is empty", ErrValidation)
	}
	p.Summary, _ = out["summary"].(string)
	p.CodeMap = strings2(toList(out["code_map"]))
	p.Tests = strings2(toList(out["tests"]))
	p.CompletionCriteria = strings2(toList(out["completion_criteria"]))
	if len(p.CodeMap) == 0 {
		return p, fmt.Errorf("%w: plan has an empty code map", ErrValidation)
	}
	if len(p.Tests) == 0 {
		return p, fmt.Errorf("%w: plan names no tests", ErrValidation)
	}
	if len(p.CompletionCriteria) == 0 {
		return p, fmt.Errorf("%w: plan has no completion criteria", ErrValidation)
	}
	for _, entry := range p.CodeMap {
		p := strings.TrimSpace(strings.SplitN(entry, ":", 2)[0])
		if p == "" {
			continue
		}
		if err := github.Allowed(p); err != nil {
			return Plan{}, fmt.Errorf("%w: code map touches a forbidden path: %v", ErrValidation, err)
		}
	}
	return p, nil
}

// Patch is the implement stage's output: the files to write (path to
// content) and the paths to delete, as the code worker's run_dir holds them.
type Patch struct {
	Files     map[string]string `json:"files"`
	Deletions []string          `json:"deletions"`
	Summary   string            `json:"summary"`
}

// ValidatePatch checks an implement output: at least one change and no
// forbidden path, so a patch the hook missed is refused here as well, and
// the PR stage refuses it a third time inside github.ProposeChange.
func ValidatePatch(out map[string]any) (Patch, error) {
	var p Patch
	if out == nil {
		return p, fmt.Errorf("%w: patch is empty", ErrValidation)
	}
	p.Summary, _ = out["summary"].(string)
	p.Files = map[string]string{}
	if fm, ok := out["files"].(map[string]any); ok {
		for path, c := range fm {
			p.Files[path] = str(c)
		}
	}
	p.Deletions = strings2(toList(out["deletions"]))
	if len(p.Files)+len(p.Deletions) == 0 {
		return p, fmt.Errorf("%w: patch changes nothing", ErrValidation)
	}
	paths := make([]string, 0, len(p.Files)+len(p.Deletions))
	for path := range p.Files {
		paths = append(paths, path)
	}
	paths = append(paths, p.Deletions...)
	if err := github.CheckPaths(paths...); err != nil {
		return Patch{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}
	return p, nil
}

// ToolCall is the part of a tool_calls row the cross-check reads.
type ToolCall struct {
	Tool  string
	URL   string // input.url, or input.file_path or input.path for a read
	Query string
}

// fetchTools are the tool names that open a URL or a file; the worker's
// native loop names them fetch and workspace_read, the Claude Agent SDK
// WebFetch and Read, the code worker's agent read, glob and grep.
var fetchTools = map[string]bool{
	"fetch": true, "webfetch": true, "web_fetch": true, "read": true, "workspace_read": true, "snapshot": true, "open": true,
}

// CrossCheckSources verifies every source URL of a brief appears in the
// stage run's tool calls as a fetch or read. A brief that cites a page the
// session never opened fails with ErrValidation naming the URL.
func CrossCheckSources(b Brief, calls []ToolCall) error {
	opened := map[string]bool{}
	for _, c := range calls {
		if !fetchTools[strings.ToLower(c.Tool)] || c.URL == "" {
			continue
		}
		opened[normaliseURL(c.URL)] = true
	}
	var missing []string
	for _, s := range b.Sources {
		if !opened[normaliseURL(s.URL)] {
			missing = append(missing, s.URL)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %d source(s) cited but never opened by the session: %s", ErrValidation, len(missing), strings.Join(missing, ", "))
	}
	return nil
}

// writingTools are the tool names a read-only stage may not carry.
var writingTools = map[string]bool{
	"edit": true, "write": true, "multiedit": true, "notebookedit": true, "workspace_write": true, "bash": true, "shell": true, "exec": true, "apply_patch": true,
}

func writingTool(name string) bool { return writingTools[strings.ToLower(name)] }

// ReadOnlyStages are the code stages whose working tree must stay clean.
func ReadOnlyStage(codeStage string) bool { return codeStage == "research" || codeStage == "plan" }

// ToolAllowlist is the list passed in the stage input: the stage's own
// list, with writing tools stripped for a read-only code stage whatever the
// definition says, so a definition edit alone cannot give research a pen.
// A stage with no tools key returns nil (null in the input): the agent keeps
// its own registry tools (worker stages._allowed_tools). An empty list
// (tools: []) still means no tools at all.
func ToolAllowlist(s Stage) []string {
	if s.Tools == nil {
		return nil
	}
	out := make([]string, 0, len(s.Tools))
	for _, t := range s.Tools {
		if s.Type == TypeCode && ReadOnlyStage(s.CodeStage) && writingTool(t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// normaliseURL lower-cases the scheme and host, drops a fragment and a
// trailing slash, so https://A.com/x/ and https://a.com/x#top match.
func normaliseURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.TrimSpace(raw)
	}
	u.Fragment = ""
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("not a time: %q", s)
}

func toList(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case []map[string]any:
		out := make([]any, len(x))
		for i, m := range x {
			out[i] = m
		}
		return out
	}
	return nil
}

func strings2(list []any) []string {
	var out []string
	for _, v := range list {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}
