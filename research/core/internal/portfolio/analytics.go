package portfolio

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Risk is the risk block of the analytics payload.
type Risk struct {
	Concentration        float64 `json:"concentration"`
	DiversificationScore int     `json:"diversification_score"`
	Sharpe               float64 `json:"sharpe"`
	Volatility           float64 `json:"volatility"`
	AvgEfficiency        float64 `json:"avg_efficiency"`
}

// Totals is the totals block.
type Totals struct {
	Value          float64 `json:"value"`
	Invested       float64 `json:"invested"`
	UnrealizedPnL  float64 `json:"unrealized_pnl"`
	RealizedPnL    float64 `json:"realized_pnl"`
	PnLPercent     float64 `json:"pnl_percent"`
	PotentialValue float64 `json:"potential_value"`
}

// ClassTotal is one asset class's slice of the book.
type ClassTotal struct {
	Invested float64 `json:"invested"`
	Value    float64 `json:"value"`
	Count    int     `json:"count"`
}

// Correlation is one cell of the top five correlation matrix.
type Correlation struct {
	Ticker1     string  `json:"ticker1"`
	Ticker2     string  `json:"ticker2"`
	Correlation float64 `json:"correlation"`
}

// Analytics is the whole payload of GET /api/portfolio/analytics.
type Analytics struct {
	Totals          Totals                `json:"totals"`
	ByClass         map[string]ClassTotal `json:"by_class"`
	Risk            Risk                  `json:"risk"`
	Best            *Holding              `json:"best"`
	Worst           *Holding              `json:"worst"`
	ClosedPositions []RealizedRow         `json:"closed_positions"`
	Correlation     []Correlation         `json:"correlation"`
	Holdings        []Holding             `json:"holdings"`
}

// Weights returns concentration (largest weight, percent) and the HHI.
func Weights(hs []Holding) (concentration, hhi float64) {
	total := 0.0
	for _, h := range hs {
		total += h.Value
	}
	if total <= 0 {
		return 0, 0
	}
	for _, h := range hs {
		w := h.Value / total
		hhi += w * w
		if w*100 > concentration {
			concentration = w * 100
		}
	}
	return concentration, hhi
}

// SharpeVol is the legacy annualised Sharpe and volatility over a value
// series: simple returns between consecutive points, population standard
// deviation, 252 periods a year.
func SharpeVol(values []float64) (sharpe, volatility float64) {
	var returns []float64
	for i := 1; i < len(values); i++ {
		if values[i-1] > 0 {
			returns = append(returns, (values[i]-values[i-1])/values[i-1])
		}
	}
	if len(returns) == 0 {
		return 0, 0
	}
	mean := 0.0
	for _, r := range returns {
		mean += r
	}
	mean /= float64(len(returns))
	variance := 0.0
	for _, r := range returns {
		variance += (r - mean) * (r - mean)
	}
	variance /= float64(len(returns))
	std := math.Sqrt(variance)
	volatility = std * math.Sqrt(252) * 100
	annRet, annStd := mean*252, std*math.Sqrt(252)
	if annStd > 0 {
		sharpe = annRet / annStd
	}
	if math.IsNaN(sharpe) || math.IsInf(sharpe, 0) {
		sharpe = 0
	}
	if math.IsNaN(volatility) || math.IsInf(volatility, 0) {
		volatility = 0
	}
	return sharpe, volatility
}

// Pearson correlates two date keyed series on their common dates; fewer
// than three common points returns the legacy 0.5.
func Pearson(s1, s2 map[string]float64) float64 {
	var common []string
	for d := range s1 {
		if _, ok := s2[d]; ok {
			common = append(common, d)
		}
	}
	if len(common) < 3 {
		return 0.5
	}
	sort.Strings(common)
	n := float64(len(common))
	var sx, sy, sxx, syy, sxy float64
	for _, d := range common {
		x, y := s1[d], s2[d]
		sx += x
		sy += y
		sxx += x * x
		syy += y * y
		sxy += x * y
	}
	num := sxy - sx*sy/n
	den := math.Sqrt((sxx - sx*sx/n) * (syy - sy*sy/n))
	if den == 0 || math.IsNaN(den) {
		return 0
	}
	return num / den
}

