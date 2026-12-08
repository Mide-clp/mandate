// Package mandate is Mandate's share-card theme.
// It uses the day tokens of web/src/lib/styles/tokens.css: deep green, hue 160, on a white card.
// The faces are Schibsted Grotesk, Literata for the headline, and Azeret Mono for the link.
// The mark is the M in the accent square.
//
// Part tones: 1 is the accent, then three lighter steps of the same green.
// The app has no colour ramp of its own.
package mandate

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

// Theme returns Mandate's theme.
func Theme() sharecard.Theme {
	return sharecard.Theme{
		Name: "Mandate",
		Palette: sharecard.Palette{
			Page:     "oklch(1 0 0)",           // --field
			Ink:      "oklch(0.24 0.02 170)",   // --ink
			Muted:    "oklch(0.45 0.02 170)",   // --ink-soft
			Border:   "oklch(0.80 0.015 165)",  // --edge
			Hairline: "oklch(0.915 0.010 165)", // --rule
			Rule:     "oklch(0.50 0.105 160)",  // --accent
			Figure:   "oklch(0.42 0.088 160)",  // --accent-ink
			MarkBox:  "oklch(0.50 0.105 160)",  // --accent
			OnMark:   "oklch(1 0 0)",           // --on-accent
			Parts: []string{
				"oklch(0.50 0.105 160)", // --accent
				"oklch(0.62 0.09 160)",
				"oklch(0.74 0.06 160)",
				"oklch(0.86 0.035 160)",
			},
		},
		Fonts: sharecard.Fonts{
			Regular: font("sans-400"), Medium: font("sans-500"), Bold: font("sans-600"), Mono: font("mono-500"),
			Brand: font("brand-650"), Headline: font("headline-550"),
		},
		// From web/src/lib/ui/Mark.svelte: an M on a base line, in the accent square (28 px, 5 px inset).
		Mark: sharecard.Mark{ViewBox: 22, Radius: 8.0 / 28, Inset: 5.0 / 28, Shapes: []sharecard.Shape{
			{D: "M3 18.5h16M5 15V5.5l6 6 6-6V15", Stroke: "on-mark", Width: 1.6},
			{D: "M3 3.5h4M15 3.5h4", Stroke: "on-mark", Width: 1},
		}},
		Tracking: sharecard.Tracking{Brand: -0.01, Figure: -0.02, Headline: -0.02},
	}
}
