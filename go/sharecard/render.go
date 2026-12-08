// Package sharecard draws the share card of an app.
// The card shows one figure, its meaning, an optional bar with its parts, the app's mark and the link.
// The output is a PNG of 1200 by 630 (posts and link previews) or 1080 by 1080 (chats and stories).
// It runs in the app's Go server with embedded fonts. It needs no browser and no outside service.
//
// The layout comes from Tare's ShareCard.
// Each app gives its own words, colours, faces and mark through a Card and a Theme.
// A card shows a wallet address only if AllowAddress is set.
package sharecard

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"sync"
)

// Size is the shape of the image.
type Size string

const (
	Wide   Size = "wide"   // 1200 x 630, posts and the link preview (og:image)
	Square Size = "square" // 1080 x 1080, chats and stories
)

// ParseSize reads ?size=. "square" gives Square. All other values give Wide.
func ParseSize(s string) Size {
	if strings.EqualFold(strings.TrimSpace(s), "square") {
		return Square
	}
	return Wide
}

// Dims gives the size in pixels.
func (s Size) Dims() (w, h int) {
	if s == Square {
		return 1080, 1080
	}
	return 1200, 630
}

// Renderer draws the cards of one theme and keeps the results.
// It is safe for concurrent use.
type Renderer struct {
	theme                                   Theme
	pal                                     palette
	fp                                      string
	reg, med, bold, mono, brand, head, emph *face
	mu                                      sync.Mutex // font faces are not safe for concurrent drawing
	cache                                   *cache
}

// Options configure the cache of the renderer.
type Options struct {
	// Dir keeps rendered PNGs on disk under their content hash, for example $DATA_DIR/cards.
	// "" keeps them only in memory.
	Dir string
	// Entries is the number of images in memory. The default is 128.
	Entries int
}

// Version changes when a release draws the same card differently.
// Then the renderer draws cached images again.
const Version = "3"

// New checks the theme and returns its renderer.
// The colours must parse, and the fonts must load.
func New(t Theme, o Options) (*Renderer, error) {
	pal, err := t.colours()
	if err != nil {
		return nil, err
	}
	r := &Renderer{theme: t, pal: pal, fp: t.fingerprint()}
	fonts := []struct {
		dst  **face
		name string
		b    []byte
	}{
		{&r.reg, "regular", t.Fonts.Regular}, {&r.med, "medium", t.Fonts.Medium}, {&r.bold, "bold", t.Fonts.Bold},
		{&r.mono, "mono", t.Fonts.Mono}, {&r.brand, "brand", t.Fonts.Brand}, {&r.head, "headline", t.Fonts.Headline},
		{&r.emph, "emphasis", t.Fonts.Emphasis},
	}
	for _, f := range fonts {
		if f.b == nil && (f.name == "brand" || f.name == "headline" || f.name == "emphasis") {
			continue
		}
		if *f.dst, err = loadFace(f.name, f.b); err != nil {
			return nil, err
		}
	}
	if r.brand == nil {
		r.brand = r.bold
	}
	if r.head == nil {
		r.head = r.bold
	}
	if r.emph == nil {
		r.emph = r.brand
	}
	for i, s := range append(append([]Shape{}, t.Mark.Shapes...), t.ChipIcon...) {
		if _, err := parsePath(s.D, xform{scale: 1}); err != nil {
			return nil, fmt.Errorf("sharecard: theme %s, shape %d: %w", t.Name, i+1, err)
		}
	}
	r.cache = newCache(o.Dir, o.Entries)
	return r, nil
}

// Theme returns the renderer's theme.
func (r *Renderer) Theme() Theme { return r.theme }

// PNG returns the image of the card.
// It draws each different card and size one time, then serves it from the cache.
// It refuses a card that shows a wallet address without AllowAddress (ErrAddress).
func (r *Renderer) PNG(c Card, s Size) ([]byte, error) {
	b, _, err := r.png(c, s)
	return b, err
}

func (r *Renderer) png(c Card, s Size) ([]byte, string, error) {
	if err := c.check(); err != nil {
		return nil, "", err
	}
	key := r.Key(c, s)
	if b, ok := r.cache.get(key); ok {
		return b, key, nil
	}
	img, err := r.Image(c, s)
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, "", err
	}
	r.cache.put(key, buf.Bytes())
	return buf.Bytes(), key, nil
}

