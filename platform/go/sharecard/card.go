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

// The credits that CoinGecko's attribution guide permits on a card (brand.coingecko.com/resources/attribution-guide).
// Use the market forms for prices and market data.
// Use the on-chain forms for pools, trades and holders.
// Credit data from a different source to that source.
const (
	CreditCoinGecko         = "Data provided by CoinGecko"
	CreditCoinGeckoPrice    = "Price data by CoinGecko"
	CreditCoinGeckoSource   = "Source: CoinGecko"
	CreditCoinGeckoAPI      = "Powered by CoinGecko API"
	CreditGeckoTerminal     = "On-chain data provided by GeckoTerminal"
	CreditGeckoTerminalBy   = "Powered by GeckoTerminal"
	CreditGeckoTerminalFrom = "Source: GeckoTerminal"
)

// Card is the content of one share image. Each slot already holds the app's words.
// The drawing leaves out empty slots.
//
// Layout selects the drawing:
//   - "" is the cost card: a figure, its meaning, and a bar with a legend in rows.
//   - Result is Tare's review card: a trend glyph, a figure in words, the sentence, a two-part bar, then Findings.
//   - Statement is Reckoner's card: one large sentence with Emphasis, the base line, a Chart, the source and the chip.
type Card struct {
	Layout   Layout `json:"layout,omitempty"`
	Promise  string `json:"promise,omitempty"`  // the app's promise line beside its name
	Chip     string `json:"chip,omitempty"`     // a pill at the top right ("Live")
	Kicker   string `json:"kicker,omitempty"`   // who, when, how many ("Your wallet · November · 147 trades")
	Figure   string `json:"figure,omitempty"`   // the one big number, formatted ("6.79")
	Unit     string `json:"unit,omitempty"`     // its unit ("SOL")
	Headline string `json:"headline,omitempty"` // the meaning of the figure ("lost to costs")
	Sub      string `json:"sub,omitempty"`      // one line under the headline
	Parts    []Part `json:"parts,omitempty"`    // the bar and its legend, in order
	Link     string `json:"link,omitempty"`     // the share link as printed ("tare.example/r/7Hq2xk")
	Source   string `json:"source,omitempty"`   // attribution (CreditCoinGecko, or "Price data by CoinGecko")
	// Trend is "up" or "down".
	// Result draws the matching glyph before the figure.
	// Statement draws Emphasis in the figure colour only for "down". Otherwise it uses ink.
	Trend string `json:"trend,omitempty"`
	// Emphasis is the part of Headline that a Statement draws in a heavier weight ("down 12%").
	// It must be in Headline.
	Emphasis string `json:"emphasis,omitempty"`
	// Findings is Result's "Where it went" list.
	Findings *Findings `json:"findings,omitempty"`
	// Chart is the picture under the sentence in a Statement.
	Chart *Chart `json:"chart,omitempty"`
	// Alt describes the image for screen readers and link previews (og:image:alt).
	// The card does not draw it.
	Alt string `json:"alt,omitempty"`
	// AllowAddress lets the card show a wallet address, full or short.
	// It is off by default. Without it, a card with an address fails with ErrAddress.
	AllowAddress bool `json:"allow_address,omitempty"`
	// Note holds the words of the person who shares, not the app's words.
	// Statement draws it in quotes next to a rule, in one or two lines above the source line.
	// It has NoteMax characters or fewer. It has no address, also with AllowAddress, and no link.
	// A Note that breaks these rules fails with ErrNote. A Note on a different layout also fails.
	// The card draws line breaks as spaces.
	Note string `json:"note,omitempty"`
	// SumLine is one line of small type under the figure on the Result layout.
	// It shows the sum behind the figure ("Bought 12.4 · Sold 9.1 · Fees 0.6 · Held cost 3.0 → worth now 2.7 = −0.8 SOL").
	// The card cuts it with an ellipsis when it is wider than the card. A SumLine on a different layout fails.
	SumLine string `json:"sum_line,omitempty"`
}

// NoteMax is the maximum length of a Note, in characters.
const NoteMax = 120

