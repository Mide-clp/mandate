package sharecard

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"
)

// The credits CoinGecko's attribution guide allows on a card (brand.coingecko.com/resources/attribution-guide).
// Use the market forms for prices and market data and the on-chain forms for pools, trades and holders; credit
// data from anywhere else to its own source.
const (
	CreditCoinGecko         = "Data provided by CoinGecko"
	CreditCoinGeckoPrice    = "Price data by CoinGecko"
	CreditCoinGeckoSource   = "Source: CoinGecko"
	CreditCoinGeckoAPI      = "Powered by CoinGecko API"
	CreditGeckoTerminal     = "On-chain data provided by GeckoTerminal"
	CreditGeckoTerminalBy   = "Powered by GeckoTerminal"
	CreditGeckoTerminalFrom = "Source: GeckoTerminal"
)

// Card is what one share image says, every slot already in the app's words. Empty slots are left out.
//
// Layout picks the drawing: "" is the cost card (a figure, what it is, a bar with a legend in rows); Result is
// Tare's review card (a trend glyph and a worded figure, the sentence beside it, a two-part bar with its
// legend in one line, then Findings); Statement is Reckoner's card (one large sentence with Emphasis, the
// base line under it, then a Chart, the source and the chip at the foot).
type Card struct {
	Layout   Layout `json:"layout,omitempty"`
	Promise  string `json:"promise,omitempty"`  // the app's promise line beside its name
	Chip     string `json:"chip,omitempty"`     // a pill at the top right ("Live")
	Kicker   string `json:"kicker,omitempty"`   // who, when, how many ("Your wallet · November 2026 · 147 trades")
	Figure   string `json:"figure,omitempty"`   // the one big number, formatted ("6.79")
	Unit     string `json:"unit,omitempty"`     // its unit ("SOL")
	Headline string `json:"headline,omitempty"` // what the figure is ("lost to costs")
	Sub      string `json:"sub,omitempty"`      // one line under the headline
	Parts    []Part `json:"parts,omitempty"`    // the bar and its legend, in order
	Link     string `json:"link,omitempty"`     // the share link as printed ("tare.example/r/7Hq2xk")
	Source   string `json:"source,omitempty"`   // attribution (CreditCoinGecko, or "Price data by CoinGecko")
	// Trend is "up" or "down": Result draws the matching glyph before the figure; Statement draws Emphasis in
	// the figure colour only when it is "down" (a fall), in ink otherwise.
	Trend string `json:"trend,omitempty"`
	// Emphasis is the part of Headline drawn heavier in a Statement ("down 12%"); it must occur in Headline.
	Emphasis string `json:"emphasis,omitempty"`
	// Findings is Result's "Where it went" list.
	Findings *Findings `json:"findings,omitempty"`
	// Chart is Statement's picture under the sentence.
	Chart *Chart `json:"chart,omitempty"`
	// Alt describes the image for screen readers and link previews (og:image:alt); not drawn.
	Alt string `json:"alt,omitempty"`
	// AllowAddress lets a wallet address, whole or shortened, appear on the card. Off by default: a card that
	// carries one without it is refused with ErrAddress.
	AllowAddress bool `json:"allow_address,omitempty"`
	// Note is the sharer's own words, not the app's: Statement draws it in quotes beside a rule, in one or two
	// lines above the source line. At most NoteMax characters, with no address (even with AllowAddress) and no
	// link; anything else, or a Note on another layout, is refused with ErrNote. Line breaks are drawn as spaces.
	Note string `json:"note,omitempty"`
}

// NoteMax is the longest Note a card takes, in characters.
const NoteMax = 120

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
	// Ink draws the part in the ink colour instead of a tone (Result's "This wallet kept").
	Ink bool `json:"ink,omitempty"`
}

// Layout is a card's arrangement.
type Layout string

const (
	Cost      Layout = ""          // the figure, what it is, the bar and a legend in rows (Tare's cost card)
	Result    Layout = "result"    // a trend glyph and worded figure, the sentence beside it, a two-part bar, Findings
	Statement Layout = "statement" // one large sentence with its emphasis, the base line, a Chart (Reckoner)
)

// Findings is a titled list of short findings ("Where it went"). With no Items, Empty is said instead.
type Findings struct {
	Title string    `json:"title,omitempty"`
	Items []Finding `json:"items,omitempty"`
	Empty string    `json:"empty,omitempty"`
}

// Finding is one row: a trend glyph ("up", "down" or ""), the lead in bold, then ": " and the rest.
type Finding struct {
	Trend string `json:"trend,omitempty"`
	Lead  string `json:"lead"`
	Text  string `json:"text,omitempty"`
}

// Chart is a Statement's picture. Kind RangesChart draws one row per Row: its label, a line from Lo to Hi and a dot
// at Value (hollow when Hollow), on one scale from Min to Max (both 0: fitted to the rows and zero), with a
// dashed upright at zero labelled Zero. Kind LineChart draws Points (shares, 0 is no change) from left to right
// after an upright labelled Start, against a dashed line at zero labelled Ref; Trend "down" draws it in the
// figure colour. Span, when larger than len(Points)-1, is the number of steps the width stands for: the points
// take len(Points)-1 of them from the left and the rest of the width stays empty (30 for a month of days that
// has only 7 so far). 0 spreads the points across the whole width.
type Chart struct {
	Kind   ChartKind `json:"kind"`
	Rows   []Range   `json:"rows,omitempty"`
	Min    float64   `json:"min,omitempty"`
	Max    float64   `json:"max,omitempty"`
	Zero   string    `json:"zero,omitempty"`
	Points []float64 `json:"points,omitempty"`
	Start  string    `json:"start,omitempty"`
	Ref    string    `json:"ref,omitempty"`
	Trend  string    `json:"trend,omitempty"`
	Span   int       `json:"span,omitempty"`
}

