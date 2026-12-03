package record

import (
	"errors"
	"testing"
	"time"
)

var written = time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)

func memo() Memo {
	return Memo{RunID: 27, Line: 2, Metric: "largest_position_share", Op: "lte", Threshold: 0.4, Symbol: "ORBT", WrittenAt: written}
}

func TestAt(t *testing.T) {
	d := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	s := Series{}
	s.Set(d.AddDate(0, 0, -2), 1)
	s.Set(d.AddDate(0, 0, 2), 2)
	if v, ok := s.At(d, 2); !ok || v != 2 {
		t.Errorf("later day preferred: %v %v", v, ok)
	}
	if _, ok := s.At(d, 1); ok {
		t.Error("found outside tolerance")
	}
	s.Set(d.Add(13*time.Hour), 3)
	if v, _ := s.At(d, 2); v != 3 {
		t.Errorf("exact day preferred: %v", v)
	}
}

func TestCompute(t *testing.T) {
	prices, readings := Series{}, Series{}
	prices.Set(written, 0.48)
	prices.Set(written.AddDate(0, 0, 8), 0.42) // one day after due: inside tolerance
	readings.Set(written.AddDate(0, 0, 7), 0.38)

	g, err := Compute(memo(), 7, Inputs{prices, readings}, written.AddDate(0, 0, 3))
	if err != nil || g.Status != Due || g.Sentence != "The 7-day grade is due on 9 December 2026." {
		t.Fatalf("due: %+v %v", g, err)
	}
	g, err = Compute(memo(), 7, Inputs{prices, readings}, written.AddDate(0, 0, 7))
	if err != nil || g.Status != Graded || !*g.InsideLimit || *g.TokenChangePct > -12.4 || *g.TokenChangePct < -12.6 {
		t.Fatalf("graded: %+v %v", g, err)
	}
	if g.Sentence != `After 7 days "One token too big" read 38%, back inside its limit, and ORBT fell 12.5% since the agent's note.` {
		t.Errorf("sentence %q", g.Sentence)
	}
	g, err = Compute(memo(), 30, Inputs{prices, readings}, written.AddDate(0, 0, 30))
	if !errors.Is(err, ErrNoPrices) || g.Status != NoPrice || g.ReadingThen != nil {
		t.Errorf("no price is retried, never guessed: %+v %v", g, err)
	}
	prices.Set(written.AddDate(0, 0, 30), 0.5)
	if _, err = Compute(memo(), 30, Inputs{prices, readings}, written.AddDate(0, 0, 30)); !errors.Is(err, ErrNoReading) {
		t.Errorf("no reading: %v", err)
	}
}

func TestCount(t *testing.T) {
	yes, no := true, false
	c := Count([]Grade{{Status: Graded, InsideLimit: &yes}, {Status: Graded, InsideLimit: &no}, {Status: Due}, {Status: NoPrice}})
	if c != (Counts{Graded: 2, HeldUp: 1, Due: 2}) || c.Sentence() != "The advice held up in 1 of 2 grades (each of the agent's notes is graded at 7 and at 30 days); 2 grades are due." {
		t.Errorf("counts %+v %q", c, c.Sentence())
	}
}
