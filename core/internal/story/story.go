// Package story reads the sample team's story (fixtures/sample/story.json):
// the one source for everything Mandate shows about the sample team, the
// example team served with sample data when no keys are set. It names the
// team, its members and the signatures a fix needs, the treasury it holds,
// the hourly checks that find one problem, the steps the agent never
// reached in the recorded run (written in the recording's own format), the
// fix, who signed it and when, its carrying out and the check after it.
//
// internal/sample plays the story through the normal store and API paths
// (seeded rows, the recorded investigation, synthetic proposal, signature,
// carry-out and check rows); the API serves its eleven moments
// (GET /api/story) from what was stored, so every screen agrees.
//
// Nothing in it is live: chain reads are replayed, nothing is ever signed
// or sent. The names are made up and the addresses are synthetic
// (scripts/address-pins.txt).
package story

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

// DefaultPath is where the story lives, relative to the app's folder.
const DefaultPath = "fixtures/sample/story.json"

// Stages are the five stages of a problem, in order.
var Stages = []string{"Found", "Looked into", "Fix waiting", "Signed", "Back within limit"}

// Story is fixtures/sample/story.json.
type Story struct {
	Version int    `json:"version"`
	About   string `json:"about"`
	Team    Team   `json:"team"`
	// Fixtures is the folder of recorded answers the story is played on
	// (prices from CoinGecko, the multisig from chain.json).
	Fixtures         string   `json:"fixtures"`
	Members          []Member `json:"members"`
	SignaturesNeeded int      `json:"signatures_needed"`
	// TimeLockHours is the team's Squads time lock: how long an approved
	// transaction waits before it can run (0: none).
	TimeLockHours float64    `json:"time_lock_hours"`
	Treasury      Treasury   `json:"treasury"`
	Problem       Problem    `json:"problem"`
	Checks        []Time     `json:"checks"`
	LookingInto   Looking    `json:"looking_into"`
	Fix           Fix        `json:"fix"`
	Signatures    []Signed   `json:"signatures"`
	CarriedOut    CarriedOut `json:"carried_out"`
	CheckAfter    Time       `json:"check_after"`
	Moments       []Moment   `json:"moments"`
	// WeekBefore is the week before the first check: hourly checks on the
	// treasury as it was before some tokens came in, so every rule has 7
	// days of hourly readings to draw (cross-check finding 4).
	WeekBefore *WeekBefore `json:"week_before,omitempty"`
}

// WeekBefore names how many hourly checks ran before the story's first
// one, and the whole tokens by symbol that came in after the last of them.
type WeekBefore struct {
	Hours  int                `json:"hours"`
	CameIn map[string]float64 `json:"came_in"`
	About  string             `json:"about"`
}

// Time is an RFC 3339 UTC time.
type Time = time.Time

// Team is the team's name and dates.
type Team struct {
	Name string `json:"name"`
	// RecordedOn is the day the story happens, "2026-12-03".
	RecordedOn        string  `json:"recorded_on"`
	RulesInForceSince Time    `json:"rules_in_force_since"`
	SampleBanner      string  `json:"sample_banner"`
	ExpiryHours       int     `json:"expiry_hours"`
	MaxProposalUSD    float64 `json:"max_proposal_usd"`
}

// Member is one person in the team's Squads (the agent is not listed).
type Member struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Role    string `json:"role"`
}

// Holding is one token the treasury holds, in whole tokens.
type Holding struct {
	Symbol   string  `json:"symbol"`
	Mint     string  `json:"mint"`
	Amount   float64 `json:"amount"`
	Decimals int     `json:"decimals"`
	Native   bool    `json:"native,omitempty"`
}

// Treasury is what the team holds until the fix is carried out.
type Treasury struct {
	MonthlySpendUSD float64   `json:"monthly_spend_usd"`
	Holdings        []Holding `json:"holdings"`
}

// Problem names the rule that breaks (its line id in the starter rules)
// and the token.
type Problem struct {
	Rule  string `json:"rule"`
	Token string `json:"token"`
}

// Looking is the looking-into step: the recorded investigation, and the
// exchanges it never reached written in the same replay format, in the
// recording's ids and on its clock. StartsAt is when the recording's
// first exchange happens in the story; every recorded time moves by the
// same amount.
type Looking struct {
	Recording string `json:"recording"`
	StartsAt  Time   `json:"starts_at"`
	// Skip are recorded lines (0-based) left out: the sessions that failed
	// when the model was busy, and the note written without them.
	Skip []int `json:"skip"`
	// Add are exchanges sent after a recorded line, by line number.
	Add map[string][]json.RawMessage `json:"add"`
}

