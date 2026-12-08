package sharecard

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

// pt is a point in card pixels.
type pt struct{ x, y float64 }

func (a pt) add(b pt) pt      { return pt{a.x + b.x, a.y + b.y} }
func (a pt) sub(b pt) pt      { return pt{a.x - b.x, a.y - b.y} }
func (a pt) mul(k float64) pt { return pt{a.x * k, a.y * k} }
func (a pt) len() float64     { return math.Hypot(a.x, a.y) }
func (a pt) unit() pt {
	l := a.len()
	if l == 0 {
		return pt{}
	}
	return pt{a.x / l, a.y / l}
}
func (a pt) left() pt            { return pt{a.y, -a.x} }
func cross(a, b pt) float64      { return a.x*b.y - a.y*b.x }
func lerp(a, b pt, t float64) pt { return pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }

// subpath is a flat run of points. It is closed when the source has Z.
type subpath struct {
	pts    []pt
	closed bool
}

// xform changes path units to card pixels: p*scale + off.
type xform struct {
	scale float64
	off   pt
}

func (t xform) apply(p pt) pt { return pt{p.x*t.scale + t.off.x, p.y*t.scale + t.off.y} }

// parsePath reads SVG path data (M L H V C S Q T A Z, absolute and relative).
// It makes the path flat, in card pixels.
func parsePath(d string, t xform) ([]subpath, error) {
	tk := &pathTokens{s: d}
	var out []subpath
	var cur subpath
	var p, start, ctrl pt
	var cmd, prev byte
	flush := func() {
		if len(cur.pts) > 1 {
			out = append(out, cur)
		}
		cur = subpath{}
	}
	emit := func(q pt) { cur.pts = append(cur.pts, t.apply(q)) }
	for {
		if c, ok := tk.command(); ok {
			cmd = c
		} else if tk.done() {
			break
		} else if cmd == 0 {
			return nil, fmt.Errorf("sharecard: path %q: starts without a command", d)
		}
		rel := cmd >= 'a'
		base := pt{}
		if rel {
			base = p
		}
		num := func() (float64, error) { return tk.number() }
		two := func() (pt, error) {
			x, err := num()
			if err != nil {
				return pt{}, err
			}
			y, err := num()
			return base.add(pt{x, y}), err
		}
		var err error
		switch cmd | 0x20 {
		case 'm':
			flush()
			if p, err = two(); err != nil {
				return nil, err
			}
			start = p
			emit(p)
			// More pairs after M are line-tos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
			prev = 'm'
			continue
		case 'l':
			if p, err = two(); err != nil {
				return nil, err
			}
			emit(p)
		case 'h':
			var x float64
			if x, err = num(); err != nil {
				return nil, err
			}
			p = pt{base.x + x, p.y}
			emit(p)
		case 'v':
			var y float64
			if y, err = num(); err != nil {
				return nil, err
			}
			p = pt{p.x, base.y + y}
			emit(p)
		case 'c', 's':
			var c1, c2, e pt
			if cmd|0x20 == 'c' {
				if c1, err = two(); err != nil {
					return nil, err
				}
			} else {
				c1 = p
				if prev == 'c' || prev == 's' {
					c1 = p.mul(2).sub(ctrl)
				}
			}
			if c2, err = two(); err != nil {
				return nil, err
			}
			if e, err = two(); err != nil {
				return nil, err
			}
			cubic(p, c1, c2, e, t, emit)
			p, ctrl = e, c2
		case 'q', 't':
			var c, e pt
			if cmd|0x20 == 'q' {
				if c, err = two(); err != nil {
					return nil, err
				}
			} else {
				c = p
				if prev == 'q' || prev == 't' {
					c = p.mul(2).sub(ctrl)
				}
			}
			if e, err = two(); err != nil {
				return nil, err
			}
			cubic(p, lerp(p, c, 2.0/3), lerp(e, c, 2.0/3), e, t, emit)
			p, ctrl = e, c
		case 'a':
			var v [5]float64
			for i := range v {
				if i >= 3 {
					if v[i], err = tk.flag(); err != nil {
						return nil, err
					}
					continue
				}
				if v[i], err = num(); err != nil {
					return nil, err
				}
			}
			var e pt
			if e, err = two(); err != nil {
				return nil, err
			}
			arc(p, e, v[0], v[1], v[2], v[3] != 0, v[4] != 0, t, emit)
			p = e
		case 'z':
			cur.closed = true
			flush()
			// The pen goes back to the start of the subpath.
			// Z has no numbers, so the next token must be a command.
			p = start
			emit(p)
			prev, cmd = 'z', 0
			continue
		default:
			return nil, fmt.Errorf("sharecard: path %q: unknown command %q", d, cmd)
		}
		prev = cmd | 0x20
	}
	flush()
	return out, nil
}

func steps(length float64) int {
	n := int(math.Ceil(length / 1.5))
	if n < 4 {
		n = 4
	}
	if n > 256 {
		n = 256
	}
	return n
}

