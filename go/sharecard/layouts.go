package sharecard

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"regexp"
	"strings"
)

// Lucide glyphs for cards (24-unit box, stroked).
var (
	glyphUp     = []Shape{{D: "M16 7h6v6", Stroke: "current"}, {D: "m22 7-8.5 8.5-5-5L2 17", Stroke: "current"}}
	glyphDown   = []Shape{{D: "M16 17h6v-6", Stroke: "current"}, {D: "m22 17-8.5-8.5-5 5L2 7", Stroke: "current"}}
	glyphDashed = []Shape{
		{D: "M5 3a2 2 0 0 0-2 2", Stroke: "current"}, {D: "M19 3a2 2 0 0 1 2 2", Stroke: "current"},
		{D: "M21 19a2 2 0 0 1-2 2", Stroke: "current"}, {D: "M5 21a2 2 0 0 1-2-2", Stroke: "current"},
		{D: "M9 3h1", Stroke: "current"}, {D: "M9 21h1", Stroke: "current"}, {D: "M14 3h1", Stroke: "current"},
		{D: "M14 21h1", Stroke: "current"}, {D: "M3 9v1", Stroke: "current"}, {D: "M21 9v1", Stroke: "current"},
		{D: "M3 14v1", Stroke: "current"}, {D: "M21 14v1", Stroke: "current"},
	}
)

func init() {
	for _, set := range [][]Shape{glyphUp, glyphDown, glyphDashed} {
		for i := range set {
			set[i].Cap, set[i].Join = CapRound, JoinRound
		}
	}
}

func trendGlyph(t string) []Shape {
	switch t {
	case "up":
		return glyphUp
	case "down":
		return glyphDown
	}
	return nil
}

// glyph draws a Lucide glyph in a square of side s. The stroke is 1.75 in the 24-unit box.
func (r *Renderer) glyph(img *image.RGBA, shapes []Shape, x, y, s float64, c color.NRGBA) {
	r.shapes(img, shapes, 24, x, y, s, c, 1.75)
}

// ---- Result: Tare's review card ----

type resultGeometry struct {
	kTop, kBottom                       float64
	icon, figPx, unitPx, figGap, resGap float64
	column                              bool // square: the sentence under the figure
	colGap                              float64
	headPx, subPx, sGap                 float64
	sumTop, sumPx                       float64
	barTop, barH, barGap, barBottom     float64
	legPx, legGap                       float64
	wentTop, wentHPx, wentListTop       float64
	wentPx, wentGap, wentIcon           float64
}

var resultGeo = map[Size]resultGeometry{
	Wide: {kTop: 36, kBottom: 10, icon: 56, figPx: 96, unitPx: 40, figGap: 14, resGap: 36, headPx: 26, subPx: 22, sGap: 6, sumTop: 14, sumPx: 19,
		barTop: 28, barH: 24, barGap: 4, barBottom: 12, legPx: 22, legGap: 40, wentTop: 26, wentHPx: 18, wentListTop: 6, wentPx: 22, wentGap: 6, wentIcon: 20},
	Square: {kTop: 56, kBottom: 10, icon: 72, figPx: 132, unitPx: 52, figGap: 14, column: true, colGap: 20, headPx: 34, subPx: 28, sGap: 6, sumTop: 18, sumPx: 24,
		barTop: 44, barH: 32, barGap: 4, barBottom: 16, legPx: 26, legGap: 40, wentTop: 44, wentHPx: 22, wentListTop: 12, wentPx: 26, wentGap: 12, wentIcon: 24},
}

