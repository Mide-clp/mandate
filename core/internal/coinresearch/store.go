// Package coinresearch is the research on a coin that everyone who opens
// the coin shares: one read, GET /api/coin/{q}/research, built from what
// Mandate has stored. Opening a coin starts nothing and asks no provider.
//
// Three things feed it. The pack (gather.go) is read from CoinGecko, Solana
// and DefiLlama once a day with no AI and kept in mandate.coin_research.
// The note, its conditions, the social numbers and the news come from the
// coin desk (internal/desk), which reads its own stores. The written
// research (the deep dive, the three ways, the valuation) comes from the
// research engine. Each section fills on its own: when the engine has
// written nothing yet the facts are still there, and the written sections
// say when they will come.
package coinresearch

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// How old a pack or a chart may get before it is read again.
const (
	PackAge      = 24 * time.Hour
	ChartAge     = 24 * time.Hour
	ChartAgeOpen = 3 * time.Hour // while the coin is being opened
	OpenFor      = 24 * time.Hour
	retryAfter   = 30 * time.Minute
	maxTries     = 6
)

// Store keeps the packs and charts.
type Store struct {
	Pool *pgxpool.Pool

	mu     sync.Mutex
	opened map[string]time.Time // last opened_at write, to write at most every 10 minutes
	kick   chan struct{}
}

// Kick asks the loop for a pass now: a coin was opened for the first time.
func (s *Store) Kick() {
	s.mu.Lock()
	if s.kick == nil {
		s.kick = make(chan struct{}, 1)
	}
	k := s.kick
	s.mu.Unlock()
	select {
	case k <- struct{}{}:
	default:
	}
}

// Row is one coin's stored reads.
type Row struct {
	Mint    string
	FirstAt time.Time
	Pack    *Pack
	Chart   *Chart
	TriedAt *time.Time
	Tries   int
	Failed  bool // the last try read nothing
}

// Get reads a coin's row; ok false when Mandate has never been asked for
// the coin.
func (s *Store) Get(ctx context.Context, mint string) (Row, bool, error) {
	r := Row{Mint: mint}
	var pack, chart []byte
	var errText string
	err := s.Pool.QueryRow(ctx, `select first_at, pack, chart, tried_at, tries, error from mandate.coin_research where mint = $1`, mint).
		Scan(&r.FirstAt, &pack, &chart, &r.TriedAt, &r.Tries, &errText)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	if len(pack) > 0 {
		var p Pack
		if json.Unmarshal(pack, &p) == nil {
			r.Pack = &p
		}
	}
	if len(chart) > 0 {
		var c Chart
		if json.Unmarshal(chart, &c) == nil {
			r.Chart = &c
		}
	}
	r.Failed = errText != ""
	return r, true, nil
}

// Enrol makes sure Mandate reads the coin on its next pass. It asks no
// provider.
func (s *Store) Enrol(ctx context.Context, mint string) error {
	_, err := s.Pool.Exec(ctx, `insert into mandate.coin_research (mint) values ($1) on conflict do nothing`, mint)
	return err
}

// Opened notes that the coin's page was opened, at most once in ten
// minutes a coin, so its chart is kept fresher.
func (s *Store) Opened(ctx context.Context, mint string, now time.Time) {
	s.mu.Lock()
	if s.opened == nil {
		s.opened = map[string]time.Time{}
	}
	last := s.opened[mint]
	if now.Sub(last) < 10*time.Minute {
		s.mu.Unlock()
		return
	}
	s.opened[mint] = now
	s.mu.Unlock()
	_, _ = s.Pool.Exec(ctx, `update mandate.coin_research set opened_at = $2 where mint = $1`, mint, now)
}

// coveredSQL is every coin a user brought: held in a wallet or a
// treasury, on someone's list, or entered for research; and SOL, which
// every other coin is measured against. Mandate reads no other coin.
const coveredSQL = `select mint from mandate.analyst_holding where judged and read_at > now() - interval '7 days'
		union select mint from mandate.user_list
		union select mint from mandate.research_subject
		union select '` + SOLMint + `'`

const enrolSQL = `insert into mandate.coin_research (mint)
	select distinct m.mint from (` + coveredSQL + `) m where m.mint <> '' on conflict do nothing`

// Due lists what to read next: coins never read first, then those being
// opened, then the oldest.
type Due struct {
	Mint   string
	CoinID string
	Pack   bool
	Chart  bool
}

