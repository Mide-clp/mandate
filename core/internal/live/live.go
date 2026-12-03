// Package live is F18 Live triggers: a light poll of CoinGecko's simple
// price for each holding the vault held at its last check. A holding that
// moved more than the team's live_move_pct since that check starts a check
// at once with the trigger "live", at most once an hour per team. In replay
// mode the poll does nothing: recorded prices do not move, and a replayed
// answer is not news.
package live

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/reading"
	"github.com/mide-clp/mandate/internal/store"
)

// Trigger is the check trigger a live move starts.
const Trigger = "live"

// Setting is the team setting holding the move, in percent, that starts a
// check; 0 turns live triggers off.
const Setting = "live_move_pct"

// DefaultMovePct is the default move (store's settings default).
const DefaultMovePct = 8.0

// Cooldown is the least time between two live checks of one team.
const Cooldown = time.Hour

// Prices is what the poll needs from CoinGecko; *cg.Client satisfies it.
type Prices interface {
	Replaying() bool
	SimpleTokenPrice(ctx context.Context, mints []string, labels map[string]string) (map[string]cg.Draft, error)
}

// Poller polls prices for every active team.
type Poller struct {
	Store  *store.Store
	Prices Prices
	// Check runs one check (check.Runner.Run).
	Check func(ctx context.Context, team store.Team, trigger string) error
	Now   func() time.Time
}

func (p *Poller) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}

// Move is a holding that moved past the threshold.
type Move struct {
	Mint, Symbol string
	Before, Now  float64
	Pct          float64
}

// Sentence says the move in plain words.
func (m Move) Sentence(threshold float64) string {
	dir := "rose"
	if m.Pct < 0 {
		dir = "fell"
	}
	return fmt.Sprintf("%s %s %s since the last check, more than the %s move that starts a check early, so Mandate checks your rules again.",
		m.Symbol, dir, reading.Percent(math.Abs(m.Pct)), reading.Value(threshold, "percent"))
}

// Tick polls once for every active team. It returns the teams checked.
func (p *Poller) Tick(ctx context.Context) ([]int64, error) {
	if p.Prices == nil || p.Prices.Replaying() {
		return nil, nil
	}
	teams, err := p.Store.ActiveTeams(ctx)
	if err != nil {
		return nil, err
	}
	var fired []int64
	for _, t := range teams {
		ok, err := p.Team(ctx, t)
		if err != nil {
			log.Printf("live: team %d: %v", t.ID, err)
			continue
		}
		if ok {
			fired = append(fired, t.ID)
		}
	}
	return fired, nil
}

// Team polls one team and starts a check when a holding moved past the
// threshold and no live check ran in the last hour. It reports whether a
// check was started.
func (p *Poller) Team(ctx context.Context, team store.Team) (bool, error) {
	if p.Prices == nil || p.Prices.Replaying() {
		return false, nil
	}
	s := p.Store
	var pct float64
	if _, _, err := s.Setting(ctx, team.ID, Setting, &pct); err != nil {
		return false, err
	}
	if pct <= 0 {
		return false, nil
	}
	if halted, _ := s.Halted(ctx, team.ID, "watch"); halted {
		return false, nil
	}
	now := p.now()
	last, err := s.LastCheckWith(ctx, team.ID, Trigger)
	if err != nil {
		return false, err
	}
	if last != nil && now.Sub(*last) < Cooldown {
		return false, nil
	}
	snap, err := s.LatestSnapshot(ctx, team.ID)
	if err != nil {
		return false, nil // never checked: the hourly check comes first
	}
	base := map[string]float64{}
	labels := map[string]string{}
	var mints []string
	for _, h := range snap.Holdings {
		if h.Stable || h.PriceUSD == nil || *h.PriceUSD <= 0 {
			continue
		}
		base[h.Mint] = *h.PriceUSD
		labels[h.Mint] = h.Symbol
		mints = append(mints, h.Mint)
	}
	if len(mints) == 0 {
		return false, nil
	}
	sort.Strings(mints)
	got, err := p.Prices.SimpleTokenPrice(ctx, mints, labels)
	if err != nil {
		return false, err
	}
	m, ok := Biggest(base, got, labels, pct)
	if !ok {
		return false, nil
	}
	_, _ = s.Emit(ctx, team.ID, "live_move", "check:live", m.Sentence(pct))
	if err := p.Check(ctx, team, Trigger); err != nil {
		return true, err
	}
	return true, nil
}

// Biggest is the largest move at or over pct percent among the holdings
// with both a price at the last check and a price now.
func Biggest(base map[string]float64, now map[string]cg.Draft, labels map[string]string, pct float64) (Move, bool) {
	var best Move
	found := false
	for mint, b := range base {
		d, ok := now[mint]
		if !ok || d.Value == nil || *d.Value <= 0 || b <= 0 {
			continue
		}
		change := (*d.Value - b) / b * 100
		if math.Abs(change) < pct {
			continue
		}
		if !found || math.Abs(change) > math.Abs(best.Pct) || (math.Abs(change) == math.Abs(best.Pct) && mint < best.Mint) {
			best = Move{Mint: mint, Symbol: labels[mint], Before: b, Now: *d.Value, Pct: change}
			found = true
		}
	}
	return best, found
}

// Loop polls every interval until ctx ends.
func (p *Poller) Loop(ctx context.Context, every time.Duration, wrap func(func() error) error) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if p.Prices == nil || p.Prices.Replaying() {
			continue
		}
		_ = wrap(func() error {
			_, err := p.Tick(ctx)
			return err
		})
	}
}
