// copy-lint-ignore-file: harness settings and alerts carried in the platform; no Long Tail app shows these words.

// Package notify is the in-app notification store (migration 0042): one
// row per thing worth telling the operator, read by the console's bell, its
// Notifications page and the Watchlist's Price alerts. Notify writes or
// updates a row, Resolve closes one whose condition cleared, and both put a
// verbless row on the events table (topic notification.created or
// notification.read) so the one live stream the console already holds
// refreshes the bell; the Tape skips it (no verb, no sentence).
//
// The package imports nothing that imports alerts, so alerts.Raise and the
// rule engine can call it.
package notify

import "strings"

// Kind is the closed list of notification kinds. A new kind is born here
// and in a migration's notifications_kind_check, never as free text
// (TestKindsMatchSchema keeps the two equal).
type Kind string

// Severity is how loudly a row asks: needs_you and worth_knowing count on
// the bell; fyi shows only on the Notifications page.
type Severity string

const (
	NeedsYou     Severity = "needs_you"
	WorthKnowing Severity = "worth_knowing"
	FYI          Severity = "fyi"
)

// Rank orders severities, most severe first.
func (s Severity) Rank() int {
	switch s {
	case NeedsYou:
		return 0
	case WorthKnowing:
		return 1
	}
	return 2
}

// ValidSeverity reports whether s is one of the three.
func ValidSeverity(s string) bool {
	return s == string(NeedsYou) || s == string(WorthKnowing) || s == string(FYI)
}

// The kinds. The first group comes from alerts (rule types and system
// alerts), the second from the events the harness already writes, the
// third from conditions checked every minute.
const (
	PriceMove       Kind = "price_move"
	ThesisBroken    Kind = "thesis_broken"
	ThesisResult    Kind = "thesis_result"
	PositionExited  Kind = "position_exited"
	ScoreChange     Kind = "score_change"
	Contradiction   Kind = "contradiction"
	SourceRemoved   Kind = "source_removed"
	ThemeStatus     Kind = "theme_status"
	ThemeNew        Kind = "theme_new"
	BudgetThreshold Kind = "budget_threshold"
	ProviderPaused  Kind = "provider_paused"
	PortfolioReview Kind = "portfolio_review"
	OtherAlert      Kind = "alert"

	JobFailed      Kind = "job_failed"
	JobInterrupted Kind = "job_interrupted"
	BundleReady    Kind = "bundle_ready"
	ReportCreated  Kind = "report_created"
	AISwitched     Kind = "ai_switched"
	KillSwitch     Kind = "kill_switch"
	StagePaused    Kind = "stage_paused"

	SignoffWaiting   Kind = "signoff_waiting"
	ThesisStale      Kind = "thesis_stale"
	BudgetStop       Kind = "budget_stop"
	JobsHeld         Kind = "jobs_held"
	FeedFailing      Kind = "feed_failing"
	ExitTarget       Kind = "exit_target"
	ReviewEscalation Kind = "review_escalation"
	LoopMissed       Kind = "loop_missed"
	LedgerDrift      Kind = "ledger_drift"
	ExitPrompt       Kind = "exit_prompt"

	// The daily theme review (migration 0050): its digest, and one theme
	// condition broken while the theme's status stays where it is.
	ThemeReview    Kind = "theme_review"
	ThemeCondition Kind = "theme_condition"
	// The trend radar (migration 0051): a radar theme was drafted.
	TrendEmerging Kind = "trend_emerging"
	// Migration 0057: the promoter's would-be paper buy waits for you
	// (nothing buys on an AI score alone), and every automatic exit the
	// paper trader takes (stop loss, trailing stop, take profit) is told.
	PaperBuyPrompt Kind = "paper_buy_prompt"
	AutoExit       Kind = "auto_exit"
	// Migration 0059: the top upside pick of an adopted theme changed.
	ThemeUpside Kind = "theme_upside"
	// The lead agent (migration 0060): one row per chain of proposals it
	// asks you to accept or deny. Nothing it proposes runs before you do.
	LeadChain Kind = "lead_chain"
	// Ask the harness (migration 0062): the answer to a question you asked
	// on an asset's page is ready. What it proposes waits there for you.
	AssetAsk Kind = "asset_ask"
)

// Info is one kind as the console shows it: its label in the Notify me
// grid, its group, its usual severity, and the alert_events entry that
// governs it ("" when the setting never covered it).
type Info struct {
	Kind     Kind     `json:"kind"`
	Label    string   `json:"label"`
	Group    string   `json:"group"`
	Severity Severity `json:"severity"`
	Event    string   `json:"event,omitempty"`
	Help     string   `json:"help"`
}

