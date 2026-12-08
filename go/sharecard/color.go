package sharecard

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// ParseColor reads a colour in the form of the apps' token files.
// The forms are "oklch(L C H)", "#rgb", "#rrggbb" or "#rrggbbaa".
// In oklch, L is 0..1 or a percent, and "/ alpha" is optional.
// An oklch colour outside sRGB is clipped for each channel, as browsers draw it.
func ParseColor(s string) (color.NRGBA, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	switch {
	case strings.HasPrefix(s, "#"):
		return parseHex(s[1:])
	case strings.HasPrefix(s, "oklch(") && strings.HasSuffix(s, ")"):
		body := strings.TrimSuffix(strings.TrimPrefix(s, "oklch("), ")")
		alpha := 1.0
		if i := strings.Index(body, "/"); i >= 0 {
			a, err := number(strings.TrimSpace(body[i+1:]))
			if err != nil {
				return color.NRGBA{}, fmt.Errorf("sharecard: colour %q: %w", s, err)
			}
			alpha, body = a, body[:i]
		}
		f := strings.Fields(body)
		if len(f) != 3 {
			return color.NRGBA{}, fmt.Errorf("sharecard: colour %q: want three numbers", s)
		}
		var v [3]float64
		for i, x := range f {
			n, err := number(x)
			if err != nil {
				return color.NRGBA{}, fmt.Errorf("sharecard: colour %q: %w", s, err)
			}
			v[i] = n
		}
		r, g, b := OKLCHToSRGB(v[0], v[1], v[2])
		return color.NRGBA{R: byte8(r), G: byte8(g), B: byte8(b), A: byte8(alpha)}, nil
	}
	return color.NRGBA{}, fmt.Errorf("sharecard: colour %q: use oklch(...) or #rrggbb", s)
}

// MustColor is ParseColor for colours in code. It panics on a typo.
func MustColor(s string) color.NRGBA {
	c, err := ParseColor(s)
	if err != nil {
		panic(err)
	}
	return c
}

// number reads "0.5", "50%" (as 0.5) or "348deg".
func number(s string) (float64, error) {
	s = strings.TrimSuffix(s, "deg")
	if strings.HasSuffix(s, "%") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		return n / 100, err
	}
	return strconv.ParseFloat(s, 64)
}

func parseHex(h string) (color.NRGBA, error) {
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) == 6 {
		h += "ff"
	}
	if len(h) != 8 {
		return color.NRGBA{}, fmt.Errorf("sharecard: colour #%s: want 3, 6 or 8 hex digits", h)
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("sharecard: colour #%s: %w", h, err)
	}
	return color.NRGBA{R: byte(n >> 24), G: byte(n >> 16), B: byte(n >> 8), A: byte(n)}, nil
}

// OKLCHToSRGB converts OKLCH (L 0..1, chroma, hue in degrees) to gamma-encoded sRGB channels, clipped to 0..1.
func OKLCHToSRGB(L, C, H float64) (r, g, b float64) {
	h := H * math.Pi / 180
	a, bb := C*math.Cos(h), C*math.Sin(h)
	l := cube(L + 0.3963377774*a + 0.2158037573*bb)
	m := cube(L - 0.1055613458*a - 0.0638541728*bb)
	s := cube(L - 0.0894841775*a - 1.2914855480*bb)
	r = encode(+4.0767416621*l - 3.3077115913*m + 0.2309699292*s)
	g = encode(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s)
	b = encode(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)
	return
}

func cube(x float64) float64 { return x * x * x }

func encode(x float64) float64 {
	if x <= 0.0031308 {
		x *= 12.92
	} else {
		x = 1.055*math.Pow(x, 1/2.4) - 0.055
	}
	return math.Max(0, math.Min(1, x))
}

func byte8(x float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, x)) * 255)) }
