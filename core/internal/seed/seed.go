// Package seed creates the demo team in replay mode: the synthetic
// multisig from the fixture set, its agent's public address and a starter
// policy. Every figure it reads is synthetic and labelled so.
package seed

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/mide-clp/mandate/internal/store"
)

// Scenario is the part of scenario.json and chain.json the seed reads.
type Scenario struct {
	Team           string   `json:"team"`
	Asof           string   `json:"asof"`
	Label          string   `json:"label"`
	MonthlyBurnUSD float64  `json:"monthly_burn_usd"`
	StableMints    []string `json:"stable_mints"`
	Multisig       string   `json:"-"`
	Agent          string   `json:"-"`
}

// Load reads the scenario from a fixtures directory.
func Load(dir string) (Scenario, error) {
	var sc Scenario
	b, err := os.ReadFile(filepath.Join(dir, "scenario.json"))
	if err != nil {
		return sc, err
	}
	if err := json.Unmarshal(b, &sc); err != nil {
		return sc, err
	}
	var chain struct {
		Multisig string `json:"multisig"`
		Members  []struct {
			Address     string `json:"address"`
			Permissions uint8  `json:"permissions"`
		} `json:"members"`
	}
	b, err = os.ReadFile(filepath.Join(dir, "chain.json"))
	if err != nil {
		return sc, err
	}
	if err := json.Unmarshal(b, &chain); err != nil {
		return sc, err
	}
	sc.Multisig = chain.Multisig
	for _, m := range chain.Members {
		if m.Permissions == 1 { // the propose-only member is the agent
			sc.Agent = m.Address
		}
	}
	return sc, nil
}

// StarterPolicy is the policy a new team starts from (and the demo team
// uses): the five clauses of the demo script.
func StarterPolicy() []store.NewLine {
	return []store.NewLine{
		{LineID: "runway", Metric: "runway_months", Op: "gte", Threshold: 9, Unit: "months", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "Stablecoins cover at least 9 months of spending."},
		{LineID: "largest", Metric: "largest_position_share", Op: "lte", Threshold: 0.40, Unit: "share", Severity: "act", ConsecutiveChecks: 3,
			Sentence: "No single token is more than 40% of the treasury."},
		{LineID: "exit", Metric: "days_to_exit", Op: "lte", Threshold: 7, Unit: "days", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "Every token can be sold within 7 days without being more than a tenth of a day's trading."},
		{LineID: "authority", Metric: "authority_live", Op: "eq", Threshold: 0, Unit: "count", Severity: "watch", ConsecutiveChecks: 1,
			Sentence: "No token you hold can be created from nothing or frozen by someone else. Stablecoins are left out."},
		{LineID: "stables", Metric: "stable_share", Op: "gte", Threshold: 0.30, Unit: "share", Severity: "warn", ConsecutiveChecks: 3,
			Sentence: "Stablecoins are at least 30% of the treasury."},
	}
}

// Demo ensures the demo team exists with a treasury and an active policy,
// and returns it. It is idempotent.
func Demo(ctx context.Context, s *store.Store, sc Scenario) (store.Team, error) {
	if sc.Multisig == "" {
		return store.Team{}, errors.New("the fixture set names no multisig")
	}
	team, err := s.TeamByMultisig(ctx, sc.Multisig)
	if errors.Is(err, store.ErrNotFound) {
		team, err = s.CreateTeam(ctx, sc.Team, sc.Multisig, 0, "seed", true)
	}
	if err != nil {
		return team, err
	}
	tr, err := s.EnsureTreasury(ctx, team)
	if err != nil {
		return team, err
	}
	if _, err := s.ActivePolicy(ctx, team.ID); errors.Is(err, store.ErrNotFound) {
		_, err = s.SavePolicy(ctx, team.ID, tr.ID, sc.MonthlyBurnUSD, sc.StableMints, StarterPolicy(), "seed")
		return team, err
	} else if err != nil {
		return team, err
	}
	return team, nil
}