// Kinds lists every kind in the grid's order.
var Kinds = []Info{
	{KillSwitch, "The kill switch was turned on", "Harness", NeedsYou, "", "Everything stops until it is turned off."},
	{BudgetStop, "The budget stopped everything", "Money", NeedsYou, "", "Open while everything waits for you after the budget reached its cap."},
	{BudgetThreshold, "A budget warning crossed", "Money", WorthKnowing, "budget_threshold", "Each warning point you set on Money, once a day or month."},
	{LedgerDrift, "Our spend figures drifted from a service's own", "Money", WorthKnowing, "", "When the ledger and an AI service disagree past your tolerance."},
	{ProviderPaused, "An AI service paused", "AI services", WorthKnowing, "provider_paused", "A service went into a cooldown; jobs use the next one in each list."},
	{JobsHeld, "Jobs are held by a service cap", "AI services", WorthKnowing, "", "Your jobs wait because every service they may use is at its own cap or off."},
	{AISwitched, "A step moved to another AI service", "AI services", FYI, "", "The fallback took over because a service reached its cap."},
	{SignoffWaiting, "Ideas wait for research approval", "Research", NeedsYou, "", "Open while any find waits before its deep dive."},
	{BundleReady, "A deep dive finished", "Research", NeedsYou, "", "Ready for you to watch or reject."},
	{JobFailed, "Jobs failed", "Research", WorthKnowing, "", "Grouped by reason, per hour."},
	{JobInterrupted, "A restart interrupted a job", "Research", FYI, "", "It went back in line and keeps its place."},
	{ReportCreated, "A research report was written", "Research", FYI, "", ""},
	{AssetAsk, "The answer to your question is ready", "Research", WorthKnowing, "", "A question you asked on an asset's page was answered. What it proposes waits there for your Accept or Deny."},
	{StagePaused, "A stage was paused", "Research", WorthKnowing, "", "A pause from Controls, yours or an automatic one."},
	{FeedFailing, "A data feed is failing", "Research", WorthKnowing, "", "Open while the feed's last read failed."},
	{ScoreChange, "A score moved", "Research", WorthKnowing, "", ""},
	{Contradiction, "New evidence contradicts a thesis", "Research", WorthKnowing, "", ""},
	{SourceRemoved, "A cited source changed or went away", "Research", WorthKnowing, "", ""},
	{ThemeStatus, "A theme weakened or was invalidated", "Themes", WorthKnowing, "theme_status", ""},
	{ThemeNew, "A new theme was proposed", "Themes", WorthKnowing, "theme_new", ""},
	{ThemeReview, "The daily theme review found changes", "Themes", WorthKnowing, "", "Once a day, after the thesis checks: what changed in each theme, worked out in code."},
	{ThemeCondition, "A theme condition broke", "Themes", WorthKnowing, "", "One condition failed its checks while the theme's status did not change."},
	{ThemeUpside, "A theme's best upside pick changed", "Themes", WorthKnowing, "", "Once a day per adopted theme, ranked in code with one cheap AI call for the reasoning. Nothing is bought."},
	{TrendEmerging, "The trend radar drafted a theme", "Themes", WorthKnowing, "", "A trend seen on 3 of the last 5 days became a proposal; nothing is adopted until you say so."},
	{LeadChain, "The lead proposed a chain of actions", "Lead", NeedsYou, "", "One row per chain, with its reasons and cost. Nothing runs until you accept it on the Lead page."},
	{PriceMove, "A big price move", "Portfolio", WorthKnowing, "price_move", "Against your average cost or a list's entry price."},
	{ExitTarget, "An exit-plan target was reached", "Portfolio", NeedsYou, "", "Open while a paper position sits at or past a target."},
	{ExitPrompt, "A trade's locked thesis broke: close the position", "Portfolio", NeedsYou, "", "A fatal locked condition failed on two checks in a row. Nothing closes on its own."},
	{PaperBuyPrompt, "The paper policy would buy: accept or dismiss", "Portfolio", NeedsYou, "", "A scored report passed the paper policy. Nothing is bought until you accept."},
	{AutoExit, "The paper trader exited a position on its own", "Portfolio", WorthKnowing, "", "Stop loss, trailing stop and take profit exits stay automatic; each one is told here."},
	{ThesisBroken, "A thesis broke", "Portfolio", NeedsYou, "thesis_broken", ""},
	{ThesisStale, "A thesis is out of date", "Portfolio", WorthKnowing, "", "Newer research disagrees with the version you hold."},
	{ThesisResult, "A thesis was rebuilt", "Portfolio", WorthKnowing, "", ""},
	{PositionExited, "A position was closed", "Portfolio", WorthKnowing, "", ""},
	{PortfolioReview, "The daily portfolio review finished", "Portfolio", WorthKnowing, "portfolio_review", ""},
	{ReviewEscalation, "The daily review asked for a deep dive", "Portfolio", WorthKnowing, "", ""},
	{LoopMissed, "A scheduled run was missed or restarted", "Harness", WorthKnowing, "", "A loop that crashed and restarted, or a daily run that is late."},
	{OtherAlert, "Other alerts", "Harness", WorthKnowing, "", ""},
}

