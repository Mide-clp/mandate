// Package grader is the daily loop of F29 Did the advice hold up: each
// grade that is due is computed by record.Compute from stored facts only
// (the clause's readings and the token's stored prices). A grade with no
// price or reading near its day stays due and is tried again the next day;
// nothing is guessed and nothing is fetched here.
package grader

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/mide-clp/mandate/internal/record"
	"github.com/mide-clp/mandate/internal/store"
)

// Grader grades due memos.
type Grader struct {
	Store *store.Store
	Now   func() time.Time
}

func (g *Grader) now() time.Time {
	if g.Now != nil {
		return g.Now().UTC()
	}
	return time.Now().UTC()
}

// Batch is the most grades one tick looks at.
const Batch = 200

// Tick grades every grade due by today. It returns how many were graded;
// one grade's error is logged and does not stop the others.
func (g *Grader) Tick(ctx context.Context) (int, error) {
	now := g.now()
	due, err := g.Store.DueGrades(ctx, now, Batch)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, row := range due {
		if g.Store.IsFrozen(row.TeamID) {
			continue // the sample team's grades stay due on its story's dates
		}
		ok, err := g.One(ctx, row, now)
		if err != nil {
			log.Printf("grader: grade %d: %v", row.ID, err)
			continue
		}
		if ok {
			n++
		}
	}
	return n, nil
}

// One grades one row. It reports whether the row was graded; false with no
// error means it stays due (no price or reading yet).
func (g *Grader) One(ctx context.Context, row store.GradeRow, now time.Time) (bool, error) {
	s := g.Store
	run, err := s.Run(ctx, row.TeamID, row.RunID)
	if err != nil {
		return false, err
	}
	line, err := s.LineByID(ctx, row.TeamID, run.LineID)
	if err != nil {
		return false, err
	}
	mint, symbol := subject(ctx, s, run, line)
	written := row.DueOn.AddDate(0, 0, -row.HorizonDays)
	m := record.Memo{RunID: run.ID, Line: line.Number, Metric: line.Metric, Op: line.Op, Threshold: line.Threshold, Unit: line.Unit,
		Symbol: symbol, WrittenAt: written}
	span := time.Duration(record.Tolerance+1) * 24 * time.Hour
	in := record.Inputs{Prices: record.Series{}, Readings: record.Series{}}
	priceFacts, readingFacts := map[time.Time]int64{}, map[time.Time]int64{}
	if mint != "" {
		ps, err := s.PriceDays(ctx, row.TeamID, mint, written.Add(-span), row.DueOn.Add(span))
		if err != nil {
			return false, err
		}
		for _, p := range ps {
			in.Prices.Set(p.Day, p.Value)
			priceFacts[p.Day] = p.FactID
		}
	}
	rs, err := s.ReadingDays(ctx, row.TeamID, line.ID, row.DueOn.Add(-span), row.DueOn.Add(span))
	if err != nil {
		return false, err
	}
	for _, r := range rs {
		in.Readings.Set(r.Day, r.Value)
		readingFacts[r.Day] = r.FactID
	}
	gr, err := record.Compute(m, row.HorizonDays, in, now)
	if errors.Is(err, record.ErrNoPrices) || errors.Is(err, record.ErrNoReading) {
		return false, s.SaveGrade(ctx, row.TeamID, row.ID, gr, nil, now)
	}
	if err != nil {
		return false, err
	}
	if gr.Status != record.Graded {
		return false, nil // not due yet
	}
	var ids []int64
	for _, x := range []int64{factNear(in.Prices, priceFacts, written), factNear(in.Prices, priceFacts, row.DueOn), factNear(in.Readings, readingFacts, row.DueOn)} {
		if x != 0 {
			ids = append(ids, x)
		}
	}
	return true, s.SaveGrade(ctx, row.TeamID, row.ID, gr, ids, now)
}

// factNear is the fact behind the value Series.At picks for day, searched
// in the same order (the day, then later, then earlier, within tolerance).
func factNear(s record.Series, facts map[time.Time]int64, day time.Time) int64 {
	day = day.UTC().Truncate(24 * time.Hour)
	if _, ok := s[day]; ok {
		return facts[day]
	}
	for d := 1; d <= record.Tolerance; d++ {
		for _, x := range []time.Time{day.AddDate(0, 0, d), day.AddDate(0, 0, -d)} {
			if _, ok := s[x]; ok {
				return facts[x]
			}
		}
	}
	return 0
}

// subject is the token the memo's advice was about: the chosen plan's sell
// side, else the first sized plan's, else the token the clause names.
func subject(ctx context.Context, s *store.Store, run store.RunRow, line store.Line) (mint, symbol string) {
	plans, _ := s.Plans(ctx, run.TeamID, run.ID)
	for _, p := range plans {
		if run.ChosenPlanID != nil && p.ID == *run.ChosenPlanID && p.SellMint != "" {
			return p.SellMint, symOr(p.SellSymbol)
		}
	}
	for _, p := range plans {
		if p.SellMint != "" {
			return p.SellMint, symOr(p.SellSymbol)
		}
	}
	if m, _ := line.Params["mint"].(string); m != "" {
		return m, "the token"
	}
	return "", "the token"
}

func symOr(s string) string {
	if s == "" {
		return "the token"
	}
	return s
}

// Loop grades once at start and then every interval until ctx ends.
func (g *Grader) Loop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := g.Tick(ctx); err != nil {
			log.Printf("grader: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
