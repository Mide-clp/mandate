package sharecard_test

import (
	"bytes"
	"errors"
	"flag"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/halflife"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/mandate"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/reckoner"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/tare"
)

var update = flag.Bool("update", false, "write the golden images again")

// An invented address in the form of a Solana address. These tests use no real wallet.
const fakeAddr = "TestWa11etAddressABCDEFGHJKMNPQRSTUV"

// tareTemplate is Tare's cost card (ShareCard) as a template that an app keeps with its text.
var tareTemplate = sharecard.Template{
	Promise:  "See what your Solana trades really cost you.",
	Chip:     `{{if .sample}}Sample data{{end}}`,
	Kicker:   `{{.who}} · {{.period}} · {{.trades}} trades`,
	Figure:   "{{.cost}}",
	Unit:     "SOL",
	Headline: "lost to costs",
	Sub:      "{{.share}} of what this wallet traded, {{.usd}}",
	Parts:    &sharecard.PartsTemplate{Each: "parts", Name: "{{.name}}", Value: "{{.value}}", Unit: `{{index data "unit"}}`, Note: `{{with index . "note"}}{{.}}{{end}}`, Weight: "{{.v}}", Tone: "{{.tone}}"},
	Link:     "tare.example/r/{{.code}}",
	Source:   "Price data by CoinGecko",
	Alt:      "{{.who}} lost {{.cost}} SOL to costs in {{.period}}.",
}

func tareData() map[string]any {
	return map[string]any{
		"sample": true, "who": "Sample wallet", "period": "November 2026", "trades": "147", "cost": "6.79",
		"share": "2.1%", "usd": "$1,061", "code": "7Hq2xk", "unit": "SOL",
		"parts": []any{
			map[string]any{"name": "Your trade size moved the price", "value": "1.87", "v": 1.87, "tone": 1},
			map[string]any{"name": "The price moved before your trade landed", "value": "1.21", "v": 1.21, "tone": 2},
			map[string]any{"name": "Size or waiting, can’t tell which", "value": "0.67", "v": 0.67, "tone": 3},
			map[string]any{"name": "Fees and tips", "value": "3.04", "v": 3.04, "tone": 4, "note": "1.54 SOL of it trading bot fees"},
		},
	}
}

