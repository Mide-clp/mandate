// Package roles is the core's registry of the roles a deep dive runs: for
// each, the market whose bundle it belongs to (crypto or equity), the stage
// it sits in (research, challenge, review), whether an AI or code does it,
// and its name in the operator's words.
//
// The worker's agent files (worker/agents/*.yaml) are the source of truth
// for which agents exist, their market and their task class;
// TestRegistryMatchesTheAgentFiles keeps this list in step with them (an
// agent_research agent is a research role, a contrarian one the challenge,
// a synthesis one the review). Everything in the core that asks "is this a
// researcher", "which stage is this run" or "which roles does a stock's deep
// dive have" reads it here instead of keeping its own list of names.
//
// A run's role is the runs.role value the worker records: the agent's name,
// except that a stock's final review records "synthesis" (it runs the
// synthesis_equity agent) and the technicals step, done in code, records
// "technicals".
package roles

import "strings"

// Stages, in the order a deep dive runs them.
const (
	Research  = "research"
	Challenge = "challenge"
	Review    = "review"
)

// Markets.
const (
	Crypto = "crypto"
	Equity = "equity"
)

// Role is one role of a deep dive.
type Role struct {
	Key    string `json:"role"`   // runs.role
	Agent  string `json:"agent"`  // the agent file's name; "" for a step done in code
	Market string `json:"market"` // crypto or equity
	Stage  string `json:"stage"`  // research, challenge or review
	By     string `json:"by"`     // ai or code
	Label  string `json:"label"`  // "Wallet data researcher"
	Short  string `json:"short"`  // "Wallet data"
	Note   string `json:"note,omitempty"`
	// Ledger is the cost_ledger kind its model calls bill under.
	Ledger string `json:"-"`
}

// registry is every deep dive role, each market's in the order its bundle
// shows them: researchers, then the challenge, then the review.
var registry = []Role{
	{Key: "project", Agent: "project", Market: Crypto, Stage: Research, By: "ai", Label: "Project researcher", Short: "Project", Ledger: "project"},
	{Key: "social", Agent: "social", Market: Crypto, Stage: Research, By: "ai", Label: "Social media researcher", Short: "Social media", Ledger: "social"},
	{Key: "narrative", Agent: "narrative", Market: Crypto, Stage: Research, By: "ai", Label: "Market story researcher", Short: "Market story", Ledger: "narrative"},
	{Key: "onchain", Agent: "onchain", Market: Crypto, Stage: Research, By: "ai", Label: "Wallet data researcher", Short: "Wallet data", Ledger: "onchain"},
	{Key: "contrarian", Agent: "contrarian", Market: Crypto, Stage: Challenge, By: "ai", Label: "Devil's advocate", Short: "Devil's advocate", Ledger: "contrarian"},
	{Key: "synthesis", Agent: "synthesis", Market: Crypto, Stage: Review, By: "ai", Label: "Final review", Short: "Final review", Ledger: "synthesis"},

	{Key: "business", Agent: "business", Market: Equity, Stage: Research, By: "ai", Label: "Business researcher", Short: "Business", Ledger: "business"},
	{Key: "fundamentals", Agent: "fundamentals", Market: Equity, Stage: Research, By: "ai", Label: "Fundamentals analyst", Short: "Fundamentals", Ledger: "fundamentals"},
	{Key: "ownership", Agent: "ownership", Market: Equity, Stage: Research, By: "ai", Label: "Ownership researcher", Short: "Ownership", Ledger: "ownership"},
	{Key: "news", Agent: "news", Market: Equity, Stage: Research, By: "ai", Label: "News researcher", Short: "News", Ledger: "news"},
	{Key: "technicals", Market: Equity, Stage: Research, By: "code", Label: "Technicals", Short: "Technicals", Note: "computed in code, no AI"},
	{Key: "contrarian_equity", Agent: "contrarian_equity", Market: Equity, Stage: Challenge, By: "ai", Label: "Devil's advocate", Short: "Devil's advocate", Ledger: "contrarian"},
	{Key: "synthesis", Agent: "synthesis_equity", Market: Equity, Stage: Review, By: "ai", Label: "Final review", Short: "Final review", Ledger: "synthesis"},
}

// MarketOf is the market of a subject kind: equity for a stock, crypto for
// everything else (the worker's agents.market_of).
func MarketOf(kind string) string {
	if strings.EqualFold(strings.TrimSpace(kind), "stock") {
		return Equity
	}
	return Crypto
}

// Plan is the roles a market's deep dive runs, in order. An unknown market
// is crypto.
func Plan(market string) []Role {
	if market != Equity {
		market = Crypto
	}
	var out []Role
	for _, r := range registry {
		if r.Market == market {
			out = append(out, r)
		}
	}
	return out
}

// All is every role in the registry, both markets.
func All() []Role { return append([]Role(nil), registry...) }

// Lookup finds a run's role. A key both markets share (synthesis) answers
// the crypto entry; its stage and words are the same.
func Lookup(key string) (Role, bool) {
	for _, r := range registry {
		if r.Key == key {
			return r, true
		}
	}
	return Role{}, false
}

// LookupIn finds a run's role in one market's plan first, then anywhere.
func LookupIn(market, key string) (Role, bool) {
	for _, r := range Plan(market) {
		if r.Key == key {
			return r, true
		}
	}
	return Lookup(key)
}

// StageOf is a run's stage; a role the registry does not know is research
// (an older or one-off researcher).
func StageOf(key string) string {
	if r, ok := Lookup(key); ok {
		return r.Stage
	}
	return Research
}

// IsResearcher says whether a run's role is an AI researcher of either
// market (the technicals step, done in code, is not).
func IsResearcher(key string) bool {
	r, ok := Lookup(key)
	return ok && r.Stage == Research && r.By == "ai"
}

// IsChallenge says whether a run's role is a devil's advocate of either market.
func IsChallenge(key string) bool { return StageOf(key) == Challenge }

// Researchers is a market's AI researchers, in order.
func Researchers(market string) []string {
	var out []string
	for _, r := range Plan(market) {
		if r.Stage == Research && r.By == "ai" {
			out = append(out, r.Key)
		}
	}
	return out
}

// ChallengeOf and ReviewOf are a market's challenge and review roles.
func ChallengeOf(market string) string { return stageKey(market, Challenge) }
func ReviewOf(market string) string    { return stageKey(market, Review) }

func stageKey(market, stage string) string {
	for _, r := range Plan(market) {
		if r.Stage == stage {
			return r.Key
		}
	}
	return ""
}

// LedgerKind is the cost_ledger kind a run's model calls bill under, "" when
// the registry does not know the role.
func LedgerKind(key string) string {
	if r, ok := Lookup(key); ok {
		return r.Ledger
	}
	return ""
}

// Label and Short are a run's role in words; an unknown role reads as its
// key with spaces and a capital ("Researcher" for none).
func Label(key string) string {
	if r, ok := Lookup(key); ok {
		return r.Label
	}
	return fallback(key)
}

func Short(key string) string {
	if r, ok := Lookup(key); ok {
		return r.Short
	}
	return fallback(key)
}

func fallback(key string) string {
	k := strings.TrimSpace(strings.ReplaceAll(key, "_", " "))
	if k == "" {
		return "Researcher"
	}
	return strings.ToUpper(k[:1]) + k[1:]
}
