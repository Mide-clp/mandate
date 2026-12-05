package sharecard

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/color"
)

// Theme is one app's look on a card: its name, colours, faces and mark. The presets in themes/tare,
// themes/halflife and themes/mandate copy the values from each app's paper tokens; an app can build its own.
// A card is always drawn in the paper theme, whatever theme the person's screen is in.
type Theme struct {
	// Name is the app's name beside its mark ("Tare").
	Name    string
	Palette Palette
	Fonts   Fonts
	Mark    Mark
	// ChipIcon is drawn before the chip's words (in a 24 unit box, stroked in the chip's colour); optional.
	ChipIcon []Shape
	// Tracking adds letter spacing per role, in em (CSS letter-spacing); zero values are fine.
	Tracking Tracking
}

// Palette holds the card's colours, each a token value from the app (oklch or hex).
type Palette struct {
	Page     string // the card ground (bg.card)
	Ink      string // words (fg)
	Muted    string // secondary words (fg.muted)
	Border   string // the chip's edge and the promise rule (border)
	Hairline string // the foot rule and square legend rules (border.subtle)
	Rule     string // the band across the top (the app's accent)
	Figure   string // the big figure (the app's ink accent)
	MarkBox  string // the square behind the mark, or "" for none
	OnMark   string // the mark's lines
	Parts    []string
}

// Fonts are TrueType files, one weight each. Brand and Headline fall back to Bold when nil; Emphasis (the
// heavier words in a Statement's sentence) falls back to Brand.
type Fonts struct {
	Regular, Medium, Bold, Mono []byte
	Brand, Headline             []byte
	Emphasis                    []byte
}

// Tracking is letter spacing in em per role (Figure -0.035 is Tare's).
type Tracking struct {
	Brand, Figure, Headline float64
}

// Mark is the app's mark, drawn in a square. Box fills the square with MarkBox at corner radius Radius (a share of
// the side); the shapes are drawn in a ViewBox unit box inset by Inset (a share of the side) on every edge.
type Mark struct {
	ViewBox float64
	Radius  float64
	Inset   float64
	Shapes  []Shape
}

// Shape is one SVG path. Fill and Stroke name a palette role ("ink", "muted", "page", "rule", "figure",
// "mark", "on-mark", "current" for the colour of the words around it) or hold a colour; "" draws nothing.
type Shape struct {
	D      string
	Fill   string
	Stroke string
	Width  float64
	Cap    Cap
	Join   Join
}

// Circle gives the path of a circle, for marks drawn from circle elements.
func Circle(cx, cy, r float64) string {
	return fmt.Sprintf("M%g %gA%g %g 0 1 0 %g %gA%g %g 0 1 0 %g %gZ", cx-r, cy, r, r, cx+r, cy, r, r, cx-r, cy)
}

// Line gives the path of a line element.
func Line(x1, y1, x2, y2 float64) string { return fmt.Sprintf("M%g %gL%g %g", x1, y1, x2, y2) }

type palette struct {
	page, ink, muted, border, hairline, rule, figure, markBox, onMark color.NRGBA
	parts                                                             []color.NRGBA
	hasBox                                                            bool
}

func (t Theme) colours() (palette, error) {
	var p palette
	var err error
	get := func(name, v string, dst *color.NRGBA) {
		if err != nil {
			return
		}
		if *dst, err = ParseColor(v); err != nil {
			err = fmt.Errorf("sharecard: theme %s, %s: %w", t.Name, name, err)
		}
	}
	pl := t.Palette
	get("page", pl.Page, &p.page)
	get("ink", pl.Ink, &p.ink)
	get("muted", pl.Muted, &p.muted)
	get("border", pl.Border, &p.border)
	get("hairline", pl.Hairline, &p.hairline)
	get("rule", pl.Rule, &p.rule)
	get("figure", pl.Figure, &p.figure)
	get("on-mark", pl.OnMark, &p.onMark)
	if pl.MarkBox != "" {
		p.hasBox = true
		get("mark", pl.MarkBox, &p.markBox)
	}
	for i, v := range pl.Parts {
		var c color.NRGBA
		get(fmt.Sprintf("part %d", i+1), v, &c)
		p.parts = append(p.parts, c)
	}
	if err == nil && len(p.parts) == 0 {
		p.parts = []color.NRGBA{p.figure}
	}
	return p, err
}

// role resolves a shape's colour; ok is false for "".
func (p palette) role(v string, current color.NRGBA) (color.NRGBA, bool, error) {
	switch v {
	case "":
		return color.NRGBA{}, false, nil
	case "ink":
		return p.ink, true, nil
	case "muted":
		return p.muted, true, nil
	case "page":
		return p.page, true, nil
	case "rule":
		return p.rule, true, nil
	case "figure":
		return p.figure, true, nil
	case "mark":
		return p.markBox, true, nil
	case "on-mark":
		return p.onMark, true, nil
	case "current":
		return current, true, nil
	}
	c, err := ParseColor(v)
	return c, err == nil, err
}

// fingerprint names everything about a theme that changes pixels, for the cache key.
func (t Theme) fingerprint() string {
	h := sha256.New()
	fmt.Fprintf(h, "%q|%+v|%+v|%+v|%+v|", t.Name, t.Palette, t.Mark, t.ChipIcon, t.Tracking)
	for _, f := range [][]byte{t.Fonts.Regular, t.Fonts.Medium, t.Fonts.Bold, t.Fonts.Mono, t.Fonts.Brand, t.Fonts.Headline, t.Fonts.Emphasis} {
		s := sha256.Sum256(f)
		h.Write(s[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}
