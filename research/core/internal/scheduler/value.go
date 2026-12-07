package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/mandate/research/core/internal/scoring"
)

// ValueQuerier is what the value axis reads with.
type ValueQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// storedReport is the part of the run's report JSON the value axis reads.
type storedReport struct {
	Direction string   `json:"direction"`
	BandPct   *float64 `json:"outperformance_band_pct"`
	Valuation struct {
		Gap string `json:"gap"`
	} `json:"valuation"`
	Scenarios []struct {
		Name             string   `json:"name"`
		Probability      float64  `json:"probability"`
		ImpliedChangePct *float64 `json:"implied_change_pct"`
		TargetUSD        *float64 `json:"price_target_usd"`
		TargetBasis      string   `json:"target_basis"`
	} `json:"scenarios"`
	// ValueBases is the block computed in code the targets had to rest on
	// (worker facts/value_bases.py), copied onto the report.
	ValueBases *struct {
		PriceUSD *float64 `json:"price_usd"`
		Bases    []struct {
			Key     string  `json:"key"`
			Implied float64 `json:"implied_price_usd"`
		} `json:"bases"`
		Missing []string `json:"missing"`
	} `json:"value_bases"`
}

// grounding reads a report's value bases; a report written before them has
// none, and so no fair value.
func grounding(sr storedReport) *scoring.Grounding {
	g := &scoring.Grounding{Bases: map[string]float64{}}
	vb := sr.ValueBases
	if vb == nil {
		g.Missing = []string{"it was researched before Mandate valued coins on their fees, trading and peers"}
		return g
	}
	if vb.PriceUSD != nil {
		g.PriceUSD = *vb.PriceUSD
	}
	for _, b := range vb.Bases {
		if b.Key != "" && b.Implied > 0 {
			g.Bases[b.Key] = b.Implied
		}
	}
	g.Missing = vb.Missing
	return g
}

// ValueFor computes the value axis of one report from what is stored: the
// report row, its run's report JSON (scenarios, the gap sentence, the
// band), the bundle's Contrarian haircut, and the evidence axis result. It
// also returns the price on the report's day when one was recorded (the
// anchor a fair value price is drawn from). No model is called.
func ValueFor(ctx context.Context, q ValueQuerier, reportID string, ev scoring.Result) (scoring.ValueResult, *float64, error) {
	var direction string
	var confidence float64
	var runReport, valuation []byte
	var haircut, anchor *float64
	err := q.QueryRow(ctx, `select coalesce(r.direction, ''), coalesce(r.confidence::float8, 0), coalesce(x.report, '{}'::jsonb), coalesce(r.valuation, '{}'::jsonb),
			(select (c.report->>'confidence_haircut')::float8 from runs c where r.bundle_id is not null and c.bundle_id = r.bundle_id
			   and c.role = 'contrarian' and c.status = 'done' and c.report ? 'confidence_haircut' order by c.finished_at desc nulls last limit 1),
			coalesce(
			  (select m.price_usd from market_snapshots m where m.subject_id = r.subject_id and m.price_usd > 0
			     and m.day between (r.created_at at time zone 'utc')::date - 1 and (r.created_at at time zone 'utc')::date + 1
			     order by abs(m.day - (r.created_at at time zone 'utc')::date) limit 1),
			  (select h.price_usd from price_history h where h.subject_id = r.subject_id and h.price_usd > 0
			     and h.ts between r.created_at - interval '2 days' and r.created_at + interval '2 days'
			     order by abs(extract(epoch from h.ts - r.created_at)) limit 1))
		from reports r left join runs x on x.id = r.run_id where r.id = $1`, reportID).
		Scan(&direction, &confidence, &runReport, &valuation, &haircut, &anchor)
	if err != nil {
		return scoring.ValueResult{}, nil, err
	}
	var sr storedReport
	_ = json.Unmarshal(runReport, &sr)
	if direction == "" {
		direction = sr.Direction
	}
	gap := sr.Valuation.Gap
	if gap == "" {
		var v struct {
			Gap string `json:"gap"`
		}
		if json.Unmarshal(valuation, &v) == nil {
			gap = v.Gap
		}
	}
	in := scoring.ValueInput{Direction: direction, Confidence: confidence, GapText: gap, RiskPenalty: ev.Penalty}
	if sr.BandPct != nil {
		in.BandPct = *sr.BandPct
	}
	for _, s := range sr.Scenarios {
		in.Scenarios = append(in.Scenarios, scoring.Scenario{Name: s.Name, Probability: s.Probability, ImpliedChangePct: s.ImpliedChangePct,
			TargetUSD: s.TargetUSD, TargetBasis: s.TargetBasis})
	}
	in.Grounding = grounding(sr)
	if haircut != nil {
		in.Haircut = *haircut
	}
	if c, ok := ev.Components["mispricing"]; ok && c.Max > 0 {
		in.Mispricing = c.Points / c.Max
	}
	v := scoring.Value(in)
	if !v.Grounded {
		return v, nil, nil // no fair value: no anchor a fair value price could be drawn from
	}
	return v, v.PriceUSD, nil // fair value = anchor x (1 + gap), as the mispricing feed reads it
}

