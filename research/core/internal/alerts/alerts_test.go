package alerts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

func priceRule() Rule {
	return Rule{ID: "r1", Type: "price_vs_entry", Params: map[string]float64{"up_pct": 50, "down_pct": 20}, Cooldown: 6 * time.Hour}
}

// run feeds a sequence of prices through Decide the way the engine does,
// carrying alert_state between ticks, and returns which ticks fired.
func run(rule Rule, ref float64, steps []struct {
	at    time.Time
	price float64
}) []bool {
	var st *State
	var out []bool
	for _, s := range steps {
		o := PriceVsEntry(rule, PriceInput{SubjectID: "s", Label: "SOL", Reference: ref, RefKind: "avg_cost", Price: s.price})
		f := Decide(rule, o, st, s.at)
		out = append(out, f.ShouldFire)
		if f.StateChange || f.ShouldFire {
			ns := State{LastState: f.NewState}
			if st != nil {
				ns.LastFiredAt = st.LastFiredAt
			}
			if f.ShouldFire {
				at := s.at
				ns.LastFiredAt = &at
			}
			st = &ns
		}
	}
	return out
}

type step = struct {
	at    time.Time
	price float64
}

func TestFiresOncePerTransition(t *testing.T) {
	got := run(priceRule(), 100, []step{
		{t0, 100},                      // inside
		{t0.Add(time.Minute), 79},      // down 21%: fires
		{t0.Add(2 * time.Minute), 75},  // still down: same state, no fire
		{t0.Add(3 * time.Minute), 70},  // still down
		{t0.Add(4 * time.Minute), 151}, // up 51%: a new transition, but inside the 6h cooldown
		{t0.Add(5 * time.Minute), 152}, // same state, no fire
		{t0.Add(7 * time.Hour), 153},   // same state after cooldown: still no fire, nothing transitioned
		{t0.Add(8 * time.Hour), 100},   // back inside: quiet
		{t0.Add(9 * time.Hour), 160},   // up again after the cooldown: fires
	})
	want := []bool{false, true, false, false, false, false, false, false, true}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tick %d: fired=%v, want %v (all: %v)", i, got[i], want[i], got)
		}
	}
}

func TestNoCooldownRefiresOnEveryTransition(t *testing.T) {
	r := priceRule()
	r.Cooldown = 0
	got := run(r, 100, []step{{t0, 79}, {t0.Add(time.Minute), 100}, {t0.Add(2 * time.Minute), 79}})
	if !got[0] || got[1] || !got[2] {
		t.Fatalf("got %v", got)
	}
}

func TestPriceVsEntryStates(t *testing.T) {
	r := priceRule()
	for _, c := range []struct {
		ref, price float64
		state      string
	}{{100, 150, "up_50"}, {100, 149.99, "inside"}, {100, 80, "down_20"}, {100, 80.01, "inside"}, {0, 10, ""}, {10, 0, ""}} {
		o := PriceVsEntry(r, PriceInput{SubjectID: "s", Label: "X", Reference: c.ref, Price: c.price})
		if o.State != c.state {
			t.Errorf("ref %v price %v: state %q, want %q", c.ref, c.price, o.State, c.state)
		}
	}
	o := PriceVsEntry(r, PriceInput{SubjectID: "s", Label: "NVDA", Reference: 100, RefKind: "entry", Price: 70})
	if o.Severity != "structural" || !strings.Contains(o.Body, "watchlist entry") || !strings.Contains(o.Title, "-30.0%") {
		t.Fatalf("%+v", o)
	}
}

func TestLiquidityChange(t *testing.T) {
	r := Rule{ID: "l", Params: map[string]float64{"down_pct": 40}}
	if o := LiquidityChange(r, LiquidityInput{Now: 50, DayAgo: 100}); o.State != "drained_40" {
		t.Fatalf("a 50%% drain: %+v", o)
	}
	if o := LiquidityChange(r, LiquidityInput{Now: 70, DayAgo: 100}); o.State != "inside" {
		t.Fatalf("a 30%% drain: %+v", o)
	}
	if o := LiquidityChange(r, LiquidityInput{Now: 70}); o.State != "" {
		t.Fatal("no day old reading is no state")
	}
}

