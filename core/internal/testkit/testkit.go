// Package testkit is what Go tests share: the synthetic data set
// (written by synth into a temporary folder), a CoinGecko client and a chain reader that
// answer from it, and a team made from it. Only tests import it; the app
// never reads any of it.
package testkit

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/mide-clp/longtail-platform/go/clients/clienttest"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/store"
	"github.com/mide-clp/mandate/internal/testkit/synth"
)

// Dir is a temporary folder holding the synthetic data set, written once
// per test binary by synth (the tests' own files; nothing is committed).
func Dir() string {
	dirOnce.Do(func() {
		d, err := os.MkdirTemp("", "mandate-testkit-")
		if err == nil {
			err = synth.Default().WriteFixtures(d)
		}
		if err != nil {
			panic("testkit: " + err.Error())
		}
		dirPath = d
	})
	return dirPath
}

var (
	dirOnce sync.Once
	dirPath string
)

// CG returns a CoinGecko client that answers from the files in dir (named
// by synth.FixtureName), storing each answer in sink.
func CG(dir string, sink cg.Sink) *cg.Client {
	return cg.NewForTest(clienttest.CoinGecko(dir), sink)
}

// Scenario is the part of scenario.json and chain.json a test team reads.
type Scenario struct {
	Team           string   `json:"team"`
	Asof           string   `json:"asof"`
	MonthlyBurnUSD float64  `json:"monthly_burn_usd"`
	StableMints    []string `json:"stable_mints"`
	Multisig       string   `json:"-"`
	Agent          string   `json:"-"`
}

// Load reads the scenario from a data set directory.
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
	if b, err = os.ReadFile(filepath.Join(dir, "chain.json")); err != nil {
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

// Team ensures the scenario's team exists with a treasury and the starter
// policy, and returns it. It is idempotent.
func Team(ctx context.Context, s *store.Store, sc Scenario) (store.Team, error) {
	if sc.Multisig == "" {
		return store.Team{}, errors.New("the data set names no multisig")
	}
	team, err := s.TeamByMultisig(ctx, sc.Multisig)
	if errors.Is(err, store.ErrNotFound) {
		team, err = s.CreateTeam(ctx, sc.Team, sc.Multisig, 0, "test")
	}
	if err != nil {
		return team, err
	}
	tr, err := s.EnsureTreasury(ctx, team)
	if err != nil {
		return team, err
	}
	if _, err := s.ActivePolicy(ctx, team.ID); errors.Is(err, store.ErrNotFound) {
		_, err = s.SavePolicy(ctx, team.ID, tr.ID, sc.MonthlyBurnUSD, sc.StableMints, store.StarterPolicy(), "test")
		return team, err
	} else if err != nil {
		return team, err
	}
	return team, nil
}
