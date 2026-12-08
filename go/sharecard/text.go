package sharecard

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// face is one font file. It makes a face for each size when necessary and keeps it.
type face struct {
	f     *opentype.Font
	mu    sync.Mutex
	sizes map[float64]font.Face
}

func loadFace(name string, b []byte) (*face, error) {
	if len(b) == 0 {
		return nil, fmt.Errorf("sharecard: font %s is missing", name)
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("sharecard: font %s: %w", name, err)
	}
	return &face{f: f, sizes: map[float64]font.Face{}}, nil
}

func (f *face) at(px float64) font.Face {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ff, ok := f.sizes[px]; ok {
		return ff
	}
	ff, err := opentype.NewFace(f.f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err) // fails only for a size of zero or less, and the layout never uses such a size
	}
	f.sizes[px] = ff
	return ff
}

// style is a face at a size, with letter spacing (px) and a colour.
type style struct {
	face   *face
	px     float64
	track  float64
	colour color.NRGBA
	lineH  float64 // CSS line-height in px; 0 means "normal" (the font's own line spacing)
}

func (s style) ff() font.Face { return s.face.at(s.px) }

func fromFixed(x fixed.Int26_6) float64 { return float64(x) / 64 }

// metrics: ascent, descent and the "normal" line height, in px.
func (s style) metrics() (asc, desc, normal float64) {
	m := s.ff().Metrics()
	return fromFixed(m.Ascent), fromFixed(m.Descent), fromFixed(m.Height)
}

// line is the CSS line box height.
func (s style) line() float64 {
	if s.lineH > 0 {
		return s.lineH
	}
	_, _, n := s.metrics()
	return n
}

// baseline is the distance from the top of a line box to the baseline.
// It is the half-leading plus the ascent.
func (s style) baseline() float64 {
	asc, desc, _ := s.metrics()
	return (s.line()-(asc+desc))/2 + asc
}

// fallback is plain text for characters that a theme's font may not have.
var fallback = map[rune]string{'→': "->", '←': "<-", '−': "-", '×': "x", '…': "...", '≈': "~"}

// glyphs replaces each character the font does not have with its plain form from fallback.
// The font leaves a blank space for a missing character, so "cost → worth" would read "cost   worth".
func (s style) glyphs(text string) string {
	ff := s.ff()
	var b strings.Builder
	for _, r := range text {
		if _, ok := ff.GlyphAdvance(r); !ok {
			if f, has := fallback[r]; has {
				b.WriteString(f)
				continue
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// width measures the advance of a string in px.
func (s style) width(text string) float64 {
	text = s.glyphs(text)
	ff := s.ff()
	w := 0.0
	prev := rune(-1)
	for _, r := range text {
		if prev >= 0 {
			w += fromFixed(ff.Kern(prev, r))
		}
		a, _ := ff.GlyphAdvance(r)
		w += fromFixed(a) + s.track
		prev = r
	}
	if text != "" {
		w -= s.track // letter spacing is only between letters
	}
	return w
}

// draw paints text with its baseline at (x, y) and returns the advance.
func (s style) draw(dst draw.Image, x, y float64, text string) float64 {
	text = s.glyphs(text)
	ff := s.ff()
	src := image.NewUniform(s.colour)
	start := x
	prev := rune(-1)
	for _, r := range text {
		if prev >= 0 {
			x += fromFixed(ff.Kern(prev, r))
		}
		dot := fixed.Point26_6{X: fixed.Int26_6(math.Round(x * 64)), Y: fixed.Int26_6(math.Round(y * 64))}
		dr, m, mp, adv, ok := ff.Glyph(dot, r)
		if ok && !dr.Empty() {
			draw.DrawMask(dst, dr, src, image.Point{}, m, mp, draw.Over)
		}
		x += fromFixed(adv) + s.track
		prev = r
	}
	return x - start
}

// wrap breaks text at spaces into lines that are not wider than w.
// It cuts a word that is longer than a line, with an ellipsis.
// It makes max lines or fewer. 0 means no limit.
// If words remain, the last line ends with an ellipsis.
func (s style) wrap(text string, w float64, max int) []string {
	words := strings.Fields(text)
	var lines []string
	cur := ""
	for i := 0; i < len(words); i++ {
		next := words[i]
		if cur != "" {
			next = cur + " " + words[i]
		}
		if s.width(next) <= w {
			cur = next
			continue
		}
		if cur == "" { // one word wider than the line
			lines = append(lines, s.fit(words[i], w))
			continue
		}
		lines = append(lines, cur)
		cur = ""
		i--
		if max > 0 && len(lines) == max {
			break
		}
	}
	if cur != "" && (max == 0 || len(lines) < max) {
		lines = append(lines, cur)
		cur = ""
	}
	if max > 0 && len(lines) > max {
		lines = lines[:max]
	}
	used := 0
	for _, l := range lines {
		used += len(strings.Fields(l))
	}
	if used < len(words) && len(lines) > 0 {
		last := lines[len(lines)-1]
		lines[len(lines)-1] = s.fit(last+" "+strings.Join(words[used:], " "), w)
	}
	return lines
}

// fit cuts a single line to width w. If it cuts, the line ends with an ellipsis.
func (s style) fit(text string, w float64) string {
	if s.width(text) <= w {
		return text
	}
	for text != "" {
		_, n := utf8.DecodeLastRuneInString(text)
		text = strings.TrimRight(text[:len(text)-n], " ,.;:·–—")
		if s.width(text+"…") <= w {
			return text + "…"
		}
	}
	return "…"
}
