// Package halflife is Half-Life's share-card theme.
// It uses the paper tokens of web/src/lib/styles/hl.css: ember, hue 44, on a white card.
// The faces are Inter with cv11 and ss01, Source Serif 4 for the name and headline, and JetBrains Mono for the link.
// The mark is the step mark.
//
// Part tones go down the ember ramp: 1 e4, 2 e3, 3 e2, 4 e1.
package halflife

import (
	"embed"

	"github.com/mide-clp/longtail-platform/go/sharecard"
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

// Theme returns Half-Life's theme.
func Theme() sharecard.Theme {
	return sharecard.Theme{
		Name: "Half-Life",
		Palette: sharecard.Palette{
			Page:     "oklch(1 0 0)",          // --surface
			Ink:      "oklch(0.235 0.014 55)", // --ink
			Muted:    "oklch(0.485 0.013 60)", // --soft
			Border:   "oklch(0.862 0.011 75)", // --border-strong
			Hairline: "oklch(0.918 0.008 80)", // --border
			Rule:     "oklch(0.615 0.165 44)", // --accent
			Figure:   "oklch(0.50 0.15 38)",   // --accent-ink
			MarkBox:  "oklch(0.235 0.014 55)", // --ink
			OnMark:   "oklch(0.983 0.004 85)", // --bg
			Parts: []string{
				"oklch(0.625 0.155 44)", // --e4
				"oklch(0.74 0.125 52)",  // --e3
				"oklch(0.85 0.08 62)",   // --e2
				"oklch(0.93 0.04 70)",   // --e1
			},
		},
		Fonts: sharecard.Fonts{
			Regular: font("sans-400"), Medium: font("sans-500"), Bold: font("sans-600"), Mono: font("mono-500"),
			Brand: font("brand-600"), Headline: font("headline-500"),
		},
		// The header mark: an ink square, the half-life steps in paper, and the ember dot at the end.
		Mark: sharecard.Mark{ViewBox: 24, Radius: 7.0 / 24, Shapes: []sharecard.Shape{
			{D: "M5 6.5H9.5V11H13V15H16.5V17.5H19", Stroke: "on-mark", Width: 2, Join: sharecard.JoinRound},
			{D: sharecard.Circle(19, 17.5, 1.6), Fill: "rule"},
		}},
		Tracking: sharecard.Tracking{Brand: -0.01, Figure: -0.02, Headline: -0.02},
	}
}