// ChartKind names a Chart's drawing.
type ChartKind string

const (
	RangesChart ChartKind = "ranges"
	LineChart   ChartKind = "line"
)

// Range is one row of a Ranges chart.
type Range struct {
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Lo     float64 `json:"lo"`
	Hi     float64 `json:"hi"`
	Hollow bool    `json:"hollow,omitempty"`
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

// ErrNote is returned for a Note the card does not take; the wrapped message says which rule, never the note.
var ErrNote = errors.New("sharecard: the note can't go on the card")

// A link: a scheme, "www." or a host name with a lowercase top-level part ("pump.fun", "t.me/x").
var linkLike = regexp.MustCompile(`(?i:[a-z][a-z0-9+.-]*://|\bwww\.)|[A-Za-z0-9-]*[A-Za-z][A-Za-z0-9-]*\.[a-z]{2,24}\b`)

// HasLink reports whether s looks like it holds a link or a web address.
func HasLink(s string) bool { return linkLike.MatchString(s) }

// CheckNote says whether a reader's note can go on a card, so an app can tell the reader before drawing. It
// returns nil or an error wrapping ErrNote.
func CheckNote(note string) error {
	n := utf8.RuneCountInString(strings.TrimSpace(note))
	switch {
	case n > NoteMax:
		return fmt.Errorf("%w: it is %d characters, the most is %d", ErrNote, n, NoteMax)
	case HasAddress(note):
		return fmt.Errorf("%w: it holds an address", ErrNote)
	case HasLink(note):
		return fmt.Errorf("%w: it holds a link", ErrNote)
	}
	return nil
}

// check refuses a card that shows an address it was not allowed to, or a note it can't take. The error names
// the slot, never the value.
func (c Card) check() error {
	if c.Note != "" {
		if c.Layout != Statement {
			return fmt.Errorf("%w: only the statement layout draws a note", ErrNote)
		}
		if err := CheckNote(c.Note); err != nil {
			return err
		}
	}
	if c.AllowAddress {
		return nil
	}
	slots := map[string]string{"promise": c.Promise, "chip": c.Chip, "kicker": c.Kicker, "figure": c.Figure, "unit": c.Unit,
		"headline": c.Headline, "sub": c.Sub, "link": c.Link, "source": c.Source}
	slots["emphasis"] = c.Emphasis
	for i, p := range c.Parts {
		slots[fmt.Sprintf("part %d", i+1)] = p.Name + " " + p.Value + " " + p.Unit + " " + p.Note
	}
	if f := c.Findings; f != nil {
		slots["findings"] = f.Title + " " + f.Empty
		for i, it := range f.Items {
			slots[fmt.Sprintf("finding %d", i+1)] = it.Lead + " " + it.Text
		}
	}
	if ch := c.Chart; ch != nil {
		slots["chart"] = ch.Zero + " " + ch.Start + " " + ch.Ref
		for i, r := range ch.Rows {
			slots[fmt.Sprintf("chart row %d", i+1)] = r.Label
		}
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
	Layout   Layout         `json:"layout,omitempty"`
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
	Trend    string         `json:"trend,omitempty"`
	Emphasis string         `json:"emphasis,omitempty"`
	// Findings, when set, makes Result's list from data[Findings.Each]. A Chart holds numbers: set it on the
	// filled Card.
	Findings *FindingsTemplate `json:"findings,omitempty"`
}

// FindingsTemplate fills Findings: Title and Empty from the whole data, one Finding per item of data[Each].
type FindingsTemplate struct {
	Title string `json:"title,omitempty"`
	Empty string `json:"empty,omitempty"`
	Each  string `json:"each"`
	Trend string `json:"trend,omitempty"`
	Lead  string `json:"lead"`
	Text  string `json:"text,omitempty"`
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
	c.Trend = one("trend", t.Trend, data)
	c.Emphasis = one("emphasis", t.Emphasis, data)
	c.Layout = t.Layout
	if err != nil {
		return Card{}, err
	}
	if f := t.Findings; f != nil {
		c.Findings = &Findings{Title: one("findings title", f.Title, data), Empty: one("findings empty", f.Empty, data)}
		list, lerr := listOf(data, "findings", f.Each)
		if lerr != nil {
			return Card{}, lerr
		}
		for i, it := range list {
			c.Findings.Items = append(c.Findings.Items, Finding{
				Trend: one(fmt.Sprintf("finding %d trend", i+1), f.Trend, it),
				Lead:  one(fmt.Sprintf("finding %d lead", i+1), f.Lead, it),
				Text:  one(fmt.Sprintf("finding %d text", i+1), f.Text, it),
			})
		}
		if err != nil {
			return Card{}, err
		}
	}
	if t.Parts == nil {
		return c, nil
	}
	items, lerr := listOf(data, "parts", t.Parts.Each)
	if lerr != nil {
		return Card{}, lerr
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

// listOf reads data[key] as a list of objects; absent is an empty list.
func listOf(data map[string]any, what, key string) ([]map[string]any, error) {
	if items, ok := data[key].([]map[string]any); ok {
		return items, nil
	}
	list, isList := data[key].([]any)
	if !isList {
		if data[key] != nil {
			return nil, fmt.Errorf("sharecard: template %s: %q is a %T, want a list", what, key, data[key])
		}
		return nil, nil
	}
	var items []map[string]any
	for _, it := range list {
		m, isMap := it.(map[string]any)
		if !isMap {
			return nil, fmt.Errorf("sharecard: template %s: %q holds a %T, want objects", what, key, it)
		}
		items = append(items, m)
	}
	return items, nil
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
