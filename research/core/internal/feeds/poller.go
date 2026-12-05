package feeds

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/core/internal/labels"
	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// Run polls one source until ctx ends, upserting candidates and sightings
// and keeping feed_status current. Whether it polls, how often, and which
// chains it keeps are read from Settings before every poll (feeds_enabled,
// feed_<name>_enabled, feed_<name>_minutes, discovery_chains), so a change
// applies at the next tick; the source's own interval is the fallback.
func Run(ctx context.Context, pool *pgxpool.Pool, src Source) {
	tick := func() { PollOnce(ctx, pool, src) }
	tick()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval(ctx, pool, src)):
			tick()
		}
	}
}

// dailyCap is the feed's most new finds a day (feed_<name>_daily_cap) and
// how many it found today (UTC); -1 when the feed has no cap.
func dailyCap(ctx context.Context, pool *pgxpool.Pool, name string) (limit, found int) {
	if _, ok := knobs.Find("feed_" + name + "_daily_cap"); !ok {
		return -1, 0
	}
	limit = knobs.Int(ctx, pool, "feed_"+name+"_daily_cap")
	_ = pool.QueryRow(ctx, `select coalesce((select found from feed_daily where day = (now() at time zone 'utc')::date and feed = $1), 0)`, name).Scan(&found)
	return limit, found
}

// known: the event is a candidate already (a sighting, never a new find).
func known(ctx context.Context, pool *pgxpool.Pool, e Event) bool {
	var ok bool
	_ = pool.QueryRow(ctx, `select exists (select 1 from candidates where coalesce(chain, '') = lower($1) and lower(identifier) = lower($2))`,
		e.Chain, e.Identifier).Scan(&ok)
	return ok
}

func feedOn(ctx context.Context, pool *pgxpool.Pool, name string) bool {
	if _, ok := knobs.Find("feed_" + name + "_enabled"); !ok {
		return true
	}
	return knobs.Bool(ctx, pool, "feed_"+name+"_enabled")
}

func interval(ctx context.Context, pool *pgxpool.Pool, src Source) time.Duration {
	if _, ok := knobs.Find("feed_" + src.Name() + "_minutes"); ok {
		if m := knobs.Minutes(ctx, pool, "feed_"+src.Name()+"_minutes"); m > 0 {
			return m
		}
	}
	return src.Interval()
}

// chainKept: an empty list keeps every chain; an event with no chain (a
// coin or a protocol) is always kept.
func chainKept(chain string, chains []string) bool {
	if len(chains) == 0 || chain == "" {
		return true
	}
	for _, c := range chains {
		if strings.EqualFold(c, chain) {
			return true
		}
	}
	return false
}

// eventLabels is the rule-based label set for an event; a coin's CoinGecko
// category tags are read from coin_categories.
func eventLabels(ctx context.Context, pool *pgxpool.Pool, e Event) []string {
	tags := e.Categories
	if strings.EqualFold(e.Kind, "coin") && e.Identifier != "" {
		var stored []string
		if err := pool.QueryRow(ctx, `select coalesce(array_agg(category_id), '{}') from coin_categories where coin_id = $1`, e.Identifier).Scan(&stored); err == nil {
			tags = append(append([]string{}, tags...), stored...)
		}
	}
	return labels.Derive(labels.Input{Kind: e.Kind, Feeds: []string{e.Feed}, Chain: e.Chain, Identifier: e.Identifier, Name: e.Name, Symbol: e.Symbol,
		Description: e.Description, Category: e.Category, CGTags: tags, Links: e.Links})
}