// Fix is the fix the agent proposes: a swap of the plan the agent chose.
// SellAmount must be the plan's (code sizes it from the stored facts). No
// route can be asked for, so the route's figures come from the plan: it
// gives out the plan's expected amount, its minimum is that less the
// slippage the policy allows (MinReceived), and the swap fills at the
// expected amount (Received).
type Fix struct {
	Plan             string   `json:"plan"`
	SellSymbol       string   `json:"sell_symbol"`
	SellAmount       float64  `json:"sell_amount"`
	BuySymbol        string   `json:"buy_symbol"`
	BuyMint          string   `json:"buy_mint"`
	AMMs             []string `json:"amms"`
	TransactionIndex int64    `json:"transaction_index"`
	BuiltAt          Time     `json:"built_at"`
	CheckedAt        Time     `json:"checked_at"`
	ProposedAt       Time     `json:"proposed_at"`
	Checks           []Check  `json:"checks"`
	Reason           string   `json:"reason"`
	IfNobodySigns    string   `json:"if_nobody_signs"`
}

// Check is one of the four safety checks, as it passed. The price check has
// no sentence: it is the station's own check (guard.CheckSwapPrice), run on
// the stored prices, and says its own figures.
type Check struct {
	Step     string `json:"step"`
	Sentence string `json:"sentence"`
}

// Signed is one signature in Squads.
type Signed struct {
	Member string `json:"member"`
	At     Time   `json:"at"`
}

// CarriedOut is the signer who carried the fix out, and when.
type CarriedOut struct {
	By string `json:"by"`
	At Time   `json:"at"`
}

// MinReceived is the least the swap may give back: the expected amount less
// the slippage the policy allows (basis points), in whole tokens.
func MinReceived(expected float64, slippageBps int) float64 {
	return math.Floor(expected * (1 - float64(slippageBps)/10000))
}

// Received is what the sample swap gave back: the plan's expected amount,
// in whole tokens.
func Received(expected float64) float64 { return math.Floor(expected) }

// Moment is one of the eleven moments the front door steps through.
type Moment struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Stage string `json:"stage"`
	// Screen is where the moment is seen: home, problem or fix.
	Screen  string   `json:"screen"`
	Says    string   `json:"says"`
	Could   []string `json:"could"`
	Couldnt []string `json:"couldnt"`
}

