// Package lead is the lead agent (migration 0060, from the approved AI
// audit, section 4): once a day it reads Mandate's own state, built in
// code into a digest, and one AI call on the reasoning tier turns that into
// at most a few chains of proposals. It only proposes. Each proposal carries
// its action and asset, a plain reason, evidence that points at stored rows,
// the cost and which budget pays, what happens if denied, an expiry and the
// job it would queue. Nothing runs before the operator accepts; an accepted
// chain becomes one workflow run whose lead_apply steps queue real jobs
// through the existing queue, budgets, pauses and kill switch.
//
// Every action is proposed for the operator to accept or deny until the
// operator trusts the lead; it never closes a position itself, it prompts.
package lead

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Tier is how far an action type may ever be trusted.
//
//	0  every proposal waits for you, always (and every type starts here)
//	1  a low risk type you may opt in to accept itself, after a track record
//	2  paper trades: the lead only raises your own open or close prompt
//	3  blocked in code: there is no action type for it at all
type Tier int

// Action is one entry of the closed allowlist. The rows of
// lead_action_types mirror it (TestActionsMatchSchema).
type Action struct {
	Type      string
	Label     string
	Tier      Tier
	NeverAuto bool   // can never accept itself, whatever the record
	Target    string // what the step acts on: asset, thesis, idea, candidate, theme, portfolio
	Stage     string // the budget that pays the job it queues ("" for none)
	JobKind   string // the job it queues ("" when it acts at once)
	Heavy     bool   // spends on AI: never on an unvalidated asset
	Params    []string
	Undo      string // how it is undone, in a sentence
	IfDenied  string // the default "if denied" sentence
}

// Targets.
const (
	TargetAsset     = "asset"
	TargetThesis    = "thesis"
	TargetIdea      = "idea"
	TargetCandidate = "candidate"
	TargetTheme     = "theme"
	TargetPortfolio = "portfolio"
)

// Actions is the closed allowlist, in the page's order.
var Actions = []Action{
	{Type: "research", Label: "Research an asset (deep dive)", Tier: 1, Target: TargetAsset, Stage: "research", JobKind: "research", Heavy: true,
		Params: []string{"questions"}, Undo: "Cancel it while it waits in the queue; once it runs, the spend is final.",
		IfDenied: "Nothing runs. The asset keeps its current research."},
	{Type: "thesis_rebuild", Label: "Rebuild a thesis as a proposal", Tier: 1, Target: TargetAsset, Stage: "portfolio", JobKind: "thesis_build", Heavy: true,
		Params: []string{"reason"}, Undo: "Cancel it while it waits; afterwards reject the proposed version on the asset page.",
		IfDenied: "Nothing runs. The standing thesis stays as it is."},
	{Type: "thesis_accept", Label: "Accept a waiting thesis version", Tier: 0, NeverAuto: true, Target: TargetThesis,
		Undo: "Accept the earlier version again from the thesis history.", IfDenied: "The proposed version keeps waiting for you."},
	{Type: "thesis_reject", Label: "Reject a waiting thesis version", Tier: 0, NeverAuto: true, Target: TargetThesis,
		Params: []string{"reason"}, Undo: "Build the thesis again from the asset page.", IfDenied: "The proposed version keeps waiting for you."},
	{Type: "watchlist_add", Label: "Add to a watchlist", Tier: 1, Target: TargetAsset, Params: []string{"list"},
		Undo: "Remove it from the list.", IfDenied: "The asset stays off the list."},
	{Type: "watchlist_remove", Label: "Remove from a watchlist", Tier: 0, NeverAuto: true, Target: TargetAsset, Params: []string{"list"},
		Undo: "Undo within the window, or add it back.", IfDenied: "The asset stays on the list."},
	{Type: "idea_accept", Label: "Accept a Portfolio idea onto a watchlist", Tier: 0, NeverAuto: true, Target: TargetIdea, Params: []string{"list"},
		Undo: "Remove it from the list.", IfDenied: "The idea stays on Portfolio ideas, outside the full research treatment."},
	{Type: "idea_dismiss", Label: "Dismiss a stale Portfolio idea", Tier: 1, Target: TargetIdea,
		Undo: "Undo within the window, or the daily review may add it again.", IfDenied: "The idea stays on Portfolio ideas."},
	{Type: "signoff_approve", Label: "Approve research on an idea", Tier: 0, NeverAuto: true, Target: TargetCandidate, Stage: "research", JobKind: "research", Heavy: true,
		Undo: "Reopen the decision on Research approvals while the deep dive waits.", IfDenied: "The idea keeps waiting in Research approvals."},
	{Type: "signoff_reject", Label: "Pass on an idea in Research approvals", Tier: 1, Target: TargetCandidate,
		Undo: "Reopen the decision on Research approvals.", IfDenied: "The idea keeps waiting in Research approvals."},
	{Type: "theme_adopt", Label: "Adopt a proposed theme", Tier: 0, NeverAuto: true, Target: TargetTheme, Stage: "portfolio", JobKind: "thesis_build",
		Undo: "Close the theme from its page.", IfDenied: "The theme stays proposed."},
	{Type: "theme_dismiss", Label: "Dismiss a proposed theme", Tier: 0, NeverAuto: true, Target: TargetTheme, Params: []string{"reason"},
		Undo: "Renew it from its page.", IfDenied: "The theme stays proposed."},
	{Type: "book_review", Label: "Queue the book review", Tier: 1, Target: TargetPortfolio, Stage: "portfolio", JobKind: "book_review", Heavy: true,
		Undo: "Cancel it while it waits; afterwards nothing is needed, it only writes a review.", IfDenied: "The last book review stands."},
	{Type: "paper_open_prompt", Label: "Prompt you to open a paper position", Tier: 2, NeverAuto: true, Target: TargetAsset,
		Params: []string{"size_pct", "entry", "invalidation"}, Undo: "Dismiss the prompt.",
		IfDenied: "No prompt is raised. Nothing is ever opened by the lead."},
	{Type: "paper_close_prompt", Label: "Prompt you to close a paper position", Tier: 2, NeverAuto: true, Target: TargetAsset,
		Params: []string{"reason"}, Undo: "Dismiss the prompt.",
		IfDenied: "No prompt is raised. The position stays open; nothing is ever closed by the lead."},
}

