// Package collect is the daily collection: once a UTC day,
// for the tokens Mandate's notes cover and any listed mints, it
// stores what CoinGecko only ever answers "now" and cannot be fetched
// later: money in the token's pools and its largest pools, holders, the
// top-10 share, the creator's share, and the mint and freeze authorities.
//
// Every reading names the stored CoinGecko answer (internal/cg) and the
// JSON path it came from. Calls are metered: a run stops at Budget, and the
// cg client's Allow (wired by the caller) holds the day's cap across
// restarts. Only this package writes the collect_* tables (migration 0019).
package collect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

// Network is the only network collected today.
const Network = "solana"

// WrappedSOL stands for native SOL in the onchain endpoints.
const WrappedSOL = "So11111111111111111111111111111111111111112"

// Sources a token can be listed by.
const (
	FromNote   = "note"
	FromListed = "listed"
)

// Defaults.
const (
	DefaultBudget    = 120 // CoinGecko calls a run may make
	TopPools         = 3   // pools per token whose own money is stored
	DefaultStartHour = 10  // UTC; the watch set's batch starts at 09:00
)

// Collector runs the day's collection.
type Collector struct {
	Pool *pgxpool.Pool
	// CG makes the stored calls (its sink stores every answer).
	CG *cg.Client
	// Listed are extra mints to collect (MANDATE_COLLECT_MINTS).
	Listed []string
	// NoteTokens returns the mints Mandate's notes cover: the watch set and
	// every token with a note (internal/watchset.CollectMints).
	NoteTokens func(ctx context.Context) ([]string, error)
	// StartHour is the UTC hour from which the day's run may start (10,
	// after the watch set's batch at 09:00, so the list frozen on its day
	// is collected that day).
	StartHour int
	Budget    int
	Now       func() time.Time
	// Logf, when set, gets one line per run.
	Logf func(format string, args ...any)
}

// Summary is what one run did.
type Summary struct {
	Day      string `json:"day"`
	Skipped  string `json:"skipped,omitempty"`
	Tokens   int    `json:"tokens"`
	Readings int    `json:"readings"`
	Calls    int    `json:"calls"`
	Note     string `json:"note,omitempty"`
}

type token struct {
	address, symbol, name string
	sources               []string
	value                 float64
}

// ErrBudget stops a run that has used its calls.
var ErrBudget = errors.New("the collection's CoinGecko calls for today are used")

type run struct {
	c       *Collector
	day     time.Time
	calls   int
	budget  int
	reads   int
	notes   []string
	private bool
}

func (r *run) spend() error {
	if r.calls >= r.budget {
		return ErrBudget
	}
	r.calls++
	return nil
}

func (r *run) note(format string, args ...any) {
	r.notes = append(r.notes, fmt.Sprintf(format, args...))
}