func cubic(p0, p1, p2, p3 pt, t xform, emit func(pt)) {
	n := steps((p1.sub(p0).len() + p2.sub(p1).len() + p3.sub(p2).len()) * t.scale)
	for i := 1; i <= n; i++ {
		u := float64(i) / float64(n)
		a, b, c := lerp(p0, p1, u), lerp(p1, p2, u), lerp(p2, p3, u)
		emit(lerp(lerp(a, b, u), lerp(b, c, u), u))
	}
}

// arc makes an SVG endpoint arc flat (SVG 1.1 appendix F.6).
func arc(p0, p1 pt, rx, ry, phiDeg float64, large, sweep bool, t xform, emit func(pt)) {
	if p0 == p1 {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		emit(p1)
		return
	}
	phi := phiDeg * math.Pi / 180
	cs, sn := math.Cos(phi), math.Sin(phi)
	dx, dy := (p0.x-p1.x)/2, (p0.y-p1.y)/2
	x1 := cs*dx + sn*dy
	y1 := -sn*dx + cs*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	k := 0.0
	if den != 0 && num > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*y1/ry, -k*ry*x1/rx
	cx := cs*cx1 - sn*cy1 + (p0.x+p1.x)/2
	cy := sn*cx1 + cs*cy1 + (p0.y+p1.y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	th1 := ang(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dth := ang((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	n := steps(math.Abs(dth) * math.Max(rx, ry) * t.scale)
	for i := 1; i <= n; i++ {
		a := th1 + dth*float64(i)/float64(n)
		x, y := rx*math.Cos(a), ry*math.Sin(a)
		emit(pt{cs*x - sn*y + cx, sn*x + cs*y + cy})
	}
}

type pathTokens struct {
	s string
	i int
}

func (k *pathTokens) skip() {
	for k.i < len(k.s) && (k.s[k.i] == ' ' || k.s[k.i] == ',' || k.s[k.i] == '\n' || k.s[k.i] == '\t' || k.s[k.i] == '\r') {
		k.i++
	}
}
func (k *pathTokens) done() bool { k.skip(); return k.i >= len(k.s) }
func (k *pathTokens) command() (byte, bool) {
	k.skip()
	if k.i < len(k.s) && strings.IndexByte("MLHVCSQTAZmlhvcsqtaz", k.s[k.i]) >= 0 {
		k.i++
		return k.s[k.i-1], true
	}
	return 0, false
}

// flag reads an arc flag. In SVG, a flag can touch the next number ("a1 1 0 011 1").
func (k *pathTokens) flag() (float64, error) {
	k.skip()
	if k.i < len(k.s) && (k.s[k.i] == '0' || k.s[k.i] == '1') {
		k.i++
		return float64(k.s[k.i-1] - '0'), nil
	}
	return 0, fmt.Errorf("sharecard: path %q: bad arc flag at %d", k.s, k.i)
}

func (k *pathTokens) number() (float64, error) {
	k.skip()
	j := k.i
	if j < len(k.s) && (k.s[j] == '-' || k.s[j] == '+') {
		j++
	}
	dot := false
	for j < len(k.s) {
		c := k.s[j]
		if c >= '0' && c <= '9' {
			j++
		} else if c == '.' && !dot {
			dot = true
			j++
		} else if (c == 'e' || c == 'E') && j+1 < len(k.s) {
			j++
			if k.s[j] == '-' || k.s[j] == '+' {
				j++
			}
		} else {
			break
		}
	}
	if j == k.i {
		return 0, fmt.Errorf("sharecard: path %q: want a number at %d", k.s, k.i)
	}
	n, err := strconv.ParseFloat(k.s[k.i:j], 64)
	k.i = j
	return n, err
}

// Cap and Join are SVG's stroke-linecap and stroke-linejoin.
type Cap string
type Join string

const (
	CapButt   Cap  = "butt"
	CapRound  Cap  = "round"
	CapSquare Cap  = "square"
	JoinMiter Join = "miter"
	JoinRound Join = "round"
	JoinBevel Join = "bevel"
)

// strokePolys makes the outline of a subpath as polygons. The union of the polygons is the stroke.
func strokePolys(sp subpath, w float64, c Cap, j Join) [][]pt {
	h := w / 2
	pts := dedupe(sp.pts)
	if sp.closed && len(pts) > 2 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	var out [][]pt
	if len(pts) < 2 {
		if len(pts) == 1 && c == CapRound {
			out = append(out, circle(pts[0], h))
		}
		return out
	}
	n := len(pts) - 1
	if sp.closed {
		n = len(pts)
	}
	seg := func(i int) (pt, pt) { return pts[i], pts[(i+1)%len(pts)] }
	for i := 0; i < n; i++ {
		a, b := seg(i)
		nv := b.sub(a).unit().left().mul(h)
		if !sp.closed {
			d := b.sub(a).unit().mul(h)
			if i == 0 && c == CapSquare {
				a = a.sub(d)
			}
			if i == n-1 && c == CapSquare {
				b = b.add(d)
			}
		}
		out = append(out, []pt{a.add(nv), b.add(nv), b.sub(nv), a.sub(nv)})
	}
	joinAt := func(prevA, p, nextB pt) {
		switch j {
		case JoinRound:
			out = append(out, circle(p, h))
			return
		}
		d1, d2 := p.sub(prevA).unit(), nextB.sub(p).unit()
		turn := cross(d1, d2)
		if math.Abs(turn) < 1e-9 {
			return
		}
		n1, n2 := d1.left().mul(h), d2.left().mul(h)
		if turn > 0 { // the outer side is the right side
			n1, n2 = n1.mul(-1), n2.mul(-1)
		}
		o1, o2 := p.add(n1), p.add(n2)
		if j == JoinMiter {
			mid := n1.add(n2).unit()
			cosHalf := mid.x*n1.unit().x + mid.y*n1.unit().y
			if cosHalf > 0 && 1/cosHalf <= 4 { // SVG's default miter limit
				out = append(out, []pt{p, o1, p.add(mid.mul(h / cosHalf)), o2})
				return
			}
		}
		out = append(out, []pt{p, o1, o2})
	}
	for i := 1; i < len(pts)-1; i++ {
		joinAt(pts[i-1], pts[i], pts[i+1])
	}
	if sp.closed && len(pts) > 2 {
		joinAt(pts[len(pts)-1], pts[0], pts[1])
		joinAt(pts[len(pts)-2], pts[len(pts)-1], pts[0])
	} else if c == CapRound {
		out = append(out, circle(pts[0], h), circle(pts[len(pts)-1], h))
	}
	return out
}

func dedupe(in []pt) []pt {
	out := make([]pt, 0, len(in))
	for _, p := range in {
		if len(out) == 0 || p.sub(out[len(out)-1]).len() > 1e-6 {
			out = append(out, p)
		}
	}
	return out
}

func circle(c pt, r float64) []pt {
	n := steps(2 * math.Pi * r)
	out := make([]pt, n)
	for i := range out {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)}
	}
	return out
}

// roundRect is a rectangle with corner radius r, clockwise.
func roundRect(x, y, w, h, r float64) []pt {
	r = math.Min(r, math.Min(w, h)/2)
	if r <= 0 {
		return []pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}
	var out []pt
	corner := func(cx, cy, a0 float64) {
		n := steps(math.Pi / 2 * r)
		for i := 0; i <= n; i++ {
			a := a0 + math.Pi/2*float64(i)/float64(n)
			out = append(out, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
		}
	}
	corner(x+w-r, y+r, -math.Pi/2)
	corner(x+w-r, y+h-r, 0)
	corner(x+r, y+h-r, math.Pi/2)
	corner(x+r, y+r, math.Pi)
	return out
}

func area(p []pt) float64 {
	s := 0.0
	for i := range p {
		q := p[(i+1)%len(p)]
		s += p[i].x*q.y - q.x*p[i].y
	}
	return s / 2
}

// mask rasterises polygons into a coverage mask over r (nonzero winding).
// With union set, it first turns all polygons to one orientation.
// Thus overlapping pieces of a stroke add together and do not cancel.
func mask(polys [][]pt, r image.Rectangle, union bool) *image.Alpha {
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	z.DrawOp = draw.Src
	ox, oy := float64(r.Min.X), float64(r.Min.Y)
	for _, p := range polys {
		if len(p) < 3 {
			continue
		}
		rev := union && area(p) < 0
		at := func(i int) pt {
			if rev {
				return p[len(p)-1-i]
			}
			return p[i]
		}
		z.MoveTo(float32(at(0).x-ox), float32(at(0).y-oy))
		for i := 1; i < len(p); i++ {
			z.LineTo(float32(at(i).x-ox), float32(at(i).y-oy))
		}
		z.ClosePath()
	}
	m := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	return m
}

func bounds(polys [][]pt, clip image.Rectangle) image.Rectangle {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, q := range p {
			minX, minY = math.Min(minX, q.x), math.Min(minY, q.y)
			maxX, maxY = math.Max(maxX, q.x), math.Max(maxY, q.y)
		}
	}
	if minX > maxX {
		return image.Rectangle{}
	}
	return image.Rect(int(math.Floor(minX))-1, int(math.Floor(minY))-1, int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1).Intersect(clip)
}

// fill paints polygons on dst in colour c.
func fill(dst draw.Image, polys [][]pt, c color.Color, union bool) {
	r := bounds(polys, dst.Bounds())
	if r.Empty() {
		return
	}
	draw.DrawMask(dst, r, image.NewUniform(c), image.Point{}, mask(polys, r, union), image.Point{}, draw.Over)
}