func tareCard(t *testing.T) sharecard.Card {
	t.Helper()
	c, err := tareTemplate.Fill(tareData())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var halfLifeCard = sharecard.Card{
	Kicker:   "Pump.fun · tokens born 23 to 29 Nov 2026",
	Figure:   "1 in 3",
	Headline: "still trading a week after launch",
	Sub:      "31.4%, based on 18,420 tokens a week old",
	Link:     "halflife.example/launchpad/pump-fun",
	Source:   "Data provided by CoinGecko",
}

var mandateCard = sharecard.Card{
	Promise:  "A treasury that keeps its own rules.",
	Kicker:   "Example team · checked 4 Dec 2026, 09:00 UTC",
	Figure:   "52.0%",
	Headline: "of the treasury in one token",
	Sub:      "The limit is 40%. A fix is waiting for 3 of 5 signatures.",
	Parts: []sharecard.Part{
		{Name: "SOL", Value: "52.0%", Weight: 52}, {Name: "USDC", Value: "30.1%", Weight: 30.1},
		{Name: "JUP", Value: "11.9%", Weight: 11.9}, {Name: "Everything else", Value: "6.0%", Weight: 6},
	},
	Link:   "mandate.example/c/Q2xq",
	Source: "Price data by CoinGecko",
}

// tareResult is the review card, filled from a template as the app fills it.
var tareResultTemplate = sharecard.Template{
	Layout:   sharecard.Result,
	Promise:  "Where Solana trading makes and loses money, and what it costs.",
	Chip:     `{{if .sample}}Sample data{{end}}`,
	Kicker:   `{{.who}} · {{.period}} · {{.checked}} of {{.sold}} buys checked`,
	Figure:   `{{if .made}}Made{{else}}Lost{{end}} {{.net}}`,
	Unit:     "SOL",
	Trend:    `{{if .made}}up{{else}}down{{end}}`,
	Headline: "This wallet {{if .made}}made{{else}}lost{{end}} {{.net}} SOL on the buys it has since sold, from {{.from}} to {{.to}}.",
	Sub:      "{{.rose}} SOL because the tokens rose in price, less {{.costs}} SOL on fees, tips and price moves.",
	Parts:    &sharecard.PartsTemplate{Each: "parts", Name: "{{.name}}", Value: "{{.value}}", Unit: "SOL", Weight: "{{.v}}", Tone: "{{.tone}}"},
	Findings: &sharecard.FindingsTemplate{Title: "Where it went", Empty: "Too few buys to find a pattern yet.", Each: "went",
		Trend: "{{.trend}}", Lead: "{{.lead}}", Text: "{{.text}}"},
	Link:   "tare.example/r/{{.code}}",
	Source: "Data provided by CoinGecko",
	Alt:    "This wallet made {{.net}} SOL on the buys it has since sold, from {{.from}} to {{.to}}.",
}

func tareResult(t *testing.T) sharecard.Card {
	t.Helper()
	c, err := tareResultTemplate.Fill(map[string]any{
		"sample": true, "who": "Sample wallet", "period": "November 2026", "checked": 60, "sold": 65, "made": true, "net": "9.76",
		"from": "1 Nov", "to": "30 Nov", "rose": "15.24", "costs": "5.48", "code": "7Hq2xk",
		"parts": []any{map[string]any{"name": "This wallet kept", "value": "9.76", "v": 9.76, "tone": 0},
			map[string]any{"name": "Fees, tips and price moves", "value": "5.48", "v": 5.48, "tone": 1}},
		"went": []any{
			map[string]any{"trend": "up", "lead": "Buys of 2.5 SOL and over", "text": "18 buys, made 8.33 SOL"},
			map[string]any{"trend": "down", "lead": "Buys held under 2 minutes", "text": "14 buys, lost 1.55 SOL"},
			map[string]any{"trend": "up", "lead": "Tokens under 1 hour old when bought", "text": "14 buys, made 0.37 SOL"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Parts[0].Ink = true // "This wallet kept" is drawn in ink
	return c
}

// The Reckoner cards, with sample figures.
var reckonerList = sharecard.Card{
	Layout:   sharecard.Statement,
	Promise:  "What happened next, on Solana.",
	Kicker:   "Trending on Solana, 4 to 13 December 2026",
	Headline: "A token bought when it hit this list was down 12% a day later, on average.",
	Emphasis: "down 12%",
	Trend:    "down",
	Sub:      "From 276 tokens. The true average is probably between 15% down and 8.1% down. Random tokens: down 1.9%.",
	Chart: &sharecard.Chart{Kind: sharecard.RangesChart, Min: -0.45, Max: 0.3, Zero: "no change", Rows: []sharecard.Range{
		{Label: "Trending on Solana", Value: -0.12, Lo: -0.15, Hi: -0.081},
		{Label: "Random tokens", Value: -0.019, Lo: -0.03, Hi: -0.008, Hollow: true},
	}},
	Source: "Each day's list written to Solana · Data provided by CoinGecko",
	Chip:   "Sample data",
}

var reckonerNarrative = sharecard.Card{
	Layout:   sharecard.Statement,
	Promise:  "What happened next, on Solana.",
	Kicker:   "Quantum-resistant, named on 6 December 2026",
	Headline: "Since it was named, its coins are down 1.0% against Bitcoin.",
	Emphasis: "down 1.0%",
	Trend:    "down",
	Sub:      "0 of 3 warning signs hit. It is emerging. Counted on the 12 coins it had that day.",
	Chart: &sharecard.Chart{Kind: sharecard.LineChart, Start: "Named 6 Dec", Ref: "Bitcoin",
		Points: []float64{0, -0.001, 0.02, 0.028, 0.03, 0.012, 0.005, -0.01}},
	Source: "Price data by CoinGecko",
	Chip:   "Sample data",
}

// The narrative card with the longest note that a reader can add.
var reckonerNote = func() sharecard.Card {
	c := reckonerNarrative
	c.Note = "Named a week ago and already behind Bitcoin. I'm keeping it on my list until the warning signs say otherwise, honestly!!"
	return c
}()

// The narrative card on a 30-day span with 8 days so far.
// The line uses the left 7/30 of the width.
var reckonerSpan = func() sharecard.Card {
	c := reckonerNarrative
	ch := *c.Chart
	ch.Span = 30
	c.Chart = &ch
	return c
}()

// A DeFi card: up 5.4% in 3 points on a 30-day span.
// The line goes up through the top-left corner, so the start label goes to the bottom.
var reckonerRise = sharecard.Card{
	Layout:   sharecard.Statement,
	Promise:  "What happened next, on Solana.",
	Kicker:   "DeFi, named on 5 December 2026",
	Headline: "Since it was named, its coins are up 5.4% against Bitcoin.",
	Emphasis: "up 5.4%",
	Trend:    "up",
	Sub:      "0 of 3 warning signs hit. Counted on the 40 coins it had that day.",
	Chart:    &sharecard.Chart{Kind: sharecard.LineChart, Start: "Named 5 Dec", Ref: "Bitcoin", Span: 30, Points: []float64{0, 0.031, 0.054}},
	Source:   "Price data by CoinGecko",
	Chip:     "Sample data",
}

// A line that goes through the two label positions.
// The label goes where the line crosses less, on a background of the page colour.
var reckonerBoth = func() sharecard.Card {
	c := reckonerRise
	c.Chart = &sharecard.Chart{Kind: sharecard.LineChart, Start: "Named 5 Dec", Ref: "Bitcoin", Span: 30,
		Points: []float64{0, 0.08, -0.08, 0.06, -0.02}}
	return c
}()

// Tare's review card with its sum line under the figure.
func tareResultSum(t *testing.T) sharecard.Card {
	c := tareResult(t)
	c.SumLine = "Bought 42.10 · Sold 51.86 · Fees 5.48 · Held cost 3.20 → worth now 3.20 = +9.76 SOL"
	return c
}

func renderer(t *testing.T, th sharecard.Theme, o sharecard.Options) *sharecard.Renderer {
	t.Helper()
	r, err := sharecard.New(th, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestGolden draws the card of each app at the two sizes and compares it with testdata.
// After an intended change, run go test -run Golden -update to write them again.
// Also increase sharecard.Version.
func TestGolden(t *testing.T) {
	cases := []struct {
		name  string
		theme sharecard.Theme
		card  func(*testing.T) sharecard.Card
	}{
		{"tare", tare.Theme(), tareCard},
		{"halflife", halflife.Theme(), func(*testing.T) sharecard.Card { return halfLifeCard }},
		{"mandate", mandate.Theme(), func(*testing.T) sharecard.Card { return mandateCard }},
		{"tare-result", tare.Theme(), tareResult},
		{"tare-result-sum", tare.Theme(), tareResultSum},
		{"reckoner-list", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerList }},
		{"reckoner-narrative", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerNarrative }},
		{"reckoner-note", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerNote }},
		{"reckoner-span", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerSpan }},
		{"reckoner-rise", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerRise }},
		{"reckoner-both", reckoner.Theme(), func(*testing.T) sharecard.Card { return reckonerBoth }},
	}
	for _, tc := range cases {
		r := renderer(t, tc.theme, sharecard.Options{})
		for _, size := range []sharecard.Size{sharecard.Wide, sharecard.Square} {
			t.Run(tc.name+"-"+string(size), func(t *testing.T) {
				b, err := r.PNG(tc.card(t), size)
				if err != nil {
					t.Fatal(err)
				}
				got, err := png.Decode(bytes.NewReader(b))
				if err != nil {
					t.Fatal(err)
				}
				w, h := size.Dims()
				if got.Bounds() != image.Rect(0, 0, w, h) {
					t.Fatalf("size %v, want %dx%d", got.Bounds(), w, h)
				}
				path := filepath.Join("testdata", tc.name+"-"+string(size)+".png")
				if *update {
					if err := os.WriteFile(path, b, 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				wb, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("no golden image (run with -update): %v", err)
				}
				want, err := png.Decode(bytes.NewReader(wb))
				if err != nil {
					t.Fatal(err)
				}
				if n, worst := diff(got, want); n > w*h/1000 || worst > 48 {
					out := filepath.Join(t.TempDir(), "got.png")
					_ = os.WriteFile(out, b, 0o644)
					t.Fatalf("%d pixels differ (worst channel %d); got %s", n, worst, out)
				}
			})
		}
	}
}

// diff counts the pixels that differ by more than 2 in a channel, and gives the largest difference.
// Float rounding can differ by one between CPUs.
func diff(a, b image.Image) (n, worst int) {
	if a.Bounds() != b.Bounds() {
		return a.Bounds().Dx() * a.Bounds().Dy(), 255
	}
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c1 := [4]uint32{}
			c2 := [4]uint32{}
			c1[0], c1[1], c1[2], c1[3] = a.At(x, y).RGBA()
			c2[0], c2[1], c2[2], c2[3] = b.At(x, y).RGBA()
			big := 0
			for i := range c1 {
				d := int(c1[i]>>8) - int(c2[i]>>8)
				if d < 0 {
					d = -d
				}
				big = max(big, d)
			}
			if big > 2 {
				n++
			}
			worst = max(worst, big)
		}
	}
	return n, worst
}

func TestAddressNeedsAllow(t *testing.T) {
	r := renderer(t, tare.Theme(), sharecard.Options{})
	short := tareCard(t)
	short.Kicker = "Wallet TeWa…STUV · November 2026 · 147 trades"
	whole := tareCard(t)
	whole.Sub = "Wallet " + fakeAddr
	inPart := tareCard(t)
	inPart.Parts[3].Note = "paid to " + fakeAddr
	for name, c := range map[string]sharecard.Card{"short": short, "whole": whole, "part": inPart} {
		if _, err := r.PNG(c, sharecard.Wide); !errors.Is(err, sharecard.ErrAddress) {
			t.Errorf("%s: err = %v, want ErrAddress", name, err)
		} else if strings.Contains(err.Error(), "STUV") {
			t.Errorf("%s: the error repeats the address: %v", name, err)
		}
		c.AllowAddress = true
		if _, err := r.PNG(c, sharecard.Wide); err != nil {
			t.Errorf("%s with AllowAddress: %v", name, err)
		}
	}
	// The short helper of the template still needs the permission of the card.
	tpl := tareTemplate
	tpl.Kicker = "Wallet {{short .addr}} · {{.period}}"
	d := tareData()
	d["addr"] = fakeAddr
	c, err := tpl.Fill(d)
	if err != nil {
		t.Fatal(err)
	}
	if c.Kicker != "Wallet Test…STUV · November 2026" {
		t.Fatalf("kicker %q", c.Kicker)
	}
	if _, err := r.PNG(c, sharecard.Wide); !errors.Is(err, sharecard.ErrAddress) {
		t.Fatalf("short from a template: err = %v", err)
	}
	// Usual words, links and codes are not addresses.
	for _, s := range []string{"tare.example/r/7Hq2xk", "Price data by CoinGecko", "1.54 SOL of it trading bot fees", "mandate.example/c/Q2xq"} {
		if sharecard.HasAddress(s) {
			t.Errorf("HasAddress(%q) = true", s)
		}
	}
}

func TestTemplateErrors(t *testing.T) {
	if _, err := (sharecard.Template{Kicker: "{{.missing}}"}).Fill(map[string]any{}); err == nil {
		t.Error("a missing key should fail")
	}
	bad := sharecard.Template{Parts: &sharecard.PartsTemplate{Each: "parts", Name: "{{.n}}", Weight: "{{.w}}"}}
	if _, err := bad.Fill(map[string]any{"parts": []any{map[string]any{"n": "a", "w": "lots"}}}); err == nil {
		t.Error("a weight that is not a number should fail")
	}
	if c, err := bad.Fill(map[string]any{}); err != nil || len(c.Parts) != 0 {
		t.Errorf("no parts: %v %v", c.Parts, err)
	}
}

func TestCacheByContent(t *testing.T) {
	dir := t.TempDir()
	r := renderer(t, tare.Theme(), sharecard.Options{Dir: dir})
	c := tareCard(t)
	k1 := r.Key(c, sharecard.Wide)
	if k1 != r.Key(c, sharecard.Wide) {
		t.Fatal("key is not stable")
	}
	c2 := c
	c2.Figure = "6.80"
	if r.Key(c2, sharecard.Wide) == k1 || r.Key(c, sharecard.Square) == k1 {
		t.Fatal("a different figure or size must give a different key")
	}
	b1, err := r.PNG(c, sharecard.Wide)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, k1[:2], k1+".png")); err != nil {
		t.Fatalf("not on disk: %v", err)
	}
	// A new renderer on the same folder serves the stored file and does not draw it.
	r2 := renderer(t, tare.Theme(), sharecard.Options{Dir: dir})
	if err := os.WriteFile(filepath.Join(dir, k1[:2], k1+".png"), []byte("stored"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := r2.PNG(c, sharecard.Wide); string(b) != "stored" {
		t.Fatal("the disk cache was not used")
	}
	if b, _ := r.PNG(c, sharecard.Wide); !bytes.Equal(b, b1) {
		t.Fatal("the memory cache was not used")
	}
	// A different theme never has the same key.
	if renderer(t, mandate.Theme(), sharecard.Options{}).Key(c, sharecard.Wide) == k1 {
		t.Fatal("themes share a key")
	}
}

func TestServe(t *testing.T) {
	r := renderer(t, tare.Theme(), sharecard.Options{})
	c := tareCard(t)
	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.Serve(w, req, c, sharecard.ParseSize(req.URL.Query().Get("size")))
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/r/7Hq2xk/card.png?size=square", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("ETag") == "" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	img, err := png.Decode(rec.Body)
	if err != nil || img.Bounds().Dx() != 1080 {
		t.Fatalf("not a square PNG: %v", err)
	}
	req := httptest.NewRequest("GET", "/r/7Hq2xk/card.png?size=square", nil)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Fatalf("revalidation: %d", rec2.Code)
	}
	c.Kicker = "Wallet TeWa…STUV · November 2026"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest("GET", "/r/x/card.png", nil))
	if rec3.Code != http.StatusForbidden || strings.Contains(rec3.Body.String(), "STUV") {
		t.Fatalf("an address without permission: %d %q", rec3.Code, rec3.Body.String())
	}
}