// BuildAnalytics is the pure assembly of the analytics payload given the
// holdings, the realized rows, the value history and the daily close
// series of the top five positions.
func BuildAnalytics(hs []Holding, realized []RealizedRow, history []Point, series map[string]map[string]float64, classFilter string) Analytics {
	want := strings.ToLower(strings.TrimSpace(classFilter))
	if want == "all" {
		want = ""
	}
	if want != "" {
		var kept []Holding
		for _, h := range hs {
			if h.AssetType == want {
				kept = append(kept, h)
			}
		}
		hs = kept
	}
	if hs == nil {
		hs = []Holding{}
	}
	var totalValue, totalInvested, potential, effSum float64
	for _, h := range hs {
		totalValue += h.Value
		totalInvested += h.Invested
		potential += h.PotentialValue
		effSum += h.Efficiency
	}
	var totalRealized float64
	closed := []RealizedRow{}
	for _, r := range realized {
		if want != "" && r.AssetType != want {
			continue
		}
		totalRealized += r.Realized
		if r.Closed {
			closed = append(closed, r)
		}
	}
	sort.SliceStable(closed, func(i, j int) bool { return math.Abs(closed[i].Realized) > math.Abs(closed[j].Realized) })

	concentration, hhi := Weights(hs)
	values := make([]float64, len(history))
	for i, p := range history {
		values[i] = p.Value
	}
	sharpe, vol := SharpeVol(values)

	byClass := map[string]ClassTotal{}
	for _, cls := range []string{"crypto", "stock", "fx"} {
		var ct ClassTotal
		for _, h := range hs {
			if h.AssetType == cls {
				ct.Invested += h.Invested
				ct.Value += h.Value
				ct.Count++
			}
		}
		byClass[cls] = ct
	}

	top := hs
	if len(top) > 5 {
		top = top[:5]
	}
	correlation := []Correlation{}
	for i, a := range top {
		for j, b := range top {
			if i > j {
				continue
			}
			c := 1.0
			if i != j {
				c = Pearson(series[a.SubjectID], series[b.SubjectID])
			}
			correlation = append(correlation, Correlation{Ticker1: a.Ticker, Ticker2: b.Ticker, Correlation: c})
		}
	}

	out := Analytics{
		Totals: Totals{Value: totalValue, Invested: totalInvested, UnrealizedPnL: totalValue - totalInvested,
			RealizedPnL: totalRealized, PotentialValue: potential},
		ByClass: byClass,
		Risk: Risk{Concentration: concentration, DiversificationScore: int(math.Round((1 - hhi) * 100)),
			Sharpe: sharpe, Volatility: vol},
		ClosedPositions: closed, Correlation: correlation, Holdings: hs,
	}
	if totalInvested != 0 {
		out.Totals.PnLPercent = (totalValue - totalInvested) / totalInvested * 100
	}
	if len(hs) > 0 {
		out.Risk.AvgEfficiency = effSum / float64(len(hs))
		ranked := make([]Holding, len(hs))
		copy(ranked, hs)
		sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].PnLPercent < ranked[j].PnLPercent })
		best, worst := ranked[len(ranked)-1], ranked[0]
		out.Best, out.Worst = &best, &worst
	}
	return out
}

// DailySeries reads one subject's closes keyed by day, the last mark of each day.
func DailySeries(ctx context.Context, pool *pgxpool.Pool, subjectID string) (map[string]float64, error) {
	rows, err := pool.Query(ctx, `select distinct on ((ts at time zone 'utc')::date) (ts at time zone 'utc')::date::text, price_usd
		from price_history where subject_id = $1 order by (ts at time zone 'utc')::date, ts desc, id desc`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var d string
		var p float64
		if err := rows.Scan(&d, &p); err != nil {
			return nil, err
		}
		out[d] = p
	}
	return out, rows.Err()
}

// AnalyticsFor assembles the payload for one portfolio.
func AnalyticsFor(ctx context.Context, pool *pgxpool.Pool, portfolioID, classFilter string) (*Analytics, error) {
	hs, err := Holdings(ctx, pool, portfolioID)
	if err != nil {
		return nil, err
	}
	rows, err := loadRows(ctx, pool, selectLog+` where portfolio_id = $1 order by ts, id`, portfolioID)
	if err != nil {
		return nil, err
	}
	groups := Group(rows)
	ids := make([]string, 0, len(groups))
	for k := range groups {
		ids = append(ids, k.SubjectID)
	}
	info, err := SubjectInfos(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	realized := RealizedByTicker(groups, info)
	history, err := ValueHistory(ctx, pool, portfolioID, classFilter)
	if err != nil {
		return nil, err
	}
	want := strings.ToLower(strings.TrimSpace(classFilter))
	series := map[string]map[string]float64{}
	n := 0
	for _, h := range hs {
		if want != "" && want != "all" && h.AssetType != want {
			continue
		}
		if n >= 5 {
			break
		}
		s, err := DailySeries(ctx, pool, h.SubjectID)
		if err != nil {
			return nil, err
		}
		series[h.SubjectID] = s
		n++
	}
	out := BuildAnalytics(hs, realized, history, series, classFilter)
	return &out, nil
}
