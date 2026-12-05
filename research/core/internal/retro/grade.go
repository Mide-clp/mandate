package retro

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/mandate/research/platform/go/clients"
)

// Series is a daily value keyed by UTC midnight.
type Series map[time.Time]float64

// Set records a value for the day.
func (s Series) Set(day time.Time, v float64) { s[dayOf(day)] = v }

// At returns the value for the day, or the nearest day within tolerance
// days, preferring the exact day, then later days, then earlier ones.
func (s Series) At(day time.Time, tolerance int) (float64, bool) {
	day = dayOf(day)
	if v, ok := s[day]; ok {
		return v, true
	}
	for d := 1; d <= tolerance; d++ {
		if v, ok := s[day.AddDate(0, 0, d)]; ok {
			return v, true
		}
		if v, ok := s[day.AddDate(0, 0, -d)]; ok {
			return v, true
		}
	}
	return 0, false
}

// Between returns the values for days in [from, to], oldest first.
func (s Series) Between(from, to time.Time) []float64 {
	from, to = dayOf(from), dayOf(to)
	days := make([]time.Time, 0, len(s))
	for d := range s {
		if !d.Before(from) && !d.After(to) {
			days = append(days, d)
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	out := make([]float64, len(days))
	for i, d := range days {
		out[i] = s[d]
	}
	return out
}

// seriesFromBars reads closes from bars.
func seriesFromBars(bars []clients.DailyBar) Series {
	s := Series{}
	for _, b := range bars {
		if b.Close > 0 {
			s.Set(b.Day, b.Close)
		}
	}
	return s
}

// Inputs is everything Compute needs, gathered by the grader.
type Inputs struct {
	Prices    Series // the subject's daily closes, snapshots first, history filling gaps
	Benchmark Series // the benchmark coin's daily closes
	Liquidity Series // from snapshots only
	Volume    Series // from snapshots only
	Sources   SourceCounts
	Bench     clients.Benchmark
}

// nearestTolerance is how many days either side of the start or end day a
// price may come from.
const nearestTolerance = 2

// Compute grades one report at one horizon from gathered inputs. It is pure
// so tests can drive it with synthetic series. ErrNoPrices is returned when
// the subject has no price at the start or end of the horizon; a missing
// benchmark price is also an error, so the report is retried next run.
func Compute(r Report, horizon int, in Inputs, now time.Time) (Outcome, error) {
	start := dayOf(r.CreatedAt)
	end := start.AddDate(0, 0, horizon)
	o := Outcome{
		ReportID: r.ID, HorizonDays: horizon, Benchmark: in.Bench.Symbol,
		Sources: in.Sources, RisksTotal: len(r.Risks), CostUSD: r.CostUSD, GradedAt: now,
	}
	pStart, okS := in.Prices.At(start, nearestTolerance)
	pEnd, okE := in.Prices.At(end, nearestTolerance)
	if !okS || !okE || pStart <= 0 {
		return o, ErrNoPrices
	}
	bStart, okBS := in.Benchmark.At(start, nearestTolerance)
	bEnd, okBE := in.Benchmark.At(end, nearestTolerance)
	if !okBS || !okBE || bStart <= 0 {
		return o, fmt.Errorf("retro: no benchmark prices for %s over %s to %s", in.Bench.CoinGeckoID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	}
	o.PriceStart, o.PriceEnd = ptr(pStart), ptr(pEnd)
	ret := pct(pEnd, pStart)
	bret := pct(bEnd, bStart)
	excess := ret - bret
	o.ReturnPct, o.BenchmarkReturnPct, o.ExcessReturnPct = ptr(ret), ptr(bret), ptr(excess)

	closes := in.Prices.Between(start, end)
	o.PriceDays = len(closes)
	o.MaxDrawdownPct = ptr(maxDrawdown(closes))

	if l0, ok := in.Liquidity.At(start, nearestTolerance); ok && l0 > 0 {
		if l1, ok := in.Liquidity.At(end, nearestTolerance); ok {
			o.LiquidityChangePct = ptr(pct(l1, l0))
		}
	}
	if v0, ok := in.Volume.At(start, nearestTolerance); ok && v0 > 0 {
		if v1, ok := in.Volume.At(end, nearestTolerance); ok {
			o.VolumeChangePct = ptr(pct(v1, v0))
		}
	}

	o.RisksMaterialised, o.RiskGrades = GradeRisks(r.Risks, o)

	band := r.BandPct
	if band <= 0 {
		band = DefaultBandPct
	}
	vol, volOK := HorizonVolatility(in.Prices, in.Benchmark, start, end, horizon)
	if volOK {
		o.VolatilityPct = ptr(vol)
	}
	judge := band
	if r.Direction == "neutral" {
		judge = NeutralBand(vol, volOK, band)
		o.NeutralBandPct = ptr(judge)
	}
	if correct, ok := DirectionCorrect(r.Direction, excess, judge); ok {
		o.DirectionCorrect = &correct
		o.Brier = ptr(Brier(r.Confidence, correct))
		if p, ok := DirectionProb(r.Direction, r.Scenarios, band); ok {
			o.DirectionProb = ptr(p)
			o.BrierDirection = ptr(Brier(p, correct))
		}
	}
	return o, nil
}

// The neutral band. A neutral call used to be right whenever the excess
// return stayed inside the report's flat 15% band, which a volatile coin's
// week almost always does: 62 of 75 reports said neutral and were graded
// right by construction (audit, 22 Oct 2026). Now a neutral call is right
// only when the move stays inside half a standard deviation of the asset's
// own excess return over the horizon (about the central 38% of outcomes for
// a normal move), never wider than the report's band and never under 2%.
// With too few daily returns to measure, the band is half the report's.
const (
	NeutralSigmaShare = 0.5
	NeutralFloorPct   = 2.0
	MinVolReturns     = 5
	// VolLookbackDays is how far before the report the volatility window
	// starts; the window runs to the horizon's end.
	VolLookbackDays = 30
)

// NeutralBand is the band a neutral call is judged inside.
func NeutralBand(volPct float64, ok bool, bandPct float64) float64 {
	if !ok || volPct <= 0 {
		return bandPct / 2
	}
	b := NeutralSigmaShare * volPct
	if b > bandPct {
		b = bandPct
	}
	if b < NeutralFloorPct {
		b = NeutralFloorPct
	}
	return b
}

// HorizonVolatility is the standard deviation of the asset's daily log
// excess return over the benchmark, from VolLookbackDays before the report
// to the horizon's end, scaled to the horizon (times the square root of its
// days), in percent. It uses the asset's own returns when too few days have
// both prices. ok is false with fewer than MinVolReturns returns.
func HorizonVolatility(prices, bench Series, start, end time.Time, horizon int) (float64, bool) {
	var paired, own []float64
	for d := dayOf(start).AddDate(0, 0, -VolLookbackDays+1); !d.After(dayOf(end)); d = d.AddDate(0, 0, 1) {
		prev := d.AddDate(0, 0, -1)
		p1, ok1 := prices[d]
		p0, ok0 := prices[prev]
		if !ok1 || !ok0 || p0 <= 0 || p1 <= 0 {
			continue
		}
		r := math.Log(p1 / p0)
		own = append(own, r)
		b1, okb1 := bench[d]
		b0, okb0 := bench[prev]
		if okb1 && okb0 && b0 > 0 && b1 > 0 {
			paired = append(paired, r-math.Log(b1/b0))
		}
	}
	rets := paired
	if len(rets) < MinVolReturns {
		rets = own
	}
	if len(rets) < MinVolReturns || horizon <= 0 {
		return 0, false
	}
	m := mean(rets)
	ss := 0.0
	for _, r := range rets {
		ss += (r - m) * (r - m)
	}
	sd := math.Sqrt(ss / float64(len(rets)-1))
	return sd * math.Sqrt(float64(horizon)) * 100, true
}

// DirectionProb is the probability the report's own scenarios put on its
// call coming right: for undervalued the cases whose implied change is above
// the band, for overvalued those below minus the band, for neutral those
// inside it. A case with no implied change counts by its name (bull up, bear
// down, base flat). Probabilities are normalised over the cases given. ok is
// false with no scenarios or an unknown direction.
func DirectionProb(direction string, scenarios []Scenario, bandPct float64) (float64, bool) {
	switch direction {
	case "undervalued", "overvalued", "neutral":
	default:
		return 0, false
	}
	total, hit := 0.0, 0.0
	for _, sc := range scenarios {
		if sc.Probability < 0 {
			continue
		}
		total += sc.Probability
		move := 0.0
		switch {
		case sc.ImpliedChangePct != nil:
			move = *sc.ImpliedChangePct
		case sc.Name == "bull":
			move = math.Inf(1)
		case sc.Name == "bear":
			move = math.Inf(-1)
		}
		var consistent bool
		switch direction {
		case "undervalued":
			consistent = move > bandPct
		case "overvalued":
			consistent = move < -bandPct
		default:
			consistent = math.Abs(move) <= bandPct
		}
		if consistent {
			hit += sc.Probability
		}
	}
	if total <= 0 {
		return 0, false
	}
	return hit / total, true
}

// DirectionCorrect judges a direction call against excess return and the
// band: undervalued is right above the band, overvalued below minus the
// band, neutral inside it. An unknown direction returns ok false.
func DirectionCorrect(direction string, excessPct, bandPct float64) (correct bool, ok bool) {
	switch direction {
	case "undervalued":
		return excessPct > bandPct, true
	case "overvalued":
		return excessPct < -bandPct, true
	case "neutral":
		return math.Abs(excessPct) <= bandPct, true
	}
	return false, false
}

// Brier is the squared error of confidence as the probability the call was
// right; 0 is perfect, 1 is confidently wrong.
func Brier(confidence float64, correct bool) float64 {
	c := math.Max(0, math.Min(1, confidence))
	y := 0.0
	if correct {
		y = 1
	}
	return (c - y) * (c - y)
}

// maxDrawdown is the worst peak-to-trough fall in percent over the closes,
// 0 or negative, 0 with fewer than two points.
func maxDrawdown(closes []float64) float64 {
	if len(closes) < 2 {
		return 0
	}
	peak := closes[0]
	worst := 0.0
	for _, c := range closes[1:] {
		if c > peak {
			peak = c
		}
		if peak > 0 {
			if dd := pct(c, peak); dd < worst {
				worst = dd
			}
		}
	}
	return worst
}

func pct(now, then float64) float64 {
	if then == 0 {
		return 0
	}
	return (now/then - 1) * 100
}

// fill copies into dst the days it does not have yet.
func fill(dst, src Series) {
	for day, v := range src {
		if _, ok := dst[day]; !ok {
			dst[day] = v
		}
	}
}

// benchmarkFor is the benchmark a report is graded against: a stock's is
// its report's index (SPY unless a sector ETF is named), read from stored
// prices only; anything else's is the report's coin, else its chain's.
func benchmarkFor(r Report) clients.Benchmark {
	if r.Subject.Kind == "stock" {
		sym := strings.ToUpper(strings.TrimSpace(r.Benchmark))
		if sym == "" || len(sym) > 5 || strings.ContainsAny(sym, " /") {
			sym = "SPY"
		}
		return clients.Benchmark{Symbol: sym}
	}
	return clients.BenchmarkBySymbol(r.Benchmark, r.Subject.Chain)
}

// MaxReportsPerHorizon bounds one run's grading per horizon.
const MaxReportsPerHorizon = 200

// GradeWith grades every report whose horizon has passed and that has no
// outcome row for it. Returns how many outcome rows were written. A report
// with no prices yet is skipped and tried again next run.
func GradeWith(ctx context.Context, store Store, market Market, now time.Time) (int, error) {
	n := 0
	for _, h := range Horizons {
		reports, err := store.ReportsDue(ctx, now, h, MaxReportsPerHorizon)
		if err != nil {
			return n, err
		}
		for _, r := range reports {
			if ctx.Err() != nil {
				return n, ctx.Err()
			}
			o, err := gradeOne(ctx, store, market, r, h, now)
			if err != nil {
				if errors.Is(err, ErrNoPrices) {
					log.Printf("retro: report %s at %dd: no prices yet (%s %s/%s)", r.ID, h, r.Subject.Kind, r.Subject.Chain, r.Subject.Identifier)
				} else {
					log.Printf("retro: report %s at %dd: %v", r.ID, h, err)
				}
				continue
			}
			if err := store.InsertOutcome(ctx, o); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

func gradeOne(ctx context.Context, store Store, market Market, r Report, horizon int, now time.Time) (Outcome, error) {
	start := dayOf(r.CreatedAt)
	end := start.AddDate(0, 0, horizon)
	// the window reaches back VolLookbackDays for the neutral band's volatility
	from, to := start.AddDate(0, 0, -VolLookbackDays), end.AddDate(0, 0, nearestTolerance)
	snaps, err := store.Snapshots(ctx, r.SubjectID, from, to)
	if err != nil {
		return Outcome{}, err
	}
	in := Inputs{Prices: Series{}, Benchmark: Series{}, Liquidity: Series{}, Volume: Series{}}
	pool := ""
	for _, s := range snaps {
		if s.PriceUSD != nil && *s.PriceUSD > 0 {
			in.Prices.Set(s.Day, *s.PriceUSD)
		}
		if s.LiquidityUSD != nil {
			in.Liquidity.Set(s.Day, *s.LiquidityUSD)
		}
		if s.Volume24hUSD != nil {
			in.Volume.Set(s.Day, *s.Volume24hUSD)
		}
		if s.PoolAddress != "" {
			pool = s.PoolAddress
		}
	}
	// What Mandate already stores fills the days snapshots miss, so a
	// stock (no price route) or a coin whose pool expired still grades.
	if stored, err := store.StoredPrices(ctx, r.Subject, from, to); err == nil {
		fill(in.Prices, stored)
	}
	_, haveStart := in.Prices.At(start, 0)
	_, haveEnd := in.Prices.At(end, 0)
	if !haveStart || !haveEnd || len(in.Prices.Between(start, end)) < horizon+1 {
		bars, err := market.History(ctx, r.Subject, pool, from, to)
		if err != nil && len(in.Prices) == 0 {
			return Outcome{}, fmt.Errorf("%w: %v", ErrNoPrices, err)
		}
		fill(in.Prices, seriesFromBars(bars))
	}
	if len(in.Prices) == 0 {
		return Outcome{}, ErrNoPrices
	}
	in.Bench = benchmarkFor(r)
	var benchErr error
	if in.Bench.CoinGeckoID != "" {
		bars, err := market.Benchmark(ctx, in.Bench.CoinGeckoID, from, to)
		if err != nil {
			benchErr = fmt.Errorf("benchmark %s: %w", in.Bench.CoinGeckoID, err)
		} else {
			in.Benchmark = seriesFromBars(bars)
		}
	}
	// stored closes fill the benchmark's gaps, and stand in when the
	// service fails; a stock's index comes from them alone
	if b, err := store.StoredBenchmark(ctx, in.Bench.Symbol, from, to); err == nil {
		fill(in.Benchmark, b)
	}
	if benchErr != nil {
		_, okS := in.Benchmark.At(start, nearestTolerance)
		_, okE := in.Benchmark.At(end, nearestTolerance)
		if !okS || !okE {
			return Outcome{}, benchErr
		}
	}
	in.Sources, err = store.SourceCounts(ctx, r.ID)
	if err != nil {
		return Outcome{}, err
	}
	return Compute(r, horizon, in, now)
}
