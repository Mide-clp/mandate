package clients

import (
	"context"
	"net/url"
	"time"
)

// GDELT is the GDELT DOC 2.0 API. It needs no key.
// It allows approximately one call every 5 seconds.
// Its 429 says "limit requests to one every 5 seconds".
// The theme scan reads one daily article count timeline for each theme from it.
type GDELT struct {
	c    *Client
	base string
}

func (g *GDELT) root() string {
	if g.base != "" {
		return g.base
	}
	return "https://api.gdeltproject.org"
}

// GDELTTimeline is the timelinevolraw answer: daily article counts.
type GDELTTimeline struct {
	Timeline []struct {
		Series string `json:"series"`
		Data   []struct {
			Date  string  `json:"date"`
			Value float64 `json:"value"`
		} `json:"data"`
	} `json:"timeline"`
}

// Volume is the daily article count for query over the last 3 months.
func (g *GDELT) Volume(ctx context.Context, query string) (map[time.Time]float64, *Resp, error) {
	var out GDELTTimeline
	u := g.root() + "/api/v2/doc/doc?mode=timelinevolraw&format=json&timespan=3m&query=" + url.QueryEscape(query)
	r, err := g.c.GetJSON(ctx, u, nil, &out)
	if err != nil {
		return nil, r, err
	}
	days := map[time.Time]float64{}
	for _, s := range out.Timeline {
		if s.Series != "" && s.Series != "Article Count" {
			continue
		}
		for _, d := range s.Data {
			t, err := time.Parse("20060102T150405Z", d.Date)
			if err != nil {
				continue
			}
			t = t.UTC()
			days[time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)] += d.Value
		}
	}
	return days, r, nil
}
