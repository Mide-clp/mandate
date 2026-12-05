package portfolio

// A stock's fundamentals for the asset page (the asset page redesign, 18 Oct
// 2026): the figures the nightly data snapshot already holds (subject_facts,
// market block), picked and labelled in the desk's words, each with its
// source and date, or the reason it is missing. Nothing is fetched here.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fundamental is one figure: Value is null when the snapshot did not carry
// it, and Reason then says why.
type Fundamental struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Unit   string   `json:"unit"` // usd, pct, multiple, count, days, word
	Value  *float64 `json:"value"`
	Word   string   `json:"word,omitempty"`
	Source string   `json:"source,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Fundamentals is the answer: Group "valuation", "quality", "street" and
// "trading" order the figures on the page.
type Fundamentals struct {
	SubjectID string        `json:"subject_id"`
	AsOf      *time.Time    `json:"as_of"`
	Figures   []Fundamental `json:"figures"`
	Consensus *Consensus    `json:"consensus"`
}

// Consensus is the analysts' price target, when the snapshot has one.
type Consensus struct {
	Mean     *float64 `json:"mean"`
	High     *float64 `json:"high"`
	Low      *float64 `json:"low"`
	Analysts *float64 `json:"analysts"`
	Rating   string   `json:"rating,omitempty"`
}

// The figures in reading order, with the desk's label and unit. gross_margin
// and revenue_growth_yoy are stored as fractions; pct here means a percent
// after the fraction is multiplied by 100 (see scale).
var fundamentalOrder = []struct{ key, label, unit string }{
	{"market_cap", "Market cap", "usd"},
	{"ps_ratio", "Price to sales", "multiple"},
	{"forward_pe", "Forward P/E", "multiple"},
	{"trailing_pe", "Trailing P/E", "multiple"},
	{"gross_margin", "Gross margin", "pct"},
	{"revenue_growth_yoy", "Revenue growth, year on year", "pct"},
	{"short_pct_float", "Short interest, share of float", "pct"},
	{"short_ratio", "Days to cover", "days"},
	{"days_to_next_earnings", "Days to earnings", "days"},
	{"price_52w_low", "52 week low", "usd"},
	{"price_52w_high", "52 week high", "usd"},
	{"beta", "Beta", "multiple"},
}

var fractionKeys = map[string]bool{"gross_margin": true, "revenue_growth_yoy": true, "short_pct_float": true}

type factCell struct {
	Value  any    `json:"value"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

// BuildFundamentals picks the figures from a snapshot's market block.
func BuildFundamentals(subjectID string, market map[string]factCell, asOf *time.Time) Fundamentals {
	out := Fundamentals{SubjectID: subjectID, AsOf: asOf, Figures: []Fundamental{}}
	num := func(k string) *float64 {
		c, ok := market[k]
		if !ok {
			return nil
		}
		if f, ok := c.Value.(float64); ok {
			if fractionKeys[k] {
				f *= 100
			}
			return &f
		}
		return nil
	}
	for _, f := range fundamentalOrder {
		c := market[f.key]
		out.Figures = append(out.Figures, Fundamental{Key: f.key, Label: f.label, Unit: f.unit, Value: num(f.key), Source: c.Source, Reason: c.Reason})
	}
	cons := Consensus{Mean: num("target_mean_price"), High: num("target_high_price"), Low: num("target_low_price"), Analysts: num("analyst_count")}
	if w, ok := market["recommendation_key"].Value.(string); ok {
		cons.Rating = w
	}
	if cons.Mean != nil || cons.High != nil || cons.Low != nil {
		out.Consensus = &cons
	}
	return out
}

// ReadFundamentals reads one subject's snapshot; no snapshot is an answer
// with no figures.
func ReadFundamentals(ctx context.Context, pool *pgxpool.Pool, subjectID string) (Fundamentals, error) {
	if !uuidRe.MatchString(subjectID) {
		return Fundamentals{SubjectID: subjectID, Figures: []Fundamental{}}, nil
	}
	var raw []byte
	var built time.Time
	err := pool.QueryRow(ctx, `select coalesce(fact_pack->'market', '{}'::jsonb), built_at from subject_facts where subject_id = $1`, subjectID).Scan(&raw, &built)
	if errors.Is(err, pgx.ErrNoRows) {
		return Fundamentals{SubjectID: subjectID, Figures: []Fundamental{}}, nil
	}
	if err != nil {
		return Fundamentals{}, err
	}
	market := map[string]factCell{}
	_ = json.Unmarshal(raw, &market)
	return BuildFundamentals(subjectID, market, &built), nil
}

func (a *api) fundamentals(w http.ResponseWriter, r *http.Request) {
	out, err := ReadFundamentals(r.Context(), a.pool, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