func (r *Renderer) drawResult(c Card, s Size) (*image.RGBA, error) {
	g, rg, p, t := geo[s], resultGeo[s], r.pal, r.theme
	W, H := s.Dims()
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	x0, x1 := g.padX, float64(W)-g.padX
	cw := x1 - x0
	y := r.header(img, c, g, W)

	// The kicker.
	y += rg.kTop
	if c.Kicker != "" {
		k := r.st(r.reg, g.kickerPx, p.muted)
		k.draw(img, x0, y+k.baseline(), k.fit(c.Kicker, cw))
		y += k.line()
	}
	y += rg.kBottom

	// The result: the glyph, the figure in words and its unit, centred in one row.
	// The sentence and the split go next to it (wide) or below it (square).
	// Each block is centred on the other.
	fig := r.st(r.bold, rg.figPx, p.ink)
	fig.lineH = rg.figPx
	fig.track = t.Tracking.Figure * rg.figPx
	unit := r.st(r.med, rg.unitPx, p.muted)
	unit.lineH = rg.unitPx
	icon := trendGlyph(c.Trend)
	figW := fig.width(c.Figure)
	if icon != nil {
		figW += rg.icon + rg.figGap
	}
	if c.Unit != "" {
		figW += rg.figGap + unit.width(c.Unit) // HTML drops the leading space of a flex item
	}
	rowH := math.Max(rg.figPx, rg.unitPx)
	if icon != nil {
		rowH = math.Max(rowH, rg.icon)
	}
	head := r.st(r.bold, rg.headPx, p.ink)
	head.lineH = rg.headPx * 1.25
	sub := r.st(r.reg, rg.subPx, p.muted)
	sub.lineH = rg.subPx * 1.25
	sx, room := x0+figW+rg.resGap, x1-(x0+figW+rg.resGap)
	if rg.column {
		sx, room = x0, cw
	}
	heads, subs := head.wrap(c.Headline, room, 3), sub.wrap(c.Sub, room, 3)
	sH := float64(len(heads))*head.line() + float64(len(subs))*sub.line()
	if len(heads) > 0 && len(subs) > 0 {
		sH += rg.sGap
	}
	drawFig := func(top float64) {
		x := x0
		if icon != nil {
			r.glyph(img, icon, x, top+(rowH-rg.icon)/2, rg.icon, p.muted)
			x += rg.icon + rg.figGap
		}
		x += fig.draw(img, x, top+(rowH-fig.line())/2+fig.baseline(), c.Figure)
		if c.Unit != "" {
			unit.draw(img, x+rg.figGap, top+(rowH-unit.line())/2+unit.baseline(), c.Unit)
		}
	}
	drawS := func(top float64) {
		for _, l := range heads {
			head.draw(img, sx, top+head.baseline(), l)
			top += head.line()
		}
		if len(heads) > 0 && len(subs) > 0 {
			top += rg.sGap
		}
		for _, l := range subs {
			sub.draw(img, sx, top+sub.baseline(), l)
			top += sub.line()
		}
	}
	if rg.column {
		drawFig(y)
		y += rowH
		if sH > 0 {
			y += rg.colGap
			drawS(y)
			y += sH
		}
	} else {
		h := math.Max(rowH, sH)
		drawFig(y + (h-rowH)/2)
		drawS(y + (h-sH)/2)
		y += h
	}

	// The sum line: one line of small type under the figure, cut to the width of the card.
	if c.SumLine != "" {
		sum := r.st(r.reg, rg.sumPx, p.muted)
		y += rg.sumTop
		sum.draw(img, x0, y+sum.baseline(), sum.fit(strings.Join(strings.Fields(c.SumLine), " "), cw))
		y += sum.line()
	}

	// The bar and its legend in one line. The parts are 4 px apart in a fully rounded track.
	total := 0.0
	for _, pa := range c.Parts {
		total += math.Max(0, pa.Weight)
	}
	if len(c.Parts) > 0 && total > 0 {
		y += rg.barTop
		clip := mask([][]pt{roundRect(x0, y, cw, rg.barH, rg.barH/2)}, img.Bounds(), false)
		n := float64(len(c.Parts) - 1)
		at, usable := x0, cw-rg.barGap*n
		for i, pa := range c.Parts {
			pw := usable * math.Max(0, pa.Weight) / total
			if pw > 0 {
				seg := image.Rect(int(math.Round(at)), int(math.Floor(y)), int(math.Round(at+pw)), int(math.Ceil(y+rg.barH)))
				draw.DrawMask(img, seg, image.NewUniform(r.partColour(pa, i)), image.Point{}, clip, seg.Min, draw.Over)
			}
			at += pw + rg.barGap
		}
		y += rg.barH + rg.barBottom
		name := r.st(r.reg, rg.legPx, p.muted)
		val := r.st(r.bold, rg.legPx, p.ink)
		const sw, gap = 16.0, 12.0
		x := x0
		for i, pa := range c.Parts {
			v := strings.TrimSpace(pa.Value + " " + pa.Unit)
			w := sw + gap + name.width(pa.Name) + gap + val.width(v)
			if x > x0 && x+w > x1 { // start a new line when the row is full
				x = x0
				y += name.line() + 6
			}
			fill(img, [][]pt{roundRect(x, y+(name.line()-sw)/2, sw, sw, 4)}, r.partColour(pa, i), false)
			nx := x + sw + gap
			nx += name.draw(img, nx, y+name.baseline(), name.fit(pa.Name, x1-nx-gap-val.width(v)))
			val.draw(img, nx+gap, y+val.baseline(), v)
			x += w + rg.legGap
		}
		y += name.line()
	}

	// Where it went: a title, then one row for each finding, with its trend glyph.
	// The foot moves down to make space, but it always keeps 20 px below it.
	// A row that goes past that limit is left out.
	natural, footLine := r.footTop(g, H)
	limit := float64(H) - 20 - footLine - 20 - 1 // the lowest position of the foot rule
	if f := c.Findings; f != nil && (f.Title != "" || len(f.Items) > 0 || f.Empty != "") {
		title := r.st(r.bold, rg.wentHPx, p.muted)
		row := r.st(r.reg, rg.wentPx, p.ink)
		row.lineH = rg.wentPx * 1.3
		lead := r.st(r.bold, rg.wentPx, p.ink)
		lead.lineH = row.lineH
		if y+rg.wentTop+title.line()+rg.wentListTop+row.line() <= limit {
			y += rg.wentTop
			if f.Title != "" {
				title.draw(img, x0, y+title.baseline(), title.fit(f.Title, cw))
				y += title.line()
			}
			y += rg.wentListTop
			const gap = 12.0
			tx := x0 + rg.wentIcon + gap
			if len(f.Items) == 0 && f.Empty != "" {
				r.glyph(img, glyphDashed, x0, y+(row.line()-rg.wentIcon)/2, rg.wentIcon, p.muted)
				muted := row
				muted.colour = p.muted
				muted.draw(img, tx, y+row.baseline(), muted.fit(f.Empty, x1-tx))
				y += row.line()
			}
			for i, it := range f.Items {
				if i > 0 && y+rg.wentGap+row.line() > limit {
					break
				}
				if i > 0 {
					y += rg.wentGap
				}
				if g := trendGlyph(it.Trend); g != nil {
					r.glyph(img, g, x0, y+(row.line()-rg.wentIcon)/2, rg.wentIcon, p.muted)
				}
				x := tx + lead.draw(img, tx, y+lead.baseline(), lead.fit(it.Lead, x1-tx))
				if it.Text != "" && x < x1 {
					row.draw(img, x, y+row.baseline(), row.fit(": "+it.Text, x1-x))
				}
				y += row.line()
			}
		}
	}
	r.foot(img, c, g, x0, x1, H, math.Max(0, math.Min(y, limit)-natural))
	return img, nil
}