func (c *Collector) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// claim takes today's run, or returns false when it is done or running.
func (c *Collector) claim(ctx context.Context, day time.Time) (bool, error) {
	var got time.Time
	err := c.Pool.QueryRow(ctx, `insert into mandate.collect_run (day) values ($1)
		on conflict (day) do update set started_at = now(), finished_at = null, note = ''
		where mandate.collect_run.finished_at is null and mandate.collect_run.started_at < now() - interval '2 hours'
		returning day`, day).Scan(&got)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Done reports whether today's run has finished.
func (c *Collector) Done(ctx context.Context) (bool, error) {
	var n int
	err := c.Pool.QueryRow(ctx, `select count(*) from mandate.collect_run where day = $1 and finished_at is not null`,
		c.now().Truncate(24*time.Hour)).Scan(&n)
	return n > 0, err
}

// RunDay collects today once. A second call the same day does nothing.
func (c *Collector) RunDay(ctx context.Context) (Summary, error) {
	day := c.now().Truncate(24 * time.Hour)
	s := Summary{Day: day.Format("2006-01-02")}
	ok, err := c.claim(ctx, day)
	if err != nil {
		return s, err
	}
	if !ok {
		s.Skipped = "today's collection has run or is running"
		return s, nil
	}
	r := &run{c: c, day: day, budget: c.Budget}
	if r.budget <= 0 {
		r.budget = DefaultBudget
	}
	toks, err := r.tokens(ctx)
	if err == nil && len(toks) == 0 {
		// Nothing to collect yet (a first start, before the watch set is
		// frozen): the day stays open, so the next pass collects once
		// there is a list, with no restart.
		if _, err := c.Pool.Exec(ctx, `delete from mandate.collect_run where day = $1 and finished_at is null`, day); err != nil {
			return s, err
		}
		s.Skipped = "nothing to collect yet"
		return s, nil
	}
	if err == nil {
		err = r.collect(ctx, toks)
	}
	s.Tokens, s.Readings, s.Calls = len(toks), r.reads, r.calls
	if errors.Is(err, ErrBudget) {
		r.note("stopped: %s", err.Error())
		err = nil
	} else if err != nil {
		r.note("stopped: %s", err.Error())
	}
	s.Note = strings.Join(r.notes, "; ")
	if _, ferr := c.Pool.Exec(ctx, `update mandate.collect_run set finished_at = now(), tokens = $2, readings = $3, calls = $4, note = $5 where day = $1`,
		day, s.Tokens, s.Readings, s.Calls, s.Note); ferr != nil && err == nil {
		err = ferr
	}
	if c.Logf != nil {
		c.Logf("collection %s: %d tokens, %d readings, %d CoinGecko calls%s", s.Day, s.Tokens, s.Readings, s.Calls, map[bool]string{true: " (" + s.Note + ")", false: ""}[s.Note != ""])
	}
	return s, err
}

// tokens builds today's list and records it in collect_token.
func (r *run) tokens(ctx context.Context) ([]token, error) {
	c := r.c
	byAddr := map[string]*token{}
	var order []string
	add := func(t token, src string) {
		if t.address == "" {
			return
		}
		if e, ok := byAddr[t.address]; ok {
			for _, s := range e.sources {
				if s == src {
					return
				}
			}
			e.sources = append(e.sources, src)
			return
		}
		t.sources = []string{src}
		byAddr[t.address] = &t
		order = append(order, t.address)
	}

	// The notes' tokens come first (the watch set in rank order, then
	// every other token with a note), so a run that reaches its cap
	// leaves out listed mints, never a note's.
	if c.NoteTokens != nil {
		mints, err := c.NoteTokens(ctx)
		if err != nil {
			r.note("notes' tokens could not be read")
		}
		for _, m := range mints {
			add(token{address: m}, FromNote)
		}
	}
	for _, m := range c.Listed {
		add(token{address: strings.TrimSpace(m)}, FromListed)
	}
	out := make([]token, 0, len(order))
	for _, a := range order {
		t := byAddr[a]
		if _, err := c.Pool.Exec(ctx, `insert into mandate.collect_token (network, address, symbol, name, sources, first_day, last_day)
			values ($1, $2, $3, $4, $5, $6, $6)
			on conflict (network, address) do update set
				symbol = coalesce(nullif(excluded.symbol, ''), mandate.collect_token.symbol),
				name = coalesce(nullif(excluded.name, ''), mandate.collect_token.name),
				sources = excluded.sources, last_day = excluded.last_day`,
			Network, t.address, t.symbol, t.name, t.sources, r.day); err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func (r *run) store(ctx context.Context, address, pool string, rd tokenmeasures.Reading) error {
	if !rd.OK() || len(rd.Sources) == 0 {
		return nil
	}
	var text *string
	if rd.Text != "" {
		text = &rd.Text
	}
	_, err := r.c.Pool.Exec(ctx, `insert into mandate.collect_reading (day, network, address, measure, pool, value, text, unit, response_hash, json_path, fetched_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		on conflict (day, network, address, measure, pool) do update set value = excluded.value, text = excluded.text, unit = excluded.unit,
			response_hash = excluded.response_hash, json_path = excluded.json_path, fetched_at = excluded.fetched_at`,
		r.day, Network, address, rd.Measure, pool, rd.Value, text, rd.Unit, rd.Sources[0].Hash, rd.Sources[0].Path, rd.AsOf)
	if err == nil {
		r.reads++
	}
	return err
}

// collect reads pool money in batches, then each token's info.
func (r *run) collect(ctx context.Context, toks []token) error {
	rd := &tokenmeasures.Reader{CG: r.c.CG, Now: r.c.now}
	pools := map[string]string{} // pool -> token
	var poolOrder []string
	for i := 0; i < len(toks); i += tokenmeasures.MaxMulti {
		end := min(i+tokenmeasures.MaxMulti, len(toks))
		var addrs []string
		for _, t := range toks[i:end] {
			addrs = append(addrs, t.address)
		}
		if err := r.spend(); err != nil {
			return err
		}
		got, err := rd.TokensMulti(ctx, Network, addrs)
		if err != nil {
			r.note("pool money for %d tokens could not be read", len(addrs))
			continue
		}
		for _, a := range addrs {
			t, ok := got[a]
			if !ok {
				continue
			}
			for _, x := range []tokenmeasures.Reading{t.PoolMoney, t.FDVToMarketCap} {
				if err := r.store(ctx, a, "", x); err != nil {
					return err
				}
			}
			for j, p := range t.TopPools {
				if j >= TopPools {
					break
				}
				if _, seen := pools[p]; !seen {
					pools[p] = a
					poolOrder = append(poolOrder, p)
				}
			}
		}
	}
	for i := 0; i < len(poolOrder); i += tokenmeasures.MaxMulti {
		end := min(i+tokenmeasures.MaxMulti, len(poolOrder))
		if err := r.spend(); err != nil {
			return err
		}
		ps, err := rd.PoolsMulti(ctx, Network, poolOrder[i:end])
		if err != nil {
			r.note("money in %d pools could not be read", end-i)
			continue
		}
		for _, p := range ps {
			if tok, ok := pools[p.Pool]; ok {
				if err := r.store(ctx, tok, p.Pool, p.Money); err != nil {
					return err
				}
			}
		}
	}
	missed := 0
	for _, t := range toks {
		if err := r.spend(); err != nil {
			return err
		}
		info, _, err := rd.Info(ctx, Network, t.address)
		if err != nil {
			missed++
			continue
		}
		for _, x := range info {
			if err := r.store(ctx, t.address, "", x); err != nil {
				return err
			}
		}
	}
	if missed > 0 {
		r.note("holders could not be read for %d tokens", missed)
	}
	return nil
}

// Due says whether the day's run may start: from StartHour UTC.
func (c *Collector) Due() bool { return c.now().Hour() >= c.StartHour }

// Loop runs RunDay once each UTC day, from StartHour, while ready reports true (a CoinGecko
// key is present), checking every interval.
func (c *Collector) Loop(ctx context.Context, every time.Duration, ready func() bool) {
	for {
		if (ready == nil || ready()) && c.Due() {
			if done, err := c.Done(ctx); err == nil && !done {
				if _, err := c.RunDay(ctx); err != nil && c.Logf != nil {
					c.Logf("collection: %v", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
