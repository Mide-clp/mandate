// Package rate holds the rule that every app uses to print a rate.
// A rate is k of n with its 90% range.
// A sample that is too small gets no figure.
//
// Half-Life's lifetable.Share has the same JSON shape.
package rate

import (
	"math"
	"strconv"
	"time"
)

// Z90 is the normal quantile of a two-sided 90% interval.
const Z90 = 1.6449

// MinSample is the default minimum number of cases for a printed rate.
const MinSample = 30

// TooFew is the Reason when the number of cases is less than the minimum.
const TooFew = "too few"

// NoneYet is the Reason when there is nothing to count yet.
const NoneYet = "none yet"

// Wilson is the Wilson score interval of k successes in n trials at z.
// When n is 0, the interval is the full range.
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

// Share is one rate: K of N.
// Value, Lo and Hi (0 to 1) are set only when N is Min or more.
// Below Min they are nil, and Reason gives the cause ("none yet" or "too few").
// K and N are always set, so a page can always print the count.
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

// NewAt applies the rule with a given minimum. The minimum is at least 1.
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

// State gives the form of a rate line, for example Mandate's grades.
// "none": no cases yet.
// "counts": counts only, because N is below the minimum.
// "rate": the rate with its range.
func (s Share) State() string {
	switch {
	case s.N <= 0:
		return "none"
	case s.Value == nil:
		return "counts"
	}
	return "rate"
}

// Pct prints a share of 1 as a percent.
// Below 10%, it prints one decimal ("2.3%"). From 10%, it prints a whole number ("48%").
// It prints "0%" and "100%" only for exact values.
// Values near the limits print as "under 0.1%" and "over 99%".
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

// Range prints the 90% range, for example "18% to 55%".
// Below the minimum, it returns "".
func (s Share) Range() string {
	if s.Lo == nil || s.Hi == nil {
		return ""
	}
	return Pct(*s.Lo) + " to " + Pct(*s.Hi)
}

// Since is the start date of a record, for the "recording since" line on each record page.
// Day is the first day in UTC. Days counts that day as day 1.
type Since struct {
	Day  string `json:"day"` // YYYY-MM-DD
	Days int    `json:"days"`
}

// SinceOf gives the start of a record from its first timestamp, at time now.
// A zero first means that there is no record yet.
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

// Words gives the date as the line prints it, for example "4 Dec 2026".
func (s Since) Words() string {
	t, err := time.Parse("2006-01-02", s.Day)
	if err != nil {
		return s.Day
	}
	return t.Format("2 Jan 2006")
}
