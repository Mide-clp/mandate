package sharecard

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
)

// Card is what one share image says, every slot already in the app's words. Empty slots are left out.
type Card struct {
	Promise  string `json:"promise,omitempty"`  // the app's promise line beside its name
	Chip     string `json:"chip,omitempty"`     // a pill at the top right ("Sample data")
	Kicker   string `json:"kicker,omitempty"`   // who, when, how many ("Sample wallet · November 2026 · 147 trades")
	Figure   string `json:"figure,omitempty"`   // the one big number, formatted ("6.79")
	Unit     string `json:"unit,omitempty"`     // its unit ("SOL")
	Headline string `json:"headline,omitempty"` // what the figure is ("lost to costs")
	Sub      string `json:"sub,omitempty"`      // one line under the headline
	Parts    []Part `json:"parts,omitempty"`    // the bar and its legend, in order
	Link     string `json:"link,omitempty"`     // the share link as printed ("tare.example/r/7Hq2xk")
	Source   string `json:"source,omitempty"`   // attribution ("Prices: Data by CoinGecko API")
	// Alt describes the image for screen readers and link previews (og:image:alt); not drawn.
	Alt string `json:"alt,omitempty"`
	// AllowAddress lets a wallet address, whole or shortened, appear on the card. Off by default: a card that
	// carries one without it is refused with ErrAddress.
	AllowAddress bool `json:"allow_address,omitempty"`
}