// Image draws the card without the cache.
func (r *Renderer) Image(c Card, s Size) (*image.RGBA, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.draw(c, s)
}

// geometry holds the measures of one size, from the ShareCard CSS (.sc-wide, .sc-square).
type geometry struct {
	padT, padX, padB                    float64
	kickerTop, kickerPx                 float64
	figPx, unitPx, heroGap              float64
	headPx, subPx                       float64
	column                              bool // the figure above its meaning
	barTop, barH, barBottom             float64
	legPx, notePx, legColGap, legRowGap float64
	legCols                             int
	legRules                            bool // square: one column with a rule under each row
	footPx                              float64
	footRule                            bool
	promiseBelow                        bool
}

var geo = map[Size]geometry{
	Wide: {padT: 56, padX: 64, padB: 44, kickerTop: 44, kickerPx: 22, figPx: 124, unitPx: 44, heroGap: 28, headPx: 36, subPx: 22,
		barTop: 36, barH: 28, barBottom: 24, legPx: 22, notePx: 18, legColGap: 56, legRowGap: 14, legCols: 2, footPx: 20, footRule: true},
	Square: {padT: 80, padX: 80, padB: 64, kickerTop: 64, kickerPx: 26, figPx: 168, unitPx: 56, heroGap: 16, headPx: 44, subPx: 26, column: true,
		barTop: 48, barH: 36, barBottom: 32, legPx: 26, notePx: 21, legCols: 1, legRules: true, footPx: 22, promiseBelow: true},
}

// lineH is the line height of each slot that has no line height of its own.
// It is 20 px, from Tare's --lh-body. The reference images use this value.
const lineH = 20

func (r *Renderer) st(f *face, px float64, c color.NRGBA) style {
	return style{face: f, px: px, colour: c, lineH: lineH}
}

func (r *Renderer) draw(c Card, s Size) (*image.RGBA, error) {
	if s != Wide && s != Square {
		return nil, fmt.Errorf("sharecard: unknown size %q", s)
	}
	switch c.Layout {
	case Cost:
	case Result:
		return r.drawResult(c, s)
	case Statement:
		return r.drawStatement(c, s)
	default:
		return nil, fmt.Errorf("sharecard: unknown layout %q", c.Layout)
	}
	g, p, t := geo[s], r.pal, r.theme
	W, H := s.Dims()
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	x0, x1 := g.padX, float64(W)-g.padX
	cw := x1 - x0
	bottom := r.header(img, c, g, W)

	// The kicker: who, when, how many.
	y := bottom
	if c.Kicker != "" {
		k := r.st(r.reg, g.kickerPx, p.muted)
		y += g.kickerTop
		k.draw(img, x0, y+k.baseline(), k.fit(c.Kicker, cw))
		y += k.line() + 4
	} else {
		y += g.kickerTop
	}

	// The hero: the figure and its unit, then its meaning and one line below it.
	fig := r.st(r.bold, g.figPx, p.figure)
	fig.lineH = g.figPx
	fig.track = t.Tracking.Figure * g.figPx
	unit := r.st(r.med, g.unitPx, p.muted)
	head := r.st(r.head, g.headPx, p.ink)
	head.lineH = g.headPx * 1.1
	head.track = t.Tracking.Headline * g.headPx
	sub := r.st(r.reg, g.subPx, p.muted)
	sub.lineH = g.subPx * 1.1
	figW := 0.0
	if c.Figure != "" {
		figW = fig.width(c.Figure)
		if c.Unit != "" {
			figW += 10 + unit.width(" "+c.Unit)
		}
	}
	whatW := math.Max(head.width(c.Headline), sub.width(c.Sub))
	stacked := g.column || c.Figure == "" || figW+g.heroGap+whatW > cw
	whatX, whatRoom := x0, cw
	if !stacked {
		whatX = x0 + figW + g.heroGap
		whatRoom = x1 - whatX
	}
	heads := head.wrap(c.Headline, whatRoom, 2)
	subs := sub.wrap(c.Sub, whatRoom, 2)
	whatH := float64(len(heads))*head.line() + float64(len(subs))*sub.line()
	if len(heads) > 0 && len(subs) > 0 {
		whatH += 6
	}
	figH := 0.0
	if c.Figure != "" {
		figH = fig.line()
	}
	drawWhat := func(top float64) {
		yy := top
		for _, l := range heads {
			head.draw(img, whatX, yy+head.baseline(), l)
			yy += head.line()
		}
		if len(heads) > 0 {
			yy += 6
		}
		for _, l := range subs {
			sub.draw(img, whatX, yy+sub.baseline(), l)
			yy += sub.line()
		}
	}
	drawFig := func(top float64) {
		base := top + fig.baseline()
		adv := fig.draw(img, x0, base, c.Figure)
		if c.Unit != "" {
			unit.draw(img, x0+adv+10, base, " "+c.Unit)
		}
	}
	if stacked {
		if c.Figure != "" {
			drawFig(y)
			y += figH
			if whatH > 0 {
				y += g.heroGap
			}
		}
		drawWhat(y)
		y += whatH
	} else {
		// Flex, align-items: baseline: the baseline of the figure aligns with the first baseline of the headline.
		figBase := fig.baseline()
		whatBase := head.baseline()
		if len(heads) == 0 {
			whatBase = sub.baseline()
		}
		line := math.Max(figBase, whatBase)
		drawFig(y + line - figBase)
		drawWhat(y + line - whatBase)
		y += math.Max(line-figBase+figH, line-whatBase+whatH)
	}

	// The foot is at the bottom: the link in mono, and the source on the right.
	footTop, _ := r.footTop(g, H)
	r.foot(img, c, g, x0, x1, H, 0)

	// The bar and its legend, between the hero and the foot.
	// Legend rows that do not fit are left out.
	total := 0.0
	for _, pa := range c.Parts {
		total += math.Max(0, pa.Weight)
	}
	if len(c.Parts) > 0 && total > 0 {
		y += g.barTop
		r.bar(img, c.Parts, total, x0, y, cw, g.barH)
		y += g.barH + g.barBottom
		r.legend(img, c.Parts, g, x0, y, cw, footTop)
	}
	return img, nil
}