func TestMeta(t *testing.T) {
	m := sharecard.Meta{
		SiteName: "Tare", Title: `Sample wallet lost 6.79 SOL to costs`, Description: `Costs "in full" & <fees>`,
		PageURL: "https://tare.example/r/7Hq2xk", ImageURL: "https://tare.example/r/7Hq2xk/card.png?size=wide&v=1",
		ImageAlt: "Sample wallet lost 6.79 SOL to costs in November 2026.",
	}
	tags := m.Tags()
	for _, want := range []string{
		`<meta property="og:image" content="https://tare.example/r/7Hq2xk/card.png?size=wide&amp;v=1">`,
		`<meta property="og:image:width" content="1200">`, `<meta property="og:image:height" content="630">`,
		`<meta property="og:image:type" content="image/png">`, `<meta name="twitter:card" content="summary_large_image">`,
		`<meta property="og:description" content="Costs &#34;in full&#34; &amp; &lt;fees&gt;">`,
		`<meta name="twitter:image:alt" content="Sample wallet lost 6.79 SOL to costs in November 2026.">`,
		`<meta property="og:url" content="https://tare.example/r/7Hq2xk">`,
	} {
		if !strings.Contains(tags, want) {
			t.Errorf("missing %s in\n%s", want, tags)
		}
	}
	page := []byte("<!doctype html><html><head><title>Tare</title>\n<meta property=\"og:title\" content=\"old\">\n<meta charset=\"utf-8\"></head><body></body></html>")
	out := string(sharecard.InjectMeta(page, m))
	if strings.Contains(out, `content="old"`) || !strings.Contains(out, `<meta charset="utf-8">`) {
		t.Fatalf("old tags not replaced or others lost:\n%s", out)
	}
	if !strings.Contains(out, "<title>Sample wallet lost 6.79 SOL to costs</title>") || strings.Count(out, "og:title") != 1 {
		t.Fatalf("title:\n%s", out)
	}
	if i, j := strings.Index(out, "og:image\""), strings.Index(out, "</head>"); i < 0 || i > j {
		t.Fatalf("tags not in head:\n%s", out)
	}
}