// Part is one share of the figure: a bar segment (by Weight) and a legend row.
type Part struct {
	Name   string  `json:"name"`
	Value  string  `json:"value,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Note   string  `json:"note,omitempty"`
	Weight float64 `json:"weight"`
	// Tone picks the colour from the theme's Parts (1 is the first); 0 takes the part's position. Give it when a
	// part can be left out, so the others keep their colours.
	Tone int `json:"tone,omitempty"`
}

// ErrAddress is returned when a card would show a wallet address that the caller did not allow.
var ErrAddress = errors.New("sharecard: the card shows a wallet address; set AllowAddress to show one")

var (
	// A whole Solana address (base58, 32 to 44 characters) standing alone, or an EVM one.
	wholeAddr = regexp.MustCompile(`(^|[^1-9A-HJ-NP-Za-km-z])[1-9A-HJ-NP-Za-km-z]{32,44}($|[^1-9A-HJ-NP-Za-km-z])|0x[0-9a-fA-F]{40}`)
	// A shortened one ("5f64…ac31", "5f64...ac31").
	shortAddr = regexp.MustCompile(`[1-9A-HJ-NP-Za-km-z]{3,8}(…|\.\.\.)[1-9A-HJ-NP-Za-km-z]{3,8}`)
)

// HasAddress reports whether s looks like it holds a wallet address, whole or shortened.
func HasAddress(s string) bool { return wholeAddr.MatchString(s) || shortAddr.MatchString(s) }

// check refuses a card that shows an address it was not allowed to. The error names the slot, never the value.
func (c Card) check() error {
	if c.AllowAddress {
		return nil
	}
	slots := map[string]string{"promise": c.Promise, "chip": c.Chip, "kicker": c.Kicker, "figure": c.Figure, "unit": c.Unit,
		"headline": c.Headline, "sub": c.Sub, "link": c.Link, "source": c.Source}
	for i, p := range c.Parts {
		slots[fmt.Sprintf("part %d", i+1)] = p.Name + " " + p.Value + " " + p.Unit + " " + p.Note
	}
	for name, v := range slots {
		if HasAddress(v) {
			return fmt.Errorf("%w (in %s)", ErrAddress, name)
		}
	}
	return nil
}

// Template is a card written once, with text/template slots ("{{.period}}") filled from data per card. Apps keep
// it with their copy, so the words stay theirs. Parts, when set, makes one part per item of data[Parts.Each].
type Template struct {
	Promise  string         `json:"promise,omitempty"`
	Chip     string         `json:"chip,omitempty"`
	Kicker   string         `json:"kicker,omitempty"`
	Figure   string         `json:"figure,omitempty"`
	Unit     string         `json:"unit,omitempty"`
	Headline string         `json:"headline,omitempty"`
	Sub      string         `json:"sub,omitempty"`
	Parts    *PartsTemplate `json:"parts,omitempty"`
	Link     string         `json:"link,omitempty"`
	Source   string         `json:"source,omitempty"`
	Alt      string         `json:"alt,omitempty"`
}

// PartsTemplate fills one Part per item of the list at data[Each]; each slot sees the item as its dot, and
// the whole data through the data function ({{index data "unit"}}). A key a slot names must be there (a typo
// fails); read an optional one with index, which gives nothing when it is absent ({{with index . "note"}}{{.}}{{end}}).
type PartsTemplate struct {
	Each   string `json:"each"`
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Unit   string `json:"unit,omitempty"`
	Note   string `json:"note,omitempty"`
	Weight string `json:"weight"`
	Tone   string `json:"tone,omitempty"`
}

// Funcs are the helpers a template can call. short shortens an address ("5f64…ac31"); the card still needs
// AllowAddress to draw it.
var Funcs = template.FuncMap{
	"short": func(s string) string {
		if len(s) <= 10 {
			return s
		}
		return s[:4] + "…" + s[len(s)-4:]
	},
}

// Fill makes a Card from the template and data. The card's AllowAddress is false; the caller sets it.
func (t Template) Fill(data map[string]any) (Card, error) {
	var c Card
	var err error
	one := func(name, src string, dot any) string {
		if err != nil || src == "" {
			return ""
		}
		var v string
		v, err = run(name, src, dot, data)
		return v
	}
	c.Promise = one("promise", t.Promise, data)
	c.Chip = one("chip", t.Chip, data)
	c.Kicker = one("kicker", t.Kicker, data)
	c.Figure = one("figure", t.Figure, data)
	c.Unit = one("unit", t.Unit, data)
	c.Headline = one("headline", t.Headline, data)
	c.Sub = one("sub", t.Sub, data)
	c.Link = one("link", t.Link, data)
	c.Source = one("source", t.Source, data)
	c.Alt = one("alt", t.Alt, data)
	if err != nil {
		return Card{}, err
	}
	if t.Parts == nil {
		return c, nil
	}
	items, ok := data[t.Parts.Each].([]map[string]any)
	if !ok {
		if list, isList := data[t.Parts.Each].([]any); isList {
			for _, it := range list {
				m, isMap := it.(map[string]any)
				if !isMap {
					return Card{}, fmt.Errorf("sharecard: template parts: %q holds a %T, want objects", t.Parts.Each, it)
				}
				items = append(items, m)
			}
		} else if data[t.Parts.Each] != nil {
			return Card{}, fmt.Errorf("sharecard: template parts: %q is a %T, want a list", t.Parts.Each, data[t.Parts.Each])
		}
	}
	for i, it := range items {
		p := Part{
			Name:  one(fmt.Sprintf("part %d name", i+1), t.Parts.Name, it),
			Value: one(fmt.Sprintf("part %d value", i+1), t.Parts.Value, it),
			Unit:  one(fmt.Sprintf("part %d unit", i+1), t.Parts.Unit, it),
			Note:  one(fmt.Sprintf("part %d note", i+1), t.Parts.Note, it),
		}
		w := one(fmt.Sprintf("part %d weight", i+1), t.Parts.Weight, it)
		if err != nil {
			return Card{}, err
		}
		if p.Weight, err = strconv.ParseFloat(strings.TrimSpace(w), 64); err != nil {
			return Card{}, fmt.Errorf("sharecard: template part %d weight %q: want a number", i+1, w)
		}
		if tone := one(fmt.Sprintf("part %d tone", i+1), t.Parts.Tone, it); tone != "" {
			if p.Tone, err = strconv.Atoi(tone); err != nil {
				return Card{}, fmt.Errorf("sharecard: template part %d tone %q: want a whole number", i+1, tone)
			}
		}
		if err != nil {
			return Card{}, err
		}
		c.Parts = append(c.Parts, p)
	}
	return c, nil
}

// run executes one slot with dot as its data; data() returns the whole card's data.
func run(name, src string, dot any, root map[string]any) (string, error) {
	fm := template.FuncMap{"data": func() map[string]any { return root }}
	for k, v := range Funcs {
		fm[k] = v
	}
	tp, err := template.New(name).Funcs(fm).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", fmt.Errorf("sharecard: template %s: %w", name, err)
	}
	var b bytes.Buffer
	if err := tp.Execute(&b, dot); err != nil {
		return "", fmt.Errorf("sharecard: template %s: %w", name, err)
	}
	return strings.TrimSpace(b.String()), nil
}
