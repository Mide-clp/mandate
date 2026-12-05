package feeds

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/mandate/research/platform/go/knobs"
)

// MispricingFeed surfaces subjects Mandate already knows whose price
// today sits outside the fair value range their latest report's value
// axis drew (fair value = the price on the report's day times one plus the
// gap, the range from the band). It reads only the database: no service is
// called and no AI is asked. The aim is undervalued, not trending: a find
// here is a known coin the market moved away from its valuation, in either
// direction (above the range is an exit signal for a held coin).
//
// It has its own switch, feed_mispricing_enabled, off by default; while
// off a poll returns nothing.
type MispricingFeed struct{ pool *pgxpool.Pool }

// NewMispricing builds the feed on the database.
func NewMispricing(pool *pgxpool.Pool) *MispricingFeed { return &MispricingFeed{pool: pool} }

func (f *MispricingFeed) Name() string            { return "mispricing" }
func (f *MispricingFeed) Interval() time.Duration { return 6 * time.Hour }

// MispricingMaxEvents bounds one poll; the widest gaps come first.
const MispricingMaxEvents = 20

// mispricingQuery: the newest valued report per subject that drew a range
// and recorded its day's price, the newest price within two days, and the
// subjects whose price is outside the range.
const mispricingQuery = `with latest as (
		select distinct on (r.subject_id) r.subject_id, r.id::text as report_id, r.created_at, r.value_gap_pct, r.value_low_pct,
		       r.value_high_pct, r.value_anchor_usd, r.value_score::float8 as value_score, r.value_word, r.value_band
		from reports r where r.value_version is not null and r.value_anchor_usd > 0
		order by r.subject_id, r.created_at desc
	), priced as (
		select l.*, s.kind, coalesce(s.chain, '') as chain, coalesce(s.identifier, '') as identifier, coalesce(s.name, '') as name,
		       coalesce(s.symbol, '') as symbol,
		       coalesce((select h.price_usd from price_history h where h.subject_id = l.subject_id and h.ts > now() - interval '2 days' and h.price_usd > 0 order by h.ts desc limit 1),
		                (select m.price_usd from market_snapshots m where m.subject_id = l.subject_id and m.day >= current_date - 2 and m.price_usd > 0 order by m.day desc limit 1)) as price
		from latest l join subjects s on s.id = l.subject_id
		where s.status <> 'dropped' and coalesce(s.identifier, '') <> '' and l.value_low_pct is not null and l.value_high_pct is not null
	)
	select report_id, created_at, value_gap_pct, value_low_pct, value_high_pct, value_anchor_usd, value_score, value_word, value_band,
	       kind, chain, identifier, name, symbol, price
	from priced
	where price is not null
	  and (price < value_anchor_usd * (1 + value_low_pct / 100) or price > value_anchor_usd * (1 + value_high_pct / 100))
	order by abs(value_anchor_usd * (1 + value_gap_pct / 100) / price - 1) desc
	limit $1`

// Poll lists the subjects outside their range, when the switch is on.
func (f *MispricingFeed) Poll(ctx context.Context) ([]Event, error) {
	if !knobs.Bool(ctx, f.pool, "feed_mispricing_enabled") {
		return nil, nil
	}
	rows, err := f.pool.Query(ctx, mispricingQuery, MispricingMaxEvents)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	var out []Event
	for rows.Next() {
		var reportID, word, band, kind, chain, ident, name, symbol string
		var created time.Time
		var gap, low, high, anchor, score, price float64
		if err := rows.Scan(&reportID, &created, &gap, &low, &high, &anchor, &score, &word, &band, &kind, &chain, &ident, &name, &symbol, &price); err != nil {
			return nil, err
		}
		fair := anchor * (1 + gap/100)
		gapNow := (fair/price - 1) * 100
		side := "below"
		if price > anchor*(1+high/100) {
			side = "above"
		}
		sig := map[string]float64{
			"price_usd": price, "fair_value_usd": fair, "fair_low_usd": anchor * (1 + low/100), "fair_high_usd": anchor * (1 + high/100),
			"gap_now_pct": round2(gapNow), "gap_at_report_pct": gap, "value_score": score, "report_age_days": round2(now.Sub(created).Hours() / 24),
		}
		raw, _ := json.Marshal(map[string]any{"report_id": reportID, "value_word": word, "value_band": band, "side": side, "signals": sig})
		out = append(out, Event{
			Feed: f.Name(), Kind: kind, Chain: chain, Identifier: ident, Name: name, Symbol: symbol,
			SourceURL: "mandate:report/" + reportID, SeenAt: now, Signals: sig,
			Links: map[string]string{}, Raw: raw, Reason: ReasonFor("mispricing", sig, now),
		})
	}
	return out, rows.Err()
}

func round2(x float64) float64 { return float64(int64(x*100+0.5*sign(x))) / 100 }

func sign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}