func (s *Store) Due(ctx context.Context, now time.Time, limit int) ([]Due, error) {
	_, _ = s.Pool.Exec(ctx, enrolSQL) // a missing table on an old database must not stop the pass
	rows, err := s.Pool.Query(ctx, `select mint, coin_id,
			coalesce(pack_at is null or pack_at < $1, true) as pack_due,
			coalesce(chart_at is null or chart_at < $2 or (opened_at > $4 and chart_at < $3), false) as chart_due
		from mandate.coin_research
		where (tried_at is null or tried_at < $5 or (pack_at is not null and error = ''))
		  and (tries < $6 or tried_at < $1)
		  and (pack_at is null or opened_at > now() - interval '7 days' or mint in (`+coveredSQL+`))
		  and (pack_at is null or pack_at < $1 or chart_at is null or chart_at < $2 or coalesce(opened_at > $4 and chart_at < $3, false))
		order by (pack_at is null) desc, (opened_at is not null and opened_at > $4) desc, coalesce(pack_at, first_at)
		limit $7`,
		now.Add(-PackAge), now.Add(-ChartAge), now.Add(-ChartAgeOpen), now.Add(-OpenFor), now.Add(-retryAfter), maxTries, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Due, error) {
		var d Due
		return d, r.Scan(&d.Mint, &d.CoinID, &d.Pack, &d.Chart)
	})
}

// SavePack stores a pack that was read.
func (s *Store) SavePack(ctx context.Context, p *Pack) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.coin_research set pack = $2, pack_at = $3, symbol = $4, name = $5, coin_id = $6,
		tried_at = $3, tries = 0, error = '' where mint = $1`, p.Mint, b, p.At, p.Symbol, p.Name, p.CoinID)
	return err
}

// SaveChart stores a chart that was read.
func (s *Store) SaveChart(ctx context.Context, mint string, c *Chart) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `update mandate.coin_research set chart = $2, chart_at = $3 where mint = $1`, mint, b, c.At)
	return err
}

// Failed notes a try that read nothing; the reason stays in the database
// for the operator and is never served.
func (s *Store) Failed(ctx context.Context, mint string, now time.Time, reason string, chartOnly bool) {
	if chartOnly {
		// tried again when the chart is next due; an hour's wait at least
		_, _ = s.Pool.Exec(ctx, `update mandate.coin_research set chart_at = $2 where mint = $1 and chart is null`, mint, now.Add(-ChartAge+time.Hour))
		return
	}
	_, _ = s.Pool.Exec(ctx, `update mandate.coin_research set tried_at = $2, tries = tries + 1, error = $3 where mint = $1`, mint, now, reason)
}

// Loop reads what is due, every tick, until ctx ends. ready says whether a
// pass may run now (a CoinGecko key is present).
func (s *Store) Loop(ctx context.Context, g *Gatherer, every time.Duration, ready func() bool, logf func(string, ...any)) {
	t := time.NewTicker(every)
	defer t.Stop()
	s.mu.Lock()
	if s.kick == nil {
		s.kick = make(chan struct{}, 1)
	}
	kick := s.kick
	s.mu.Unlock()
	for {
		if ready == nil || ready() {
			if n, err := s.Pass(ctx, g, 12); err != nil && logf != nil {
				logf("coin research: %v", err)
			} else if n > 0 && logf != nil {
				logf("coin research: read %d coin(s)", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-kick:
		}
	}
}

// ErrStop is returned by a CoinGecko call the day's ceiling refuses: the
// pass ends and what is left waits.
var ErrStop = errors.New("the day's calls are used")

// Pass reads up to limit due coins and returns how many it read.
func (s *Store) Pass(ctx context.Context, g *Gatherer, limit int) (int, error) {
	now := time.Now().UTC()
	due, err := s.Due(ctx, now, limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range due {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		coinID := d.CoinID
		if d.Pack {
			p, err := g.Pack(ctx, d.Mint)
			if errors.Is(err, ErrStop) {
				return n, nil
			}
			if err != nil {
				s.Failed(ctx, d.Mint, time.Now().UTC(), err.Error(), false)
				continue
			}
			if err := s.SavePack(ctx, p); err != nil {
				return n, err
			}
			coinID = p.CoinID
		}
		if d.Chart || d.Pack {
			c, err := g.Chart(ctx, d.Mint, coinID)
			if errors.Is(err, ErrStop) {
				return n, nil
			}
			if err != nil {
				s.Failed(ctx, d.Mint, time.Now().UTC(), err.Error(), true)
			} else if err := s.SaveChart(ctx, d.Mint, c); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, nil
}
