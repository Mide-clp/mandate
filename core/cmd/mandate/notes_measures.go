package main

import (
	"context"
	"strings"

	"github.com/mide-clp/mandate/internal/cg"
	"github.com/mide-clp/mandate/internal/notes"
	"github.com/mide-clp/mandate/internal/tokenmeasures"
)

// notesMeasures is the closed M2 measure list (internal/tokenmeasures) as
// the notes give it to the drafter, and its reader through the notes' own
// CoinGecko client (every answer stored, every reading naming it).
func notesMeasures(c *cg.Client) (func() []notes.Measure, notes.Reader) {
	list := func() []notes.Measure {
		out := make([]notes.Measure, 0, len(tokenmeasures.Registry))
		for _, m := range tokenmeasures.Registry {
			out = append(out, notes.Measure{ID: m.ID, Label: m.Label, Unit: m.Unit, How: m.How})
		}
		return out
	}
	return list, measureReader{r: &tokenmeasures.Reader{CG: c}}
}

type measureReader struct{ r *tokenmeasures.Reader }

func (m measureReader) Read(ctx context.Context, t notes.Token) ([]notes.Reading, error) {
	var out []notes.Reading
	for _, rd := range m.r.All(ctx, "solana", t.Mint, nil, nil) {
		n := notes.Reading{Measure: rd.Measure, Value: rd.Value, Unit: rd.Unit, AsOf: rd.AsOf, Worked: rd.Worked, Why: rd.Reason}
		if rd.Text != "" {
			txt := rd.Text
			n.Text = &txt
		}
		if rd.Reason != "" {
			n.Value, n.Text = nil, nil
		}
		if len(rd.Sources) > 0 {
			n.ResponseHash, n.JSONPath = rd.Sources[0].Hash, rd.Sources[0].Path
			var more []string
			for _, s := range rd.Sources[1:] {
				more = append(more, s.Endpoint+" "+s.Path)
			}
			if len(more) > 0 {
				n.Formula = "Also read from " + strings.Join(more, "; ") + "."
			}
		}
		out = append(out, n)
	}
	return out, nil
}