func upsert(ctx context.Context, pool *pgxpool.Pool, e Event) (bool, error) {
	sig, _ := json.Marshal(e.Signals)
	links, _ := json.Marshal(e.Links)
	var chain any = nil
	if e.Chain != "" {
		chain = strings.ToLower(e.Chain)
	}
	reason := e.Reason
	if reason == "" {
		reason = ReasonFor(e.Feed, e.Signals, e.SeenAt)
	}
	var id string
	var inserted bool
	// Labels: a sighting adds its rule labels until the Scout has read the
	// find; after that the Scout's labels stand. The reason is the latest
	// feed's: why the find is in front of you now.
	err := pool.QueryRow(ctx, `
		insert into candidates (chain, identifier, name, feed, raw, kind, symbol, url, feeds, seen_count, last_seen, signals, links, first_seen, labels, reason)
		values ($1, $2, nullif($3, ''), $4, $5, $6, nullif($7, ''), nullif($8, ''), array[$4], 1, $9, $10, $11, $9, $12, $13)
		on conflict (coalesce(chain, ''), lower(identifier)) do update set
			feeds = (select array_agg(distinct f) from unnest(candidates.feeds || excluded.feeds) as f),
			seen_count = candidates.seen_count + 1,
			last_seen = greatest(candidates.last_seen, excluded.last_seen),
			signals = candidates.signals || excluded.signals,
			links = candidates.links || excluded.links,
			name = coalesce(candidates.name, excluded.name),
			symbol = coalesce(candidates.symbol, excluded.symbol),
			url = coalesce(candidates.url, excluded.url),
			kind = coalesce(candidates.kind, excluded.kind),
			labels = case when candidates.scout is null
				then (select array(select distinct x from unnest(candidates.labels || excluded.labels) as x)) else candidates.labels end,
			reason = coalesce(nullif(excluded.reason, ''), candidates.reason)
		returning id::text, (xmax = 0)`,
		chain, e.Identifier, e.Name, e.Feed, e.Raw, e.Kind, e.Symbol, e.URL, e.SeenAt, sig, links, eventLabels(ctx, pool, e), reason).Scan(&id, &inserted)
	if err != nil {
		return false, err
	}
	if inserted {
		CountFound(ctx, pool, e.Feed)
	}
	_, err = pool.Exec(ctx, `insert into candidate_sightings (candidate_id, feed, seen_at, source_url, raw)
		values ($1, $2, $3, $4, $5)`, id, e.Feed, e.SeenAt, e.SourceURL, e.Raw)
	return inserted, err
}

// halted is the kill switch or Pause everything (package controls, which
// this package cannot import): no feed checks while either is on. Find new's
// own pause is feeds_enabled itself.
func halted(ctx context.Context, pool *pgxpool.Pool) bool {
	var on bool
	if err := pool.QueryRow(ctx, `select coalesce((select value::text = 'true' from settings where key = 'kill_switch'), false)
		or coalesce((select (value->>'paused')::boolean from settings where key = 'pause_all'), false)`).Scan(&on); err != nil {
		return false
	}
	return on
}

// PollOnce is one tick: the switches, the poll, the chain filter, the daily
// cap, the upserts and feed_status. It returns how many events were kept.
func PollOnce(ctx context.Context, pool *pgxpool.Pool, src Source) int {
	if !knobs.Bool(ctx, pool, "feeds_enabled") || !feedOn(ctx, pool, src.Name()) || halted(ctx, pool) {
		return 0
	}
	start := time.Now()
	events, err := src.Poll(ctx)
	chains := knobs.Strings(ctx, pool, "discovery_chains")
	limit, found := dailyCap(ctx, pool, src.Name())
	n, capped := 0, 0
	for _, e := range events {
		if !chainKept(e.Chain, chains) {
			continue
		}
		if limit >= 0 && found >= limit && !known(ctx, pool, e) {
			capped++
			continue
		}
		inserted, err2 := upsert(ctx, pool, e)
		if err2 != nil {
			log.Printf("feed %s: upsert %s: %v", src.Name(), e.Identifier, err2)
			continue
		}
		if inserted {
			found++
		}
		n++
	}
	if capped > 0 {
		log.Printf("feed %s: %d new finds skipped, the daily cap of %d is reached", src.Name(), capped, limit)
	}
	errText := ""
	if err != nil {
		errText = err.Error()
		log.Printf("feed %s: %v", src.Name(), err)
	}
	_, _ = pool.Exec(ctx, `insert into feed_status (feed, last_run, last_ok, last_error, events_total, calls_total)
		values ($1, now(), case when $2 = '' then now() end, nullif($2, ''), $3, 1)
		on conflict (feed) do update set last_run = now(),
			last_ok = case when $2 = '' then now() else feed_status.last_ok end,
			last_error = nullif($2, ''), events_total = feed_status.events_total + $3,
			calls_total = feed_status.calls_total + 1`, src.Name(), errText, n)
	log.Printf("feed %s: %d events in %s", src.Name(), n, time.Since(start).Round(time.Millisecond))
	return n
}