func (r *Renderer) partColour(pa Part, i int) color.NRGBA {
	if pa.Ink {
		return r.pal.ink
	}
	return r.tone(pa, i)
}

// ---- Statement: Reckoner's card ----

type statementGeometry struct {
	padT, padX, padB              float64
	markS, namePx, tagPx, tagGap  float64
	whatTop, whatPx, whatLH       float64
	bigTop, bigPx, bigLH, bigMaxW float64
	bigLines                      int
	baseTop, basePx, baseLH       float64
	vizH, footMargin, footPad     float64
	footPx, footLH                float64
	labelCol, rowStep, labelPx    float64
}

var statementGeo = map[Size]statementGeometry{
	Wide: {padT: 48, padX: 64, padB: 40, markS: 40, namePx: 26, tagPx: 20, tagGap: 20, whatTop: 28, whatPx: 25, whatLH: 32,
		bigTop: 10, bigPx: 54, bigLH: 62, bigMaxW: 980, bigLines: 3, baseTop: 16, basePx: 22, baseLH: 30,
		vizH: 120, footMargin: 18, footPad: 18, footPx: 19, footLH: 26, labelCol: 300, rowStep: 48, labelPx: 20},
	// The wide card: larger parts, with space for a taller chart.
	Square: {padT: 80, padX: 80, padB: 64, markS: 48, namePx: 32, tagPx: 24, tagGap: 22, whatTop: 56, whatPx: 30, whatLH: 38,
		bigTop: 16, bigPx: 68, bigLH: 78, bigMaxW: 920, bigLines: 5, baseTop: 24, basePx: 28, baseLH: 38,
		vizH: 220, footMargin: 24, footPad: 22, footPx: 22, footLH: 30, labelCol: 280, rowStep: 64, labelPx: 24},
}