// Blocked is tier 3: what the lead may never do, by any name. None of these
// is an action type, the validator refuses them by name and by shape, the
// applier refuses them again, and the trust switch refuses them.
var Blocked = map[string]string{
	"budget_set":          "changing a budget",
	"cap_set":             "changing a cap",
	"daily_cap_set":       "changing a cap",
	"model_policy_set":    "changing which AI does each job",
	"setting_set":         "changing a setting",
	"service_enable":      "switching an AI service on",
	"service_disable":     "switching an AI service off",
	"provider_key_set":    "setting an AI service key",
	"kill_switch":         "the kill switch",
	"pause_set":           "pausing or resuming a section",
	"live_mode":           "live trading",
	"real_money":          "real money",
	"trade_open":          "opening a position",
	"trade_close":         "closing a position",
	"order_place":         "placing an order",
	"code_change_approve": "approving its own code or scorer change",
	"scorer_change":       "changing the scorer",
	"watchlist_edit":      "editing a watchlist without a proposal",
	"auto_accept_opt_in":  "trusting itself",
	"lead_enable":         "switching itself on",
}

// blockedShape catches a tier 3 action under a name not in Blocked.
var blockedShape = regexp.MustCompile(`(?i)(budget|cap\b|_cap|policy|model|provider|service|api_?key|secret|kill|live|real|money|order|withdraw|transfer|setting|enable|disable|trust|auto_accept|scorer|code|merge|deploy)`)

// Errors the validator and the applier return.
var (
	ErrBlocked = errors.New("blocked in code (tier 3)")
	ErrUnknown = errors.New("not an action the lead may propose")
)

// Find returns an allowlisted action. A tier 3 name returns ErrBlocked with
// what it would have done; any other name ErrUnknown.
func Find(actionType string) (Action, error) {
	t := strings.ToLower(strings.TrimSpace(actionType))
	if why, ok := Blocked[t]; ok {
		return Action{}, fmt.Errorf("%w: %s", ErrBlocked, why)
	}
	for _, a := range Actions {
		if a.Type == t {
			return a, nil
		}
	}
	if blockedShape.MatchString(t) {
		return Action{}, fmt.Errorf("%w: %q looks like a change to money, settings or services", ErrBlocked, actionType)
	}
	return Action{}, fmt.Errorf("%w: %q", ErrUnknown, actionType)
}

// AutoEligible reports whether a type could ever accept itself: an
// allowlisted type of tier 1 that is not never_auto.
func AutoEligible(actionType string) bool {
	a, err := Find(actionType)
	return err == nil && a.Tier == 1 && !a.NeverAuto
}

// Types lists the allowlisted type names, sorted.
func Types() []string {
	out := make([]string, 0, len(Actions))
	for _, a := range Actions {
		out = append(out, a.Type)
	}
	sort.Strings(out)
	return out
}

// sensitiveParam is a parameter name no proposal may carry, whatever its
// type: money, settings and services stay the operator's.
var sensitiveParam = regexp.MustCompile(`(?i)(budget|usd|cap|model|policy|provider|service|key|secret|token|live|real|money|amount|order|setting|auto)`)