func TestEdgeObservations(t *testing.T) {
	o, ok := PredicateBreach(ThesisEvent{ID: 7, ThesisID: "t", SubjectID: "s", Label: "IREN", Kind: "breach", PredicateID: "p2", Severity: "fatal", Claim: "revenue grows"})
	if !ok || o.Severity != "fatal" || o.EventKey != "event:7" || o.Title != "IREN thesis condition broken: revenue grows" {
		t.Fatalf("%+v", o)
	}
	if o, _ := PredicateBreach(ThesisEvent{ID: 8, Kind: "untrip", Severity: "fatal"}); o.Severity != "watch" {
		t.Fatal("a recovery is never fatal")
	}
	if _, ok := PredicateBreach(ThesisEvent{Kind: "check"}); ok {
		t.Fatal("a check event is not an alert")
	}
	// a held asset with a locked trade thesis: a research version tripping
	// says the research view changed, worth knowing, never close the trade
	o, _ = PredicateBreach(ThesisEvent{ID: 9, Label: "[Coin A]", Kind: "trip", PredicateID: "dilution", Severity: "fatal", Held: true, Research: true})
	if o.Severity != "structural" || o.Title != "[Coin A]: the research thesis changed (dilution, at risk)" || !strings.Contains(o.Body, "judged on its locked conditions") {
		t.Fatalf("held research trip: %+v", o)
	}
	o, _ = PredicateBreach(ThesisEvent{ID: 10, Label: "[Coin A]", Kind: "breach", PredicateID: "floor", Severity: "fatal", Held: true})
	if o.Severity != "structural" || o.Title != "[Coin A] thesis condition broken: floor" {
		t.Fatalf("held book breach: %+v", o)
	}
	r := Rule{ID: "r", Params: map[string]float64{"delta": 15}}
	if _, ok := ScoreChange(r, ScoreInput{Score: 80, Previous: 70, HasPrev: true}); ok {
		t.Fatal("10 points is under the delta")
	}
	if _, ok := ScoreChange(r, ScoreInput{Score: 80}); ok {
		t.Fatal("a first report has nothing to change from")
	}
	if o, ok := ScoreChange(r, ScoreInput{ReportID: "x", Score: 50, Previous: 70, HasPrev: true}); !ok || o.EventKey != "report:x" {
		t.Fatal("a 20 point drop fires")
	}
	// An edge observation fires once; the cursor prevents a replay, and a
	// cooldown on the same key holds a second fire back.
	ev := Observation{SubjectID: "s", Event: true, EventKey: "event:7"}
	cd := Rule{ID: "r", Cooldown: time.Hour}
	if f := Decide(cd, ev, nil, t0); !f.ShouldFire {
		t.Fatal("first sight fires")
	}
	last := t0
	if f := Decide(cd, ev, &State{LastState: "fired", LastFiredAt: &last}, t0.Add(time.Minute)); f.ShouldFire {
		t.Fatal("inside the cooldown it does not")
	}
}

func TestMessageIsPlainText(t *testing.T) {
	m := Message(Observation{Severity: "fatal", Title: "MY_TOKEN breached", Body: "under_score stays"})
	if m != "[FATAL] MY_TOKEN breached\nunder_score stays" {
		t.Fatal(m)
	}
}

func TestParseParams(t *testing.T) {
	p := ParseParams([]byte(`{"up_pct": 50, "reason": "x", "down_pct": 20.5}`))
	if p["up_pct"] != 50 || p["down_pct"] != 20.5 || len(p) != 2 {
		t.Fatal(p)
	}
}

type recorder struct {
	telegramStatus int
	pushoverStatus int
	telegram       []map[string]any
	pushover       []url.Values
}

func (rc *recorder) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasPrefix(r.URL.Path, "/botTOKEN/sendMessage"):
			var m map[string]any
			_ = json.Unmarshal(body, &m)
			rc.telegram = append(rc.telegram, m)
			w.WriteHeader(rc.telegramStatus)
		case r.URL.Path == "/pushover":
			v, _ := url.ParseQuery(string(body))
			rc.pushover = append(rc.pushover, v)
			w.WriteHeader(rc.pushoverStatus)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func notifier(srv *httptest.Server) *Notifier {
	return &Notifier{HTTP: srv.Client(), TelegramBase: srv.URL, TelegramToken: "TOKEN", TelegramChat: "42",
		PushoverURL: srv.URL + "/pushover", PushoverUser: "u", PushoverToken: "p"}
}