func (r *Renderer) drawStatement(c Card, s Size) (*image.RGBA, error) {
	sg, p, t := statementGeo[s], r.pal, r.theme
	W, H := s.Dims()
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(img, img.Bounds(), image.NewUniform(p.page), image.Point{}, draw.Src)
	x0, x1 := sg.padX, float64(W)-sg.padX
	cw := x1 - x0

	// The brand row: mark, name, then the promise (align-items: center, line-height 1).
	name := r.st(r.brand, sg.namePx, p.ink)
	name.lineH = sg.namePx
	name.track = t.Tracking.Brand * sg.namePx
	tag := r.st(r.reg, sg.tagPx, p.muted)
	tag.lineH = sg.tagPx
	y := sg.padT
	r.mark(img, x0, y, sg.markS)
	nx := x0 + sg.markS + 12
	nw := name.draw(img, nx, y+(sg.markS-name.line())/2+name.baseline(), t.Name)
	if c.Promise != "" {
		tx := nx + nw + sg.tagGap
		tag.draw(img, tx, y+(sg.markS-tag.line())/2+tag.baseline(), tag.fit(c.Promise, x1-tx))
	}
	y += sg.markS

	// The topic, the sentence with its emphasis, and the base line.
	if c.Kicker != "" {
		what := r.st(r.med, sg.whatPx, p.muted)
		what.lineH = sg.whatLH
		y += sg.whatTop
		what.draw(img, x0, y+what.baseline(), what.fit(c.Kicker, cw))
		y += what.line()
	}
	big := r.st(r.head, sg.bigPx, p.ink)
	big.lineH = sg.bigLH
	big.track = t.Tracking.Headline * sg.bigPx
	em := big
	em.face = r.emph
	if c.Trend == "down" {
		em.colour = p.figure
	}
	if c.Headline != "" {
		y += sg.bigTop
		for _, line := range richWrap(c.Headline, c.Emphasis, big, em, math.Min(sg.bigMaxW, cw), sg.bigLines) {
			x := x0
			for _, ru := range line {
				x += ru.st.draw(img, x, y+big.baseline(), ru.text)
			}
			y += big.line()
		}
	}
	if c.Sub != "" {
		base := r.st(r.reg, sg.basePx, p.muted)
		base.lineH = sg.baseLH
		y += sg.baseTop
		for _, l := range base.wrap(c.Sub, cw, 2) {
			base.draw(img, x0, y+base.baseline(), l)
			y += base.line()
		}
	}

	// From the bottom: the foot, then the chart on top of it.
	// The foot has a 2 px rule, the source on the left and the chip on the right.
	foot := r.st(r.reg, sg.footPx, p.muted)
	foot.lineH = sg.footLH
	fy := float64(H) - sg.padB - sg.footLH
	if c.Source != "" || c.Chip != "" || c.Link != "" {
		ry := fy - sg.footPad - 2
		fill(img, [][]pt{{{x0, ry}, {x1, ry}, {x1, ry + 2}, {x0, ry + 2}}}, p.hairline, false)
		right := c.Chip
		rw := foot.width(right)
		if right != "" {
			foot.draw(img, x1-rw, fy+foot.baseline(), right)
		}
		left := strings.TrimSpace(strings.Join(nonEmpty(c.Source, c.Link), " · "))
		foot.draw(img, x0, fy+foot.baseline(), foot.fit(left, cw-rw-24))
		fy = ry - sg.footMargin
	}
	// The note of the person who shares, above the source line.
	// It shows their words in quotes, in the base size, in ink, next to a rule.
	// Thus it looks like a quotation and not like the app's sentence.
	if note := strings.Join(strings.Fields(c.Note), " "); note != "" {
		ns := r.st(r.reg, sg.basePx, p.ink)
		ns.lineH = sg.baseLH
		indent := math.Round(sg.basePx * 0.8)
		lines := ns.wrap("“"+note+"”", cw-indent, 2)
		top := fy - ns.line()*float64(len(lines))
		fill(img, [][]pt{{{x0, top + 3}, {x0 + 3, top + 3}, {x0 + 3, fy - 3}, {x0, fy - 3}}}, p.border, false)
		for i, l := range lines {
			ns.draw(img, x0+indent, top+ns.line()*float64(i)+ns.baseline(), l)
		}
		fy = top - sg.footMargin
	}
	if ch := c.Chart; ch != nil {
		vizH := sg.vizH
		if ch.Kind == RangesChart && len(ch.Rows) > 2 {
			vizH += sg.rowStep * float64(len(ch.Rows)-2)
		}
		top := math.Max(y+16, fy-vizH)
		if fy-top >= sg.vizH*0.6 { // not sufficient space for a readable chart: leave it out
			r.chart(img, ch, sg, x0, top, cw, fy-top)
		}
	}
	return img, nil
}