// header paints the page, the band, the mark and the name.
// It paints the promise after a rule next to the name, or below the name.
// It paints the chip on the right and returns the y below these items.
func (r *Renderer) header(img *image.RGBA, c Card, g geometry, W int) float64 {
	p, t := r.pal, r.theme
	draw.Draw(img, img.Bounds(), image.NewUniform(p.page), image.Point{}, draw.Src)
	fill(img, [][]pt{{{0, 0}, {float64(W), 0}, {float64(W), 8}, {0, 8}}}, p.rule, false)

	x0, x1 := g.padX, float64(W)-g.padX
	cw := x1 - x0

	// The top: mark and name, then the promise after a rule, and the chip on the right.
	// On a square card, the promise has its own line.
	brand := r.st(r.brand, 30, p.ink)
	brand.track = t.Tracking.Brand * 30
	promise := r.st(r.reg, 22, p.muted)
	chip := r.st(r.reg, 18, p.muted)
	const markS, brandGap, topGap = 44.0, 12.0, 20.0
	nameW := brand.width(t.Name)
	brandW := markS + brandGap + nameW
	var chipW, chipH, chipTextW float64
	hasIcon := len(t.ChipIcon) > 0
	if c.Chip != "" {
		chipTextW = chip.width(c.Chip)
		chipW = 1 + 14 + chipTextW + 14 + 1
		if hasIcon {
			chipW += 16 + 8
		}
		chipH = 1 + 6 + chip.line() + 6 + 1
	}
	row1 := math.Max(markS, math.Max(brand.line(), chipH))
	promiseLines := []string(nil)
	if !g.promiseBelow {
		row1 = math.Max(row1, promise.line())
	}
	top := g.padT
	centre := func(h float64) float64 { return top + (row1-h)/2 }
	r.mark(img, x0, centre(markS), markS)
	brand.draw(img, x0+markS+brandGap, centre(brand.line())+brand.baseline(), t.Name)
	if c.Chip != "" {
		cx, cy := x1-chipW, centre(chipH)
		strokeRect(img, cx, cy, chipW, chipH, chipH/2, p.border)
		tx := cx + 1 + 14
		if hasIcon {
			r.shapes(img, t.ChipIcon, 24, tx, cy+(chipH-16)/2, 16, p.muted, 1.75)
			tx += 16 + 8
		}
		chip.draw(img, tx, cy+1+6+chip.baseline(), c.Chip)
	}
	bottom := top + row1
	if c.Promise != "" {
		if g.promiseBelow {
			promiseLines = promise.wrap(c.Promise, cw, 2)
			y := bottom + 12
			for _, l := range promiseLines {
				promise.draw(img, x0, y+promise.baseline(), l)
				y += promise.line()
			}
			bottom = y
		} else {
			px := x0 + brandW + topGap
			room := x1 - px - 20
			if c.Chip != "" {
				room -= chipW + topGap
			}
			line := promise.fit(c.Promise, room)
			py := centre(promise.line())
			fill(img, [][]pt{{{px, py}, {px + 1, py}, {px + 1, py + promise.line()}, {px, py + promise.line()}}}, p.border, false)
			promise.draw(img, px+20, py+promise.baseline(), line)
		}
	}
	return bottom
}