// InfoOf returns a kind's row; ok is false for an unknown kind.
func InfoOf(k Kind) (Info, bool) {
	for _, i := range Kinds {
		if i.Kind == k {
			return i, true
		}
	}
	return Info{}, false
}

// Valid reports whether k is in the closed list.
func Valid(k Kind) bool {
	_, ok := InfoOf(k)
	return ok
}

// KindOfAlert maps an alert to its kind: a rule's type, or a system
// alert's event (alerts.Raise).
func KindOfAlert(ruleType, event string) Kind {
	switch ruleType {
	case "price_vs_entry", "liquidity_change":
		return PriceMove
	case "predicate_breach":
		return ThesisBroken
	case "rerearch_result":
		return ThesisResult
	case "exit_logged":
		return PositionExited
	case "score_change":
		return ScoreChange
	case "new_contradiction":
		return Contradiction
	case "source_removed":
		return SourceRemoved
	case "theme_status":
		return ThemeStatus
	case "theme_new":
		return ThemeNew
	}
	switch event {
	case "budget_threshold":
		return BudgetThreshold
	case "provider_paused":
		return ProviderPaused
	case "portfolio_review":
		return PortfolioReview
	}
	return OtherAlert
}

// SeverityOfAlert maps an alert's severity: fatal and act need you,
// structural and watch are worth knowing.
func SeverityOfAlert(s string) Severity {
	switch s {
	case "fatal", "act":
		return NeedsYou
	}
	return WorthKnowing
}

// The Notification Center's groups (decision D37): one per app, and the
// platform's own. A row's scope comes from its app and, for the research
// core's rows, its kind: the kinds in the Harness, Money and AI services
// groups are the platform's (the kill switch, the daily cap, the AI services
// every app shares), the rest are the research app's.
const (
	ScopeResearch = "research"
	ScopeMeme     = "meme"
	ScopePlatform = "platform"
)

// platformGroups are the kind groups that belong to the platform.
var platformGroups = map[string]bool{"Harness": true, "Money": true, "AI services": true}

// PlatformKinds lists the kinds filed under the platform, in grid order.
func PlatformKinds() []string {
	var out []string
	for _, i := range Kinds {
		if platformGroups[i.Group] {
			out = append(out, string(i.Kind))
		}
	}
	return out
}

// ValidScope reports whether s names a group.
func ValidScope(s string) bool { return s == ScopeResearch || s == ScopeMeme || s == ScopePlatform }

// ScopeOf files one row: meme for Meme Desk's rows, platform for a research
// row of a platform kind, research otherwise.
func ScopeOf(app string, k Kind) string {
	if app == ScopeMeme {
		return ScopeMeme
	}
	if i, ok := InfoOf(k); ok && platformGroups[i.Group] {
		return ScopePlatform
	}
	return ScopeResearch
}

// scopeWhere is one scope's SQL condition; the kind list is the constant
// PlatformKinds, quoted here, never a client's value.
func scopeWhere(alias, scope string) string {
	ks := PlatformKinds()
	q := make([]string, len(ks))
	for i, k := range ks {
		q[i] = "'" + k + "'"
	}
	list := "(" + strings.Join(q, ", ") + ")"
	switch scope {
	case ScopeMeme:
		return alias + ".app = 'meme'"
	case ScopePlatform:
		return "(" + alias + ".app <> 'meme' and " + alias + ".kind in " + list + ")"
	default:
		return "(" + alias + ".app <> 'meme' and " + alias + ".kind not in " + list + ")"
	}
}