func nonEmpty(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

// richRun is a piece of a line in one style.
type richRun struct {
	text string
	st   style
}

var spaceRun = regexp.MustCompile(`\s+`)

// richWrap breaks text into lines that are not wider than w.
// It draws the first occurrence of emph in the emphasis style.
// It breaks only at spaces, so "12%" next to the emphasis stays on the same line.
func richWrap(text, emph string, plain, strong style, w float64, max int) [][]richRun {
	type tok struct {
		text  string
		st    style
		space bool // a space before it
	}
	var toks []tok
	cut := []int{0, len(text)}
	if i := strings.Index(text, emph); emph != "" && i >= 0 {
		cut = []int{0, i, i + len(emph), len(text)}
	}
	for k := 0; k+1 < len(cut); k++ {
		piece := text[cut[k]:cut[k+1]]
		st := plain
		if len(cut) == 4 && k == 1 {
			st = strong
		}
		words := spaceRun.Split(piece, -1)
		for j, wd := range words {
			if wd == "" {
				continue
			}
			sp := j > 0 || (cut[k] > 0 && strings.ContainsAny(text[cut[k]-1:cut[k]], " \t\n"))
			toks = append(toks, tok{wd, st, sp && len(toks) > 0})
		}
	}
	// groups: tokens without a space between them stay on one line
	type group struct {
		runs []richRun
		w    float64
	}
	var groups []group
	for _, tk := range toks {
		if tk.space || len(groups) == 0 {
			groups = append(groups, group{})
		}
		g := &groups[len(groups)-1]
		g.runs = append(g.runs, richRun{tk.text, tk.st})
		g.w += tk.st.width(tk.text)
	}
	spaceW := plain.width(" ") + plain.track
	var lines [][]richRun
	var cur []richRun
	curW := 0.0
	for gi, g := range groups {
		add := g.w
		if len(cur) > 0 {
			add += spaceW
		}
		if len(cur) > 0 && curW+add > w {
			if max > 0 && len(lines) == max-1 { // the last line: cut the remaining text with an ellipsis
				rest := ""
				for _, gg := range groups[gi:] {
					for _, ru := range gg.runs {
						rest += ru.text
					}
					rest += " "
				}
				cur = append(cur, richRun{" " + plain.fit(strings.TrimSpace(rest), math.Max(0, w-curW-spaceW)), plain})
				lines = append(lines, cur)
				return lines
			}
			lines = append(lines, cur)
			cur, curW, add = nil, 0, g.w
		}
		if len(cur) > 0 {
			cur = append(cur, richRun{" ", g.runs[0].st})
			if g.runs[0].st != cur[len(cur)-2].st { // a space between two styles uses the plain style
				cur[len(cur)-1].st = plain
			}
		}
		cur = append(cur, g.runs...)
		curW += add
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}

// chart draws the chart of a Statement in the box (x, y, w, h).
func (r *Renderer) chart(img *image.RGBA, ch *Chart, sg statementGeometry, x, y, w, h float64) {
	p := r.pal
	lab := r.st(r.med, sg.labelPx, p.muted)
	small := r.st(r.med, sg.labelPx-2, p.muted)
	switch ch.Kind {
	case RangesChart:
		lo, hi := ch.Min, ch.Max
		if lo == 0 && hi == 0 {
			lo, hi = 0, 0
			for _, rw := range ch.Rows {
				lo, hi = math.Min(lo, math.Min(rw.Lo, rw.Value)), math.Max(hi, math.Max(rw.Hi, rw.Value))
			}
			pad := (hi - lo) * 0.15
			if pad == 0 {
				pad = 0.05
			}
			lo, hi = lo-pad, hi+pad
		}
		track := w - sg.labelCol - 20
		fx := func(v float64) float64 {
			v = math.Max(lo, math.Min(hi, v))
			return x + sg.labelCol + (v-lo)/(hi-lo)*track
		}
		last := y + 30 + sg.rowStep*float64(len(ch.Rows)-1)
		if lo <= 0 && hi >= 0 {
			zx := fx(0)
			dashed(img, zx, y+10, zx, last+22, 2, 6, 5, p.border)
			if ch.Zero != "" {
				small.draw(img, zx-small.width(ch.Zero)/2, last+40, ch.Zero)
			}
		}
		for i, rw := range ch.Rows {
			ry := y + 30 + sg.rowStep*float64(i)
			lab.draw(img, x, ry+7, lab.fit(rw.Label, sg.labelCol-24))
			stroke(img, []pt{{fx(rw.Lo), ry}, {fx(rw.Hi), ry}}, 4, CapRound, JoinRound, p.ink)
			c := pt{fx(rw.Value), ry}
			fill(img, [][]pt{circle(c, 10.5)}, p.ink, false)
			if rw.Hollow {
				fill(img, [][]pt{circle(c, 7.5)}, p.page, false)
			}
		}
	case LineChart:
		if len(ch.Points) == 0 {
			return
		}
		lo, hi := -0.05, 0.05
		for _, v := range ch.Points {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		// Span, if longer than the points, sets the steps across the width.
		// The line starts at the left, and the remaining width stays empty.
		// Thus the chart does not stretch a few days across the card.
		n := math.Max(1, math.Max(float64(len(ch.Points)-1), float64(ch.Span)))
		px := func(i int) float64 { return x + 4 + (w-8)*float64(i)/n }
		py := func(v float64) float64 { return y + 8 + (h-16)*(1-(v-lo)/(hi-lo)) }
		dashed(img, x, py(0), x+w, py(0), 2, 6, 5, p.border)
		fill(img, [][]pt{{{px(0) - 1.5, y}, {px(0) + 1.5, y}, {px(0) + 1.5, y + h}, {px(0) - 1.5, y + h}}}, p.figure, false)
		line := make([]pt, len(ch.Points))
		for i, v := range ch.Points {
			line[i] = pt{px(i), py(v)}
		}
		col := p.ink
		if ch.Trend == "down" {
			col = p.figure
		}
		stroke(img, line, 4, CapButt, JoinRound, col)
		if ch.Start != "" {
			st := small
			st.colour = p.figure
			r.startLabel(img, st, ch.Start, line, px(0)+10, y, h)
		}
		if ch.Ref != "" {
			small.draw(img, x+w-4-small.width(ch.Ref), py(0)-8, ch.Ref)
		}
	default:
		return
	}
}

func stroke(img *image.RGBA, pts []pt, w float64, c Cap, j Join, col color.NRGBA) {
	fill(img, strokePolys(subpath{pts: pts}, w, c, j), col, true)
}

// dashed draws a straight dashed line with dash length on, gap length off, and width w.
func dashed(img *image.RGBA, ax, ay, bx, by, w, on, off float64, col color.NRGBA) {
	a, b := pt{ax, ay}, pt{bx, by}
	d := b.sub(a)
	l := d.len()
	if l == 0 {
		return
	}
	u := d.mul(1 / l)
	var polys [][]pt
	for s := 0.0; s < l; s += on + off {
		e := math.Min(l, s+on)
		polys = append(polys, strokePolys(subpath{pts: []pt{a.add(u.mul(s)), a.add(u.mul(e))}}, w, CapButt, JoinMiter)...)
	}
	fill(img, polys, col, true)
}

// startLabel draws the Start label of a line chart next to the start rule, away from the line.
// The label goes at the top, unless the line passes there.
// Then the label goes at the bottom.
// If the line crosses both places, the label goes where the line crosses less.
// There it has a background of the page colour, so the words stay readable.
func (r *Renderer) startLabel(img *image.RGBA, st style, text string, line []pt, x, y, h float64) {
	asc, desc, _ := st.metrics()
	w := st.width(text)
	const pad = 6 // space between the label and the line, in addition to half the stroke width
	// The depth of the line into the box (top..bottom) across the label width. 0 if the line stays out.
	into := func(top, bottom float64) float64 {
		worst := 0.0
		for i := 0; i+1 < len(line); i++ {
			a, b := line[i], line[i+1]
			lo, hi := math.Max(a.x, x-pad), math.Min(b.x, x+w+pad)
			if lo > hi {
				continue
			}
			for _, xx := range []float64{lo, (lo + hi) / 2, hi} {
				yy := a.y
				if b.x != a.x {
					yy = a.y + (b.y-a.y)*(xx-a.x)/(b.x-a.x)
				}
				if d := math.Min(yy-(top-pad-2), (bottom+pad+2)-yy); d > worst {
					worst = d
				}
			}
		}
		if len(line) == 1 && line[0].x >= x-pad && line[0].x <= x+w+pad {
			worst = math.Max(worst, math.Min(line[0].y-(top-pad-2), (bottom+pad+2)-line[0].y))
		}
		return worst
	}
	topBase, botBase := y+18, y+h-6-desc
	topIn, botIn := into(topBase-asc, topBase+desc), into(botBase-asc, botBase+desc)
	base := topBase
	switch {
	case topIn == 0:
	case botIn == 0:
		base = botBase
	default:
		if botIn < topIn {
			base = botBase
		}
		box := []pt{{x - 4, base - asc - 2}, {x + w + 4, base - asc - 2}, {x + w + 4, base + desc + 2}, {x - 4, base + desc + 2}}
		fill(img, [][]pt{box}, r.pal.page, false)
	}
	st.draw(img, x, base, text)
}