// writeValue stores a value axis on its report.
func writeValue(ctx context.Context, exec func(ctx context.Context, sql string, args ...any) error, reportID string, v scoring.ValueResult, anchor *float64) error {
	comps, _ := json.Marshal(v)
	return exec(ctx, `update reports set value_score = $1, value_word = $2, value_gap_pct = $3, value_low_pct = $4, value_high_pct = $5,
		value_confidence = $6, value_band = $7, value_anchor_usd = $8, value_components = $9, value_version = $10 where id = $11`,
		v.Score, v.Word, v.GapPct, v.LowPct, v.HighPct, v.Confidence, v.Band, anchor, comps, v.Version, reportID)
}

// BackfillReport is one report the backfill would give a value axis.
type BackfillReport struct {
	ID      string
	Subject string
	Version string // the stored evidence label, kept as it is
	Score   float64
	Value   scoring.ValueResult
	Anchor  *float64
}

// BackfillValues gives every scored report without a value axis one, from
// the report's stored data and its stored evidence components; the
// evidence figure and its label are not touched. With apply false nothing
// is written (the dry run). No model is called and nothing leaves the
// database.
func BackfillValues(ctx context.Context, pool interface {
	ValueQuerier
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, exec func(ctx context.Context, sql string, args ...any) error, apply bool) ([]BackfillReport, error) {
	rows, err := pool.Query(ctx, `select r.id::text, coalesce(s.name, s.identifier, ''), coalesce(r.score_version, ''), r.score_total::float8,
			coalesce(r.score_components, '{}'::jsonb)
		from reports r join subjects s on s.id = r.subject_id
		where r.score_total is not null and r.value_version is null order by r.created_at`)
	if err != nil {
		return nil, err
	}
	var out []BackfillReport
	var comps [][]byte
	for rows.Next() {
		var b BackfillReport
		var c []byte
		if err := rows.Scan(&b.ID, &b.Subject, &b.Version, &b.Score, &c); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, b)
		comps = append(comps, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		var ev scoring.Result
		_ = json.Unmarshal(comps[i], &ev)
		v, anchor, err := ValueFor(ctx, pool, out[i].ID, ev)
		if err != nil {
			return out, fmt.Errorf("report %s: %w", out[i].ID, err)
		}
		out[i].Value, out[i].Anchor = v, anchor
		if apply {
			if err := writeValue(ctx, exec, out[i].ID, v, anchor); err != nil {
				return out, fmt.Errorf("report %s: %w", out[i].ID, err)
			}
		}
	}
	return out, nil
}

// PrintBackfill writes the backfill's report.
func PrintBackfill(w io.Writer, rs []BackfillReport, applied bool) {
	mode := "dry run, nothing written"
	if applied {
		mode = "applied"
	}
	fmt.Fprintf(w, "Value axis backfill (%s): %d scored report(s) without a value axis\n", mode, len(rs))
	words := map[string]int{}
	for _, r := range rs {
		words[r.Value.Word]++
		anchor := "no price on the day"
		if r.Anchor != nil {
			anchor = fmt.Sprintf("anchor %.6g USD", *r.Anchor)
		}
		fmt.Fprintf(w, "  %s  %-28s evidence %5.1f (%s, kept)  value %5.1f  %-20s gap %+6.1f%%  %s band  basis %s  %s\n",
			r.ID, trimTo(r.Subject, 28), r.Score, r.Version, r.Value.Score, r.Value.Word, r.Value.GapPct, r.Value.Band, r.Value.Basis, anchor)
	}
	var parts []string
	for _, w := range scoring.Words {
		if n := words[w]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", w, n))
		}
	}
	fmt.Fprintf(w, "words: %s\n", strings.Join(parts, ", "))
}

func trimTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "."
}
