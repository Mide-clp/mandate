// Package tare is Tare's share-card theme.
// It uses the paper tokens of brand/brand.tokens.json: berry, hue 348, on a white card, with a deep ink mark.
// The faces are IBM Plex Sans and Mono. The mark is the scale mark.
//
// Part tones: 1 Your trade size moved the price (tare), 2 The price moved before your trade landed (tare-2),
// 3 Size or waiting, can't tell which (tare-4), 4 Fees and tips (tare-3).
package tare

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

// lucide draws the paths of a Lucide icon as Tare's Icon does: stroke 1.75, round ends and corners.
func lucide(colour string, ds ...string) []sharecard.Shape {
	out := make([]sharecard.Shape, len(ds))
	for i, d := range ds {
		out[i] = sharecard.Shape{D: d, Stroke: colour, Width: 1.75, Cap: sharecard.CapRound, Join: sharecard.JoinRound}
	}
	return out
}

// Theme returns Tare's theme.
func Theme() sharecard.Theme {
	return sharecard.Theme{
		Name: "Tare",
		Palette: sharecard.Palette{
			Page:     "oklch(1 0 0)",           // bg.card
			Ink:      "oklch(0.225 0.018 262)", // fg
			Muted:    "oklch(0.500 0.014 260)", // fg.muted
			Border:   "oklch(0.835 0.008 250)", // border
			Hairline: "oklch(0.918 0.005 250)", // border.subtle
			Rule:     "oklch(0.520 0.175 348)", // tare
			Figure:   "oklch(0.440 0.160 348)", // tare.ink
			MarkBox:  "oklch(0.255 0.030 262)", // primary
			OnMark:   "oklch(0.985 0.003 250)", // on-primary
			Parts: []string{
				"oklch(0.520 0.175 348)", // tare
				"oklch(0.680 0.140 348)", // tare-2
				"oklch(0.740 0.035 348)", // tare-4
				"oklch(0.840 0.075 348)", // tare-3
			},
		},
		Fonts: sharecard.Fonts{
			Regular: font("sans-400"), Medium: font("sans-500"), Bold: font("sans-600"), Mono: font("mono-500"),
		},
		Mark: sharecard.Mark{ViewBox: 24, Radius: 12.0 / 44, Inset: 0.25, Shapes: lucide("on-mark",
			"M12 3v18", "m19 8 3 8a5 5 0 0 1-6 0zV7", "M3 7h1a17 17 0 0 0 8-2 17 17 0 0 0 8 2h1",
			"m5 8 3 8a5 5 0 0 1-6 0zV7", "M7 21h10")},
		ChipIcon: lucide("current",
			"M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z",
			"m3.3 7 8.7 5 8.7-5", "M12 22V12"),
		Tracking: sharecard.Tracking{Brand: -0.01, Figure: -0.035},
	}
}
