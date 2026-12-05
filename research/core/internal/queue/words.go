// Package queue is the job queue as the operator reads it: what is queued,
// running and pending. It reads the jobs table in the worker's own claim order
// (worker/worker/db.py claim_job: priority, then age, among the jobs that are
// due), estimates when each will start from how long recent jobs of the same
// kind took, and says in plain words why a job waits and whether that reason
// still holds. Every sentence is composed here; the console formats figures
// and writes none of its own. Nothing here writes to the database: the
// operator's actions live in api/queue.go.
package queue

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mide-clp/mandate/research/core/internal/controls"
)

// The claim priorities. Mandate queues its own work at 1 and 2 (the
// scout's picks, a list's research and the daily passes); a job the
// operator queues goes in at 3, so it is claimed before any of them.
const (
	PriorityRoutine = 1
	PriorityMandate = 2
	PriorityYou     = 3
	// ByYou is jobs.queued_by for a job the operator queued.
	ByYou = "you"
)

// Kinds are the job kinds the worker has a handler for (worker/worker/db.py
// KNOWN_KINDS; api.TestJobKindsMatchTheWorker keeps the lists equal). A
// queued job of another kind never runs: the worker fails it.
var Kinds = []string{"research", "research_single", "synthesis", "scout", "stage", "retro",
	"fact_pack", "predicate_check", "thesis_build", "book_review", "eval_replay", "theme_draft", "position_note", "idea_lines", "theme_note", "theme_upside", "lead_plan", "asset_ask"}

// Known reports whether the worker handles kind.
func Known(kind string) bool {
	for _, k := range Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// words is the Go copy of the console's job word map
// (console/app/src/lib/copy/jobs.ts, JOBS): a job kind or an AI role in the
// operator's words, singular and plural. TestWordsMatchTheConsole keeps the
// two equal for every key they share.
var words = map[string][2]string{
	"scout":           {"quick screen", "quick screens"},
	"gate":            {"safety check", "safety checks"},
	"research":        {"deep dive", "deep dives"},
	"bundle":          {"deep dive", "deep dives"},
	"agent":           {"deep dive", "deep dives"},
	"research_single": {"research session", "research sessions"},
	"project":         {"project researcher", "project researchers"},
	"social":          {"social media researcher", "social media researchers"},
	"narrative":       {"market story researcher", "market story researchers"},
	"onchain":         {"wallet data researcher", "wallet data researchers"},
	"contrarian":      {"devil's advocate", "devil's advocates"},
	"synthesis":       {"final review", "final reviews"},
	// a stock's roles (core/internal/roles); its devil's advocate bills as contrarian
	"business":          {"business researcher", "business researchers"},
	"fundamentals":      {"fundamentals analyst", "fundamentals analysts"},
	"ownership":         {"ownership researcher", "ownership researchers"},
	"news":              {"news researcher", "news researchers"},
	"technicals":        {"technicals step", "technicals steps"},
	"contrarian_equity": {"devil's advocate", "devil's advocates"},
	"fact_pack":         {"fact refresh", "fact refreshes"},
	"predicate_check":   {"thesis rule check", "thesis rule checks"},
	"predicate":         {"thesis rule check", "thesis rule checks"},
	"thesis":            {"thesis check", "thesis checks"},
	"monitor":           {"thesis check", "thesis checks"},
	"thesis_build":      {"thesis draft", "thesis drafts"},
	"book_review":       {"portfolio review", "portfolio reviews"},
	"stage":             {"workflow step", "workflow steps"},
	"retro":             {"closed position review", "closed position reviews"},
	"eval_replay":       {"quality replay", "quality replays"},
	"theme_draft":       {"theme draft", "theme drafts"},
	"theme_note":        {"theme note", "theme notes"},
	"theme_upside":      {"theme upside pick", "theme upside picks"},
	"lead_plan":         {"lead reading", "lead readings"},
	"asset_ask":         {"asset question", "asset questions"},
	"theme":             {"theme draft", "theme drafts"},
	"position_note":     {"position note", "position notes"},
	"idea_lines":        {"idea line", "idea lines"},
	"improve":           {"self-improvement", "self-improvements"},
	"other":             {"other", "other"},
}

// Word is a job kind in words, lower case: Word("scout", 3) is "quick screens".
func Word(kind string, n int) string {
	k := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(kind)), " ", "_")
	w, ok := words[k]
	if !ok {
		one := strings.ReplaceAll(k, "_", " ")
		if one == "" {
			one = "job"
		}
		w = [2]string{one, one + "s"}
	}
	if n == 1 {
		return w[0]
	}
	return w[1]
}

// Title is a job kind as a label: Title("scout") is "Quick screen".
func Title(kind string) string { return capFirst(Word(kind, 1)) }

// RoleTitle is a research role as a label, "Wallet data researcher"; an
// empty role is the job's own kind.
func RoleTitle(role, kind string) string {
	if role == "" {
		return Title(kind)
	}
	return Title(role)
}

// Researchers are the research roles in the registry's order.
var Researchers = []string{"project", "social", "narrative", "onchain"}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lowerFirst(s string) string {
	if s == "" || (len(s) > 1 && strings.ToUpper(s[:2]) == s[:2]) {
		return s // an acronym keeps its case
	}
	for _, name := range []string{"Anthropic", "DeepSeek", "Gemini", "Move to front", "Try this step again"} {
		if strings.HasPrefix(s, name) {
			return s // a name keeps its capital
		}
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func andList(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// Ordinal is 1st, 2nd, 3rd, 4th, 11th, 12th, 13th, 21st.
func Ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// Plural is "1 job", "3 jobs".
func Plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// ProviderName is a provider as the operator names it.
func ProviderName(id string) string {
	switch strings.ToLower(id) {
	case "anthropic":
		return "Anthropic"
	case "deepseek":
		return "DeepSeek"
	case "google", "gemini":
		return "Gemini"
	case "":
		return "an AI service"
	}
	return capFirst(id)
}

// providerID folds Gemini into google, as provider_status keys it.
func providerID(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "gemini" {
		return "google"
	}
	return n
}

// ServiceWaitSentence says how many jobs of each kind wait because every
// AI service they may use is at its own cap or turned off, and why, naming
// the cause of the kind with the most: "6 deep dives wait for an AI
// service: DeepSeek's cap is reached and Anthropic is off." Empty when none.
func ServiceWaitSentence(byKind map[string]int, blocks map[string]controls.Block) string {
	type kc struct {
		kind string
		n    int
	}
	var ks []kc
	total := 0
	for k, n := range byKind {
		if n > 0 {
			ks = append(ks, kc{k, n})
			total += n
		}
	}
	if total == 0 {
		return ""
	}
	sort.Slice(ks, func(a, b int) bool {
		if ks[a].n != ks[b].n {
			return ks[a].n > ks[b].n
		}
		return ks[a].kind < ks[b].kind
	})
	var parts []string
	for _, k := range ks {
		parts = append(parts, strconv.Itoa(k.n)+" "+Word(k.kind, k.n))
	}
	verb := "wait"
	if total == 1 {
		verb = "waits"
	}
	s := andList(parts) + " " + verb + " for an AI service"
	if b, ok := blocks[ks[0].kind]; ok && b.Pill != "" {
		s += ": " + b.Pill
	}
	return capFirst(s) + "."
}