// footTop returns the position of the foot rule and the line height of the foot.
func (r *Renderer) footTop(g geometry, H int) (top, line float64) {
	link := r.st(r.mono, g.footPx, r.pal.ink)
	src := r.st(r.reg, g.footPx, r.pal.muted)
	line = math.Max(link.line(), src.line())
	top = float64(H) - g.padB - line - 20
	if g.footRule {
		top--
	}
	return top, line
}

// foot draws the rule, the link in mono on the left, and the source on the right.
// It moves them down by shift.
func (r *Renderer) foot(img *image.RGBA, c Card, g geometry, x0, x1 float64, H int, shift float64) {
	p := r.pal
	link := r.st(r.mono, g.footPx, p.ink)
	src := r.st(r.reg, g.footPx, p.muted)
	top, line := r.footTop(g, H)
	top += shift
	if c.Link == "" && c.Source == "" {
		return
	}
	if g.footRule {
		fill(img, [][]pt{{{x0, top}, {x1, top}, {x1, top + 1}, {x0, top + 1}}}, p.hairline, false)
	}
	base := float64(H) - g.padB - line + math.Max(link.baseline(), src.baseline()) + shift
	sw := src.width(c.Source)
	if c.Source != "" {
		src.draw(img, x1-sw, base, c.Source)
	}
	if c.Link != "" {
		room := x1 - x0
		if c.Source != "" {
			room -= sw + 24
		}
		link.draw(img, x0, base, link.fit(c.Link, room))
	}
}

func (r *Renderer) tone(pa Part, i int) color.NRGBA {
	k := i
	if pa.Tone > 0 {
		k = pa.Tone - 1
	}
	return r.pal.parts[k%len(r.pal.parts)]
}

// bar is a fully rounded track with the parts in it. There are 2 px of card between the parts.
func (r *Renderer) bar(img *image.RGBA, parts []Part, total, x, y, w, h float64) {
	clip := mask([][]pt{roundRect(x, y, w, h, h/2)}, img.Bounds(), false)
	at := x
	for i, pa := range parts {
		pw := w * math.Max(0, pa.Weight) / total
		end := at + pw
		if i < len(parts)-1 {
			end -= 2
		}
		if end > at {
			seg := image.Rect(int(math.Round(at)), int(math.Floor(y)), int(math.Round(end)), int(math.Ceil(y+h)))
			draw.DrawMask(img, seg, image.NewUniform(r.tone(pa, i)), image.Point{}, clip, seg.Min, draw.Over)
		}
		at += pw
	}
}