func TestColour(t *testing.T) {
	for in, want := range map[string][4]uint8{
		"oklch(1 0 0)":                        {255, 255, 255, 255},
		"oklch(0 0 0)":                        {0, 0, 0, 255},
		"oklch(0.6279 0.2577 29.23)":          {255, 0, 0, 255},
		"oklch(62.79% 0.2577 29.23deg / 0.5)": {255, 0, 0, 128},
		"#7f8":                                {0x77, 0xff, 0x88, 255},
	} {
		c, err := sharecard.ParseColor(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		got := [4]uint8{c.R, c.G, c.B, c.A}
		for i := range got {
			if d := int(got[i]) - int(want[i]); d > 1 || d < -1 {
				t.Errorf("%s = %v, want %v", in, got, want)
				break
			}
		}
	}
	if _, err := sharecard.ParseColor("rgb(1,2,3)"); err == nil {
		t.Error("rgb() should be refused")
	}
}

func TestThemeChecks(t *testing.T) {
	th := tare.Theme()
	th.Palette.Ink = "blue"
	if _, err := sharecard.New(th, sharecard.Options{}); err == nil {
		t.Error("a bad colour should fail")
	}
	th = tare.Theme()
	th.Fonts.Mono = nil
	if _, err := sharecard.New(th, sharecard.Options{}); err == nil {
		t.Error("a missing font should fail")
	}
	th = tare.Theme()
	th.Mark.Shapes = append(th.Mark.Shapes, sharecard.Shape{D: "M1 1 X", Stroke: "ink"})
	if _, err := sharecard.New(th, sharecard.Options{}); err == nil {
		t.Error("a bad path should fail")
	}
}

// Long words never go past the edge of the card.
// The kicker gets an ellipsis, and the legend stays in its area.
func TestLongWordsStayInside(t *testing.T) {
	r := renderer(t, tare.Theme(), sharecard.Options{})
	c := tareCard(t)
	c.Kicker = strings.Repeat("A very long name for a sample wallet ", 8)
	c.Headline = strings.Repeat("lost to costs and more ", 6)
	for i := 0; i < 6; i++ {
		c.Parts = append(c.Parts, sharecard.Part{Name: "Another part with a long name that wraps", Value: "0.01", Unit: "SOL", Weight: 0.01})
	}
	for _, s := range []sharecard.Size{sharecard.Wide, sharecard.Square} {
		img, err := r.Image(c, s)
		if err != nil {
			t.Fatal(err)
		}
		// The right padding stays empty (card white) on each row below the top band.
		w, h := s.Dims()
		pad := 64
		if s == sharecard.Square {
			pad = 80
		}
		for y := 9; y < h; y++ {
			for x := w - pad + 2; x < w; x++ {
				if c := img.RGBAAt(x, y); c.R < 250 || c.G < 250 || c.B < 250 {
					t.Fatalf("%s: ink at (%d,%d) inside the right padding", s, x, y)
				}
			}
		}
	}
}

func TestLayoutsGuardAndFallBack(t *testing.T) {
	r := renderer(t, reckoner.Theme(), sharecard.Options{})
	c := reckonerList
	c.Chart = &sharecard.Chart{Kind: sharecard.RangesChart, Rows: []sharecard.Range{{Label: "Bought by " + fakeAddr}}}
	if _, err := r.PNG(c, sharecard.Wide); !errors.Is(err, sharecard.ErrAddress) {
		t.Fatalf("an address in a chart label: %v", err)
	}
	c = reckonerList
	c.Layout = "poster"
	if _, err := r.PNG(c, sharecard.Wide); err == nil {
		t.Fatal("an unknown layout must fail")
	}
	// These cases all draw: no findings, an empty finding list, a long sentence, and an emphasis that is not in it.
	tr := renderer(t, tare.Theme(), sharecard.Options{})
	res := tareResult(t)
	res.Findings.Items = nil
	res.Headline = strings.Repeat("This wallet made a lot of SOL on its buys. ", 8)
	if _, err := tr.PNG(res, sharecard.Square); err != nil {
		t.Fatal(err)
	}
	st := reckonerNarrative
	st.Emphasis = "not in the sentence"
	st.Headline = strings.Repeat("Since it was named, its coins are down against Bitcoin. ", 6)
	if _, err := r.PNG(st, sharecard.Wide); err != nil {
		t.Fatal(err)
	}
}

func TestNote(t *testing.T) {
	r := renderer(t, reckoner.Theme(), sharecard.Options{})
	if n := len([]rune(reckonerNote.Note)); n != sharecard.NoteMax {
		t.Fatalf("the golden note is %d characters, want the most (%d)", n, sharecard.NoteMax)
	}
	for _, ok := range []string{"Down 1.0% in a week. e.g. 3.5x less than I hoped, i.e. not great.", "Mr. Jones said so.", "  two\nlines  "} {
		c := reckonerNarrative
		c.Note = ok
		if _, err := r.PNG(c, sharecard.Wide); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	allowed := reckonerNarrative
	allowed.AllowAddress = true
	cases := []struct {
		name string
		card sharecard.Card
		note string
	}{
		{"too long", reckonerNarrative, strings.Repeat("a", sharecard.NoteMax+1)},
		{"address", reckonerNarrative, "sent from " + fakeAddr},
		{"short address", reckonerNarrative, "ask TeWa…STUV"},
		{"address even when allowed", allowed, "sent from " + fakeAddr},
		{"https link", reckonerNarrative, "see https://example.org/x"},
		{"www", reckonerNarrative, "see WWW.example"},
		{"bare host", reckonerNarrative, "buy on pump.fun now"},
		{"path host", reckonerNarrative, "join t.me/somegroup"},
		{"other layout", tareCard(t), "fine words"},
	}
	for _, tc := range cases {
		c := tc.card
		c.Note = tc.note
		_, err := r.PNG(c, sharecard.Wide)
		if !errors.Is(err, sharecard.ErrNote) {
			t.Errorf("%s: err %v, want ErrNote", tc.name, err)
		} else if strings.Contains(err.Error(), tc.note) {
			t.Errorf("%s: the error repeats the note", tc.name)
		}
	}
	// The app can check first, and a note changes the key of the card.
	if sharecard.CheckNote("fine words") != nil || sharecard.CheckNote("pump.fun") == nil {
		t.Error("CheckNote disagrees with the card")
	}
	if r.Key(reckonerNarrative, sharecard.Wide) == r.Key(reckonerNote, sharecard.Wide) {
		t.Error("a note did not change the key")
	}
	// Serve returns 422 for a refused note.
	c := reckonerNarrative
	c.Note = "pump.fun"
	rec := httptest.NewRecorder()
	r.Serve(rec, httptest.NewRequest("GET", "/r/x/card.png", nil), c, sharecard.Wide)
	if rec.Code != 422 {
		t.Errorf("status %d, want 422", rec.Code)
	}
}

// A Span that is not longer than the points changes nothing.
// A longer Span leaves the right part of the chart empty.
func TestChartSpan(t *testing.T) {
	r := renderer(t, reckoner.Theme(), sharecard.Options{})
	img := func(span int) image.Image {
		c := reckonerNarrative
		ch := *c.Chart
		ch.Span = span
		c.Chart = &ch
		m, err := r.Image(c, sharecard.Wide)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	base := img(0)
	for _, span := range []int{-3, 1, 7} {
		if n, _ := diff(img(span), base); n != 0 {
			t.Errorf("span %d: %d pixels differ from no span", span, n)
		}
	}
	if n, _ := diff(img(30), base); n == 0 {
		t.Error("span 30 drew the same as no span")
	}
	c := reckonerNarrative
	ch := *c.Chart
	ch.Span = 30
	c.Chart = &ch
	if r.Key(c, sharecard.Wide) == r.Key(reckonerNarrative, sharecard.Wide) {
		t.Error("a span did not change the key")
	}
}

func TestSumLineOnlyOnResult(t *testing.T) {
	r := renderer(t, tare.Theme(), sharecard.Options{})
	c := tareCard(t)
	c.SumLine = "Bought 1 · Sold 2 = +1 SOL"
	if _, err := r.PNG(c, sharecard.Wide); err == nil {
		t.Fatal("a sum line on the cost layout was drawn")
	}
	res := tareResult(t)
	res.SumLine = "Paid from " + fakeAddr
	if _, err := r.PNG(res, sharecard.Wide); !errors.Is(err, sharecard.ErrAddress) {
		t.Fatalf("address in the sum line: %v", err)
	}
	tpl := tareResultTemplate
	tpl.SumLine = "Total {{.net}} SOL"
	if f, err := tpl.Fill(map[string]any{"sample": true, "who": "w", "period": "p", "checked": 1, "sold": 1, "made": true,
		"net": "9.76", "from": "a", "to": "b", "rose": "1", "costs": "1", "code": "x", "parts": []any{}, "went": []any{}}); err != nil {
		t.Fatalf("fill: %v", err)
	} else if f.SumLine != "Total 9.76 SOL" {
		t.Fatalf("filled sum line %q", f.SumLine)
	}
}