// Part is one share of the figure: a bar segment (by Weight) and a legend row.
type Part struct {
	Name   string  `json:"name"`
	Value  string  `json:"value,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Note   string  `json:"note,omitempty"`
	Weight float64 `json:"weight"`
	// Tone selects the colour from the theme's Parts. 1 is the first colour.
	// 0 uses the position of the part.
	// Set it when a part can be missing, so that the other parts keep their colours.
	Tone int `json:"tone,omitempty"`
	// Ink draws the part in the ink colour, not a tone. An example is "This wallet kept" in Result.
	Ink bool `json:"ink,omitempty"`
}

// Layout is the arrangement of a card.
type Layout string

const (
	Cost      Layout = ""          // the figure, its meaning, the bar and a legend in rows (Tare's cost card)
	Result    Layout = "result"    // a trend glyph, a figure in words, the sentence, a two-part bar, Findings
	Statement Layout = "statement" // one large sentence with its emphasis, the base line, a Chart (Reckoner)
)

// Findings is a list of short findings with a title ("Where it went").
// If there are no Items, the card shows Empty.
type Findings struct {
	Title string    `json:"title,omitempty"`
	Items []Finding `json:"items,omitempty"`
	Empty string    `json:"empty,omitempty"`
}

// Finding is one row: a trend glyph ("up", "down" or ""), the lead in bold, then ": " and the text.
type Finding struct {
	Trend string `json:"trend,omitempty"`
	Lead  string `json:"lead"`
	Text  string `json:"text,omitempty"`
}

// Chart is the picture of a Statement.
//
// RangesChart draws one row for each Row: its label, a line from Lo to Hi, and a dot at Value.
// The dot is hollow when Hollow is true.
// All rows use one scale from Min to Max. If both are 0, the scale fits the rows and zero.
// A dashed vertical line at zero has the label Zero.
//
// LineChart draws Points from left to right. Points are shares, and 0 is no change.
// The line starts after a vertical line with the label Start.
// A dashed line at zero has the label Ref.
// Trend "down" draws the line in the figure colour.
//
// Span, if larger than len(Points)-1, is the number of steps across the full width.
// The points use len(Points)-1 steps from the left, and the remaining width stays empty.
// For example, use 30 for a month that has only 7 days so far.
// 0 spreads the points across the full width.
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

// ChartKind names the drawing of a Chart.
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

// ErrAddress tells that a card shows a wallet address that the caller did not allow.
var ErrAddress = errors.New("sharecard: the card shows a wallet address; set AllowAddress to show one")

var (
	// A full Solana address (base58, 32 to 44 characters) as a separate word, or an EVM address.
	wholeAddr = regexp.MustCompile(`(^|[^1-9A-HJ-NP-Za-km-z])[1-9A-HJ-NP-Za-km-z]{32,44}($|[^1-9A-HJ-NP-Za-km-z])|0x[0-9a-fA-F]{40}`)
	// A short address ("5f64…ac31", "5f64...ac31").
	shortAddr = regexp.MustCompile(`[1-9A-HJ-NP-Za-km-z]{3,8}(…|\.\.\.)[1-9A-HJ-NP-Za-km-z]{3,8}`)
)

// HasAddress reports if s seems to hold a wallet address, full or short.
func HasAddress(s string) bool { return wholeAddr.MatchString(s) || shortAddr.MatchString(s) }

// ErrNote tells that the card refuses a Note.
// The wrapped message gives the rule, never the note.
var ErrNote = errors.New("sharecard: the note can't go on the card")

// A link: a scheme, "www.", or a host name with a lowercase top-level part ("pump.fun", "t.me/x").
var linkLike = regexp.MustCompile(`(?i:[a-z][a-z0-9+.-]*://|\bwww\.)|[A-Za-z0-9-]*[A-Za-z][A-Za-z0-9-]*\.[a-z]{2,24}\b`)

// HasLink reports if s seems to hold a link or a web address.
func HasLink(s string) bool { return linkLike.MatchString(s) }

// CheckNote reports if a card can show a reader's note.
// Thus an app can tell the reader before it draws the card.
// It returns nil or an error that wraps ErrNote.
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

// check refuses a card with an address that is not allowed, or with a note that breaks the rules.
// The error names the slot, never the value.
func (c Card) check() error {
	if c.SumLine != "" && c.Layout != Result {
		return errors.New("sharecard: only the result layout draws a sum line")
	}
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
		"headline": c.Headline, "sub": c.Sub, "link": c.Link, "source": c.Source, "sum line": c.SumLine}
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

// Template is a card with text/template slots ("{{.period}}").
// Fill puts the data of each card into the slots.
// Apps keep the template with their own text, so the words stay theirs.
// Parts, if set, makes one part for each item of data[Parts.Each].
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
	SumLine  string         `json:"sum_line,omitempty"`
	// Findings, if set, makes the list of a Result from data[Findings.Each].
	// A Chart holds numbers, so set it on the filled Card.
	Findings *FindingsTemplate `json:"findings,omitempty"`
}

// FindingsTemplate fills Findings.
// Title and Empty use the full data. Each item of data[Each] gives one Finding.
type FindingsTemplate struct {
	Title string `json:"title,omitempty"`
	Empty string `json:"empty,omitempty"`
	Each  string `json:"each"`
	Trend string `json:"trend,omitempty"`
	Lead  string `json:"lead"`
	Text  string `json:"text,omitempty"`
}

// PartsTemplate fills one Part for each item of the list at data[Each].
// In each slot, the dot is the item.
// The data function gives the full data ({{index data "unit"}}).
// A key in a slot must exist, so a typo fails.
// Read an optional key with index. It gives nothing when the key is missing ({{with index . "note"}}{{.}}{{end}}).
type PartsTemplate struct {
	Each   string `json:"each"`
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Unit   string `json:"unit,omitempty"`
	Note   string `json:"note,omitempty"`
	Weight string `json:"weight"`
	Tone   string `json:"tone,omitempty"`
}

// Funcs are the helpers that a template can call.
// short makes an address short ("5f64…ac31"). The card still needs AllowAddress to draw it.
var Funcs = template.FuncMap{
	"short": func(s string) string {
		if len(s) <= 10 {
			return s
		}
		return s[:4] + "…" + s[len(s)-4:]
	},
}

// Fill makes a Card from the template and data.
// AllowAddress of the card is false. The caller sets it.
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
	c.SumLine = one("sum line", t.SumLine, data)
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

// listOf reads data[key] as a list of objects. A missing key gives an empty list.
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

// run executes one slot with dot as its data. data() returns the full data of the card.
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