func (r *Renderer) legend(img *image.RGBA, parts []Part, g geometry, x, y, w, limit float64) {
	p := r.pal
	name := r.st(r.reg, g.legPx, p.ink)
	name.lineH = g.legPx * 1.25
	note := r.st(r.reg, g.notePx, p.muted)
	note.lineH = g.notePx * 1.25
	val := r.st(r.bold, g.legPx, p.ink)
	val.lineH = name.lineH
	unit := r.st(r.med, g.legPx, p.muted)
	unit.lineH = name.lineH
	colW := (w - g.legColGap*float64(g.legCols-1)) / float64(g.legCols)
	const sw, gap = 16.0, 14.0
	type item struct {
		names, notes []string
		h            float64
	}
	items := make([]item, len(parts))
	for i, pa := range parts {
		vw := val.width(pa.Value)
		if pa.Unit != "" {
			vw += unit.width(" " + pa.Unit)
		}
		room := colW - sw - gap - gap - vw
		it := item{names: name.wrap(pa.Name, room, 2)}
		if pa.Note != "" {
			it.notes = note.wrap(pa.Note, room, 1)
		}
		it.h = float64(len(it.names))*name.line() + float64(len(it.notes))*note.line()
		items[i] = it
	}
	for row := 0; row*g.legCols < len(parts); row++ {
		rowH := 0.0
		for col := 0; col < g.legCols && row*g.legCols+col < len(parts); col++ {
			rowH = math.Max(rowH, items[row*g.legCols+col].h)
		}
		pad := 0.0
		if g.legRules {
			pad = 14
		}
		if y+pad+rowH+pad > limit {
			return
		}
		for col := 0; col < g.legCols && row*g.legCols+col < len(parts); col++ {
			i := row*g.legCols + col
			pa, it := parts[i], items[i]
			cx := x + float64(col)*(colW+g.legColGap)
			base := y + pad + name.baseline()
			fill(img, [][]pt{roundRect(cx, base-sw+1, sw, sw, 4)}, r.tone(pa, i), false)
			ty := y + pad
			for _, l := range it.names {
				name.draw(img, cx+sw+gap, ty+name.baseline(), l)
				ty += name.line()
			}
			for _, l := range it.notes {
				note.draw(img, cx+sw+gap, ty+note.baseline(), l)
				ty += note.line()
			}
			vx := cx + colW
			if pa.Unit != "" {
				uw := unit.width(" " + pa.Unit)
				unit.draw(img, vx-uw, base, " "+pa.Unit)
				vx -= uw
			}
			val.draw(img, vx-val.width(pa.Value), base, pa.Value)
		}
		y += pad + rowH + pad
		if g.legRules {
			fill(img, [][]pt{{{x, y}, {x + w, y}, {x + w, y + 1}, {x, y + 1}}}, p.hairline, false)
			y++
		} else {
			y += g.legRowGap
		}
	}
}

// mark draws the theme's mark in a square of side s at (x, y).
func (r *Renderer) mark(img *image.RGBA, x, y, s float64) {
	m := r.theme.Mark
	if r.pal.hasBox {
		fill(img, [][]pt{roundRect(x, y, s, s, m.Radius*s)}, r.pal.markBox, false)
	}
	inner := s * (1 - 2*m.Inset)
	r.shapes(img, m.Shapes, m.ViewBox, x+s*m.Inset, y+s*m.Inset, inner, r.pal.onMark, 0)
}

// shapes draws paths from a vb-unit box into a square of side s.
// If width is set, it replaces the stroke width of each shape.
func (r *Renderer) shapes(img *image.RGBA, shapes []Shape, vb, x, y, s float64, current color.NRGBA, width float64) {
	t := xform{scale: s / vb, off: pt{x, y}}
	for _, sh := range shapes {
		subs, err := parsePath(sh.D, t)
		if err != nil {
			continue // checked in New
		}
		if c, ok, _ := r.pal.role(sh.Fill, current); ok {
			var polys [][]pt
			for _, sp := range subs {
				polys = append(polys, sp.pts)
			}
			fill(img, polys, c, false)
		}
		if c, ok, _ := r.pal.role(sh.Stroke, current); ok {
			w := sh.Width
			if width > 0 {
				w = width
			}
			if w == 0 {
				w = 1
			}
			cp, jn := sh.Cap, sh.Join
			if cp == "" {
				cp = CapButt
			}
			if jn == "" {
				jn = JoinMiter
			}
			var polys [][]pt
			for _, sp := range subs {
				polys = append(polys, strokePolys(sp, w*t.scale, cp, jn)...)
			}
			fill(img, polys, c, true)
		}
	}
}

// strokeRect draws a 1 px rounded outline inside the box.
func strokeRect(img *image.RGBA, x, y, w, h, rad float64, c color.NRGBA) {
	outer := roundRect(x, y, w, h, rad)
	inner := roundRect(x+1, y+1, w-2, h-2, rad-1)
	for i, j := 0, len(inner)-1; i < j; i, j = i+1, j-1 {
		inner[i], inner[j] = inner[j], inner[i]
	}
	fill(img, [][]pt{outer, inner}, c, false)
}
