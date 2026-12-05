package api

import (
	"net/http"

	"github.com/mide-clp/mandate/internal/checkup"
	"github.com/mide-clp/mandate/internal/draft"
	"github.com/mide-clp/mandate/internal/holdingrules"
	"github.com/mide-clp/mandate/internal/notes"
)

// GuideFacts are the cadences and allowances How it works prints, set
// where they are configured (cmd/mandate), so the page never carries a
// typed number that can drift from what runs.
type GuideFacts struct {
	// DailyCheckHour is the UTC hour from which the daily check of every
	// note's conditions runs.
	DailyCheckHour int `json:"daily_check_hour"`
	// BatchHour is the UTC hour each daily batch starts; BatchDays its
	// days (2026-12-05, ...). Never sent: a person is not shown which coins
	// Mandate writes its own notes on, or when.
	BatchHour int      `json:"-"`
	BatchDays []string `json:"-"`
	// NotesCGPerDay is the notes' own CoinGecko calls a day, never sent:
	// a person is not shown how the limits work.
	NotesCGPerDay int `json:"-"`
	// HoldingsRules are the thresholds that decide which of a wallet's
	// coins get research (internal/holdingrules).
	HoldingsRules holdingrules.Rules `json:"holdings_rules"`
}

// GuideOut is GET /api/guide.
type GuideOut struct {
	GuideFacts
	CheckMinutes       int      `json:"check_minutes"`         // a team's rules are checked this often
	BrokenAfter        int      `json:"broken_after"`          // checks in a row outside a limit before a rule is broken
	HorizonDays        int      `json:"horizon_days"`          // a call is checked this many days after it is written
	CheckupsPerDay     int      `json:"-"`                     // one visitor's check-ups a day, never sent
	MaxDailyAIUSD      float64  `json:"max_daily_ai_usd"`      // the most a team may let its agent spend on AI a day
	MaxProposalsPerDay int      `json:"max_proposals_per_day"` // the most fixes a team may let the agent propose a day
	MarketDays         []string `json:"market_days"`           // the check-up's two bad market days, in words
}

// getGuide is GET /api/guide, public: the live facts behind How it works.
func (s *Server) getGuide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		problem(w, http.StatusMethodNotAllowed, "method", "How it works can only be read.")
		return
	}
	out := GuideOut{GuideFacts: s.Guide, CheckMinutes: s.CheckMinutes, BrokenAfter: draft.DefaultChecks, HorizonDays: notes.HorizonDays,
		CheckupsPerDay: s.CheckupFair.PerDay, MaxDailyAIUSD: MaxDailyAIUSD, MaxProposalsPerDay: MaxProposalsPerDay,
		MarketDays: marketDays()}
	if out.CheckupsPerDay <= 0 {
		out.CheckupsPerDay = DefaultCheckupsPerDay
	}
	if out.HoldingsRules == (holdingrules.Rules{}) {
		out.HoldingsRules = holdingrules.Current() // those in force, as an admin wallet last saved them
	}
	if out.BatchDays == nil {
		out.BatchDays = []string{}
	}
	writeJSON(w, http.StatusOK, out)
}

// marketDays are the check-up's market days' dates in words.
func marketDays() []string {
	out := []string{}
	for _, d := range checkup.MarketDays() {
		out = append(out, d.Date)
	}
	return out
}
