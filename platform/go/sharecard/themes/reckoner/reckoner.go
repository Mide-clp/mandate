// Package reckoner is Reckoner's share-card theme.
// It uses Half-Life's faces and paper colours, with the card ground oklch 0.983 0.004 85.
// The Reckoner mark is an ink tile with a dotted vertical line.
// The dotted line is the day of a listing, a launch or a name.
// A line crosses it and ends in the ember dot.
// Its cards use the Statement layout.
package reckoner

import (
	"embed"

	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/halflife"
)

//go:embed fonts/*.ttf
var files embed.FS

func font(name string) []byte {
	b, err := files.ReadFile("fonts/" + name + ".ttf")
	if err != nil {
		panic(err)
	}
	return b
}

// Theme returns Reckoner's theme.
// The sentence uses the display cut of Source Serif at 54 px, as the browser selects it.
// The emphasis uses the same cut at weight 600.
func Theme() sharecard.Theme {
	t := halflife.Theme()
	t.Name = "Reckoner"
	t.Palette.Page = "oklch(0.983 0.004 85)" // the card ground (--bg)
	t.Fonts.Headline, t.Fonts.Emphasis = font("display-500"), font("display-600")
	shapes := []sharecard.Shape{}
	// The vertical line: stroke 1.6, dash 0.1 on and 3.4 off, round caps, from y 5 to 19.
	// This draws five dots.
	for _, y := range []float64{5, 8.5, 12, 15.5, 19} {
		shapes = append(shapes, sharecard.Shape{D: sharecard.Circle(8.5, y, 0.8), Fill: "on-mark"})
	}
	shapes = append(shapes,
		sharecard.Shape{D: "M4 12.5H8.5L11.5 9L14.5 14.5L16.5 12.5", Stroke: "on-mark", Width: 2, Cap: sharecard.CapRound, Join: sharecard.JoinRound},
		sharecard.Shape{D: sharecard.Circle(18, 12.5, 1.9), Fill: "rule"},
	)
	t.Mark = sharecard.Mark{ViewBox: 24, Radius: 7.0 / 24, Shapes: shapes}
	return t
}