func TestSendTelegramFirst(t *testing.T) {
	rc := &recorder{telegramStatus: 200, pushoverStatus: 200}
	n := notifier(rc.server(t))
	d := n.Send(context.Background(), "hello_world")
	if !d.OK || d.Channel != "telegram" || d.Status != 200 || len(rc.pushover) != 0 {
		t.Fatalf("%+v pushover=%d", d, len(rc.pushover))
	}
	m := rc.telegram[0]
	if m["chat_id"] != "42" || m["text"] != "hello_world" {
		t.Fatalf("payload %v", m)
	}
	if _, ok := m["parse_mode"]; ok {
		t.Fatal("plain text: no parse_mode, so underscores survive")
	}
}

func TestSendFallsBackToPushover(t *testing.T) {
	rc := &recorder{telegramStatus: 500, pushoverStatus: 200}
	d := notifier(rc.server(t)).Send(context.Background(), "x")
	if !d.OK || d.Channel != "pushover" || len(d.Errors) != 1 || strings.Contains(d.Errors[0], "TOKEN") {
		t.Fatalf("%+v", d)
	}
	if rc.pushover[0].Get("user") != "u" || rc.pushover[0].Get("message") != "x" {
		t.Fatalf("form %v", rc.pushover[0])
	}
}

func TestSendNothingConfigured(t *testing.T) {
	d := (&Notifier{}).Send(context.Background(), "x")
	if d.OK || d.Channel != "none" || len(d.Errors) != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestSendTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer srv.Close()
	n := notifier(srv)
	n.HTTP = &http.Client{Timeout: 50 * time.Millisecond}
	d := n.Send(context.Background(), "x")
	if d.OK || len(d.Tried) != 2 || len(d.Errors) != 2 {
		t.Fatalf("%+v", d)
	}
}

func TestThemeAlert(t *testing.T) {
	o, ok := ThemeAlert(ThemeEvent{ID: 7, SubjectID: "s", Name: "Privacy", Kind: "status", To: "invalidated", Line: "Privacy theme invalidated: the basket broke."})
	if !ok || o.Severity != "fatal" || o.Title != "Privacy theme invalidated" || o.EventKey != "theme:7" || o.Body == "" {
		t.Fatalf("invalidated %+v", o)
	}
	if o, ok := ThemeAlert(ThemeEvent{ID: 8, Name: "Privacy", Kind: "status", To: "weakening"}); !ok || o.Severity != "structural" || o.Body != "Privacy theme weakening." {
		t.Fatalf("weakening %+v", o)
	}
	if _, ok := ThemeAlert(ThemeEvent{ID: 9, Name: "Privacy", Kind: "status", To: "active"}); ok {
		t.Fatal("back to active is not alerted")
	}
	if o, ok := ThemeAlert(ThemeEvent{ID: 10, Name: "AI agents", Kind: "drafted"}); !ok || o.Title != "New theme proposed: AI agents" {
		t.Fatalf("drafted %+v", o)
	}
	if EventOf("theme_status") != "theme_status" || EventOf("theme_new") != "theme_new" {
		t.Fatal("alert events")
	}
}

// A thesis condition's alert says what it compared, from the event's own
// reading; a condition faulty in an open trade's lock raises nothing.
func TestPredicateBreachCarriesItsFigures(t *testing.T) {
	at := time.Date(2026, 10, 16, 22, 11, 24, 0, time.UTC)
	spec := []byte(`{"metric": "revenue.fees_30d", "op": "lt", "threshold": 3000000, "unit": "usd", "value_at_freeze": 17918905.4}`)
	fig := EventFigures("fees_floor", "hard", spec, []byte(`{"value": 2400000, "trip_count": 2, "required": 3}`), at)
	want := "Fees floor: protocol fees over 30 days read $2.4M on 16 Oct, below the $3.0M floor (2 checks in a row). When written it read $17.9M."
	if fig != want {
		t.Fatalf("figures:\n got  %q\n want %q", fig, want)
	}
	o, ok := PredicateBreach(ThesisEvent{ID: 11, Label: "[Coin A]", Kind: "trip", PredicateID: "fees_floor", Severity: "structural", Claim: "Fees stay above $3M", Figures: fig})
	if !ok || o.Body != "[Coin A]: Fees stay above $3M (at risk, structural). "+want {
		t.Fatalf("body: %q", o.Body)
	}
	if _, ok := PredicateBreach(ThesisEvent{ID: 12, Label: "[Coin A]", Kind: "breach", PredicateID: "fees_floor", Severity: "fatal", Faulty: true}); ok {
		t.Fatal("a faulty condition raised an alert")
	}
	if EventFigures("judged", "soft", []byte(`{}`), []byte(`{"value": "occurred"}`), at) != "" {
		t.Fatal("a soft condition has no figures")
	}
}