// Load reads and checks a story file.
func Load(path string) (*Story, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Story
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("story: %w", err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Find looks for the story from the app's folder: MANDATE_STORY, else
// DefaultPath.
func Find() string {
	if p := os.Getenv("MANDATE_STORY"); p != "" {
		return p
	}
	return DefaultPath
}

// RecordingPath is the recorded investigation's file.
func (s *Story) RecordingPath(base string) string {
	return filepath.Join(base, s.Fixtures, s.LookingInto.Recording)
}

// Day is the story's day at 00:00 UTC.
func (s *Story) Day() time.Time {
	d, _ := time.Parse("2006-01-02", s.Team.RecordedOn)
	return d.UTC()
}

// DayWords is the day as a table writes it: "3 Dec 2026".
func (s *Story) DayWords() string { return s.Day().Format("2 Jan 2006") }

// WeekChecks are the hourly checks of the week before the first check,
// oldest first, the last one an hour before it.
func (s *Story) WeekChecks() []time.Time {
	if s.WeekBefore == nil || len(s.Checks) == 0 {
		return nil
	}
	out := make([]time.Time, 0, s.WeekBefore.Hours)
	for i := s.WeekBefore.Hours; i >= 1; i-- {
		out = append(out, s.Checks[0].Add(-time.Duration(i)*time.Hour).UTC())
	}
	return out
}

// End is the story's last moment: the check after the fix.
func (s *Story) End() time.Time { return s.CheckAfter.UTC() }

// MemberByAddress finds a member.
func (s *Story) MemberByAddress(a string) (Member, bool) {
	for _, m := range s.Members {
		if m.Address == a {
			return m, true
		}
	}
	return Member{}, false
}

// Holding finds a held token by symbol.
func (s *Story) Holding(sym string) (Holding, bool) {
	for _, h := range s.Treasury.Holdings {
		if h.Symbol == sym {
			return h, true
		}
	}
	return Holding{}, false
}

// Validate checks the story's own consistency: names, eleven moments in
// the five stages, and every time on the story's day and in order.
func (s *Story) Validate() error {
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf("story: "+f, a...)) }
	if s.Team.Name == "" {
		bad("the team has no name")
	}
	if s.Day().IsZero() {
		bad("recorded_on %q is not a date", s.Team.RecordedOn)
	}
	if len(s.Members) == 0 || s.SignaturesNeeded <= 0 || s.SignaturesNeeded > len(s.Members) {
		bad("%d signatures of %d members", s.SignaturesNeeded, len(s.Members))
	}
	if s.TimeLockHours < 0 {
		bad("a time lock of %v hours", s.TimeLockHours)
	}
	if len(s.Signatures) != s.SignaturesNeeded {
		bad("%d signatures, %d needed", len(s.Signatures), s.SignaturesNeeded)
	}
	for _, g := range s.Signatures {
		if _, ok := s.MemberByAddress(g.Member); !ok {
			bad("a signature from %s, who is not a member", g.Member)
		}
	}
	if _, ok := s.MemberByAddress(s.CarriedOut.By); !ok {
		bad("carried out by %s, who is not a member", s.CarriedOut.By)
	}
	if _, ok := s.Holding(s.Problem.Token); !ok {
		bad("the treasury holds no %s", s.Problem.Token)
	}
	if len(s.Moments) != 11 {
		bad("%d moments, not 11", len(s.Moments))
	}
	last := -1
	for _, m := range s.Moments {
		i := -1
		for k, st := range Stages {
			if st == m.Stage {
				i = k
			}
		}
		if i < 0 {
			bad("moment %s: %q is not one of the five stages", m.ID, m.Stage)
		} else if i < last {
			bad("moment %s goes back a stage", m.ID)
		} else {
			last = i
		}
	}
	// Every time in order, on the story's day.
	times := append([]time.Time{}, s.Checks...)
	times = append(times, s.LookingInto.StartsAt, s.Fix.BuiltAt, s.Fix.CheckedAt, s.Fix.ProposedAt)
	for _, g := range s.Signatures {
		times = append(times, g.At)
	}
	times = append(times, s.CarriedOut.At, s.CheckAfter)
	for _, t := range times {
		if !t.UTC().Truncate(24 * time.Hour).Equal(s.Day()) {
			bad("%s is not on %s", t.UTC().Format(time.RFC3339), s.Team.RecordedOn)
		}
	}
	for i := 1; i < len(s.Checks); i++ {
		if !s.Checks[i].After(s.Checks[i-1]) {
			bad("check %d is not after the one before", i+1)
		}
	}
	if w := s.WeekBefore; w != nil {
		if w.Hours < 1 || w.Hours > 24*30 {
			bad("week_before.hours %d is not 1 to 720", w.Hours)
		} else if len(s.Checks) > 0 && s.WeekChecks()[0].Before(s.Team.RulesInForceSince) {
			bad("week_before starts before the rules were in force")
		}
		for sym := range w.CameIn {
			if _, ok := s.Holding(sym); !ok {
				bad("week_before.came_in names %s, which the treasury does not hold", sym)
			}
		}
	}
	steps := []time.Time{s.LookingInto.StartsAt, s.Fix.BuiltAt, s.Fix.CheckedAt, s.Fix.ProposedAt}
	for _, g := range s.Signatures {
		steps = append(steps, g.At)
	}
	steps = append(steps, s.CarriedOut.At, s.CheckAfter)
	for i := 1; i < len(steps); i++ {
		if !steps[i].After(steps[i-1]) {
			bad("the steps after the looking-into are out of order at %s", steps[i].UTC().Format(time.RFC3339))
		}
	}
	return errors.Join(errs...)
}

// SampleAt is the moment a check-up of the sample team reads: the last
// hourly check before the problem was looked into (the check that found
// it), on the treasury it held then.
func (s *Story) SampleAt() time.Time {
	at := s.Day()
	for _, c := range s.Checks {
		if !c.After(s.LookingInto.StartsAt) {
			at = c
		}
	}
	return at.UTC()
}
