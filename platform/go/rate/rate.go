// Package rate is the one rule every app uses to print a rate: k of n with its 90% range, or no figure at all
// while the sample is too small (PLAN rules 7 and 11: the count behind every rate, the range beside it).
//
// Lifted from Half-Life's core/internal/lifetable/interval.go (itself carried from crypto-research-harness:
// memegate/score/wilson.go and model/retro.go). The JSON shape is the same, so Half-Life can switch by
// changing its import.
package rate

import (
	"math"
	"strconv"
	"time"
)

// Z90 is the normal quantile of a two-sided 90% interval.
const Z90 = 1.6449

// MinSample is the default fewest cases a rate is printed from.
const MinSample = 30

// TooFew is the Reason when there are cases, but fewer than the minimum.
const TooFew = "too few"

// NoneYet is the Reason when there is nothing to count yet.
const NoneYet = "none yet"

// Wilson is the Wilson score interval of k successes in n trials at z. With n = 0 it is the whole range.
func Wilson(k, n int, z float64) (lo, hi float64) {
	if n <= 0 {
		return 0, 1
	}
	if k < 0 {
		k = 0
	}
	if k > n {
		k = n
	}
	p := float64(k) / float64(n)
	nn := float64(n)
	den := 1 + z*z/nn
	mid := p + z*z/(2*nn)
	half := z * math.Sqrt(p*(1-p)/nn+z*z/(4*nn*nn))
	return math.Max(0, (mid-half)/den), math.Min(1, (mid+half)/den)
}

// Share is one rate: K of N, with Value, Lo and Hi (0 to 1) only from Min cases up. Under Min they are nil and
// Reason says why ("none yet" or "too few"); K and N are always there, so a page can still print the count.
type Share struct {
	K      int      `json:"k"`
	N      int      `json:"n"`
	Min    int      `json:"min"`
	Value  *float64 `json:"value"`
	Lo     *float64 `json:"lo"`
	Hi     *float64 `json:"hi"`
	Reason string   `json:"reason,omitempty"`
}

// New is NewAt with MinSample.
func New(k, n int) Share { return NewAt(k, n, MinSample) }

// NewAt applies the rule with its own minimum (at least 1).
func NewAt(k, n, min int) Share {
	if min < 1 {
		min = 1
	}
	s := Share{K: k, N: n, Min: min}
	switch {
	case n <= 0:
		s.Reason = NoneYet
	case n < min:
		s.Reason = TooFew
	default:
		v := float64(k) / float64(n)
		lo, hi := Wilson(k, n, Z90)
		s.Value, s.Lo, s.Hi = &v, &lo, &hi
	}
	return s
}

// State is the stage a rate is in, for the three forms of a line such as Mandate's grades: "none" (nothing
// counted yet), "counts" (counts only, under the minimum) or "rate" (the rate with its range).
func (s Share) State() string {
	switch {
	case s.N <= 0:
		return "none"
	case s.Value == nil:
		return "counts"
	}
	return "rate"
}

// Pct prints a share of 1 as a percent the way the apps do: one decimal under 10% ("2.3%", "9.6%"), whole from
// 10% ("48%"); "0%" and "100%" exactly; never "0.0%" or "100%" for a value that is not.
func Pct(v float64) string {
	switch {
	case v <= 0:
		return "0%"
	case v >= 1:
		return "100%"
	}
	p := v * 100
	if p < 10 {
		r := math.Round(p*10) / 10
		if r < 0.1 {
			return "under 0.1%"
		}
		if r < 10 {
			return strconv.FormatFloat(r, 'f', 1, 64) + "%"
		}
	}
	r := math.Round(p)
	if r >= 100 {
		return "over 99%"
	}
	return strconv.FormatFloat(r, 'f', 0, 64) + "%"
}

// Range prints the 90% range, "18% to 55%", or "" under the minimum.
func (s Share) Range() string {
	if s.Lo == nil || s.Hi == nil {
		return ""
	}
	return Pct(*s.Lo) + " to " + Pct(*s.Hi)
}

// Since is the date a record started, for the "recording since 4 Dec 2026" line every record page prints
// (PLAN rule 7). Day is UTC midnight of the first day; Days counts it as day 1.
type Since struct {
	Day  string `json:"day"` // 2026-12-04
	Days int    `json:"days"`
}

// SinceOf is the record's start from its first timestamp, as seen at now. A zero first is no record yet.
func SinceOf(first, now time.Time) *Since {
	if first.IsZero() {
		return nil
	}
	d0 := first.UTC().Truncate(24 * time.Hour)
	d1 := now.UTC().Truncate(24 * time.Hour)
	days := int(d1.Sub(d0)/(24*time.Hour)) + 1
	if days < 1 {
		days = 1
	}
	return &Since{Day: d0.Format("2006-01-02"), Days: days}
}

// Words is "4 Dec 2026", the date as the line prints it.
func (s Since) Words() string {
	t, err := time.Parse("2006-01-02", s.Day)
	if err != nil {
		return s.Day
	}
	return t.Format("2 Jan 2006")
}
